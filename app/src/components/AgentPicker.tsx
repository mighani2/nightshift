import type { Delegate, ProviderInfo, SubagentModel } from "@/lib/api";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AgentSelects, type AgentValue } from "./AgentSelects";

interface Props {
  agent: AgentValue;
  reviewer: AgentValue;
  delegate: Delegate;
  subagentModel: SubagentModel;
  onAgent: (v: AgentValue) => void;
  onReviewer: (v: AgentValue) => void;
  onDelegate: (v: Delegate) => void;
  onSubagentModel: (v: SubagentModel) => void;
  providers: ProviderInfo[];
}

const DELEGATE_HINT: Record<Delegate, string> = {
  auto: "The model hands slow, noisy steps to Haiku when it pays off",
  on: "Docker, builds, tests and logs always go to Haiku",
  off: "The model does everything itself",
};

/** A card's builder and reviewer, each with provider, model and effort, plus the Claude subagent options. */
export function AgentPicker({ agent, reviewer, delegate, subagentModel, onAgent, onReviewer, onDelegate, onSubagentModel, providers }: Props) {
  const claude = agent.provider === "claude" || reviewer.provider === "claude";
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
      {claude && (
        <div className="flex items-center justify-between gap-3">
          <span>
            <span className="block text-sm font-medium">Subagents</span>
            <span className="block text-xs text-muted-foreground">Helpers the model starts itself, e.g. to explore code in parallel</span>
          </span>
          <Select value={subagentModel} onValueChange={(v) => onSubagentModel(v as SubagentModel)}>
            <SelectTrigger size="sm" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper">
              <SelectItem value="inherit">Same as model</SelectItem>
              <SelectItem value="sonnet">Sonnet</SelectItem>
              <SelectItem value="haiku">Haiku</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}
      {claude && (
        <div className="flex items-center justify-between gap-3">
          <span>
            <span className="block text-sm font-medium">Haiku helper</span>
            <span className="block text-xs text-muted-foreground">{DELEGATE_HINT[delegate]}</span>
          </span>
          <Tabs value={delegate} onValueChange={(v) => onDelegate(v as Delegate)}>
            <TabsList>
              <TabsTrigger value="off">Off</TabsTrigger>
              <TabsTrigger value="auto">Auto</TabsTrigger>
              <TabsTrigger value="on">On</TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
      )}
    </div>
  );
}
