import type { AgentPage } from "../agentLocation";
import { ActiveAgentsIcon, SearchIcon, CustomizationIcon, MemoryIcon } from "./elements";

type Props = { isSearchOpen: boolean; onToggleSearch: () => void; agentPage: AgentPage | null; onToggleAgentPage: (page: AgentPage) => void };

export function Actions({ agentPage, onToggleAgentPage, isSearchOpen, onToggleSearch }: Props) {
  return (
      <div className="side-panel-actions">
        <button
          aria-pressed={agentPage === "/agents"}
          className={`side-panel-action${agentPage === "/agents" ? " is-active" : ""}`}
          onClick={() => onToggleAgentPage("/agents")}
          type="button"
        >
          <span aria-hidden="true" className="side-panel-action-icon">
            <ActiveAgentsIcon />
          </span>
          <span className="side-panel-action-label">Active agents</span>
        </button>
        <button aria-expanded={isSearchOpen} className={`side-panel-action${isSearchOpen ? " is-active" : ""}`} onClick={onToggleSearch} type="button">
          <span aria-hidden="true" className="side-panel-action-icon">
            <SearchIcon />
          </span>
          <span className="side-panel-action-label">Search</span>
        </button>
        <button
          aria-pressed={agentPage === "/agents/customization"}
          className={`side-panel-action${agentPage === "/agents/customization" ? " is-active" : ""}`}
          onClick={() => onToggleAgentPage("/agents/customization")}
          type="button"
        >
          <span aria-hidden="true" className="side-panel-action-icon">
            <CustomizationIcon />
          </span>
          <span className="side-panel-action-label">Agents Customization</span>
        </button>
        <button
          aria-pressed={agentPage === "/memory"}
          className={`side-panel-action${agentPage === "/memory" ? " is-active" : ""}`}
          onClick={() => onToggleAgentPage("/memory")}
          type="button"
        >
          <span aria-hidden="true" className="side-panel-action-icon">
            <MemoryIcon />
          </span>
          <span className="side-panel-action-label">Memory</span>
        </button>
      </div>
  );
}
