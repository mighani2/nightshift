package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type API struct {
	store   *Store
	runner  *Runner
	usage   *UsageService
	token   string
	dataDir string
}

var allowedOrigins = map[string]bool{
	"tauri://localhost":       true,
	"http://tauri.localhost":  true,
	"https://tauri.localhost": true,
	"http://localhost:1420":   true,
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "name": computerName()})
	})

	mux.HandleFunc("GET /api/cards", a.listCards)
	mux.HandleFunc("POST /api/cards", a.createCard)
	mux.HandleFunc("PATCH /api/cards/{id}", a.patchCard)
	mux.HandleFunc("DELETE /api/cards/{id}", a.deleteCard)
	mux.HandleFunc("POST /api/cards/{id}/move", a.moveCard)
	mux.HandleFunc("POST /api/cards/{id}/answer", a.answer)
	mux.HandleFunc("POST /api/cards/{id}/send-back", a.answer)
	mux.HandleFunc("POST /api/cards/{id}/approve", a.approve)
	mux.HandleFunc("POST /api/cards/{id}/retry", a.retry)
	mux.HandleFunc("POST /api/cards/{id}/preview", a.preview)
	mux.HandleFunc("POST /api/cards/{id}/open-app", a.openApp)
	mux.HandleFunc("GET /api/cards/{id}/runs", a.runs)
	mux.HandleFunc("GET /api/runs/{id}/log", a.runLog)
	mux.HandleFunc("GET /api/files/{runId}/{name}", a.file)

	mux.HandleFunc("GET /api/projects", a.listProjects)
	mux.HandleFunc("POST /api/projects", a.createProject)
	mux.HandleFunc("PATCH /api/projects/{id}", a.patchProject)
	mux.HandleFunc("DELETE /api/projects/{id}", a.deleteProject)

	mux.HandleFunc("GET /api/usage", a.getUsage)
	mux.HandleFunc("GET /api/providers", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, Providers()) })
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.store.Settings()) })
	mux.HandleFunc("PUT /api/settings", a.putSettings)

	return a.middleware(mux)
}

