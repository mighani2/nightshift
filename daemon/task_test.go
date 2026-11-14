package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRelInside(t *testing.T) {
	root := "/repo"
	for in, want := range map[string]string{"": "", ".": "", "formats/a": "formats/a", "/repo/formats/a/": "formats/a", "/repo": ""} {
		got, err := relInside(root, in)
		if err != nil || got != want {
			t.Errorf("relInside(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"..", "../other", "/other", "/repo/../x", "formats/../../x"} {
		if _, err := relInside(root, bad); err == nil {
			t.Errorf("relInside(%q) should fail", bad)
		}
	}
}

func TestTaskFields(t *testing.T) {
	p := Project{Path: "/repo"}
	if _, err := taskFields(p, "", "formats/a", nil, "", ""); err == nil {
		t.Error("a code card must not take cwd")
	}
	if _, err := taskFields(p, "bogus", "", nil, "", ""); err == nil {
		t.Error("unknown kind must fail")
	}
	if _, err := taskFields(p, KindTask, "", []string{"relative/dir"}, "", ""); err == nil {
		t.Error("relative addDirs must fail")
	}
	if _, err := taskFields(p, KindTask, "/elsewhere", nil, "", ""); err == nil {
		t.Error("cwd outside the project must fail")
	}
	c, err := taskFields(p, KindTask, "/repo/formats/a", []string{"/pieces/x/"}, " make check ", "out.json")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != KindTask || c.Cwd != "formats/a" || !slices.Equal(c.AddDirs, []string{"/pieces/x"}) || c.Check != "make check" || c.ResultPath != "out.json" {
		t.Errorf("unexpected task fields: %+v", c)
	}
}

func TestTaskResultPath(t *testing.T) {
	if got := taskResultPath("/repo/f", ""); got != "/repo/f/"+resultFile {
		t.Errorf("default: %s", got)
	}
	if got := taskResultPath("/repo/f", "/pieces/x/.studio/results/s.json"); got != "/pieces/x/.studio/results/s.json" {
		t.Errorf("absolute: %s", got)
	}
	if got := taskResultPath("/repo/f", "out/r.json"); got != "/repo/f/out/r.json" {
		t.Errorf("relative: %s", got)
	}
}

func TestAgentCommandAddDirs(t *testing.T) {
	dirs := []string{"/a", "/b"}
	has := func(args []string) bool {
		s := strings.Join(args, " ")
		return strings.Contains(s, "--add-dir /a --add-dir /b")
	}
	for _, p := range []string{"claude", "codex", "grok"} {
		cmd := agentCommand(AgentChoice{Provider: p}, "/w", "do it", claudeOpts{AddDirs: dirs})
		if !has(cmd.Args) {
			t.Errorf("%s: no --add-dir in %v", p, cmd.Args)
		}
	}
	// codex exec resume has no --add-dir flag
	cmd := agentCommand(AgentChoice{Provider: "codex"}, "/w", "go on", claudeOpts{AddDirs: dirs, Resume: "s1"})
	if slices.Contains(cmd.Args, "--add-dir") {
		t.Errorf("codex resume must not get --add-dir: %v", cmd.Args)
	}
}

func TestContinuePrompt(t *testing.T) {
	c := Card{Notes: []Note{{From: "agent", Text: "Which look?"}, {From: "you", Text: "The dark one."}}}
	if got := continuePrompt(c); !strings.Contains(got, "The dark one.") {
		t.Errorf("answer missing: %s", got)
	}
	c.Notes = c.Notes[:1]
	if got := continuePrompt(c); got != resumePrompt {
		t.Errorf("without an answer it should be the limit resume prompt: %s", got)
	}
}

func TestResolveReviewerSkipsTasks(t *testing.T) {
	c := Card{Kind: KindTask, Reviewer: &AgentChoice{Provider: "codex"}}
	if _, ok := resolveReviewer(c, defaultSettings()); ok {
		t.Error("task cards have no reviewer")
	}
}

// taskEnv is a project with a format folder, a piece folder outside it and a runner.
type taskEnv struct {
	store   *Store
	runner  *Runner
	project Project
	piece   string
}

func newTaskEnv(t *testing.T) taskEnv {
	t.Helper()
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "formats", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(t.TempDir(), "ns.db"))
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.SaveProject(Project{Name: "studio", Path: repo, BaseBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return taskEnv{store: store, runner: NewRunner(store, NewUsageService(), t.TempDir()), project: project, piece: t.TempDir()}
}

func (e taskEnv) card(t *testing.T, c Card) Card {
	t.Helper()
	c.ProjectID, c.Title, c.Status = e.project.ID, "Write hello", StatusQueue
	c.Provider, c.Model, c.Effort = "claude", "haiku", "low"
	c, err := e.store.CreateCard(c)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fakeClaude puts a "claude" on PATH that records its folder and arguments and writes
// $FAKE_RESULT to $FAKE_RESULT_PATH.
func fakeClaude(t *testing.T) (argsFile string) {
	t.Helper()
	bin := t.TempDir()
	argsFile = filepath.Join(bin, "args")
	script := `#!/bin/sh
{ echo "PWD=$PWD"; for a in "$@"; do echo "$a"; done; } >> "` + argsFile + `"
mkdir -p "$(dirname "$FAKE_RESULT_PATH")"
printf '%s' "$FAKE_RESULT" > "$FAKE_RESULT_PATH"
`
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

func TestProcessTaskWithFakeAgent(t *testing.T) {
	argsFile := fakeClaude(t)
	e := newTaskEnv(t)
	resultPath := filepath.Join(e.piece, ".studio", "results", "draft.json")
	t.Setenv("FAKE_RESULT_PATH", resultPath)

	t.Run("done", func(t *testing.T) {
		t.Setenv("FAKE_RESULT", `{"status":"done","summary":"Wrote it.","outputs":["hello.txt"]}`)
		c := e.card(t, Card{Kind: KindTask, Cwd: "formats/demo", AddDirs: []string{e.piece}, ResultPath: resultPath,
			Check: "test -f " + resultPath, ExternalRef: "piece-1/draft"})
		e.runner.process(c.ID)
		c, _ = e.store.Card(c.ID)
		if c.Status != StatusDone || c.Summary != "Wrote it." {
			t.Fatalf("status %s, summary %q, failure %q", c.Status, c.Summary, c.Failure)
		}
		args, _ := os.ReadFile(argsFile)
		if !strings.Contains(string(args), "PWD="+filepath.Join(e.project.Path, "formats", "demo")) {
			t.Errorf("agent didn't start in the task folder:\n%s", args)
		}
		if !strings.Contains(string(args), "--add-dir\n"+e.piece) {
			t.Errorf("agent didn't get the piece folder:\n%s", args)
		}
		if c.Branch != "" {
			t.Errorf("task cards get no branch, got %s", c.Branch)
		}
	})

	t.Run("question keeps the session", func(t *testing.T) {
		t.Setenv("FAKE_RESULT", `{"status":"question","summary":"","question":"Which look?","outputs":[]}`)
		c := e.card(t, Card{Kind: KindTask, ResultPath: resultPath})
		e.runner.process(c.ID)
		c, _ = e.store.Card(c.ID)
		if c.Status != StatusNeedsYou || c.Question != "Which look?" || c.ResumeSession == "" {
			t.Fatalf("status %s, question %q, session %q", c.Status, c.Question, c.ResumeSession)
		}
	})

	t.Run("failed", func(t *testing.T) {
		t.Setenv("FAKE_RESULT", `{"status":"failed","summary":"The brief is missing.","outputs":[]}`)
		c := e.card(t, Card{Kind: KindTask, ResultPath: resultPath})
		e.runner.process(c.ID)
		c, _ = e.store.Card(c.ID)
		if c.Status != StatusNeedsYou || c.Failure != "The brief is missing." {
			t.Fatalf("status %s, failure %q", c.Status, c.Failure)
		}
	})

	t.Run("check fails twice", func(t *testing.T) {
		t.Setenv("FAKE_RESULT", `{"status":"done","summary":"ok","outputs":[]}`)
		c := e.card(t, Card{Kind: KindTask, ResultPath: resultPath, Check: "echo nope; exit 1"})
		e.runner.process(c.ID)
		c, _ = e.store.Card(c.ID)
		if c.Status != StatusNeedsYou || !strings.Contains(c.Failure, "nope") {
			t.Fatalf("status %s, failure %q", c.Status, c.Failure)
		}
		builds := 0
		runs, _ := e.store.Runs(c.ID)
		for _, r := range runs {
			if r.Step == "build" {
				builds++
			}
		}
		if builds != 2 {
			t.Errorf("want 2 build attempts, got %d", builds)
		}
	})

	t.Run("default result file", func(t *testing.T) {
		def := filepath.Join(e.project.Path, "formats", "demo", resultFile)
		t.Setenv("FAKE_RESULT_PATH", def)
		t.Setenv("FAKE_RESULT", `{"status":"done","summary":"ok","outputs":[]}`)
		c := e.card(t, Card{Kind: KindTask, Cwd: "formats/demo"})
		e.runner.process(c.ID)
		c, _ = e.store.Card(c.ID)
		if c.Status != StatusDone {
			t.Fatalf("status %s, failure %q", c.Status, c.Failure)
		}
		out, _ := git(e.project.Path, "status", "--porcelain")
		if strings.Contains(out, resultFile) {
			t.Errorf("the default result file must be git-excluded:\n%s", out)
		}
	})
}

// TestProcessTaskLive runs a real claude -p (Haiku) task card. NIGHTSHIFT_LIVE=1 go test -run Live
func TestProcessTaskLive(t *testing.T) {
	if os.Getenv("NIGHTSHIFT_LIVE") == "" {
		t.Skip("set NIGHTSHIFT_LIVE=1 to run a real claude -p turn")
	}
	e := newTaskEnv(t)
	resultPath := filepath.Join(e.piece, ".studio", "results", "hello.json")
	c := e.card(t, Card{Kind: KindTask, Cwd: "formats/demo", AddDirs: []string{e.piece}, ResultPath: resultPath,
		Check: "test -s " + filepath.Join(e.piece, "hello.txt"), Delegate: "off"})
	c.Body = "Write the word hello into the file " + filepath.Join(e.piece, "hello.txt") + ". Nothing else."
	if _, err := e.store.UpdateCard(c.ID, func(x *Card) error { x.Body = c.Body; return nil }); err != nil {
		t.Fatal(err)
	}
	e.runner.process(c.ID)
	c, _ = e.store.Card(c.ID)
	if c.Status != StatusDone {
		t.Fatalf("status %s, failure %q, question %q", c.Status, c.Failure, c.Question)
	}
	var res struct {
		Status  string   `json:"status"`
		Summary string   `json:"summary"`
		Outputs []string `json:"outputs"`
	}
	b, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &res); err != nil || res.Status != "done" || res.Summary == "" {
		t.Fatalf("result file: %s (%v)", b, err)
	}
	t.Logf("summary: %s, outputs: %v", res.Summary, res.Outputs)
}

func TestAPITaskCardAndExternalRef(t *testing.T) {
	e := newTaskEnv(t)
	api := &API{store: e.store, runner: e.runner, usage: NewUsageService(), token: "tok", dataDir: t.TempDir()}
	h := api.Handler()
	do := func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Nightshift-Token", "tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	body := `{"projectId":"` + e.project.ID + `","title":"Draft","kind":"task","cwd":"` + filepath.Join(e.project.Path, "formats/demo") +
		`","addDirs":["` + e.piece + `"],"resultPath":".studio/results/draft.json","externalRef":"piece-1/draft","keepDefaults":true}`
	code, out := do("POST", "/api/cards", body)
	if code != 200 {
		t.Fatalf("create: %d %s", code, out)
	}
	var c Card
	_ = json.Unmarshal([]byte(out), &c)
	if c.Kind != KindTask || c.Cwd != "formats/demo" || c.ExternalRef != "piece-1/draft" {
		t.Errorf("created card: %+v", c)
	}
	if code, out := do("POST", "/api/cards", `{"projectId":"`+e.project.ID+`","title":"x","cwd":"formats"}`); code != 400 {
		t.Errorf("code card with cwd: %d %s", code, out)
	}
	if code, out := do("POST", "/api/cards", `{"projectId":"`+e.project.ID+`","title":"other","keepDefaults":true}`); code != 200 {
		t.Fatalf("plain card: %d %s", code, out)
	}
	_, out = do("GET", "/api/cards?externalRef=piece-1/draft", "")
	var list []Card
	_ = json.Unmarshal([]byte(out), &list)
	if len(list) != 1 || list[0].ID != c.ID {
		t.Errorf("filter returned %d cards: %s", len(list), out)
	}
	_, out = do("GET", "/api/cards", "")
	_ = json.Unmarshal([]byte(out), &list)
	if len(list) != 2 {
		t.Errorf("unfiltered list should hold both cards, got %d", len(list))
	}
}
