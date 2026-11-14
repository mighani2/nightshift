package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/google/uuid"
)

const (
	resultFile   = ".nightshift-result.json"
	agentTimeout = 3 * time.Hour
	shellTimeout = 30 * time.Minute
	chromeBinary = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
)

var errBusy = errors.New("card is already being worked on")

// agentResult is what the build agent writes to .nightshift-result.json.
type agentResult struct {
	Status    string     `json:"status"` // "done" | "question"
	Question  string     `json:"question"`
	Summary   string     `json:"summary"`
	Visible   bool       `json:"visible"`
	HowToTest string     `json:"howToTest"`
	Screens   []Screen   `json:"screens"`
	NextSteps []NextStep `json:"nextSteps"`
	Profile   *Profile   `json:"profile"`
	Outputs   []string   `json:"outputs"` // task cards: files the agent wrote
}

// Screen is a page to capture for review. Script runs in the page first, e.g. clicks that make
// the change visible. A plain string is accepted as the path.
type Screen struct {
	Path   string `json:"path"`
	Script string `json:"script"`
}

func (s *Screen) UnmarshalJSON(b []byte) error {
	var path string
	if json.Unmarshal(b, &path) == nil {
		s.Path = path
		return nil
	}
	type plain Screen
	return json.Unmarshal(b, (*plain)(s))
}

// Runner executes the card pipeline: worktree → build → check → review → evidence → review column or ship.
type Runner struct {
	store    *Store
	usage    *UsageService
	dataDir  string
	mu       sync.Mutex
	active   map[string]bool
	previews map[string]*exec.Cmd
}

func NewRunner(store *Store, usage *UsageService, dataDir string) *Runner {
	return &Runner{store: store, usage: usage, dataDir: dataDir, active: map[string]bool{}, previews: map[string]*exec.Cmd{}}
}

func (r *Runner) Active() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.active)
}

func (r *Runner) IsActive(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active[id]
}

func (r *Runner) claim(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active[id] {
		return false
	}
	r.active[id] = true
	return true
}

func (r *Runner) release(id string) {
	r.mu.Lock()
	delete(r.active, id)
	r.mu.Unlock()
}

// Start builds a queued card in the background.
func (r *Runner) Start(cardID string) error {
	return r.launch(cardID, r.process)
}

// Ship merges and deploys an approved card in the background.
func (r *Runner) Ship(cardID string) error {
	return r.launch(cardID, r.ship)
}

func (r *Runner) launch(cardID string, fn func(string)) error {
	if !r.claim(cardID) {
		return errBusy
	}
	_, err := r.store.UpdateCard(cardID, func(c *Card) error {
		c.Status, c.RunNow, c.Failure, c.Question, c.WaitingUntil = StatusRunning, false, "", "", ""
		return nil
	})
	if err != nil {
		r.release(cardID)
		return err
	}
	go func() {
		defer r.release(cardID)
		defer func() {
			if p := recover(); p != nil {
				r.fail(cardID, fmt.Sprintf("Internal error: %v", p))
			}
		}()
		fn(cardID)
	}()
	return nil
}

func (r *Runner) worktreePath(cardID string) string {
	return filepath.Join(r.dataDir, "worktrees", cardID)
}

func (r *Runner) runDir(runID string) string {
	return filepath.Join(r.dataDir, "runs", runID)
}

// ---------------------------------------------------------------- pipeline

