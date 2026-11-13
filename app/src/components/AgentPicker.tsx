import type { ProviderInfo } from "@/lib/api";
import { AgentSelects, type AgentValue } from "./AgentSelects";

interface Props {
  agent: AgentValue;
  reviewer: AgentValue;
  onAgent: (v: AgentValue) => void;
  onReviewer: (v: AgentValue) => void;
  providers: ProviderInfo[];
}

/** A card's builder and reviewer, each with provider, model and effort. */
export function AgentPicker({ agent, reviewer, onAgent, onReviewer, providers }: Props) {
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <span className="text-sm font-medium">Build with</span>
        <AgentSelects value={agent} onChange={onAgent} providers={providers} />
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
