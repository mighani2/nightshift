import { motion } from "motion/react";
import { Loader2, Moon, RotateCw } from "lucide-react";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";

/** Calm full-window state while nightshiftd can't be reached. Polling keeps retrying in the background. */
export function DaemonDown() {
  const { connection, downReason, retryConnection } = useStore();
  const connecting = connection === "connecting";

  return (
    <div data-tauri-drag-region className="flex flex-1 items-center justify-center p-8">
      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.5, ease: [0.22, 1, 0.36, 1] }}
        className="flex max-w-md flex-col items-center text-center"
      >
        <div className="relative mb-7">
          <div className="absolute inset-0 -z-10 scale-150 rounded-full bg-violet-500/20 blur-3xl" />
          <motion.div
            animate={{ y: [0, -6, 0] }}
            transition={{ duration: 5, repeat: Infinity, ease: "easeInOut" }}
            className="grid size-20 place-items-center rounded-3xl border border-white/10 bg-gradient-to-br from-violet-500/30 to-indigo-700/30 shadow-2xl shadow-violet-900/50"
          >
            <Moon className="size-9 text-violet-200" strokeWidth={1.5} />
          </motion.div>
        </div>
        <h1 className="text-2xl font-semibold tracking-tight">{connecting ? "Connecting…" : "Daemon not running"}</h1>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          {downReason === "token" && !connecting
            ? "Nightshift couldn't read the daemon's token. Install or start the daemon once and it will create one."
            : "The app talks to nightshiftd on 127.0.0.1:47777. Start it once and it keeps running in the background, even when this window is closed."}
        </p>
        <code className="selectable mt-6 rounded-xl border border-white/10 bg-black/40 px-4 py-2.5 font-mono text-sm text-violet-200">nightshiftd install</code>
        <Button variant="secondary" className="mt-6 gap-1.5" onClick={retryConnection} disabled={connecting}>
          {connecting ? <Loader2 className="size-4 animate-spin" /> : <RotateCw className="size-4" />} Retry
        </Button>
        <p className="mt-3 text-[11px] text-muted-foreground/60">Retrying every few seconds.</p>
      </motion.div>
    </div>
  );
}
