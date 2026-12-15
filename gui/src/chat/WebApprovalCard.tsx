import { useEffect, useId, useState } from "react";
import { serverEndpoint } from "../platform";
import "./webApproval.css";
import { usageWebSummary } from "./usageWebSummary";

type WebRequest = {
  kind?: string;
  tool?: string;
  arguments?: unknown;
  toolCallId?: string;
  parentTool?: string;
  host?: boolean;
  id: string;
  mode: string;
  url?: string;
  sections?: string[];
  reusable?: boolean;
  method?: string;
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
  const webUsage = request.kind === "usage" ? usageWebSummary(request.arguments) : null;
  const sections = request.sections ?? [];
  const [section, setSection] = useState(sections[0] ?? "");
  const redirectLabel = (hop: NonNullable<WebRequest["redirects"]>[number]) =>
    hop.status || (hop.kind === "scriptInitiated" ? "JavaScript" : "Page refresh");
  const actions = request.mode === "ask-new-links" && request.reusable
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
      {redirects.length > 0 && <details className="web-approval-redirects">
        <summary>{redirects.length} {redirects.length === 1 ? "redirect" : "redirects"} · {redirectLabel(redirects[redirects.length - 1])}</summary>
        <ol>{redirects.map((hop, index) => <li key={index}>{redirectLabel(hop)} · {hop.from} → {hop.to}</li>)}</ol>
      </details>}
      {webUsage ? <pre className="web-approval-section web-approval-command">{[request.tool ?? "shell", webUsage.command, request.url ? linkLabel(request.url) : webUsage.targets.join(", ")].join(" → ")}</pre> : <>
        <div className="chat-rate-limit-resume-info web-approval-info">
          <span className="chat-rate-limit-resume-text">{request.kind === "usage" ? `Usage · ${request.host ? "Host execution" : "Sandbox action"}` : "Web access"}</span>
          {request.method && request.method !== "GET" && <span className="chat-rate-limit-resume-text">{request.method}</span>}
          <div className="web-approval-target">
            <span className="chat-rate-limit-resume-models" tabIndex={0} aria-describedby={urlID}>{request.kind === "usage" ? `${request.parentTool ?? request.tool} · ${request.tool}` : request.url}</span>
            <span className="web-approval-tooltip" id={urlID} role="tooltip">{request.kind === "usage" ? `${request.parentTool ?? request.tool} · ${request.tool}` : request.url}</span>
          </div>
        </div>
        {request.kind === "usage" && <pre className="web-approval-section">{JSON.stringify(request.arguments, null, 2)}</pre>}
      </>}
      {request.mode === "ask-new-links" && section && <label className="web-approval-section">
        Section · {sections.length === 1 ? section : <select value={section} disabled={saving}
          onChange={(event) => setSection(event.target.value)}>
          {sections.map((scope) => <option key={scope}>{scope}</option>)}
        </select>}
      </label>}
      <div className="web-approval-actions">
        {[...actions, ["deny", "Deny"]].map(([action, label]) => (
          <button key={action} type="button" className="chat-rate-limit-resume-button" disabled={saving}
            data-action={action} onClick={() => void decide(action)}>{label}</button>
        ))}
      </div>
      {error && <span role="alert">{error}</span>}
    </section>
  );
}
