package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

// The CLI lets other agents (and you) put cards on the board from any terminal:
//
//	nightshift projects
//	nightshift add --title "…" --body-file task.md      (project = the git repo you are in)
//	nightshift cards --status inbox
//	nightshift move c_abc queue
//	nightshift delete c_abc
//
// It talks to the local daemon with the token in the data folder.

const cliUsage = `nightshift: put cards on the Nightshift board

  nightshift projects                       list projects (id, name, path)
  nightshift add --title T [options]        add a card to the Inbox
      --project P      project id, name or path (default: the git repo of the current folder)
      --body B         task description (or --body-file F, or "-" / stdin)
      --body-file F    read the description from a file
      --queue          put it straight into the Queue (runs tonight) instead of the Inbox
      --provider X     claude | codex | grok (default: the board's default)
      --model M        model id, e.g. claude-fable-5-2 (default: the board's default)
      --effort E       low | medium | high | xhigh | max
      --no-review      skip the code review step
      --after reset    start after the current 5-hour window resets, also outside the night shift
                       (or an RFC3339 time); the card then uses that fresh window
  nightshift cards [--status S]             list cards (inbox, queue, running, needs_you, review, done)
  nightshift move ID COLUMN [--top]         move a card to inbox, queue or done (end of the column)
      --top            put it at the top of the column instead (runs first in the Queue)
      --after reset    as for add; --after "" makes the card automatic again
  nightshift delete ID [ID...]              delete cards from the board (kept in the database; worktree and unmerged work go)
                                            (not while running)
`

func runCLI(cmd string, args []string) error {
	switch cmd {
	case "projects":
		return cliProjects()
	case "add":
		return cliAdd(args)
	case "cards":
		return cliCards(args)
	case "move":
		return cliMove(args)
	case "delete":
		return cliDelete(args)
	case "help", "-h", "--help":
		fmt.Print(cliUsage)
		return nil
	}
	fmt.Fprint(os.Stderr, cliUsage)
	os.Exit(2)
	return nil
}

func cliProjects() error {
	var ps []Project
	if err := call("GET", "/api/projects", nil, &ps); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tPATH")
	for _, p := range ps {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", p.ID, p.Name, p.Path)
	}
	return tw.Flush()
}

func cliAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	project := fs.String("project", "", "")
	title := fs.String("title", "", "")
	body := fs.String("body", "", "")
	bodyFile := fs.String("body-file", "", "")
	queue := fs.Bool("queue", false, "")
	provider := fs.String("provider", "", "")
	model := fs.String("model", "", "")
	effort := fs.String("effort", "", "")
	noReview := fs.Bool("no-review", false, "")
	after := fs.String("after", "", "")
	fs.Usage = func() { fmt.Fprint(os.Stderr, cliUsage) }
	_ = fs.Parse(args)

	if strings.TrimSpace(*title) == "" {
		return errors.New("--title is required")
	}
	text, err := readBody(*body, *bodyFile)
	if err != nil {
		return err
	}
	var ps []Project
	if err := call("GET", "/api/projects", nil, &ps); err != nil {
		return err
	}
	p, err := pickProject(ps, *project)
	if err != nil {
		return err
	}
	in := map[string]any{
		"projectId": p.ID, "title": *title, "body": text,
		"status": StatusInbox, "keepDefaults": true,
	}
	if *queue {
		in["status"] = StatusQueue
	}
	if *provider != "" {
		in["provider"], in["model"], in["effort"] = *provider, *model, *effort
	}
	if *noReview {
		in["reviewer"] = AgentChoice{}
	}
	if *after != "" {
		in["startAfter"] = *after
	}
	var c Card
	if err := call("POST", "/api/cards", in, &c); err != nil {
		return err
	}
	column := "Inbox (drag it to Queue when it's ready)"
	if c.Status == StatusQueue {
		column = "Queue (runs at the next allowed time)"
	}
	fmt.Printf("Added %s to %s: %q → %s%s\n", c.ID, p.Name, c.Title, column, startNote(c))
	return nil
}

func cliCards(args []string) error {
	fs := flag.NewFlagSet("cards", flag.ExitOnError)
	status := fs.String("status", "", "")
	_ = fs.Parse(args)
	var cs []Card
	if err := call("GET", "/api/cards", nil, &cs); err != nil {
		return err
	}
	var ps []Project
	_ = call("GET", "/api/projects", nil, &ps)
	names := map[string]string{}
	for _, p := range ps {
		names[p.ID] = p.Name
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tPROJECT\tTITLE")
	for _, c := range cs {
		if *status == "" || c.Status == *status {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.ID, c.Status, names[c.ProjectID], oneLine(c.Title, 80))
		}
	}
	return tw.Flush()
}