func (r *Runner) process(cardID string) {
	card, err := r.store.Card(cardID)
	if err != nil {
		return
	}
	project, err := r.store.Project(card.ProjectID)
	if err != nil {
		r.fail(cardID, "The card's project no longer exists.")
		return
	}
	st := r.store.Settings()
	choice := resolveChoice(card, st)
	if card.Kind == KindTask {
		r.processTask(card, project, choice)
		return
	}

	wt, err := r.ensureWorktree(&card, &project)
	if err != nil {
		r.fail(cardID, err.Error())
		return
	}

	var res agentResult
	checkOutput := ""
	for attempt := 1; ; attempt++ {
		var session string
		prompt := buildPrompt(card, project, wt, checkOutput)
		res, session, err = r.build(card, wt, choice, prompt, filepath.Join(wt, resultFile), checkOutput != "")
		if le, ok := asLimit(err); ok {
			r.wait(cardID, le)
			return
		}
		if err != nil {
			r.fail(cardID, err.Error())
			return
		}
		if res.Profile != nil && project.Profile == nil {
			project.Profile = res.Profile
			if project, err = r.store.SaveProject(project); err != nil {
				r.fail(cardID, err.Error())
				return
			}
		}
		if res.Status == "question" && strings.TrimSpace(res.Question) != "" {
			r.ask(cardID, res.Question, session)
			return
		}
		if err := commitLeftovers(wt, card.Title); err != nil {
			r.fail(cardID, err.Error())
			return
		}
		checkOutput = r.check(card.ID, wt, profileScripts(project.Profile)...)
		if checkOutput == "" {
			break
		}
		if attempt == 2 {
			r.fail(cardID, "The checks still fail after a second attempt:\n\n"+tail(checkOutput, 3000))
			return
		}
	}

	ahead, _ := git(wt, "rev-list", "--count", project.BaseBranch+"..HEAD")
	if strings.TrimSpace(ahead) == "0" {
		// Nothing to ship (research, or the change already existed).
		r.removeWorktree(project, cardID, card.Branch)
		r.store.UpdateCard(cardID, func(c *Card) error {
			c.Status, c.Summary, c.HowToTest, c.Visible = StatusDone, res.Summary, res.HowToTest, false
			c.NextSteps = res.NextSteps
			c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Finished without code changes."})
			return nil
		})
		return
	}

	if reviewer, ok := resolveReviewer(card, st); ok {
		r.review(card, project, wt, reviewer)
	}

	if res.Visible {
		before, after, appPath, evErr := r.evidence(card, project, wt, res.Screens)
		r.store.UpdateCard(cardID, func(c *Card) error {
			c.Status, c.Summary, c.HowToTest, c.Visible = StatusReview, res.Summary, res.HowToTest, true
			c.NextSteps = res.NextSteps
			c.Before, c.After, c.AppPath = before, after, appPath
			if evErr != nil {
				c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Couldn't capture everything for review: " + evErr.Error()})
			}
			return nil
		})
		return
	}

	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Summary, c.HowToTest, c.Visible = res.Summary, res.HowToTest, false
		c.NextSteps = res.NextSteps
		return nil
	})
	r.ship(cardID)
}

// processTask runs a task card: the agent works in its folder, writes the result file, the
// optional check runs. No worktree, review, evidence or ship.
func (r *Runner) processTask(card Card, project Project, choice AgentChoice) {
	dir, err := taskDir(project, card.Cwd)
	if err != nil {
		r.fail(card.ID, err.Error())
		return
	}
	for _, d := range card.AddDirs {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			r.fail(card.ID, "The folder "+d+" doesn't exist.")
			return
		}
	}
	if err := excludeResultFile(project.Path); err != nil {
		r.fail(card.ID, err.Error())
		return
	}
	resultPath := taskResultPath(dir, card.ResultPath)

	var res agentResult
	checkOutput := ""
	for attempt := 1; ; attempt++ {
		prompt := taskPrompt(card, project, dir, resultPath, checkOutput)
		var session string
		res, session, err = r.build(card, dir, choice, prompt, resultPath, checkOutput != "")
		if le, ok := asLimit(err); ok {
			r.wait(card.ID, le)
			return
		}
		if err != nil {
			r.fail(card.ID, err.Error())
			return
		}
		switch res.Status {
		case "done":
		case "question":
			if strings.TrimSpace(res.Question) == "" {
				r.fail(card.ID, "The agent asked a question but left it empty. See the build log.")
				return
			}
			r.ask(card.ID, res.Question, session)
			return
		case "failed":
			msg := strings.TrimSpace(res.Summary)
			if msg == "" {
				msg = "The agent gave up without saying why. See the build log."
			}
			r.fail(card.ID, msg)
			return
		default:
			r.fail(card.ID, fmt.Sprintf("The result file has status %q; expected done, question or failed.", res.Status))
			return
		}
		if checkOutput = r.check(card.ID, dir, card.Check); checkOutput == "" {
			break
		}
		if attempt == 2 {
			r.fail(card.ID, "The check still fails after a second attempt:\n\n"+tail(checkOutput, 3000))
			return
		}
	}
	r.store.UpdateCard(card.ID, func(c *Card) error {
		c.Status, c.Summary, c.NextSteps = StatusDone, res.Summary, res.NextSteps
		c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Finished."})
		return nil
	})
}

