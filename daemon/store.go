package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Card statuses.
const (
	StatusInbox    = "inbox"
	StatusQueue    = "queue"
	StatusRunning  = "running"
	StatusNeedsYou = "needs_you"
	StatusReview   = "review"
	StatusDone     = "done"
)

// KindTask is the card kind that runs an agent in a folder and reads its result file (see Card.Kind).
const KindTask = "task"

var ErrNotFound = errors.New("not found")

type Note struct {
	At   string `json:"at"`
	From string `json:"from"` // "you" | "agent"
	Text string `json:"text"`
}

// NextStep is one follow-up session: a short title and a prompt that stands on its own.
type NextStep struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

type Card struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	RunNow    bool   `json:"runNow"`
	// Reviewer reviews and fixes the branch after the build. Provider "" = no review.
	// nil only on cards made before per-card reviewers: they use the settings reviewer.
	Reviewer *AgentChoice `json:"reviewer"`
	// Delegate gives Claude steps (build and review) a cheap "runner" subagent for mechanical work
	// (docker, builds, tests, logs): "off", "on" (always hand it over), "auto" (the model decides).
	// "" = auto. Ignored for other providers.
	Delegate string `json:"delegate"`
	// SubagentModel is the model of subagents a Claude step starts itself (general-purpose etc.):
	// "inherit" (the step's own model), "sonnet" or "haiku". "" = inherit. The runner stays on Haiku.
	SubagentModel string  `json:"subagentModel"`
	Position      float64 `json:"position"`
	Question      string  `json:"question"`
	Failure       string  `json:"failure"`
	// WaitingUntil is set when the card's last run stopped on a usage limit: it is back in the
	// queue and resumes after this time (RFC3339). Cleared when it starts again.
	WaitingUntil string `json:"waitingUntil"`
	// StartAfter (RFC3339) holds a "start after the reset" card back until then. From then on it may
	// use the 5-hour window that opens at that time, also outside the night shift. "" = automatic.
	StartAfter string `json:"startAfter"`
	// ResumeSession is the agent session a usage limit stopped; the next build continues it.
	ResumeSession string   `json:"resumeSession"`
	Summary       string   `json:"summary"`
	HowToTest     string   `json:"howToTest"`
	Visible       bool     `json:"visible"`
	Before        []string `json:"before"`
	After         []string `json:"after"`
	AppPath       string   `json:"appPath"`
	Branch        string   `json:"branch"`
	Notes         []Note   `json:"notes"`
	// NextSteps are ready-to-paste prompts for follow-up work sessions, when the result is a plan
	// or review someone else implements. Empty for ordinary cards.
	NextSteps []NextStep `json:"nextSteps"`

	// DeletedAt (RFC3339) is set when the card is deleted. The row and its runs stay in the
	// database; Cards and Card treat it as gone, so it leaves the board, the CLI and the scheduler.
	DeletedAt string `json:"deletedAt,omitempty"`

	// Kind "task" runs the agent in Cwd without a worktree, review, evidence or ship, and reads its
	// result from ResultPath. "" = a code card (the full pipeline).
	Kind string `json:"kind"`
	// Cwd is the task's start folder, relative to the project root ("" = the root).
	Cwd string `json:"cwd"`
	// AddDirs are absolute folders the task agent may also work in (--add-dir).
	AddDirs []string `json:"addDirs"`
	// Check is a shell command run in Cwd after the task is done; it must exit 0.
	Check string `json:"check"`
	// ResultPath is where the task agent writes its result: absolute, or relative to Cwd.
	// "" = .nightshift-result.json in Cwd.
	ResultPath string `json:"resultPath"`
	// ExternalRef lets a client (e.g. Content Studio) find its own cards: GET /api/cards?externalRef=…
	ExternalRef string `json:"externalRef"`

	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Run struct {
	ID        string  `json:"id"`
	CardID    string  `json:"cardId"`
	Step      string  `json:"step"`
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	Effort    string  `json:"effort"`
	Status    string  `json:"status"`
	StartedAt string  `json:"startedAt"`
	EndedAt   *string `json:"endedAt"`
}

