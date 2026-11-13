import { useEffect, useState } from "react";
import { Bot, Clock, Gauge, Hammer, Loader2, Network, ShieldCheck, Wifi } from "lucide-react";
import { api, getRemote, type Settings } from "@/lib/api";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { AgentSelects, Field } from "./AgentSelects";
import { ConnectionDialog } from "./ConnectionDialog";

export function SettingsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { settings, providers, refreshMeta, run } = useStore();
  const [draft, setDraft] = useState<Settings | null>(settings);
  const [saving, setSaving] = useState(false);
  const [connectionOpen, setConnectionOpen] = useState(false);

  useEffect(() => {
    if (open) setDraft(settings);
  }, [open]); // reset the form each time it opens

  if (!draft) return null;

  const set = (patch: Partial<Settings>) => setDraft({ ...draft, ...patch });
  const num = (v: string, min: number) => Math.max(min, Math.round(Number(v) || 0));

  const save = async () => {
    setSaving(true);
    const ok = await run(() => api.saveSettings(draft), "Settings saved");
    setSaving(false);
    if (ok) {
      await refreshMeta();
      onOpenChange(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent onOpenAutoFocus={(e) => e.preventDefault()} className="glass flex max-h-[88vh] flex-col gap-5 p-6 sm:max-w-xl">
        <DialogHeader>
          <DialogTitle className="text-lg">Settings</DialogTitle>
          <DialogDescription>Who does the work, when, and how much at once.</DialogDescription>
        </DialogHeader>

        <div className="thin-scroll -mx-6 flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-6 pb-2">
          <Section icon={<Hammer className="size-4" />} title="Builder" hint="Used by cards that leave provider, model or effort on default.">
            <AgentSelects
              value={draft.defaults}
              onChange={(v) => v.provider && set({ defaults: { provider: v.provider, model: v.model, effort: v.effort } })}
              providers={providers}
            />
          </Section>

          <Section
            icon={<ShieldCheck className="size-4" />}
            title="Code reviewer"
            hint="Reviews every branch, fixes what it finds, then the checks run again."
            action={<Switch checked={draft.reviewer.enabled} onCheckedChange={(enabled) => set({ reviewer: { ...draft.reviewer, enabled } })} />}
          >
            <div className={draft.reviewer.enabled ? "" : "pointer-events-none opacity-40"}>
              <AgentSelects
                value={draft.reviewer}
                onChange={(v) => v.provider && set({ reviewer: { ...draft.reviewer, provider: v.provider, model: v.model, effort: v.effort } })}
                providers={providers}
              />
            </div>
          </Section>

          <Section icon={<Clock className="size-4" />} title="Quiet hours" hint="Queued cards start inside this window when quota is left.">
            <div className="grid grid-cols-3 gap-3">
              <Field label="From">
                <Input
                  type="time"
                  value={draft.quietHours.start}
                  onChange={(e) => set({ quietHours: { ...draft.quietHours, start: e.target.value } })}
                  className="[color-scheme:dark]"
                />
              </Field>
              <Field label="Until">
                <Input
                  type="time"
                  value={draft.quietHours.end}
                  onChange={(e) => set({ quietHours: { ...draft.quietHours, end: e.target.value } })}
                  className="[color-scheme:dark]"
                />
              </Field>
              <Field label="Burn before reset (h)" hint="Also run when a weekly limit resets this soon.">
                <Input type="number" min={0} value={draft.burnHoursBeforeReset} onChange={(e) => set({ burnHoursBeforeReset: num(e.target.value, 0) })} />
              </Field>
              <Field label="Work starts" hint="Every 5-hour window resets by then, so your day starts at 100%.">
                <Input
                  type="time"
                  value={draft.workStart}
                  onChange={(e) => set({ workStart: e.target.value })}
                  className="[color-scheme:dark]"
                />
              </Field>
            </div>
          </Section>

          <Section icon={<Gauge className="size-4" />} title="Limits">
            <div className="grid grid-cols-3 gap-3">
              <Field label="Max in review" hint="New cards wait while Review is full.">
                <Input type="number" min={1} value={draft.maxReview} onChange={(e) => set({ maxReview: num(e.target.value, 1) })} />
              </Field>
              <Field label="Max parallel" hint="Cards running at once.">
                <Input type="number" min={1} value={draft.maxParallel} onChange={(e) => set({ maxParallel: num(e.target.value, 1) })} />
              </Field>
              <Field label="Claude weekly cap (%)" hint="Claude cards stop above this, except before the weekly reset. 0 = off.">
                <Input type="number" min={0} max={100} value={draft.weeklyCap} onChange={(e) => set({ weeklyCap: num(e.target.value, 0) })} />
              </Field>
            </div>
          </Section>

          <label className="mb-1 flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-3">
            <span className="flex items-center gap-2.5">
              <Bot className="size-4 text-muted-foreground" />
              <span>
                <span className="block text-sm font-medium">Pause the scheduler</span>
                <span className="block text-xs text-muted-foreground">No new cards start. Running ones finish.</span>
              </span>
            </span>
            <Switch checked={draft.paused} onCheckedChange={(paused) => set({ paused })} />
          </label>

          {!getRemote() && (
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-3">
              <span className="flex items-center gap-2.5">
                <Wifi className="size-4 text-muted-foreground" />
                <span>
                  <span className="block text-sm font-medium">Remote access</span>
                  <span className="block text-xs text-muted-foreground">Let your other Macs on Tailscale use the night shift on this Mac.</span>
                </span>
              </span>
              <Switch checked={draft.remoteAccess} onCheckedChange={(remoteAccess) => set({ remoteAccess })} />
            </label>
          )}

          <div className="mb-1 flex items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-3">
            <span className="flex min-w-0 items-center gap-2.5">
              <Network className="size-4 shrink-0 text-muted-foreground" />
              <span className="min-w-0">
                <span className="block text-sm font-medium">Connection</span>
                <span className="block truncate text-xs text-muted-foreground">{getRemote()?.name ?? "This Mac"}</span>
              </span>
            </span>
            <Button variant="secondary" size="sm" onClick={() => setConnectionOpen(true)}>
              Change…
            </Button>
          </div>
        </div>

        <DialogFooter className="-mx-6 -mb-6 bg-foreground/[0.02] px-6 py-4">
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={save} disabled={saving} className="gap-1.5">
            {saving && <Loader2 className="size-4 animate-spin" />} Save settings
          </Button>
        </DialogFooter>
      </DialogContent>
      <ConnectionDialog open={connectionOpen} onOpenChange={setConnectionOpen} />
    </Dialog>
  );
}

function Section({
  icon,
  title,
  hint,
  action,
  children,
}: {
  icon: React.ReactNode;
  title: string;
  hint?: string;
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="flex items-center gap-2 text-sm font-semibold">
            <span className="text-violet">{icon}</span>
            {title}
          </h3>
          {hint && <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}
