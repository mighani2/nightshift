import { useEffect, useState } from "react";
import { Laptop, Network } from "lucide-react";
import { getRemote, setRemote } from "@/lib/api";
import { useStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Field } from "./AgentSelects";

/** Chooses which daemon the app talks to: the one on this Mac, or one on another Mac via Tailscale. */
export function ConnectionDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { retryConnection } = useStore();
  const [remote, setRemoteMode] = useState(false);
  const [url, setUrl] = useState("");
  const [token, setToken] = useState("");

  useEffect(() => {
    if (!open) return;
    const r = getRemote();
    setRemoteMode(!!r);
    setUrl(r?.url ?? "");
    setToken(r?.token ?? "");
  }, [open]);

  const valid = !remote || (/^https:\/\/.+\.ts\.net\/?$/.test(url.trim()) && token.trim().length > 0);

  const connect = () => {
    setRemote(remote ? { url, token } : null);
    retryConnection();
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="glass flex flex-col gap-5 p-6 sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-lg">Connection</DialogTitle>
          <DialogDescription>Which Mac runs the night shift. The board, new cards and reviews all go to that Mac.</DialogDescription>
        </DialogHeader>

        <div className="grid grid-cols-2 gap-2">
          <ModeButton active={!remote} onClick={() => setRemoteMode(false)} icon={<Laptop className="size-4" />} title="This Mac" hint="127.0.0.1:47777" />
          <ModeButton active={remote} onClick={() => setRemoteMode(true)} icon={<Network className="size-4" />} title="Another Mac" hint="Over Tailscale" />
        </div>

        {remote && (
          <div className="flex flex-col gap-3">
            <Field label="Address" hint="On the other Mac: tailscale serve --bg 47777">
              <Input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://mac-studio.tail1234.ts.net" className="font-mono text-[13px]" />
            </Field>
            <Field label="Token" hint="On the other Mac: cat ~/Library/Application\ Support/Nightshift/token">
              <Input value={token} onChange={(e) => setToken(e.target.value)} type="password" className="font-mono text-[13px]" />
            </Field>
          </div>
        )}

        <DialogFooter className="-mx-6 -mb-6 bg-foreground/[0.02] px-6 py-4">
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={connect} disabled={!valid}>
            Connect
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ModeButton({ active, onClick, icon, title, hint }: { active: boolean; onClick: () => void; icon: React.ReactNode; title: string; hint: string }) {
  return (
    <button
      onClick={onClick}
      className={cn(
        "flex items-center gap-3 rounded-xl border px-3.5 py-3 text-left transition-colors",
        active ? "border-violet-400/40 bg-violet-500/10" : "border-foreground/[0.06] bg-foreground/[0.02] hover:bg-foreground/[0.035]",
      )}
    >
      <span className={active ? "text-violet" : "text-muted-foreground"}>{icon}</span>
      <span>
        <span className="block text-sm font-medium">{title}</span>
        <span className="block text-xs text-muted-foreground">{hint}</span>
      </span>
    </button>
  );
}