// taskDir resolves a task card's folder inside its project.
func taskDir(project Project, cwd string) (string, error) {
	rel, err := relInside(project.Path, cwd)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(project.Path, rel)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("The task folder %s doesn't exist.", dir)
	}
	return dir, nil
}

// relInside turns path (absolute, ~/…, or relative to root) into a path relative to root, and
// refuses one outside root. "" and "." mean root itself and return "".
func relInside(root, path string) (string, error) {
	path = expandHome(strings.TrimSpace(path))
	if path == "" {
		return "", nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("The folder %s is outside the project %s.", path, root)
	}
	if rel == "." {
		rel = ""
	}
	return rel, nil
}

// taskResultPath is where a task card's agent writes its result.
func taskResultPath(dir, resultPath string) string {
	p := expandHome(strings.TrimSpace(resultPath))
	switch {
	case p == "":
		return filepath.Join(dir, resultFile)
	case filepath.IsAbs(p):
		return p
	}
	return filepath.Join(dir, p)
}

func (r *Runner) ensureWorktree(card *Card, project *Project) (string, error) {
	if _, err := git(project.Path, "rev-parse", "--git-dir"); err != nil {
		return "", fmt.Errorf("%s is not a git repository", project.Path)
	}
	if project.BaseBranch == "" {
		b, err := git(project.Path, "symbolic-ref", "--short", "HEAD")
		if err != nil {
			return "", errors.New("can't tell the project's main branch; set it in the project settings")
		}
		project.BaseBranch = strings.TrimSpace(b)
		if _, err := r.store.SaveProject(*project); err != nil {
			return "", err
		}
	}
	if err := excludeResultFile(project.Path); err != nil {
		return "", err
	}
	wt := r.worktreePath(card.ID)
	branch := "nightshift/" + card.ID
	if _, err := os.Stat(wt); err != nil {
		var out string
		var gerr error
		if _, e := git(project.Path, "rev-parse", "--verify", "refs/heads/"+branch); e == nil {
			out, gerr = git(project.Path, "worktree", "add", wt, branch)
		} else {
			out, gerr = git(project.Path, "worktree", "add", "-b", branch, wt, project.BaseBranch)
		}
		if gerr != nil {
			return "", fmt.Errorf("couldn't create a git worktree: %s", strings.TrimSpace(out))
		}
	}
	if card.Branch != branch {
		card.Branch = branch
		if _, err := r.store.UpdateCard(card.ID, func(c *Card) error { c.Branch = branch; return nil }); err != nil {
			return "", err
		}
	}
	return wt, nil
}

// build runs the agent once and reads its result file. fresh skips resuming a stopped session (a
// retry after failed checks gets the full prompt). It returns the session the agent ran in, so a
// question can be answered in the same conversation ("" for Codex, which names its own).
func (r *Runner) build(card Card, dir string, choice AgentChoice, prompt, resultPath string, fresh bool) (agentResult, string, error) {
	var res agentResult
	_ = os.Remove(resultPath)
	prompt, opts := claudeOptions(card, choice, prompt)
	opts.AddDirs = card.AddDirs
	if choice.Provider != "codex" {
		opts.SessionID = uuid.NewString()
	}
	session := opts.SessionID
	if resume := card.ResumeSession; resume != "" && !fresh {
		ropts := opts
		ropts.Resume, ropts.SessionID = resume, ""
		err := r.runAgent(card.ID, "build", choice, dir, continuePrompt(card), ropts)
		r.store.UpdateCard(card.ID, func(c *Card) error { c.ResumeSession = ""; return nil })
		session = resume
		if _, ok := asLimit(err); ok {
			return res, session, err
		}
		if err != nil {
			// The session may be gone (e.g. the CLI cleaned it up): start over in the same folder.
			r.note(card.ID, "Couldn't continue the stopped session, starting over: "+firstLine(err.Error()))
			session = opts.SessionID
			if err := r.runAgent(card.ID, "build", choice, dir, prompt, opts); err != nil {
				return res, session, err
			}
		}
	} else if err := r.runAgent(card.ID, "build", choice, dir, prompt, opts); err != nil {
		return res, session, err
	}
	b, err := os.ReadFile(resultPath)
	if err != nil {
		return res, session, errors.New("The agent finished without writing its result file. See the build log.")
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return res, session, fmt.Errorf("The agent's result file isn't valid JSON: %v", err)
	}
	return res, session, nil
}

