# Nightshift — spec (MVP)

Nightshift runs kanban todo cards with the Claude, Codex and Grok CLIs on subscription
quota that would otherwise go unused (nights, the hours before a weekly reset).
You write a card and pick a project. You only look at results, never code.

## Decisions

- Cards are free text plus a project folder. No project-specific logic in Nightshift.
- Every card picks its own builder (provider, model, effort) and its own reviewer (or no review).
  The new-card form starts from the last card's choices.
- Changes with no visible effect ship automatically once all checks pass.
- Visible changes wait for you in Review (max 3 cards, configurable).
- "Live" = merge to main, push if a remote exists, run the project's deploy command,
  run its smoke test. A failed smoke test reverts and redeploys automatically.
- Web projects get before/after screenshots and an on-demand preview.
  Native Mac apps are only built; you open and test them yourself.
- First test target is the sandbox project `~/Projekte/nightshift-sandbox-web`, not real projects.

## Architecture

```
app/      Tauri 2 + React + TypeScript + Tailwind + shadcn/ui (the window you look at)
daemon/   Go service "nightshiftd" (does all the work, runs under launchd)
```

The app only talks to the daemon over HTTP on `127.0.0.1:47777`.
Closing the app never stops the night shift.

Data lives in `~/Library/Application Support/Nightshift/`:
`nightshift.db` (SQLite), `token`, `runs/<runId>/` (logs, screenshots), `worktrees/<cardId>/`.

## Card lifecycle

| Status      | Meaning                                                                 |
|-------------|-------------------------------------------------------------------------|
| `inbox`     | Draft. Never picked up.                                                 |
| `queue`     | Picked up by the scheduler when quota and time allow (or `runNow`).     |
| `running`   | An agent is working on it in its own git worktree + branch.            |
| `needs_you` | The agent asked a question, or the card failed / was rolled back.       |
| `review`    | Visible change ready: screenshots or a built app. Approve or send back. |
| `done`      | Merged, deployed, smoke test passed.                                    |

Pipeline for one card (daemon/runner.go):

1. **Worktree**: `git worktree add -b nightshift/<cardId> <dataDir>/worktrees/<cardId> <baseBranch>` (reused when it exists).
2. **Onboard** (only if the project has no profile): the build agent also fills in a profile.
3. **Build**: run the card's provider CLI headless in the worktree. The agent commits its work and
   writes `.nightshift-result.json` (git-excluded) with `status` (`done` | `question`), `question`,
   `summary`, `visible`, `howToTest`, optional `profile`, optional `nextSteps` (`[{title, prompt}]`: ready-to-paste
   prompts for follow-up sessions when the result is a plan or review; the card sheet offers Copy and
   Make card for each).
4. **Check**: run `profile.check`. On failure, one more build attempt with the error output.
5. **Code review**: the reviewer (Settings, default Codex) reviews `base...branch`, fixes and commits. Check again.
6. **Evidence**: `visible` + web → start `profile.start` for main and for the worktree, take screenshots
   with headless Chrome. `visible` + native → run `profile.build`, store `profile.appPath`.
7. **Route**: visible → `review`. Not visible → ship.
8. **Ship**: rebase the branch on base, `git merge --ff-only` in the project folder, push if a remote
   exists, `profile.deploy`, `profile.smoke`. Smoke fails → `git revert`, push, deploy again,
   card → `needs_you` with `failure`.

Scheduler (daemon/scheduler.go), every 60 s, at most `maxParallel` cards running:
a `queue` card may start if `runNow`, OR (inside the night shift (`quietHours`) AND its provider has
quota left), OR (its provider's weekly limit resets within `burnHoursBeforeReset` hours AND quota is
left), OR (it is an "after reset" card inside its fresh window, see below).
Both the builder and the reviewer provider must pass. On top of that:

- **5-hour window rule** (keeps your limit at 100 % at `workStart`): every 5-hour window Nightshift
  uses must reset by `workStart` − 10 min. With no window open, a card starts only if a window opened
  now would reset in time (for 07:00: not after 01:50). Inside an open window, a card starts only if
  that window resets in time and at least 60 min remain before the reset. Running cards are not
  killed, so a card that runs longer than that can still open a new window.
- **Per-model limits**: a model with its own weekly limit (`weekly · Fable`) is checked only against
  that one; the general `weekly` limit applies to the other models. The 5-hour session applies to all.