// cliMove moves a card the way dragging it on the board does: only to Inbox, Queue or Done.
func cliMove(args []string) error {
	fs := flag.NewFlagSet("move", flag.ExitOnError)
	top := fs.Bool("top", false, "")
	after := fs.String("after", "-", "") // "-" = leave as is
	fs.Usage = func() { fmt.Fprint(os.Stderr, cliUsage) }
	// Flags may come before or after the two arguments.
	var pos []string
	for len(args) > 0 {
		_ = fs.Parse(args)
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 2 {
		return errors.New("usage: nightshift move ID COLUMN [--top]   (COLUMN: inbox, queue or done)")
	}
	id, status := pos[0], strings.ToLower(pos[1])
	var cs []Card
	if err := call("GET", "/api/cards", nil, &cs); err != nil {
		return err
	}
	var card *Card
	edge, found := 0.0, false
	for i, c := range cs {
		if c.ID == id {
			card = &cs[i]
		}
		if c.Status == status && c.ID != id && (!found || (*top && c.Position < edge) || (!*top && c.Position > edge)) {
			edge, found = c.Position, true
		}
	}
	if card == nil {
		return fmt.Errorf("no card %q (see `nightshift cards`)", id)
	}
	position := float64(time.Now().UnixMilli())
	if found && *top {
		position = edge - 1
	} else if found && edge >= position {
		position = edge + 1
	}
	if *after != "-" {
		if err := call("PATCH", "/api/cards/"+id, map[string]any{"startAfter": *after}, nil); err != nil {
			return err
		}
	}
	var c Card
	if err := call("POST", "/api/cards/"+id+"/move", map[string]any{"status": status, "position": position}, &c); err != nil {
		return err
	}
	fmt.Printf("Moved %s %q: %s → %s%s\n", c.ID, oneLine(c.Title, 60), card.Status, c.Status, startNote(c))
	return nil
}

// cliDelete deletes cards the way the board's Delete does: the card leaves the board and its worktree
// and unmerged work go; the card and its runs stay in the database.
func cliDelete(ids []string) error {
	if len(ids) == 0 {
		return errors.New("usage: nightshift delete ID [ID...]   (see `nightshift cards`)")
	}
	var cs []Card
	if err := call("GET", "/api/cards", nil, &cs); err != nil {
		return err
	}
	titles := map[string]string{}
	for _, c := range cs {
		titles[c.ID] = c.Title
	}
	var failed []string
	for _, id := range ids {
		title, known := titles[id]
		if !known {
			fmt.Fprintf(os.Stderr, "no card %q (see `nightshift cards`)\n", id)
			failed = append(failed, id)
			continue
		}
		if err := call("DELETE", "/api/cards/"+id, nil, nil); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", id, err)
			failed = append(failed, id)
			continue
		}
		fmt.Printf("Deleted %s %q\n", id, oneLine(title, 60))
	}
	if len(failed) > 0 {
		return fmt.Errorf("not deleted: %s", strings.Join(failed, ", "))
	}
	return nil
}

// startNote tells when a "start after reset" card may start, in local time.
func startNote(c Card) string {
	at, err := time.Parse(time.RFC3339, c.StartAfter)
	if c.StartAfter == "" || err != nil {
		return ""
	}
	return ", starts after " + at.Local().Format("Mon 15:04")
}

// readBody takes --body, --body-file, or stdin when the body is "-" or piped in.
func readBody(body, file string) (string, error) {
	switch {
	case file != "":
		b, err := os.ReadFile(file)
		return string(b), err
	case body == "-":
		b, err := io.ReadAll(os.Stdin)
		return string(b), err
	case body != "":
		return body, nil
	}
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice == 0 {
		b, err := io.ReadAll(os.Stdin)
		return string(b), err
	}
	return "", nil
}

// pickProject finds a project by id, name or path; with none given, the one containing the
// current folder's git repository.
func pickProject(ps []Project, want string) (Project, error) {
	if want == "" {
		top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			return Project{}, errors.New("not inside a git repository: pass --project (see `nightshift projects`)")
		}
		want = strings.TrimSpace(string(top))
	}
	abs := want
	if a, err := filepath.Abs(want); err == nil {
		abs = a
	}
	for _, p := range ps {
		if p.ID == want || strings.EqualFold(p.Name, want) || samePath(p.Path, abs) {
			return p, nil
		}
	}
	return Project{}, fmt.Errorf("no Nightshift project matches %q: add it in the app first, or see `nightshift projects`", want)
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// call sends one request to the local daemon and decodes the JSON answer into out.
func call(method, path string, in, out any) error {
	token, err := os.ReadFile(filepath.Join(dataDir(), "token"))
	if err != nil {
		return errors.New("no Nightshift token found: is the daemon installed on this Mac?")
	}
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://"+listenAddr+path, body)
	req.Header.Set("X-Nightshift-Token", strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return errors.New("the Nightshift daemon isn't running (start it with `nightshiftd install`)")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("nightshift: %s", e.Error)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
