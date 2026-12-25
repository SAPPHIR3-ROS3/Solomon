import { createContext, useContext, useState, type ToggleEvent } from "react";

export const ToolsOpened = createContext(false);

// Leaves the body of a closed <details> out of the page until someone opens it.
// The click renders it in the same frame; onToggle covers every other way to open.
export function useOpenedOnce() {
  const [opened, setOpened] = useState(useContext(ToolsOpened));
  return {
    opened,
    details: { onToggle: (event: ToggleEvent<HTMLDetailsElement>) => { if (event.currentTarget.open) setOpened(true); } },
    summary: { onClick: () => setOpened(true) },
  };
}
