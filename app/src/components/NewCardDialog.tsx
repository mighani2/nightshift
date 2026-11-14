import { useEffect, useState } from "react";
import { Hourglass, Inbox, ListPlus, Zap } from "lucide-react";
import { api, type Delegate, type Status, type SubagentModel } from "@/lib/api";
import { projectHue } from "@/lib/format";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { AgentPicker } from "./AgentPicker";
import { Field, firstChoice, type AgentValue } from "./AgentSelects";

const LAST_PROJECT = "nightshift.lastProjectId";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onNeedProject: () => void;
}

export function NewCardDialog({ open, onOpenChange, onNeedProject }: Props) {
  const { projects, providers, settings, putCard, run } = useStore();
  const [projectId, setProjectId] = useState("");
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [agent, setAgent] = useState<AgentValue>({ provider: "", model: "", effort: "" });
  const [reviewer, setReviewer] = useState<AgentValue>({ provider: "", model: "", effort: "" });
  const [delegate, setDelegate] = useState<Delegate>("auto");
  const [subagentModel, setSubagentModel] = useState<SubagentModel>("sonnet");
  const [runNow, setRunNow] = useState(false);
  const [afterReset, setAfterReset] = useState(false);
  const [busy, setBusy] = useState(false);

  // Fresh form each time it opens; remember the last project used.
  useEffect(() => {
    if (!open) return;
    const last = localStorage.getItem(LAST_PROJECT);
    setProjectId(projects.some((p) => p.id === last) ? last! : projects.length === 1 ? projects[0].id : "");
    setTitle("");
    setBody("");
    // Start from the last card's choices (the daemon keeps them in settings).
    const lastAgent = settings?.defaults;
    setAgent(lastAgent?.provider ? lastAgent : firstChoice(providers, providers[0]?.id ?? ""));
    setReviewer(settings?.reviewer.enabled ? settings.reviewer : { provider: "", model: "", effort: "" });
    setDelegate(settings?.delegate || "auto");
    setSubagentModel(settings?.subagentModel || "sonnet");
    setRunNow(false);
    setAfterReset(false);
  }, [open]);

  const valid = !!projectId && title.trim().length > 0 && !!agent.provider;

  const submit = async (status: Status) => {
    if (!valid || busy) return;
    setBusy(true);
    localStorage.setItem(LAST_PROJECT, projectId);
    const created = await run(() =>
      api.createCard({ projectId, title: title.trim(), body, provider: agent.provider, model: agent.model, effort: agent.effort, reviewer, delegate, subagentModel, status }),
    );
    // runNow and startAfter aren't part of the create body, so set them right after.
    const extra = { ...(runNow && { runNow: true }), ...(afterReset && { startAfter: "reset" }) };
    const card = created && (runNow || afterReset) ? ((await run(() => api.updateCard(created.id, extra))) ?? created) : created;
    setBusy(false);
    if (card) {
      putCard(card);
      onOpenChange(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="glass gap-5 p-6 sm:max-w-xl"
        onKeyDown={(e) => {
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            void submit("queue");
          }
        }}
      >
        <DialogHeader>
          <DialogTitle className="text-lg">New card</DialogTitle>
          <DialogDescription>Describe the result you want. The night shift does the rest.</DialogDescription>
        </DialogHeader>

        {projects.length === 0 ? (
          <div className="rounded-xl border border-dashed border-foreground/10 p-6 text-center">
            <p className="text-sm text-muted-foreground">Add a project folder first. Every card belongs to one.</p>
            <Button
              className="mt-3"
              variant="secondary"
              onClick={() => {
                onOpenChange(false);
                onNeedProject();
              }}
            >
              Add a project
            </Button>
          </div>
        ) : (
          <div className="flex flex-col gap-4">
            <Field label="Project">
              <Select value={projectId} onValueChange={setProjectId}>
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Choose a project…" />
                </SelectTrigger>
                <SelectContent position="popper">
                  {projects.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      <span className="size-1.5 rounded-full" style={{ background: `oklch(0.72 0.15 ${projectHue(p.id)})` }} />
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field label="Title">
              <Input
                autoFocus
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="e.g. Add a dark mode toggle to the footer"
                className="h-10 text-[15px]"
              />
            </Field>
            <Field label="Details" hint="Markdown. What should the result look like? How would you check it?">
              <Textarea
                value={body}
                onChange={(e) => setBody(e.target.value)}
                rows={6}
                placeholder="Optional, but the more you say the better the result."
                className="min-h-32 resize-none"
              />
            </Field>
            <AgentPicker
              agent={agent}
              reviewer={reviewer}
              delegate={delegate}
              subagentModel={subagentModel}
              onAgent={setAgent}
              onReviewer={setReviewer}
              onDelegate={setDelegate}
              onSubagentModel={setSubagentModel}
              providers={providers}
            />
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-2.5">
              <span className="flex items-center gap-2.5">
                <Zap className="size-4 text-amber" />
                <span>
                  <span className="block text-sm font-medium">Run now</span>
                  <span className="block text-xs text-muted-foreground">Skip the night shift and start as soon as a slot is free.</span>
                </span>
              </span>
              <Switch checked={runNow} onCheckedChange={setRunNow} />
            </label>
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-2.5">
              <span className="flex items-center gap-2.5">
                <Hourglass className="size-4 text-amber" />
                <span>
                  <span className="block text-sm font-medium">After reset</span>
                  <span className="block text-xs text-muted-foreground">Start when your current 5-hour window resets and use the fresh one, also before the night shift.</span>
                </span>
              </span>
              <Switch checked={afterReset} onCheckedChange={setAfterReset} />
            </label>
          </div>
        )}

        {projects.length > 0 && (
          <DialogFooter className="-mx-6 -mb-6 bg-foreground/[0.02] px-6 py-4">
            <Button variant="secondary" disabled={!valid || busy} onClick={() => submit("inbox")} className="gap-1.5">
              <Inbox className="size-4" /> Save to Inbox
            </Button>
            <Button
              disabled={!valid || busy}
              onClick={() => submit("queue")}
              className="gap-1.5 bg-gradient-to-b from-violet-500 to-indigo-600 text-white hover:from-violet-400 hover:to-indigo-500"
            >
              <ListPlus className="size-4" /> Add to Queue
              <kbd className="ml-1 rounded bg-white/20 px-1 text-[10px]">⌘↵</kbd>
            </Button>
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  );
}
