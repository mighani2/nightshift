import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { AlertTriangle, Cpu, Hourglass, Loader2, MessageCircleQuestion, MessageSquare, Zap } from "lucide-react";
import { motion } from "motion/react";
import type { Card, Project, ProviderInfo } from "@/lib/api";
import { fileUrl } from "@/lib/api";
import { agentLabel, formatReset, projectHue, USER_COLUMNS } from "@/lib/format";
import { cn } from "@/lib/utils";

interface FaceProps {
  card: Card;
  project?: Project;
  providers: ProviderInfo[];
  overlay?: boolean;
}

export function CardFace({ card, project, providers, overlay }: FaceProps) {
  const running = card.status === "running";
  const failed = card.status === "needs_you" && !!card.failure;
  const question = card.status === "needs_you" && !!card.question && !card.failure;
  const waiting = card.status === "queue" && !!card.waitingUntil && new Date(card.waitingUntil).getTime() > Date.now();
  const afterReset = card.status === "queue" && !waiting && !!card.startAfter && new Date(card.startAfter).getTime() > Date.now();
  const thumbs = card.status === "review" && (card.before[0] || card.after[0]);
  const agent = agentLabel(card, providers);
  const hue = projectHue(card.projectId);

  return (
    <div
      className={cn(
        "group relative overflow-hidden rounded-xl border p-3 transition-[border-color,box-shadow,background-color] duration-200",
        "border-foreground/[0.1] bg-card shadow-[0_1px_2px_rgba(0,0,0,0.04),0_6px_16px_-10px_rgba(0,0,0,0.18)]",
        "hover:border-foreground/20 hover:shadow-[0_1px_2px_rgba(0,0,0,0.05),0_10px_24px_-12px_rgba(0,0,0,0.25)]",
        running && "card-shimmer border-violet/30 shadow-[0_0_24px_-8px] shadow-violet/50",
        failed && "border-destructive/30",
        question && "border-amber/25",
        overlay && "rotate-[1.5deg] border-foreground/20 shadow-2xl shadow-black/20",
      )}
    >
      {failed && <span className="absolute inset-y-2 left-0 w-[3px] rounded-r-full bg-destructive shadow-[0_0_10px] shadow-destructive" />}

      <div className="mb-1.5 flex items-center justify-between gap-2">
        <span className="flex min-w-0 items-center gap-1.5 text-[11px] text-muted-foreground">
          <span className="size-1.5 shrink-0 rounded-full" style={{ background: `oklch(0.72 0.15 ${hue})` }} />
          <span className="truncate">{project?.name ?? "Unknown project"}</span>
        </span>
        <span className="flex shrink-0 items-center gap-1">
          {running && <Loader2 className="size-3 animate-spin text-violet" />}
          {card.runNow && card.status !== "done" && <Zap className="size-3.5 fill-amber text-amber drop-shadow-[0_0_6px_var(--amber)]" />}
        </span>
      </div>

      <p className="line-clamp-3 text-[13px] leading-snug font-medium text-foreground/95">{card.title || "Untitled"}</p>

      {question && (
        <div className="mt-2 flex items-start gap-1.5 rounded-lg bg-amber/[0.08] px-2 py-1.5 text-[11px] text-amber">
          <MessageCircleQuestion className="mt-px size-3.5 shrink-0" />
          <span className="line-clamp-2">
            <span className="font-semibold">Question · </span>
            {card.question}
          </span>
        </div>
      )}
      {waiting && (
        <div className="mt-2 flex items-center gap-1.5 rounded-lg bg-amber/[0.08] px-2 py-1.5 text-[11px] text-amber">
          <Hourglass className="size-3.5 shrink-0" />
          <span>Usage limit · resumes {formatReset(card.waitingUntil!)}</span>
        </div>
      )}
      {afterReset && (
        <div className="mt-2 flex items-center gap-1.5 rounded-lg bg-amber/[0.08] px-2 py-1.5 text-[11px] text-amber">
          <Hourglass className="size-3.5 shrink-0" />
          <span>After reset · starts {formatReset(card.startAfter!)}</span>
        </div>
      )}
      {failed && (
        <div className="mt-2 flex items-start gap-1.5 text-[11px] text-destructive/90">
          <AlertTriangle className="mt-px size-3.5 shrink-0" />
          <span className="line-clamp-2">{card.failure}</span>
        </div>
      )}

      {thumbs && (
        <div className="mt-2.5 grid grid-cols-2 gap-1.5">
          {[card.before[0], card.after[0]].map((src, i) => (
            <div key={i} className="relative aspect-[16/10] overflow-hidden rounded-md border border-foreground/[0.06] bg-muted">
              {src && <img src={fileUrl(src)} alt="" draggable={false} className="size-full object-cover object-top" />}
              <span className="absolute bottom-0.5 left-1 rounded bg-black/60 px-1 text-[9px] font-medium tracking-wide text-white/80 uppercase">
                {i === 0 ? "before" : "after"}
              </span>
            </div>
          ))}
        </div>
      )}

      <div className="mt-2.5 flex items-center justify-between gap-2">
        <span
          className={cn(
            "flex min-w-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[10.5px]",
            agent ? "bg-foreground/[0.06] text-foreground/75" : "text-muted-foreground",
          )}
        >
          <Cpu className="size-3 shrink-0" />
          <span className="truncate">{agent ?? "default"}</span>
        </span>
        {card.notes.length > 0 && (
          <span className="flex items-center gap-1 text-[10.5px] text-muted-foreground">
            <MessageSquare className="size-3" />
            {card.notes.length}
          </span>
        )}
      </div>
    </div>
  );
}

interface SortableProps extends FaceProps {
  onOpen: (id: string) => void;
}

export function SortableCard({ card, project, providers, onOpen }: SortableProps) {
  const draggable = USER_COLUMNS.includes(card.status);
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: card.id,
    disabled: !draggable,
    data: { status: card.status },
  });

  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      {...attributes}
      {...listeners}
      onClick={() => onOpen(card.id)}
      className={cn("outline-none", draggable ? "cursor-grab active:cursor-grabbing" : "cursor-pointer")}
    >
      <motion.div
        layoutId={card.id}
        layout="position"
        initial={{ opacity: 0, y: 6, scale: 0.98 }}
        animate={{ opacity: isDragging ? 0.35 : 1, y: 0, scale: 1 }}
        exit={{ opacity: 0, scale: 0.96 }}
        transition={{ type: "spring", stiffness: 500, damping: 40, mass: 0.8 }}
      >
        <CardFace card={card} project={project} providers={providers} />
      </motion.div>
    </div>
  );
}
