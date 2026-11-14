package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func buildPrompt(card Card, project Project, wt, checkOutput string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You are working unattended on a task from a kanban board. Nobody is watching this session, so never wait for input.

Project: %s
Working directory: %s (a git worktree on branch %s, based on %s)
`, project.Name, wt, card.Branch, project.BaseBranch)

	if project.Profile != nil {
		p, _ := json.MarshalIndent(project.Profile, "", "  ")
		fmt.Fprintf(&b, "\nProject profile (how to install, check, start and deploy it):\n%s\n", p)
	}

	fmt.Fprintf(&b, "\n## Task\n\n%s\n\n%s\n", card.Title, strings.TrimSpace(card.Body))
	writeNotes(&b, card.Notes)

	if checkOutput != "" {
		fmt.Fprintf(&b, "\n## The checks failed after your previous attempt\n\n```\n%s\n```\nFix the cause.\n", tail(checkOutput, 4000))
	}

	b.WriteString(`
## Rules

- Work only inside the working directory. Do not push, merge, deploy, or switch branches.
- Never use production credentials or secrets.
- Do the whole task, run the project's checks and fix what fails.
- Commit your work on the current branch with clear commit messages.
- If the task is too unclear to do well, do not guess: answer with status "question" and one concrete question.

## When you are finished

Write the file ` + resultFile + ` in the repository root (it is git-ignored) with this JSON:

{
  "status": "done" or "question",
  "question": "only when status is question",
  "summary": "2-3 sentences in plain language for a non-developer: what changed",
  "visible": true if a user can see the change in the app's UI, otherwise false,
  "howToTest": "what to click or try to see the change",
  "screens": [{"path": "/relative/url", "script": "optional JavaScript run in the page before the screenshot, e.g. clicks or typing that make the change visible"}] (web apps only, at most 3; the browser starts with empty storage),
  "nextSteps": [{"title": "short name of the step", "prompt": "the full prompt"}] (see below; usually empty)`)

	if project.Profile == nil {
		b.WriteString(`,
  "profile": {
    "kind": "web" | "native" | "other",
    "install": "command that installs dependencies, or empty",
    "check": "command that builds and runs the tests; must exit 0 when everything is fine",
    "start": "web only: command that serves the app on port $PORT",
    "url": "web only: URL of the running app, e.g. http://127.0.0.1:$PORT/",
    "build": "native only: command that builds the app",
    "appPath": "native only: path of the built .app relative to the repo root",
    "deploy": "command that deploys the app, or empty",
    "smoke": "command that checks the deployed app works, or empty"
  }
}

This project has no Nightshift profile yet, so inspect it and fill in "profile". Use empty strings
for anything that doesn't exist. Only fill in "deploy" if the repository clearly defines how it is deployed.`)
	} else {
		b.WriteString("\n}")
	}
	b.WriteString(`

## nextSteps

Fill "nextSteps" only when your result is a plan, review, audit or analysis that someone else will
act on in later sessions. Leave it empty for ordinary changes. Write the prompts the owner pastes
into a fresh coding session, in the order they should run, one session each:
- Each prompt stands on its own: the file to read with its path and section, the project's rules
  that apply (checks, commits, handoff), what to do and where to stop.
- If the owner must decide something first, that is the first step: a prompt that walks them through
  the open decisions one question at a time, with your recommendation first, records the answers
  in the plan and implements nothing.
- Keep the list to the steps worth a session of their own; name the rest in the plan.
`)
	b.WriteString("\n")
	return b.String()
}

