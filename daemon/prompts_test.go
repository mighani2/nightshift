package main

import (
	"strings"
	"testing"
)

func TestClaudeOptions(t *testing.T) {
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
		prompt, o := claudeOptions(Card{Delegate: c.mode}, c.choice, "base")
		if (o.Agents != "") != c.agents {
			t.Errorf("%s/%s: agents = %q", c.mode, c.choice.Provider, o.Agents)
		}
		if c.section == "" && prompt != "base" || c.section != "" && !strings.HasSuffix(prompt, c.section) {
			t.Errorf("%s/%s: wrong prompt %q", c.mode, c.choice.Provider, prompt)
		}
	}
}

func TestSubagentModel(t *testing.T) {
	cases := map[string]string{"": "", "inherit": "", "sonnet": "sonnet", "haiku": "haiku"}
	for in, want := range cases {
		_, o := claudeOptions(Card{SubagentModel: in}, AgentChoice{Provider: "claude"}, "")
		if o.SubagentModel != want {
			t.Errorf("%q: got %q, want %q", in, o.SubagentModel, want)
		}
		cmd := agentCommand(AgentChoice{Provider: "claude"}, ".", "p", o)
		has := false
		for _, e := range cmd.Env {
			has = has || e == "CLAUDE_CODE_SUBAGENT_MODEL="+want
		}
		if has != (want != "") {
			t.Errorf("%q: env set = %v", in, has)
		}
	}
	if _, o := claudeOptions(Card{SubagentModel: "sonnet"}, AgentChoice{Provider: "codex"}, ""); o.SubagentModel != "" {
		t.Error("codex must not get a subagent model")
	}
}

func TestBuildPromptAsksForNextSteps(t *testing.T) {
	for _, p := range []Project{{}, {Profile: &Profile{Kind: "web"}}} {
		out := buildPrompt(Card{Title: "t"}, p, "/wt", "")
		if !strings.Contains(out, `"nextSteps": [`) || !strings.Contains(out, "## nextSteps") {
			t.Errorf("profile=%v: prompt lacks nextSteps", p.Profile != nil)
		}
	}
}
