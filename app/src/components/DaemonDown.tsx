import { motion } from "motion/react";
import { useState } from "react";
import { Loader2, Moon, Network, RotateCw } from "lucide-react";
import { getRemote } from "@/lib/api";
import { useStore } from "@/lib/store";
import { Button } from "@/components/ui/button";
import { ConnectionDialog } from "./ConnectionDialog";

/** Calm full-window state while nightshiftd can't be reached. Polling keeps retrying in the background. */
export function DaemonDown() {
  const { connection, downReason, retryConnection } = useStore();
  const connecting = connection === "connecting";
  const remote = getRemote();
  const [connectionOpen, setConnectionOpen] = useState(false);

  return (
    <div data-tauri-drag-region className="flex flex-1 items-center justify-center p-8">
      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.5, ease: [0.22, 1, 0.36, 1] }}
        className="flex max-w-md flex-col items-center text-center"
      >
        <div className="relative mb-7">
          <div className="absolute inset-0 -z-10 scale-150 rounded-full bg-violet-500/10 blur-3xl" />
          <motion.div
            animate={{ y: [0, -6, 0] }}
            transition={{ duration: 5, repeat: Infinity, ease: "easeInOut" }}
            className="grid size-20 place-items-center rounded-3xl border border-foreground/10 bg-gradient-to-br from-violet-500/30 to-indigo-700/30 shadow-xl shadow-violet-500/20"
          >
            <Moon className="size-9 text-violet" strokeWidth={1.5} />
          </motion.div>
        </div>
        <h1 className="text-2xl font-semibold tracking-tight">{connecting ? "Connecting…" : remote ? "Other Mac not reachable" : "Daemon not running"}</h1>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          {remote
            ? downReason === "token"
              ? `${remote.name} doesn't let this Mac in. Check that Remote access is still on in Nightshift's settings there.`
              : `Nightshift can't reach ${remote.name}. Check that it's awake and on Tailscale.`
            : downReason === "token" && !connecting
            ? "Nightshift couldn't read the daemon's token. Install or start the daemon once and it will create one."
            : "The app talks to nightshiftd on 127.0.0.1:47777. Start it once and it keeps running in the background, even when this window is closed."}
        </p>
        {!remote && <code className="selectable mt-6 rounded-xl border border-foreground/10 bg-muted px-4 py-2.5 font-mono text-sm text-violet">nightshiftd install</code>}
        <div className="mt-6 flex gap-2">
          <Button variant="secondary" className="gap-1.5" onClick={retryConnection} disabled={connecting}>
            {connecting ? <Loader2 className="size-4 animate-spin" /> : <RotateCw className="size-4" />} Retry
          </Button>
          <Button variant="ghost" className="gap-1.5" onClick={() => setConnectionOpen(true)}>
            <Network className="size-4" /> {remote ? "Change connection" : "Use another Mac"}
          </Button>
        </div>
        <p className="mt-3 text-[11px] text-muted-foreground">Retrying every few seconds.</p>
      </motion.div>
      <ConnectionDialog open={connectionOpen} onOpenChange={setConnectionOpen} />
    </div>
  );
}
