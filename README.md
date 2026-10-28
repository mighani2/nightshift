# Nightshift

Runs your kanban todo cards with the Claude, Codex and Grok CLIs on subscription quota that would
otherwise go unused: at night, and in the hours before a weekly limit resets.
You write a card and pick a project. You only look at results (screenshots or a built app), never at code.

See [SPEC.md](SPEC.md) for how it works and the API contract.

## Parts

- `daemon/`: Go service `nightshiftd`. Reads quotas, schedules cards, runs the agents in git worktrees,
  merges, deploys, smoke-tests and rolls back. Runs under launchd, so it keeps going when the app is closed.
- `app/`: Tauri 2 + React desktop app (board, review, settings). Talks to the daemon on `127.0.0.1:47777`.

## Setup

```sh
cd daemon
go build -o bin/nightshiftd .
./bin/nightshiftd install     # registers a launchd agent (starts at login, restarts on crash)
# ./bin/nightshiftd serve     # or run it in the foreground while developing

cd ../app
npm install
npm run tauri dev
```

`install` copies your current shell's `PATH` into the launchd agent, so `claude`, `codex`, `grok`,
`node` etc. resolve the same way as in your terminal. Run it again after moving any of those tools.

Requirements: the `claude`, `codex` and `grok` CLIs logged in to your subscriptions, Git, Google Chrome
(for screenshots). The Mac has to be awake at night, e.g.
`sudo pmset repeat wakeorpoweron MTWRFSU 23:00:00` and "Prevent automatic sleeping" on power.

## Using it from another Mac

Run the daemon on one Mac only (the one that stays awake at night) and publish it to your tailnet there:

```sh
tailscale serve --bg 47777                       # https://<mac>.<tailnet>.ts.net, tailnet only
cat ~/Library/Application\ Support/Nightshift/token
```

On any other Mac open the app, go to Settings → Connection → Another Mac, and enter that address and token.
Board, new cards and reviews then all go to the daemon Mac. Open preview, Open app and the folder
picker only work on the daemon Mac itself; type project paths as they are on that Mac.

## Projects

Add any git repository. The first card in a project makes the agent write a *profile* for it
(install, check, start, URL, deploy, smoke test). You can edit it under Projects.
Nightshift never pushes or deploys from a branch: only after merging to the base branch,
automatically for invisible changes, after your approval for visible ones.

Data: `~/Library/Application Support/Nightshift/` (database, logs, screenshots, worktrees).