// continuePrompt is what a resumed session hears: the owner's answer, or that the limit has reset.
func continuePrompt(card Card) string {
	if n := len(card.Notes); n > 0 && card.Notes[n-1].From == "you" {
		return answerPrompt(card.Notes[n-1].Text)
	}
	return resumePrompt
}

// profileScripts are the project's install and check commands.
func profileScripts(p *Profile) []string {
	if p == nil {
		return nil
	}
	return []string{p.Install, p.Check}
}

// check runs scripts in dir, skipping empty ones. Returns "" on success, otherwise the failing output.
func (r *Runner) check(cardID, dir string, scripts ...string) string {
	if strings.TrimSpace(strings.Join(scripts, "")) == "" {
		return ""
	}
	run, _ := r.store.StartRun(cardID, "check", AgentChoice{})
	logPath := r.logPath(run.ID)
	for _, script := range scripts {
		if script == "" {
			continue
		}
		if out, err := runShell(dir, script, nil, logPath, shellTimeout); err != nil {
			r.store.FinishRun(run, false)
			return fmt.Sprintf("$ %s\n%s\n(%v)", script, out, err)
		}
	}
	r.store.FinishRun(run, true)
	return ""
}

func (r *Runner) review(card Card, project Project, wt string, choice AgentChoice) {
	head, _ := git(wt, "rev-parse", "HEAD")
	head = strings.TrimSpace(head)
	prompt, opts := claudeOptions(card, choice, reviewPrompt(card, project))
	if err := r.runAgent(card.ID, "review", choice, wt, prompt, opts); err != nil {
		r.note(card.ID, "Code review step failed and was skipped: "+err.Error())
		_, _ = git(wt, "reset", "--hard", head)
		return
	}
	if err := commitLeftovers(wt, card.Title+" (review fixes)"); err != nil {
		r.note(card.ID, "Couldn't commit review fixes: "+err.Error())
	}
	if out := r.check(card.ID, wt, profileScripts(project.Profile)...); out != "" {
		_, _ = git(wt, "reset", "--hard", head)
		r.note(card.ID, "The reviewer's fixes broke the checks, so they were discarded.")
	}
}

// evidence captures before/after screenshots for web projects or builds native apps.
func (r *Runner) evidence(card Card, project Project, wt string, screens []Screen) (before, after []string, appPath string, err error) {
	before, after = []string{}, []string{}
	p := project.Profile
	if p == nil {
		return before, after, "", nil
	}
	run, _ := r.store.StartRun(card.ID, "evidence", AgentChoice{})
	logPath := r.logPath(run.ID)
	defer func() { r.store.FinishRun(run, err == nil) }()

	switch p.Kind {
	case "web":
		if p.Start == "" || p.URL == "" {
			return before, after, "", errors.New("the project profile has no start command or URL")
		}
		if len(screens) == 0 {
			screens = []Screen{{Path: ""}}
		}
		baseWt := r.worktreePath(card.ID) + "-base"
		_, _ = git(project.Path, "worktree", "remove", "--force", baseWt)
		if out, gerr := git(project.Path, "worktree", "add", "--detach", baseWt, project.BaseBranch); gerr == nil {
			before, err = r.screenshots(run.ID, baseWt, p, screens, "before", logPath)
			_, _ = git(project.Path, "worktree", "remove", "--force", baseWt)
		} else {
			appendLog(logPath, "couldn't create base worktree: "+out)
		}
		var aerr error
		after, aerr = r.screenshots(run.ID, wt, p, screens, "after", logPath)
		if aerr != nil {
			err = aerr
		}
		return before, after, "", err
	case "native":
		if p.Build != "" {
			if out, berr := runShell(wt, p.Build, nil, logPath, shellTimeout); berr != nil {
				return before, after, "", fmt.Errorf("build failed: %s", tail(out, 500))
			}
		}
		if p.AppPath != "" {
			appPath = filepath.Join(wt, p.AppPath)
		}
		return before, after, appPath, nil
	}
	return before, after, "", nil
}

