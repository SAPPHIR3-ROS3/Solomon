import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type RefObject, type WheelEvent } from "react";
import type { ChatMessage } from "../chatTypes";
import { clampOffset, offsetShowing, promptIndexes, turnAt, turnPreview, visibleTurns, type TurnRange } from "./turns";
import "./minimap.css";

const TICK_GAP_PX = 8;
const MIN_TICK_GAP_PX = 5;
const WHEEL_NOTCH_PX = 100;
let measuredRail = 0;

type MinimapProps = {
  messages: ChatMessage[];
  messagesRef: RefObject<HTMLDivElement | null>;
  onSelect: (messageIndex: number) => void;
  onWheel: (event: WheelEvent<HTMLElement>) => void;
  shellRef: RefObject<HTMLDivElement | null>;
  rendered: string;
};

export function promptElement(container: HTMLElement | null, messageID: string): HTMLElement | null {
  return container?.querySelector<HTMLElement>(`:scope > .chat-turn.is-user:has(> .chat-message > [data-message-id="${CSS.escape(messageID)}"])`) ?? null;
}

export function Minimap({ messages, messagesRef, onSelect, onWheel, rendered, shellRef }: MinimapProps) {
  const prompts = useMemo(() => promptIndexes(messages), [messages]);
  const count = prompts.length;
  const [hovered, setHovered] = useState<number | null>(null);
  const [heldOffset, setHeldOffset] = useState<number | null>(null);
  const [visible, setVisible] = useState<TurnRange | null>(null);
  const [available, setAvailable] = useState(measuredRail);
  const railRef = useRef<HTMLElement>(null);
  const measureRef = useRef(() => {});
  const enabled = count > 1;

  measureRef.current = () => {
    const shell = shellRef.current;
    const container = messagesRef.current;
    if (!shell || !container) return;
    const elements = new Map<string, HTMLElement>();
    for (const element of container.querySelectorAll<HTMLElement>(":scope > .chat-turn.is-user > .chat-message > [data-message-id]")) {
      elements.set(element.dataset.messageId!, element);
    }
    const bounds = shell.getBoundingClientRect();
    const bottom = bounds.bottom - (Number.parseFloat(getComputedStyle(shell).scrollPaddingBottom) || 0);
    const next = visibleTurns(prompts.map((index) => elements.get(messages[index].id)?.getBoundingClientRect().top), bounds.top, bottom);
    setVisible((current) => current?.first === next?.first && current?.last === next?.last ? current : next);
  };

  useEffect(() => {
    const shell = shellRef.current;
    const container = messagesRef.current;
    if (!enabled || !shell || !container) return;
    let frame = 0;
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(() => { frame = 0; measureRef.current(); });
    };
    schedule();
    shell.addEventListener("scroll", schedule, { passive: true });
    const observer = new ResizeObserver(schedule);
    observer.observe(container);
    observer.observe(shell);
    return () => {
      cancelAnimationFrame(frame);
      shell.removeEventListener("scroll", schedule);
      observer.disconnect();
    };
  }, [count, enabled, messagesRef, rendered, shellRef]);

  useLayoutEffect(() => {
    const rail = railRef.current;
    if (!enabled || !rail) return;
    const read = () => setAvailable(measuredRail = rail.clientHeight);
    read();
    const observer = new ResizeObserver(read);
    observer.observe(rail);
    return () => observer.disconnect();
  }, [enabled]);

  if (!enabled) return null;

  const height = Math.min((count - 1) * TICK_GAP_PX, available);
  const ticks = Math.min(count, Math.max(2, Math.floor(height / MIN_TICK_GAP_PX) + 1));
  const overflowing = ticks < count;
  const center = visible ? (visible.first + visible.last) / 2 : count - 1;
  const position = clampOffset(heldOffset ?? center - ticks / 2, count, ticks);
  const offset = Math.round(position);
  const selected = hovered !== null && hovered < count ? hovered : null;
  const preview = selected === null ? null : turnPreview(messages, prompts[selected]);
  const origin = selected ?? visible?.last ?? count - 1;
  const tickTop = (turn: number) => TICK_GAP_PX + height * (turn - offset) / (ticks - 1);

  const above = selected === null ? 0 : (available - height) / 2 - TICK_GAP_PX + tickTop(selected);

  function pointed(event: MouseEvent<HTMLElement>, from = offset) {
    const bounds = event.currentTarget.getBoundingClientRect();
    return from + turnAt(event.clientY - bounds.top - TICK_GAP_PX, bounds.height - TICK_GAP_PX * 2, ticks);
  }

  function point(event: MouseEvent<HTMLElement>) {
    setHeldOffset(position);
    setHovered(pointed(event));
  }

  function release() {
    setHeldOffset(null);
    setHovered(null);
  }

  function select(event: MouseEvent<HTMLElement>) {
    onSelect(prompts[event.detail === 0 ? origin : pointed(event)]);
    if (event.detail !== 0) setHovered(null);
  }

  function wheel(event: WheelEvent<HTMLElement>) {
    if (!overflowing) {
      onWheel(event);
      return;
    }
    const next = clampOffset(position + event.deltaY / WHEEL_NOTCH_PX * ticks / 2, count, ticks);
    setHeldOffset(next);
    setHovered(pointed(event, Math.round(next)));
  }

  function navigate(event: KeyboardEvent<HTMLElement>) {
    if (event.key === "Escape" && selected !== null) {
      event.stopPropagation();
      release();
      return;
    }
    const target = { ArrowDown: origin + 1, ArrowUp: origin - 1, End: count - 1, Home: 0, PageDown: origin + ticks, PageUp: origin - ticks }[event.key];
    if (target === undefined) return;
    event.preventDefault();
    const next = Math.min(count - 1, Math.max(0, target));
    setHeldOffset(offsetShowing(next, offset, count, ticks));
    setHovered(next);
  }

  return (
    <nav aria-label="Prompts" className="chat-minimap" ref={railRef}>
      <button
        aria-label={`Jump to message: ${turnPreview(messages, prompts[origin]).prompt}`}
        className="chat-minimap-rail"
        onBlur={release}
        onClick={select}
        onFocus={() => setHovered((current) => current ?? origin)}
        onKeyDown={navigate}
        onMouseDown={(event) => event.preventDefault()}
        onMouseLeave={release}
        onMouseMove={point}
        onWheel={wheel}
        style={{ height: height + TICK_GAP_PX * 2 }}
        type="button"
      >
        <span aria-hidden="true" className="chat-minimap-ticks" data-above={offset > 0 || undefined} data-below={offset + ticks < count || undefined}>
          {Array.from({ length: ticks }, (_, tick) => {
            const turn = offset + tick;
            return (
              <span
                className="chat-minimap-tick"
                data-distance={selected === null ? undefined : Math.min(3, Math.abs(turn - selected))}
                data-visible={visible !== null && turn >= visible.first && turn <= visible.last || undefined}
                key={tick}
                style={{ top: tickTop(turn) }}
              />
            );
          })}
        </span>
        {preview && selected !== null ? (
          <span className="chat-minimap-preview" style={{ top: tickTop(selected), transform: `translateY(max(${-above}px, min(-50%, ${available - above}px - 100%)))` }}>
            <span className="chat-minimap-prompt">{preview.prompt}</span>
            {preview.reply ? <span className="chat-minimap-reply">{preview.reply}</span> : null}
          </span>
        ) : null}
      </button>
    </nav>
  );
}
