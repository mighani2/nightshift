import { useEffect, useRef, useState } from "react";
import { openUrl } from "@tauri-apps/plugin-opener";
import { AnimatePresence, motion } from "motion/react";
import {
  AlertTriangle,
  AppWindow,
  Bot,
  Check,
  CheckCircle2,
  ChevronRight,
  Copy,
  ExternalLink,
  GitBranch,
  Hourglass,
  Loader2,
  ListPlus,
  MessageCircleQuestion,
  RotateCcw,
  Send,
  Trash2,
  Undo2,
  User,
  XCircle,
  Zap,
} from "lucide-react";
import { api, fileUrl, getRemote, type Card, type NextStep, type Run } from "@/lib/api";
import { duration, formatReset, modelName, projectHue, providerName, relativeTime, STATUS_LABEL } from "@/lib/format";
import { useStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { AgentPicker } from "./AgentPicker";
import { Field } from "./AgentSelects";

interface Props {
  cardId: string | null;
  onClose: () => void;
}

export function CardSheet({ cardId, onClose }: Props) {
  const { cards } = useStore();
  const card = cards.find((c) => c.id === cardId);
  // Keep showing the last card while the sheet animates out.
  const last = useRef<Card | undefined>(undefined);
  if (card) last.current = card;
  const shown = card ?? last.current;

  return (
    <Sheet open={!!cardId && !!card} onOpenChange={(o) => !o && onClose()}>
      <SheetContent
        side="right"
        onOpenAutoFocus={(e) => e.preventDefault()}
        className="gap-0 border-foreground/[0.07] data-[side=right]:w-[600px] data-[side=right]:sm:max-w-[600px] bg-background/95 p-0 backdrop-blur-2xl"
      >
        {shown && <CardDetail key={shown.id} card={shown} onClose={onClose} />}
      </SheetContent>
    </Sheet>
  );
}

const STATUS_TONE: Record<Card["status"], string> = {
  inbox: "bg-foreground/10 text-foreground/80",
  queue: "bg-sky/15 text-sky",
  running: "bg-violet/15 text-violet",
  needs_you: "bg-amber/15 text-amber",
  review: "bg-emerald/15 text-emerald",
  done: "bg-emerald/15 text-emerald",
};

function CardDetail({ card, onClose }: { card: Card; onClose: () => void }) {
  const { projects, providers, settings, putCard, setCards, run } = useStore();
  const [title, setTitle] = useState(card.title);
  const [body, setBody] = useState(card.body);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const patch = async (p: Parameters<typeof api.updateCard>[1]) => {
    putCard({ ...card, ...p });
    const saved = await run(() => api.updateCard(card.id, p));
    if (saved) putCard(saved);
  };

  const remove = async () => {
    if (!confirmDelete) return setConfirmDelete(true);
    const ok = await run(() => api.deleteCard(card.id), "Card deleted");
    if (ok) {
      onClose();
      setCards((cs) => cs.filter((c) => c.id !== card.id));
    }
  };

  const failed = card.status === "needs_you" && !!card.failure;

  return (
    <>
      <div className="flex shrink-0 flex-col gap-3 border-b border-foreground/[0.06] px-6 pt-5 pb-4">
        <div className="flex items-center gap-2 pr-8">
          <Badge className={cn("rounded-md border-0 font-medium", failed ? "bg-destructive/15 text-destructive" : STATUS_TONE[card.status])}>
            {card.status === "running" && <Loader2 className="size-3 animate-spin" />}
            {failed ? "Failed" : STATUS_LABEL[card.status]}
          </Badge>
          {card.branch && (
            <span className="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
              <GitBranch className="size-3" />
              {card.branch}
            </span>
          )}
          <span className="ml-auto text-[11px] text-muted-foreground">updated {relativeTime(card.updatedAt)}</span>
        </div>
        <SheetTitle asChild>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            onBlur={() => title.trim() && title !== card.title && patch({ title: title.trim() })}
            onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
            className="w-full bg-transparent text-xl font-semibold tracking-tight outline-none placeholder:text-muted-foreground"
            placeholder="Untitled"
          />
        </SheetTitle>
        <SheetDescription className="sr-only">Card details</SheetDescription>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        <div className="flex flex-col gap-6 px-6 py-5">
          <ActionArea card={card} />

          <section className="flex flex-col gap-4">
            <Field label="Details">
              <Textarea
                value={body}
                onChange={(e) => setBody(e.target.value)}
                onBlur={() => body !== card.body && patch({ body })}
                rows={5}
                placeholder="Describe the result you want…"
                className="min-h-28 resize-none"
              />
            </Field>
            <Field label="Project">
              <Select value={card.projectId} onValueChange={(projectId) => patch({ projectId })}>
                <SelectTrigger className="w-full">
                  <SelectValue />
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
            <AgentPicker
              agent={{ provider: card.provider, model: card.model, effort: card.effort }}
              reviewer={card.reviewer ?? (settings?.reviewer.enabled ? settings.reviewer : { provider: "", model: "", effort: "" })}
              onAgent={(v) => patch(v)}
              delegate={card.delegate || "auto"}
              subagentModel={card.subagentModel || "inherit"}
              onReviewer={(reviewer) => patch({ reviewer })}
              onDelegate={(delegate) => patch({ delegate })}
              onSubagentModel={(subagentModel) => patch({ subagentModel })}
              providers={providers}
            />
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-2.5">
              <span className="flex items-center gap-2.5 text-sm font-medium">
                <Zap className="size-4 text-amber" /> Run now
                <span className="text-xs font-normal text-muted-foreground">ignore the night shift</span>
              </span>
              <Switch checked={card.runNow} onCheckedChange={(runNow) => patch({ runNow })} />
            </label>
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] px-3.5 py-2.5">
              <span className="flex items-center gap-2.5 text-sm font-medium">
                <Hourglass className="size-4 text-amber" /> After reset
                <span className="text-xs font-normal text-muted-foreground">
                  {card.startAfter ? `starts ${formatReset(card.startAfter)}, uses that 5-hour window` : "start when the 5-hour window resets"}
                </span>
              </span>
              <Switch checked={!!card.startAfter} onCheckedChange={(on) => patch({ startAfter: on ? "reset" : "" })} />
            </label>
          </section>

          {card.notes.length > 0 && <Notes card={card} />}
          <Runs card={card} />

          <Separator className="bg-foreground/[0.06]" />
          <div className="flex items-center justify-between pb-2">
            <span className="text-[11px] text-muted-foreground">Created {relativeTime(card.createdAt)}</span>
            <Button variant="destructive" size="sm" onClick={remove} onMouseLeave={() => setConfirmDelete(false)} className="gap-1.5">
              <Trash2 className="size-3.5" />
              {confirmDelete ? "Click again to delete" : "Delete card"}
            </Button>
          </div>
        </div>
      </ScrollArea>
    </>
  );
}

