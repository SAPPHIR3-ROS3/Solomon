type SidePanelToggleProps = {
  attention?: string;
  isOpen: boolean;
  onToggle: () => void;
};

export function SidePanelToggle({ attention, isOpen, onToggle }: SidePanelToggleProps) {
  const label = isOpen ? "Collapse side panel" : "Expand side panel";

  return (
    <button
      aria-controls="side-panel"
      aria-expanded={isOpen}
      aria-label={label}
      className={`side-panel-toggle${isOpen ? " is-active" : ""}${attention ? " needs-attention" : ""}`}
      onClick={onToggle}
      title={attention ? `${label}: ${attention}` : label}
      type="button"
    >
      <svg aria-hidden="true" viewBox="0 0 24 24">
        <rect height="18" rx="2" width="18" x="3" y="3" />
        <path d="M9 3v18" />
      </svg>
    </button>
  );
}
