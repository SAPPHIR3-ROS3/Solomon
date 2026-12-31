import { useState, type ReactNode } from "react";
import { forgetMemory, type Memory, type Neighbor } from "./api";

export type Act = (change: () => Promise<unknown>, next?: string) => Promise<boolean>;

export const kindLabels = { fact: "Fact", decision: "Decision", preference: "Preference", rule: "Rule" };

export function MemoryList({ memories, onOpen, action }: { memories: Memory[]; onOpen: (id: string) => void; action?: (memory: Memory) => ReactNode }) {
  return (
    <ul className="memory-list">
      {memories.map(memory => (
        <li key={memory.id}>
          <button className="memory-row" onClick={() => onOpen(memory.id)} type="button">
            <span>{memory.text}</span>
            <small>{kindLabels[memory.kind]}{memory.pending ? " to approve" : ""} · {memory.wing} / {memory.room}{memory.why ? ` · ${memory.why}` : ""}</small>
          </button>
          {action ? <div className="memory-actions">{action(memory)}</div> : null}
        </li>
      ))}
    </ul>
  );
}

export function Neighbors({ neighbors, onOpen, act }: { neighbors: Neighbor[]; onOpen: (id: string) => void; act: Act }) {
  if (!neighbors.length) return null;
  return (
    <section aria-label="Links">
      <h2>Links</h2>
      <ul className="memory-list">
        {neighbors.map(neighbor => (
          <li key={neighbor.link ?? neighbor.id}>
            <button className="memory-row" onClick={() => onOpen(neighbor.id)} type="button">
              <span>{neighbor.text}</span>
              <small>{neighbor.link ? neighbor.outgoing ? "→ " : "← " : ""}{neighbor.why}</small>
            </button>
            {neighbor.link ? <div className="memory-actions"><DeleteButton act={act} id={neighbor.link} label="Remove link" /></div> : null}
          </li>
        ))}
      </ul>
    </section>
  );
}

export function DeleteButton({ id, label, act, next }: { id: string; label: string; act: Act; next?: string }) {
  const [asking, setAsking] = useState(false);
  if (!asking) return <button className="customization-rule-cancel" onClick={() => setAsking(true)} type="button">{label}</button>;
  return (
    <span className="memory-confirm" role="group" aria-label={`Confirm: ${label}`}>
      <span>This cannot be undone.</span>
      <button className="customization-rule-save memory-danger" onClick={() => { setAsking(false); void act(() => forgetMemory(id), next); }} type="button">Confirm</button>
      <button className="customization-rule-cancel" onClick={() => setAsking(false)} type="button">Cancel</button>
    </span>
  );
}
