import { useContext, useEffect, useState } from "react";
import { ChatImageAttachments } from "../ChatMessageParts";
import { ChatVideos } from "../ChatVideos";
import { isWidgetID, loadWidget, type WidgetLookup } from "./client";
import { WidgetNotice } from "./Notice";
import { PageWidget } from "./PageWidget";
import { formatCreated } from "./format";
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
  if (widget.type === "html") return <PageWidget key={widget.id} widget={widget} />;
  const count = widget.items.length;
  const isVideo = widget.type === "video";
  const noun = isVideo ? "video" : "image";
  return (
    <section aria-label={widget.title ?? `Widget ${id}`} className={`chat-widget is-${widget.type}`}>
      <header className="chat-widget-header">
        {isVideo ? <VideoIcon /> : <GalleryIcon />}
        {widget.title ? <b title={widget.intent}>{widget.title}</b> : null}
        <span className={widget.title ? "chat-widget-detail" : undefined}>{count} {count === 1 ? noun : `${noun}s`}</span>
        {widget.createdAt ? <span className="chat-widget-detail">{formatCreated(widget.createdAt)}</span> : null}
      </header>
      {isVideo ? <ChatVideos videos={widget.items} /> : <ChatImageAttachments fit images={widget.items.map(item => ({ name: item.name, url: item.url }))} />}
    </section>
  );
}

function VideoIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m16 13 5.223 3.482a.5.5 0 0 0 .777-.416V7.87a.5.5 0 0 0-.752-.432L16 10.5" /><rect height="12" rx="2" width="14" x="2" y="6" /></svg>;
}

function GalleryIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><rect height="18" rx="2" width="18" x="3" y="3" /><circle cx="9" cy="9" r="2" /><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21" /></svg>;
}
