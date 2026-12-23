import { fileIconName } from "../fileIcons";

export const without = (set: Set<string>, value: string) => { const next = new Set(set); next.delete(value); return next; };
export const baseName = (path: string) => path.split(/[\\/]/).at(-1) ?? path;
export const statusLabel = (code = "") => code === "M" ? "modified" : code === "A" || code === "U" ? "added" : code === "D" ? "deleted" : code === "R" ? "renamed" : "clean";
export function displayWorkspaceName(name: string) { return name && name === name.toUpperCase() ? `${name[0]}${name.slice(1).toLowerCase()}` : name; }
export function abbreviateHomePath(path: string) { const normalized = path.replace(/\\/g, "/"); const home = normalized.match(/^\/(?:Users|home)\/[^/]+(?=\/|$)/)?.[0]; return home ? `~${normalized.slice(home.length)}` : path; }
export function FileIcon({ fileName }: { fileName: string }) {
  return <img className="workspace-file-icon" src={`/vscode-icons/${fileIconName(fileName)}.svg`} alt="" />;
}