/** Status-specific actions: answer a question, retry a failure, review a result. */
function ActionArea({ card }: { card: Card }) {
  const { projects, putCard, run } = useStore();
  const isWeb = projects.find((p) => p.id === card.projectId)?.profile?.kind === "web" || card.after.length > 0;
  const local = !getRemote(); // preview and app open on the Mac that runs the daemon
  const [text, setText] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [sendingBack, setSendingBack] = useState(false);

  const act = async (key: string, fn: () => Promise<Card>, success: string) => {
    setBusy(key);
    const saved = await run(fn, success);
    setBusy(null);
    if (saved) {
      putCard(saved);
      setText("");
      setSendingBack(false);
    }
  };

  if (card.status === "needs_you" && card.failure) {
    return (
      <Panel tone="red" icon={<AlertTriangle className="size-4" />} title="It didn't work out">
        <p className="selectable text-[13px] leading-relaxed whitespace-pre-wrap text-foreground/85">{card.failure}</p>
        <Button onClick={() => act("retry", () => api.retry(card.id), "Back in the queue")} disabled={!!busy} className="mt-3 gap-1.5 self-start">
          {busy === "retry" ? <Loader2 className="size-4 animate-spin" /> : <RotateCcw className="size-4" />} Retry
        </Button>
      </Panel>
    );
  }

  if (card.status === "needs_you" && card.question) {
    return (
      <Panel tone="amber" icon={<MessageCircleQuestion className="size-4" />} title="The agent has a question">
        <p className="selectable text-[14px] leading-relaxed whitespace-pre-wrap text-foreground/90">{card.question}</p>
        <Textarea
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="Your answer…"
          rows={3}
          className="mt-3 resize-none bg-card"
          onKeyDown={(e) => e.key === "Enter" && e.metaKey && text.trim() && act("answer", () => api.answer(card.id, text.trim()), "Answer sent")}
        />
        <Button
          onClick={() => act("answer", () => api.answer(card.id, text.trim()), "Answer sent")}
          disabled={!text.trim() || !!busy}
          className="mt-2 gap-1.5 self-end"
        >
          {busy === "answer" ? <Loader2 className="size-4 animate-spin" /> : <Send className="size-4" />} Send answer
        </Button>
      </Panel>
    );
  }

  if (card.status === "review") {
    return (
      <div className="flex flex-col gap-4">
        {card.summary && (
          <Panel tone="emerald" icon={<CheckCircle2 className="size-4" />} title="What changed">
            <p className="selectable text-[14px] leading-relaxed whitespace-pre-wrap text-foreground/90">{card.summary}</p>
          </Panel>
        )}
        {card.howToTest && (
          <div className="rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] p-4">
            <h4 className="mb-1.5 text-xs font-semibold tracking-wide text-muted-foreground uppercase">How to test</h4>
            <p className="selectable text-[13px] leading-relaxed whitespace-pre-wrap text-foreground/85">{card.howToTest}</p>
          </div>
        )}
        <Screenshots before={card.before} after={card.after} />
        <NextSteps card={card} />

        <div className="flex flex-wrap gap-2">
          {isWeb && local && (
            <Button
              variant="secondary"
              className="gap-1.5"
              disabled={!!busy}
              onClick={async () => {
                setBusy("preview");
                const r = await run(() => api.preview(card.id));
                setBusy(null);
                if (r?.url) await run(() => openUrl(r.url));
              }}
            >
              {busy === "preview" ? <Loader2 className="size-4 animate-spin" /> : <ExternalLink className="size-4" />} Open preview
            </Button>
          )}
          {card.appPath && local && (
            <Button variant="secondary" className="gap-1.5" disabled={!!busy} onClick={() => run(() => api.openApp(card.id))}>
              <AppWindow className="size-4" /> Open app
            </Button>
          )}
        </div>

        <AnimatePresence mode="wait" initial={false}>
          {sendingBack ? (
            <motion.div key="back" initial={{ opacity: 0, y: 4 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -4 }} className="flex flex-col gap-2">
              <Textarea
                autoFocus
                value={text}
                onChange={(e) => setText(e.target.value)}
                rows={3}
                placeholder="What should be different?"
                className="resize-none"
              />
              <div className="flex justify-end gap-2">
                <Button variant="ghost" onClick={() => setSendingBack(false)}>
                  Cancel
                </Button>
                <Button
                  onClick={() => act("back", () => api.sendBack(card.id, text.trim()), "Sent back to the queue")}
                  disabled={!text.trim() || !!busy}
                  className="gap-1.5"
                >
                  {busy === "back" ? <Loader2 className="size-4 animate-spin" /> : <Undo2 className="size-4" />} Send back
                </Button>
              </div>
            </motion.div>
          ) : (
            <motion.div
              key="decide"
              initial={{ opacity: 0, y: 4 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              className="grid grid-cols-[1fr_auto] gap-2"
            >
              <Button
                size="lg"
                onClick={() => act("approve", () => api.approve(card.id), "Shipping it")}
                disabled={!!busy}
                className="h-11 gap-2 bg-gradient-to-b from-emerald-500 to-emerald-600 text-[15px] font-semibold text-white shadow-[0_8px_24px_-8px] shadow-emerald-500/60 hover:from-emerald-400 hover:to-emerald-500"
              >
                {busy === "approve" ? <Loader2 className="size-4 animate-spin" /> : <Check className="size-5" />} Approve & ship
              </Button>
              <Button size="lg" variant="secondary" className="h-11 gap-1.5" onClick={() => setSendingBack(true)}>
                <Undo2 className="size-4" /> Send back
              </Button>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    );
  }

  if (card.status === "done" && card.summary) {
    return (
      <div className="flex flex-col gap-4">
        <Panel tone="emerald" icon={<CheckCircle2 className="size-4" />} title="Shipped">
          <p className="selectable text-[14px] leading-relaxed whitespace-pre-wrap text-foreground/90">{card.summary}</p>
        </Panel>
        <NextSteps card={card} />
      </div>
    );
  }

  if (card.status === "running") {
    return (
      <div className="card-shimmer relative flex items-center gap-3 overflow-hidden rounded-xl border border-violet/25 bg-violet/[0.06] px-4 py-3 text-sm text-foreground/85">
        <Loader2 className="size-4 animate-spin text-violet" /> An agent is working on this card.
      </div>
    );
  }

  return null;
}

/** Follow-up prompts from a plan or review card: copy one into a work session or make it a card. */
function NextSteps({ card }: { card: Card }) {
  const { putCard, run } = useStore();
  const [copied, setCopied] = useState(-1);
  const [making, setMaking] = useState(-1);
  const steps = card.nextSteps ?? [];
  if (steps.length === 0) return null;

  const copy = async (i: number, step: NextStep) => {
    const ok = await run(() => navigator.clipboard.writeText(step.prompt).then(() => true));
    if (!ok) return;
    setCopied(i);
    setTimeout(() => setCopied((c) => (c === i ? -1 : c)), 1500);
  };

  const makeCard = async (i: number, step: NextStep) => {
    setMaking(i);
    const created = await run(
      () => api.createCard({ projectId: card.projectId, title: step.title, body: step.prompt, status: "inbox" }),
      "Card added to Inbox",
    );
    setMaking(-1);
    if (created) putCard(created);
  };

  return (
    <div className="rounded-xl border border-foreground/[0.06] bg-foreground/[0.02] p-4">
      <h4 className="mb-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase">Next steps</h4>
      <p className="mb-3 text-xs text-muted-foreground">Paste into a work session in order, or make a step a card.</p>
      <ol className="flex flex-col gap-3">
        {steps.map((step, i) => (
          <li key={i} className="flex flex-col gap-2">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-medium">
                {i + 1}. {step.title}
              </span>
              <span className="flex shrink-0 gap-1.5">
                <Button size="sm" variant="outline" className="gap-1.5" onClick={() => copy(i, step)}>
                  {copied === i ? <Check className="size-3.5" /> : <Copy className="size-3.5" />} {copied === i ? "Copied" : "Copy"}
                </Button>
                <Button size="sm" variant="outline" className="gap-1.5" disabled={making === i} onClick={() => makeCard(i, step)}>
                  {making === i ? <Loader2 className="size-3.5 animate-spin" /> : <ListPlus className="size-3.5" />} Make card
                </Button>
              </span>
            </div>
            <pre className="selectable max-h-48 overflow-auto rounded-lg bg-foreground/[0.04] p-3 font-mono text-[12px] leading-relaxed whitespace-pre-wrap text-foreground/85">
              {step.prompt}
            </pre>
          </li>
        ))}
      </ol>
    </div>
  );
}

function Panel({ tone, icon, title, children }: { tone: "red" | "amber" | "emerald"; icon: React.ReactNode; title: string; children: React.ReactNode }) {
  const tones = {
    red: "border-destructive/25 bg-destructive/[0.07] text-destructive",
    amber: "border-amber/25 bg-amber/[0.07] text-amber",
    emerald: "border-emerald/20 bg-emerald/[0.06] text-emerald",
  };
  return (
    <motion.div initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} className={cn("flex flex-col rounded-xl border p-4", tones[tone])}>
      <h4 className="mb-2 flex items-center gap-2 text-sm font-semibold">
        {icon}
        {title}
      </h4>
      {children}
    </motion.div>
  );
}

function Screenshots({ before, after }: { before: string[]; after: string[] }) {
  const [zoom, setZoom] = useState<{ index: number; side: "before" | "after" } | null>(null);
  const pairs = Math.max(before.length, after.length);
  if (pairs === 0) return null;

  return (
    <div className="flex flex-col gap-3">
      {Array.from({ length: pairs }, (_, i) => (
        <div key={i} className="grid grid-cols-2 gap-3">
          {(["before", "after"] as const).map((side) => {
            const src = (side === "before" ? before : after)[i];
            return (
              <button
                key={side}
                disabled={!src}
                onClick={() => setZoom({ index: i, side })}
                className="group relative aspect-[16/10] overflow-hidden rounded-xl border border-foreground/[0.08] bg-muted transition-all hover:border-foreground/20 hover:shadow-lg hover:shadow-black/10 disabled:cursor-default"
              >
                {src ? (
                  <img src={fileUrl(src)} alt={side} className="size-full object-cover object-top transition-transform duration-300 group-hover:scale-[1.02]" />
                ) : (
                  <span className="grid size-full place-items-center text-xs text-muted-foreground">no screenshot</span>
                )}
                <span
                  className={cn(
                    "absolute top-2 left-2 rounded-md px-1.5 py-0.5 text-[10px] font-semibold tracking-wide uppercase backdrop-blur-md",
                    side === "after" ? "bg-emerald-500/85 text-white" : "bg-black/55 text-white/85",
                  )}
                >
                  {side}
                </span>
              </button>
            );
          })}
        </div>
      ))}

      <Dialog open={!!zoom} onOpenChange={(o) => !o && setZoom(null)}>
        <DialogContent className="glass max-h-[92vh] gap-3 p-3 sm:max-w-[min(1200px,94vw)]">
          <DialogTitle className="sr-only">Screenshot</DialogTitle>
          {zoom && (
            <>
              <Tabs value={zoom.side} onValueChange={(v) => setZoom({ ...zoom, side: v as "before" | "after" })} className="self-center">
                <TabsList>
                  <TabsTrigger value="before" disabled={!before[zoom.index]}>
                    Before
                  </TabsTrigger>
                  <TabsTrigger value="after" disabled={!after[zoom.index]}>
                    After
                  </TabsTrigger>
                </TabsList>
              </Tabs>
              <div className="thin-scroll max-h-[calc(92vh-80px)] overflow-auto rounded-lg">
                <img src={fileUrl((zoom.side === "before" ? before : after)[zoom.index] ?? "")} alt={zoom.side} className="w-full" />
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Notes({ card }: { card: Card }) {
  return (
    <section>
      <h3 className="mb-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase">Conversation</h3>
      <ol className="relative flex flex-col gap-3 before:absolute before:top-2 before:bottom-2 before:left-[11px] before:w-px before:bg-foreground/[0.07]">
        {card.notes.map((n, i) => (
          <li key={i} className="relative flex gap-3">
            <span
              className={cn(
                "z-10 grid size-6 shrink-0 place-items-center rounded-full ring-4 ring-background",
                n.from === "agent" ? "bg-violet/20 text-violet" : "bg-sky/20 text-sky",
              )}
            >
              {n.from === "agent" ? <Bot className="size-3.5" /> : <User className="size-3.5" />}
            </span>
            <div className="min-w-0 flex-1 rounded-xl border border-foreground/[0.05] bg-foreground/[0.025] px-3 py-2">
              <div className="mb-0.5 flex items-center gap-2 text-[11px] text-muted-foreground">
                <span className="font-medium text-foreground/80">{n.from === "agent" ? "Agent" : "You"}</span>
                {relativeTime(n.at)}
              </div>
              <p className="selectable text-[13px] leading-relaxed whitespace-pre-wrap text-foreground/85">{n.text}</p>
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}

function Runs({ card }: { card: Card }) {
  const { providers, run } = useStore();
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [openRun, setOpenRun] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    const load = () => run(() => api.runs(card.id)).then((r) => alive && r && setRuns(r));
    void load();
    // Refresh while something is in flight.
    const t = card.status === "running" ? setInterval(load, 4000) : undefined;
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [card.id, card.status, card.updatedAt, run]);

  if (!runs || runs.length === 0) return null;

  return (
    <section>
      <h3 className="mb-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase">Runs</h3>
      <div className="overflow-hidden rounded-xl border border-foreground/[0.06]">
        {runs.map((r, i) => (
          <div key={r.id} className={cn(i > 0 && "border-t border-foreground/[0.05]")}>
            <button
              onClick={() => setOpenRun(openRun === r.id ? null : r.id)}
              className="flex w-full items-center gap-3 px-3.5 py-2.5 text-left text-[13px] transition-colors hover:bg-foreground/[0.03]"
            >
              <RunStatusIcon status={r.status} />
              <span className="w-16 font-medium capitalize">{r.step}</span>
              <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
                {r.provider
                  ? [providerName(providers, r.provider), r.model && modelName(providers, r.provider, r.model), r.effort].filter(Boolean).join(" · ")
                  : "—"}
              </span>
              <span className="text-xs text-muted-foreground tabular-nums">{duration(r.startedAt, r.endedAt)}</span>
              <ChevronRight className={cn("size-3.5 text-muted-foreground transition-transform", openRun === r.id && "rotate-90")} />
            </button>
            <AnimatePresence initial={false}>
              {openRun === r.id && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  className="overflow-hidden"
                >
                  <RunLog run={r} />
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        ))}
      </div>
    </section>
  );
}

function RunStatusIcon({ status }: { status: Run["status"] }) {
  if (status === "running") return <Loader2 className="size-3.5 animate-spin text-violet" />;
  if (status === "failed") return <XCircle className="size-3.5 text-destructive" />;
  return <CheckCircle2 className="size-3.5 text-emerald" />;
}

function RunLog({ run: r }: { run: Run }) {
  const { run } = useStore();
  const [log, setLog] = useState<string | null>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let alive = true;
    const load = () => run(() => api.runLog(r.id)).then((t) => alive && t !== undefined && setLog(t));
    void load();
    const t = r.status === "running" ? setInterval(load, 2000) : undefined;
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [r.id, r.status, run]);

  // Follow the tail of the log.
  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [log]);

  return (
    <div ref={box} className="thin-scroll h-72 overflow-auto border-t border-foreground/[0.05] bg-muted/60">
      <pre className="selectable p-3.5 font-mono text-[11.5px] leading-relaxed whitespace-pre-wrap text-foreground/75">
        {log === null ? "Loading…" : log || "(empty log)"}
      </pre>
    </div>
  );
}
