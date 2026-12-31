import { useState } from "react";
import { importNotes, type Preview } from "./api";

export function Import({ onSaved }: { onSaved: () => void }) {
  const [app, setApp] = useState("claude-code");
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  function reset() { setPreview(undefined); setStatus(""); }
  async function run(token?: string) {
    setBusy(true);
    reset();
    try {
      const result = await importNotes(app, text, token);
      if (token) {
        setStatus(result.Saved + " memories saved");
        onSaved();
      } else setPreview(result);
    } catch (error) { setStatus(String(error)); }
    finally { setBusy(false); }
  }
  return <details>
    <summary>Import memories</summary>
    <select disabled={busy} aria-label="Memory source" value={app} onChange={event => { reset(); setText(""); setApp(event.target.value); }}>
      <option value="claude-code">Claude Code</option><option value="codex">Codex</option>
      <option value="chatgpt">ChatGPT</option><option value="claude">Claude</option>
    </select>
    {(app === "claude" || app === "chatgpt") && <>
      <p>Ask the app: List only saved memories, one per line as kind: text (fact, preference, decision or rule). Mark all instructions as rule. No secrets, headings or commentary. Maximum 500 characters per line.</p>
      <textarea disabled={busy} placeholder="Paste the reply" value={text} onChange={event => { reset(); setText(event.target.value); }} />
    </>}
    <button disabled={busy} onClick={() => run()}>Preview</button>
    {preview && <>
      <p>{preview.Items.length} entries, {preview.Skipped} skipped. Rules need separate approval.</p>
      <ul style={{overflowWrap: "anywhere"}}>{preview.Items.map(item => <li key={item.Text}><small>{item.Quote} · {item.Kind}</small> {item.Text}</li>)}</ul>
      <button disabled={!preview.Items.length} onClick={() => run(preview.Token)}>Save for all projects</button>
    </>}
    <output>{status}</output>
  </details>;
}
