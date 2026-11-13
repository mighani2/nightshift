import type { AgentPick, ProviderId, ProviderInfo } from "@/lib/api";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectSeparator, SelectTrigger, SelectValue } from "@/components/ui/select";

// Radix Select can't use "" as an item value, so "none" is a sentinel.
const NONE = "__none";

export type AgentValue = AgentPick;

interface Props {
  value: AgentValue;
  onChange: (v: AgentValue) => void;
  providers: ProviderInfo[];
  /** When set, the provider select gets this as a first option meaning "nobody" (provider ""). */
  noneLabel?: string;
  size?: "sm" | "default";
}

/** Efforts for one model: its own list, else the provider's. */
export function effortsFor(providers: ProviderInfo[], provider: string, model: string): string[] {
  const info = providers.find((p) => p.id === provider);
  const own = info?.models.find((m) => m.id === model)?.efforts;
  return own && own.length > 0 ? own : (info?.efforts ?? []);
}

/** Keeps the current effort if the model supports it, else "high", else the first one. */
function fitEffort(efforts: string[], current: string): string {
  if (efforts.includes(current)) return current;
  if (efforts.includes("high")) return "high";
  return efforts[0] ?? "";
}

/** A complete choice for a provider: its first model and a fitting effort. */
export function firstChoice(providers: ProviderInfo[], provider: ProviderId | "", effort = "high"): AgentValue {
  if (!provider) return { provider: "", model: "", effort: "" };
  const model = providers.find((p) => p.id === provider)?.models[0]?.id ?? "";
  return { provider, model, effort: fitEffort(effortsFor(providers, provider, model), effort) };
}

/** Provider / model / effort selects, used for a card's builder and its reviewer. */
export function AgentSelects({ value, onChange, providers, noneLabel, size = "default" }: Props) {
  const info = providers.find((p) => p.id === value.provider);
  const models = info?.models ?? [];
  const efforts = effortsFor(providers, value.provider, value.model);
  const off = !value.provider;

  return (
    <div className="grid grid-cols-3 gap-3">
      <Field label="Provider">
        <Select
          value={value.provider || NONE}
          onValueChange={(v) => {
            const provider = (v === NONE ? "" : v) as ProviderId | "";
            if (provider !== value.provider) onChange(firstChoice(providers, provider, value.effort));
          }}
        >
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder="Provider" />
          </SelectTrigger>
          <SelectContent position="popper">
            {noneLabel && (
              <>
                <SelectItem value={NONE}>{noneLabel}</SelectItem>
                <SelectSeparator />
              </>
            )}
            {providers.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {p.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field label="Model">
        <Select
          disabled={off}
          value={value.model || undefined}
          onValueChange={(model) => onChange({ ...value, model, effort: fitEffort(effortsFor(providers, value.provider, model), value.effort) })}
        >
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder={off ? "—" : "Model"} />
          </SelectTrigger>
          <SelectContent position="popper">
            {models.map((m) => (
              <SelectItem key={m.id} value={m.id}>
                {m.name}
              </SelectItem>
            ))}
            {/* Keep an unknown saved value selectable instead of rendering blank. */}
            {value.model && !models.some((m) => m.id === value.model) && <SelectItem value={value.model}>{value.model}</SelectItem>}
          </SelectContent>
        </Select>
      </Field>
      <Field label="Effort">
        <Select disabled={off} value={value.effort || undefined} onValueChange={(effort) => onChange({ ...value, effort })}>
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder={off ? "—" : "Effort"} />
          </SelectTrigger>
          <SelectContent position="popper">
            {efforts.map((e) => (
              <SelectItem key={e} value={e}>
                {e}
              </SelectItem>
            ))}
            {value.effort && !efforts.includes(value.effort) && <SelectItem value={value.effort}>{value.effort}</SelectItem>}
          </SelectContent>
        </Select>
      </Field>
    </div>
  );
}

export function Field({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label className="text-xs font-medium text-muted-foreground">{label}</Label>
      {children}
      {hint && <p className="text-[11px] text-muted-foreground">{hint}</p>}
    </div>
  );
}
