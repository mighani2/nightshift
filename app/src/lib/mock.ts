// In-memory stand-in for nightshiftd, used only by `VITE_MOCK=1 npm run dev` in a plain browser.
import type { Card, Project, ProviderInfo, Run, Settings, Status, Usage } from "./api";

const now = Date.now();
const iso = (offsetMin: number) => new Date(now + offsetMin * 60_000).toISOString();

function shot(hueA: number, hueB: number, label: string) {
  const svg = `<svg xmlns='http://www.w3.org/2000/svg' width='640' height='400'>
  <defs><linearGradient id='g' x1='0' y1='0' x2='1' y2='1'>
  <stop offset='0' stop-color='hsl(${hueA} 70% 55%)'/><stop offset='1' stop-color='hsl(${hueB} 70% 35%)'/></linearGradient></defs>
  <rect width='640' height='400' fill='url(#g)'/>
  <rect x='40' y='40' width='560' height='48' rx='10' fill='white' fill-opacity='.25'/>
  <rect x='40' y='120' width='260' height='220' rx='14' fill='white' fill-opacity='.18'/>
  <rect x='330' y='120' width='270' height='100' rx='14' fill='white' fill-opacity='.18'/>
  <text x='330' y='300' font-family='sans-serif' font-size='36' fill='white' fill-opacity='.8'>${label}</text></svg>`;
  return "data:image/svg+xml;utf8," + encodeURIComponent(svg);
}

const projects: Project[] = [
  {
    id: "p1",
    name: "nightshift-sandbox-web",
    path: "~/Projekte/nightshift-sandbox-web",
    baseBranch: "main",
    profile: {
      kind: "web",
      install: "npm ci",
      check: "npm run build && npm test",
      start: "npm run dev -- --port $PORT",
      url: "http://127.0.0.1:$PORT/",
      build: "",
      appPath: "",
      deploy: "",
      smoke: "curl -sf http://127.0.0.1:3000/health",
    },
  },
  { id: "p2", name: "lifeos-data", path: "~/Projekte/lifeos-data", baseBranch: "main", profile: null },
  {
    id: "p3",
    name: "Takes",
    path: "~/Projekte/takes",
    baseBranch: "main",
    profile: {
      kind: "native",
      install: "",
      check: "xcodebuild test",
      start: "",
      url: "",
      build: "xcodebuild -scheme Takes",
      appPath: "build/Takes.app",
      deploy: "",
      smoke: "",
    },
  },
];

function card(partial: Partial<Card> & Pick<Card, "id" | "title" | "status" | "projectId">): Card {
  return {
    body: "",
    provider: "",
    model: "",
    effort: "",
    delegate: "",
    subagentModel: "",
    runNow: false,
    position: 1,
    question: "",
    failure: "",
    summary: "",
    howToTest: "",
    visible: false,
    before: [],
    after: [],
    appPath: "",
    branch: `nightshift/${partial.id}`,
    notes: [],
    createdAt: iso(-600),
    updatedAt: iso(-30),
    ...partial,
  };
}