type Profile struct {
	Kind    string `json:"kind"`
	Install string `json:"install"`
	Check   string `json:"check"`
	Start   string `json:"start"`
	URL     string `json:"url"`
	Build   string `json:"build"`
	AppPath string `json:"appPath"`
	Deploy  string `json:"deploy"`
	Smoke   string `json:"smoke"`
}

type Project struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	BaseBranch string   `json:"baseBranch"`
	Profile    *Profile `json:"profile"`
}

type AgentChoice struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

type Settings struct {
	// Defaults and Reviewer are the choices of the last card you created; the new-card form
	// starts from them. Older cards with empty fields still fall back to them.
	Defaults AgentChoice `json:"defaults"`
	Reviewer struct {
		AgentChoice
		Enabled bool `json:"enabled"`
	} `json:"reviewer"`
	Delegate      string `json:"delegate"`      // last card's delegate mode
	SubagentModel string `json:"subagentModel"` // last card's subagent model
	QuietHours    struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"quietHours"`
	MaxReview            int `json:"maxReview"`
	MaxParallel          int `json:"maxParallel"`
	BurnHoursBeforeReset int `json:"burnHoursBeforeReset"`
	// WorkStart is when you start working ("07:00"). Every 5-hour window Nightshift uses must
	// reset before then, so you start the day with the full 5-hour limit.
	WorkStart string `json:"workStart"`
	// WeeklyCap stops Claude cards once the shared Claude weekly limit is this full (percent),
	// except in the burn hours before it resets. 0 = no cap.
	WeeklyCap    int  `json:"weeklyCap"`
	Paused       bool `json:"paused"`
	RemoteAccess bool `json:"remoteAccess"` // serve this daemon to the owner's other Macs over Tailscale
}

func defaultSettings() Settings {
	var s Settings
	s.Defaults = AgentChoice{Provider: "claude", Model: "opus", Effort: "high"}
	s.Reviewer.AgentChoice = AgentChoice{Provider: "codex", Model: codexDefaultModel(), Effort: "high"}
	s.Reviewer.Enabled = true
	s.QuietHours.Start = "23:00"
	s.QuietHours.End = "07:00"
	s.MaxReview = 3
	s.MaxParallel = 2 // a "Run now" card doesn't wait behind a running night card
	s.BurnHoursBeforeReset = 12
	s.WorkStart = "07:00"
	s.WeeklyCap = 70
	return s
}

// Store keeps every entity as a JSON document. A single mutex serializes read-modify-write.
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS cards    (id TEXT PRIMARY KEY, data TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS projects (id TEXT PRIMARY KEY, data TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS runs     (id TEXT PRIMARY KEY, card_id TEXT NOT NULL, data TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS kv       (key TEXT PRIMARY KEY, data TEXT NOT NULL);
		CREATE INDEX IF NOT EXISTS runs_card ON runs(card_id);`)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) get(table, id string, v any) error {
	var data string
	err := s.db.QueryRow("SELECT data FROM "+table+" WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(data), v)
}

func (s *Store) put(table, id string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO "+table+"(id, data) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET data = excluded.data", id, string(b))
	return err
}

func listAll[T any](s *Store, query string, args ...any) ([]T, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- cards

func (s *Store) Cards() ([]Card, error) {
	all, err := listAll[Card](s, "SELECT data FROM cards")
	if err != nil {
		return nil, err
	}
	cards := all[:0]
	for _, c := range all {
		if c.DeletedAt == "" {
			cards = append(cards, c)
		}
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].Position < cards[j].Position })
	return cards, nil
}

