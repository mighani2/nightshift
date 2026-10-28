import type { Card, ProviderInfo, Settings, Status } from "./api";

export const COLUMNS: { id: Status; title: string; hint: string }[] = [
  { id: "inbox", title: "Inbox", hint: "Drafts. Nothing here runs." },
  { id: "queue", title: "Queue", hint: "Runs tonight, or when quota is about to expire." },
  { id: "running", title: "Running", hint: "An agent is on it." },
  { id: "needs_you", title: "Needs you", hint: "A question or a failure." },
  { id: "review", title: "Review", hint: "Visible changes waiting for your OK." },
  { id: "done", title: "Done", hint: "Live." },
];

/** Columns the user may drag cards into (and out of). */
export const USER_COLUMNS: Status[] = ["inbox", "queue", "done"];

export const STATUS_LABEL: Record<Status, string> = {
  inbox: "Inbox",
  queue: "Queue",
  running: "Running",
  needs_you: "Needs you",
  review: "Review",
  done: "Done",
};

const PROJECT_HUES = [265, 200, 160, 30, 330, 100, 220, 0, 285, 45];

/** Stable hue per project id, for the little colored dot on chips. */
export function projectHue(id: string): number {
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return PROJECT_HUES[h % PROJECT_HUES.length];
}

export const PROVIDER_COLOR: Record<string, string> = {
  claude: "oklch(0.64 0.15 50)",
  codex: "oklch(0.6 0.1 200)",
  grok: "oklch(0.45 0.03 270)",
};

export function providerName(providers: ProviderInfo[], id: string) {
  return providers.find((p) => p.id === id)?.name ?? (id ? id[0].toUpperCase() + id.slice(1) : "");
}

export function modelName(providers: ProviderInfo[], providerId: string, modelId: string) {
  return providers.find((p) => p.id === providerId)?.models.find((m) => m.id === modelId)?.name ?? modelId;
}

/** "claude · opus · high", with "default" for empty parts; null when everything is default. */
export function agentLabel(card: Pick<Card, "provider" | "model" | "effort">, providers: ProviderInfo[]): string | null {
  if (!card.provider && !card.model && !card.effort) return null;
  const parts = [card.provider ? providerName(providers, card.provider) : "default", card.model ? modelName(providers, card.provider, card.model) : "default"];
  if (card.effort) parts.push(card.effort);
  return parts.join(" · ");
}

export function effectiveProvider(card: Pick<Card, "provider">, settings: Settings | null) {
  return card.provider || settings?.defaults.provider || "";
}

export function formatReset(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  const diff = d.getTime() - Date.now();
  if (diff <= 0) return "now";
  if (diff < 24 * 3600_000) return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
  if (diff < 7 * 24 * 3600_000) return d.toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit", hour12: false });
  return d.toLocaleDateString([], { day: "numeric", month: "short" });
}

export function hoursUntil(iso: string | null): number {
  if (!iso) return Infinity;
  return (new Date(iso).getTime() - Date.now()) / 3600_000;
}

export function relativeTime(iso: string): string {
  const diff = (Date.now() - new Date(iso).getTime()) / 1000;
  if (diff < 45) return "just now";
  if (diff < 3600) return `${Math.round(diff / 60)} min ago`;
  if (diff < 86400) return `${Math.round(diff / 3600)} h ago`;
  return new Date(iso).toLocaleDateString([], { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}

export function duration(startIso: string, endIso: string | null): string {
  const s = Math.max(0, ((endIso ? new Date(endIso).getTime() : Date.now()) - new Date(startIso).getTime()) / 1000);
  if (s < 60) return `${Math.round(s)}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m ${Math.round(s % 60)}s`;
  return `${Math.floor(s / 3600)}h ${Math.round((s % 3600) / 60)}m`;
}

/** Fractional position for dropping between two neighbours (either may be missing). */
export function positionBetween(prev?: number, next?: number): number {
  if (prev === undefined && next === undefined) return 1;
  if (prev === undefined) return next! - 1;
  if (next === undefined) return prev + 1;
  return (prev + next) / 2;
}

export const isWeekly = (name: string) => /week/i.test(name);
