import { useCallback, useSyncExternalStore } from "react";
import { agentPagePath, isAgentPage, setAgentPage } from "./agentLocation";
import { subscribeSettingsLocation } from "../settings/location";

export function useAgentPages() {
  const pathname = useSyncExternalStore(subscribeSettingsLocation, agentPagePath);
  const closeAgentPage = useCallback(() => setAgentPage("/"), []);
  return { agentPage: isAgentPage(pathname) ? pathname : null, closeAgentPage };
}
