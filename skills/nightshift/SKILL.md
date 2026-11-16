---
name: nightshift
description: Put a task on the user's Nightshift board so an AI agent builds it unattended at night. Use when the user says "put this into Nightshift", "add a Nightshift card", "let Nightshift do this tonight", "queue this for tonight", or asks to hand off work from this conversation to Nightshift.
---

# Nightshift: hand a task to the night shift

Nightshift is the user's local kanban board. Cards in its **Queue** are built overnight by an AI
agent (Claude, Codex or Grok) in a git worktree, checked, reviewed by a second agent, then merged
(invisible changes) or shown to the user for approval with screenshots (visible changes).
Cards in the **Inbox** are a backlog: nothing there runs until the user moves them to the Queue.

## Command

```sh
nightshift projects                                   # list projects (id, name, path)
nightshift add --title "…" --body-file /path/task.md  # add to the Inbox (default)
nightshift cards [--status inbox|queue|…]             # list cards (id, status, project, title)
nightshift move <card-id> inbox|queue|done [--top]    # move a card; --top = top of the column
nightshift delete <card-id> [<card-id>...]            # delete cards from the board
```

- The project defaults to the git repository of the current folder. Otherwise pass
  `--project <id | name | path>`. If the repo is not a Nightshift project, say so: the user adds it
  in the app first.
- The body can also come from `--body "…"` or stdin (`--body -`). For anything longer than two
  lines, write it to a temp file and use `--body-file`.
- `--queue` puts the card straight into the Queue. Use it **only** when the user says it is ready
  to run ("queue it", "run it tonight"). "Put it into Nightshift" means the Inbox.
- `--provider claude|codex|grok --model <id> --effort <level>` only when the user names an agent;
  otherwise the board's defaults apply. `--no-review` skips the review step, only on request.
- `nightshift move` only on request ("queue card X", "move it back to the Inbox"). It works like
  dragging on the board: only to Inbox, Queue or Done, never while the card is running. `--top` puts
  it first in the column, so in the Queue it runs next. Moving to Done archives the card and drops
  unmerged work.
- `nightshift delete` only when the user explicitly asks to delete a card. The card and its runs
  stay in the database, but it leaves the board and the CLI, and its worktree and any unmerged work
  are gone. Running cards can't be deleted. To just get a card
  off the board, prefer `nightshift move <id> done`.
- One card = one shippable piece of work. Split big work into several cards, each one able to
  ship on its own, and add them in the order they should run.

## Writing the card: the agent sees nothing but the card

The night agent gets the title, the body and the project's profile. It does **not** see this
conversation, your memory, the user's files outside the repo, or anything you looked at. Nobody
is awake to answer: when it is unsure, it stops and asks, and the card waits a day. So the body must
stand on its own.

Write the body in Markdown with these sections (leave out the ones that don't apply):

```markdown
## Goal
What should be true when this is done, and why the user wants it. One short paragraph.

## Context
Everything from this conversation the agent needs: decisions already made (and the options
rejected, so it doesn't reopen them), the user's preferences, relevant facts, links, error
messages or logs copied in full. Name files, routes, components and functions by their real paths.

## What to do
Concrete steps or the required behaviour. Exact texts (UI copy, messages) in the language the app
uses. Field names and formats that must match the backend.

## Out of scope
What not to touch or change.

## Done when
Checkable acceptance criteria: what a user clicks and sees, which command passes, which test exists.
```

Rules:

- Resolve open questions with the user **before** adding the card. Don't leave choices to the agent
  unless the user said "your call".
- Be specific: "the Save button in `apps/web/src/app/settings/page.tsx` stays disabled until the
  form is valid", not "improve the settings form".
- Copy facts in; don't point to things the agent can't reach ("as discussed", "see above", a file
  in ~/Downloads, a screenshot in this chat).
- No secrets or production credentials in the card.
- Title: short, imperative, what the user will recognise on the board ("Settings: validate the form
  before saving").

## After adding

Tell the user the card id, the project and the column, in one line. If it went to the Inbox, remind
them to drag it to the Queue when it is ready.
