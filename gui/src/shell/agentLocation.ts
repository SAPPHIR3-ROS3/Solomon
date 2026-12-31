export type AgentPage = "/agents" | "/agents/customization" | "/memory";

export function agentPagePath() {
  return window.location.pathname.replace(/\/+$/, "") || "/";
}

export function setAgentPage(path: AgentPage | "/") {
  const current = agentPagePath();
  if (current === path || (path === "/" && !isAgentPage(current))) return;
  window.history.pushState(null, "", path);
  window.dispatchEvent(new Event("solomon-settings-location"));
}

export function isAgentPage(path: string): path is AgentPage {
  return path === "/agents" || path === "/agents/customization" || path === "/memory";
}
