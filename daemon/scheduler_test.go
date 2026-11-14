package main

import (
	"testing"
	"time"
)

func TestInQuietHours(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 10, 28, h, m, 0, 0, time.Local) }
	cases := []struct {
		start, end string
		t          time.Time
		want       bool
	}{
		{"23:00", "07:00", at(23, 30), true},
		{"23:00", "07:00", at(3, 0), true},
		{"23:00", "07:00", at(7, 0), false},
		{"23:00", "07:00", at(12, 0), false},
		{"01:00", "05:00", at(2, 0), true},
		{"01:00", "05:00", at(6, 0), false},
		{"bad", "05:00", at(2, 0), false},
	}
	for _, c := range cases {
		if got := inQuietHours(c.start, c.end, c.t); got != c.want {
			t.Errorf("inQuietHours(%s, %s, %s) = %v, want %v", c.start, c.end, c.t.Format("15:04"), got, c.want)
		}
	}
}

func TestJoinURL(t *testing.T) {
	cases := map[[2]string]string{
		{"http://127.0.0.1:5/", ""}:          "http://127.0.0.1:5/",
		{"http://127.0.0.1:5/", "/settings"}: "http://127.0.0.1:5/settings",
		{"http://127.0.0.1:5", "a/b"}:        "http://127.0.0.1:5/a/b",
	}
	for in, want := range cases {
		if got := joinURL(in[0], in[1]); got != want {
			t.Errorf("joinURL(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestResolveChoice(t *testing.T) {
	st := defaultSettings()
	st.Defaults = AgentChoice{Provider: "claude", Model: "opus", Effort: "high"}
	if got := resolveChoice(Card{}, st); got != st.Defaults {
		t.Errorf("empty card should use defaults, got %+v", got)
	}
	got := resolveChoice(Card{Provider: "codex", Effort: "low"}, st)
	if got.Provider != "codex" || got.Model != "" || got.Effort != "low" {
		t.Errorf("card provider must not inherit another provider's model, got %+v", got)
	}
}

func TestSessionAllows(t *testing.T) {
	at := func(day, h, m int) time.Time { return time.Date(2026, 11, day, h, m, 0, 0, time.Local) }
	win := func(reset time.Time) UsageWindow {
		r := reset.UTC().Format(time.RFC3339)
		return UsageWindow{Name: "session", ResetsAt: &r}
	}
	closed := UsageWindow{Name: "session"}
	cases := []struct {
		name string
		w    UsageWindow
		t    time.Time
		want bool
	}{
		{"no window, 23:00 opens one until 04:00", closed, at(13, 23, 0), true},
		{"no window, 01:50 opens one until 06:50", closed, at(14, 1, 50), true},
		{"no window, 01:51 would reset after 06:50", closed, at(14, 1, 51), false},
		{"no window, 04:00 would reset at 09:00", closed, at(14, 4, 0), false},
		{"open until 04:00, 02:30 has runway", win(at(14, 4, 0)), at(14, 2, 30), true},
		{"open until 04:00, 03:00 too close to reset", win(at(14, 4, 0)), at(14, 3, 0), false},
		{"open until 06:50, 05:40 still fits", win(at(14, 6, 50)), at(14, 5, 40), true},
		{"open until 06:55, resets inside the margin", win(at(14, 6, 55)), at(14, 3, 0), false},
		{"open until 09:00 (opened after 02:00)", win(at(14, 9, 0)), at(14, 5, 0), false},
		{"stale reset time counts as no window", win(at(13, 20, 0)), at(13, 23, 0), true},
		{"daytime: 14:00 window resets long before tomorrow 07:00", closed, at(13, 14, 0), true},
	}
	for _, c := range cases {
		if got, why := sessionAllows(c.w, "07:00", c.t); got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, why, c.want)
		}
	}
}

func TestQuotaAllowsWeeklyCap(t *testing.T) {
	st := defaultSettings()
	night := time.Date(2026, 11, 13, 23, 0, 0, 0, time.Local)
	far := night.Add(5 * 24 * time.Hour).UTC().Format(time.RFC3339)
	soon := night.Add(3 * time.Hour).UTC().Format(time.RFC3339)
	weekly := func(pct float64, reset string) []UsageWindow {
		return []UsageWindow{{Name: "session"}, {Name: "weekly", UsedPercent: pct, ResetsAt: &reset}}
	}
	if ok, _ := quotaAllows("claude", weekly(60, far), st, true, false, night); !ok {
		t.Error("60% weekly should be allowed")
	}
	if ok, _ := quotaAllows("claude", weekly(75, far), st, true, false, night); ok {
		t.Error("75% weekly should stop Claude at night")
	}
	if ok, _ := quotaAllows("codex", weekly(75, far), st, true, false, night); !ok {
		t.Error("the cap is for Claude only")
	}
	if ok, _ := quotaAllows("claude", weekly(75, soon), st, true, false, night); !ok {
		t.Error("burn hours before the weekly reset override the cap")
	}
}

func TestWindowsFor(t *testing.T) {
	ws := []UsageWindow{{Name: "session"}, {Name: "weekly", UsedPercent: 80}, {Name: "weekly · Fable", UsedPercent: 5}}
	names := func(ws []UsageWindow) string {
		s := ""
		for _, w := range ws {
			s += w.Name + ";"
		}
		return s
	}
	if got := names(windowsFor(ws, "claude-fable-5-2")); got != "session;weekly · Fable;" {
		t.Errorf("fable: %s", got)
	}
	if got := names(windowsFor(ws, "fable")); got != "session;weekly · Fable;" {
		t.Errorf("fable alias: %s", got)
	}
	if got := names(windowsFor(ws, "claude-opus-5-5")); got != "session;weekly;" {
		t.Errorf("opus: %s", got)
	}
	// Fable at night is not stopped by the general weekly cap (80% > 70%).
	st := defaultSettings()
	night := time.Date(2026, 11, 13, 23, 0, 0, 0, time.Local)
	if ok, why := quotaAllows("claude", windowsFor(ws, "claude-fable-5-2"), st, true, false, night); !ok {
		t.Errorf("fable should run: %s", why)
	}
	if ok, _ := quotaAllows("claude", windowsFor(ws, "claude-opus-5-5"), st, true, false, night); ok {
		t.Error("opus should be stopped by the weekly cap")
	}
}

func TestAfterReset(t *testing.T) {
	at := time.Date(2026, 11, 14, 21, 48, 0, 0, time.UTC)
	c := Card{StartAfter: at.Format(time.RFC3339)}
	cases := []struct {
		t           time.Time
		wait, shift bool
	}{
		{at.Add(-time.Minute), true, false},
		{at, false, true},
		{at.Add(4*time.Hour + 59*time.Minute), false, true},
		{at.Add(5 * time.Hour), false, false}, // window over: automatic again
	}
	for _, k := range cases {
		if w, s := afterReset(c, k.t); w != k.wait || s != k.shift {
			t.Errorf("afterReset at %s = %v,%v, want %v,%v", k.t.Format("15:04"), w, s, k.wait, k.shift)
		}
	}
	if w, s := afterReset(Card{}, at); w || s {
		t.Error("a card without StartAfter must be automatic")
	}
}

func TestResolveStartAfter(t *testing.T) {
	now := time.Date(2026, 11, 14, 18, 30, 0, 0, time.UTC)
	reset := now.Add(3*time.Hour + 17*time.Minute).Format(time.RFC3339)
	u := ProviderUsage{Windows: []UsageWindow{{Name: "session", UsedPercent: 82, ResetsAt: &reset}, {Name: "weekly", UsedPercent: 9, ResetsAt: &reset}}}
	got, _ := resolveStartAfter("reset", u, time.Time{}, now)
	if want := now.Add(3*time.Hour + 18*time.Minute).Format(time.RFC3339); got != want {
		t.Errorf("reset with open window = %s, want %s", got, want)
	}
	if got, _ := resolveStartAfter("reset", ProviderUsage{}, time.Time{}, now); got != now.Format(time.RFC3339) {
		t.Errorf("reset without open window = %s, want now", got)
	}
	pause := now.Add(4 * time.Hour)
	if got, _ := resolveStartAfter("reset", u, pause, now); got != pause.Format(time.RFC3339) {
		t.Errorf("a later limit pause must win, got %s", got)
	}
	if got, _ := resolveStartAfter("", u, time.Time{}, now); got != "" {
		t.Errorf("empty clears, got %s", got)
	}
	if _, err := resolveStartAfter("morgen", u, time.Time{}, now); err == nil {
		t.Error("garbage must be rejected")
	}
}

// The fresh window after the reset may run in the evening and past work start: 21:48 + 5 h.
func TestAfterResetRunsOutsideNightShift(t *testing.T) {
	st := defaultSettings()
	st.QuietHours.Start, st.QuietHours.End, st.WorkStart = "00:00", "05:00", "07:00"
	evening := time.Date(2026, 11, 14, 21, 48, 0, 0, time.Local)
	ws := []UsageWindow{{Name: "session", UsedPercent: 0}}
	if ok, _ := quotaAllows("claude", ws, st, false, false, evening); ok {
		t.Fatal("automatic cards wait for the night shift")
	}
	if ok, why := quotaAllows("claude", ws, st, true, true, evening); !ok {
		t.Errorf("a start-after-reset card in its fresh window must run, got %q", why)
	}
}
