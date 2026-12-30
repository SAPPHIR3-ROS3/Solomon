import { useEffect, useState } from "react";
import { serverEndpoint } from "../platform";

type Grant = { url: string; section: boolean; command?: string; host?: boolean; allChats?: boolean };
type SearchResult = { domains: number; matches: Grant[] };

export function WebGrants() {
  const [expanded, setExpanded] = useState(false);
  const [query, setQuery] = useState("");
  const [result, setResult] = useState<SearchResult>();
  const [version, setVersion] = useState(0);
  const [error, setError] = useState("");
  const [updating, setUpdating] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const response = await fetch(await grantEndpoint(expanded ? query.trim() : ""), { signal: controller.signal });
        if (!response.ok) throw new Error("Could not load approved web destinations.");
        const data = await response.json() as SearchResult;
        if (!controller.signal.aborted) { setResult(data); setError(""); }
      } catch {
        if (!controller.signal.aborted) setError("Could not load approved web destinations.");
      }
    }, expanded ? 250 : 0);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [expanded, query, version]);

  async function revoke(grant: Grant) {
    setUpdating(true);
    try {
      const response = await fetch(await grantEndpoint(""), {
        method: "DELETE",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(grant),
      });
      if (!response.ok) throw new Error("Could not revoke approval.");
      setResult((current) => current && ({ ...current, matches: current.matches.filter(
        (entry) => entry.url !== grant.url || entry.section !== grant.section || entry.command !== grant.command || entry.host !== grant.host || entry.allChats !== grant.allChats,
      ) }));
      setVersion((current) => current + 1);
    } catch {
      setError("Could not revoke approval.");
    } finally {
      setUpdating(false);
    }
  }

  return (
    <div className="settings-web-grants">
      <button type="button" className="settings-web-grants-toggle" aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}>
        {result ? `${result.domains} approved ${result.domains === 1 ? "domain" : "domains"}` : "Approved domains"}
      </button>
      {expanded && <>
        <input aria-label="Search approved web destinations" autoFocus placeholder="Search domains or URLs"
          type="search" value={query} onChange={(event) => {
            setQuery(event.target.value);
            setResult((current) => current && ({ ...current, matches: [] }));
          }} />
        {result?.matches.map((grant) => (
          <div className="settings-web-grant" key={`${grant.section}:${grant.url}:${grant.command ?? ""}:${grant.host ?? false}:${grant.allChats ?? false}`}>
            <div><small>{grant.allChats ? "Saved chats" : grant.url ? `${grant.section ? "Section" : "Link"}${grant.command ? " · command" : ""}` : "Command"}{grant.command ? (grant.host ? " · host" : " · sandbox") : ""}</small>{grant.allChats && <div>Read the chats and memories of all projects</div>}{grant.url && <div title={grant.url}>{grant.url}</div>}{grant.command && <code title={grant.command}>{grant.command}</code>}</div>
            <button type="button" disabled={updating} onClick={() => void revoke(grant)}>Revoke</button>
          </div>
        ))}
      </>}
      {error && <p role="alert">{error}</p>}
    </div>
  );
}

function grantEndpoint(query: string) {
  return serverEndpoint(`/__solomon/web-access/grants?${new URLSearchParams({ q: query })}`);
}
