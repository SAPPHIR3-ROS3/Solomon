import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import type { OpenFile } from "../editor/editorSession";
import { isPreviewFile } from "../editor/previews";
import { fetchProjectFile, PROJECT_GIT_STATUS_CHANGED_EVENT } from "../projects/projects";
import { identifyLanguage } from "./languages";
import { SymbolPanel, type SymbolPanelState } from "./SymbolPanel";
import { querySymbols, revealSymbol, type SymbolItem, type SymbolResult, type SymbolTarget } from "./symbols";

const outsideProject = (path: string) => /^(?:[\\/]|[a-z]:|[a-z][\w+.-]*:\/\/|\.\.(?:[\\/]|$))/i.test(path);
const focusEditor = () => document.querySelector<HTMLElement>(".editor-code .cm-content")?.focus({ preventScroll: true });
const occurrences = (result: SymbolResult) => JSON.stringify([result.count, result.approximate, result.items]);

export function useSymbols({ projectID, openFiles, setFiles, saveFile, openPath }: {
  projectID?: string;
  openFiles: () => OpenFile[];
  setFiles: Dispatch<SetStateAction<OpenFile[]>>;
  saveFile: (path: string, content: string) => Promise<boolean>;
  openPath: (path: string) => Promise<void>;
}) {
  const [panel, setPanel] = useState<SymbolPanelState | null>(null);
  const sequence = useRef(0);
  useEffect(() => () => { sequence.current++; setPanel(null); }, [projectID]);

  async function query(target: SymbolTarget, extra: Record<string, unknown> = {}): Promise<SymbolResult> {
    if (!projectID) throw new Error("Open a folder first");
    for (const file of new Map(openFiles().map(file => [file.path, file])).values()) {
      if (file.content !== file.saved && !isPreviewFile(file.path) && !await saveFile(file.path, file.content)) throw new Error(`${file.path} could not be saved`);
    }
    await target.synchronize();
    const language = (await identifyLanguage(target.path, target.firstLine))?.id;
    return querySymbols(projectID, { action: target.action, path: target.path, language, line: target.line, column: target.column, symbol: target.symbol, limit: 500, timeoutSeconds: 30, ...extra });
  }

  async function show(item: SymbolItem) {
    if (!projectID) return;
    if (outsideProject(item.path)) {
      setPanel(current => current && { ...current, notice: `Outside the project: ${item.path}:${item.line}` });
      return;
    }
    revealSymbol(projectID, item.path, item);
    await openPath(item.path);
  }

  async function perform(state: SymbolPanelState, work: (current: () => boolean) => Promise<SymbolPanelState | null>) {
    const id = ++sequence.current;
    const current = () => sequence.current === id;
    setPanel({ ...state, busy: true, error: undefined, notice: undefined });
    try {
      const next = await work(current);
      if (current()) setPanel(next);
    } catch (error) {
      if (current()) setPanel({ ...state, busy: false, notice: undefined, error: error instanceof Error ? error.message : String(error) });
    }
  }

  function run(target: SymbolTarget) {
    const state: SymbolPanelState = { target, name: target.symbol, busy: false };
    if (target.action === "rename") { sequence.current++; setPanel(state); return; }
    void perform(state, async current => {
      const result = await query(target);
      if (target.action !== "definition" || result.items.length !== 1 || !current()) return { ...state, result };
      const [only] = result.items;
      if (outsideProject(only.path)) return { ...state, result, notice: `Outside the project: ${only.path}:${only.line}` };
      await show(only);
      return null;
    });
  }

  const preview = (state: SymbolPanelState) => perform({ ...state, result: undefined }, async () => ({ ...state, busy: false, error: undefined, notice: undefined, result: await query(state.target, { newName: state.name }), previewed: state.name }));

  const apply = (state: SymbolPanelState) => perform(state, async () => {
    const { target, result: shown } = state;
    const latest = await query(target, { newName: state.name });
    if (!shown || occurrences(latest) !== occurrences(shown)) return { ...state, busy: false, error: undefined, result: latest, previewed: state.name, notice: "The occurrences changed. Check them, then rename again." };
    const before = new Map(openFiles().map(file => [file.path, file.content]));
    const result = await query(target, { newName: state.name, apply: true });
    if (!result.applied) return { ...state, busy: false, result, notice: "Nothing was changed." };
    const conflicts = await reload(result.files ?? [], before);
    if (projectID) window.dispatchEvent(new CustomEvent(PROJECT_GIT_STATUS_CHANGED_EVENT, { detail: { projectID } }));
    focusEditor();
    return { ...state, busy: false, error: conflicts.length ? `Edited during the rename, check: ${conflicts.join(", ")}` : undefined, result, notice: undefined };
  });

  async function reload(paths: string[], before: Map<string, string>): Promise<string[]> {
    if (!projectID) return [];
    const changed = paths.filter(path => before.has(path));
    const loaded = new Map(await Promise.all(changed.map(async path => [path, await fetchProjectFile(projectID, path).catch(() => null)] as const)));
    const conflicts = openFiles().filter(file => loaded.has(file.path) && file.content !== before.get(file.path)).map(file => file.path);
    setFiles(current => current.map(file => {
      const content = loaded.get(file.path);
      return content === null || content === undefined || file.content !== before.get(file.path) ? file : { ...file, content, saved: content };
    }));
    return conflicts;
  }

  const element = panel ? <SymbolPanel state={panel} onName={name => setPanel({ ...panel, name })} onPreview={() => void preview(panel)} onApply={() => void apply(panel)} onOpen={item => void show(item)} onClose={() => {
    sequence.current++;
    setPanel(null);
    focusEditor();
  }} /> : null;
  return { run, element };
}
