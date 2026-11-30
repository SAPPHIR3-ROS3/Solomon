import { autocompletion } from "@codemirror/autocomplete";
import { StateEffect } from "@codemirror/state";
import { Decoration, EditorView, hoverTooltip, ViewPlugin, type DecorationSet } from "@codemirror/view";
import type { Diagnostic, LanguageConnection, Position, Range } from "./connection";

export function positionAt(view: EditorView, offset: number): Position {
  const line = view.state.doc.lineAt(offset);
  return { line: line.number - 1, character: offset - line.from };
}
export function offsetAt(view: EditorView, position: Position): number {
  const line = view.state.doc.line(Math.max(1, Math.min(view.state.doc.lines, position.line + 1)));
  return Math.max(line.from, Math.min(line.to, line.from + position.character));
}

export const languageDiagnostics = StateEffect.define<Diagnostic[]>();
const diagnosticPlugin = ViewPlugin.fromClass(class {
  decorations: DecorationSet = Decoration.none;
  update(update: import("@codemirror/view").ViewUpdate) {
    if (update.docChanged) this.decorations = Decoration.none;
    for (const transaction of update.transactions) for (const effect of transaction.effects) {
      if (!effect.is(languageDiagnostics)) continue;
      const ranges = effect.value.slice(0, 2000).map(diagnostic => {
        const from = offsetAt(update.view, diagnostic.range.start), to = Math.max(from, offsetAt(update.view, diagnostic.range.end));
        const attributes = { title: diagnostic.message };
        return to > from ? Decoration.mark({ class: diagnostic.severity === 1 ? "language-error" : "language-warning", attributes }).range(from, to)
          : Decoration.line({ attributes: { ...attributes, class: "language-diagnostic-line" } }).range(update.state.doc.lineAt(from).from);
      });
      this.decorations = Decoration.set(ranges, true);
    }
  }
}, { decorations: plugin => plugin.decorations });

const completionTypes = [
  undefined, "text", "method", "function", "constructor", "field", "variable",
  "class", "interface", "namespace", "property", "unit", "value", "enum",
  "keyword", "snippet", "color", "file", "reference", "folder", "enum-member",
  "constant", "struct", "event", "operator", "type",
];

export function completionExtension(connection: LanguageConnection, uri: string, flush: () => void, triggers: string[]) {
  return autocompletion({ override: [async context => {
    const word = context.matchBefore(/[\w$]+/);
    if (!context.explicit && !word && !triggers.includes(context.state.sliceDoc(context.pos - 1, context.pos))) return null;
    const view = context.view;
    if (!view) return null;
    flush();
    const result = await connection.request("textDocument/completion", { textDocument: { uri }, position: positionAt(view, context.pos), context: { triggerKind: context.explicit ? 1 : 3 } }).catch(() => null);
    if (context.aborted || !result) return null;
    const items: Array<{ label: string; kind?: number; detail?: string; insertText?: string; textEdit?: { range?: Range; newText: string }; additionalTextEdits?: { range: Range; newText: string }[] }> = Array.isArray(result) ? result : result.items ?? [];
    return { from: word?.from ?? context.pos, options: items.slice(0, 300).map(item => ({
      label: item.label, detail: item.detail, type: completionTypes[item.kind ?? 0],
      apply: (editor: EditorView, _completion: unknown, from: number, to: number) => {
        const edit = item.textEdit;
        const main = { from: edit?.range ? offsetAt(editor, edit.range.start) : from, to: edit?.range ? offsetAt(editor, edit.range.end) : to, insert: edit?.newText ?? item.insertText ?? item.label };
        const changes = editor.state.changes([main, ...(item.additionalTextEdits ?? []).map(edit => ({ from: offsetAt(editor, edit.range.start), to: offsetAt(editor, edit.range.end), insert: edit.newText }))]);
        editor.dispatch({ changes, selection: { anchor: changes.mapPos(main.from, -1) + main.insert.length }, userEvent: "input.complete" });
      },
    })) };
  }] });
}

