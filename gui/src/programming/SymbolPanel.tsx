import { useEffect, useRef, type KeyboardEvent } from "react";
import type { SymbolItem, SymbolResult, SymbolTarget } from "./symbols";
import "./symbols.css";

export type SymbolPanelState = { target: SymbolTarget; name: string; previewed?: string; busy: boolean; result?: SymbolResult; error?: string; notice?: string };

const plural = (count: number, word: string) => `${count} ${word}${count === 1 ? "" : "s"}`;

function summary({ target, busy, result, previewed }: SymbolPanelState): string {
  if (busy) return "Searching…";
  if (!result) return "";
  const files = new Set(result.items.map(item => item.path)).size;
  if (result.applied) return `Renamed to ${previewed}: ${plural(result.count, "occurrence")} in ${plural(result.files?.length ?? files, "file")}`;
  if (!result.count) return target.action === "definition" ? "No definition found" : "No results";
  return `${plural(result.count, target.action === "definition" ? "definition" : target.action === "references" ? "reference" : "occurrence")} in ${plural(result.files?.length || files, "file")}`;
}

export function SymbolPanel({ state, onName, onPreview, onApply, onOpen, onClose }: {
  state: SymbolPanelState;
  onName: (name: string) => void;
  onPreview: () => void;
  onApply: () => void;
  onOpen: (item: SymbolItem) => void;
  onClose: () => void;
}) {
  const { target, name, previewed, busy, result, error, notice } = state;
  const input = useRef<HTMLInputElement>(null);
  const renaming = target.action === "rename" && !result?.applied;
  const ready = renaming && !busy && Boolean(result?.count) && previewed === name && !result?.approximate;
  useEffect(() => { if (target.action === "rename") { input.current?.focus(); input.current?.select(); } }, [target]);
  useEffect(() => {
    const close = (event: globalThis.KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented || !(event.target instanceof Element) || !event.target.closest(".editor-code")) return;
      event.preventDefault();
      onClose();
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [onClose]);
  const title = target.action === "definition" ? "Definitions of" : target.action === "references" ? "References to" : "Rename";
  const groups = new Map<string, SymbolItem[]>();
  for (const item of result?.items ?? []) groups.set(item.path, [...groups.get(item.path) ?? [], item]);
  const keys = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key === "Escape") { event.preventDefault(); event.stopPropagation(); onClose(); return; }
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    const rows = [...event.currentTarget.querySelectorAll<HTMLButtonElement>(".symbol-panel-item")];
    if (!rows.length) return;
    event.preventDefault();
    const current = rows.indexOf(document.activeElement as HTMLButtonElement);
    rows[current < 0 ? 0 : (current + (event.key === "ArrowUp" ? -1 : 1) + rows.length) % rows.length].focus();
  };
  return <section className="symbol-panel" aria-label={`${title} ${target.symbol}`} aria-busy={busy} onKeyDown={keys}>
    <header>
      <strong>{title} <code>{target.symbol}</code></strong>
      <span role="status">{summary(state)}</span>
      {result?.approximate ? <span className="symbol-panel-badge" title={result.note}>Text search</span> : null}
      <button type="button" aria-label="Close symbol panel" title="Close (Esc)" onClick={onClose}>×</button>
    </header>
    {renaming ? <form onSubmit={event => { event.preventDefault(); if (busy || !name.trim() || name === target.symbol) return; if (ready) onApply(); else onPreview(); }}>
      <input ref={input} aria-label="New name" value={name} spellCheck={false} autoComplete="off" onChange={event => onName(event.target.value.trim())} />
      <button type="submit" disabled={busy || !name || name === target.symbol || Boolean(result?.approximate) && previewed === name}>{ready ? `Rename ${plural(result!.count, "occurrence")}` : "Preview"}</button>
    </form> : null}
    {error ? <p role="alert">{error}</p> : null}
    {notice ? <p>{notice}</p> : null}
    {result?.approximate ? <p>{renaming ? "No language server: these are matches of the name, not of the symbol. Check and edit each one." : "No language server: these are matches of the name and can include unrelated symbols."}</p> : null}
    {result?.incomplete ? <p>The language server is still indexing, so results can be missing.</p> : null}
    {result?.truncated ? <p>Only the first {result.items.length} of {result.count} are listed.</p> : null}
    {groups.size ? <ul>{[...groups].map(([path, items]) => <li key={path}>
      <span className="symbol-panel-file" title={path}>{path}</span>
      {items.map((item, index) => <button className="symbol-panel-item" type="button" key={`${item.line}:${item.column}:${index}`} onClick={() => onOpen(item)}>
        <span className="symbol-panel-line">{item.line}</span>
        <code>{target.action === "rename" ? item.detail || `${item.text ?? ""} → ${item.newText ?? ""}` : item.text || item.path}</code>
        {item.kind && item.kind !== "edit" ? <span className="symbol-panel-kind">{item.kind}</span> : null}
      </button>)}
    </li>)}</ul> : null}
  </section>;
}
