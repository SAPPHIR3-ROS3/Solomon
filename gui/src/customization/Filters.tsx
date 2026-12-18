import { type CSSProperties, useEffect, useRef, useState } from "react";

const filters = ["System Prompts", "Rules", "Global AGENTS.md", "MCPs", "Skills", "Subagents"] as const;
export type CustomizationFilter = (typeof filters)[number];
const FILTERS_FADE_DISTANCE = 12;

export function useScrollFades(deps: unknown[]) {
  const ref = useRef<HTMLDivElement | null>(null);
  const [leftFade, setLeftFade] = useState(0);
  const [rightFade, setRightFade] = useState(0);
  useEffect(() => {
    const scrollport = ref.current;
    if (!scrollport) return;
    const updateFades = () => {
      const scrollableWidth = scrollport.scrollWidth - scrollport.clientWidth;
      setLeftFade(Math.min(1, scrollport.scrollLeft / FILTERS_FADE_DISTANCE));
      setRightFade(Math.min(1, Math.max(0, scrollableWidth - scrollport.scrollLeft) / FILTERS_FADE_DISTANCE));
    };
    const scrollFilters = (event: WheelEvent) => {
      if (event.ctrlKey || event.deltaX !== 0 || event.deltaY === 0) return;
      const maximum = scrollport.scrollWidth - scrollport.clientWidth;
      const unit = event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16
        : event.deltaMode === WheelEvent.DOM_DELTA_PAGE ? scrollport.clientWidth : 1;
      const next = Math.max(0, Math.min(maximum, scrollport.scrollLeft + event.deltaY * unit));
      if (next === scrollport.scrollLeft) return;
      event.preventDefault();
      scrollport.scrollLeft = next;
    };
    const resizeObserver = new ResizeObserver(updateFades);
    resizeObserver.observe(scrollport);
    if (scrollport.firstElementChild) resizeObserver.observe(scrollport.firstElementChild);
    scrollport.addEventListener("scroll", updateFades, { passive: true });
    scrollport.addEventListener("wheel", scrollFilters, { passive: false });
    updateFades();
    return () => {
      resizeObserver.disconnect();
      scrollport.removeEventListener("scroll", updateFades);
      scrollport.removeEventListener("wheel", scrollFilters);
    };
  }, deps);

  return { ref, style: { "--customization-filters-left-fade": leftFade, "--customization-filters-right-fade": rightFade } as CSSProperties };
}

export function Filters({ activeFilter, disabled, onChange }: { activeFilter: CustomizationFilter; disabled: boolean; onChange: (filter: CustomizationFilter) => void }) {
  const fades = useScrollFades([]);

  return (
<div
          className="customization-filters-shell"
          style={fades.style}
        >
          <div className="customization-filters-scrollport" ref={fades.ref}>
            <nav aria-label="Agents Customization sections" className="customization-filters" role="tablist">
              {filters.map((filter) => (
                <button
                  disabled={disabled}
                  aria-selected={activeFilter === filter}
                  className={`customization-filter${activeFilter === filter ? " is-active" : ""}`}
                  key={filter}
                  onClick={(event) => {
                    onChange(filter);
                    event.currentTarget.scrollIntoView({ behavior: "smooth", block: "nearest", inline: "nearest" });
                  }}
                  role="tab"
                  type="button"
                >
                  {filter}
                </button>
              ))}
            </nav>
          </div>
        </div>
  );
}