export function hoverExtension(connection: LanguageConnection, uri: string, flush: () => void) {
  return hoverTooltip(async (view, pos) => {
    flush();
    const result = await connection.request("textDocument/hover", { textDocument: { uri }, position: positionAt(view, pos) }).catch(() => null);
    if (!result?.contents) return null;
    const contents = Array.isArray(result.contents) ? result.contents : [result.contents];
    const text = contents.map((item: string | { value: string }) => typeof item === "string" ? item : item.value).join("\n\n");
    return { pos, create: () => { const dom = document.createElement("pre"); dom.className = "language-hover"; dom.textContent = text; return { dom }; } };
  });
}

export const languageFeatureTheme = [diagnosticPlugin, EditorView.theme({
  ".cm-tooltip.cm-tooltip-autocomplete > ul": { minWidth: "0", maxWidth: "min(32rem, 90vw)", fontFamily: "var(--font-mono)" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li": { padding: "3px 6px", textAlign: "start" },
  '.cm-tooltip.cm-tooltip-autocomplete > ul > li:has(> .cm-completionIcon:not([class="cm-completionIcon"]))': {
    display: "flex",
    alignItems: "center",
    columnGap: "8px",
    paddingInlineStart: "8px",
  },
  ".cm-tooltip-autocomplete .cm-completionIcon": {
    display: "block",
    flex: "none",
    width: "auto",
    margin: "0",
    padding: "0",
    opacity: "1",
  },
  ".cm-tooltip-autocomplete .cm-completionLabel": {
    minWidth: "0",
    margin: "0",
    padding: "0",
    overflow: "hidden",
    textOverflow: "ellipsis",
  },
  '.cm-tooltip-autocomplete .cm-completionIcon[class="cm-completionIcon"]': { display: "none" },
  ".cm-completionIcon-function, .cm-completionIcon-method, .cm-completionIcon-constructor": { color: "#c5a5ed" },
  ".cm-completionIcon-variable, .cm-completionIcon-field, .cm-completionIcon-property, .cm-completionIcon-constant": { color: "#91c9f7" },
  ".cm-completionIcon-class, .cm-completionIcon-interface, .cm-completionIcon-struct, .cm-completionIcon-enum, .cm-completionIcon-enum-member": { color: "#f0be81" },
  ".cm-completionIcon-keyword": { color: "#9bd7bf" },
  ".cm-tooltip-autocomplete .cm-completionIcon-keyword::after": {
    content: "''",
    display: "block",
    width: "14px",
    height: "14px",
    backgroundColor: "currentColor",
    mask: 'url("data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 viewBox=%270 0 14 14%27%3E%3Cpath fill=%27none%27 stroke=%27black%27 stroke-width=%271.4%27 stroke-linecap=%27round%27 stroke-linejoin=%27round%27 d=%27M7.6 6.4 2 12m1.2-1.2 1 1m.8-2.8 1 1%27/%3E%3Ccircle cx=%279.5%27 cy=%274.5%27 r=%272.5%27 fill=%27none%27 stroke=%27black%27 stroke-width=%271.4%27/%3E%3C/svg%3E") center / contain no-repeat',
  },
  ".cm-completionIcon-constructor::after": { content: "'ƒ'" },
  ".cm-completionIcon-field::after, .cm-completionIcon-enum-member::after": { content: "'◇'" },
  ".cm-completionIcon-unit::after, .cm-completionIcon-value::after": { content: "'#'" },
  ".cm-completionIcon-snippet::after": { content: "'{}'" },
  ".cm-completionIcon-color::after": { content: "'◈'" },
  ".cm-completionIcon-file::after": { content: "'▤'" },
  ".cm-completionIcon-reference::after": { content: "'↗'" },
  ".cm-completionIcon-folder::after": { content: "'⊞'" },
  ".cm-completionIcon-struct::after": { content: "'▦'" },
  ".cm-completionIcon-event::after": { content: "'ϟ'" },
  ".cm-completionIcon-operator::after": { content: "'±'" },
  ".language-error": { textDecoration: "underline wavy #ef7183", textUnderlineOffset: "3px" },
  ".language-warning": { textDecoration: "underline wavy #e6b256", textUnderlineOffset: "3px" },
  ".language-diagnostic-line": { boxShadow: "inset 2px 0 #ef7183" },
  ".language-hover": { margin: "0", padding: "8px", maxWidth: "min(600px, 80vw)", whiteSpace: "pre-wrap", fontFamily: "var(--font-mono)" },
})];
