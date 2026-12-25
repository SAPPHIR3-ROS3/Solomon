import { useResearchContextMenu } from "../research/ContextMenu";
import { awaitingInputFromPayload, type AwaitingInput } from "./sidebar/awaitingInput";
import { useEffect, useState } from "react";
import { serverEndpoint } from "../platform";

export type ActiveAgentNode = {
  subagentDepth?: number;
  parentSubchatId?: string;
  children?: ActiveAgentNode[];
  id: string;
  kind: "chat" | "subagent" | "research";
  parentChatID?: string;
  parentToolCallID?: string;
  projectID: string;
  provider?: string;
  rootChatID?: string;
  phase?: string;
  status: string;
  task?: string;
  title: string;
};

export type ActiveAgentProject = {
  agents: ActiveAgentNode[];
  id: string;
  name: string;
};

export type ActiveAgentsSnapshot = {
  awaitingInput: AwaitingInput[];
  projects: ActiveAgentProject[];
};

type ActiveAgentsPageProps = {
  onOpenAgent: (projectID: string, projectName: string, node: ActiveAgentNode) => void;
};

const ACTIVE_AGENT_STATUSES = new Set(["running", "queued"]);
const POLL_MS = 1000;

let activeAgentsCache: ActiveAgentsSnapshot | null = null;
let activeAgentsBody = "";
let activeAgentsRequest: Promise<ActiveAgentsSnapshot> | null = null;
let chatActivity: { snapshot: ActiveAgentsSnapshot; activity: ChatActivity } | null = null;

export function activeAgentChatIDsFromProjects(projects: ActiveAgentProject[]): Set<string> {
  const chatIDs = new Set<string>();
  const visit = (node: ActiveAgentNode) => {
    if (node.kind === "chat" && (ACTIVE_AGENT_STATUSES.has(node.status) || Boolean(node.children?.length))) chatIDs.add(node.id);
    if ((node.kind === "subagent" || node.kind === "research") && node.rootChatID) chatIDs.add(node.rootChatID);
    node.children?.forEach(visit);
  };
  projects.forEach((project) => project.agents.forEach(visit));
  return chatIDs;
}

export function activeSubagentProviders(projects: ActiveAgentProject[]): Map<string, string[]> {
  const providers = new Map<string, string[]>();
  const visit = (node: ActiveAgentNode) => {
    if (node.kind === "subagent" && node.rootChatID && ACTIVE_AGENT_STATUSES.has(node.status)) {
      providers.set(node.rootChatID, [...providers.get(node.rootChatID) ?? [], node.provider ?? ""]);
    }
    node.children?.forEach(visit);
  };
  projects.forEach((project) => project.agents.forEach(visit));
  return providers;
}

type ChatActivity = { activeChatIDs: Set<string>; awaitingInput: AwaitingInput[]; subagentProviders: Map<string, string[]> };

// An unchanged snapshot yields the same objects, so polling does not re-render.
export async function fetchChatActivity(): Promise<ChatActivity> {
  const snapshot = await refreshActiveAgents();
  if (chatActivity?.snapshot !== snapshot) {
    const { awaitingInput, projects } = snapshot;
    chatActivity = { snapshot, activity: { activeChatIDs: activeAgentChatIDsFromProjects(projects), awaitingInput, subagentProviders: activeSubagentProviders(projects) } };
  }
  return chatActivity.activity;
}

export function getCachedActiveAgents(): ActiveAgentProject[] | null {
  return activeAgentsCache?.projects ?? null;
}

export function prefetchActiveAgents(): void {
  void refreshActiveAgents().catch(() => {
    // The page retries when the initial prefetch cannot reach the daemon.
  });
}

async function refreshActiveAgents(): Promise<ActiveAgentsSnapshot> {
  if (activeAgentsRequest) return activeAgentsRequest;
  activeAgentsRequest = requestActiveAgents()
    .then((next) => {
      activeAgentsCache = next;
      return next;
    })
    .finally(() => {
      activeAgentsRequest = null;
    });
  return activeAgentsRequest;
}

