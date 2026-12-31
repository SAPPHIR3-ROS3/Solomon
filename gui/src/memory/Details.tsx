import { useId, useState } from "react";
import { Select } from "../Select";
import { approveRule, editMemory, restoreVersion, type Edit, type Kind, type Memory, type Neighbor, type Room, type Source, type Version } from "./api";
import { DeleteButton, kindLabels, Neighbors, type Act } from "./lists";

type Props = {
  act: Act;
  afterDelete: string;
  memory: Memory;
  neighbors: Neighbor[];
  onOpen: (id: string) => void;
  onOpenChat: (source: Source) => void;
  projectName: string;
  rooms: Room[];
  sources: Source[];
  versions: Version[];
};

export function Details({ act, afterDelete, memory, neighbors, onOpen, onOpenChat, projectName, rooms, sources, versions }: Props) {
  const [editing, setEditing] = useState(false);
  return (
    <article aria-label="Memory details" className="memory-details">
      {editing ? <Editor act={act} memory={memory} onClose={() => setEditing(false)} rooms={rooms} /> : <>
        <h2 className="memory-text">{memory.text}</h2>
        {memory.quote ? <blockquote>{memory.quote}</blockquote> : null}
        <dl>
          <dt>Kind</dt><dd>{kindLabels[memory.kind]}{memory.pending ? ", waiting for your approval" : ""}</dd>
          <dt>Visible in</dt><dd>{projectName}</dd>
          {memory.keywords ? <><dt>Keywords</dt><dd>{memory.keywords}</dd></> : null}
          <dt>Updated</dt><dd>{day(memory.updated_at)}</dd>
          {sources.length ? <><dt>From</dt><dd className="memory-sources">{sources.map(source => (
            <button key={source.project + source.chat} onClick={() => onOpenChat(source)} type="button">{source.title || "Untitled chat"}</button>
          ))}</dd></> : null}
        </dl>
        <div className="memory-actions">
          {memory.pending ? <button className="customization-rule-save" onClick={() => void act(() => approveRule(memory))} type="button">Approve</button> : null}
          <button className="customization-rule-save" onClick={() => setEditing(true)} type="button">Edit</button>
          <DeleteButton act={act} id={memory.id} label="Delete" next={afterDelete} />
        </div>
      </>}
      <Neighbors act={act} neighbors={neighbors} onOpen={onOpen} />
      {versions.length ? (
        <section aria-label="Earlier versions">
          <h2>Earlier versions</h2>
          <ul className="memory-list">
            {versions.map(version => (
              <li key={version.position}>
                <div className="memory-row"><span>{version.text}</span><small>{kindLabels[version.kind]} · {version.wing} / {version.room} · until {day(version.replaced_at)}</small></div>
                <div className="memory-actions"><button className="customization-rule-save" onClick={() => void act(() => restoreVersion(memory.id, version.position))} type="button">Restore</button></div>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </article>
  );
}

function Editor({ act, memory, onClose, rooms }: { act: Act; memory: Memory; onClose: () => void; rooms: Room[] }) {
  const id = useId();
  const [edit, setEdit] = useState<Edit>({ kind: memory.kind, text: memory.text, keywords: memory.keywords ?? "", wing: memory.wing, room: memory.room, everywhere: false });
  const [saving, setSaving] = useState(false);
  const change = (part: Partial<Edit>) => setEdit(current => ({ ...current, ...part }));
  const valid = Boolean(edit.text.trim() && edit.wing.trim() && edit.room.trim());
  return (
    <form className="memory-editor" onSubmit={event => {
      event.preventDefault();
      setSaving(true);
      void act(() => editMemory(memory.id, edit)).then(done => { setSaving(false); if (done) onClose(); });
    }}>
      <label>Text<textarea className="customization-text-input" maxLength={500} onChange={event => change({ text: event.target.value })} rows={3} value={edit.text} /></label>
      <label>Keywords<input className="customization-text-input" maxLength={300} onChange={event => change({ keywords: event.target.value })} value={edit.keywords} /></label>
      <div className="memory-editor-row">
        <label>Wing<input className="customization-text-input" list={`${id}-wings`} maxLength={80} onChange={event => change({ wing: event.target.value })} value={edit.wing} /></label>
        <label>Room<input className="customization-text-input" list={`${id}-rooms`} maxLength={80} onChange={event => change({ room: event.target.value })} value={edit.room} /></label>
        <label className="settings-input">Kind<Select label="Kind" value={edit.kind} onChange={kind => change({ kind: kind as Kind })} options={Object.entries(kindLabels).map(([value, label]) => ({ value, label }))} /></label>
      </div>
      <datalist id={`${id}-wings`}>{[...new Set(rooms.map(room => room.wing))].map(wing => <option key={wing} value={wing} />)}</datalist>
      <datalist id={`${id}-rooms`}>{[...new Set(rooms.map(room => room.name))].map(room => <option key={room} value={room} />)}</datalist>
      {memory.project ? <label className="memory-check"><input checked={edit.everywhere} onChange={event => change({ everywhere: event.target.checked })} type="checkbox" />Make it visible in every project</label> : null}
      <div className="memory-actions">
        <button className="customization-rule-save" disabled={saving || !valid} type="submit">Save</button>
        <button className="customization-rule-cancel" disabled={saving} onClick={onClose} type="button">Cancel</button>
      </div>
    </form>
  );
}

function day(stamp: string) {
  return new Date(stamp).toLocaleDateString();
}
