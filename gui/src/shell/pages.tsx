import { Suspense, use, type ComponentType } from "react";
import { getRememberedActiveChat } from "../chat/chatStore";
import { agentPagePath } from "./agentLocation";
import { isSettingsPath } from "../settings/location";

const PRELOAD_DELAY_MS = 400;

function page<Props extends object>(load: () => Promise<ComponentType<Props>>) {
  let loading: Promise<ComponentType<Props>> | undefined;
  const preload = () => {
    if (loading) return loading;
    const request = load();
    request.then(
      (component) => Object.assign(request, { status: "fulfilled", value: component }),
      () => window.setTimeout(() => { loading = undefined; }),
    );
    return loading = request;
  };
  function Content(props: Props) {
    const Component = use(preload());
    return <Component {...props} />;
  }
  function Page(props: Props) {
    return <Suspense fallback={null}><Content {...props} /></Suspense>;
  }
  return Object.assign(Page, { preload });
}

export const SidePanel = page(() => import("./SidePanel").then((module) => module.SidePanel));
export const RightSidePanel = page(() => import("./RightSidePanel").then((module) => module.RightSidePanel));
export const TerminalPanel = page(() => import("../terminal-panel/TerminalPanel").then((module) => module.TerminalPanel));
export const EditorPage = page(() => import("../editor/EditorPage").then((module) => module.EditorPage));
export const SettingsPage = page(() => import("../settings/SettingsPage").then((module) => module.SettingsPage));
export const CustomizationPage = page(() => import("../customization/CustomizationPage").then((module) => module.CustomizationPage));
export const MemoryPage = page(() => import("../memory/MemoryPage").then((module) => module.MemoryPage));
export const ResearchReportView = page(() => import("../research/ResearchReportView").then((module) => module.ResearchReportView));
export const ChatView = page(() => import("../chat/ChatView").then((module) => module.ChatView));

export function preloadPages() {
  if (isSettingsPath()) void SettingsPage.preload();
  else if (agentPagePath() === "/" && getRememberedActiveChat()) void ChatView.preload();
  window.requestAnimationFrame(() => window.setTimeout(() => void SidePanel.preload()));
  const waiting = [ChatView, RightSidePanel, EditorPage, CustomizationPage, MemoryPage, SettingsPage, TerminalPanel, ResearchReportView];
  const next = () => {
    const upcoming = waiting.shift();
    if (upcoming) void upcoming.preload().catch(() => {}).finally(() => window.setTimeout(next));
  };
  window.setTimeout(next, PRELOAD_DELAY_MS);
}
