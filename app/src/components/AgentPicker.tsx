import type { ProviderInfo } from "@/lib/api";
import { Switch } from "@/components/ui/switch";
import { AgentSelects, type AgentValue } from "./AgentSelects";

interface Props {
  agent: AgentValue;
  reviewer: AgentValue;
  delegate: boolean;
  onAgent: (v: AgentValue) => void;
  onReviewer: (v: AgentValue) => void;
  onDelegate: (v: boolean) => void;
  providers: ProviderInfo[];
}

/** A card's builder and reviewer, each with provider, model and effort. */
export function AgentPicker({ agent, reviewer, delegate, onAgent, onReviewer, onDelegate, providers }: Props) {
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <span className="text-sm font-medium">Build with</span>
        <AgentSelects value={agent} onChange={onAgent} providers={providers} />
        {agent.provider === "claude" && (
          <label className="flex cursor-pointer items-center justify-between gap-3">
            <span className="text-xs text-muted-foreground">
              Hand docker, builds, tests and logs to Haiku, so the build model's limit goes to the code
            </span>
            <Switch checked={delegate} onCheckedChange={onDelegate} />
          </label>
        )}
      </div>
      <div className="flex flex-col gap-2">
        <span className="text-sm font-medium">
          Review with <span className="text-xs font-normal text-muted-foreground">reviews the branch, fixes what it finds</span>
        </span>
        <AgentSelects value={reviewer} onChange={onReviewer} providers={providers} noneLabel="No review" />
      </div>
    </div>
  );
}
