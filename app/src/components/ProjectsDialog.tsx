import { useState } from "react";
import { open as openDialog } from "@tauri-apps/plugin-dialog";
import { isTauri } from "@tauri-apps/api/core";
import { AnimatePresence, motion } from "motion/react";
import { ChevronDown, FolderOpen, FolderPlus, Globe, Loader2, Monitor, Package, Sparkles, Trash2 } from "lucide-react";
import { api, getRemote, type Profile, type Project } from "@/lib/api";
import { projectHue } from "@/lib/format";
import { useStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field } from "./AgentSelects";

const EMPTY_PROFILE: Profile = { kind: "web", install: "", check: "", start: "", url: "", build: "", appPath: "", deploy: "", smoke: "" };

const KIND_ICON = { web: Globe, native: Monitor, other: Package };

// Profile fields in display order, with which kinds they matter for.
const PROFILE_FIELDS: { key: Exclude<keyof Profile, "kind">; label: string; placeholder: string; kinds?: Profile["kind"][] }[] = [
  { key: "install", label: "Install", placeholder: "npm ci" },
  { key: "check", label: "Check (build + tests, must exit 0)", placeholder: "npm run build && npm test" },
  { key: "start", label: "Start (on $PORT)", placeholder: "npm run dev -- --port $PORT", kinds: ["web"] },
  { key: "url", label: "URL", placeholder: "http://127.0.0.1:$PORT/", kinds: ["web"] },
  { key: "build", label: "Build", placeholder: "xcodebuild -scheme App", kinds: ["native"] },
  { key: "appPath", label: "App path (relative to repo)", placeholder: "build/App.app", kinds: ["native"] },
  { key: "deploy", label: "Deploy (after merge)", placeholder: "./deploy.sh" },
  { key: "smoke", label: "Smoke test (after deploy, must exit 0)", placeholder: "curl -sf https://example.com/health" },
];