func (r *Runner) screenshots(runID, dir string, p *Profile, screens []Screen, prefix, logPath string) ([]string, error) {
	urls := []string{}
	if p.Install != "" {
		if out, err := runShell(dir, p.Install, nil, logPath, shellTimeout); err != nil {
			return urls, fmt.Errorf("install failed: %s", tail(out, 500))
		}
	}
	port, err := freePort()
	if err != nil {
		return urls, err
	}
	srv, base, err := startServer(dir, p, port, logPath)
	if err != nil {
		return urls, err
	}
	defer killGroup(srv)

	files, err := captureScreens(base, screens, r.runDir(runID), prefix, logPath)
	for _, f := range files {
		urls = append(urls, "/api/files/"+runID+"/"+f)
	}
	return urls, err
}

// ---------------------------------------------------------------- ship

func (r *Runner) ship(cardID string) {
	card, err := r.store.Card(cardID)
	if err != nil {
		return
	}
	project, err := r.store.Project(card.ProjectID)
	if err != nil {
		r.fail(cardID, "The card's project no longer exists.")
		return
	}
	wt := r.worktreePath(cardID)
	base := project.BaseBranch
	run, _ := r.store.StartRun(cardID, "ship", AgentChoice{})
	logPath := r.logPath(run.ID)
	finish := func(ok bool, failure string) {
		r.store.FinishRun(run, ok)
		if !ok {
			r.fail(cardID, failure)
		}
	}

	if out, err := gitLogged(logPath, wt, "rebase", base); err != nil {
		_, _ = git(wt, "rebase", "--abort")
		finish(false, "The change conflicts with the latest "+base+". Retry to rebuild it on top.\n\n"+tail(out, 800))
		return
	}
	pre, _ := git(project.Path, "rev-parse", base)
	pre = strings.TrimSpace(pre)
	if err := advanceBase(project, card.Branch, logPath); err != nil {
		finish(false, err.Error())
		return
	}
	if err := pushIfRemote(project, logPath); err != nil {
		finish(false, "Merged into "+base+" but the push failed: "+err.Error())
		return
	}
	p := project.Profile
	if p != nil && p.Deploy != "" {
		if out, err := runShell(wt, p.Deploy, nil, logPath, shellTimeout); err != nil {
			finish(false, "Merged, but the deploy failed:\n\n"+tail(out, 1500))
			return
		}
	}
	if p != nil && p.Smoke != "" {
		if out, err := runShell(wt, p.Smoke, nil, logPath, 5*time.Minute); err != nil {
			msg := "The smoke test failed after deploy, so the change was rolled back.\n\n" + tail(out, 1200)
			if rerr := r.rollback(project, wt, card.Branch, pre, logPath); rerr != nil {
				msg = "The smoke test failed after deploy and the ROLLBACK FAILED, please check: " + rerr.Error() + "\n\n" + tail(out, 1200)
			}
			finish(false, msg)
			return
		}
	}
	r.store.FinishRun(run, true)
	r.removeWorktree(project, cardID, card.Branch)
	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Status = StatusDone
		c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: "Shipped: merged into " + base + deployedSuffix(p) + "."})
		return nil
	})
}

func deployedSuffix(p *Profile) string {
	if p != nil && p.Deploy != "" {
		return ", deployed and smoke-tested"
	}
	return ""
}

func (r *Runner) rollback(project Project, wt, branch, pre, logPath string) error {
	if out, err := gitLogged(logPath, wt, "revert", "--no-edit", pre+"..HEAD"); err != nil {
		return fmt.Errorf("git revert: %s", tail(out, 300))
	}
	if err := advanceBase(project, branch, logPath); err != nil {
		return err
	}
	if err := pushIfRemote(project, logPath); err != nil {
		return err
	}
	if p := project.Profile; p != nil && p.Deploy != "" {
		if out, err := runShell(wt, p.Deploy, nil, logPath, shellTimeout); err != nil {
			return fmt.Errorf("redeploy: %s", tail(out, 300))
		}
	}
	return nil
}

