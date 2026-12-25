import { useEffect, useRef, useState } from "react";
import { fetchSidebarSearchProjects, type Project } from "../../projects/projects";

import "./search.css";

type Props = {
  projects: Project[];
  onClose: () => void;
  onOpenChat: (project: Project, chatID: string) => void;
};

export function Search({ projects, onClose, onOpenChat }: Props) {
  const layerRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  // A modal <dialog> makes the page inert, which restyles every element of the
  // open chat. A popover covers it from the same top layer without that cost.
  useEffect(() => {
    const layer = layerRef.current;
    const previous = document.activeElement;
    layer?.showPopover?.();
    inputRef.current?.focus();
    const handleKeys = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        closeRef.current();
      } else if (event.key === "Tab" && layer) {
        const stops = [...layer.querySelectorAll<HTMLElement>("input, button")];
        const outside = !layer.contains(document.activeElement);
        const edge = event.shiftKey ? stops[0] : stops.at(-1);
        if (!outside && document.activeElement !== edge) return;
        event.preventDefault();
        (event.shiftKey ? stops.at(-1) : stops[0])?.focus();
      }
    };
    document.addEventListener("keydown", handleKeys, true);
    return () => {
      document.removeEventListener("keydown", handleKeys, true);
      if (previous instanceof HTMLElement && (document.activeElement === document.body || layer?.contains(document.activeElement))) previous.focus({ preventScroll: true });
    };
  }, []);

  const [query, setQuery] = useState("");
  const [loaded, setLoaded] = useState<Project[]>([]);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const limit = Math.min(10000, projects.reduce((max, project) => Math.max(max, project.chatCount), 0));

  const needsOlderChats = projects.some((project) => project.chats.length < Math.min(limit, project.chatCount));

  useEffect(() => {
    if (!needsOlderChats) return;
    let cancelled = false;
    setLoading(true);
    setFailed(false);
    void fetchSidebarSearchProjects(limit)
      .then((items) => { if (!cancelled) setLoaded(items); })
      .catch(() => { if (!cancelled) setFailed(true); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [limit, needsOlderChats, projects]);

  const filter = query.trim().toLowerCase();
  const loadedByID = new Map(loaded.map((project) => [project.id, project]));
  const results = filter ? projects.flatMap((project) => {
    const chats = (project.chats.length < Math.min(limit, project.chatCount) ? loadedByID.get(project.id)?.chats ?? project.chats : project.chats)
      .filter((chat) => chat.title.toLowerCase().includes(filter));
    return chats.length ? [{ project, chats }] : [];
  }) : [];

  return (
    <div className="thread-search-layer" onClick={(event) => { if (event.target === event.currentTarget) onClose(); }} popover="manual" ref={layerRef}>
      <div aria-label="Search threads" aria-modal="true" className="thread-search" role="dialog">
        <div className="thread-search-content">
          <label className="right-side-panel-search">
            <input aria-label="Search threads" ref={inputRef} onChange={(event) => setQuery(event.target.value)} placeholder="Search threads…" type="search" value={query} />
          </label>
          {filter && needsOlderChats && loading ? <p className="right-side-panel-message" role="status">Loading chats…</p> : null}
          {filter && needsOlderChats && failed ? <p className="right-side-panel-message" role="status">Could not load older chats.</p> : null}
          {filter && (!needsOlderChats || (!loading && !failed)) && results.length === 0 ? <p className="right-side-panel-message" role="status">No matching threads.</p> : null}
          {results.map(({ project, chats }) => (
            <section className="side-panel-project" key={project.id}>
              <div className="thread-search-project">{project.name}</div>
              <div className="side-panel-project-children">
                {chats.map((chat) => (
                  <button className="side-panel-action" key={chat.id} onClick={() => { onClose(); onOpenChat(project, chat.id); }} title={chat.title} type="button">
                    <span className="side-panel-action-label">{chat.title}</span>
                  </button>
                ))}
              </div>
            </section>
          ))}
        </div>
      </div>
    </div>
  );
}
