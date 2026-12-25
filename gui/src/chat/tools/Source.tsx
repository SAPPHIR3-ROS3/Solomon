import { EditorState } from "@codemirror/state";
import { EditorView, lineNumbers } from "@codemirror/view";
import { useEffect, useRef, useState } from "react";
import { serverEndpoint } from "../../platform";
import { cursorEditorHighlighting } from "../../syntax/cursorEditorHighlighting";
import { cursorForeground } from "../../syntax/cursorSyntax";

const MAX_FORMATTED = 200;
const formatted = new Map<string, string>();
const theme = EditorView.theme(
  {
    "&": { background: "transparent", color: cursorForeground, height: "100%" },
    ".cm-scroller": { fontFamily: '"Geist Mono", "SFMono-Regular", "Cascadia Code", ui-monospace, monospace', overflow: "auto" },
    ".cm-content": { caretColor: "transparent", padding: "10px 0 11px" },
    ".cm-line": { padding: "0 12px 0 8px" },
    ".cm-gutters": { background: "transparent", border: "none", color: "#52616a", minWidth: "48px" },
    ".cm-gutterElement": { padding: "0 9px 0 8px" },
    ".cm-activeLine, .cm-activeLineGutter": { background: "transparent" },
    "&.cm-focused": { outline: "none" },
    ".cm-selectionBackground, ::selection": { background: "transparent !important" },
  },
  { dark: true },
);

export function CodeModeSource({ source }: { source: string }) {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const [displaySource, setDisplaySource] = useState(() => formatted.get(source) ?? source);

  useEffect(() => {
    const known = formatted.get(source);
    setDisplaySource(known ?? source);
    if (known !== undefined) return;
    let cancelled = false;
    void formatGoSource(source).then((result) => {
      if (!cancelled) setDisplaySource(result);
    });
    return () => { cancelled = true; };
  }, [source]);

  useEffect(() => {
    const parent = hostRef.current;
    if (!parent) return;
    const view = new EditorView({
      parent,
      state: EditorState.create({
        doc: displaySource,
        extensions: [
          lineNumbers(),
          EditorView.lineWrapping,
          EditorState.readOnly.of(true),
          EditorView.editable.of(false),
          ...cursorEditorHighlighting("go"),
          theme,
        ],
      }),
    });
    viewRef.current = view;
    return () => { viewRef.current = null; view.destroy(); };
  }, []);

  useEffect(() => {
    const view = viewRef.current;
    if (!view || view.state.doc.toString() === displaySource) return;
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: displaySource } });
  }, [displaySource]);

  return <div className="chat-code-mode-source-editor"><div ref={hostRef} /></div>;
}

async function formatGoSource(source: string): Promise<string> {
  if (!source.trim()) return source;
  try {
    const response = await fetch(await serverEndpoint("/__solomon/format-go"), {
      body: JSON.stringify({ source }),
      headers: { "Content-Type": "application/json" },
      method: "POST",
    });
    if (!response.ok) return source;
    const payload = await response.json() as { source?: unknown } | null;
    const result = typeof payload?.source === "string" && payload.source ? payload.source : source;
    formatted.set(source, result);
    if (formatted.size > MAX_FORMATTED) formatted.delete(formatted.keys().next().value!);
    return result;
  } catch {
    return source;
  }
}
