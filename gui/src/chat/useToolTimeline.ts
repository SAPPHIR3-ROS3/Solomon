import { useLayoutEffect, useRef } from "react";

export function useToolTimeline() {
  const ref = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const current = ref.current;
    if (!current) return;
    const timeline: HTMLDivElement = current;

    let frame = 0;
    const sizing = new ResizeObserver(() => schedule());

    function measure() {
      if (timeline.classList.contains("is-tool-activity-collapsed")) return;
      const dot = timeline.querySelector<HTMLElement>(".chat-tool-status-dot, .chat-subagent-status-dot");
      const previous = timeline.querySelector("[data-timeline-first]");
      const card = dot?.closest<HTMLElement>(".chat-tool-card, .chat-subagent-card");
      if (previous !== card) {
        previous?.removeAttribute("data-timeline-first");
        card?.setAttribute("data-timeline-first", "");
      }
      if (!dot || !card) return;
      const bounds = dot.getBoundingClientRect();
      const center = bounds.top + bounds.height / 2;
      timeline.style.setProperty("--chat-timeline-start", `${center - timeline.getBoundingClientRect().top}px`);
      card.style.setProperty("--chat-timeline-card-start", `${center - card.getBoundingClientRect().top}px`);
    }

    function schedule() {
      if (frame) return;
      frame = requestAnimationFrame(() => {
        frame = 0;
        measure();
      });
    }

    function watchSegments() {
      sizing.disconnect();
      sizing.observe(timeline);
      timeline.querySelectorAll(".chat-assistant-segment, .chat-reasoning").forEach(element => sizing.observe(element));
    }

    watchSegments();
    measure();
    const changes = new MutationObserver(() => {
      watchSegments();
      schedule();
    });
    changes.observe(timeline, { childList: true, subtree: true });
    return () => {
      cancelAnimationFrame(frame);
      sizing.disconnect();
      changes.disconnect();
    };
  }, []);

  return ref;
}
