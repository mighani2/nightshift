package main

import (
	"log"
	"sort"
	"strings"
	"time"
)

// Scheduler starts queued cards when the user is likely idle or quota is about to expire.
type Scheduler struct {
	store  *Store
	runner *Runner
	usage  *UsageService
}

func (s *Scheduler) Loop() {
	s.Tick()
	t := time.NewTicker(30 * time.Second)
	for range t.C {
		s.Tick()
	}
}

func (s *Scheduler) Tick() {
	st := s.store.Settings()
	cards, err := s.store.Cards()
	if err != nil {
		log.Println("scheduler:", err)
		return
	}
	queue := []Card{}
	inReview := 0
	for _, c := range cards {
		switch c.Status {
		case StatusQueue:
			queue = append(queue, c)
		case StatusReview:
			inReview++
		}
	}
	// "Run now" cards first, then board order.
	sort.SliceStable(queue, func(i, j int) bool { return queue[i].RunNow && !queue[j].RunNow })

	for _, c := range queue {
		if s.runner.Active() >= max(st.MaxParallel, 1) {
			return
		}
		if !c.RunNow {
			if st.Paused || inReview >= st.MaxReview {
				continue
			}
			if ok, _ := s.allowed(resolveChoice(c, st).Provider, st, time.Now()); !ok {
				continue
			}
		}
		if err := s.runner.Start(c.ID); err != nil && err != errBusy {
			log.Printf("scheduler: start %s: %v", c.ID, err)
		}
	}
}

// allowed reports whether a provider may be used now, and why.
func (s *Scheduler) allowed(provider string, st Settings, t time.Time) (bool, string) {
	u := s.usage.For(provider)
	quiet := inQuietHours(st.QuietHours.Start, st.QuietHours.End, t)
	if !u.Available {
		// No quota data (e.g. a CLI not logged in): only use it during quiet hours.
		return quiet, "quiet hours, no quota data"
	}
	burn := false
	for _, w := range u.Windows {
		if w.UsedPercent >= 95 {
			return false, w.Name + " limit nearly used up"
		}
		if strings.HasPrefix(w.Name, "weekly") && w.ResetsAt != nil {
			if reset, err := time.Parse(time.RFC3339, *w.ResetsAt); err == nil {
				until := reset.Sub(t)
				if until > 0 && until <= time.Duration(st.BurnHoursBeforeReset)*time.Hour {
					burn = true
				}
			}
		}
	}
	switch {
	case quiet:
		return true, "quiet hours"
	case burn:
		return true, "weekly quota expires soon"
	}
	return false, "waiting for quiet hours"
}

func inQuietHours(start, end string, t time.Time) bool {
	s, ok1 := minutesOf(start)
	e, ok2 := minutesOf(end)
	if !ok1 || !ok2 || s == e {
		return false
	}
	m := t.Hour()*60 + t.Minute()
	if s < e {
		return m >= s && m < e
	}
	return m >= s || m < e // window crosses midnight
}

func minutesOf(hhmm string) (int, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}
