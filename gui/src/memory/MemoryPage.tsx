import { Import } from "./Import";
import { obsidian } from "./api";
import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import { fetchProjectSidebarData, getCachedProjectSidebarData } from "../projects/projects";
import { approveRule, fetchOverview, fetchPage, searchMemories, type Memory, type Overview, type Page, type Room } from "./api";
import { Details } from "./Details";
import { DeleteButton, MemoryList, Neighbors } from "./lists";
import { openMemory, useOpenID } from "./location";
import { Progress } from "./Progress";
import "./memory.css";

const SEARCH_DELAY_MS = 200;

export function MemoryPage({ onOpenChat }: { onOpenChat: (projectID: string, projectName: string, chatID: string) => void }) {
  const openID = useOpenID();
  const [overview, setOverview] = useState<Overview | null>(null);
  const [page, setPage] = useState<{ id: string; content: Page } | null>(null);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Memory[] | null>(null);
  const [error, setError] = useState("");
  const [projects, setProjects] = useState(() => getCachedProjectSidebarData()?.projects ?? []);
  const fail = useCallback((reason: unknown) => setError(reason instanceof Error ? reason.message : "Unable to reach the memory"), []);
  const loadOverview = useCallback(() => fetchOverview().then(setOverview, fail), [fail]);

  useEffect(() => { void fetchProjectSidebarData().then(data => setProjects(data.projects), () => {}); }, []);
  useEffect(() => { void loadOverview(); }, [loadOverview]);
  useLayoutEffect(() => setError(""), [openID]);
  useEffect(() => {
    if (!openID) return;
    let cancelled = false;
    fetchPage(openID).then(content => { if (!cancelled) setPage({ id: openID, content }); }, reason => { if (!cancelled) fail(reason); });
    return () => { cancelled = true; };
  }, [fail, openID]);
  useEffect(() => {
    const text = query.trim();
    if (!text) return setResults(null);
    let cancelled = false;
    const timer = window.setTimeout(() => {
      searchMemories(text).then(found => { if (!cancelled) { setResults(found); setError(""); } }, reason => { if (!cancelled) fail(reason); });
    }, SEARCH_DELAY_MS);
    return () => { cancelled = true; window.clearTimeout(timer); };
  }, [fail, query]);

  const act = async (change: () => Promise<unknown>, next?: string) => {
    setError("");
    try {
      await change();
      if (next !== undefined) openMemory(next);
      const current = next ?? openID;
      const [, content] = await Promise.all([loadOverview(), current ? fetchPage(current) : null]);
      if (content) setPage({ id: current, content });
      if (query.trim()) setResults(await searchMemories(query.trim()));
      return true;
    } catch (reason) {
      fail(reason);
      return false;
    }
  };
  const open = (id: string) => { setQuery(""); openMemory(id); };
  const shown = openID && page?.id === openID ? page.content : null;
  const place = shown?.memory ? { id: shown.memory.roomId, wing: shown.memory.wing, name: shown.memory.room } : shown?.room;
  const projectName = (id: string) => id ? projects.find(project => project.id === id)?.name ?? "Another project" : "Every project";
  const roomSize = (id: string) => overview?.rooms.find(room => room.id === id)?.memories ?? 0;

  return (
    <section aria-label="Memory" className="customization-screen memory-screen">
      <div className="customization-content">
        <header className="active-agents-header">
          <h1>Memory</h1>
          <p>What Solomon remembers from earlier chats, by wing and room.</p>
        </header>
        <Progress onError={fail} onSaved={loadOverview} />
        <Import onSaved={loadOverview} />
        <details>
          <summary>Obsidian</summary>
          <form onSubmit={async event => {
            event.preventDefault();
            const form = event.currentTarget;
            const data = new FormData(form);
            const status = form.querySelector("output")!;
            status.value = "Working…";
            try {
              const n = await obsidian(String(data.get("mode")), String(data.get("dir")));
              status.value = n + " notes";
              loadOverview();
            } catch (error) { status.value = String(error); }
          }}>
            <input name="dir" required aria-label="Obsidian folder" placeholder="Absolute folder path" />
            <select name="mode" aria-label="Operation"><option value="export">Export to a new folder</option><option value="import">Apply edits to Solomon</option></select>
            <button type="submit">Run</button> <output />
          </form>
        </details>
        <label className="customization-search">
          <input aria-label="Search memories" onChange={event => setQuery(event.target.value)} placeholder="Search memories" type="search" value={query} />
        </label>
        {error ? <p className="memory-error" role="alert">{error}</p> : null}
        <div className="memory-columns">
          <nav aria-label="Wings and rooms" className="memory-rooms">
            {wings(overview?.rooms ?? []).map(([wing, rooms]) => (
              <section key={wing.toLowerCase()}>
                <h2>{wing}</h2>
                {rooms.map(room => (
                  <button aria-current={place?.id === room.id && !results ? "page" : undefined} key={room.id} onClick={() => open(room.id)} type="button">
                    <span>{room.name}</span><small>{room.memories}</small>
                  </button>
                ))}
              </section>
            ))}
          </nav>
          <div className="memory-main">
            {results ? (
              <section aria-label="Search results">
                <h2>Results</h2>
                {results.length ? <MemoryList memories={results} onOpen={open} /> : <p className="active-agents-empty">No memories match these words.</p>}
              </section>
            ) : openID ? <>
              <p className="memory-path">
                <button onClick={() => open("")} type="button">All memories</button>
                {place ? <> / {place.wing} / {shown?.memory ? <button onClick={() => open(place.id)} type="button">{place.name}</button> : place.name}</> : null}
              </p>
              {shown?.memory ? (
                <Details key={shown.memory.id + shown.memory.updated_at} act={act} memory={shown.memory} neighbors={shown.neighbors ?? []} onOpen={open}
                  afterDelete={roomSize(shown.memory.roomId) > 1 ? shown.memory.roomId : ""}
                  onOpenChat={source => onOpenChat(source.project, projectName(source.project), source.chat)}
                  projectName={projectName(shown.memory.project)} rooms={overview?.rooms ?? []} sources={shown.sources ?? []} versions={shown.versions ?? []} />
              ) : shown?.room ? <>
                <MemoryList memories={shown.memories ?? []} onOpen={open} />
                <Neighbors act={act} neighbors={shown.neighbors ?? []} onOpen={open} />
                <DeleteButton act={act} id={shown.room.id} label={`Delete room and ${shown.room.memories === 1 ? "its memory" : `its ${shown.room.memories} memories`}`} next="" />
              </> : null}
            </> : overview ? <>
              {overview.waiting.length ? (
                <section aria-label="Rules to approve">
                  <h2>Rules to approve</h2>
                  <p className="memory-hint">Solomon follows a rule only after you approve it.</p>
                  <MemoryList memories={overview.waiting} onOpen={open} action={rule => <>
                    <button className="customization-rule-save" onClick={() => void act(() => approveRule(rule))} type="button">Approve</button>
                    <DeleteButton act={act} id={rule.id} label="Reject" />
                  </>} />
                </section>
              ) : null}
              <section aria-label="Latest memories">
                <h2>Latest</h2>
                {overview.latest.length ? <MemoryList memories={overview.latest} onOpen={open} /> : <p className="active-agents-empty">No memories yet. They appear here as Solomon reads your completed chats.</p>}
              </section>
            </> : null}
          </div>
        </div>
      </div>
    </section>
  );
}

function wings(rooms: Room[]): [string, Room[]][] {
  const grouped = new Map<string, [string, Room[]]>();
  for (const room of rooms) {
    const key = room.wing.toLowerCase();
    const wing = grouped.get(key) ?? [room.wing, []];
    wing[1].push(room);
    grouped.set(key, wing);
  }
  return [...grouped.values()];
}
