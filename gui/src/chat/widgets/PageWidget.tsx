import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { DiagramUnitContext } from "../diagramSizing";
import { fetchForWidget, loadWidgetPage, type Widget, type WidgetFetchResult } from "./client";
import { formatCreated } from "./format";
import { WidgetNotice } from "./Notice";
import { pageMessage, widgetDocument, widgetKey } from "./page";
import { WidgetScopeContext } from "./scope";

const DEFAULT_HEIGHT = 320;
const HEADER_HEIGHT = 32;
const FRAME_PATH = "/__solomon/widget-frame";
const heights = new Map<string, number>();
// Pages sized from their viewport have no height of their own: they fill the visible chat.
const fluidPages = new Set<string>();

function covers(endpoint: string, address: string): boolean {
  const path = (URL.canParse(address) ? new URL(address).href : address).split(/[?#]/)[0];
  return endpoint.endsWith("/*") ? path.startsWith(endpoint.slice(0, -1)) : path === endpoint;
}

export function PageWidget({ widget }: { widget: Widget }) {
  const scope = useContext(WidgetScopeContext);
  const visibleHeight = useContext(DiagramUnitContext) - HEADER_HEIGHT;
  const url = widget.items[0]?.url ?? "";
  const sectionRef = useRef<HTMLElement>(null);
  const frameRef = useRef<HTMLIFrameElement>(null);
  const loadsRef = useRef(0);
  const replyRef = useRef("");
  const deniedRef = useRef<string[]>([]);
  const networkRef = useRef<AbortController>(null);
  const [key] = useState(widgetKey);
  const [source, setSource] = useState<string>();
  const [failed, setFailed] = useState<string>();
  const [height, setHeight] = useState(() => heights.get(url) ?? DEFAULT_HEIGHT);
  const [isFluid, setIsFluid] = useState(() => fluidPages.has(url));
  const [isOverflowing, setIsOverflowing] = useState(false);
  const [isExpanded, setIsExpanded] = useState(false);
  const wasExpandedRef = useRef(false);

  useEffect(() => {
    let cancelled = false;
    loadWidgetPage(url).then(
      page => {
        if (cancelled) return;
        const styles = getComputedStyle(document.documentElement);
        setSource(widgetDocument(page, name => styles.getPropertyValue(name), key));
      },
      (error: unknown) => { if (!cancelled) setFailed(error instanceof Error ? error.message : String(error)); },
    );
    return () => { cancelled = true; };
  }, [key, url]);

  useEffect(() => {
    const controller = new AbortController();
    networkRef.current = controller;
    return () => controller.abort();
  }, [url]);

  useEffect(() => {
    async function load(address: string): Promise<WidgetFetchResult> {
      const signal = networkRef.current?.signal;
      if (!signal) return { error: "The widget was closed" };
      if (deniedRef.current.some(endpoint => covers(endpoint, address))) return { error: "The user denied this address" };
      const result = await fetchForWidget(url, address, signal);
      if ("error" in result && result.denied) deniedRef.current.push(result.denied);
      return result;
    }
    const answer = (target: Window | null, id: number, result: WidgetFetchResult) =>
      target?.postMessage({ solomonWidget: "fetched", id, ...result }, "*", "body" in result ? [result.body] : []);
    const receive = (event: MessageEvent) => {
      if (!frameRef.current || event.source !== frameRef.current.contentWindow) return;
      const message = pageMessage(event.data, key);
      if (!message) return;
      if (message.type === "height") {
        heights.set(url, message.value);
        setHeight(message.value);
        return;
      }
      if (message.type === "overflow") {
        setIsOverflowing(message.value);
        return;
      }
      if (message.type === "fluid") {
        fluidPages.add(url);
        setIsFluid(true);
        return;
      }
      if (message.type === "escape") {
        setIsExpanded(false);
        return;
      }
      if (message.type === "fetch") {
        const target = frameRef.current.contentWindow;
        load(message.url).then(
          result => answer(target, message.id, result),
          (error: unknown) => answer(target, message.id, { error: error instanceof Error ? error.message : String(error) }),
        );
        return;
      }
      if (navigator.userActivation?.isActive === false) return;
      if (message.type === "open") {
        if (window.runtime?.BrowserOpenURL) window.runtime.BrowserOpenURL(message.value);
        else window.open(message.value, "_blank", "noopener,noreferrer");
        return;
      }
      scope?.reply?.(message.value, replyRef.current);
      replyRef.current = message.value;
      setIsExpanded(false);
    };
    window.addEventListener("message", receive);
    return () => window.removeEventListener("message", receive);
  }, [key, scope, url]);

  useEffect(() => {
    if (isExpanded === wasExpandedRef.current) return;
    wasExpandedRef.current = isExpanded;
    frameRef.current?.contentWindow?.postMessage({ solomonExpanded: isExpanded }, "*");
  }, [isExpanded]);

  useLayoutEffect(() => {
    if (!isExpanded) return;
    sectionRef.current?.showPopover?.();
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      event.stopPropagation();
      setIsExpanded(false);
    };
    document.addEventListener("keydown", closeOnEscape, true);
    return () => document.removeEventListener("keydown", closeOnEscape, true);
  }, [isExpanded]);

  function handleLoad() {
    loadsRef.current += 1;
    // The first load is the empty frame, the second is the page written in it.
    if (loadsRef.current === 1) frameRef.current?.contentWindow?.postMessage(source, "*");
    if (loadsRef.current > 2) setFailed(`Widget ${widget.id} was closed because it tried to open another page.`);
  }

  if (failed) return <WidgetNotice text={failed} />;
  const isPartlyHidden = isExpanded || isFluid ? isOverflowing : height > visibleHeight;
  const label = isExpanded ? "Collapse widget" : "Expand widget";
  return (
    <section aria-label={widget.title ?? `Widget ${widget.id}`} className={`chat-widget is-html${isExpanded ? " is-expanded" : ""}`} popover={isExpanded ? "manual" : undefined} ref={sectionRef}>
      <header className="chat-widget-header">
        <svg aria-hidden="true" viewBox="0 0 24 24"><rect height="18" rx="2" width="20" x="2" y="3" /><path d="M2 8h20M6 5.5h.01M9 5.5h.01" /></svg>
        <b title={widget.intent}>{widget.title ?? "Interactive page"}</b>
        {widget.createdAt ? <span className="chat-widget-detail">{formatCreated(widget.createdAt)}</span> : null}
        {widget.network.length ? <span className="chat-widget-detail" title={widget.network.map(endpoint => `${endpoint.url}: ${endpoint.intent}`).join("\n")}>Live data</span> : null}
        {isPartlyHidden ? <small className="chat-widget-partial" role="note">Taller than the screen: scroll to see the rest</small> : null}
        <button aria-label={label} aria-pressed={isExpanded} className="chat-widget-expand" onClick={() => setIsExpanded(current => !current)} title={label} type="button">
          <svg aria-hidden="true" viewBox="0 0 24 24"><path d={isExpanded ? "M4 14h6v6M20 10h-6V4M14 10l7-7M10 14l-7 7" : "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"} /></svg>
        </button>
      </header>
      <div className="chat-widget-page" style={isExpanded ? undefined : { height: isFluid ? visibleHeight : height }}>
        {source === undefined ? null : <iframe onLoad={handleLoad} ref={frameRef} sandbox="allow-scripts allow-forms" src={FRAME_PATH} title={widget.title ?? `Widget ${widget.id}`} />}
      </div>
    </section>
  );
}