- **Claude weekly cap**: Claude cards on the general weekly limit (Opus, Sonnet, Haiku) don't start
  once it is at `weeklyCap` % or more, except inside the burn hours before its reset. Fable is not capped.
- **Usage limit hit**: when an agent stops on a usage limit ("You've hit your 5-hour limit · resets
  3am"), the card is not failed: it goes back to `queue` with `waitingUntil` and keeps its worktree and
  `resumeSession`. Its next build resumes that session (`claude --resume`, `codex exec resume`,
  `grok -r`) with "continue where you left off"; if the session can't be resumed it starts over
  in the same worktree. Interrupted cards start before other queued cards.
  The provider is paused until the reset in the message (else the latest reset of a window ≥ 90 %,
  else 1 h), so other cards don't run into the same limit. The 5-hour window that opens at that
  reset is exempt from the 5-hour window rule (quiet hours still apply). At startup, cards that
  failed on a limit message are queued again.
- **After reset** (`startAfter`): setting it to `"reset"` (board switch, `nightshift add|move --after reset`)
  stores when the builder's open 5-hour window resets, plus 1 min (a later usage-limit pause wins; no
  open window = now). The card waits until then, then may use the 5-hour window that opens at that
  time: it ignores the night shift for both agents, and the builder is exempt from the 5-hour window
  rule, like after a limit hit. Hard limits (95 %, limit pauses, weekly cap) still apply. Once that
  window is over the card is automatic again, so it never runs into your next day.
New cards don't start while `review` holds `maxReview` cards.

## Task cards

`kind: "task"` is for work that isn't a code change: reports, audits, research, and the agent stages
of Content Studio. Nothing about the client enters Nightshift; the card carries all it needs.

1. The agent runs headless in `<project>/<cwd>` (no worktree, no branch), with `--add-dir` for each
   of `addDirs`. Prompt: title, body, notes, and the result file instructions.
2. The agent writes the result to `resultPath` in the shape of Content Studio's
   `schemas/result.schema.json`: `status` (`done` | `question` | `failed`), `summary`, `question`,
   `outputs` (files written). `.nightshift-result.json` is git-excluded in the project.
3. `question` → `needs_you`; the session id is kept, so an answer resumes the same conversation with
   the answer as its prompt. `failed` → `needs_you` with `summary` as `failure`.
4. `done` → `check` runs in the task folder. On failure, one more attempt with the check output, then
   `needs_you`. On success → `done` with `summary`.

No review, evidence or ship step; the scheduler, quotas, usage limits and resume work as for code cards.

## Provider commands

| Provider | Command                                                                                                   |
|----------|-----------------------------------------------------------------------------------------------------------|
| claude   | `claude -p <prompt> --dangerously-skip-permissions --output-format stream-json --verbose --model <m> --effort <e>` |
| codex    | `codex exec -m <m> -c model_reasoning_effort=<e> --dangerously-bypass-approvals-and-sandbox -C <dir> <prompt>` |
| grok     | `grok -p <prompt> -m <m> --reasoning-effort <e> --always-approve --cwd <dir>`                              |

