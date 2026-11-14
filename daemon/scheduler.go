package main

import (
	"errors"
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
	// "Run now" cards first, then cards a usage limit interrupted (they resume their session),
	// then board order.
	rank := func(c Card) int {
		switch {
		case c.RunNow:
			return 0
		case c.WaitingUntil != "":
			return 1
		}
		return 2
	}
	sort.SliceStable(queue, func(i, j int) bool { return rank(queue[i]) < rank(queue[j]) })

	for _, c := range queue {
		if s.runner.Active() >= max(st.MaxParallel, 1) {
			return
		}
		if !c.RunNow {
			if st.Paused || inReview >= st.MaxReview {
				continue
			}
			if !s.mayStart(c, st, time.Now()) {
				continue
			}
		}
		if err := s.runner.Start(c.ID); err != nil && err != errBusy {
			log.Printf("scheduler: start %s: %v", c.ID, err)
		}
	}
}

// mayStart checks every agent a card will use: the builder and, later in the run, the reviewer.
func (s *Scheduler) mayStart(c Card, st Settings, t time.Time) bool {
	wait, shift := afterReset(c, t)
	if wait {
		return false
	}
	builder := resolveChoice(c, st)
	agents := []AgentChoice{builder}
	if rv, ok := resolveReviewer(c, st); ok {
		agents = append(agents, rv)
	}
	for _, a := range agents {
		// The fresh window belongs to the builder's provider; the reviewer only skips the night shift.
		if ok, _ := s.allowed(a.Provider, a.Model, st, t, shift, shift && a.Provider == builder.Provider); !ok {
			return false
		}
	}
	return true
}

// afterReset reads a card's StartAfter: wait = not yet; shift = t lies in the 5-hour window that
// opens at StartAfter, which the card may use outside the night shift. Afterwards the card is
// automatic again, so it never runs into your next day.
func afterReset(c Card, t time.Time) (wait, shift bool) {
	at, err := time.Parse(time.RFC3339, c.StartAfter)
	if c.StartAfter == "" || err != nil {
		return false, false
	}
	if t.Before(at) {
		return true, false
	}
	return false, t.Before(at.Add(sessionWindow))
}

// resolveStartAfter turns a "startAfter" input into the stored value: "reset" = when the provider's
// open 5-hour window resets, or its usage-limit pause ends (the later one, plus a minute because the
// CLIs round reset times), else now. An RFC3339 time is kept, "" clears it.
func resolveStartAfter(in string, u ProviderUsage, pause, t time.Time) (string, error) {
	switch in {
	case "":
		return "", nil
	case "reset":
		at := t
		for _, w := range u.Windows {
			if r, ok := resetTime(w, t); ok && w.Name == "session" && r.After(at) {
				at = r.Add(time.Minute)
			}
		}
		if pause.After(at) {
			at = pause
		}
		return at.UTC().Format(time.RFC3339), nil
	}
	at, err := time.Parse(time.RFC3339, in)
	if err != nil {
		return "", errors.New(`startAfter must be "reset", an RFC3339 time or empty`)
	}
	return at.UTC().Format(time.RFC3339), nil
}

// Margins for the 5-hour window rule, see sessionAllows.
const (
	sessionWindow = 5 * time.Hour
	resetMargin   = 10 * time.Minute // reset times are rounded; stay clear of them
	minRunway     = 60 * time.Minute // a card needs this long before its window resets
)

// allowed reports whether a provider's model may be used now, and why. anyTime lets a
// "start after reset" card run outside the night shift; fresh waives the work-start rule for the
// 5-hour window that opened at its reset.
func (s *Scheduler) allowed(provider, model string, st Settings, t time.Time, anyTime, fresh bool) (bool, string) {
	// A run stopped on this provider's usage limit: wait for the reset the CLI announced, even
	// if the quota reading says otherwise (it lags, or failed, when the last limit was hit).
	u := s.usage.For(provider)
	pause := effectivePause(s.store.LimitPauses()[provider], u, t)
	if t.Before(pause) {
		return false, "usage limit reached, resumes " + pause.Local().Format("15:04")
	}
	// The 5-hour window that opens at that reset may be used even if it runs past work start:
	// otherwise the hours after a limit hit stay unused until the next night.
	afterLimit := fresh || (!pause.IsZero() && t.Before(pause.Add(sessionWindow)))

	quiet := anyTime || inQuietHours(st.QuietHours.Start, st.QuietHours.End, t)
	if !u.Available {
		// No quota data (e.g. a CLI not logged in): only use it during quiet hours.
		return quiet, "quiet hours, no quota data"
	}
	return quotaAllows(provider, windowsFor(u.Windows, model), st, quiet, afterLimit, t)
}