export function ProjectsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { projects, refreshMeta, run } = useStore();
  const [path, setPath] = useState("");
  const [adding, setAdding] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(null);
  const remote = getRemote(); // paths then live on the other Mac, so no local folder picker

  const choose = async () => {
    const dir = await run(() => openDialog({ directory: true, multiple: false, title: "Choose a project folder" }));
    if (typeof dir === "string") setPath(dir);
  };

  const add = async () => {
    if (!path.trim()) return;
    setAdding(true);
    const p = await run(() => api.createProject({ path: path.trim() }), "Project added");
    setAdding(false);
    if (p) {
      setPath("");
      await refreshMeta();
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="glass flex max-h-[86vh] flex-col gap-5 p-6 sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="text-lg">Projects</DialogTitle>
          <DialogDescription>Git folders the night shift may work in. New projects set themselves up on their first card.</DialogDescription>
        </DialogHeader>

        <div className="flex gap-2">
          <Input
            value={path}
            onChange={(e) => setPath(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && add()}
            placeholder={remote ? "Path on the other Mac, e.g. /Users/you/Projekte/my-app" : "/Users/you/Projekte/my-app"}
            className="h-9 font-mono text-[13px]"
          />
          {isTauri() && !remote && (
            <Button variant="secondary" className="h-9 gap-1.5" onClick={choose}>
              <FolderOpen className="size-4" /> Choose folder…
            </Button>
          )}
          <Button className="h-9 gap-1.5" disabled={!path.trim() || adding} onClick={add}>
            {adding ? <Loader2 className="size-4 animate-spin" /> : <FolderPlus className="size-4" />} Add
          </Button>
        </div>

        <div className="thin-scroll -mx-2 flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-2">
          {projects.length === 0 && (
            <div className="flex flex-col items-center gap-2 rounded-xl border border-dashed border-foreground/10 py-10 text-center">
              <FolderPlus className="size-6 text-muted-foreground/40" />
              <p className="text-sm text-muted-foreground">No projects yet. Start with a sandbox, not your most precious repo.</p>
            </div>
          )}
          {projects.map((p) => (
            <ProjectRow key={p.id} project={p} expanded={expanded === p.id} onToggle={() => setExpanded(expanded === p.id ? null : p.id)} />
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function ProjectRow({ project, expanded, onToggle }: { project: Project; expanded: boolean; onToggle: () => void }) {
  const { refreshMeta, run } = useStore();
  const [name, setName] = useState(project.name);
  const [baseBranch, setBaseBranch] = useState(project.baseBranch);
  const [profile, setProfile] = useState<Profile | null>(project.profile);
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const Icon = project.profile ? KIND_ICON[project.profile.kind] : Sparkles;

  const save = async () => {
    setSaving(true);
    const ok = await run(() => api.updateProject(project.id, { name, baseBranch, profile }), "Project saved");
    setSaving(false);
    if (ok) await refreshMeta();
  };

  const remove = async () => {
    if (!confirmDelete) return setConfirmDelete(true);
    const ok = await run(() => api.deleteProject(project.id), "Project removed");
    if (ok) await refreshMeta();
  };

  return (
    <div
      className={cn(
        "rounded-xl border transition-colors",
        expanded ? "border-foreground/[0.1] bg-foreground/[0.035]" : "border-foreground/[0.06] bg-foreground/[0.02] hover:bg-foreground/[0.035]",
      )}
    >
      <button onClick={onToggle} className="flex w-full items-center gap-3 px-4 py-3 text-left">
        <span
          className="grid size-8 shrink-0 place-items-center rounded-lg"
          style={{ background: `oklch(0.72 0.15 ${projectHue(project.id)} / 0.15)`, color: `oklch(0.52 0.15 ${projectHue(project.id)})` }}
        >
          <Icon className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{project.name}</span>
          <span className="block truncate font-mono text-[11px] text-muted-foreground">{project.path}</span>
        </span>
        {project.profile ? (
          <Badge variant="secondary" className="rounded-md capitalize">
            {project.profile.kind}
          </Badge>
        ) : (
          <span className="max-w-52 text-right text-[11px] leading-tight text-muted-foreground">not onboarded yet — the first card will set it up</span>
        )}
        <ChevronDown className={cn("size-4 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-180")} />
      </button>

      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.2 }}
            className="overflow-hidden"
          >
            <div className="flex flex-col gap-4 border-t border-foreground/[0.06] px-4 pt-4 pb-4">
              <div className="grid grid-cols-2 gap-3">
                <Field label="Name">
                  <Input value={name} onChange={(e) => setName(e.target.value)} />
                </Field>
                <Field label="Base branch">
                  <Input value={baseBranch} onChange={(e) => setBaseBranch(e.target.value)} className="font-mono text-[13px]" />
                </Field>
              </div>

              {profile ? (
                <div className="flex flex-col gap-3">
                  <Field label="Kind">
                    <Select value={profile.kind} onValueChange={(kind) => setProfile({ ...profile, kind: kind as Profile["kind"] })}>
                      <SelectTrigger className="w-40">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent position="popper">
                        <SelectItem value="web">Web</SelectItem>
                        <SelectItem value="native">Native Mac app</SelectItem>
                        <SelectItem value="other">Other</SelectItem>
                      </SelectContent>
                    </Select>
                  </Field>
                  <div className="grid grid-cols-2 gap-3">
                    {PROFILE_FIELDS.filter((f) => !f.kinds || f.kinds.includes(profile.kind)).map((f) => (
                      <Field key={f.key} label={f.label}>
                        <Input
                          value={profile[f.key]}
                          onChange={(e) => setProfile({ ...profile, [f.key]: e.target.value })}
                          placeholder={f.placeholder}
                          className="font-mono text-[12px]"
                        />
                      </Field>
                    ))}
                  </div>
                </div>
              ) : (
                <div className="flex items-center justify-between rounded-lg border border-dashed border-foreground/10 px-3.5 py-3">
                  <p className="text-xs text-muted-foreground">The first card's agent will detect how to build, test and deploy this project.</p>
                  <Button variant="ghost" size="sm" onClick={() => setProfile(EMPTY_PROFILE)}>
                    Set up manually
                  </Button>
                </div>
              )}

              <div className="flex items-center justify-between">
                <Button variant="destructive" size="sm" className="gap-1.5" onClick={remove} onMouseLeave={() => setConfirmDelete(false)}>
                  <Trash2 className="size-3.5" />
                  {confirmDelete ? "Click again to remove" : "Remove project"}
                </Button>
                <Button size="sm" onClick={save} disabled={saving} className="gap-1.5">
                  {saving && <Loader2 className="size-3.5 animate-spin" />} Save
                </Button>
              </div>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
