import { useRestoreChat } from "./chat/useRestoreChat";
import { clearComposerDraft, composerDraftKey } from "./chat/composerDrafts";
import { useAgentPages } from "./shell/useAgentPages";
import { watchImageDrops } from "./home/imageDrops";
import { normalizeTemporaryWorkspacePath } from "./projects/temporaryPath";
import { useTerminalActivity } from "./terminal-panel/useTerminalActivity";
import { useLayout } from "./shell/useLayout";
import { NotificationToasts } from "./notifications/Notifications";
import { notifyError, watchNotifications } from "./notifications/store";
import { type CSSProperties, useCallback, useEffect, useRef, useState } from "react";
import { detectClient, initialClient, reloadPage } from "./platform";
import { ActiveAgentsPage, prefetchActiveAgents, type ActiveAgentNode } from "./shell/ActiveAgentsPage";
import { useAppUpdate } from "./shell/useAppUpdate";
import { useChatContextMenu } from "./shell/useChatContextMenu";
import { ChatPanelToggle } from "./shell/ChatPanelToggle";
import { RightSidePanelToggle } from "./shell/RightSidePanelToggle";
import { TerminalPanelToggle } from "./shell/TerminalPanelToggle";
import { type View, ViewSwitch } from "./shell/ViewSwitch";
import { applyTheme, savedTheme } from "./theme";
import { CustomizationPage, EditorPage, ResearchReportView, RightSidePanel, SettingsPage, SidePanel, TerminalPanel } from "./shell/pages";
import { KeptWelcome } from "./home/KeptWelcome";
import { NewProjectDialog } from "./projects/NewProjectDialog";
import { hideSettings, isSettingsPath, showSettings, subscribeSettingsLocation } from "./settings/location";
import { createProjectFromFolder, resolveMessageProject, fetchProjectSidebarData, fetchProjectResearch, prefetchModelCatalog, prefetchProjectSidebarData, type Project, type ProjectResearch } from "./projects/projects";
import { canOpenResearch, watchResearchDeletion } from "./research/navigation";
import { useChatRuntime } from "./chat/useChatRuntime";
import { beginNavigation } from "./chat/navigationPerformance";
import { ChatTopbar } from "./chat/ChatTopbar";
import { OpenChats } from "./chat/OpenChats";
import { usePreparedChat } from "./chat/usePreparedChat";
import type { LocalFolderSelection, TemporaryWorkspace } from "./projects/temporaryWorkspace";
import { watchDaemonLifecycle } from "./daemonLifecycle";
import { watchExternalLinks } from "./externalLinks";
import { LinkContextMenu } from "./shell/LinkContextMenu";
const DEFAULT_TERMINAL_PANEL_HEIGHT = 240;
const MIN_TERMINAL_PANEL_HEIGHT = 120;
const FALLBACK_KEEP_ALIVE_HEIGHT = 96;
export function App() {
  const appUpdate = useAppUpdate();
  const { armedTerminalProjectIds, runningTerminalProjectIds, handleProjectTerminalArmedChange, handleProjectTerminalRunningChange } = useTerminalActivity();
  useEffect(watchExternalLinks, []);
  useEffect(watchImageDrops, []);
  useEffect(() => watchDaemonLifecycle(reloadPage), []);
  const [client, setClient] = useState(initialClient);
  const [isSidePanelOpen, setIsSidePanelOpen] = useState(false);
  const [isRightSidePanelOpen, setIsRightSidePanelOpen] = useState(false);
  const [openTerminalProjects, setOpenTerminalProjects] = useState<Record<string, boolean>>({});
  const [hasOpenedTerminalPanel, setHasOpenedTerminalPanel] = useState(false);
  const [terminalPanelHeight, setTerminalPanelHeight] = useState(DEFAULT_TERMINAL_PANEL_HEIGHT);
  const [editorFile, setEditorFile] = useState<{ projectID: string; entry: import("./projects/projects").ProjectDirectoryEntry } | null>(null);
  const [activeView, setActiveView] = useState<View>("agent");
  const { isActiveAgentsOpen, isCustomizationOpen, setIsActiveAgentsOpen, setIsCustomizationOpen } = useAgentPages();
  const [openSubagentRequest, setOpenSubagentRequest] = useState<{ chatID: string; subchatID: string; task?: string; title?: string; toolID?: string; status?: string } | null>(null);
  const [isSettingsOpen, setIsSettingsOpen] = useState(isSettingsPath);
  const [isNewProjectDialogOpen, setIsNewProjectDialogOpen] = useState(false);
  const [temporaryWorkspace, setTemporaryWorkspace] = useState<TemporaryWorkspace | null>(null);
  const [activeTemporaryWorkspaceID, setActiveTemporaryWorkspaceID] = useState<string | null>(null);
  const [welcomeKeepAliveHeight, setWelcomeKeepAliveHeight] = useState(0);
  const [selectedWorkspace, setSelectedWorkspace] = useState<Project | null>(null);
  const terminalProjectId = selectedWorkspace?.id ?? (activeTemporaryWorkspaceID === temporaryWorkspace?.id ? temporaryWorkspace.id : "home");
  const isTerminalPanelOpen = openTerminalProjects[terminalProjectId] ?? false;
  function setIsTerminalPanelOpen(value: boolean | ((open: boolean) => boolean), projectId = terminalProjectId) {
    setOpenTerminalProjects((current) => ({
      ...current,
      [projectId]: typeof value === "function" ? value(current[projectId] ?? false) : value,
    }));
  }
  const resolvingMessageProject = useRef(false);
  const [isResolvingMessageProject, setIsResolvingMessageProject] = useState(false);
  const [welcomeResetToken, setWelcomeResetToken] = useState(0);
  const [selectedResearch, setSelectedResearch] = useState<{ project: Project; research: ProjectResearch } | null>(null);
  const [workspaceFocus, setWorkspaceFocus] = useState<{ project: Project; token: number } | null>(null);
  const { leftSidePanelWidth, viewportHeight, viewportTop, viewportWidth, viewportScrollbarWidth, handleComposerBoundsChange, leftPanelOverlay, rightPanelOverlay, renderedLeftPanelWidth, rightPanelVisible, renderedRightPanelWidth, panelOverlayOpen, resizeLeftPanel, resizeRightPanel } = useLayout({ isSidePanelOpen, isRightSidePanelOpen, isCustomizationOpen, isSettingsOpen, activeView });
  const maxTerminalPanelHeight = Math.max(
    MIN_TERMINAL_PANEL_HEIGHT,
    viewportHeight - (welcomeKeepAliveHeight > 0 ? welcomeKeepAliveHeight : FALLBACK_KEEP_ALIVE_HEIGHT),
  );
  const chatRuntime = useChatRuntime();
  const { prepared, prepareChat } = usePreparedChat();
  const chatContextMenu = useChatContextMenu({ onRenameChat: chatRuntime.renameChat, onDeleteChat: chatRuntime.deleteChat });
  const {
    selectedChat,
    isLoading: isChatLoading,
    error: chatError,
    streamingChatIDs,
  } = chatRuntime;
  useEffect(() => {
    void detectClient().then(setClient);
  }, []);
  useEffect(() => subscribeSettingsLocation(() => setIsSettingsOpen(isSettingsPath())), []);
  useEffect(() => {
    applyTheme(savedTheme());
  }, []);
  useEffect(() => {
    prefetchProjectSidebarData();
    prefetchModelCatalog();
    prefetchActiveAgents();
  }, []);
  useEffect(() => {
    setTerminalPanelHeight((height) => Math.min(height, maxTerminalPanelHeight));
  }, [maxTerminalPanelHeight]);
  const closeNavigationPanels = useCallback(() => {
    if (!panelOverlayOpen && !window.matchMedia("(max-width: 720px), (pointer: coarse) and (max-width: 1024px)").matches) return;
    setIsSidePanelOpen(false);
    setIsRightSidePanelOpen(false);
  }, [panelOverlayOpen]);
  function goHome() {
    closeNavigationPanels();
    chatRuntime.clearSelection();
    setIsNewProjectDialogOpen(false);
    setWelcomeResetToken((current) => current + 1);
    hideSettings();
    setIsSettingsOpen(false);
    setIsActiveAgentsOpen(false);
    setIsCustomizationOpen(false);
    setOpenSubagentRequest(null);
    setActiveView("agent");
    setIsTerminalPanelOpen(false);
    setSelectedResearch(null);
    setSelectedWorkspace(null);
    setWorkspaceFocus(null);
  }
  function openNewProjectDialog() {
    closeNavigationPanels();
    setIsNewProjectDialogOpen(true);
  }
  function closeNewProjectDialog() {
    setIsNewProjectDialogOpen(false);
  }
  async function selectLocalFolder(selection: LocalFolderSelection) {
    const project = await createProjectFromFolder(selection.path);
    setTemporaryWorkspace(null);
    setActiveTemporaryWorkspaceID(null);
    setIsNewProjectDialogOpen(false);
    openProjectNewChat(project);
  }
  function openTemporaryWorkspace() {
    closeNavigationPanels();
    if (!temporaryWorkspace) return;
    chatRuntime.clearSelection();
    setActiveTemporaryWorkspaceID(temporaryWorkspace.id);
    setWelcomeResetToken((current) => current + 1);
    setActiveView("agent");
    setSelectedResearch(null);
    setSelectedWorkspace(null);
    setWorkspaceFocus(null);
  }
  function selectTemporaryWorkspacePath(worktreePath: string) {
    if (!temporaryWorkspace) return;
    const normalizedPath = normalizeTemporaryWorkspacePath(worktreePath);
    const pathParts = normalizedPath.split("/").filter(Boolean);
    setTemporaryWorkspace((current) => current ? {
      ...current,
      displayPath: normalizedPath ? `~/${normalizedPath}/` : "~/",
      name: pathParts.at(-1) ?? "Home",
      path: normalizedPath,
    } : current);
    setActiveTemporaryWorkspaceID(temporaryWorkspace.id);
    setWelcomeResetToken((current) => current + 1);
  }
  function openSettings() {
    closeNavigationPanels();
    showSettings();
    setIsSettingsOpen(true);
    setIsActiveAgentsOpen(false);
    setIsCustomizationOpen(false);
    setIsRightSidePanelOpen(false);
    setIsTerminalPanelOpen(false);
  }

  function toggleActiveAgents() {
    closeNavigationPanels();
    if (!isActiveAgentsOpen) setIsRightSidePanelOpen(false);
    setIsActiveAgentsOpen(!isActiveAgentsOpen);
  }

  function toggleCustomization() {
    closeNavigationPanels();
    if (!isCustomizationOpen) setIsRightSidePanelOpen(false);
    setIsCustomizationOpen(!isCustomizationOpen);
  }

  function handleTerminalHeightChange(height: number) {
    setTerminalPanelHeight(Math.min(maxTerminalPanelHeight, Math.max(MIN_TERMINAL_PANEL_HEIGHT, height)));
  }
  function openProjectNewChat(project: Project) {
    clearComposerDraft(composerDraftKey(project.name === "Home" ? undefined : project.id));
    closeNavigationPanels();
    chatRuntime.clearSelection();
    setWelcomeResetToken((current) => current + 1);
    setIsActiveAgentsOpen(false);
    setIsCustomizationOpen(false);
    setOpenSubagentRequest(null);
    setActiveView("agent");
    setActiveTemporaryWorkspaceID(null);
    setSelectedWorkspace(project);
    setWorkspaceFocus({ project, token: Date.now() });
    setSelectedResearch(null);
  }
  function openProjectTerminal(project: Project) {
    closeNavigationPanels();
    chatRuntime.clearSelection();
    setIsActiveAgentsOpen(false);
    setIsCustomizationOpen(false);
    setOpenSubagentRequest(null);
    setActiveView("agent");
    setActiveTemporaryWorkspaceID(null);
    setSelectedWorkspace(project);
    setWorkspaceFocus({ project, token: Date.now() });
    setSelectedResearch(null);
    setHasOpenedTerminalPanel(true);
    setIsTerminalPanelOpen(true, project.id);
  }

  async function openActiveAgent(projectID: string, projectName: string, node: ActiveAgentNode) {
    const sidebar = await fetchProjectSidebarData();
    const project = sidebar.projects.find((candidate) => candidate.id === projectID);
    if (project && node.kind === "research") {
      const jobs = await fetchProjectResearch(projectID);
      const research = jobs.find((job) => job.id === node.id);
      if (!research || !canOpenResearch(research)) return;
      closeNavigationPanels();
      chatRuntime.clearSelection();
      setIsActiveAgentsOpen(false);
      setActiveView("agent");
      setActiveTemporaryWorkspaceID(null);
      setSelectedWorkspace(project);
      setSelectedResearch({ project, research });
      return;
    }
    const chatID = node.kind === "chat" ? node.id : (node.rootChatID || node.parentChatID || "");
    if (!project || !chatID) return;
    setOpenSubagentRequest(node.kind === "subagent"
      ? { chatID, subchatID: node.id, status: node.status, task: node.task, title: node.title, toolID: node.parentToolCallID }
      : null);
    await openProjectChat({ ...project, name: projectName }, chatID);
  }
  const selectedTemporaryWorkspace = activeTemporaryWorkspaceID === temporaryWorkspace?.id ? temporaryWorkspace : null;
  const workspaceNameOverride = selectedTemporaryWorkspace?.name ?? null;

  const handleWorkspaceChange = useCallback((project: Project | null) => {
    setSelectedWorkspace(project);
    if (project) setActiveTemporaryWorkspaceID(null);
    setWorkspaceFocus((current) => {
      if (!project) return current ? null : current;
      return current?.project.id === project.id ? current : { project, token: Date.now() };
    });
  }, []);

  useEffect(() => watchNotifications(), []);
  useEffect(() => watchResearchDeletion((projectID, id) => setSelectedResearch(current => current?.project.id === projectID && current.research.id === id ? null : current)), []);
  useEffect(() => { if (chatError) notifyError(chatError); }, [chatError]);

  const openProjectChat = useCallback(async (project: Project, chatID: string) => {
    setIsActiveAgentsOpen(false);
    setIsCustomizationOpen(false);
    setActiveView("agent");
    setSelectedResearch(null);
    const isDifferentChat = selectedChat?.id !== chatID || selectedChat?.projectID !== project.id;
    if (!isDifferentChat) {
      setIsSidePanelOpen(false);
      if (panelOverlayOpen) setIsRightSidePanelOpen(false);
      closeNavigationPanels();
      return;
    }
    if (panelOverlayOpen) {
      setIsSidePanelOpen(false);
      setIsRightSidePanelOpen(false);
    }
    closeNavigationPanels();
    const navigationID = beginNavigation(project.id, chatID);
    setWelcomeResetToken((current) => current + 1);
    setActiveTemporaryWorkspaceID(null);
    setSelectedWorkspace(project);
    setWorkspaceFocus({ project, token: Date.now() });
    await chatRuntime.openProjectChat(project, chatID, navigationID);
  }, [chatRuntime.openProjectChat, closeNavigationPanels, panelOverlayOpen, selectedChat?.id, selectedChat?.projectID]);
  useRestoreChat(openProjectChat);
  useEffect(() => {
    if (!panelOverlayOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setIsSidePanelOpen(false);
      setIsRightSidePanelOpen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [panelOverlayOpen]);
  const visibleChat = !isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "agent" ? selectedChat : null;
  return (
    <main
      className="app-shell"
      data-active-view={activeView}
      data-compact-height={viewportHeight < 560}
      data-left-panel-overlay={leftPanelOverlay}
      data-right-panel-overlay={rightPanelOverlay}
      data-overlay-panels={`${leftPanelOverlay && isSidePanelOpen ? "left " : ""}${rightPanelOverlay && rightPanelVisible ? "right" : ""}`}
      data-client-os={client.os}
      data-client-surface={client.surface}
      style={{
        "--visual-viewport-height": `${viewportHeight}px`,
        "--visual-viewport-top": `${viewportTop}px`,
        "--left-panel-width": `${isSettingsOpen ? Math.min(leftSidePanelWidth, Math.max(0, viewportWidth)) : renderedLeftPanelWidth}px`,
        "--right-panel-width": `${renderedRightPanelWidth}px`,
        "--settings-panel-width": `${Math.min(leftSidePanelWidth, Math.max(0, viewportWidth))}px`,
        "--viewport-scrollbar-width": `${viewportScrollbarWidth}px`,
      } as CSSProperties}
    >
      {panelOverlayOpen ? (
        <button
          aria-label="Close side panels"
          className="side-panel-backdrop"
          onClick={() => { setIsSidePanelOpen(false); setIsRightSidePanelOpen(false); }}
          type="button"
        />
      ) : null}
      <div
        aria-hidden="true"
        className={`window-drag-area${isSidePanelOpen || isSettingsOpen ? " is-left-inset" : ""}${isRightSidePanelOpen && !isCustomizationOpen && !isSettingsOpen ? " is-right-inset" : ""}`}
      />
      {!isSettingsOpen && activeView !== "editor" ? (
        <ChatPanelToggle appUpdate={appUpdate} focusedChatID={visibleChat?.id ?? null}
          isOpen={isSidePanelOpen}
          onToggle={() => {
            if (leftPanelOverlay) setIsRightSidePanelOpen(false);
            setIsSidePanelOpen((open) => !open);
          }}
        />
      ) : null}
      {!isSettingsOpen && activeView !== "editor" && isSidePanelOpen ? (
        <button aria-label="Go to home" className="side-panel-wordmark" onClick={goHome} type="button">
          SOLOMON
        </button>
      ) : null}
      {!isSettingsOpen && activeView !== "editor" ? (
        <RightSidePanelToggle
          disabled={isCustomizationOpen}
          isOpen={rightPanelVisible}
          onToggle={() => {
            if (isCustomizationOpen) return;
            if (rightPanelOverlay) setIsSidePanelOpen(false);
            setIsRightSidePanelOpen((open) => !open);
          }}
        />
      ) : null}
      {!isSettingsOpen && activeView !== "editor" && rightPanelVisible ? (
        <RightSidePanel
          bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0}
          onOpenFile={(entry) => { if (!selectedWorkspace) return; closeNavigationPanels(); setEditorFile({ projectID: selectedWorkspace.id, entry }); setActiveView("editor"); }}
          onWidthChange={resizeRightPanel}
          onOpenResearch={(research) => {
            if (!selectedWorkspace || !canOpenResearch(research)) return;
            closeNavigationPanels();
            chatRuntime.clearSelection();
            setSelectedResearch({
              project: selectedWorkspace,
              research,
            });
          }}
          project={selectedWorkspace}
          temporaryWorkspace={activeTemporaryWorkspaceID === temporaryWorkspace?.id ? temporaryWorkspace : null}
          width={renderedRightPanelWidth}
        />
      ) : null}
      {!isSettingsOpen && activeView !== "editor" && isSidePanelOpen ? (
        <SidePanel
          appUpdate={appUpdate}
          armedTerminalProjectIds={armedTerminalProjectIds}
          bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0}
          isActiveAgentsOpen={isActiveAgentsOpen}
          isCustomizationOpen={isCustomizationOpen}
          onNewProjectChat={openProjectNewChat}
          onOpenNewProject={openNewProjectDialog}
          onOpenTemporaryWorkspace={openTemporaryWorkspace}
          onOpenProjectChat={openProjectChat}
          onPrepareProjectChat={prepareChat}
          onOpenProjectTerminal={openProjectTerminal}
          onDeleteChat={chatContextMenu.requestDelete} onOpenChatContextMenu={chatContextMenu.open}
          onOpenSettings={openSettings}
          onToggleActiveAgents={toggleActiveAgents}
          onToggleCustomization={toggleCustomization}
          onWidthChange={resizeLeftPanel}
          runningTerminalProjectIds={runningTerminalProjectIds}
          streamingChatIDs={streamingChatIDs}
          unreadCompletedChatIDs={chatRuntime.unreadCompletedChatIDs} focusedChatID={visibleChat?.id ?? null}
          temporaryWorkspace={temporaryWorkspace}
          width={renderedLeftPanelWidth}
        />
      ) : null}
      {!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen ? <ViewSwitch activeView={activeView} onChange={setActiveView} /> : null}
      {!isSettingsOpen ? (
        <TerminalPanelToggle
          isOpen={isTerminalPanelOpen}
          onToggle={() => {
            if (!isTerminalPanelOpen) setHasOpenedTerminalPanel(true);
            setIsTerminalPanelOpen((open) => !open);
          }}
        />
      ) : null}
      {!isSettingsOpen && hasOpenedTerminalPanel ? (
        <TerminalPanel
          height={terminalPanelHeight}
          isOpen={isTerminalPanelOpen}
          maxHeight={maxTerminalPanelHeight}
          onClose={() => setIsTerminalPanelOpen(false)}
          onHeightChange={handleTerminalHeightChange}
          onProjectArmedChange={handleProjectTerminalArmedChange}
          onProjectRunningChange={handleProjectTerminalRunningChange}
          projectId={terminalProjectId}
          workingDirectory={selectedWorkspace?.path ?? (activeTemporaryWorkspaceID === temporaryWorkspace?.id ? temporaryWorkspace.path : "")}
        />
      ) : null}
      {!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "editor" ? (
        <EditorPage key={selectedWorkspace?.id ?? "no-project"} onInitialFileOpened={() => setEditorFile(null)} initialFile={editorFile?.projectID === selectedWorkspace?.id ? editorFile?.entry : null} bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0} onHome={goHome} project={selectedWorkspace} />
      ) : null}
      {isSettingsOpen ? <SettingsPage onHome={goHome} /> : null}
      {!isSettingsOpen && isActiveAgentsOpen ? (
        <ActiveAgentsPage onOpenAgent={openActiveAgent} />
      ) : null}
      {!isSettingsOpen && isCustomizationOpen ? <CustomizationPage /> : null}
      <KeptWelcome
        bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0}
        isVisible={!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "agent" && !selectedChat && !selectedResearch}
        onComposerBoundsChange={handleComposerBoundsChange}
        onKeepAliveHeightChange={setWelcomeKeepAliveHeight}
        onOpenNewProject={openNewProjectDialog}
        onOpenTemporaryWorkspace={openTemporaryWorkspace}
        onTemporaryWorkspacePathChange={selectTemporaryWorkspacePath}
        isSending={isChatLoading || isResolvingMessageProject}
        onSend={workspaceNameOverride ? undefined : async (content, images, clips, prepareProject, fileAccess, webAccess, usageAccess) => {
          if (resolvingMessageProject.current) throw new Error("A message is already being sent");
          resolvingMessageProject.current = true;
          setIsResolvingMessageProject(true);
          try {
            const project = await (prepareProject ? prepareProject() : resolveMessageProject(selectedWorkspace));
            await chatRuntime.sendNewProjectMessage(project, content, images, clips, fileAccess, webAccess, usageAccess);
            handleWorkspaceChange(project);
          } finally {
            resolvingMessageProject.current = false;
            setIsResolvingMessageProject(false);
          }
        }}
        onWorkspaceChange={handleWorkspaceChange}
        isTemporaryWorkspaceActive={activeTemporaryWorkspaceID === temporaryWorkspace?.id}
        temporaryWorkspace={temporaryWorkspace}
        resetToken={welcomeResetToken}
        workspaceNameOverride={workspaceNameOverride}
        workspaceFocus={workspaceFocus}
      />
      <NewProjectDialog isOpen={isNewProjectDialogOpen} onConfirmLocalFolder={selectLocalFolder} onClose={closeNewProjectDialog} />
      {!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "agent" && selectedChat && selectedChat.projectID === selectedWorkspace?.id ? (
        <ChatTopbar
          breadcrumb={selectedChat.workspaceName ?? selectedWorkspace?.name}
          onOpenFolder={() => {
            if (selectedWorkspace) openProjectNewChat(selectedWorkspace);
          }}
          onTitleContextMenu={selectedChat.projectID ? (x, y) => chatContextMenu.open(selectedChat.projectID!, selectedChat.id, selectedChat.title, x, y) : undefined}
          title={selectedChat.title}
        />
      ) : null}
      {!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "agent" && selectedResearch ? (
        <ChatTopbar
          breadcrumb={selectedResearch.project.name}
          onOpenFolder={() => openProjectNewChat(selectedResearch.project)}
          title={selectedResearch.research.title}
        />
      ) : null}
      <OpenChats
        bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0}
        branch={selectedChat?.branch}
        chat={visibleChat}
        chats={chatRuntime.chats}
        isStreaming={Boolean(selectedChat && streamingChatIDs.has(selectedChat.id))}
        loadSubchat={chatRuntime.loadSubchat}
        onDeleteMessage={chatRuntime.deleteMessage}
        onOpenFile={(entry) => { if (!selectedWorkspace) return; closeNavigationPanels(); setEditorFile({ projectID: selectedWorkspace.id, entry }); setActiveView("editor"); }}
        onOpenedSubagentRequest={() => setOpenSubagentRequest(null)}
        onRemoveQueuedMessage={chatRuntime.removeQueuedMessage}
        onResumeRateLimit={chatRuntime.resumeRateLimit}
        onSend={chatRuntime.sendMessage}
        onSendQueuedMessageNow={chatRuntime.sendQueuedMessageNow}
        onStopStreaming={chatRuntime.stopChat}
        onStopTool={chatRuntime.stopTool}
        openSubagentRequest={openSubagentRequest}
        prepared={prepared}
        project={selectedWorkspace}
        queuedMessages={selectedChat ? chatRuntime.queuedMessages.get(selectedChat.id) : undefined}
        workspaceName={selectedChat?.workspaceName ?? selectedWorkspace?.name}
        workspacePath={selectedChat?.workspacePath ?? selectedWorkspace?.path}
        worktree={selectedChat?.worktree}
      />
      <NotificationToasts />
      <LinkContextMenu />
      {chatContextMenu.menu}
      {!isSettingsOpen && !isCustomizationOpen && !isActiveAgentsOpen && activeView === "agent" && selectedResearch ? (
        <ResearchReportView bottomInset={isTerminalPanelOpen ? terminalPanelHeight : 0} project={selectedResearch.project} research={selectedResearch.research} />
      ) : null}
    </main>
  );
}
