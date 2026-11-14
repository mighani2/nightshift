package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type ModelInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts"` // levels this model supports; empty = the provider's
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
		{ID: "claude", Name: "Claude", Efforts: []string{"low", "medium", "high", "xhigh", "max"}, Models: claudeModels()},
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
		levels := map[string]bool{}
		for _, l := range m.Levels {
			seen[l.Effort] = true
			levels[l.Effort] = true
		}
		p.Models = append(p.Models, ModelInfo{ID: m.Slug, Name: name, Efforts: ordered(levels)})
	}
	if len(seen) > 0 {
		p.Efforts = ordered(seen)
	}
	return p
}

var claudeModelCache struct {
	sync.Mutex
	models []ModelInfo
	at     time.Time
}

// claudeModels lists the newest model of each Claude family (Fable, Opus, Sonnet, Haiku) with its
// full version id, from the Anthropic models endpoint. Cached for an hour; aliases if it fails.
func claudeModels() []ModelInfo {
	c := &claudeModelCache
	c.Lock()
	defer c.Unlock()
	if c.models != nil && time.Since(c.at) < time.Hour {
		return c.models
	}
	models, err := fetchClaudeModels()
	if err != nil {
		log.Println("claude models:", err)
		if c.models != nil {
			return c.models
		}
		return []ModelInfo{{ID: "fable", Name: "Fable (latest)"}, {ID: "opus", Name: "Opus (latest)"},
			{ID: "sonnet", Name: "Sonnet (latest)"}, {ID: "haiku", Name: "Haiku (latest)"}}
	}
	c.models, c.at = models, time.Now()
	return models
}

func fetchClaudeModels() ([]ModelInfo, error) {
	req, err := claudeRequest("https://api.anthropic.com/v1/models?limit=100")
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("models endpoint returned %s", resp.Status)
	}
	var body struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			CreatedAt   string `json:"created_at"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	sort.SliceStable(body.Data, func(i, j int) bool { return body.Data[i].CreatedAt > body.Data[j].CreatedAt })
	family := map[string]bool{}
	out := []ModelInfo{}
	for _, m := range body.Data {
		parts := strings.Split(m.ID, "-") // claude-<family>-<version>
		if len(parts) < 3 || parts[0] != "claude" || family[parts[1]] {
			continue
		}
		family[parts[1]] = true
		out = append(out, ModelInfo{ID: m.ID, Name: strings.TrimPrefix(m.DisplayName, "Claude ")})
	}
	if len(out) == 0 {
		return nil, errors.New("no models")
	}
	// Fable first, then Opus, Sonnet, Haiku.
	rank := map[string]int{"fable": 0, "opus": 1, "sonnet": 2, "haiku": 3}
	sort.SliceStable(out, func(i, j int) bool {
		fi, fj := strings.Split(out[i].ID, "-")[1], strings.Split(out[j].ID, "-")[1]
		ri, ok := rank[fi]
		if !ok {
			ri = 9
		}
		rj, ok := rank[fj]
		if !ok {
			rj = 9
		}
		return ri < rj
	})
	return out, nil
}

func grokProvider() ProviderInfo {
	p := ProviderInfo{ID: "grok", Name: "Grok", Models: []ModelInfo{}, Efforts: []string{"low", "medium", "high", "xhigh"}}
	var cache struct {
		Models map[string]struct {
			Info struct {
				Name    string `json:"name"`
				Efforts []struct {
					Value string `json:"value"`
				} `json:"reasoning_efforts"`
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
		levels := map[string]bool{}
		for _, e := range m.Info.Efforts {
			levels[e.Value] = true
		}
		p.Models = append(p.Models, ModelInfo{ID: id, Name: name, Efforts: ordered(levels)})
	}
	// Newest first; "grok-4.7" before its variants like "grok-4.7-build-fast".
	sort.Slice(p.Models, func(i, j int) bool {
		a, b := p.Models[i].ID, p.Models[j].ID
		if strings.HasPrefix(b, a) || strings.HasPrefix(a, b) {
			return len(a) < len(b)
		}
		return a > b
	})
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
// opts.Agents and opts.SubagentModel only apply to Claude; the session fields to every provider.
func agentCommand(choice AgentChoice, dir, prompt string, opts claudeOpts) *exec.Cmd {
	var args []string
	var name string
	switch choice.Provider {
	case "codex":
		name = "codex"
		args = []string{"exec"}
		if opts.Resume != "" {
			args = append(args, "resume") // runs in cmd.Dir; resume has no -C
		}
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
		if opts.Resume == "" {
			args = append(args, "-C", dir)
			// resume has no --add-dir; the sandbox is bypassed anyway, so it only names the folders.
			args = append(args, addDirArgs(opts.AddDirs)...)
		}
		if choice.Model != "" {
			args = append(args, "-m", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "-c", "model_reasoning_effort="+choice.Effort)
		}
		if opts.Resume != "" {
			args = append(args, opts.Resume)
		}
		args = append(args, prompt)
	case "grok":
		name = "grok"
		args = []string{"-p", prompt, "--always-approve", "--cwd", dir}
		args = append(args, addDirArgs(opts.AddDirs)...)
		if choice.Model != "" {
			args = append(args, "-m", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "--reasoning-effort", choice.Effort)
		}
		args = append(args, sessionArgs(opts, "-r", "-s")...)
	default:
		name = "claude"
		// stream-json (needs --verbose) lets the run log show progress, see claudeLog.
		args = []string{"-p", prompt, "--dangerously-skip-permissions", "--output-format", "stream-json", "--verbose"}
		args = append(args, addDirArgs(opts.AddDirs)...)
		if choice.Model != "" {
			args = append(args, "--model", choice.Model)
		}
		if choice.Effort != "" {
			args = append(args, "--effort", choice.Effort)
		}
		if opts.Agents != "" {
			args = append(args, "--agents", opts.Agents)
		}
		args = append(args, sessionArgs(opts, "--resume", "--session-id")...)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if name == "claude" && opts.SubagentModel != "" {
		cmd.Env = append(os.Environ(), "CLAUDE_CODE_SUBAGENT_MODEL="+opts.SubagentModel)
	}
	return cmd
}

// addDirArgs repeats --add-dir per folder; all three CLIs accept it that way.
func addDirArgs(dirs []string) []string {
	var args []string
	for _, d := range dirs {
		args = append(args, "--add-dir", d)
	}
	return args
}

// sessionArgs resumes opts.Resume, or names the new session opts.SessionID.
func sessionArgs(opts claudeOpts, resumeFlag, idFlag string) []string {
	switch {
	case opts.Resume != "":
		return []string{resumeFlag, opts.Resume}
	case opts.SessionID != "":
		return []string{idFlag, opts.SessionID}
	}
	return nil
}

// codexSession reads the session id Codex prints at the top of `codex exec`.
var codexSession = regexp.MustCompile(`(?m)^session id: ([0-9a-fA-F-]{36})`)

// resolveReviewer returns the card's reviewer and whether there is one.
func resolveReviewer(c Card, st Settings) (AgentChoice, bool) {
	if c.Kind == KindTask {
		return AgentChoice{}, false // tasks have no code to review
	}
	if c.Reviewer != nil {
		return *c.Reviewer, c.Reviewer.Provider != ""
	}
	return st.Reviewer.AgentChoice, st.Reviewer.Enabled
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
