import { FolderGit2, Flame, Moon, Pause, Plus, Settings2 } from "lucide-react";
import { motion } from "motion/react";
import { api, type ProviderUsage, type UsageWindow } from "@/lib/api";
import { cn } from "@/lib/utils";
import { formatReset, hoursUntil, isWeekly, PROVIDER_COLOR } from "@/lib/format";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

interface Props {
  onNewCard: () => void;
  onProjects: () => void;
  onSettings: () => void;
}

export function Header({ onNewCard, onProjects, onSettings }: Props) {
  const { usage, providers, settings, run, refreshMeta } = useStore();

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
      </div>

      <div
        data-tauri-drag-region
        className="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden [mask-image:linear-gradient(to_right,black_92%,transparent)]"
      >
        {usage?.providers.map((p) => (
          <ProviderMeter key={p.provider} usage={p} name={providers.find((x) => x.id === p.provider)?.name ?? p.provider} />
        ))}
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
    </header>
  );
}

function ProviderMeter({ usage, name }: { usage: ProviderUsage; name: string }) {
  const weekly = usage.windows.find((w) => isWeekly(w.name));
  // Expiring: weekly quota resets within 12 h while more than 30 % is still unused.
  const expiring = !!weekly && hoursUntil(weekly.resetsAt) <= 12 && 100 - weekly.usedPercent > 30;

  return (
    <div
      className={cn(
        "flex h-7 shrink-0 items-center gap-2 rounded-full border px-2.5 transition-colors",
        expiring ? "border-amber/40 bg-amber/[0.08] shadow-[0_0_20px_-6px] shadow-amber/50" : "border-foreground/[0.06] bg-foreground/[0.025]",
      )}
    >
      <span className="flex items-center gap-1.5 text-xs font-medium">
        <span className="size-1.5 rounded-full" style={{ background: PROVIDER_COLOR[usage.provider] }} />
        {name}
      </span>
      {!usage.available ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="text-[11px] text-muted-foreground">unavailable</span>
          </TooltipTrigger>
          {usage.error && <TooltipContent>{usage.error}</TooltipContent>}
        </Tooltip>
      ) : (
        usage.windows.map((w) => <WindowMeter key={w.name} w={w} provider={name} />)
      )}
      {expiring && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="flex items-center gap-1 text-[11px] font-medium text-amber">
              <Flame className="size-3" /> expiring
            </span>
          </TooltipTrigger>
          <TooltipContent>
            {100 - weekly!.usedPercent}% of the weekly quota resets unused in {Math.max(1, Math.round(hoursUntil(weekly!.resetsAt)))} h
          </TooltipContent>
        </Tooltip>
      )}
    </div>
  );
}

function WindowMeter({ w, provider }: { w: UsageWindow; provider: string }) {
  const pct = Math.max(0, Math.min(100, w.usedPercent));
  const color = pct >= 85 ? "var(--destructive)" : pct >= 60 ? "var(--amber)" : "var(--violet)";
  const reset = formatReset(w.resetsAt);
  const r = 6.5;
  const c = 2 * Math.PI * r;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="flex items-center gap-1 text-[11px] text-muted-foreground tabular-nums">
          <svg viewBox="0 0 16 16" className="size-4 -rotate-90">
            <circle cx="8" cy="8" r={r} fill="none" stroke="currentColor" strokeOpacity={0.15} strokeWidth={2.5} />
            <motion.circle
              cx="8"
              cy="8"
              r={r}
              fill="none"
              stroke={color}
              strokeWidth={2.5}
              strokeLinecap="round"
              strokeDasharray={c}
              initial={{ strokeDashoffset: c }}
              animate={{ strokeDashoffset: c * (1 - pct / 100) }}
              transition={{ duration: 0.9, ease: [0.22, 1, 0.36, 1] }}
            />
          </svg>
          <span>
            <span className="text-foreground/80">{w.name}</span> {Math.round(pct)}%
          </span>
          {reset && <span className="text-muted-foreground">· {reset}</span>}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        {provider} · {w.name} {Math.round(pct)}% used{reset ? ` · resets ${reset}` : ""}
      </TooltipContent>
    </Tooltip>
  );
}
