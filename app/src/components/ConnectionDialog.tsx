import { useEffect, useState } from "react";
import { Laptop, Loader2, Monitor, RotateCw } from "lucide-react";
import { canConnect, getRemote, remoteUrl, setRemote, tailnetMacs, type Remote } from "@/lib/api";
import { useStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

type Found = { name: string; url: string; state: "checking" | "ok" | "off" };

/** Chooses which Mac runs the night shift: this one, or another of your Macs found over Tailscale. */
export function ConnectionDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { retryConnection } = useStore();
  const [macs, setMacs] = useState<Found[] | null>(null);
  const [error, setError] = useState("");
  const current = getRemote();

  const search = async () => {
    setMacs(null);
    setError("");
    try {
      const list = (await tailnetMacs()).map((m) => ({ name: m.name, url: remoteUrl(m.host), state: "checking" as const }));
      setMacs(list);
      list.forEach(async (m) => {
        const state = (await canConnect(m.url)) ? "ok" : "off";
        setMacs((ms) => ms?.map((x) => (x.url === m.url ? { ...x, state } : x)) ?? null);
      });
    } catch (e) {
      setError(String(e));
      setMacs([]);
    }
  };

  useEffect(() => {
    if (open) void search();
  }, [open]);

  const choose = (r: Remote | null) => {
    setRemote(r);
    retryConnection();
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="glass flex flex-col gap-5 p-6 sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-lg">Which Mac runs the night shift?</DialogTitle>
          <DialogDescription>The board, new cards and reviews all go to that Mac.</DialogDescription>
        </DialogHeader>

        <div className="flex flex-col gap-2">
          <MacRow icon={<Laptop className="size-4" />} name="This Mac" active={!current} onClick={() => choose(null)} />
          {macs?.map((m) => (
            <MacRow
              key={m.url}
              icon={<Monitor className="size-4" />}
              name={m.name}
              active={current?.url === m.url}
              disabled={m.state !== "ok"}
              hint={m.state === "checking" ? "Checking…" : m.state === "off" ? "Nightshift not shared" : undefined}
              onClick={() => choose({ url: m.url, name: m.name })}
            />
          ))}
          {macs === null && (
            <p className="flex items-center gap-2 px-1 py-2 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Looking for your other Macs…
            </p>
          )}
          {error && <p className="px-1 text-sm text-destructive">{error}</p>}
        </div>

        <div className="flex items-start justify-between gap-4 border-t pt-4">
          <p className="text-xs leading-relaxed text-muted-foreground">
            A Mac shows up here when it's on your Tailscale and has <span className="font-medium text-foreground">Remote access</span> turned on in
            Nightshift's settings.
          </p>
          <Button variant="secondary" size="sm" className="shrink-0 gap-1.5" onClick={search} disabled={macs === null}>
            <RotateCw className="size-3.5" /> Search again
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function MacRow({
  icon,
  name,
  hint,
  active,
  disabled,
  onClick,
}: {
  icon: React.ReactNode;
  name: string;
  hint?: string;
  active: boolean;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={cn(
        "flex items-center gap-3 rounded-xl border px-3.5 py-3 text-left transition-colors disabled:cursor-default disabled:opacity-55",
        active ? "border-violet/40 bg-violet/10" : "border-foreground/[0.1] bg-card hover:border-foreground/20",
      )}
    >
      <span className={active ? "text-violet" : "text-muted-foreground"}>{icon}</span>
      <span className="flex-1 text-sm font-medium">{name}</span>
      {hint && <span className="text-xs text-muted-foreground">{hint}</span>}
      {active && <span className="text-xs font-medium text-violet">Connected</span>}
    </button>
  );
}
