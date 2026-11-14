// Typed client for the nightshiftd HTTP API. Types mirror SPEC.md exactly.
import { invoke, isTauri } from "@tauri-apps/api/core";

export type Status = "inbox" | "queue" | "running" | "needs_you" | "review" | "done";
export type ProviderId = "claude" | "codex" | "grok";
export type Delegate = "off" | "on" | "auto";
export type SubagentModel = "inherit" | "sonnet" | "haiku";

export interface Note {
  at: string;
  from: "you" | "agent";
  text: string;
}

export interface NextStep {
  title: string;
  prompt: string;
}

export interface Card {
  id: string;
  projectId: string;
  title: string;
  body: string;
  status: Status;
  provider: ProviderId | "";
  model: string;
  effort: string;
  /** Reviews and fixes the branch after the build; provider "" = no review. null on old cards. */
  reviewer?: AgentPick | null;
  /** Claude steps only: a cheap Haiku "runner" for docker, builds, tests and logs. "" = auto. */
  delegate: Delegate | "";
  /** Model of subagents a Claude step starts itself; "" = inherit (old cards). */
  subagentModel: SubagentModel | "";
  runNow: boolean;
  position: number;
  question: string;
  failure: string;
  /** Last run stopped on a usage limit: queued again, resumes after this time (ISO). */
  waitingUntil?: string;
  /** "Start after reset": the card may start from this time (ISO), also outside the night shift. */
  startAfter?: string;
  summary: string;
  howToTest: string;
  visible: boolean;
  before: string[];
  after: string[];
  appPath: string;
  branch: string;
  notes: Note[];
  /** Ready-to-paste prompts for follow-up sessions when the result is a plan or review. */
  nextSteps?: NextStep[] | null;
  /** "task": runs the agent in cwd and reads its result file; no worktree, review or ship. "" = code card. */
  kind?: "task" | "";
  cwd?: string;          // task folder, relative to the project root
  addDirs?: string[];    // absolute folders the task agent may also work in
  check?: string;        // shell command run in cwd after the task; must exit 0
  resultPath?: string;   // absolute, or relative to cwd; "" = .nightshift-result.json
  externalRef?: string;  // set by clients (Content Studio) to find their cards
  createdAt: string;
  updatedAt: string;
}

export interface Run {
  id: string;
  cardId: string;
  step: "build" | "check" | "review" | "evidence" | "ship";
  provider: string;
  model: string;
  effort: string;
  status: "running" | "ok" | "failed";
  startedAt: string;
  endedAt: string | null;
}

export interface Profile {
  kind: "web" | "native" | "other";
  install: string;
  check: string;
  start: string;
  url: string;
  build: string;
  appPath: string;
  deploy: string;
  smoke: string;
}

export interface Project {
  id: string;
  name: string;
  path: string;
  baseBranch: string;
  profile: Profile | null;
}

export interface UsageWindow {
  name: string;
  usedPercent: number;
  resetsAt: string | null;
}
export interface ProviderUsage {
  provider: ProviderId;
  available: boolean;
  error: string;
  windows: UsageWindow[];
  /** Set while Nightshift waits for a usage limit a run hit to reset. */
  pausedUntil?: string | null;
}
export interface Usage {
  providers: ProviderUsage[];
  updatedAt: string;
}

export interface ModelInfo {
  id: string;
  name: string;
  /** Effort levels this model supports; empty = the provider's list. */
  efforts?: string[];
}

/** A card's provider/model/effort; provider "" = none (reviewer) or not set. */
export interface AgentPick {
  provider: ProviderId | "";
  model: string;
  effort: string;
}
export interface ProviderInfo {
  id: ProviderId;
  name: string;
  models: ModelInfo[];
  efforts: string[];
}

export interface AgentChoice {
  provider: ProviderId;
  model: string;
  effort: string;
}
export interface Settings {
  defaults: AgentChoice;
  reviewer: AgentChoice & { enabled: boolean };
  delegate: Delegate | "";
  subagentModel: SubagentModel | "";
  quietHours: { start: string; end: string };
  maxReview: number;
  maxParallel: number;
  burnHoursBeforeReset: number;
  workStart: string;
  weeklyCap: number;
  paused: boolean;
  remoteAccess: boolean;
}

export interface NewCard {
  projectId: string;
  title: string;
  body: string;
  provider?: ProviderId | "";
  model?: string;
  effort?: string;
  reviewer?: AgentPick;
  delegate?: Delegate;
  subagentModel?: SubagentModel;
  status?: Status;
}

export type CardPatch = Partial<Pick<Card, "title" | "body" | "projectId" | "provider" | "model" | "effort" | "reviewer" | "delegate" | "subagentModel" | "runNow">> & { startAfter?: string /* "reset", ISO or "" */ };
export type ProjectPatch = { name?: string; baseBranch?: string; profile?: Profile | null };

const LOCAL_URL = "http://127.0.0.1:47777";
const REMOTE_KEY = "nightshift.remote";

/**
 * A daemon on another Mac, reached through its `tailscale serve` address. It trusts requests from the
 * owner's Tailscale login, so no token is needed. Null means the daemon on this Mac.
 */
export type Remote = { url: string; name: string };

export function getRemote(): Remote | null {
  try {
    const r = JSON.parse(localStorage.getItem(REMOTE_KEY) ?? "null");
    return r?.url && r?.name ? r : null;
  } catch {
    return null;
  }
}

export function setRemote(r: Remote | null) {
  if (r) localStorage.setItem(REMOTE_KEY, JSON.stringify(r));
  else localStorage.removeItem(REMOTE_KEY);
  resetToken();
}

