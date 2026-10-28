import type { ProviderId, ProviderInfo } from "@/lib/api";
import { modelName, providerName } from "@/lib/format";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectSeparator, SelectTrigger, SelectValue } from "@/components/ui/select";

// Radix Select can't use "" as an item value, so "default" is a sentinel.
const DEFAULT = "__default";

export interface AgentValue {
  provider: ProviderId | "";
  model: string;
  effort: string;
}

interface Props {
  value: AgentValue;
  onChange: (v: AgentValue) => void;
  providers: ProviderInfo[];
  /** When set, a first "Default (…)" option maps to "" (cards). Without it, a concrete choice is required (settings). */
  defaults?: { provider: string; model: string; effort: string };
  size?: "sm" | "default";
}

/** Provider / model / effort selects, shared by the new-card dialog, card sheet and settings. */
export function AgentSelects({ value, onChange, providers, defaults, size = "default" }: Props) {
  // Models and efforts come from the explicitly chosen provider, or the default one.
  const effProvider = value.provider || defaults?.provider || "";
  const info = providers.find((p) => p.id === effProvider);
  const models = info?.models ?? [];
  const efforts = info?.efforts ?? [];

  const pick = (v: string) => (v === DEFAULT ? "" : v);

  return (
    <div className="grid grid-cols-3 gap-3">
      <Field label="Provider">
        <Select
          value={value.provider || DEFAULT}
          onValueChange={(v) => {
            const provider = pick(v) as ProviderId | "";
            // A different provider invalidates model/effort: fall back to its defaults.
            onChange(provider === value.provider ? value : { provider, model: "", effort: "" });
          }}
        >
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder="Provider" />
          </SelectTrigger>
          <SelectContent position="popper">
            {defaults && (
              <>
                <SelectItem value={DEFAULT}>Default ({providerName(providers, defaults.provider) || "—"})</SelectItem>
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
        <Select value={value.model || DEFAULT} onValueChange={(v) => onChange({ ...value, model: pick(v) })}>
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder="Model" />
          </SelectTrigger>
          <SelectContent position="popper">
            {defaults && (
              <>
                <SelectItem value={DEFAULT}>
                  Default ({!value.provider || value.provider === defaults.provider ? modelName(providers, effProvider, defaults.model) || "—" : "provider's"})
                </SelectItem>
                <SelectSeparator />
              </>
            )}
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
        <Select value={value.effort || DEFAULT} onValueChange={(v) => onChange({ ...value, effort: pick(v) })}>
          <SelectTrigger size={size} className="w-full">
            <SelectValue placeholder="Effort" />
          </SelectTrigger>
          <SelectContent position="popper">
            {defaults && (
              <>
                <SelectItem value={DEFAULT}>
                  Default ({!value.provider || value.provider === defaults.provider ? defaults.effort || "—" : "provider's"})
                </SelectItem>
                <SelectSeparator />
              </>
            )}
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
      {hint && <p className="text-[11px] text-muted-foreground/70">{hint}</p>}
    </div>
  );
}
