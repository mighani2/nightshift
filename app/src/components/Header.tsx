import { useState } from "react";
import { FolderGit2, Flame, Hourglass, Monitor, Moon, Pause, Plus, Settings2 } from "lucide-react";
import { motion } from "motion/react";
import { api, type ProviderUsage } from "@/lib/api";
import { cn } from "@/lib/utils";
import { formatReset, hoursUntil, isWeekly, PROVIDER_COLOR } from "@/lib/format";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ConnectionDialog } from "./ConnectionDialog";

interface Props {
  onNewCard: () => void;
  onProjects: () => void;
  onSettings: () => void;
}

export function Header({ onNewCard, onProjects, onSettings }: Props) {
  const { usage, providers, settings, daemonName, run, refreshMeta } = useStore();
  const [connectionOpen, setConnectionOpen] = useState(false);

  const togglePause = async () => {
    if (!settings) return;
    const next = { ...settings, paused: !settings.paused };
    const saved = await run(() => api.saveSettings(next), next.paused ? "Night shift paused" : "Night shift resumed");
    if (saved) void refreshMeta();
  };

  const paused = settings?.paused ?? false;

  return (
    <header
      data-tauri-drag-region
      className="relative z-20 flex h-14 shrink-0 items-center gap-4 border-b border-foreground/[0.06] bg-background/40 pr-4 pl-[84px] backdrop-blur-xl"
    >
      <div data-tauri-drag-region className="flex items-center gap-2">
        <div className="grid size-6 place-items-center rounded-md bg-gradient-to-br from-violet-400 to-indigo-600 shadow-[0_0_18px_-2px] shadow-violet-500/60">
          <Moon className="size-3.5 text-white" strokeWidth={2.5} />
        </div>
        <span data-tauri-drag-region className="text-[15px] font-semibold tracking-tight">
          Nightshift
        </span>
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              onClick={() => setConnectionOpen(true)}
              className="ml-1 flex h-7 max-w-56 items-center gap-1.5 rounded-full border border-foreground/[0.1] bg-card px-2.5 text-xs font-medium transition-colors hover:border-foreground/20"
            >
              <Monitor className="size-3.5 shrink-0 text-violet" />
              <span className="truncate">{daemonName || "…"}</span>
            </button>
          </TooltipTrigger>
          <TooltipContent>Cards run on this Mac. Click to switch.</TooltipContent>
        </Tooltip>
      </div>

      <div
        data-tauri-drag-region
        className="flex min-w-0 flex-1 items-center overflow-hidden"
      >
        {usage && <UsageMeters usage={usage.providers} names={(id) => providers.find((x) => x.id === id)?.name ?? id} />}
      </div>

      <div className="flex shrink-0 items-center gap-1.5">
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              onClick={togglePause}
              disabled={!settings}
              className={cn(
                "flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors",
                paused ? "border-amber/30 bg-amber/10 text-amber hover:bg-amber/15" : "border-emerald/25 bg-emerald/10 text-emerald hover:bg-emerald/15",
              )}
            >
              {paused ? <Pause className="size-3.5" /> : <span className="glow-pulse size-1.5 rounded-full bg-emerald shadow-[0_0_8px] shadow-emerald" />}
              {paused ? "Paused" : "On shift"}
            </button>
          </TooltipTrigger>
          <TooltipContent>{paused ? "Resume the scheduler" : "Pause the scheduler (running cards finish)"}</TooltipContent>
        </Tooltip>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon" onClick={onProjects}>
              <FolderGit2 />
            </Button>
          </TooltipTrigger>
          <TooltipContent>Projects</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon" onClick={onSettings}>
              <Settings2 />
            </Button>
          </TooltipTrigger>
          <TooltipContent>Settings</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              onClick={onNewCard}
              className="ml-1 gap-1.5 bg-gradient-to-b from-violet-500 to-indigo-600 pr-3 text-white shadow-[0_6px_20px_-6px] shadow-violet-600/70 hover:from-violet-400 hover:to-indigo-500"
            >
              <Plus className="size-4" />
              New card
            </Button>
          </TooltipTrigger>
          <TooltipContent>⌘N</TooltipContent>
        </Tooltip>
      </div>
      <ConnectionDialog open={connectionOpen} onOpenChange={setConnectionOpen} />
    </header>
  );
}

/** Most used window first: that's the limit that stops a provider. */
const tightest = (u: ProviderUsage) => [...u.windows].sort((a, b) => b.usedPercent - a.usedPercent)[0];

// Expiring: weekly quota resets within 12 h while more than 30 % is still unused.
function expiringWeekly(u: ProviderUsage) {
  const weekly = u.windows.find((w) => isWeekly(w.name));
  return weekly && hoursUntil(weekly.resetsAt) <= 12 && 100 - weekly.usedPercent > 30 ? weekly : undefined;
}

