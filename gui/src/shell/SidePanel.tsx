import { useChatPins, usePinDrag, visibleProjectChats } from "./sidebar/Pins";
import { chatFolderOverrides, saveFolderState } from "../projects/folders";
import { CHAT_ACTIVITY_POLL_MS } from "./usePanelAttention";
import { awaitingInputMarkers, type AwaitingInput } from "./sidebar/awaitingInput";
import { ChatRow } from "./sidebar/ChatRow";
import { CompletedChats } from "./sidebar/CompletedChats";
import { splitCompletedChats } from "./sidebar/completed";
import { useChatCompletion } from "./sidebar/useChatCompletion";
import { ProjectMenu } from "./sidebar/ProjectMenu";
import { RemovalDialog } from "./sidebar/RemovalDialog";
import { useProjectScroll } from "./sidebar/useProjectScroll";
import { Search } from "./sidebar/Search";
import { Actions } from "./sidebar/Actions";
import { formatRelativeTime, FolderIcon, PlusIcon, ProjectTerminalIcon } from "./sidebar/elements";
export { ChatListButton } from "./sidebar/elements";
import type { OpenChatContextMenu } from "./useChatContextMenu";
import { clampMenuPoint, usePointMenuDismiss } from "./menus";
import { promptDialog } from "./surfaces/store";
import { type CSSProperties, type KeyboardEvent, type MouseEvent, useEffect, useMemo, useState } from "react";
import { cacheUserName, fetchProjectRemovalInfo, fetchProjectSidebarData, getCachedProjectSidebarData, getCachedUserName, PROJECTS_CHANGED_EVENT, type Project, type ProjectChatSummary, type ProjectRemovalInfo, removeProjectFromDisk, removeProjectFromSidebar, type ProjectSidebarData } from "../projects/projects";
import { applyProjectChatActivity, PROJECT_CHAT_ACTIVITY_EVENT } from "../projects/chatActivity";
import { useGUIChatPreferencesState } from "../settings/chatPreferences";
import type { TemporaryWorkspace } from "../projects/temporaryWorkspace";
import { SidePanelResizeHandle } from "./SidePanelResizeHandle";
import { fetchChatActivity } from "./ActiveAgentsPage";
import type { AppUpdate } from "./useAppUpdate";
import { ShowMoreChats } from "./ShowMoreChats";
import { User } from "./sidebar/User";

const PROJECT_CONTEXT_MENU_HEIGHT = 158;
const PROJECT_CONTEXT_MENU_WIDTH = 200;
const LIST_CHAT_LIMIT = 5;

type ProjectContextMenu = { project: Project; x: number; y: number };

type ProjectRemovalDialog = { project: Project; removeData: boolean };

type SidePanelProps = {
  appUpdate: AppUpdate;
  armedTerminalProjectIds: string[];
  bottomInset: number;
  focusedChatID: string | null;
  isActiveAgentsOpen: boolean;
  isCustomizationOpen: boolean;
  onNewProjectChat: (project: Project) => void;
  onOpenNewProject: () => void;
  onOpenTemporaryWorkspace: () => void;
  onOpenProjectChat: (project: Project, chatID: string) => void;
  onPrepareProjectChat?: (project: Project, chatID: string) => void;
  onOpenProjectTerminal: (project: Project) => void;
  onDeleteChat: (projectID: string, chatID: string, title: string) => void;
  onOpenChatContextMenu: OpenChatContextMenu;
  onOpenSettings: () => void;
  onToggleActiveAgents: () => void;
  onToggleCustomization: () => void;
  onWidthChange: (width: number) => void;
  runningTerminalProjectIds: string[];
  streamingChatIDs?: ReadonlySet<string>;
  unreadCompletedChatIDs?: ReadonlySet<string>;
  temporaryWorkspace: TemporaryWorkspace | null;
  width: number;
};

