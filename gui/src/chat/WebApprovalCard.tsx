import { useEffect, useId, useState } from "react";
import { Select } from "../Select";
import { serverEndpoint } from "../platform";
import "./webApproval.css";

type WebRequest = {
  kind?: string;
  tool?: string;
  arguments?: unknown;
  toolCallId?: string;
  parentTool?: string;
  host?: boolean;
  background?: boolean;
  id: string;
  mode: string;
  url?: string;
  sections?: string[];
  reusable?: boolean;
  allChats?: boolean;
  method?: string;
  command?: string;
  program?: string;
  address?: string;
  intent?: string;
  summary?: string;
  redirects?: { from: string; to: string; status: number; kind?: string }[];
};

export function WebApprovalCard({ projectID, chatID, running }: {
  projectID: string;
  chatID: string;
  running: boolean;
}) {
  const [requests, setRequests] = useState<WebRequest[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const response = await fetch(await endpoint(projectID, chatID), { signal: controller.signal });
        if (response.ok) {
          const data = await response.json();
          if (!controller.signal.aborted) setRequests(Array.isArray(data) ? data : []);
        }
      } catch {
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(refresh, running ? 650 : 2000);
      }
    }
    void refresh();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [projectID, chatID, running]);

  const request = requests[0];
  return request ? (
    <ApprovalPrompt key={request.id} request={request} onDecision={async (action, section) => {
      const response = await fetch(await endpoint(projectID, chatID), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: request.id, action, section }),
      });
      if (!response.ok) throw new Error("Could not save the web decision.");
      setRequests((current) => current.filter((entry) => entry.id !== request.id));
    }} />
  ) : null;
}

function argumentText(request: WebRequest, keys: string[]) {
  const args = request.arguments && typeof request.arguments === "object" ? request.arguments as Record<string, unknown> : {};
  for (const key of keys) {
    const value = args[key];
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

function usageIntent(request: WebRequest) {
  return request.intent?.trim() || argumentText(request, ["intent"]);
}

function usageLine(request: WebRequest) {
  const tool = request.tool ?? "shell";
  const command = request.command || argumentText(request, ["command"]);
  if (request.url) return [tool, request.program || command, linkLabel(request.url) + (request.address ? ` (${request.address})` : "")].filter(Boolean).join(" → ");
  const summary = request.summary || command || argumentText(request, ["path", "url", "name", "query", "destination", "target"]);
  return [tool, summary].filter(Boolean).join(" → ");
}

function linkLabel(url: string) {
  return url.replace(/^tcp:\/\//, "").replace(/(:\/\/[^/]+|^[^/]+)\/$/, "$1");
}

function endpoint(project: string, chat: string) {
  return serverEndpoint(`/__solomon/web-access/pending?${new URLSearchParams({ project, chat })}`);
}

function ApprovalPrompt({ request, onDecision }: { request: WebRequest; onDecision: (action: string, section: string) => Promise<void> }) {
  const urlID = useId();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const redirects = request.redirects ?? [];
  const isUsage = request.kind === "usage";
  const sections = request.sections ?? [];
  const [section, setSection] = useState(sections[0] ?? "");
  const redirectLabel = (hop: NonNullable<WebRequest["redirects"]>[number]) =>
    hop.status || (hop.kind === "scriptInitiated" ? "JavaScript" : "Page refresh");
  const actions = isUsage && request.allChats
    ? [["once", "Allow once"], ["all-chats-here", "Allow for this chat"], ["all-chats", "Always allow"]]
    : isUsage
    ? [["once", "Allow once"], ...(request.command && request.reusable ? [request.url ? ["command-link", "Allow command for link"] : ["command", "Allow command"]] : [])]
    : request.mode === "ask-new-links" && request.reusable
    ? [["link", "Allow link"], ...(section ? [["section", "Allow section"], ["chat-section", "Allow section for this chat"]] : [])]
    : [["once", "Allow once"]];
  async function decide(action: string) {
    setSaving(true);
    setError("");
    try { await onDecision(action, section); }
    catch (reason) { setError(String(reason)); setSaving(false); }
  }
  return (
    <section className="chat-rate-limit-resume-card web-approval" aria-label={request.kind === "usage" ? "Usage approval request" : "Web access request"}>
      <span className="web-approval-intent">{usageIntent(request) || (isUsage ? `Run ${request.tool ?? "tool"}` : "Request web access")}</span>
      {redirects.length > 0 && <details className="web-approval-redirects">
        <summary>{redirects.length} {redirects.length === 1 ? "redirect" : "redirects"} · {redirectLabel(redirects[redirects.length - 1])}</summary>
        <ol>{redirects.map((hop, index) => <li key={index}>{redirectLabel(hop)} · {hop.from} → {hop.to}</li>)}</ol>
      </details>}
      {isUsage ? <>
        {request.url && request.command ? <div className="web-approval-target">
          <pre className="web-approval-section web-approval-command" tabIndex={0} aria-describedby={urlID}>{usageLine(request)}</pre>
          <span className="web-approval-tooltip web-approval-full-command" id={urlID} role="tooltip">{request.command}</span>
        </div> : <pre className="web-approval-section web-approval-command">{usageLine(request)}</pre>}
      </> : <div className="chat-rate-limit-resume-info web-approval-info">
        {request.method && request.method !== "GET" && <span className="chat-rate-limit-resume-text">{request.method}</span>}
        <div className="web-approval-target">
          <span className="chat-rate-limit-resume-models web-approval-path" tabIndex={0} aria-describedby={urlID}>{request.url}</span>
          <span className="web-approval-tooltip" id={urlID} role="tooltip">{request.url}</span>
        </div>
      </div>}
      {!isUsage && request.mode === "ask-new-links" && section && <div className="web-approval-section web-approval-scope">
        <span>Section ·</span> {sections.length === 1 ? section : <Select label="Section" value={section} disabled={saving}
          options={sections.map((scope) => ({ value: scope, label: scope }))} onChange={setSection} />}
      </div>}
      <div className="web-approval-actions">
        {[...actions, ["deny", "Deny"]].map(([action, label]) => (
          <button key={action} type="button" className="chat-rate-limit-resume-button" disabled={saving}
            data-action={action} onClick={() => void decide(action)}>{label}</button>
        ))}
        {request.background && <span className="web-approval-background">In background</span>}
      </div>
      {error && <span role="alert">{error}</span>}
    </section>
  );
}
