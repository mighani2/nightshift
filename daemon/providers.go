package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
)

type ModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ProviderInfo struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Models  []ModelInfo `json:"models"`
	Efforts []string    `json:"efforts"`
}

var effortOrder = []string{"low", "medium", "high", "xhigh", "max", "ultra"}

func homePath(parts ...string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(append([]string{home}, parts...)...)
}

// Providers lists models and effort levels. Codex and Grok come from the CLIs' own model caches,
// so new models show up without a Nightshift update.
func Providers() []ProviderInfo {
	return []ProviderInfo{
		{ID: "claude", Name: "Claude", Efforts: []string{"low", "medium", "high", "xhigh", "max"}, Models: []ModelInfo{
			{ID: "fable", Name: "Fable"}, {ID: "opus", Name: "Opus"}, {ID: "sonnet", Name: "Sonnet"}, {ID: "haiku", Name: "Haiku"},
		}},
		codexProvider(),
		grokProvider(),
	}
}

func codexProvider() ProviderInfo {
	p := ProviderInfo{ID: "codex", Name: "Codex", Models: []ModelInfo{}, Efforts: []string{"low", "medium", "high", "xhigh"}}
	var cache struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
			Levels      []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	b, err := os.ReadFile(homePath(".codex", "models_cache.json"))
	if err != nil || json.Unmarshal(b, &cache) != nil {
		return p
	}
	seen := map[string]bool{}
	for _, m := range cache.Models {
		if m.Visibility == "hide" {
			continue
		}
		name := m.DisplayName
		if name == "" {
			name = m.Slug
		}
		p.Models = append(p.Models, ModelInfo{ID: m.Slug, Name: name})
		for _, l := range m.Levels {
			seen[l.Effort] = true
		}
	}
	if len(seen) > 0 {
		p.Efforts = ordered(seen)
	}
	return p
}

func grokProvider() ProviderInfo {
	p := ProviderInfo{ID: "grok", Name: "Grok", Models: []ModelInfo{}, Efforts: []string{"low", "medium", "high", "xhigh"}}
	var cache struct {
		Models map[string]struct {
			Info struct {
				Name string `json:"name"`
			} `json:"info"`
		} `json:"models"`
	}
	b, err := os.ReadFile(homePath(".grok", "models_cache.json"))
	if err != nil || json.Unmarshal(b, &cache) != nil {
		return p
	}
	for id, m := range cache.Models {
		name := m.Info.Name
		if name == "" {
			name = id
		}
		p.Models = append(p.Models, ModelInfo{ID: id, Name: name})
	}
	sort.Slice(p.Models, func(i, j int) bool { return p.Models[i].ID > p.Models[j].ID })
	return p
}

func ordered(set map[string]bool) []string {
	out := []string{}
	for _, e := range effortOrder {
		if set[e] {
			out = append(out, e)
		}
	}
	return out
}

var tomlModel = regexp.MustCompile(`(?m)^model\s*=\s*"([^"]+)"`)

func codexDefaultModel() string {
	b, err := os.ReadFile(homePath(".codex", "config.toml"))
	if err == nil {
		if m := tomlModel.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// agentCommand builds the headless CLI invocation for one agent run inside dir.
func agentCommand(choice AgentChoice, dir, prompt string) *exec.Cmd {
	var args []string
	var name string
	switch choice.Provider {
	case "codex":
		name = "codex"
		args = []string{"exec", "--dangerously-bypass-approvals-and-sandbox", "-C", dir}
		if choice.Model != "" {
			args = append(args, "-m", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "-c", "model_reasoning_effort="+choice.Effort)
		}
		args = append(args, prompt)
	case "grok":
		name = "grok"
		args = []string{"-p", prompt, "--always-approve", "--cwd", dir}
		if choice.Model != "" {
			args = append(args, "-m", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "--reasoning-effort", choice.Effort)
		}
	default:
		name = "claude"
		args = []string{"-p", prompt, "--dangerously-skip-permissions", "--output-format", "text"}
		if choice.Model != "" {
			args = append(args, "--model", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "--effort", choice.Effort)
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	return cmd
}

// resolveChoice fills empty card fields from the settings defaults.
func resolveChoice(c Card, st Settings) AgentChoice {
	ch := AgentChoice{Provider: c.Provider, Model: c.Model, Effort: c.Effort}
	if ch.Provider == "" {
		ch.Provider = st.Defaults.Provider
		if ch.Model == "" {
			ch.Model = st.Defaults.Model
		}
		if ch.Effort == "" {
			ch.Effort = st.Defaults.Effort
		}
	}
	return ch
}
