import { useContext, useEffect, useState } from "react";
import { ChatImageAttachments } from "../ChatMessageParts";
import { isWidgetID, loadWidget, type WidgetLookup } from "./client";
import { WidgetScopeContext } from "./scope";
import "./widgets.css";

export function WidgetBlock({ id, isStreaming = false }: { id: string; isStreaming?: boolean }) {
  const scope = useContext(WidgetScopeContext);
  const [lookup, setLookup] = useState<{ id: string; result?: WidgetLookup; failed?: string }>({ id });
  const wellFormed = isWidgetID(id);

  useEffect(() => {
    if (!scope || !wellFormed) return;
    let cancelled = false;
    setLookup({ id });
    loadWidget(scope, id).then(
      result => { if (!cancelled) setLookup({ id, result }); },
      (error: unknown) => { if (!cancelled) setLookup({ id, failed: error instanceof Error ? error.message : String(error) }); },
    );
    return () => { cancelled = true; };
  }, [scope?.projectID, scope?.chatID, id, wellFormed]);

  if (!wellFormed) return isStreaming ? null : <WidgetNotice text={`Widget “${id || "?"}” is not a valid widget ID.`} />;
  if (!scope) return <WidgetNotice text={`Widget ${id} is only available inside its chat.`} />;
  const current = lookup.id === id ? lookup : { id };
  if (current.failed) return <WidgetNotice text={current.failed} />;
  if (!current.result) return <div aria-busy="true" className="chat-widget is-loading" />;
  if (current.result.state === "missing") return <WidgetNotice text={`Widget ${id} does not exist in this chat.`} />;
  const widget = current.result.widget;
  if (!widget.valid) return <WidgetNotice text={`Widget ${id} is no longer valid${widget.error ? `: ${widget.error}` : ""}. It must be created again.`} />;
  const count = widget.items.length;
  return (
    <section aria-label={widget.title ?? `Widget ${id}`} className={`chat-widget is-${widget.type}`}>
      <header className="chat-widget-header">
        <GalleryIcon />
        {widget.title ? <b>{widget.title}</b> : null}
        <span>{count} {count === 1 ? "image" : "images"}</span>
        {widget.createdAt ? <span>{formatCreated(widget.createdAt)}</span> : null}
      </header>
      <ChatImageAttachments fit images={widget.items.map(item => ({ name: item.name, url: item.url }))} />
    </section>
  );
}

function WidgetNotice({ text }: { text: string }) {
  return (
    <div className="chat-widget-notice" role="note">
      <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m21.7 18-8-14a2 2 0 0 0-3.4 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3Z" /><path d="M12 9v4M12 17h.01" /></svg>
      <span>{text}</span>
    </div>
  );
}

function GalleryIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><rect height="18" rx="2" width="18" x="3" y="3" /><circle cx="9" cy="9" r="2" /><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21" /></svg>;
}

function formatCreated(value: number): string {
  return new Date(value).toLocaleString(undefined, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}