export function ActiveAgentsPage({ onOpenAgent }: ActiveAgentsPageProps) {
  const [projects, setProjects] = useState<ActiveAgentProject[]>(() => getCachedActiveAgents() ?? []);
  const [error, setError] = useState("");
  const [isLoading, setIsLoading] = useState(() => getCachedActiveAgents() === null);

  useEffect(() => {
    let cancelled = false;
    let requestInFlight = false;
    const load = async () => {
      if (requestInFlight) return;
      requestInFlight = true;
      try {
        const { projects: next } = await refreshActiveAgents();
        if (!cancelled) {
          setProjects(next);
          setError("");
          setIsLoading(false);
        }
      } catch {
        if (!cancelled) {
          if (getCachedActiveAgents() === null) setError("Unable to load active agents.");
          setIsLoading(false);
        }
      } finally {
        requestInFlight = false;
      }
    };
    void load();
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  return (
    <section aria-label="Active agents" className="customization-screen active-agents-screen">
      <div className="customization-content">
        <header className="active-agents-header">
          <h1>Active agents</h1>
          <p>Live agents, nested subagents and deep research across your projects.</p>
        </header>
        {isLoading ? <p className="active-agents-empty">Loading active agents…</p> : null}
        {error ? <p className="active-agents-empty">{error}</p> : null}
        {!isLoading && !error && !projects.length ? <p className="active-agents-empty">No agents are active right now.</p> : null}
        <div className="active-agents-tree">
          {projects.map((project) => (
            <section className="active-agents-project" key={project.id}>
              <h2>{project.name}</h2>
              <ul>
                {project.agents.map((agent) => (
                  <AgentTreeItem key={agent.id} node={agent} onOpen={(node) => onOpenAgent(project.id, project.name, node)} />
                ))}
              </ul>
            </section>
          ))}
        </div>
      </div>
    </section>
  );
}

export function AgentTreeItem({ node, onOpen, depth = 0 }: { node: ActiveAgentNode; onOpen: (node: ActiveAgentNode) => void; depth?: number }) {
  const level = node.kind === "chat" ? 0 : node.subagentDepth ?? Math.max(1, depth);
  const children = node.children ?? [];
  const researchMenu = useResearchContextMenu(node.projectID, () => prefetchActiveAgents());
  return (
    <li data-subagent-depth={level} className={`active-agents-node is-${node.kind}${node.status ? ` is-${node.status}` : ""}`}>
      <button onClick={() => onOpen(node)} onContextMenu={node.kind === "research" ? event => researchMenu.open(event, node) : undefined} onKeyDown={node.kind === "research" ? event => researchMenu.openWithKeyboard(event, node) : undefined} type="button">
        <i aria-hidden="true" className="active-agents-status" />
        <span className="active-agents-kind">{node.kind === "research" ? "Deep Research" : node.kind === "chat" ? "Agent" : level > 1 ? `L${level} Subagent` : "Subagent"}</span>
        <span className="active-agents-title">{node.title}</span>
        {node.status ? <span className="active-agents-badge">{node.status}{node.phase ? ` · ${node.phase}` : ""}</span> : null}
      </button>
      {researchMenu.menu}
      {children.length ? (
        <ul>
          {children.map((child) => (
            <AgentTreeItem key={child.id} node={child} onOpen={onOpen} depth={level + 1} />
          ))}
        </ul>
      ) : null}
    </li>
  );
}

async function requestActiveAgents(signal?: AbortSignal): Promise<ActiveAgentsSnapshot> {
  const response = await fetch(await serverEndpoint("/__solomon/active-agents"), { cache: "no-store", signal });
  if (!response.ok) throw new Error(`Unable to load active agents: ${response.status}`);
  const body = await response.text();
  if (activeAgentsCache && body === activeAgentsBody) return activeAgentsCache;
  const snapshot = activeAgentsSnapshotFromPayload(JSON.parse(body));
  activeAgentsBody = body;
  return snapshot;
}

export function activeAgentsSnapshotFromPayload(payload: unknown): ActiveAgentsSnapshot {
  const record = payload && typeof payload === "object" && !Array.isArray(payload) ? payload as { awaitingInput?: unknown; projects?: unknown } : {};
  const projects = Array.isArray(record.projects) ? record.projects : [];
  return {
    awaitingInput: awaitingInputFromPayload(record.awaitingInput),
    projects: projects.flatMap((entry) => {
      const project = agentProjectFromPayload(entry);
      return project ? [project] : [];
    }),
  };
}

function agentProjectFromPayload(value: unknown): ActiveAgentProject | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const record = value as Record<string, unknown>;
  if (typeof record.id !== "string" || typeof record.name !== "string" || !Array.isArray(record.agents)) return null;
  const agents = record.agents.flatMap((entry) => activeAgentNodesFromPayload(entry));
  if (!agents.length) return null;
  return {
    agents,
    id: record.id,
    name: record.name,
  };
}

export function activeAgentNodesFromPayload(value: unknown): ActiveAgentNode[] {
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  const record = value as Record<string, unknown>;
  if ((record.kind !== "chat" && record.kind !== "subagent" && record.kind !== "research") || typeof record.id !== "string" || typeof record.title !== "string" || typeof record.projectID !== "string") return [];
  const status = typeof record.status === "string" ? record.status.trim().toLowerCase() : "";
  const children = Array.isArray(record.children)
    ? record.children.flatMap((entry) => activeAgentNodesFromPayload(entry))
    : [];
  const node: ActiveAgentNode = {
    subagentDepth: typeof record.subagentDepth === "number" ? record.subagentDepth : undefined,
    parentSubchatId: typeof record.parentSubchatId === "string" ? record.parentSubchatId : undefined,
    children: children.length ? children : undefined,
    id: record.id,
    kind: record.kind,
    parentChatID: typeof record.parentChatID === "string" ? record.parentChatID : undefined,
    parentToolCallID: typeof record.parentToolCallID === "string" ? record.parentToolCallID : undefined,
    projectID: record.projectID,
    provider: typeof record.provider === "string" ? record.provider : undefined,
    rootChatID: typeof record.rootChatID === "string" ? record.rootChatID : undefined,
    phase: typeof record.phase === "string" ? record.phase : undefined,
    status,
    task: typeof record.task === "string" ? record.task : undefined,
    title: record.title,
  };
  if (ACTIVE_AGENT_STATUSES.has(status) || children.length) return [node];
  return children;
}
