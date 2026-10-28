import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { toast } from "sonner";
import { api, ApiError, DaemonUnavailableError, getRemote, resetToken, type Card, type Project, type ProviderInfo, type Settings, type Usage } from "./api";

type Connection = "connecting" | "ok" | "down";

interface Store {
  connection: Connection;
  downReason: "token" | "unreachable";
  cards: Card[];
  projects: Project[];
  providers: ProviderInfo[];
  settings: Settings | null;
  usage: Usage | null;
  /** Name of the Mac whose daemon the app talks to, i.e. where cards run. */
  daemonName: string;
  /** Replace or insert one card locally (after a mutation returned it). */
  putCard: (c: Card) => void;
  setCards: (fn: (cards: Card[]) => Card[]) => void;
  refreshCards: () => Promise<void>;
  refreshMeta: () => Promise<void>;
  retryConnection: () => void;
  /** Ignore poll results while true (e.g. during a drag). */
  holdPolling: (hold: boolean) => void;
  /** Run a mutation and toast its error. Returns undefined on failure. */
  run: <T>(fn: () => Promise<T>, success?: string) => Promise<T | undefined>;
}

const Ctx = createContext<Store | null>(null);

export function useStore() {
  const s = useContext(Ctx);
  if (!s) throw new Error("useStore outside StoreProvider");
  return s;
}

export function StoreProvider({ children }: { children: ReactNode }) {
  const [connection, setConnection] = useState<Connection>("connecting");
  const [downReason, setDownReason] = useState<"token" | "unreachable">("unreachable");
  const [cards, setCardsState] = useState<Card[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [usage, setUsage] = useState<Usage | null>(null);
  const [daemonName, setDaemonName] = useState("");
  const hold = useRef(false);
  const connRef = useRef<Connection>("connecting");

  const markDown = useCallback((e: unknown) => {
    if (e instanceof DaemonUnavailableError) {
      setDownReason(e.reason);
      connRef.current = "down";
      setConnection("down");
      return true;
    }
    return false;
  }, []);

  const refreshMeta = useCallback(async () => {
    try {
      const [p, pr, s, h] = await Promise.all([api.projects(), api.providers(), api.settings(), api.health()]);
      setDaemonName(h?.name || getRemote()?.name || "This Mac");
      setProjects(p ?? []);
      setProviders(pr ?? []);
      setSettings(s);
    } catch (e) {
      if (!markDown(e)) console.error(e);
    }
  }, [markDown]);

  const refreshUsage = useCallback(async () => {
    try {
      setUsage(await api.usage());
    } catch (e) {
      if (!markDown(e)) console.error(e);
    }
  }, [markDown]);

  const refreshCards = useCallback(async () => {
    try {
      const c = await api.cards();
      const wasDown = connRef.current !== "ok";
      connRef.current = "ok";
      setConnection("ok");
      if (!hold.current) setCardsState(c ?? []);
      if (wasDown) {
        // Coming (back) online: load everything else too.
        void refreshMeta();
        void refreshUsage();
      }
    } catch (e) {
      if (!markDown(e)) console.error(e);
    }
  }, [markDown, refreshMeta, refreshUsage]);

  // Cards every 3 s (also serves as the background reconnect loop), usage every 60 s.
  useEffect(() => {
    void refreshCards();
    const a = setInterval(refreshCards, 3000);
    const b = setInterval(() => connRef.current === "ok" && refreshUsage(), 60_000);
    return () => {
      clearInterval(a);
      clearInterval(b);
    };
  }, [refreshCards, refreshUsage]);

  const retryConnection = useCallback(() => {
    resetToken();
    connRef.current = "connecting";
    setConnection("connecting");
    void refreshCards();
  }, [refreshCards]);

  const putCard = useCallback((c: Card) => {
    setCardsState((cs) => (cs.some((x) => x.id === c.id) ? cs.map((x) => (x.id === c.id ? c : x)) : [...cs, c]));
  }, []);

  const run = useCallback(
    async <T,>(fn: () => Promise<T>, success?: string) => {
      try {
        const r = await fn();
        if (success) toast.success(success);
        return r;
      } catch (e) {
        if (markDown(e)) return undefined;
        toast.error(e instanceof ApiError || e instanceof Error ? e.message : String(e));
        return undefined;
      }
    },
    [markDown],
  );

  const value = useMemo<Store>(
    () => ({
      connection,
      downReason,
      cards,
      projects,
      providers,
      settings,
      daemonName,
      usage,
      putCard,
      setCards: setCardsState,
      refreshCards,
      refreshMeta,
      retryConnection,
      holdPolling: (h) => (hold.current = h),
      run,
    }),
    [connection, downReason, cards, projects, providers, settings, daemonName, usage, putCard, refreshCards, refreshMeta, retryConnection, run],
  );

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
