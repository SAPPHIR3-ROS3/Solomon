import { gitMarkers, useGitMarkers } from "./gitMarkers";
import { useEffect, useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { LanguageStatus } from "../programming/Status";
import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { defaultKeymap, history, historyField, historyKeymap, insertNewlineAndIndent, redo } from "@codemirror/commands";
import { indentUnit } from "@codemirror/language";
import { createSearchPanel } from "./searchPanel";
import { openSearchPanel, search, searchKeymap } from "@codemirror/search";
import { EditorState, Transaction } from "@codemirror/state";
import { drawSelection, EditorView, keymap, lineNumbers } from "@codemirror/view";
import { cursorEditorHighlighting } from "../syntax/cursorEditorHighlighting";
import { cursorForeground } from "../syntax/cursorSyntax";
import type { OpenFile, EditorViewState } from "./editorSession";
import { indentationGuides } from "./indentationGuides";

import { languageServerCompartment, useLanguageServer } from "../programming/useLanguageServer";
import { symbolExtension, useRevealedSymbol, type SymbolTarget } from "../programming/symbols";

const histories = new Map<string, EditorState>();

export function CodeEditor({ statusBar, projectID, file, onChange, onCursor, onSave, onSymbol, viewState, onViewState }: {
  statusBar?: HTMLElement | null;
  projectID: string;
  file: OpenFile;
  onChange: (content: string) => void;
  onCursor: (cursor: { line: number; column: number }) => void;
  onSave: (path: string, content: string) => void;
  onSymbol?: (target: SymbolTarget) => void;
  viewState?: EditorViewState;
  onViewState: (state: EditorViewState) => void;
}) {
  const viewRef = useRef<EditorView | null>(null);
  const { status: languageStatus, synchronize } = useLanguageServer(viewRef, projectID, file.id, file.path, file.saved);
  useRevealedSymbol(viewRef, projectID, file.path);
  useGitMarkers(viewRef, projectID, file.path, file.content);
  const host = useRef<HTMLDivElement>(null);
  const callbacks = useRef({ onChange, onCursor, onSave, onSymbol, onViewState });
  callbacks.current = { onChange, onCursor, onSave, onSymbol, onViewState };
  useLayoutEffect(() => {
    if (!host.current) return;
    const historyKey = JSON.stringify([projectID, file.id, file.path]);
    const previous = histories.get(historyKey);
    const cached = previous?.doc.toString() === file.content ? previous : undefined;
    let restoring = Boolean(viewState);
    let frame: number | undefined;
    const saveView = (view: EditorView) => {
      if (restoring) return;
      const { anchor, head } = view.state.selection.main;
      const snapshot = view.scrollSnapshot().value;
      callbacks.current.onViewState({ top: view.scrollDOM.scrollTop, left: view.scrollDOM.scrollLeft, anchor, head, scrollAnchor: snapshot.range.head, scrollOffset: snapshot.yMargin });
    };
    const view = new EditorView({ parent: host.current,
      scrollTo: viewState?.scrollAnchor !== undefined ? EditorView.scrollIntoView(Math.min(file.content.length, viewState.scrollAnchor), { y: "start", yMargin: viewState.scrollOffset ?? 0, x: "start", xMargin: viewState.left }) : undefined,
      state: EditorState.create({
      doc: file.content,
      selection: viewState ? { anchor: Math.min(file.content.length, viewState.anchor), head: Math.min(file.content.length, viewState.head) } : undefined,
      extensions: [
        EditorState.allowMultipleSelections.of(true),
        drawSelection(),
        languageServerCompartment.of([]),
        ...(onSymbol ? [symbolExtension((action, symbol) => callbacks.current.onSymbol?.({ action, ...symbol, path: file.path, firstLine: viewRef.current?.state.doc.line(1).text ?? "", synchronize }))] : []),
        indentationGuides(file.path),
        history(),
        ...(cached ? [historyField.init(() => cached.field(historyField))] : []),
        search({ top: true, createPanel: createSearchPanel }),
        lineNumbers(), ...gitMarkers, ...cursorEditorHighlighting(file.path), EditorView.lineWrapping,
        indentUnit.compute(["doc"], state => /^\t/m.test(state.doc.toString()) ? "\t" : "  "), closeBrackets(),
        EditorView.scrollHandler.of((editor, range, options) => {
          if (!restoring || viewState?.scrollAnchor === undefined || range.head !== Math.min(editor.state.doc.length, viewState.scrollAnchor) || options.y !== "start") return false;
          // Restore the saved line block and pixel offset, rather than the
          // text baseline used by a normal scrollIntoView request.
          editor.scrollDOM.scrollTop = editor.lineBlockAt(range.head).top - (viewState.scrollOffset ?? 0);
          editor.scrollDOM.scrollLeft = viewState.left;
          return true;
        }),
        EditorView.domEventHandlers({ scroll: (_event, editor) => { saveView(editor); } }),
        EditorView.updateListener.of(update => {
          if (update.docChanged) callbacks.current.onChange(update.state.doc.toString());
          if (update.selectionSet || update.docChanged) {
            const pos = update.state.selection.main.head;
            const line = update.state.doc.lineAt(pos);
            callbacks.current.onCursor({ line: line.number, column: pos - line.from + 1 });
            saveView(update.view);
          }
        }),
        keymap.of([
          { key: "Mod-Shift-z", run: redo, preventDefault: true },
          { key: "Ctrl-y", run: redo, preventDefault: true },
          ...historyKeymap,
          ...searchKeymap,
          ...closeBracketsKeymap,
          { key: "Enter", preventDefault: true, run: insertNewlineAndIndent, shift: insertNewlineAndIndent },
          { key: "Mod-s", preventDefault: true, run: editor => { callbacks.current.onSave(file.path, editor.state.doc.toString()); return true; } },
          ...defaultKeymap,
        ]),
        EditorView.theme({
          "&": { height: "100%", background: "transparent", color: cursorForeground },
          ".cm-scroller": { overflow: "auto", fontFamily: 'var(--font-mono)' },
          ".cm-content": { padding: "24px 0 130px", caretColor: "#82aaff" },
          ".cm-line": { padding: "0 28px 0 8px" },
          ".cm-gutters": { minWidth: "64px", background: "transparent", border: "none", color: "#52616a" },
          ".cm-gutterElement": { transform: null },
          "&.cm-focused": { outline: "none" },
          ".cm-selectionBackground, ::selection": { background: "#82aaff55 !important" },
        }, { dark: true }),
      ],
    }) });
    viewRef.current = view;
    const openFind = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing || !(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey || event.key.toLowerCase() !== "f") return;
      event.preventDefault();
      event.stopPropagation();
      openSearchPanel(view);
    };
    window.addEventListener("keydown", openFind, true);
    const position = view.state.selection.main.head;
    const line = view.state.doc.lineAt(position);
    callbacks.current.onCursor({ line: line.number, column: position - line.from + 1 });
    if (viewState) {
      frame = requestAnimationFrame(() => {
        // Let CodeMirror measure its document before restoring the viewport.
        frame = requestAnimationFrame(() => {
          if (viewState.scrollAnchor === undefined) {
            view.scrollDOM.scrollTop = viewState.top;
            view.scrollDOM.scrollLeft = viewState.left;
          }
          restoring = false;
        });
      });
    }
    return () => {
      window.removeEventListener("keydown", openFind, true);
      if (frame !== undefined) cancelAnimationFrame(frame);
      saveView(view);
      viewRef.current = null;
      histories.delete(historyKey);
      histories.set(historyKey, view.state);
      if (histories.size > 100) histories.delete(histories.keys().next().value!);
      view.destroy();
    };
  }, [projectID, file.id, file.path]);
  useEffect(() => {
    const view = viewRef.current;
    if (!view || view.state.doc.toString() === file.content) return;
    const { head } = view.state.selection.main, line = view.state.doc.lineAt(head), top = view.scrollDOM.scrollTop;
    const content = view.state.toText(file.content), target = content.line(Math.min(line.number, content.lines));
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: content }, selection: { anchor: Math.min(target.to, target.from + head - line.from) }, annotations: Transaction.addToHistory.of(false) });
    view.scrollDOM.scrollTop = top;
  }, [file.content]);
  return <div className="editor-code-container"><div className="editor-code" ref={host} />{statusBar ? createPortal(<LanguageStatus path={file.path} firstLine={file.content.split("\n", 1)[0]} status={languageStatus} />, statusBar) : null}</div>;
}