Models: Claude lists the newest model of each family with its full id (`claude-fable-5-2`, …) from
`https://api.anthropic.com/v1/models` (Claude Code login, cached 1 h; falls back to the aliases);
Codex reads `~/.codex/models_cache.json` (with each model's own effort levels); Grok reads
`~/.grok/models_cache.json`.

Delegate: Claude steps (build and review) get `--agents '{"runner":{…,"model":"haiku"}}'`, a subagent
for docker, installs, builds, test runs, servers and long logs that replies with a short summary.
`auto` (default, also `""`) adds a prompt section saying to use it when output is long or a step is slow;
`on` tells the model to always hand those steps over; `off` adds nothing. Codex and Grok ignore it.

Subagent model: `sonnet` or `haiku` sets `CLAUDE_CODE_SUBAGENT_MODEL` for Claude steps, so subagents the
model starts itself (general-purpose, Explore, …) run on that model instead of inheriting the card's.
The runner keeps its explicit Haiku. `inherit` / `""` sets nothing.

Usage: Claude from `https://api.anthropic.com/api/oauth/usage` (token from the Keychain item
`Claude Code-credentials`), Codex from the newest `rate_limits` in `~/.codex/sessions/**/*.jsonl`,
Grok from `https://cli-chat-proxy.grok.com/v1/billing?format=credits` (token from the grok CLI login in
`~/.grok/auth.json`; an `XAI_API_KEY` login has no quota and is reported as `available: false`).

## HTTP API (contract between app and daemon)

Base `http://127.0.0.1:47777`. Every request needs header `X-Nightshift-Token: <token>`;
the token is the content of `~/Library/Application Support/Nightshift/token` (the Tauri side
reads it via the `daemon_token` command). CORS allows only the Tauri origins and `http://localhost:1420`.
With `remoteAccess` on, the daemon runs `tailscale serve --bg --https=47777 http://127.0.0.1:47777` and
accepts requests without the token when `tailscale serve` proxied them for the same Tailscale login as
this Mac's own (`Tailscale-User-Login` header, loopback peer). The app finds such Macs via the
`tailnet_macs` command (`tailscale status --json`, online macOS peers).
All JSON is camelCase. Times are RFC 3339 strings. Errors: `{ "error": "message" }` with a 4xx/5xx status.

### Types (TypeScript)

```ts
type Status = "inbox" | "queue" | "running" | "needs_you" | "review" | "done";
type ProviderId = "claude" | "codex" | "grok";

interface Note { at: string; from: "you" | "agent"; text: string }

interface Card {
  id: string;
  projectId: string;
  title: string;
  body: string;
  status: Status;
  provider: ProviderId | "";   // "" = default from settings
  model: string;               // "" = default
  effort: string;              // "" = default
  reviewer: AgentPick | null;  // provider "" = no review; null on old cards = settings reviewer
  delegate: "off" | "on" | "auto" | "";  // Haiku "runner" subagent for Claude steps; "" = auto
  subagentModel: "inherit" | "sonnet" | "haiku" | "";  // model of subagents Claude starts itself; "" = inherit
  runNow: boolean;
  position: number;            // sort order inside a column, ascending
  question: string;            // set when the agent asks something (status needs_you)
  failure: string;             // set when the card failed or was rolled back (status needs_you)
  waitingUntil: string;        // ISO; last run stopped on a usage limit, card resumes after this ("" otherwise)
  resumeSession: string;       // agent session the limit stopped; the next build continues it
  startAfter: string;          // ISO; "after reset" card, may start from here in that 5-hour window ("" = automatic)
  summary: string;             // plain-language result written by the agent
  howToTest: string;
  visible: boolean;            // the change is visible in the UI
  before: string[];            // screenshot URLs (paths like /api/files/<runId>/before-1.png)
  after: string[];
  appPath: string;             // native builds: path of the built .app
  branch: string;
  notes: Note[];               // conversation: send-back feedback, answers, agent questions
  nextSteps: { title: string; prompt: string }[] | null;  // follow-up prompts from a plan/review card
  kind: "task" | "";           // "" = code card (the pipeline above); "task" see "Task cards"
  cwd: string;                 // task: start folder, relative to the project root ("" = root)
  addDirs: string[];           // task: absolute folders the agent may also work in (--add-dir)
  check: string;               // task: shell command run in cwd after the agent is done; must exit 0
  resultPath: string;          // task: absolute, or relative to cwd; "" = .nightshift-result.json in cwd
  externalRef: string;         // set by a client to find its own cards (GET /api/cards?externalRef=…)
  createdAt: string;
  updatedAt: string;
}

interface Run {
  id: string;
  cardId: string;
  step: "build" | "check" | "review" | "evidence" | "ship";
  provider: string;            // "" for non-agent steps
  model: string;
  effort: string;
  status: "running" | "ok" | "failed";
  startedAt: string;
  endedAt: string | null;
}

interface Profile {
  kind: "web" | "native" | "other";
  install: string;  // e.g. "npm ci"
  check: string;    // build + tests, must exit 0
  start: string;    // web: starts the app on $PORT
  url: string;      // web: e.g. "http://127.0.0.1:$PORT/"
  build: string;    // native: builds the app
  appPath: string;  // native: path of the built .app, relative to the repo
  deploy: string;   // runs after merge to main
  smoke: string;    // runs after deploy, must exit 0
}

interface Project {
  id: string;
  name: string;
  path: string;
  baseBranch: string;          // e.g. "main"
  profile: Profile | null;     // null until onboarded
}

interface UsageWindow { name: string; usedPercent: number; resetsAt: string | null }
interface ProviderUsage { provider: ProviderId; available: boolean; error: string; windows: UsageWindow[]; pausedUntil: string | null /* waiting for a hit limit to reset */ }
interface Usage { providers: ProviderUsage[]; updatedAt: string }

interface ModelInfo { id: string; name: string; efforts?: string[] } // efforts empty = provider's
interface AgentPick { provider: ProviderId | ""; model: string; effort: string }
interface ProviderInfo { id: ProviderId; name: string; models: ModelInfo[]; efforts: string[] }

interface AgentChoice { provider: ProviderId; model: string; effort: string }
interface Settings {
  defaults: AgentChoice;                         // last card's builder (prefills the new-card form)
  reviewer: AgentChoice & { enabled: boolean };  // last card's reviewer
  delegate: "off" | "on" | "auto" | "";          // last card's delegate mode
  subagentModel: "inherit" | "sonnet" | "haiku" | "";  // last card's subagent model (form default: sonnet)
  quietHours: { start: string; end: string };    // the night shift, "23:00", "07:00" local time
  maxReview: number;                             // default 3
  maxParallel: number;                           // default 2 (a "Run now" card doesn't wait behind a night card)
  burnHoursBeforeReset: number;                  // default 12
  workStart: string;                             // "07:00": every 5-hour window resets by then
  weeklyCap: number;                             // default 70 (% of Claude weekly), 0 = off
  paused: boolean;                               // stops the scheduler
  remoteAccess: boolean;                         // serve to your other Macs over Tailscale
}
```

### Endpoints

| Method | Path                           | Body                                   | Returns         |
|--------|--------------------------------|----------------------------------------|-----------------|
| GET    | `/api/health`                  |                                        | `{ok:true}` (no token needed) |
| GET    | `/api/cards`                   | query `externalRef` (optional): only cards with that ref | `Card[]` |
| POST   | `/api/cards`                   | `{projectId,title,body,provider?,model?,effort?,reviewer?,delegate?,subagentModel?,status?,runNow?,keepDefaults?,kind?,cwd?,addDirs?,check?,resultPath?,externalRef?}` (`cwd`…`resultPath` only with `kind:"task"`) | `Card` |
| PATCH  | `/api/cards/{id}`              | any of `title,body,projectId,provider,model,effort,reviewer,delegate,subagentModel,runNow` | `Card` |
| DELETE | `/api/cards/{id}`              |                                        | `{ok:true}`     |
| POST   | `/api/cards/{id}/move`         | `{status,position}` (user may move between inbox/queue only, and to/from done) | `Card` |
| POST   | `/api/cards/{id}/answer`       | `{text}` → note, back to `queue`       | `Card`          |
| POST   | `/api/cards/{id}/approve`      | → ship                                 | `Card`          |
| POST   | `/api/cards/{id}/send-back`    | `{text}` → note, back to `queue`       | `Card`          |
| POST   | `/api/cards/{id}/retry`        | failed card → `queue`                  | `Card`          |
| POST   | `/api/cards/{id}/preview`      | starts the worktree app                | `{url}`         |
| POST   | `/api/cards/{id}/open-app`     | `open <appPath>`                       | `{ok:true}`     |
| GET    | `/api/cards/{id}/runs`         |                                        | `Run[]`         |
| GET    | `/api/runs/{id}/log`           |                                        | `text/plain`    |
| GET    | `/api/files/{runId}/{name}`    | screenshots (token also accepted as `?token=`) | `image/png` |
| GET    | `/api/projects`                |                                        | `Project[]`     |
| POST   | `/api/projects`                | `{path,name?}`                         | `Project`       |
| PATCH  | `/api/projects/{id}`           | `{name?,baseBranch?,profile?}`         | `Project`       |
| DELETE | `/api/projects/{id}`           |                                        | `{ok:true}`     |
| GET    | `/api/usage`                   |                                        | `Usage`         |
| GET    | `/api/providers`               |                                        | `ProviderInfo[]`|
| GET    | `/api/settings`                |                                        | `Settings`      |
| PUT    | `/api/settings`                | `Settings`                             | `Settings`      |

The app polls `/api/cards` every 3 s and `/api/usage` every 60 s.

## Not in the MVP

Learning usage patterns (fixed quiet hours for now), a clip/video of the change,
menu-bar usage display, auto-spec writing for vague cards, waking the Mac (`pmset`).
