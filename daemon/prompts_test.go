package main

import (
	"strings"
	"testing"
)

func TestWithRunner(t *testing.T) {
	claude := AgentChoice{Provider: "claude"}
	cases := []struct {
		mode    string
		choice  AgentChoice
		agents  bool
		section string
	}{
		{"", claude, true, delegateAuto},
		{"auto", claude, true, delegateAuto},
		{"on", claude, true, delegateOn},
		{"off", claude, false, ""},
		{"on", AgentChoice{Provider: "codex"}, false, ""},
	}
	for _, c := range cases {
		prompt, agents := withRunner(Card{Delegate: c.mode}, c.choice, "base")
		if (agents != "") != c.agents {
			t.Errorf("%s/%s: agents = %q", c.mode, c.choice.Provider, agents)
		}
		if c.section == "" && prompt != "base" || c.section != "" && !strings.HasSuffix(prompt, c.section) {
			t.Errorf("%s/%s: wrong prompt %q", c.mode, c.choice.Provider, prompt)
		}
	}
}