func (s *Store) Card(id string) (Card, error) {
	var c Card
	err := s.get("cards", id, &c)
	if err == nil && c.DeletedAt != "" {
		return Card{}, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateCard(c Card) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.ID = newID("c_")
	c.CreatedAt, c.UpdatedAt = now(), now()
	if c.Status == "" {
		c.Status = StatusInbox
	}
	c.Position = float64(time.Now().UnixMilli())
	if c.Notes == nil {
		c.Notes = []Note{}
	}
	if c.Before == nil {
		c.Before = []string{}
	}
	if c.After == nil {
		c.After = []string{}
	}
	if c.AddDirs == nil {
		c.AddDirs = []string{}
	}
	return c, s.put("cards", c.ID, c)
}

// UpdateCard applies fn to the stored card and saves it atomically.
func (s *Store) UpdateCard(id string, fn func(*Card) error) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var c Card
	if err := s.get("cards", id, &c); err != nil {
		return c, err
	}
	if err := fn(&c); err != nil {
		return c, err
	}
	c.UpdatedAt = now()
	return c, s.put("cards", c.ID, c)
}

// DeleteCard marks the card deleted. Nothing is removed from the database: the card and its runs
// stay, only the board and the API stop showing it.
func (s *Store) DeleteCard(id string) error {
	_, err := s.UpdateCard(id, func(c *Card) error {
		c.DeletedAt = now()
		return nil
	})
	return err
}

// RecoverInterrupted puts cards that were running when the daemon stopped back in the queue.
func (s *Store) RecoverInterrupted() error {
	cards, err := s.Cards()
	if err != nil {
		return err
	}
	for _, c := range cards {
		if c.Status == StatusRunning {
			_, err := s.UpdateCard(c.ID, func(c *Card) error {
				c.Status = StatusQueue
				c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Interrupted because Nightshift restarted. Queued again."})
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- projects

func (s *Store) Projects() ([]Project, error) {
	ps, err := listAll[Project](s, "SELECT data FROM projects")
	if err != nil {
		return nil, err
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Name < ps[j].Name })
	return ps, nil
}

func (s *Store) Project(id string) (Project, error) {
	var p Project
	err := s.get("projects", id, &p)
	return p, err
}

func (s *Store) SaveProject(p Project) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = newID("p_")
	}
	return p, s.put("projects", p.ID, p)
}

func (s *Store) DeleteProject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec("DELETE FROM projects WHERE id = ?", id)
	return err
}

// ---- runs

func (s *Store) StartRun(cardID, step string, choice AgentChoice) (Run, error) {
	r := Run{ID: newID("r_"), CardID: cardID, Step: step, Provider: choice.Provider, Model: choice.Model,
		Effort: choice.Effort, Status: "running", StartedAt: now()}
	return r, s.saveRun(r)
}

func (s *Store) FinishRun(r Run, ok bool) error {
	t := now()
	r.EndedAt = &t
	r.Status = "ok"
	if !ok {
		r.Status = "failed"
	}
	return s.saveRun(r)
}

func (s *Store) saveRun(r Run) error {
	b, _ := json.Marshal(r)
	_, err := s.db.Exec("INSERT INTO runs(id, card_id, data) VALUES(?, ?, ?) ON CONFLICT(id) DO UPDATE SET data = excluded.data", r.ID, r.CardID, string(b))
	return err
}

func (s *Store) Runs(cardID string) ([]Run, error) {
	runs, err := listAll[Run](s, "SELECT data FROM runs WHERE card_id = ?", cardID)
	if err != nil {
		return nil, err
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].StartedAt < runs[j].StartedAt })
	return runs, nil
}

func (s *Store) RunExists(id string) bool {
	var n int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM runs WHERE id = ?", id).Scan(&n)
	return n > 0
}

// ---- settings

func (s *Store) Settings() Settings {
	var data string
	if err := s.db.QueryRow("SELECT data FROM kv WHERE key = 'settings'").Scan(&data); err != nil {
		return defaultSettings()
	}
	st := defaultSettings()
	_ = json.Unmarshal([]byte(data), &st)
	return st
}

func (s *Store) SaveSettings(st Settings) error {
	b, _ := json.Marshal(st)
	_, err := s.db.Exec("INSERT INTO kv(key, data) VALUES('settings', ?) ON CONFLICT(key) DO UPDATE SET data = excluded.data", string(b))
	return err
}