const isPaused = (u: ProviderUsage) => !!u.pausedUntil && new Date(u.pausedUntil).getTime() > Date.now();

const usageColor = (pct: number) => (pct >= 85 ? "var(--destructive)" : pct >= 60 ? "var(--amber)" : "var(--violet)");

/** One compact pill per provider; each opens its own details, so the header stays short as providers are added. */
function UsageMeters({ usage, names }: { usage: ProviderUsage[]; names: (id: string) => string }) {
  return (
    <div className="flex min-w-0 items-center gap-1.5">
      {usage.map((u) => (
        <Popover key={u.provider}>
          <PopoverTrigger asChild>
            <button className="shrink-0 rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring/50">
              <ProviderPill usage={u} name={names(u.provider)} />
            </button>
          </PopoverTrigger>
          <PopoverContent align="start" className="w-[340px] p-0">
            <ProviderDetails usage={u} name={names(u.provider)} />
          </PopoverContent>
        </Popover>
      ))}
    </div>
  );
}

function ProviderPill({ usage, name }: { usage: ProviderUsage; name: string }) {
  const top = usage.available ? tightest(usage) : undefined;
  const expiring = !!expiringWeekly(usage);
  const paused = isPaused(usage);
  return (
    <span
      className={cn(
        "flex h-7 shrink-0 items-center gap-1.5 rounded-full border px-2.5 text-xs font-medium transition-colors hover:border-foreground/20",
        expiring ? "border-amber/40 bg-amber/[0.08]" : "border-foreground/[0.1] bg-card",
      )}
    >
      <span className="size-1.5 rounded-full" style={{ background: PROVIDER_COLOR[usage.provider] }} />
      {name}
      {top ? (
        <>
          <Ring pct={top.usedPercent} />
          <span className="text-muted-foreground tabular-nums">{Math.round(top.usedPercent)}%</span>
        </>
      ) : (
        <span className="text-muted-foreground">–</span>
      )}
      {expiring && <Flame className="size-3.5 text-amber" />}
      {paused && <Hourglass className="size-3.5 text-amber" />}
    </span>
  );
}

function ProviderDetails({ usage, name }: { usage: ProviderUsage; name: string }) {
  const expiring = expiringWeekly(usage);
  return (
    <div className="flex flex-col gap-2.5 px-4 py-3.5">
      <p className="flex items-center gap-2 text-sm font-semibold">
        <span className="size-2 rounded-full" style={{ background: PROVIDER_COLOR[usage.provider] }} />
        {name}
      </p>
      {isPaused(usage) && (
        <p className="flex items-center gap-1.5 text-xs font-medium text-amber">
          <Hourglass className="size-3.5" />
          A run hit the usage limit. Queued cards wait until {formatReset(usage.pausedUntil!)}.
        </p>
      )}
      {!usage.available && <p className="text-xs text-muted-foreground">{usage.error || "No quota data."} Runs only during the night shift.</p>}
      {usage.windows.map((w) => {
        const pct = Math.max(0, Math.min(100, w.usedPercent));
        const reset = formatReset(w.resetsAt);
        return (
          <div key={w.name} className="flex flex-col gap-1">
            <div className="flex items-baseline justify-between text-xs">
              <span className="font-medium capitalize">{w.name}</span>
              <span className="text-muted-foreground tabular-nums">
                {Math.round(pct)}% used{reset && ` · resets ${reset}`}
              </span>
            </div>
            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
              <div className="h-full rounded-full transition-[width] duration-700" style={{ width: `${pct}%`, background: usageColor(pct) }} />
            </div>
          </div>
        );
      })}
      {expiring && (
        <p className="flex items-center gap-1.5 text-xs font-medium text-amber">
          <Flame className="size-3.5" />
          {100 - Math.round(expiring.usedPercent)}% of the weekly quota resets unused in {Math.max(1, Math.round(hoursUntil(expiring.resetsAt)))} h,
          so queued cards run now.
        </p>
      )}
    </div>
  );
}

function Ring({ pct }: { pct: number }) {
  const p = Math.max(0, Math.min(100, pct));
  const r = 6.5;
  const c = 2 * Math.PI * r;
  return (
    <svg viewBox="0 0 16 16" className="size-4 -rotate-90">
      <circle cx="8" cy="8" r={r} fill="none" stroke="currentColor" strokeOpacity={0.15} strokeWidth={2.5} />
      <motion.circle
        cx="8"
        cy="8"
        r={r}
        fill="none"
        stroke={usageColor(p)}
        strokeWidth={2.5}
        strokeLinecap="round"
        strokeDasharray={c}
        initial={{ strokeDashoffset: c }}
        animate={{ strokeDashoffset: c * (1 - p / 100) }}
        transition={{ duration: 0.9, ease: [0.22, 1, 0.36, 1] }}
      />
    </svg>
  );
}
