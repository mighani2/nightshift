package main

import (
	"strings"
	"testing"
	"time"
)

func TestDetectLimit(t *testing.T) {
	claude := "01:21:11  You've hit your 5-hour limit · resets 3am (Europe/Berlin)\n01:21:11  ── success: 204 turns\nYou've hit your 5-hour limit · resets 3am (Europe/Berlin)\n→ exit status 1"
	if msg, ok := detectLimit(claude); !ok || msg != "You've hit your 5-hour limit · resets 3am (Europe/Berlin)" {
		t.Errorf("claude: %q %v", msg, ok)
	}
	codex := "ERROR: You've hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro) or try again at 3:05 AM."
	if _, ok := detectLimit(codex); !ok {
		t.Error("codex not detected")
	}
	if _, ok := detectLimit("npm ERR! rate limit of the registry\nexit status 1"); ok {
		t.Error("unrelated error detected as a limit")
	}
}

func TestParseLimitReset(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	now := time.Date(2026, 11, 14, 1, 21, 0, 0, berlin)
	cases := []struct {
		msg  string
		want time.Time
	}{
		{"You've hit your 5-hour limit · resets 3am (Europe/Berlin)", time.Date(2026, 11, 14, 3, 0, 0, 0, berlin)},
		{"You've hit your 5-hour limit · resets 1:30pm (Europe/Berlin)", time.Date(2026, 11, 14, 13, 30, 0, 0, berlin)},
		{"You've hit your 5-hour limit · resets 1am (Europe/Berlin)", time.Date(2026, 11, 15, 1, 0, 0, 0, berlin)},
		{"You've hit your weekly limit · resets Nov 18, 9am (Europe/Berlin)", time.Date(2026, 11, 18, 9, 0, 0, 0, berlin)},
		{"You've hit your usage limit. try again at 3:05 AM.", time.Date(2026, 11, 14, 3, 5, 0, 0, berlin)},
	}
	for _, c := range cases {
		got, ok := parseLimitReset(c.msg, now)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%q: got %s %v, want %s", c.msg, got, ok, c.want)
		}
	}
	if _, ok := parseLimitReset("You've hit your limit", now); ok {
		t.Error("no time should not parse")
	}
	// No time in the message and no full window: retry in an hour.
	if got := limitUntil("You've hit your limit", ProviderUsage{}, now); !got.Equal(now.Add(time.Hour)) {
		t.Errorf("fallback: %s", got)
	}
}

func TestAfterLimitWaivesWorkStart(t *testing.T) {
	st := defaultSettings()
	three := time.Date(2026, 11, 14, 3, 1, 0, 0, time.Local)
	ws := []UsageWindow{{Name: "session"}} // no open window: a new one would reset at 08:01
	if ok, _ := quotaAllows("claude", ws, st, true, false, three); ok {
		t.Error("work-start rule should refuse a window reaching past 07:00")
	}
	if ok, why := quotaAllows("claude", ws, st, true, true, three); !ok {
		t.Errorf("after a limit reset the window should be used: %s", why)
	}
}

func TestResumeArgs(t *testing.T) {
	join := func(c AgentChoice, o claudeOpts) string {
		return strings.Join(agentCommand(c, "/wt", "go on", o).Args, " ")
	}
	claude := join(AgentChoice{Provider: "claude"}, claudeOpts{Resume: "abc"})
	if !strings.Contains(claude, "--resume abc") || strings.Contains(claude, "--session-id") {
		t.Errorf("claude resume: %s", claude)
	}
	if got := join(AgentChoice{Provider: "claude"}, claudeOpts{SessionID: "new"}); !strings.Contains(got, "--session-id new") {
		t.Errorf("claude new: %s", got)
	}
	codex := join(AgentChoice{Provider: "codex", Model: "m"}, claudeOpts{Resume: "abc"})
	if codex != "codex exec resume --dangerously-bypass-approvals-and-sandbox -m m abc go on" {
		t.Errorf("codex resume: %s", codex)
	}
	if got := join(AgentChoice{Provider: "grok"}, claudeOpts{Resume: "abc"}); !strings.Contains(got, "-r abc") {
		t.Errorf("grok resume: %s", got)
	}
	out := "OpenAI Codex v0.9\n--------\nsession id: 01a1d70d-9a99-77e3-a40c-2ce74d176f08\n"
	if m := codexSession.FindStringSubmatch(out); m == nil || m[1] != "01a1d70d-9a99-77e3-a40c-2ce74d176f08" {
		t.Errorf("codex session id: %v", m)
	}
}
