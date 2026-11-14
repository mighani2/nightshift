import { useMemo, useState } from "react";
import {
  closestCorners,
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  pointerWithin,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
} from "@dnd-kit/core";
import { arrayMove, SortableContext, sortableKeyboardCoordinates, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { AnimatePresence, LayoutGroup, motion } from "motion/react";
import { CheckCircle2, Coffee, Eye, Hand, Inbox, ListOrdered, Plus, Sparkles } from "lucide-react";
import { api, type Card, type Status } from "@/lib/api";
import { COLUMNS, positionBetween, USER_COLUMNS } from "@/lib/format";
import { useStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { CardFace, SortableCard } from "./CardItem";

type Items = Record<Status, string[]>;

const COLUMN_STYLE: Record<Status, { icon: typeof Inbox; color: string; empty: string }> = {
  inbox: { icon: Inbox, color: "var(--muted-foreground)", empty: "Jot down an idea. Nothing here runs." },
  queue: { icon: ListOrdered, color: "var(--sky)", empty: "Drag cards here to run them tonight." },
  running: { icon: Sparkles, color: "var(--violet)", empty: "Nothing running right now." },
  needs_you: { icon: Hand, color: "var(--amber)", empty: "All clear. No questions." },
  review: { icon: Eye, color: "var(--emerald)", empty: "Nothing to review yet." },
  done: { icon: CheckCircle2, color: "var(--emerald)", empty: "Shipped work lands here." },
};

function buildItems(cards: Card[]): Items {
  const items = Object.fromEntries(COLUMNS.map((c) => [c.id, [] as string[]])) as Items;
  [...cards].sort((a, b) => a.position - b.position).forEach((c) => items[c.status]?.push(c.id));
  return items;
}

// What's under the pointer wins. closestCorners alone misses an empty column: its tall drop area
// has corners far from the pointer, so the nearest card in the neighbouring column won.
const collision: CollisionDetection = (args) => {
  const hits = pointerWithin(args);
  return hits.length ? hits : closestCorners(args);
};

interface Props {
  onOpenCard: (id: string) => void;
  onNewCard: () => void;
}

export function Board({ onOpenCard, onNewCard }: Props) {
  const { cards, projects, providers, settings, setCards, putCard, refreshCards, holdPolling, run } = useStore();
  const [activeId, setActiveId] = useState<string | null>(null);
  const [dragItems, setDragItems] = useState<Items | null>(null);

  const baseItems = useMemo(() => buildItems(cards), [cards]);
  const items = dragItems ?? baseItems;
  const byId = useMemo(() => new Map(cards.map((c) => [c.id, c])), [cards]);
  const projectById = useMemo(() => new Map(projects.map((p) => [p.id, p])), [projects]);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const columnOf = (id: string, from: Items): Status | undefined => {
    if (id in from) return id as Status;
    return (Object.keys(from) as Status[]).find((s) => from[s].includes(id));
  };

  const onDragStart = ({ active }: DragStartEvent) => {
    holdPolling(true);
    setActiveId(String(active.id));
    setDragItems(baseItems);
  };

  // Move the card into another (allowed) column while hovering, so the list makes room.
  const onDragOver = ({ active, over }: DragOverEvent) => {
    if (!over || !dragItems) return;
    const from = columnOf(String(active.id), dragItems);
    const to = columnOf(String(over.id), dragItems);
    if (!from || !to || from === to || !USER_COLUMNS.includes(to)) return;
    setDragItems((prev) => {
      if (!prev) return prev;
      const fromList = prev[from].filter((x) => x !== active.id);
      const toList = [...prev[to]];
      const overIndex = toList.indexOf(String(over.id));
      toList.splice(overIndex >= 0 ? overIndex : toList.length, 0, String(active.id));
      return { ...prev, [from]: fromList, [to]: toList };
    });
  };

  const finish = () => {
    setActiveId(null);
    setDragItems(null);
    holdPolling(false);
  };

  const onDragEnd = async ({ active, over }: DragEndEvent) => {
    const id = String(active.id);
    const card = byId.get(id);
    if (!over || !dragItems || !card) return finish();
    const col = columnOf(id, dragItems);
    if (!col || !USER_COLUMNS.includes(col)) return finish();

    let list = dragItems[col];
    const overIndex = list.indexOf(String(over.id));
    const curIndex = list.indexOf(id);
    if (overIndex >= 0 && overIndex !== curIndex) list = arrayMove(list, curIndex, overIndex);

    const idx = list.indexOf(id);
    if (col === card.status && baseItems[col].indexOf(id) === idx) return finish();

    const prev = byId.get(list[idx - 1])?.position;
    const next = byId.get(list[idx + 1])?.position;
    const position = positionBetween(prev, next);

    // Optimistic: show the card at its new place right away.
    setCards((cs) => cs.map((c) => (c.id === id ? { ...c, status: col, position } : c)));
    finish();
    const saved = await run(() => api.moveCard(id, col, position));
    if (saved) putCard(saved);
    else void refreshCards();
  };

  const active = activeId ? byId.get(activeId) : undefined;

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={collision}
      onDragStart={onDragStart}
      onDragOver={onDragOver}
      onDragEnd={onDragEnd}
      onDragCancel={finish}
    >
      <LayoutGroup>
        <div className="thin-scroll flex min-h-0 flex-1 gap-3 overflow-x-auto px-5 pt-4 pb-5">
          {COLUMNS.map((col) => (
            <Column
              key={col.id}
              status={col.id}
              title={col.title}
              hint={col.hint}
              ids={items[col.id]}
              dragging={!!activeId}
              maxReview={settings?.maxReview}
              onNewCard={onNewCard}
            >
              <AnimatePresence initial={false}>
                {items[col.id].map((id) => {
                  const c = byId.get(id);
                  if (!c) return null;
                  return <SortableCard key={id} card={c} project={projectById.get(c.projectId)} providers={providers} onOpen={onOpenCard} />;
                })}
              </AnimatePresence>
            </Column>
          ))}
        </div>
      </LayoutGroup>
      <DragOverlay dropAnimation={{ duration: 220, easing: "cubic-bezier(0.22, 1, 0.36, 1)" }}>
        {active && <CardFace card={active} project={projectById.get(active.projectId)} providers={providers} overlay />}
      </DragOverlay>
    </DndContext>
  );
}

interface ColumnProps {
  status: Status;
  title: string;
  hint: string;
  ids: string[];
  dragging: boolean;
  maxReview?: number;
  onNewCard: () => void;
  children: React.ReactNode;
}

function Column({ status, title, hint, ids, dragging, maxReview, onNewCard, children }: ColumnProps) {
  const droppable = USER_COLUMNS.includes(status);
  const { setNodeRef, isOver } = useDroppable({ id: status, disabled: !droppable });
  const style = COLUMN_STYLE[status];
  const Icon = style.icon;
  const count = status === "review" && maxReview ? `${ids.length} / ${maxReview}` : String(ids.length);
  const reviewFull = status === "review" && !!maxReview && ids.length >= maxReview;

  return (
    <section
      className={cn(
        "flex min-w-[186px] flex-1 flex-col rounded-2xl border border-foreground/[0.05] bg-foreground/[0.018] transition-[opacity,border-color,background-color] duration-200",
        dragging && !droppable && "opacity-40",
        dragging && droppable && "border-foreground/[0.08]",
        isOver && droppable && "border-violet/40 bg-violet/[0.05]",
      )}
    >
      <Tooltip>
        <TooltipTrigger asChild>
          <div className="flex items-center gap-2 px-3.5 pt-3 pb-2.5">
            <Icon className="size-3.5" style={{ color: style.color }} />
            <h2 className="text-[13px] font-semibold tracking-tight">{title}</h2>
            <span
              className={cn(
                "rounded-full bg-foreground/[0.06] px-1.5 py-px text-[10.5px] font-medium text-muted-foreground tabular-nums",
                reviewFull && "bg-emerald/15 text-emerald",
              )}
            >
              {count}
            </span>
            {status === "inbox" && (
              <button
                onClick={onNewCard}
                className="ml-auto grid size-5 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-foreground/10 hover:text-foreground"
              >
                <Plus className="size-3.5" />
              </button>
            )}
          </div>
        </TooltipTrigger>
        <TooltipContent side="bottom">{hint}</TooltipContent>
      </Tooltip>

      <SortableContext id={status} items={ids} strategy={verticalListSortingStrategy}>
        <motion.div ref={setNodeRef} layoutScroll className="thin-scroll flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-2 pb-2">
          {children}
          {ids.length === 0 && <EmptyColumn status={status} />}
        </motion.div>
      </SortableContext>
    </section>
  );
}

function EmptyColumn({ status }: { status: Status }) {
  const style = COLUMN_STYLE[status];
  const Icon = status === "running" ? Coffee : style.icon;
  return (
    <motion.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      className="flex flex-col items-center gap-2 rounded-xl border border-dashed border-foreground/[0.07] px-4 py-8 text-center"
    >
      <Icon className="size-5 text-muted-foreground/40" />
      <p className="text-[11.5px] leading-relaxed text-muted-foreground">{style.empty}</p>
    </motion.div>
  );
}