export type TailnetMac = { name: string; host: string };

/** The other Macs on this Mac's tailnet that are online. */
export const tailnetMacs = () => invoke<TailnetMac[]>("tailnet_macs");

export const remoteUrl = (host: string) => `https://${host}:47777`;

/** True when Nightshift answers on that Mac and lets this one in. */
export async function canConnect(url: string): Promise<boolean> {
  try {
    const res = await fetch(`${url}/api/settings`, { signal: AbortSignal.timeout(5000) });
    return res.ok;
  } catch {
    return false;
  }
}

export function daemonUrl(): string {
  return getRemote()?.url ?? LOCAL_URL;
}

/** Thrown when the daemon can't be reached or the token is missing/rejected. */
export class DaemonUnavailableError extends Error {
  constructor(
    message: string,
    public reason: "token" | "unreachable",
  ) {
    super(message);
  }
}

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}

// Browser-only dev mode (`VITE_MOCK=1 npm run dev`) answers from an in-memory mock.
const MOCK = !isTauri() && import.meta.env.VITE_MOCK === "1";

let token: string | null = null;

async function getToken(): Promise<string> {
  if (token) return token;
  if (MOCK) return (token = "mock");
  if (getRemote()) return ""; // the other Mac trusts the Tailscale login instead
  if (!isTauri()) {
    const envToken = import.meta.env.VITE_NIGHTSHIFT_TOKEN as string | undefined;
    if (envToken) return (token = envToken);
    throw new DaemonUnavailableError("Not running inside Tauri and no VITE_NIGHTSHIFT_TOKEN set", "token");
  }
  try {
    token = await invoke<string>("daemon_token");
    return token;
  } catch (e) {
    throw new DaemonUnavailableError(String(e), "token");
  }
}

/** Forget the cached token so the next request reads it again (the daemon may have rotated it). */
export function resetToken() {
  token = null;
}

async function request<T>(method: string, path: string, body?: unknown, asText = false): Promise<T> {
  const t = await getToken();
  if (MOCK) {
    const { mockRequest } = await import("./mock");
    return mockRequest(method, path, body) as Promise<T>;
  }
  let res: Response;
  try {
    res = await fetch(daemonUrl() + path, {
      method,
      headers: {
        "X-Nightshift-Token": t,
        ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new DaemonUnavailableError("Daemon unreachable", "unreachable");
  }
  if (res.status === 401 || res.status === 403) {
    resetToken();
    throw new DaemonUnavailableError("Token rejected by daemon", "token");
  }
  if (!res.ok) {
    let msg = `${res.status} ${res.statusText}`;
    try {
      const j = await res.json();
      if (j?.error) msg = j.error;
    } catch {
      /* not JSON */
    }
    throw new ApiError(msg, res.status);
  }
  return (asText ? res.text() : res.json()) as Promise<T>;
}

const enc = encodeURIComponent;

export const api = {
  cards: () => request<Card[]>("GET", "/api/cards"),
  createCard: (c: NewCard) => request<Card>("POST", "/api/cards", c),
  updateCard: (id: string, patch: CardPatch) => request<Card>("PATCH", `/api/cards/${enc(id)}`, patch),
  deleteCard: (id: string) => request<{ ok: true }>("DELETE", `/api/cards/${enc(id)}`),
  moveCard: (id: string, status: Status, position: number) => request<Card>("POST", `/api/cards/${enc(id)}/move`, { status, position }),
  answer: (id: string, text: string) => request<Card>("POST", `/api/cards/${enc(id)}/answer`, { text }),
  approve: (id: string) => request<Card>("POST", `/api/cards/${enc(id)}/approve`),
  sendBack: (id: string, text: string) => request<Card>("POST", `/api/cards/${enc(id)}/send-back`, { text }),
  retry: (id: string) => request<Card>("POST", `/api/cards/${enc(id)}/retry`),
  preview: (id: string) => request<{ url: string }>("POST", `/api/cards/${enc(id)}/preview`),
  openApp: (id: string) => request<{ ok: true }>("POST", `/api/cards/${enc(id)}/open-app`),
  runs: (cardId: string) => request<Run[]>("GET", `/api/cards/${enc(cardId)}/runs`),
  runLog: (runId: string) => request<string>("GET", `/api/runs/${enc(runId)}/log`, undefined, true),

  projects: () => request<Project[]>("GET", "/api/projects"),
  createProject: (p: { path: string; name?: string }) => request<Project>("POST", "/api/projects", p),
  updateProject: (id: string, patch: ProjectPatch) => request<Project>("PATCH", `/api/projects/${enc(id)}`, patch),
  deleteProject: (id: string) => request<{ ok: true }>("DELETE", `/api/projects/${enc(id)}`),

  health: () => request<{ ok: boolean; name?: string }>("GET", "/api/health"),
  usage: () => request<Usage>("GET", "/api/usage"),
  providers: () => request<ProviderInfo[]>("GET", "/api/providers"),
  settings: () => request<Settings>("GET", "/api/settings"),
  saveSettings: (s: Settings) => request<Settings>("PUT", "/api/settings", s),
};

/** URL for a screenshot path like `/api/files/<runId>/before-1.png` (token goes in the query string). */
export function fileUrl(path: string): string {
  if (/^(data:|blob:|https?:)/.test(path)) return path;
  const sep = path.includes("?") ? "&" : "?";
  return `${daemonUrl()}${path}${sep}token=${enc(token ?? "")}`;
}