// windowsFor keeps the limits that apply to a model. A model with its own weekly limit
// ("weekly · Fable") is counted only against that one, not the general "weekly" limit.
// Other windows (the 5-hour session) apply to every model.
func windowsFor(windows []UsageWindow, model string) []UsageWindow {
	m := strings.ToLower(model)
	own := func(w UsageWindow) bool {
		_, scope, ok := strings.Cut(w.Name, " · ")
		return ok && m != "" && strings.Contains(m, strings.ToLower(scope))
	}
	hasOwn := false
	for _, w := range windows {
		if own(w) {
			hasOwn = true
		}
	}
	out := []UsageWindow{}
	for _, w := range windows {
		switch {
		case strings.Contains(w.Name, " · "):
			if own(w) {
				out = append(out, w)
			}
		case w.Name == "weekly" && hasOwn:
			// the model's own weekly limit replaces the general one
		default:
			out = append(out, w)
		}
	}
	return out
}

// afterLimit waives the work-start rule for the 5-hour window that opens when a limit resets.
func quotaAllows(provider string, windows []UsageWindow, st Settings, quiet, afterLimit bool, t time.Time) (bool, string) {
	burn := false
	weekly := 0.0
	for _, w := range windows {
		if w.UsedPercent >= 95 {
			return false, w.Name + " limit nearly used up"
		}
		if w.Name == "weekly" {
			weekly = w.UsedPercent
		}
		if reset, ok := resetTime(w, t); ok && strings.HasPrefix(w.Name, "weekly") &&
			reset.Sub(t) <= time.Duration(st.BurnHoursBeforeReset)*time.Hour {
			burn = true
		}
	}
	if !quiet && !burn {
		return false, "waiting for quiet hours"
	}
	for _, w := range windows {
		if w.Name == "session" && !afterLimit {
			if ok, why := sessionAllows(w, st.WorkStart, t); !ok {
				return false, why
			}
		}
	}
	// Claude's general weekly limit is shared with your daytime work (Opus); keep it for that.
	// Models with their own weekly limit (Fable) never see the general one here.
	if provider == "claude" && st.WeeklyCap > 0 && weekly >= float64(st.WeeklyCap) && !burn {
		return false, "Claude weekly limit above the night cap"
	}
	if quiet {
		return true, "quiet hours"
	}
	return true, "weekly quota expires soon"
}

// sessionAllows keeps the 5-hour limit full when you start work: every 5-hour window used here
// must reset by workStart. A card may start
//   - with no window open: only if a window opened now resets by workStart (so not after 01:50
//     for a 07:00 start);
//   - inside an open window: only if that window resets by workStart and at least minRunway
//     remains before it does. A request after the reset would open a new window.
func sessionAllows(w UsageWindow, workStart string, t time.Time) (bool, string) {
	work, ok := nextAt(workStart, t)
	if !ok {
		return true, ""
	}
	limit := work.Add(-resetMargin)
	reset, open := resetTime(w, t)
	if !open {
		if t.Add(sessionWindow).After(limit) {
			return false, "a new 5-hour window would not reset before work starts"
		}
		return true, ""
	}
	if reset.After(limit) {
		return false, "5-hour window resets after work starts"
	}
	if t.Add(minRunway).After(reset.Add(-resetMargin)) {
		return false, "5-hour window resets soon"
	}
	return true, ""
}

// resetTime returns when a window resets, if it is open (resets in the future).
func resetTime(w UsageWindow, t time.Time) (time.Time, bool) {
	if w.ResetsAt == nil {
		return time.Time{}, false
	}
	r, err := time.Parse(time.RFC3339, *w.ResetsAt)
	if err != nil || !r.After(t) {
		return time.Time{}, false
	}
	return r, true
}

// nextAt returns the next local time hh:mm after t.
func nextAt(hhmm string, t time.Time) (time.Time, bool) {
	m, ok := minutesOf(hhmm)
	if !ok {
		return time.Time{}, false
	}
	at := time.Date(t.Year(), t.Month(), t.Day(), m/60, m%60, 0, 0, t.Location())
	if !at.After(t) {
		at = at.AddDate(0, 0, 1)
	}
	return at, true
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