export function SidePanel({
  appUpdate,
  armedTerminalProjectIds,
  bottomInset,
  focusedChatID,
  isActiveAgentsOpen,
  isCustomizationOpen,
  onNewProjectChat,
  onOpenNewProject,
  onOpenTemporaryWorkspace,
  onOpenProjectChat,
  onPrepareProjectChat,
  onOpenProjectTerminal,
  onDeleteChat,
  onOpenChatContextMenu,
  onOpenSettings,
  onToggleActiveAgents,
  onToggleCustomization,
  onWidthChange,
  runningTerminalProjectIds,
  streamingChatIDs,
  unreadCompletedChatIDs,
  temporaryWorkspace,
  width,
}: SidePanelProps) {
  const [isSearchOpen, setIsSearchOpen] = useState(false);
  const [projects, setProjects] = useState<Project[]>(() => applyProjectChatActivity(getCachedProjectSidebarData()?.projects ?? []));
  const pins = useChatPins((id, pinnedChats) => setProjects((items) => items.map((item) => item.id === id ? { ...item, pinnedChats } : item)));
  const pinDrag = usePinDrag(pins.change);
  const [activeAgentChatIDs, setActiveAgentChatIDs] = useState<ReadonlySet<string>>(() => new Set());
  const [awaitingInput, setAwaitingInput] = useState<AwaitingInput[]>([]);
  const [subagentProviders, setSubagentProviders] = useState<ReadonlyMap<string, string[]>>(() => new Map());
  const [version, setVersion] = useState(() => getCachedProjectSidebarData()?.sidebarVersion ?? "v2");
  const [visibleChatCounts, setVisibleChatCounts] = useState<ReadonlyMap<string, number>>(() => new Map());
  const preferredVersion = useGUIChatPreferencesState().advanced.sidebar_version;
  const completion = useChatCompletion(applySidebar);
  const [projectContextMenu, setProjectContextMenu] = useState<ProjectContextMenu | null>(null);
  const [projectRemovalDialog, setProjectRemovalDialog] = useState<ProjectRemovalDialog | null>(null);
  const [projectRemovalError, setProjectRemovalError] = useState("");
  const [projectRemovalInfo, setProjectRemovalInfo] = useState<ProjectRemovalInfo | null>(null);
  const [isRemovingProject, setIsRemovingProject] = useState(false);
  const [isTemporaryWorkspaceOpen, setIsTemporaryWorkspaceOpen] = useState(true);
  const openProjectIds = useMemo(() => new Set(projects.filter((project) => !(chatFolderOverrides.get(project.id) ?? project.chatsCollapsed)).map((project) => project.id)), [projects]);
  const { projectsListRef, projectScrollThumb, projectScrollShadowOpacity, projectBottomScrollShadowOpacity, startProjectScrollThumbDrag } = useProjectScroll({ bottomInset, listLayout: `${version}:${[...visibleChatCounts.values()]}`, openProjectIds, projects, temporaryWorkspace });
  const [userName, setUserName] = useState(() => getCachedUserName() ?? "");

  useEffect(() => {
    let cancelled = false;
    let requestInFlight = false;
    const loadChatActivity = async () => {
      if (requestInFlight) return;
      requestInFlight = true;
      try {
        const next = await fetchChatActivity();
        if (cancelled) return;
        setActiveAgentChatIDs(next.activeChatIDs);
        setAwaitingInput(next.awaitingInput);
        setSubagentProviders(next.subagentProviders);
      } catch {
        // Preserve the last confirmed active state during a transient daemon outage.
      } finally {
        requestInFlight = false;
      }
    };
    void loadChatActivity();
    const timer = window.setInterval(() => void loadChatActivity(), CHAT_ACTIVITY_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  useEffect(() => {
    let currentController: AbortController | null = null;
    const loadProjects = () => {
      currentController?.abort();
      const requestController = new AbortController();
      currentController = requestController;
      void fetchProjectSidebarData(requestController.signal)
        .then((data) => {
          if (requestController.signal.aborted || currentController !== requestController) return;
          applySidebar(data);
          const nextUserName = data.userName.trim();
          cacheUserName(nextUserName);
          setUserName(nextUserName);
        })
        .catch(() => {
          if (!requestController.signal.aborted && currentController === requestController && !getCachedProjectSidebarData()) setProjects([]);
        });
    };
    loadProjects();
    const updateActivity = () => setProjects((current) => applyProjectChatActivity(current));
    window.addEventListener(PROJECT_CHAT_ACTIVITY_EVENT, updateActivity);
    window.addEventListener(PROJECTS_CHANGED_EVENT, loadProjects);
    return () => {
      currentController?.abort();
      window.removeEventListener(PROJECT_CHAT_ACTIVITY_EVENT, updateActivity);
      window.removeEventListener(PROJECTS_CHANGED_EVENT, loadProjects);
    };
  }, []);

  useEffect(() => {
    if (temporaryWorkspace) setIsTemporaryWorkspaceOpen(true);
  }, [temporaryWorkspace?.id]);

  useEffect(() => {
    if (preferredVersion && preferredVersion !== version) void completion.reload().catch(() => undefined);
  }, [preferredVersion]);

  usePointMenuDismiss(!!projectContextMenu, () => setProjectContextMenu(null));

  function applySidebar(data: ProjectSidebarData) {
    setProjects(applyProjectChatActivity(data.projects));
    setVersion(data.sidebarVersion);
  }

  function openProjectContextMenu(project: Project, x: number, y: number) {
    setProjectContextMenu({ project, ...clampMenuPoint(x, y, PROJECT_CONTEXT_MENU_WIDTH, PROJECT_CONTEXT_MENU_HEIGHT) });
  }

  function handleProjectContextMenu(event: MouseEvent<HTMLElement>, project: Project) {
    event.preventDefault();
    openProjectContextMenu(project, event.clientX, event.clientY);
  }

  function handleProjectContextMenuKey(event: KeyboardEvent<HTMLButtonElement>, project: Project) {
    if (event.key !== "ContextMenu" && !(event.shiftKey && event.key === "F10")) return;
    event.preventDefault();
    const rect = event.currentTarget.getBoundingClientRect();
    openProjectContextMenu(project, rect.left + 12, rect.bottom + 4);
  }

  function handleChatContextMenu(event: MouseEvent<HTMLButtonElement>, projectID: string, chatID: string, title: string) {
    event.preventDefault();
    event.stopPropagation();
    setProjectContextMenu(null);
    onOpenChatContextMenu(projectID, chatID, title, event.clientX, event.clientY);
  }

  function handleChatContextMenuKey(event: KeyboardEvent<HTMLButtonElement>, projectID: string, chatID: string, title: string) {
    if (event.key !== "ContextMenu" && !(event.shiftKey && event.key === "F10")) return;
    event.preventDefault();
    const rect = event.currentTarget.getBoundingClientRect();
    setProjectContextMenu(null);
    onOpenChatContextMenu(projectID, chatID, title, rect.left + 12, rect.bottom + 4);
  }

  async function renameProject(project: Project) {
    const name = (await promptDialog({ title: "Rename project", label: "Project name", value: project.name, confirmLabel: "Rename" }))?.trim();
    if (!name || name === project.name) return;
    setProjects((currentProjects) => currentProjects.map((currentProject) => (
      currentProject.id === project.id ? { ...currentProject, name } : currentProject
    )));
  }

  function removeProjectFromList(project: Project) {
    setProjects((currentProjects) => currentProjects.filter((currentProject) => currentProject.id !== project.id));
    chatFolderOverrides.delete(project.id);
  }

  function openProjectRemovalDialog(project: Project, removeData: boolean) {
    setProjectRemovalError("");
    setProjectRemovalInfo({ dataPath: "", dataSizeBytes: -1, projectPath: project.path, projectSizeBytes: -1 });
    setProjectRemovalDialog({ project, removeData });
    void fetchProjectRemovalInfo(project.id)
      .then(setProjectRemovalInfo)
      .catch(() => setProjectRemovalError("Could not read the project folder details."));
  }

  async function confirmProjectRemoval() {
    if (!projectRemovalDialog || !projectRemovalInfo || isRemovingProject) return;
    const { project, removeData } = projectRemovalDialog;
    setIsRemovingProject(true);
    setProjectRemovalError("");
    try {
      if (removeData) await removeProjectFromDisk(project.id);
      else await removeProjectFromSidebar(project.id);
      removeProjectFromList(project);
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
      setProjectRemovalDialog(null);
    } catch {
      setProjectRemovalError(`Could not remove “${project.name}”. Try again.`);
    } finally {
      setIsRemovingProject(false);
    }
  }

  const isInbox = version === "v2";
  const isWorking = (chatID: string) => Boolean(streamingChatIDs?.has(chatID) || activeAgentChatIDs.has(chatID));
  const chats = splitCompletedChats(projects, completion.pending, (chatID) => isWorking(chatID) || awaitingInput.some((entry) => entry.chatID === chatID));

  function chatButton(project: Project, chat: ProjectChatSummary) {
    return {
      chatID: chat.id,
      projectID: project.id,
      isFocused: focusedChatID === chat.id,
      dateTime: chat.lastMessageAt,
      isWorking: isWorking(chat.id),
      isUnreadCompleted: unreadCompletedChatIDs?.has(chat.id),
      onClick: () => onOpenProjectChat(project, chat.id),
      onPrepare: () => onPrepareProjectChat?.(project, chat.id),
      onContextMenu: (event: MouseEvent<HTMLButtonElement>) => handleChatContextMenu(event, project.id, chat.id, chat.title),
      onContextMenuKey: (event: KeyboardEvent<HTMLButtonElement>) => handleChatContextMenuKey(event, project.id, chat.id, chat.title),
      onLongPress: (x: number, y: number) => { setProjectContextMenu(null); onOpenChatContextMenu(project.id, chat.id, chat.title, x, y); },
      onSwipeDelete: () => onDeleteChat(project.id, chat.id, chat.title),
      timeLabel: formatRelativeTime(chat.lastMessageAt),
      timeTitle: `Last interaction: ${chat.lastMessageAt}`,
      title: chat.title,
    };
  }

  return (
    <aside
      aria-label="Side panel"
      className="side-panel"
      id="side-panel"
      style={{ "--side-panel-bottom-inset": `${bottomInset}px`, "--side-panel-bottom-scroll-shadow-opacity": projectBottomScrollShadowOpacity } as CSSProperties}
    >
      <SidePanelResizeHandle onWidthChange={onWidthChange} side="left" width={width} />
      <div className="side-panel-head" />
      <Actions isSearchOpen={isSearchOpen} onToggleSearch={() => setIsSearchOpen((open) => !open)} isActiveAgentsOpen={isActiveAgentsOpen} isCustomizationOpen={isCustomizationOpen} onToggleActiveAgents={onToggleActiveAgents} onToggleCustomization={onToggleCustomization} />
      {isSearchOpen ? <Search projects={projects} onClose={() => setIsSearchOpen(false)} onOpenChat={onOpenProjectChat} /> : null}
      <div
        className="side-panel-section-label"
        style={{ "--side-panel-scroll-shadow-opacity": projectScrollShadowOpacity } as CSSProperties}
      >
        <span>Projects</span>
        <button
          aria-label="New project"
          className="side-panel-section-new-project"
          onClick={onOpenNewProject}
          title="New project"
          type="button"
        >
          <PlusIcon />
        </button>
      </div>
      <div className="side-panel-projects-shell">
      <nav aria-label="Projects" className="side-panel-projects" ref={projectsListRef}>
        {temporaryWorkspace ? (
          <section className="side-panel-project side-panel-temporary-project">
            <div className="side-panel-project-head">
              <button
                aria-expanded={isTemporaryWorkspaceOpen}
                className="side-panel-project-trigger"
                onClick={() => {
                  setIsTemporaryWorkspaceOpen((isOpen) => !isOpen);
                  onOpenTemporaryWorkspace();
                }}
                title={temporaryWorkspace.displayPath}
                type="button"
              >
                <FolderIcon isOpen={isTemporaryWorkspaceOpen} />
                <span>{temporaryWorkspace.name}</span>
              </button>
            </div>
          </section>
        ) : null}
        {projects.map((project) => {
          const isProjectOpen = openProjectIds.has(project.id);
          const projectChats = chats.active.get(project.id) ?? [];
          const visibleChats = visibleProjectChats({ ...pinDrag.ordered(project), chats: projectChats }, isInbox ? undefined : visibleChatCounts.get(project.id) ?? LIST_CHAT_LIMIT);
          const hasMoreChats = projectChats.length > visibleChats.length;
          const markers = awaitingInputMarkers({ awaitingInput, focusedChatID, hasMoreChats, isProjectOpen, projectID: project.id, visibleChatIDs: visibleChats.map((chat) => chat.id) });

          return (
            <section className="side-panel-project" key={project.id} onContextMenu={(event) => handleProjectContextMenu(event, project)}>
              <div className={`side-panel-project-head${markers.folder ? " is-awaiting-input" : ""}`}>
                <button
                  aria-label={markers.folder ? `${project.name}, input required` : undefined}
                  aria-expanded={isProjectOpen}
                  className="side-panel-project-trigger"
                  onClick={() => {
                    chatFolderOverrides.set(project.id, isProjectOpen);
                    setProjects((items) => items.map((item) => item.id === project.id ? { ...item, chatsCollapsed: isProjectOpen } : item));
                    void saveFolderState(project.id, "chats", { expanded: [], rootCollapsed: isProjectOpen }).catch(() => undefined);
                  }}
                  onKeyDown={(event) => handleProjectContextMenuKey(event, project)}
                  title={project.path}
                  type="button"
                >
                  <FolderIcon isOpen={isProjectOpen} />
                  <span>{project.name}</span>
                </button>
                {armedTerminalProjectIds.includes(project.id) ? (
                  <button
                    aria-label={`Open terminal for ${project.name}`}
                    className={`side-panel-project-terminal${runningTerminalProjectIds.includes(project.id) ? " is-running" : ""}`}
                    onClick={() => onOpenProjectTerminal(project)}
                    title={`Open terminal for ${project.name}`}
                    type="button"
                  >
                    <ProjectTerminalIcon />
                  </button>
                ) : null}
                <button
                  aria-label={`New chat in ${project.name}`}
                  className="side-panel-project-new"
                  onClick={() => onNewProjectChat(project)}
                  title={`New chat in ${project.name}`}
                  type="button"
                >
                  <PlusIcon />
                </button>
              </div>
              {isProjectOpen ? (
                <div className="side-panel-project-children">
                  {visibleChats.map((chat) => {
                    const pinned = project.pinnedChats?.includes(chat.id) ?? false;
                    return (
                      <ChatRow
                        key={chat.id}
                        button={{ ...chatButton(project, chat), isAwaitingInput: markers.chatIDs.has(chat.id) }}
                        onComplete={isInbox ? () => void completion.change(project.id, chat.id, true) : undefined}
                        onTogglePin={() => void pins.change(project.id, pinned ? "unpin" : "pin", chat.id).then(() => pinned ? completion.reload() : undefined).catch(() => undefined)}
                        pinned={pinned}
                        row={pinDrag.row(project.id, chat.id, pinned)}
                        subagentProviders={subagentProviders.get(chat.id) ?? []}
                      />
                    );
                  })}
                  {hasMoreChats ? (
                    <ShowMoreChats isAwaitingInput={markers.showMore} project={project} visible={visibleChats.length} step={LIST_CHAT_LIMIT}
                      onProjects={(items) => setProjects(applyProjectChatActivity(items))}
                      onCount={(count) => setVisibleChatCounts((counts) => new Map(counts).set(project.id, count))} />
                  ) : null}
                </div>
              ) : null}
            </section>
          );
        })}
        {pins.error || completion.error ? <div role="alert">{pins.error || completion.error}</div> : null}
      </nav>
        <div aria-hidden="true" className="side-panel-project-scrollbar">
          {projectScrollThumb.isVisible ? (
            <div
              className="side-panel-project-scrollbar-thumb"
              onPointerDown={startProjectScrollThumbDrag}
              style={{ height: projectScrollThumb.height, transform: `translateY(${projectScrollThumb.top}px)` }}
            />
          ) : null}
        </div>
      </div>
      <CompletedChats
        button={({ chat, project }) => chatButton(project, chat)}
        chats={chats.completed}
        isCollapsed={completion.isCollapsed}
        onReopen={({ chat, project }) => void completion.change(project.id, chat.id, false)}
        onShowMore={() => void completion.showMore().catch(() => undefined)}
        onToggle={completion.toggle}
        total={chats.total}
        visible={completion.visible}
      />
      <User appUpdate={appUpdate} name={userName} onName={setUserName} onOpenSettings={onOpenSettings} />
      {projectContextMenu ? (
        <ProjectMenu
          {...projectContextMenu}
          onClose={() => setProjectContextMenu(null)}
          onRemove={(removeData) => openProjectRemovalDialog(projectContextMenu.project, removeData)}
          onRename={() => void renameProject(projectContextMenu.project)}
        />
      ) : null}
      {projectRemovalDialog ? <RemovalDialog projectRemovalDialog={projectRemovalDialog} projectRemovalError={projectRemovalError} projectRemovalInfo={projectRemovalInfo} isRemovingProject={isRemovingProject} onCancel={() => setProjectRemovalDialog(null)} onConfirm={() => void confirmProjectRemoval()} /> : null}
    </aside>
  );
}