// advanceBase fast-forwards the base branch to the card branch without touching other work.
func advanceBase(project Project, branch, logPath string) error {
	base := project.BaseBranch
	cur, _ := git(project.Path, "rev-parse", "--abbrev-ref", "HEAD")
	if strings.TrimSpace(cur) == base {
		dirty, _ := git(project.Path, "status", "--porcelain", "--untracked-files=no")
		if strings.TrimSpace(dirty) != "" {
			return fmt.Errorf("%s has uncommitted changes on %s. Commit or stash them, then approve again", project.Path, base)
		}
		if out, err := gitLogged(logPath, project.Path, "merge", "--ff-only", branch); err != nil {
			return fmt.Errorf("couldn't fast-forward %s: %s", base, tail(out, 300))
		}
		return nil
	}
	if out, err := gitLogged(logPath, project.Path, "fetch", ".", branch+":"+base); err != nil {
		return fmt.Errorf("couldn't fast-forward %s: %s", base, tail(out, 300))
	}
	return nil
}

func pushIfRemote(project Project, logPath string) error {
	remotes, _ := git(project.Path, "remote")
	if !strings.Contains("\n"+remotes, "\norigin") {
		return nil
	}
	out, err := gitLogged(logPath, project.Path, "push", "origin", project.BaseBranch)
	if err != nil {
		return errors.New(tail(out, 300))
	}
	return nil
}

func (r *Runner) removeWorktree(project Project, cardID, branch string) {
	_, _ = git(project.Path, "worktree", "remove", "--force", r.worktreePath(cardID))
	if branch != "" {
		_, _ = git(project.Path, "branch", "-D", branch)
	}
}

// Discard removes a card's worktree and branch (card deleted or archived without shipping).
func (r *Runner) Discard(card Card) {
	r.StopPreview(card.ID)
	if project, err := r.store.Project(card.ProjectID); err == nil {
		r.removeWorktree(project, card.ID, card.Branch)
	}
}

// ---------------------------------------------------------------- preview & native apps

func (r *Runner) Preview(card Card) (string, error) {
	project, err := r.store.Project(card.ProjectID)
	if err != nil {
		return "", err
	}
	p := project.Profile
	if p == nil || p.Kind != "web" || p.Start == "" {
		return "", errors.New("this project has no web start command")
	}
	wt := r.worktreePath(card.ID)
	if _, err := os.Stat(wt); err != nil {
		return "", errors.New("the card's worktree no longer exists")
	}
	r.StopPreview(card.ID)
	port, err := freePort()
	if err != nil {
		return "", err
	}
	logPath := filepath.Join(r.dataDir, "worktrees", card.ID+"-preview.log")
	srv, url, err := startServer(wt, p, port, logPath)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	r.previews[card.ID] = srv
	r.mu.Unlock()
	time.AfterFunc(30*time.Minute, func() { r.StopPreview(card.ID) })
	return url, nil
}

func (r *Runner) StopPreview(cardID string) {
	r.mu.Lock()
	srv := r.previews[cardID]
	delete(r.previews, cardID)
	r.mu.Unlock()
	if srv != nil {
		killGroup(srv)
	}
}

// ---------------------------------------------------------------- card state helpers

func (r *Runner) fail(cardID, msg string) {
	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Status, c.Failure = StatusNeedsYou, msg
		c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: firstLine(msg)})
		return nil
	})
	// A failed card can sit for days; drop its build caches so it doesn't hold gigabytes.
	// The next run's install step recreates them.
	pruneBuildCaches(r.worktreePath(cardID))
}

// buildCacheDirs are dependency and build output folders that a worktree can always regenerate.
var buildCacheDirs = map[string]bool{
	"node_modules": true, ".next": true, ".turbo": true, ".expo": true, ".svelte-kit": true,
	".nuxt": true, ".parcel-cache": true, "dist": true, "build": true, "target": true,
}

// pruneBuildCaches deletes git-ignored build cache folders inside a worktree. Only folders git
// ignores are removed, so tracked files and uncommitted work are never touched.
func pruneBuildCaches(wt string) {
	if _, err := os.Stat(wt); err != nil {
		return
	}
	var dirs []string
	_ = filepath.WalkDir(wt, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == wt {
			return nil
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		if buildCacheDirs[d.Name()] {
			dirs = append(dirs, path)
			return filepath.SkipDir
		}
		return nil
	})
	for _, dir := range dirs {
		rel, _ := filepath.Rel(wt, dir)
		if _, err := git(wt, "check-ignore", "-q", rel+"/"); err == nil {
			_ = os.RemoveAll(dir)
		}
	}
}