let cards: Card[] = [
  card({ id: "c1", projectId: "p1", title: "Dark mode toggle in the footer", status: "inbox", position: 1, body: "Add a small sun/moon toggle." }),
  card({ id: "c2", projectId: "p2", title: "Dedupe the bookmarks export script", status: "inbox", position: 2 }),
  card({
    id: "c3",
    projectId: "p1",
    title: "Pricing page: annual/monthly switch",
    status: "queue",
    position: 1,
    provider: "claude",
    model: "opus",
    effort: "high",
    runNow: true,
  }),
  card({ id: "c4", projectId: "p1", title: "Speed up the landing hero image", status: "queue", position: 2, provider: "codex" }),
  card({ id: "c5", projectId: "p3", title: "Keyboard shortcut to start recording", status: "queue", position: 3 }),
  card({ id: "c6", projectId: "p1", title: "Contact form with validation", status: "running", position: 1, provider: "claude", model: "sonnet" }),
  card({
    id: "c7",
    projectId: "p2",
    title: "Monthly summary as PDF",
    status: "needs_you",
    position: 1,
    question: "Should the PDF include the raw transactions table, or only the category totals?",
    notes: [{ at: iso(-50), from: "agent", text: "Should the PDF include the raw transactions table, or only the category totals?" }],
  }),
  card({
    id: "c8",
    projectId: "p1",
    title: "Newsletter signup",
    status: "needs_you",
    position: 2,
    failure: "Smoke test failed after deploy: GET /health returned 502. The change was reverted and redeployed.",
  }),
  card({
    id: "c9",
    projectId: "p1",
    title: "Redesign the testimonials section",
    status: "review",
    position: 1,
    visible: true,
    summary: "Testimonials are now a three-column card grid with avatars and a soft gradient background.",
    howToTest: "Open the preview, scroll to 'What people say'. Resize the window: it collapses to one column on mobile.",
    before: [shot(220, 260, "before")],
    after: [shot(280, 330, "after")],
    provider: "claude",
    model: "opus",
    notes: [
      { at: iso(-300), from: "you", text: "Make the cards a bit rounder." },
      { at: iso(-200), from: "agent", text: "Done: radius 16px, added subtle shadow." },
    ],
  }),
  card({
    id: "c10",
    projectId: "p3",
    title: "Waveform under the camera preview",
    status: "review",
    position: 2,
    visible: true,
    summary: "A live audio waveform now sits under the preview.",
    howToTest: "Open the app, start a take, speak.",
    appPath: "/tmp/Takes.app",
  }),
  card({ id: "c11", projectId: "p1", title: "Fix typo in footer", status: "done", position: 1, summary: "Corrected 'Imprit' to 'Imprint'." }),
  card({ id: "c12", projectId: "p2", title: "Add SKR03 code column", status: "done", position: 2, summary: "Export now carries an SKR03 column." }),
];

const providers: ProviderInfo[] = [
  {
    id: "claude",
    name: "Claude",
    models: [
      { id: "fable", name: "Fable" },
      { id: "opus", name: "Opus" },
      { id: "sonnet", name: "Sonnet" },
      { id: "haiku", name: "Haiku" },
    ],
    efforts: ["low", "medium", "high", "max"],
  },
  {
    id: "codex",
    name: "Codex",
    models: [
      { id: "gpt-5.6-sol", name: "GPT-5.6 Sol" },
      { id: "gpt-5.6-mini", name: "GPT-5.6 mini" },
    ],
    efforts: ["low", "medium", "high"],
  },
  { id: "grok", name: "Grok", models: [{ id: "grok-5", name: "Grok 5" }], efforts: ["low", "high"] },
];

let settings: Settings = {
  defaults: { provider: "claude", model: "opus", effort: "high" },
  reviewer: { provider: "codex", model: "gpt-5.6-sol", effort: "high", enabled: true },
  delegate: "auto",
  subagentModel: "sonnet",
  quietHours: { start: "23:00", end: "07:00" },
  maxReview: 3,
  maxParallel: 1,
  burnHoursBeforeReset: 12,
  workStart: "07:00",
  weeklyCap: 70,
  paused: false,
  remoteAccess: false,
};

const usage = (): Usage => ({
  updatedAt: new Date().toISOString(),
  providers: [
    {
      provider: "claude",
      available: true,
      error: "",
      windows: [
        { name: "session", usedPercent: 73, resetsAt: iso(95) },
        { name: "weekly", usedPercent: 22, resetsAt: iso(60 * 8) },
      ],
    },
    {
      provider: "codex",
      available: true,
      error: "",
      windows: [
        { name: "5h", usedPercent: 12, resetsAt: iso(200) },
        { name: "weekly", usedPercent: 48, resetsAt: iso(60 * 72) },
      ],
    },
    { provider: "grok", available: true, error: "", windows: [{ name: "weekly", usedPercent: 50, resetsAt: iso(60 * 31) }] },
  ],
});

