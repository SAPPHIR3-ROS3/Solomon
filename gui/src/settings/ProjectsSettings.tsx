import { useEffect, useState, type FormEvent } from "react";
import { serverEndpoint } from "../platform";
import "./chat-settings.css";
import "./projects.css";

const endpoint = "/__solomon/worktree-directory";

export function ProjectsSettings({ query }: { query: string }) {
  if (!"projects source worktree directory location path".includes(query.trim().toLowerCase())) return null;
  return (
    <section aria-label="Projects settings" className="settings-models">
      <header className="settings-models-header"><h1>Projects</h1></header>
      <div className="settings-models-content">
        <div className="settings-models-panel-heading"><h2>Source</h2></div>
        <WorktreeDirectory />
      </div>
    </section>
  );
}

async function requestDirectory(directory?: string, signal?: AbortSignal): Promise<string> {
  const response = await fetch(await serverEndpoint(endpoint), directory === undefined
    ? { cache: "no-store", signal }
    : { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ directory }) });
  if (!response.ok) {
    const data = await response.json().catch(() => null);
    throw new Error(typeof data?.error === "string" ? data.error : "Could not load or save the worktree directory.");
  }
  if (!response.headers.get("Content-Type")?.includes("application/json")) {
    throw new Error("Update the Solomon server to configure the worktree directory.");
  }
  const data = await response.json();
  if (typeof data.directory !== "string") throw new Error("The server returned an invalid worktree directory.");
  return data.directory;
}

function WorktreeDirectory() {
  const [saved, setSaved] = useState<string>();
  const [directory, setDirectory] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void requestDirectory(undefined, controller.signal).then((value) => {
      if (controller.signal.aborted) return;
      setSaved(value);
      setDirectory(value);
    }).catch((failure: unknown) => {
      if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure));
    });
    return () => controller.abort();
  }, []);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      const value = await requestDirectory(directory);
      setSaved(value);
      setDirectory(value);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    } finally {
      setSaving(false);
    }
  }

  return (
    <form className="settings-worktree-form" onSubmit={(event) => void save(event)}>
      <label htmlFor="worktree-directory">Worktree directory</label>
      <p id="worktree-directory-description">Default location for worktrees. A project can override it with <code>/worktrees project</code>.</p>
      <div className="settings-worktree-controls">
        <input aria-describedby="worktree-directory-description" disabled={saving || saved === undefined} id="worktree-directory"
          onChange={(event) => setDirectory(event.target.value)} placeholder="Loading…" value={directory} />
        <button className="settings-chat-retry" disabled={saving || saved === undefined || !directory.trim() || directory === saved} type="submit">
          {saving ? "Saving…" : "Save"}
        </button>
      </div>
      {error ? <p role="alert">{error}</p> : null}
    </form>
  );
}