// wait puts a card that stopped on a usage limit back into the queue. Its worktree stays and its
// session is kept, so the next run resumes the same conversation instead of starting over.
func (r *Runner) wait(cardID string, le *limitError) {
	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Status, c.WaitingUntil, c.ResumeSession = StatusQueue, le.Until.UTC().Format(time.RFC3339), le.Session
		c.Notes = append(c.Notes, Note{At: now(), From: "agent",
			Text: fmt.Sprintf("Stopped on the %s usage limit (%s). Back in the queue, resumes after %s.",
				le.Provider, le.Message, le.Until.Local().Format("Mon 15:04"))})
		return nil
	})
}

// ask waits for the owner's answer. session is kept so the answer continues the same conversation.
func (r *Runner) ask(cardID, question, session string) {
	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Status, c.Question, c.ResumeSession = StatusNeedsYou, question, session
		c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: question})
		return nil
	})
}

func (r *Runner) note(cardID, text string) {
	r.store.UpdateCard(cardID, func(c *Card) error {
		c.Notes = append(c.Notes, Note{At: now(), From: "agent", Text: text})
		return nil
	})
}

func (r *Runner) logPath(runID string) string {
	_ = os.MkdirAll(r.runDir(runID), 0o700)
	return filepath.Join(r.runDir(runID), "log.txt")
}

func (r *Runner) runAgent(cardID, step string, choice AgentChoice, dir, prompt string, opts claudeOpts) error {
	run, err := r.store.StartRun(cardID, step, choice)
	if err != nil {
		return err
	}
	if opts.Resume == "" && opts.SessionID == "" && choice.Provider != "codex" {
		opts.SessionID = uuid.NewString()
	}
	cmd := agentCommand(choice, dir, prompt, opts)
	var format func(io.Writer) io.Writer
	if cmd.Args[0] == "claude" {
		format = newClaudeLog
	}
	out, err := runLogged(cmd, r.logPath(run.ID), agentTimeout, format)
	r.store.FinishRun(run, err == nil)
	if err != nil {
		if msg, ok := detectLimit(out); ok {
			until := limitUntil(msg, r.usage.For(choice.Provider), time.Now())
			if perr := r.store.SetLimitPause(choice.Provider, until); perr != nil {
				log.Printf("limit pause %s: %v", choice.Provider, perr)
			}
			session := opts.Resume
			if session == "" {
				session = opts.SessionID
			}
			if m := codexSession.FindStringSubmatch(out); session == "" && m != nil {
				session = m[1]
			}
			return &limitError{Provider: choice.Provider, Session: session, Until: until, Message: msg}
		}
		return fmt.Errorf("%s (%s) failed: %v\n\n%s", choice.Provider, step, err, tail(out, 1500))
	}
	return nil
}

// ---------------------------------------------------------------- process helpers

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func gitLogged(logPath, dir string, args ...string) (string, error) {
	out, err := git(dir, args...)
	appendLog(logPath, "$ git "+strings.Join(args, " ")+"\n"+out)
	return out, err
}

func commitLeftovers(wt, title string) error {
	status, err := git(wt, "status", "--porcelain")
	if err != nil {
		return fmt.Errorf("git status: %s", status)
	}
	if strings.TrimSpace(status) == "" {
		return nil
	}
	if out, err := git(wt, "add", "-A"); err != nil {
		return fmt.Errorf("git add: %s", out)
	}
	if out, err := git(wt, "commit", "-m", "nightshift: "+title); err != nil {
		return fmt.Errorf("git commit: %s", out)
	}
	return nil
}

func excludeResultFile(repo string) error {
	dir, err := git(repo, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	dir = strings.TrimSpace(dir)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(repo, dir)
	}
	path := filepath.Join(dir, "info", "exclude")
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), resultFile) {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n" + resultFile + "\n")
	return err
}

// runLogged runs cmd in its own process group, appends its output to logPath and returns it.
// format, if set, rewrites stdout before it is logged (stderr is logged as is).
func runLogged(cmd *exec.Cmd, logPath string, timeout time.Duration, format func(io.Writer) io.Writer) (string, error) {
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fmt.Fprintf(f, "\n$ %s   (in %s, %s)\n", describe(cmd), cmd.Dir, time.Now().Format(time.RFC3339))
	var buf strings.Builder
	w := &lockedWriter{w: io.MultiWriter(f, &limitWriter{b: &buf, max: 200_000})}
	cmd.Stdout, cmd.Stderr = w, w
	if format != nil {
		cmd.Stdout = format(w)
	}
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(f, "start failed: %v\n", err)
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(timeout):
		killGroup(cmd)
		err = fmt.Errorf("timed out after %s", timeout)
		<-done
	}
	if fl, ok := cmd.Stdout.(interface{ Flush() }); ok {
		fl.Flush()
	}
	if err != nil {
		fmt.Fprintf(f, "→ %v\n", err)
	}
	return buf.String(), err
}

