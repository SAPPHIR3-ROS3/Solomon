import { SidePanelToggle } from "./SidePanelToggle";
import type { AppUpdate } from "./useAppUpdate";
import { usePanelAttention } from "./usePanelAttention";

type ChatPanelToggleProps = {
  appUpdate: AppUpdate;
  focusedChatID: string | null;
  isOpen: boolean;
  onToggle: () => void;
};

export function ChatPanelToggle({ isOpen, ...props }: ChatPanelToggleProps) {
  return isOpen ? <SidePanelToggle isOpen onToggle={props.onToggle} /> : <ClosedChatPanelToggle {...props} />;
}

function ClosedChatPanelToggle({ appUpdate, focusedChatID, onToggle }: Omit<ChatPanelToggleProps, "isOpen">) {
  return <SidePanelToggle attention={usePanelAttention(appUpdate, focusedChatID)} isOpen={false} onToggle={onToggle} />;
}
