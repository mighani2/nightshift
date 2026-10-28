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
