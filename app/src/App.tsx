import { useEffect, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { FolderPlus, Moon } from "lucide-react";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { Board } from "@/components/Board";
import { CardSheet } from "@/components/CardSheet";
import { DaemonDown } from "@/components/DaemonDown";
import { Header } from "@/components/Header";
import { NewCardDialog } from "@/components/NewCardDialog";
import { ProjectsDialog } from "@/components/ProjectsDialog";
import { SettingsDialog } from "@/components/SettingsDialog";

export default function App() {
  const { connection, projects, cards } = useStore();
  const [newCard, setNewCard] = useState(false);
  const [projectsOpen, setProjectsOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [openCard, setOpenCard] = useState<string | null>(null);
  const online = connection === "ok";

  // ⌘N: new card, ⌘,: settings.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!online || !(e.metaKey || e.ctrlKey)) return;
      if (e.key === "n") {
        e.preventDefault();
        setNewCard(true);
      } else if (e.key === ",") {
        e.preventDefault();
        setSettingsOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [online]);

  return (
    <div className="app-bg flex h-full flex-col">
      {online ? (
        <Header onNewCard={() => setNewCard(true)} onProjects={() => setProjectsOpen(true)} onSettings={() => setSettingsOpen(true)} />
      ) : (
        <div data-tauri-drag-region className="h-14 shrink-0" />
      )}

      <AnimatePresence mode="wait">
        {online ? (
          <motion.main key="board" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="flex min-h-0 flex-1 flex-col">
            {projects.length === 0 && cards.length === 0 ? (
              <Welcome onAddProject={() => setProjectsOpen(true)} />
            ) : (
              <Board onOpenCard={setOpenCard} onNewCard={() => setNewCard(true)} />
            )}
          </motion.main>
        ) : (
          <motion.main key="down" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="flex min-h-0 flex-1 flex-col">
            <DaemonDown />
          </motion.main>
        )}
      </AnimatePresence>

      {online && (
        <>
          <NewCardDialog open={newCard} onOpenChange={setNewCard} onNeedProject={() => setProjectsOpen(true)} />
          <ProjectsDialog open={projectsOpen} onOpenChange={setProjectsOpen} />
          <SettingsDialog open={settingsOpen} onOpenChange={setSettingsOpen} />
          <CardSheet cardId={openCard} onClose={() => setOpenCard(null)} />
        </>
      )}
    </div>
  );
}

function Welcome({ onAddProject }: { onAddProject: () => void }) {
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <motion.div initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} className="flex max-w-md flex-col items-center text-center">
        <div className="mb-6 grid size-16 place-items-center rounded-2xl border border-white/10 bg-gradient-to-br from-violet-500/30 to-indigo-700/30 shadow-2xl shadow-violet-900/40">
          <Moon className="size-7 text-violet-200" strokeWidth={1.5} />
        </div>
        <h1 className="text-2xl font-semibold tracking-tight">Good evening.</h1>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          Add a project folder, write a card, and let your spare quota work while you sleep. You only look at the results.
        </p>
        <Button
          onClick={onAddProject}
          className="mt-6 gap-1.5 bg-gradient-to-b from-violet-500 to-indigo-600 text-white hover:from-violet-400 hover:to-indigo-500"
        >
          <FolderPlus className="size-4" /> Add your first project
        </Button>
      </motion.div>
    </div>
  );
}