const runs: Run[] = [
  { id: "r1", cardId: "c9", step: "build", provider: "claude", model: "opus", effort: "high", status: "ok", startedAt: iso(-90), endedAt: iso(-72) },
  { id: "r2", cardId: "c9", step: "check", provider: "", model: "", effort: "", status: "ok", startedAt: iso(-72), endedAt: iso(-70) },
  { id: "r3", cardId: "c9", step: "review", provider: "codex", model: "gpt-5.6-sol", effort: "high", status: "ok", startedAt: iso(-70), endedAt: iso(-61) },
  { id: "r4", cardId: "c9", step: "evidence", provider: "", model: "", effort: "", status: "ok", startedAt: iso(-61), endedAt: iso(-60) },
  { id: "r5", cardId: "c6", step: "build", provider: "claude", model: "sonnet", effort: "", status: "running", startedAt: iso(-4), endedAt: null },
  { id: "r6", cardId: "c8", step: "ship", provider: "", model: "", effort: "", status: "failed", startedAt: iso(-20), endedAt: iso(-19) },
];

const delay = (ms: number) => new Promise((r) => setTimeout(r, ms));
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));

function findCard(id: string) {
  const c = cards.find((x) => x.id === id);
  if (!c) throw new Error("card not found");
  return c;
}

function touch(c: Card, patch: Partial<Card>) {
  Object.assign(c, patch, { updatedAt: new Date().toISOString() });
  return clone(c);
}

let seq = 100;

export async function mockRequest(method: string, path: string, body?: unknown): Promise<unknown> {
  await delay(60);
  const b = (body ?? {}) as Record<string, unknown>;
  const parts = path.split("/").filter(Boolean); // ["api", ...]
  const [, res, id, action] = parts;
  const key = `${method} ${res}${id ? "/:id" : ""}${action ? "/" + action : ""}`;

  switch (key) {
    case "GET health":
      return { ok: true, name: "Mac Studio" };
    case "GET cards":
      return clone(cards);
    case "POST cards": {
      const status = (b.status as Status) ?? "inbox";
      const max = Math.max(0, ...cards.filter((c) => c.status === status).map((c) => c.position));
      const c = card({
        id: `c${++seq}`,
        projectId: String(b.projectId),
        title: String(b.title),
        status,
        position: max + 1,
        body: String(b.body ?? ""),
        provider: (b.provider as Card["provider"]) ?? "",
        model: String(b.model ?? ""),
        effort: String(b.effort ?? ""),
        createdAt: new Date().toISOString(),
      });
      cards.push(c);
      return clone(c);
    }
    case "PATCH cards/:id":
      return touch(findCard(id), b as Partial<Card>);
    case "DELETE cards/:id":
      cards = cards.filter((c) => c.id !== id);
      return { ok: true };
    case "POST cards/:id/move":
      return touch(findCard(id), { status: b.status as Status, position: Number(b.position) });
    case "POST cards/:id/answer":
    case "POST cards/:id/send-back": {
      const c = findCard(id);
      return touch(c, { status: "queue", question: "", notes: [...c.notes, { at: new Date().toISOString(), from: "you", text: String(b.text) }] });
    }
    case "POST cards/:id/approve":
      return touch(findCard(id), { status: "done" });
    case "POST cards/:id/retry":
      return touch(findCard(id), { status: "queue", failure: "" });
    case "POST cards/:id/preview":
      return { url: "http://127.0.0.1:5173/" };
    case "POST cards/:id/open-app":
      return { ok: true };
    case "GET cards/:id/runs":
      return runs.filter((r) => r.cardId === id);
    case "GET runs/:id/log":
      return Array.from(
        { length: 60 },
        (_, i) =>
          `[${String(i).padStart(3, "0")}] ${i % 7 === 0 ? "$ npm run build" : "  vite v8 building for production… ✓ " + i * 13 + " modules transformed"}`,
      ).join("\n");
    case "GET projects":
      return clone(projects);
    case "POST projects": {
      const p: Project = { id: `p${++seq}`, name: String(b.name || String(b.path).split("/").pop()), path: String(b.path), baseBranch: "main", profile: null };
      projects.push(p);
      return clone(p);
    }
    case "PATCH projects/:id": {
      const p = projects.find((x) => x.id === id)!;
      Object.assign(p, b);
      return clone(p);
    }
    case "DELETE projects/:id":
      projects.splice(
        projects.findIndex((x) => x.id === id),
        1,
      );
      return { ok: true };
    case "GET usage":
      return usage();
    case "GET providers":
      return clone(providers);
    case "GET settings":
      return clone(settings);
    case "PUT settings":
      settings = clone(b as unknown as Settings);
      return clone(settings);
  }
  throw new Error(`mock: no handler for ${method} ${path}`);
}
