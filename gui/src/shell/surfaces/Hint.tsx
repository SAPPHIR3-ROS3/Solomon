import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { initialClient } from "../../platform";

type HintTarget = { kind: "tooltip" | "invalid"; text: string; anchor: Element; x?: number };
type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

const TOOLTIP_DELAY_MS = 450;
const EDGE = 8;
const GAP = 6;

function watchTooltips(show: (hint: HintTarget | null) => void) {
  let suppressed: { element: Element; title: string }[] = [];
  let timer = 0;
  const hide = () => { window.clearTimeout(timer); show(null); };
  const restore = () => {
    hide();
    for (const { element, title } of suppressed) if (element.getAttribute("title") === "") element.setAttribute("title", title);
    suppressed = [];
  };
  const over = (event: PointerEvent) => {
    if (event.pointerType === "touch") return;
    const owner = event.target instanceof Element ? event.target.closest("[title]") : null;
    if (owner && suppressed[0]?.element === owner) return;
    restore();
    if (!owner || owner instanceof HTMLIFrameElement) return;
    const text = owner.getAttribute("title") ?? "";
    for (let element: Element | null = owner; element; element = element.parentElement?.closest("[title]") ?? null) {
      suppressed.push({ element, title: element.getAttribute("title") ?? "" });
      element.setAttribute("title", "");
    }
    if (!text.trim()) return;
    timer = window.setTimeout(() => { if (owner.isConnected) show({ kind: "tooltip", text, anchor: owner, x: event.clientX }); }, TOOLTIP_DELAY_MS);
  };
  document.addEventListener("pointerover", over);
  document.addEventListener("pointerdown", hide, true);
  document.addEventListener("keydown", hide, true);
  document.addEventListener("scroll", hide, true);
  document.documentElement.addEventListener("pointerleave", restore);
  return () => {
    restore();
    document.removeEventListener("pointerover", over);
    document.removeEventListener("pointerdown", hide, true);
    document.removeEventListener("keydown", hide, true);
    document.removeEventListener("scroll", hide, true);
    document.documentElement.removeEventListener("pointerleave", restore);
  };
}

function watchValidation(show: (hint: HintTarget | null) => void) {
  let reported = false;
  const invalid = (event: Event) => {
    event.preventDefault();
    if (reported) return;
    reported = true;
    window.setTimeout(() => { reported = false; }, 0);
    const field = event.target as Field;
    field.focus();
    show({ kind: "invalid", text: field.validationMessage, anchor: field });
  };
  const hide = () => show(null);
  document.addEventListener("invalid", invalid, true);
  document.addEventListener("input", hide, true);
  document.addEventListener("focusout", hide, true);
  return () => {
    document.removeEventListener("invalid", invalid, true);
    document.removeEventListener("input", hide, true);
    document.removeEventListener("focusout", hide, true);
  };
}

export function HintHost() {
  const [tooltip, setTooltip] = useState<HintTarget | null>(null);
  const [invalid, setInvalid] = useState<HintTarget | null>(null);
  useEffect(() => initialClient().surface === "desktop" ? watchTooltips(setTooltip) : undefined, []);
  useEffect(() => watchValidation(setInvalid), []);
  const hint = invalid ?? tooltip;
  return hint ? createPortal(<Hint hint={hint} />, document.body) : null;
}

function Hint({ hint }: { hint: HintTarget }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    element.showPopover?.();
    const anchor = hint.anchor.getBoundingClientRect();
    const bounds = element.getBoundingClientRect();
    const center = hint.x ?? anchor.left + bounds.width / 2;
    const below = anchor.bottom + GAP;
    const top = below + bounds.height + EDGE <= window.innerHeight ? below : anchor.top - bounds.height - GAP;
    element.style.left = `${Math.max(EDGE, Math.min(center - bounds.width / 2, window.innerWidth - bounds.width - EDGE))}px`;
    element.style.top = `${Math.max(EDGE, top)}px`;
  }, [hint]);
  return <div className={`surface-hint is-${hint.kind}`} popover="manual" ref={ref} role={hint.kind === "invalid" ? "alert" : "tooltip"}>{hint.text}</div>;
}