// middleware: CORS for the Tauri app only, and the shared token on every request except health.
// The token header forces a CORS preflight, so other websites can't drive the daemon.
func (a *API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			if !allowedOrigins[origin] {
				httpError(w, http.StatusForbidden, "origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Nightshift-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path != "/api/health" {
			got := r.Header.Get("X-Nightshift-Token")
			if got == "" && strings.HasPrefix(r.URL.Path, "/api/files/") {
				got = r.URL.Query().Get("token")
			}
			remote := a.store.Settings().RemoteAccess && fromOwnerDevice(r)
			if !remote && subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) != 1 {
				httpError(w, http.StatusUnauthorized, "missing or wrong token")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- cards

func (a *API) listCards(w http.ResponseWriter, r *http.Request) {
	cards, err := a.store.Cards()
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	if ref := r.URL.Query().Get("externalRef"); ref != "" {
		mine := []Card{}
		for _, c := range cards {
			if c.ExternalRef == ref {
				mine = append(mine, c)
			}
		}
		cards = mine
	}
	writeJSON(w, cards)
}

func (a *API) createCard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID     string       `json:"projectId"`
		Title         string       `json:"title"`
		Body          string       `json:"body"`
		Provider      string       `json:"provider"`
		Model         string       `json:"model"`
		Effort        string       `json:"effort"`
		Reviewer      *AgentChoice `json:"reviewer"`
		Delegate      string       `json:"delegate"`
		SubagentModel string       `json:"subagentModel"`
		Status        string       `json:"status"`
		RunNow        bool         `json:"runNow"`
		// StartAfter: "reset" (after the builder's 5-hour window resets), an RFC3339 time, or "".
		StartAfter string `json:"startAfter"`
		// KeepDefaults: don't make this card's choices the new-card form's defaults (CLI cards).
		KeepDefaults bool `json:"keepDefaults"`
		// Task cards, see Card.Kind.
		Kind        string   `json:"kind"`
		Cwd         string   `json:"cwd"`
		AddDirs     []string `json:"addDirs"`
		Check       string   `json:"check"`
		ResultPath  string   `json:"resultPath"`
		ExternalRef string   `json:"externalRef"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		httpError(w, 400, "title is required")
		return
	}
	project, err := a.store.Project(in.ProjectID)
	if err != nil {
		httpError(w, 400, "unknown project")
		return
	}
	task, err := taskFields(project, in.Kind, in.Cwd, in.AddDirs, in.Check, in.ResultPath)
	if err != nil {
		httpError(w, 400, err.Error())
		return
	}
	if in.Status != StatusInbox && in.Status != StatusQueue {
		in.Status = StatusInbox
	}
	if !validProvider(in.Provider) || (in.Reviewer != nil && !validProvider(in.Reviewer.Provider)) {
		httpError(w, 400, "unknown provider")
		return
	}
	if !validDelegate(in.Delegate) {
		httpError(w, 400, "delegate must be off, on or auto")
		return
	}
	if !validSubagentModel(in.SubagentModel) {
		httpError(w, 400, "subagentModel must be inherit, sonnet or haiku")
		return
	}
	// Every card stores its own builder and reviewer; missing ones come from the last card.
	st := a.store.Settings()
	card := Card{ProjectID: in.ProjectID, Title: strings.TrimSpace(in.Title), Body: in.Body,
		Provider: in.Provider, Model: in.Model, Effort: in.Effort, Status: in.Status, RunNow: in.RunNow, Delegate: in.Delegate, SubagentModel: in.SubagentModel,
		Kind: task.Kind, Cwd: task.Cwd, AddDirs: task.AddDirs, Check: task.Check, ResultPath: task.ResultPath,
		ExternalRef: strings.TrimSpace(in.ExternalRef)}
	builder := resolveChoice(card, st)
	card.Provider, card.Model, card.Effort = builder.Provider, builder.Model, builder.Effort
	if card.StartAfter, err = a.startAfter(in.StartAfter, card.Provider); err != nil {
		httpError(w, 400, err.Error())
		return
	}
	if in.Reviewer != nil {
		card.Reviewer = in.Reviewer
	} else {
		rv, ok := resolveReviewer(card, st)
		if !ok {
			rv = AgentChoice{}
		}
		card.Reviewer = &rv
	}
	st.Defaults = builder
	st.Delegate = card.Delegate
	st.SubagentModel = card.SubagentModel
	if card.Reviewer.Provider != "" {
		st.Reviewer.AgentChoice = *card.Reviewer
	}
	st.Reviewer.Enabled = card.Reviewer.Provider != ""
	if !in.KeepDefaults {
		if err := a.store.SaveSettings(st); err != nil {
			httpError(w, 500, err.Error())
			return
		}
	}
	c, err := a.store.CreateCard(card)
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, c)
}

// taskFields validates a task card's fields and normalises them: cwd relative to the project,
// addDirs absolute. A code card ("" kind) may not set them.
func taskFields(project Project, kind, cwd string, addDirs []string, check, resultPath string) (Card, error) {
	var c Card
	switch kind {
	case "":
		if cwd != "" || len(addDirs) > 0 || check != "" || resultPath != "" {
			return c, errors.New("cwd, addDirs, check and resultPath need kind \"task\"")
		}
		return c, nil
	case KindTask:
	default:
		return c, errors.New("kind must be empty or \"task\"")
	}
	rel, err := relInside(project.Path, cwd)
	if err != nil {
		return c, err
	}
	c.Kind, c.Cwd, c.Check = KindTask, rel, strings.TrimSpace(check)
	c.ResultPath = expandHome(strings.TrimSpace(resultPath))
	for _, d := range addDirs {
		d = expandHome(strings.TrimSpace(d))
		if !filepath.IsAbs(d) {
			return c, fmt.Errorf("addDirs must be absolute paths: %s", d)
		}
		c.AddDirs = append(c.AddDirs, filepath.Clean(d))
	}
	return c, nil
}

func (a *API) patchCard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title         *string      `json:"title"`
		Body          *string      `json:"body"`
		ProjectID     *string      `json:"projectId"`
		Provider      *string      `json:"provider"`
		Model         *string      `json:"model"`
		Effort        *string      `json:"effort"`
		Reviewer      *AgentChoice `json:"reviewer"`
		Delegate      *string      `json:"delegate"`
		SubagentModel *string      `json:"subagentModel"`
		RunNow        *bool        `json:"runNow"`
		StartAfter    *string      `json:"startAfter"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if (in.Provider != nil && !validProvider(*in.Provider)) || (in.Reviewer != nil && !validProvider(in.Reviewer.Provider)) {
		httpError(w, 400, "unknown provider")
		return
	}
	if in.Delegate != nil && !validDelegate(*in.Delegate) {
		httpError(w, 400, "delegate must be off, on or auto")
		return
	}
	if in.SubagentModel != nil && !validSubagentModel(*in.SubagentModel) {
		httpError(w, 400, "subagentModel must be inherit, sonnet or haiku")
		return
	}
	if in.ProjectID != nil {
		if _, err := a.store.Project(*in.ProjectID); err != nil {
			httpError(w, 400, "unknown project")
			return
		}
	}
	a.update(w, r.PathValue("id"), func(c *Card) error {
		if in.ProjectID != nil && *in.ProjectID != c.ProjectID && c.Branch != "" {
			return errors.New("the card already has work in its project; create a new card instead")
		}
		set(&c.Title, in.Title)
		set(&c.Body, in.Body)
		set(&c.ProjectID, in.ProjectID)
		set(&c.Provider, in.Provider)
		set(&c.Model, in.Model)
		set(&c.Effort, in.Effort)
		if in.Reviewer != nil {
			c.Reviewer = in.Reviewer
		}
		set(&c.Delegate, in.Delegate)
		set(&c.SubagentModel, in.SubagentModel)
		if in.RunNow != nil {
			c.RunNow = *in.RunNow
		}
		if in.StartAfter != nil {
			v, err := a.startAfter(*in.StartAfter, c.Provider)
			if err != nil {
				return err
			}
			c.StartAfter = v
		}
		return nil
	})
}

// startAfter resolves a card's "startAfter" input against the provider's quota right now.
func (a *API) startAfter(in, provider string) (string, error) {
	if provider == "" {
		provider = a.store.Settings().Defaults.Provider
	}
	u, now := a.usage.For(provider), time.Now()
	return resolveStartAfter(strings.TrimSpace(in), u, effectivePause(a.store.LimitPauses()[provider], u, now), now)
}

func (a *API) deleteCard(w http.ResponseWriter, r *http.Request) {
	c, err := a.store.Card(r.PathValue("id"))
	if err != nil {
		httpError(w, 404, "card not found")
		return
	}
	if a.runner.IsActive(c.ID) {
		httpError(w, 409, "the card is running")
		return
	}
	a.runner.Discard(c)
	if err := a.store.DeleteCard(c.ID); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	ok(w)
}

// moveCard: the user may only move cards between inbox and queue, and archive to / restore from done.
func (a *API) moveCard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status   string  `json:"status"`
		Position float64 `json:"position"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if a.runner.IsActive(id) {
		httpError(w, 409, "the card is running")
		return
	}
	var discard bool
	c, err := a.store.UpdateCard(id, func(c *Card) error {
		movable := map[string]bool{StatusInbox: true, StatusQueue: true, StatusDone: true}
		if !movable[in.Status] {
			return errors.New("cards can only be moved to Inbox, Queue or Done")
		}
		if c.Status == StatusRunning {
			return errors.New("the card is running")
		}
		discard = in.Status == StatusDone && c.Status != StatusDone && c.Branch != ""
		c.Status, c.Position = in.Status, in.Position
		if in.Status != StatusDone {
			c.Failure, c.Question = "", ""
		}
		return nil
	})
	if err != nil {
		cardError(w, err)
		return
	}
	if discard {
		// Archived without shipping: drop the unmerged work.
		a.runner.Discard(c)
		c, _ = a.store.UpdateCard(id, func(c *Card) error {
			c.Branch = ""
			c.Notes = append(c.Notes, Note{At: now(), From: "you", Text: "Moved to Done without shipping."})
			return nil
		})
	}
	writeJSON(w, c)
}

// answer handles both "answer a question" and "send back with feedback": add a note, queue again.
func (a *API) answer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		httpError(w, 400, "text is required")
		return
	}
	id := r.PathValue("id")
	a.runner.StopPreview(id)
	a.update(w, id, func(c *Card) error {
		if c.Status != StatusNeedsYou && c.Status != StatusReview {
			return errors.New("the card isn't waiting for you")
		}
		c.Notes = append(c.Notes, Note{At: now(), From: "you", Text: strings.TrimSpace(in.Text)})
		c.Status, c.Question, c.Failure = StatusQueue, "", ""
		return nil
	})
}

func (a *API) approve(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, err := a.store.Card(id)
	if err != nil {
		httpError(w, 404, "card not found")
		return
	}
	if c.Status != StatusReview {
		httpError(w, 409, "only cards in Review can be approved")
		return
	}
	a.runner.StopPreview(id)
	if _, err := a.store.UpdateCard(id, func(c *Card) error {
		c.Notes = append(c.Notes, Note{At: now(), From: "you", Text: "Approved."})
		return nil
	}); err != nil {
		cardError(w, err)
		return
	}
	if err := a.runner.Ship(id); err != nil {
		httpError(w, 409, err.Error())
		return
	}
	c, _ = a.store.Card(id)
	writeJSON(w, c)
}

// getUsage adds the limit pauses to the quota readings.
func (a *API) getUsage(w http.ResponseWriter, r *http.Request) {
	u := a.usage.Get()
	pauses := a.store.LimitPauses()
	ps := make([]ProviderUsage, len(u.Providers))
	for i, p := range u.Providers {
		if t, ok := pauses[p.Provider]; ok && t.After(time.Now()) {
			t = effectivePause(t, p, time.Now())
			s := t.UTC().Format(time.RFC3339)
			p.PausedUntil = &s
		}
		ps[i] = p
	}
	u.Providers = ps
	writeJSON(w, u)
}

func (a *API) retry(w http.ResponseWriter, r *http.Request) {
	a.update(w, r.PathValue("id"), func(c *Card) error {
		if c.Status != StatusNeedsYou {
			return errors.New("only failed cards can be retried")
		}
		c.Status, c.Failure, c.Question = StatusQueue, "", ""
		c.Notes = append(c.Notes, Note{At: now(), From: "you", Text: "Retry."})
		return nil
	})
}

func (a *API) preview(w http.ResponseWriter, r *http.Request) {
	c, err := a.store.Card(r.PathValue("id"))
	if err != nil {
		httpError(w, 404, "card not found")
		return
	}
	url, err := a.runner.Preview(c)
	if err != nil {
		httpError(w, 409, err.Error())
		return
	}
	writeJSON(w, map[string]string{"url": url})
}

func (a *API) openApp(w http.ResponseWriter, r *http.Request) {
	c, err := a.store.Card(r.PathValue("id"))
	if err != nil {
		httpError(w, 404, "card not found")
		return
	}
	if c.AppPath == "" {
		httpError(w, 409, "this card has no built app")
		return
	}
	if _, err := os.Stat(c.AppPath); err != nil {
		httpError(w, 409, "the built app no longer exists")
		return
	}
	if out, err := exec.Command("open", c.AppPath).CombinedOutput(); err != nil {
		httpError(w, 500, string(out))
		return
	}
	ok(w)
}

func (a *API) runs(w http.ResponseWriter, r *http.Request) {
	runs, err := a.store.Runs(r.PathValue("id"))
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, runs)
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func (a *API) runLog(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !safeName.MatchString(id) || !a.store.RunExists(id) {
		httpError(w, 404, "run not found")
		return
	}
	b, err := os.ReadFile(filepath.Join(a.dataDir, "runs", id, "log.txt"))
	if err != nil {
		b = []byte("(no output yet)")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(b)
}

func (a *API) file(w http.ResponseWriter, r *http.Request) {
	runID, name := r.PathValue("runId"), r.PathValue("name")
	if !safeName.MatchString(runID) || !safeName.MatchString(name) || !strings.HasSuffix(name, ".png") {
		httpError(w, 404, "not found")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(a.dataDir, "runs", runID, name))
}

func (a *API) update(w http.ResponseWriter, id string, fn func(*Card) error) {
	if a.runner.IsActive(id) {
		httpError(w, 409, "the card is running")
		return
	}
	c, err := a.store.UpdateCard(id, fn)
	if err != nil {
		cardError(w, err)
		return
	}
	writeJSON(w, c)
}

func cardError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		httpError(w, 404, "card not found")
		return
	}
	httpError(w, 409, err.Error())
}

func validProvider(p string) bool {
	return p == "" || p == "claude" || p == "codex" || p == "grok"
}

// ---------------------------------------------------------------- projects

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	ps, err := a.store.Projects()
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, ps)
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	path := expandHome(strings.TrimSpace(in.Path))
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		httpError(w, 400, "folder not found: "+path)
		return
	}
	if _, err := git(path, "rev-parse", "--git-dir"); err != nil {
		httpError(w, 400, "the folder is not a git repository")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = filepath.Base(path)
	}
	base, _ := git(path, "symbolic-ref", "--short", "HEAD")
	p, err := a.store.SaveProject(Project{Name: name, Path: path, BaseBranch: strings.TrimSpace(base)})
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, p)
}

func (a *API) patchProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       *string          `json:"name"`
		BaseBranch *string          `json:"baseBranch"`
		Profile    *json.RawMessage `json:"profile"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, err := a.store.Project(r.PathValue("id"))
	if err != nil {
		httpError(w, 404, "project not found")
		return
	}
	set(&p.Name, in.Name)
	set(&p.BaseBranch, in.BaseBranch)
	if in.Profile != nil {
		var prof *Profile
		if err := json.Unmarshal(*in.Profile, &prof); err != nil {
			httpError(w, 400, "invalid profile")
			return
		}
		p.Profile = prof
	}
	p, err = a.store.SaveProject(p)
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, p)
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cards, _ := a.store.Cards()
	for _, c := range cards {
		if c.ProjectID == id && c.Status != StatusDone {
			httpError(w, 409, "the project still has open cards")
			return
		}
	}
	if err := a.store.DeleteProject(id); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	ok(w)
}

func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	st := a.store.Settings()
	if !readJSON(w, r, &st) {
		return
	}
	if !validProvider(st.Defaults.Provider) || st.Defaults.Provider == "" || !validProvider(st.Reviewer.Provider) {
		httpError(w, 400, "unknown provider")
		return
	}
	if _, ok := minutesOf(st.QuietHours.Start); !ok {
		httpError(w, 400, "quiet hours start must look like 23:00")
		return
	}
	if _, ok := minutesOf(st.QuietHours.End); !ok {
		httpError(w, 400, "quiet hours end must look like 07:00")
		return
	}
	st.MaxReview = max(st.MaxReview, 1)
	st.MaxParallel = max(st.MaxParallel, 1)
	st.BurnHoursBeforeReset = max(st.BurnHoursBeforeReset, 0)
	if st.RemoteAccess != a.store.Settings().RemoteAccess {
		if err := applyRemoteAccess(st.RemoteAccess); err != nil {
			httpError(w, 400, err.Error())
			return
		}
	}
	if err := a.store.SaveSettings(st); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	writeJSON(w, st)
}

// ---------------------------------------------------------------- helpers

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		httpError(w, 400, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter) { writeJSON(w, map[string]bool{"ok": true}) }

func httpError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