func runShell(dir, script string, env []string, logPath string, timeout time.Duration) (string, error) {
	cmd := exec.Command("/bin/zsh", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	return runLogged(cmd, logPath, timeout, nil)
}

func describe(cmd *exec.Cmd) string {
	parts := []string{filepath.Base(cmd.Path)}
	for _, a := range cmd.Args[1:] {
		if len(a) > 80 {
			a = a[:80] + "…"
		}
		a = strings.ReplaceAll(a, "\n", " ")
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

func killGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	time.AfterFunc(5*time.Second, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
}

func appendLog(path, text string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, text)
}

type limitWriter struct {
	b   *strings.Builder
	max int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.b.Len() < l.max {
		l.b.Write(p)
	}
	return len(p), nil
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}

// startServer starts the profile's start command on port and waits until the URL answers.
func startServer(dir string, p *Profile, port, logPath string) (*exec.Cmd, string, error) {
	cmd := exec.Command("/bin/zsh", "-c", p.Start)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PORT="+port)
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, "", err
	}
	fmt.Fprintf(f, "\n$ PORT=%s %s   (in %s)\n", port, p.Start, dir)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, "", err
	}
	go func() { _ = cmd.Wait(); f.Close() }()
	url := strings.ReplaceAll(p.URL, "$PORT", port)
	if err := waitForURL(url, 90*time.Second); err != nil {
		killGroup(cmd)
		return nil, "", fmt.Errorf("the app didn't start (%s): %v", url, err)
	}
	return cmd, url, nil
}

func waitForURL(url string, timeout time.Duration) error {
	client := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if resp, err := client.Get(url); err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	return errors.New("no response")
}

// captureScreens opens each screen in headless Chrome, runs its script and saves a PNG.
func captureScreens(base string, screens []Screen, outDir, prefix, logPath string) ([]string, error) {
	files := []string{}
	if _, err := os.Stat(chromeBinary); err != nil {
		return files, errors.New("Google Chrome is needed for screenshots")
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chromeBinary),
		chromedp.WindowSize(1440, 900), chromedp.Flag("hide-scrollbars", true))
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	browser, cancelBrowser := chromedp.NewContext(alloc)
	defer cancelBrowser()
	if err := chromedp.Do(browser, chromedp.Navigate("about:blank")); err != nil {
		return files, fmt.Errorf("couldn't start Chrome: %v", err)
	}
	for i, sc := range screens {
		url := joinURL(base, sc.Path)
		buf, err := captureOne(browser, url, sc.Script, logPath)
		if err != nil {
			return files, fmt.Errorf("screenshot of %s failed: %v", url, err)
		}
		name := fmt.Sprintf("%s-%d.png", prefix, i+1)
		if err := os.WriteFile(filepath.Join(outDir, name), buf, 0o600); err != nil {
			return files, err
		}
		files = append(files, name)
	}
	return files, nil
}

func captureOne(browser context.Context, url, script, logPath string) ([]byte, error) {
	tab, cancelTab := chromedp.NewContext(browser)
	defer cancelTab()
	ctx, cancel := context.WithTimeout(tab, 60*time.Second)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1440, 900), chromedp.Navigate(url), chromedp.Sleep(800*time.Millisecond)); err != nil {
		return nil, err
	}
	if strings.TrimSpace(script) != "" {
		err := chromedp.Do(ctx, chromedp.Evaluate[chromedp.Void]("(async () => {\n"+script+"\n})()", chromedp.EvalAwaitPromise))
		if err != nil {
			// Expected for "before" shots, where the new UI doesn't exist yet.
			appendLog(logPath, "screen script on "+url+" failed: "+err.Error())
		}
		_ = chromedp.Do(ctx, chromedp.Sleep(600*time.Millisecond))
	}
	buf, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
	appendLog(logPath, "captured "+url)
	return buf, err
}

func joinURL(base, path string) string {
	if path == "" {
		return base
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
