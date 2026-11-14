package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A usage limit hit is not a failure of the card: the agent stopped because the subscription
// ran out. The card goes back to the queue and the provider is paused until the limit resets,
// so the next cards don't burn one by one against the same wall.

// limitError is returned by runAgent when the agent stopped on a usage limit.
type limitError struct {
	Provider string
	Session  string // the stopped session, to resume after the reset ("" = unknown)
	Until    time.Time
	Message  string
}

func (e *limitError) Error() string {
	return fmt.Sprintf("%s usage limit reached (%s)", e.Provider, e.Message)
}

func asLimit(err error) (*limitError, bool) {
	var le *limitError
	return le, errors.As(err, &le)
}

// limitLine finds the CLI's "you've hit your limit" message, e.g.
//
//	Claude: You've hit your 5-hour limit · resets 3am (Europe/Berlin)
//	Codex:  You've hit your usage limit. Upgrade to Pro (…) or try again at 3:05 AM.
var limitLine = regexp.MustCompile(`(?i)(you'?ve|you have) (hit|reached) your [^\n]{0,40}limit[^\n]*`)

// detectLimit looks for a limit message at the end of an agent's output.
func detectLimit(out string) (string, bool) {
	m := limitLine.FindAllString(tail(out, 3000), -1)
	if len(m) == 0 {
		return "", false
	}
	return strings.TrimSpace(m[len(m)-1]), true
}

var (
	// "resets 3am (Europe/Berlin)", "resets 3:30pm", "resets Nov 18, 9am (Europe/Berlin)"
	claudeReset = regexp.MustCompile(`(?i)resets (?:([a-z]{3})[a-z]* (\d{1,2}),? (?:at )?)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?:\s*\(([^)]+)\))?`)
	// "try again at 3:05 AM"
	codexReset = regexp.MustCompile(`(?i)try again at (\d{1,2})(?::(\d{2}))?\s*(am|pm)`)
)

// parseLimitReset reads the reset time out of a limit message. ok=false if it has none.
func parseLimitReset(msg string, now time.Time) (time.Time, bool) {
	if m := claudeReset.FindStringSubmatch(msg); m != nil {
		loc := now.Location()
		if m[6] != "" {
			if l, err := time.LoadLocation(m[6]); err == nil {
				loc = l
			}
		}
		h, ok := clock(m[3], m[4], m[5])
		if !ok {
			return time.Time{}, false
		}
		n := now.In(loc)
		if m[1] != "" {
			mon, err := time.Parse("Jan", strings.ToUpper(m[1][:1])+strings.ToLower(m[1][1:]))
			if err != nil {
				return time.Time{}, false
			}
			day, _ := strconv.Atoi(m[2])
			t := time.Date(n.Year(), mon.Month(), day, h/60, h%60, 0, 0, loc)
			if t.Before(n.Add(-24 * time.Hour)) {
				t = t.AddDate(1, 0, 0)
			}
			return t, true
		}
		return nextClock(n, h), true
	}
	if m := codexReset.FindStringSubmatch(msg); m != nil {
		h, ok := clock(m[1], m[2], m[3])
		if !ok {
			return time.Time{}, false
		}
		return nextClock(now, h), true
	}
	return time.Time{}, false
}

// clock turns "3", "05", "pm" into minutes after midnight.
func clock(hour, min, ampm string) (int, bool) {
	h, err := strconv.Atoi(hour)
	if err != nil || h < 1 || h > 12 {
		return 0, false
	}
	m := 0
	if min != "" {
		m, _ = strconv.Atoi(min)
	}
	h %= 12
	if strings.EqualFold(ampm, "pm") {
		h += 12
	}
	return h*60 + m, true
}

// nextClock returns the next time-of-day (minutes after midnight) at or after now.
func nextClock(now time.Time, minutes int) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), minutes/60, minutes%60, 0, 0, now.Location())
	if t.Before(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// limitUntil decides when a provider may be tried again after a limit message: the time in the
// message, else the latest reset of a nearly full window, else in an hour. A minute is added
// because the CLIs round reset times.
func limitUntil(msg string, u ProviderUsage, now time.Time) time.Time {
	if t, ok := parseLimitReset(msg, now); ok && t.After(now) {
		return t.Add(time.Minute)
	}
	var latest time.Time
	for _, w := range u.Windows {
		if r, ok := resetTime(w, now); ok && w.UsedPercent >= 90 && r.After(latest) {
			latest = r
		}
	}
	if !latest.IsZero() {
		return latest.Add(time.Minute)
	}
	return now.Add(time.Hour)
}

// effectivePause extends an active limit pause when the live quota reading resets later: the open
// 5-hour session window (a limit was hit, so it is the one to wait for), or any other window at
// >= 90 %. The CLI's message can name an earlier reset than the reading (seen: "resets 7:30pm"
// while the session window reset at 21:50); the later one wins.
func effectivePause(pause time.Time, u ProviderUsage, t time.Time) time.Time {
	if !pause.After(t) {
		return pause
	}
	for _, w := range u.Windows {
		if r, ok := resetTime(w, t); ok && (w.Name == "session" || w.UsedPercent >= 90) && r.Add(time.Minute).After(pause) {
			pause = r.Add(time.Minute)
		}
	}
	return pause
}

// ---- persisted pauses: provider → time its limit resets

func (s *Store) LimitPauses() map[string]time.Time {
	out := map[string]time.Time{}
	var data string
	if err := s.db.QueryRow("SELECT data FROM kv WHERE key = 'limits'").Scan(&data); err != nil {
		return out
	}
	_ = json.Unmarshal([]byte(data), &out)
	return out
}

func (s *Store) SetLimitPause(provider string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.LimitPauses()
	m[provider] = until
	b, _ := json.Marshal(m)
	_, err := s.db.Exec("INSERT INTO kv(key, data) VALUES('limits', ?) ON CONFLICT(key) DO UPDATE SET data = excluded.data", string(b))
	return err
}

// RequeueLimitFailures puts cards that failed on a usage limit (before Nightshift knew to wait)
// back into the queue.
func (s *Store) RequeueLimitFailures() error {
	cards, err := s.Cards()
	if err != nil {
		return err
	}
	for _, c := range cards {
		if c.Status != StatusNeedsYou || c.Failure == "" {
			continue
		}
		if _, ok := detectLimit(c.Failure); !ok {
			continue
		}
		if _, err := s.UpdateCard(c.ID, func(c *Card) error {
			c.Status, c.Failure = StatusQueue, ""
			c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Stopped on a usage limit, not a real failure. Queued again."})
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
