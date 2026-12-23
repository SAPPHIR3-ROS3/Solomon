import { useEffect, type RefObject } from "react";
import { EditorView, keymap } from "@codemirror/view";
import type { Extension } from "@codemirror/state";
import { sendJSON } from "../platform";

export type SymbolAction = "definition" | "references" | "rename";
export type SymbolTarget = { action: SymbolAction; path: string; firstLine: string; line: number; column: number; symbol: string; synchronize: () => Promise<void> };
export type SymbolItem = { path: string; line: number; column: number; text?: string; newText?: string; kind?: string; detail?: string };
export type SymbolResult = { items: SymbolItem[]; count: number; approximate?: boolean; truncated?: boolean; incomplete?: boolean; applied?: boolean; files?: string[]; note?: string };
type Place = { line: number; column: number };

const revealEvent = "solomon:reveal-symbol";
const places = new Map<string, Place>();
const placeKey = (projectID: string, path: string) => JSON.stringify([projectID, path]);

export async function querySymbols(projectID: string, query: Record<string, unknown>): Promise<SymbolResult> {
  const response = await sendJSON(`/__solomon/language?project=${encodeURIComponent(projectID)}`, query);
  const result = await response.json().catch(() => null);
  if (!response.ok || !result || result.error) throw new Error(result?.error ?? `Language query failed: ${response.status}`);
  return result;
}

function symbolAt(view: EditorView, position: number) {
  const line = view.state.doc.lineAt(position);
  const offset = position - line.from;
  for (const match of line.text.matchAll(/[\p{L}\p{N}_$]+/gu)) {
    if (match.index <= offset && offset <= match.index + match[0].length) {
      return { line: line.number, column: [...line.text.slice(0, match.index)].length + 1, symbol: match[0] };
    }
  }
  return null;
}

export function symbolExtension(run: (action: SymbolAction, symbol: { line: number; column: number; symbol: string }) => void): Extension {
  const apple = /Mac|iPhone|iPad/.test(navigator.platform);
  const command = (action: SymbolAction) => (view: EditorView) => {
    const symbol = symbolAt(view, view.state.selection.main.head);
    if (symbol) run(action, symbol);
    return true;
  };
  return [
    EditorView.clickAddsSelectionRange.of(event => event.altKey),
    EditorView.domEventHandlers({
      mousedown(event, view) {
        if (event.button !== 0 || event.altKey || event.shiftKey || !(apple ? event.metaKey : event.ctrlKey)) return false;
        const position = view.posAtCoords({ x: event.clientX, y: event.clientY });
        const symbol = position === null ? null : symbolAt(view, position);
        if (position === null || !symbol) return false;
        event.preventDefault();
        view.focus();
        view.dispatch({ selection: { anchor: position } });
        run("definition", symbol);
        return true;
      },
    }),
    keymap.of([
      { key: "F12", preventDefault: true, run: command("definition"), shift: command("references") },
      { key: "F2", preventDefault: true, run: command("rename") },
    ]),
  ];
}

export function revealSymbol(projectID: string, path: string, place: Place) {
  places.set(placeKey(projectID, path), place);
  window.dispatchEvent(new Event(revealEvent));
}

export function useRevealedSymbol(viewRef: RefObject<EditorView | null>, projectID: string, path: string) {
  useEffect(() => {
    const key = placeKey(projectID, path);
    let frame: number | undefined;
    const show = (delay: number) => {
      if (frame !== undefined) cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        if (delay > 0) { show(delay - 1); return; }
        const view = viewRef.current, place = places.get(key);
        if (!view || !place) return;
        places.delete(key);
        const line = view.state.doc.line(Math.max(1, Math.min(view.state.doc.lines, place.line)));
        const anchor = line.from + [...line.text].slice(0, Math.max(0, place.column - 1)).join("").length;
        view.dispatch({ selection: { anchor }, effects: EditorView.scrollIntoView(anchor, { y: "center" }) });
        view.focus();
      });
    };
    const revealed = () => { if (places.has(key)) show(0); };
    if (places.has(key)) show(3);
    window.addEventListener(revealEvent, revealed);
    return () => { window.removeEventListener(revealEvent, revealed); if (frame !== undefined) cancelAnimationFrame(frame); };
  }, [viewRef, projectID, path]);
}
