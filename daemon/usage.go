package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type UsageWindow struct {
	Name        string  `json:"name"`
	UsedPercent float64 `json:"usedPercent"`
	ResetsAt    *string `json:"resetsAt"`
}

type ProviderUsage struct {
	Provider  string        `json:"provider"`
	Available bool          `json:"available"`
	Error     string        `json:"error"`
	Windows   []UsageWindow `json:"windows"`
}

type Usage struct {
	Providers []ProviderUsage `json:"providers"`
	UpdatedAt string          `json:"updatedAt"`
}

// UsageService caches quota readings for a minute.
type UsageService struct {
	mu     sync.Mutex
	cached Usage
	at     time.Time
}

func NewUsageService() *UsageService { return &UsageService{} }

func (u *UsageService) Get() Usage {
	u.mu.Lock()
	defer u.mu.Unlock()
	if time.Since(u.at) < time.Minute && u.cached.Providers != nil {
		return u.cached
	}
	u.cached = Usage{
		Providers: []ProviderUsage{claudeUsage(), codexUsage(), grokUsage()},
		UpdatedAt: now(),
	}
	u.at = time.Now()
	return u.cached
}

func (u *UsageService) For(provider string) ProviderUsage {
	for _, p := range u.Get().Providers {
		if p.Provider == provider {
			return p
		}
	}
	return ProviderUsage{Provider: provider}
}

func failed(provider string, err error) ProviderUsage {
	return ProviderUsage{Provider: provider, Error: err.Error(), Windows: []UsageWindow{}}
}

// claudeUsage reads the same OAuth usage endpoint Claude Code uses for /usage.
func claudeUsage() ProviderUsage {
	raw, err := exec.Command("security", "find-generic-password", "-s", "Claude Code-credentials", "-w").Output()
	if err != nil {
		return failed("claude", errors.New("Claude Code login not found in Keychain"))
	}
	var cred struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw), &cred); err != nil || cred.ClaudeAiOauth.AccessToken == "" {
		return failed("claude", errors.New("cannot read Claude Code credentials"))
	}
	req, _ := http.NewRequest("GET", "https://api.anthropic.com/api/oauth/usage", nil)
	req.Header.Set("Authorization", "Bearer "+cred.ClaudeAiOauth.AccessToken)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return failed("claude", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return failed("claude", fmt.Errorf("usage endpoint returned %s (open Claude Code once to refresh the login)", resp.Status))
	}
	var body struct {
		Limits []struct {
			Group    string  `json:"group"`
			Percent  float64 `json:"percent"`
			ResetsAt *string `json:"resets_at"`
			Scope    *struct {
				Model *struct {
					DisplayName *string `json:"display_name"`
				} `json:"model"`
			} `json:"scope"`
		} `json:"limits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return failed("claude", err)
	}
	pu := ProviderUsage{Provider: "claude", Available: true, Windows: []UsageWindow{}}
	for _, l := range body.Limits {
		name := l.Group
		if l.Scope != nil && l.Scope.Model != nil && l.Scope.Model.DisplayName != nil {
			name += " · " + *l.Scope.Model.DisplayName
		}
		pu.Windows = append(pu.Windows, UsageWindow{Name: name, UsedPercent: l.Percent, ResetsAt: normalizeTime(l.ResetsAt)})
	}
	return pu
}

func normalizeTime(s *string) *string {
	if s == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, *s)
	if err != nil {
		return s
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

// codexUsage reads the newest rate_limits record Codex writes into its session logs.
func codexUsage() ProviderUsage {
	root := homePath(".codex", "sessions")
	var newest string
	var newestMod time.Time
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(newestMod) {
			newest, newestMod = p, info.ModTime()
		}
		return nil
	})
	if newest == "" {
		return failed("codex", errors.New("no Codex sessions found"))
	}
	f, err := os.Open(newest)
	if err != nil {
		return failed("codex", err)
	}
	defer f.Close()

	type window struct {
		UsedPercent   float64 `json:"used_percent"`
		WindowMinutes int     `json:"window_minutes"`
		ResetsAt      int64   `json:"resets_at"`
	}
	var last struct {
		Primary   *window `json:"primary"`
		Secondary *window `json:"secondary"`
	}
	found := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		i := bytes.Index(line, []byte(`"rate_limits":`))
		if i < 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line[i+len(`"rate_limits":`):]))
		if dec.Decode(&last) == nil && (last.Primary != nil || last.Secondary != nil) {
			found = true
		}
	}
	if !found {
		return failed("codex", errors.New("no rate limit data in the latest Codex session"))
	}
	pu := ProviderUsage{Provider: "codex", Available: true, Windows: []UsageWindow{}}
	for _, w := range []*window{last.Primary, last.Secondary} {
		if w == nil {
			continue
		}
		name := fmt.Sprintf("%dm", w.WindowMinutes)
		switch {
		case w.WindowMinutes <= 300:
			name = "session"
		case w.WindowMinutes >= 10080:
			name = "weekly"
		}
		reset := time.Unix(w.ResetsAt, 0).UTC()
		win := UsageWindow{Name: name, UsedPercent: w.UsedPercent}
		if time.Now().After(reset) {
			win.UsedPercent = 0 // the window has reset since Codex last wrote the log
		} else {
			r := reset.Format(time.RFC3339)
			win.ResetsAt = &r
		}
		pu.Windows = append(pu.Windows, win)
	}
	return pu
}

// grokUsage reads the billing endpoint the grok CLI uses, with its saved login.
func grokUsage() ProviderUsage {
	raw, err := os.ReadFile(homePath(".grok", "auth.json"))
	if err != nil {
		return failed("grok", errors.New("Grok login not found (run grok once to sign in)"))
	}
	var creds map[string]struct {
		Key      string `json:"key"`
		AuthMode string `json:"auth_mode"`
	}
	if err := json.Unmarshal(raw, &creds); err != nil {
		return failed("grok", errors.New("cannot read Grok credentials"))
	}
	cred, ok := creds["https://auth.x.ai::b1a00492-073a-47ea-816f-4c329264a828"]
	if !ok {
		cred = creds["https://accounts.x.ai/sign-in"]
	}
	if cred.Key == "" || cred.AuthMode == "api_key" {
		return failed("grok", errors.New("Grok uses an API key, which has no subscription quota"))
	}
	req, _ := http.NewRequest("GET", "https://cli-chat-proxy.grok.com/v1/billing?format=credits", nil)
	req.Header.Set("Authorization", "Bearer "+cred.Key)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return failed("grok", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return failed("grok", fmt.Errorf("billing endpoint returned %s (open grok once to refresh the login)", resp.Status))
	}
	var body struct {
		Config struct {
			CreditUsagePercent *float64 `json:"creditUsagePercent"`
			CurrentPeriod      struct {
				Type string  `json:"type"`
				End  *string `json:"end"`
			} `json:"currentPeriod"`
		} `json:"config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return failed("grok", err)
	}
	period := body.Config.CurrentPeriod
	name := strings.ToLower(strings.TrimPrefix(period.Type, "USAGE_PERIOD_TYPE_"))
	if name == "" {
		name = "subscription"
	}
	used := 0.0 // no percent yet means nothing used in this period
	if body.Config.CreditUsagePercent != nil {
		used = *body.Config.CreditUsagePercent
	}
	return ProviderUsage{Provider: "grok", Available: true, Windows: []UsageWindow{
		{Name: name, UsedPercent: used, ResetsAt: normalizeTime(period.End)},
	}}
}