// taskPrompt is the prompt of a task card: run in a folder, write the result file, nothing else.
func taskPrompt(card Card, project Project, dir, resultPath, checkOutput string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You are working unattended on a task from a kanban board. Nobody is watching this session, so never wait for input.

Project: %s
Working directory: %s
`, project.Name, dir)
	if len(card.AddDirs) > 0 {
		fmt.Fprintf(&b, "You may also read and write in: %s\n", strings.Join(card.AddDirs, ", "))
	}

	fmt.Fprintf(&b, "\n## Task\n\n%s\n\n%s\n", card.Title, strings.TrimSpace(card.Body))
	writeNotes(&b, card.Notes)

	if checkOutput != "" {
		fmt.Fprintf(&b, "\n## The check failed after your previous attempt\n\n```\n%s\n```\nFix the cause.\n", tail(checkOutput, 4000))
	}
	if card.Check != "" {
		fmt.Fprintf(&b, "\nWhen you are done, this check runs in the working directory and must exit 0: `%s`\n", card.Check)
	}

	fmt.Fprintf(&b, `
## Rules

- Work only inside the working directory and the folders named above.
- Do not commit, push, merge, deploy or switch branches unless the task says so.
- Never use production credentials or secrets.
- If the task is too unclear to do well, do not guess: answer with status "question" and one concrete question.

## When you are finished

Write the file %s with this JSON:

{
  "status": "done", "question" or "failed",
  "summary": "2-3 sentences in plain language: what you did, or why it failed",
  "question": "only when status is question: one concrete question",
  "outputs": ["files you wrote, as paths relative to the folder they belong to"]
}
`, resultPath)
	return b.String()
}

// writeNotes adds the card's conversation to a prompt.
func writeNotes(b *strings.Builder, notes []Note) {
	if len(notes) == 0 {
		return
	}
	b.WriteString("\n## Conversation so far (oldest first)\n\n")
	for _, n := range notes {
		who := "Owner"
		if n.From == "agent" {
			who = "Agent"
		}
		fmt.Fprintf(b, "- %s: %s\n", who, n.Text)
	}
	b.WriteString("\nThe owner's latest messages take priority over the original task text.\n")
}

func reviewPrompt(card Card, project Project) string {
	return fmt.Sprintf(`You are reviewing work done unattended by another AI agent. Nobody is watching this session.

The task was:
%s

%s

Review the changes on this branch compared to %s (run: git diff %s...HEAD).
Look for bugs, security problems, missing pieces of the task and broken tests.
Fix real problems directly in the code and commit the fixes. Do not refactor for style and do not
add features nobody asked for. If everything is fine, change nothing.
Do not push, merge, deploy or switch branches.
`, card.Title, strings.TrimSpace(card.Body), project.BaseBranch, project.BaseBranch)
}

// runnerAgents defines the cheap subagent a Claude builder gets when a card has Delegate on.
const runnerAgents = `{"runner":{"description":"Runs mechanical steps for you: docker and docker compose, installing dependencies, builds, test runs, starting servers, reading long logs. Returns a short summary.","prompt":"You run commands for another agent working unattended. Do exactly what you are asked: run the commands, read their output and logs. Do not edit source code unless the request says so. Reply in at most 15 lines: what you ran, whether it passed, and only the error lines that matter, quoted exactly with file:line.","model":"haiku"}}`

// delegateOn and delegateAuto are added to a Claude step's prompt when the runner is available.
const delegateOn = `
## Hand mechanical work to the runner

You run on an expensive model with a tight limit. Hand mechanical steps to the "runner" subagent
(Agent tool, subagent_type "runner"): docker and docker compose, installing dependencies, builds,
test runs, starting servers, and reading long logs. Tell it exactly what to run and what to report.
Do the thinking yourself: reading and writing code, design, deciding what to fix.
Run a single short command yourself when you need its full output.
`

const delegateAuto = `
## A cheap helper for mechanical work

A "runner" subagent (Agent tool, subagent_type "runner") runs on a cheap model. Use it when a step's
output is long or the step is slow, e.g. docker, installs, builds, full test runs, digging through
logs: it reports back a short summary instead of the whole output. Do short commands yourself, and
keep the thinking (reading and writing code, design, deciding what to fix) on your own model.
`

func validDelegate(m string) bool { return m == "" || m == "off" || m == "on" || m == "auto" }

func validSubagentModel(m string) bool {
	return m == "" || m == "inherit" || m == "sonnet" || m == "haiku"
}

// claudeOpts are the Claude-only extras of one run.
type claudeOpts struct {
	Agents        string // --agents JSON, "" = none
	SubagentModel string // CLAUDE_CODE_SUBAGENT_MODEL, "" = subagents use the step's model
	// Session fields apply to every provider. SessionID names a new session (Claude, Grok; Codex
	// picks its own), Resume continues an earlier one instead of starting fresh.
	SessionID string
	Resume    string
	// AddDirs are extra folders the agent may work in (task cards), passed as --add-dir.
	AddDirs []string
}

// resumePrompt continues a build session that a usage limit stopped.
const resumePrompt = `The usage limit that stopped you has reset. Continue exactly where you left off and finish the task,
including writing the result file as instructed at the start.`

// answerPrompt continues a session that stopped on a question, once the owner has answered.
func answerPrompt(answer string) string {
	return "The owner answered your question:\n\n" + answer +
		"\n\nContinue the task and write the result file as instructed at the start."
}

// claudeOptions adds the runner subagent (per the card's delegate mode) and the subagent model to a
// Claude step. Other providers get the prompt back unchanged.
func claudeOptions(card Card, choice AgentChoice, prompt string) (string, claudeOpts) {
	var o claudeOpts
	if choice.Provider != "claude" {
		return prompt, o
	}
	if card.SubagentModel == "sonnet" || card.SubagentModel == "haiku" {
		o.SubagentModel = card.SubagentModel
	}
	switch card.Delegate {
	case "off":
	case "on":
		prompt, o.Agents = prompt+delegateOn, runnerAgents
	default:
		prompt, o.Agents = prompt+delegateAuto, runnerAgents
	}
	return prompt, o
}
