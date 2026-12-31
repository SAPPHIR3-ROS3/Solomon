import { SecretRequestCard } from "./SecretRequestCard";
import { WebApprovalCard } from "./WebApprovalCard";
import type { LiveChat } from "./chatClient";
import { ScrollToBottom } from "./scroll/Bottom";
import { Minimap, promptElement } from "./scroll/Minimap";
import { SubchatNavigator } from "./subagents/Navigator";
import { DiagramUnitContext, useDiagramUnit } from "./diagramSizing";
import { WidgetScopeContext, type WidgetScope } from "./widgets/scope";
import { mergeReply } from "./widgets/reply";
import "./subagents/style.css";
import { useNextPrompt } from "./useNextPrompt";
import { useChatModel } from "./useChatModel";
import { ProviderQuotaControl } from "../home/ProviderQuotaControl";
import { usePacedChatMessages } from "./usePacedChatMessages";
import { chatPresentationKey } from "./chatPresentationKey";
import { useChatHistoryWindow } from "./useChatHistoryWindow";
import { FloatingLetters } from "./FloatingLetters";
import { AsciiBanner } from "../home/AsciiBanner";
import { useGUIChatPreferencesState } from "../settings/chatPreferences";
import { composerDraftKey, updateComposerText } from "./composerDrafts";
import { NotificationControl } from "../notifications/Notifications";
import { type CSSProperties, memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type WheelEvent } from "react";
import { flushSync } from "react-dom";
import { markNavigationCommit, navigationForChat } from "./navigationPerformance";
import type { Chat, ChatMessage, ChatPermissions, ChatToolCall } from "./chatTypes";
import { ChatComposer, type ChatComposerMenu } from "./ChatComposer";
import type { ComposerImageAttachment, ComposerTerminalClip } from "./composerTypes";
import { fetchHistoryPage, snapshotComposerImages, updateLiveChatPermissions } from "./chatClient";
import { currentMessages, historyCursor, prependHistory } from "./archive";
import { updateChat } from "./chatStore";
import { useChatScroll } from "./useChatScroll";
import { ModeSwitchNotice, RateLimitResumeCard, SubagentActivityIndicator } from "./ChatMessageParts";
import { ChatMessageGroups, RateLimitNotice } from "./ChatMessageGroups";
import { indexChatMessages, liveWorkedForSeconds, rateLimitNoticeForModel } from "./chatMessageUtils";
import { subagentIsActive, subagentStatus } from "./subagents/status";
import { BranchIcon, CloseIcon, FolderIcon, WorktreeIcon } from "./ChatIcons";
import { MessageQueue } from "./queue/MessageQueue";
import type { ActiveSubagent } from "./chatViewTypes";
import "./chat.css";
import "./chat-timeline.css";
import "./chat-compaction.css";

const MODE_SWITCH_DURATION_MS = 5000;
const WORKED_FOR_TICK_MS = 250;
const BackgroundCrown = memo(AsciiBanner);
export { ChatTopbar } from "./ChatTopbar";

type OpenSubagentRequest = {
  chatID: string;
  status?: string;
  subchatID: string;
  task?: string;
  title?: string;
  toolID?: string;
};

type ChatViewProps = {
  bottomInset?: number;
  chat: Chat;
  isStreaming?: boolean;
  onDeleteMessage: (chatID: string, messageID: string) => void;
  onOpenedSubagentRequest?: () => void;
  onResumeRateLimit?: (chatID: string, armed: boolean) => Promise<void>;
  onSend: (chatID: string, message: ChatMessage) => void | Promise<void>;
  onStopTool: (chatID: string, messageID: string, toolID: string) => void;
  onStopStreaming: (chatID: string) => void;
  openSubagentRequest?: OpenSubagentRequest | null;
  loadSubchat?: (subchatID: string) => Promise<LiveChat>;
  onRemoveQueuedMessage: (chatID: string, messageID: string) => void;
  onSendQueuedMessageNow: (chatID: string, messageID: string) => void;
  queuedMessages?: readonly ChatMessage[];
  branch?: string;
  worktree?: string;
  workspaceName?: string;
  workspacePath?: string;
};

export function ChatView({ bottomInset = 0, branch, chat, isStreaming = false, loadSubchat, onDeleteMessage, onOpenedSubagentRequest, onRemoveQueuedMessage, onResumeRateLimit, onSend, onSendQueuedMessageNow, onStopTool, onStopStreaming, openSubagentRequest, queuedMessages = [], worktree, workspaceName, workspacePath }: ChatViewProps) {
  const { chat: chatPreferences } = useGUIChatPreferencesState();
  const { selectedModel, setDefaultModel, selectModel, changeModelMode } = useChatModel(chat);
  const rateLimitNotice = rateLimitNoticeForModel(chat, selectedModel);
  const [isResumingRateLimit, setIsResumingRateLimit] = useState(false);
  const [composerMenu, setComposerMenu] = useState<ChatComposerMenu>(null);
  const [deleteTarget, setDeleteTarget] = useState<ChatMessage | null>(null);
  const [composerMode, setComposerMode] = useState<"agent" | "chat">(chat.modeSwitchTarget ? "chat" : "agent");
  const [isModeSwitchPending, setIsModeSwitchPending] = useState(Boolean(chat.modeSwitchTarget));
  const [modeSwitchProgress, setModeSwitchProgress] = useState(0);
  const [openSubagent, setOpenSubagent] = useState<{ messageID: string; toolID: string } | null>(null);
  const openSubagentMessage = useCallback((messageID: string, toolID: string) => setOpenSubagent({ messageID, toolID }), []);
  const stopMessageTool = useCallback((messageID: string, toolID: string) => onStopTool(chat.id, messageID, toolID), [chat.id, onStopTool]);
  const [forcedSubagent, setForcedSubagent] = useState<OpenSubagentRequest | null>(null);
  const [isSubagentIndicatorExpanded, setIsSubagentIndicatorExpanded] = useState(false);
  const [clockNow, setClockNow] = useState(() => Date.now());
  const currentBranch = branch ?? chat.branch;
  const currentWorktree = worktree ?? chat.worktree;
  const viewRef = useRef<HTMLElement>(null);
  const composerDockRef = useRef<HTMLDivElement>(null);
  const composerRef = useRef<HTMLFormElement>(null);
  const diagramUnit = useDiagramUnit(viewRef, composerRef);
  const widgetScope = useMemo<WidgetScope | null>(() => chat.projectID ? {
    projectID: chat.projectID,
    chatID: chat.id,
    reply: (text, previous) => {
      updateComposerText(composerDraftKey(chat.projectID, chat.id), draft => mergeReply(draft, previous, text));
      requestAnimationFrame(() => composerRef.current?.querySelector("textarea")?.focus());
    },
  } : null, [chat.projectID, chat.id]);
  const deleteCancelRef = useRef<HTMLButtonElement>(null);
  const isChatWorking = chat.status === "running" || (isStreaming && chat.status === undefined)
    || currentMessages(chat).some(message => message.toolCalls?.some(tool => tool.name === "subagent" && subagentIsActive(subagentStatus(tool))));
  const { messages: displayedMessages, animationMessageID } = usePacedChatMessages(composerDraftKey(chat.projectID, chat.id), chat.messages, chatPreferences.floatingLetters);
  const lastMessageContent = displayedMessages.at(-1)?.content ?? "";
  const animatedMessage = displayedMessages.find(message => message.id === animationMessageID) ?? displayedMessages.at(-1);
  const lastMessage = chat.messages.at(-1);
  const nextPrompt = useNextPrompt(chat.projectID, chat.id, lastMessage?.role === "assistant" ? lastMessage.id : undefined, !isChatWorking && !isStreaming);
  const lastMessageReasoning = chat.messages.at(-1)?.reasoning ?? "";
  const lastMessageStatus = chat.messages.at(-1)?.status ?? "";
  const lastMessageThoughtFor = chat.messages.at(-1)?.thoughtFor ?? null;
  const lastMessageWorkedFor = chat.messages.at(-1)?.workedFor ?? null;
  const pendingMessageKey = queuedMessages.map((message) => message.id).join("-");
  const scrollContentKey = [
    chat.messages.length,
    lastMessageContent,
    lastMessageReasoning,
    lastMessageStatus,
    lastMessageThoughtFor,
    lastMessageWorkedFor,
    pendingMessageKey,
  ].join("\u0000");
  const indexedMessages = indexChatMessages(displayedMessages);
  const liveWorkedFor = isChatWorking ? liveWorkedForSeconds(chat, clockNow) : undefined;
  const pendingWorkedFor = isChatWorking && chat.runStartedAt !== undefined ? Math.max(0, (clockNow - chat.runStartedAt) / 1000) : undefined;
  const historyDetachedRef = useRef(false);
  const { isAwayFromBottom, messagesRef, messagesShellRef, onMessagesKeyDown, onMessagesPointerDown, onMessagesScroll, onMessagesWheel, scrollToBottom, scrollToElement, viewStyle } = useChatScroll({
    bottomInset,
    chatID: composerDraftKey(chat.projectID, chat.id),
    composerDockRef,
    composerRef,
    contentKey: scrollContentKey,
    detachedRef: historyDetachedRef,
    viewRef,
  });
  const history = useChatHistoryWindow(composerDraftKey(chat.projectID, chat.id), chat.messages, messagesShellRef);
  const detached = history.end !== undefined;
  historyDetachedRef.current = detached;
  const serverHistory = chat.messages.some((message) => message.historyAvailable);
  async function loadEarlierMessages() {
    if (history.start > 0) {
      history.loadEarlier();
      return;
    }
    if (!serverHistory || !chat.projectID || loadingHistory.current) return;
    const cursor = historyCursor(chat);
    loadingHistory.current = true;
    setHistoryFailed(false);
    try {
      const page = await fetchHistoryPage(chat.projectID, chat.id, cursor);
      if (!messagesShellRef.current) return;
      updateChat(chat.id, (current) => {
        if (historyCursor(current) !== cursor) return current;
        const next = prependHistory(current, page.messages, page.hasMore);
        history.notePrepended(next.messages.length - current.messages.length);
        return next;
      });
    } catch {
      setHistoryFailed(true);
    } finally {
      loadingHistory.current = false;
    }
  }
  const loadingHistory = useRef(false);
  const previousTop = useRef(0);
  const [historyFailed, setHistoryFailed] = useState(false);
  function handleMessagesScroll() {
    onMessagesScroll();
    const shell = messagesShellRef.current;
    if (!shell) return;
    const upward = shell.scrollTop < previousTop.current;
    previousTop.current = shell.scrollTop;
    const below = shell.scrollHeight - shell.scrollTop - shell.clientHeight;
    if (detached && below < shell.clientHeight) history.loadLater();
    else if (shell.scrollTop < shell.clientHeight * 1.5 && below > 48) {
      if (history.start > 0) history.loadEarlierFromScroll();
      else if (upward && !historyFailed) void loadEarlierMessages();
    }
  }
  function jumpToMessage(index: number) {
    const message = chat.messages[index];
    if (!message) return;
    const side = flushSync(() => history.show(index));
    const element = promptElement(messagesRef.current, message.id);
    if (element) scrollToElement(element, side);
  }
  function returnToLatest() {
    const shell = messagesShellRef.current;
    if (detached && shell) {
      flushSync(() => history.show(chat.messages.length - 1));
      shell.scrollTop = shell.scrollHeight - shell.clientHeight * 2;
    }
    scrollToBottom();
  }
  function scrollFromMinimap(event: WheelEvent<HTMLElement>) {
    onMessagesWheel(event);
    if (messagesShellRef.current) messagesShellRef.current.scrollTop += event.deltaY;
  }
  const activeSubagents: ActiveSubagent[] = currentMessages(chat).flatMap((message) => (
    (message.toolCalls ?? [])
      .filter((tool) => tool.name === "subagent" && subagentIsActive(subagentStatus(tool)))
      .map((tool) => ({ messageID: message.id, tool }))
  ));
  const matchedOpenTool = openSubagent
    ? chat.messages.find((message) => message.id === openSubagent.messageID)?.toolCalls?.find((tool) => tool.id === openSubagent.toolID)
    : undefined;
  const openSubagentTool = matchedOpenTool ?? (forcedSubagent ? syntheticSubagentTool(forcedSubagent) : undefined);
  const openSubchatID = openSubagentTool?.result?.subchatId;
  const navigationID = navigationForChat(chat.projectID, chat.id);
  useLayoutEffect(() => markNavigationCommit(navigationID, chat.messages.length,
    chat.messages.reduce((total, message) => total + message.content.length + (message.reasoning?.length ?? 0), 0)), [navigationID]);

  useEffect(() => {
    setOpenSubagent(null);
    setForcedSubagent(null);
    setIsSubagentIndicatorExpanded(false);
  }, [chat.id]);

  useEffect(() => {
    if (!openSubagentRequest?.subchatID || openSubagentRequest.chatID !== chat.id) return;
    const found = findSubagentTool(chat.messages, openSubagentRequest);
    if (found) {
      setOpenSubagent(found);
      setForcedSubagent(null);
    } else {
      setForcedSubagent(openSubagentRequest);
    }
    onOpenedSubagentRequest?.();
  }, [chat.id, openSubagentRequest]);

  useEffect(() => {
    if (!isChatWorking) return;
    const tick = () => setClockNow(Date.now());
    tick();
    const timer = window.setInterval(tick, WORKED_FOR_TICK_MS);
    return () => window.clearInterval(timer);
  }, [chat.id, isChatWorking]);


  useEffect(() => {
    if (activeSubagents.length === 0) setIsSubagentIndicatorExpanded(false);
  }, [activeSubagents.length]);

  useEffect(() => {
    if (chat.modeSwitchTarget !== "agent") {
      setComposerMode("agent");
      setIsModeSwitchPending(false);
      setModeSwitchProgress(0);
      return;
    }

    setComposerMode("chat");
    setIsModeSwitchPending(true);
    setModeSwitchProgress(0);
    const startedAt = performance.now();
    const progressTimer = window.setInterval(() => {
      setModeSwitchProgress(Math.min(1, (performance.now() - startedAt) / MODE_SWITCH_DURATION_MS));
    }, 50);
    const completeTimer = window.setTimeout(() => {
      setModeSwitchProgress(1);
      setComposerMode("agent");
      setIsModeSwitchPending(false);
    }, MODE_SWITCH_DURATION_MS);

    return () => {
      window.clearInterval(progressTimer);
      window.clearTimeout(completeTimer);
    };
  }, [chat.id, chat.modeSwitchTarget]);

  useEffect(() => {
    if (!deleteTarget) return;
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDeleteTarget(null);
    };
    document.addEventListener("keydown", closeOnEscape);
    const focusTimer = window.setTimeout(() => deleteCancelRef.current?.focus(), 0);
    return () => {
      document.removeEventListener("keydown", closeOnEscape);
      window.clearTimeout(focusTimer);
    };
  }, [deleteTarget]);

  async function savePermissions(permissions: ChatPermissions) {
    if (!chat.projectID) return;
    const saved = await updateLiveChatPermissions(chat.projectID, chat.id, permissions);
    updateChat(chat.id, (current) => ({ ...current, ...saved }));
  }

  async function sendFromComposer(content: string, composerImages: ComposerImageAttachment[], composerClips: ComposerTerminalClip[] = []) {
    const messageImages = await snapshotComposerImages(composerImages);
    await onSend(chat.id, {
      content,
      createdAt: Date.now(),
      clips: composerClips,
      id: `user-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
      images: messageImages,
      role: "user",
    });
  }

  function cancelModeSwitch() {
    setIsModeSwitchPending(false);
    setModeSwitchProgress(0);
    setComposerMode("chat");
  }

  async function handleResumeRateLimit(armed: boolean) {
    if (!onResumeRateLimit || isResumingRateLimit) return;
    setIsResumingRateLimit(true);
    try {
      await onResumeRateLimit(chat.id, armed);
    } finally {
      setIsResumingRateLimit(false);
    }
  }

  return (
    <DiagramUnitContext.Provider value={diagramUnit}>
    <WidgetScopeContext.Provider value={widgetScope}>
    <section aria-label={`Chat: ${chat.title}`} className="chat-view" ref={viewRef} style={{ ...viewStyle, bottom: Math.max(0, bottomInset) } as CSSProperties}>
      <div aria-hidden="true" className="chat-background-crown"><BackgroundCrown /></div>
      {chatPreferences.floatingLetters ? <FloatingLetters density={chatPreferences.floatingLettersDensity} key={chat.id} content={animatedMessage?.content ?? ""} messageID={animatedMessage?.role === "assistant" ? animatedMessage.id : undefined} responseKey={animatedMessage ? chatPresentationKey(animatedMessage) : undefined} working={isChatWorking || animationMessageID !== undefined} viewRef={viewRef} /> : null}
      <div aria-live="polite" className="chat-messages-shell" onKeyDown={onMessagesKeyDown} onPointerDown={onMessagesPointerDown} onScroll={handleMessagesScroll} onWheel={(event) => {
        onMessagesWheel(event);
        if (event.deltaY < 0 && event.currentTarget.scrollTop <= 0 && !historyFailed) void loadEarlierMessages();
      }} ref={messagesShellRef} tabIndex={0}>
        <div className="chat-messages" ref={messagesRef}>
          {history.hasEarlier || serverHistory ? <button className="chat-load-earlier" onClick={() => void loadEarlierMessages()} type="button">{historyFailed ? "Retry loading earlier messages" : "Load earlier messages"}</button> : null}
          {chat.messages.length || pendingWorkedFor !== undefined ? (
            <ChatMessageGroups
              isWorking={isChatWorking && !detached}
              liveWorkedFor={detached ? undefined : liveWorkedFor}
              messages={indexedMessages.slice(history.start, history.end)}
              onOpenSubagent={openSubagentMessage}
              onRegenerate={detached ? undefined : () => void sendFromComposer("/regenerate", [])}
              onRequestDelete={setDeleteTarget}
              onStopTool={stopMessageTool}
              pendingWorkedFor={detached ? undefined : pendingWorkedFor}
              rateLimitNotice={detached ? undefined : rateLimitNotice}
            />
          ) : rateLimitNotice ? <RateLimitNotice raw={rateLimitNotice} /> : <p className="chat-empty">This chat is ready for the first message.</p>}
          {detached ? <button className="chat-load-earlier" onClick={history.loadLater} type="button">Load later messages</button> : null}
        </div>
      </div>
      {!openSubagentTool ? <Minimap messages={chat.messages} messagesRef={messagesRef} onSelect={jumpToMessage} onWheel={scrollFromMinimap} shellRef={messagesShellRef} rendered={`${history.start}:${history.end}`} /> : null}
		{openSubagentTool ? <SubchatNavigator key={openSubchatID ?? openSubagentTool.id} loadSubchat={loadSubchat} tools={chat.messages.flatMap(message => message.toolCalls ?? [])} root={openSubagentTool} onCollapse={() => { setOpenSubagent(null); setForcedSubagent(null); }} /> : null}
      <div className="welcome-composer-dock chat-composer-dock" ref={composerDockRef}>
        {!openSubagentTool ? <ScrollToBottom visible={isAwayFromBottom} onClick={returnToLatest} /> : null}
        {activeSubagents.length ? (
          <SubagentActivityIndicator
            isExpanded={isSubagentIndicatorExpanded}
            onOpenSubagent={(messageID, toolID) => setOpenSubagent({ messageID, toolID })}
            onToggle={() => setIsSubagentIndicatorExpanded((current) => !current)}
            subagents={activeSubagents}
          />
        ) : null}
        {isModeSwitchPending ? <ModeSwitchNotice progress={modeSwitchProgress} onCancel={cancelModeSwitch} /> : null}
        <MessageQueue messages={queuedMessages} onRemove={(messageID) => onRemoveQueuedMessage(chat.id, messageID)} onSendNow={(messageID) => onSendQueuedMessageNow(chat.id, messageID)} />
        {rateLimitNotice && !isChatWorking && onResumeRateLimit ? (
          <RateLimitResumeCard isResuming={isResumingRateLimit} onToggle={(armed) => void handleResumeRateLimit(armed)} resetAt={chat.rateLimitResetAt} scheduledAt={chat.rateLimitScheduledAt} raw={rateLimitNotice} target={chat.rateLimitResume} />
        ) : null}
        {chat.projectID && <WebApprovalCard key={chat.id} projectID={chat.projectID} chatID={chat.id} running={isChatWorking} />}
        {chat.projectID && <SecretRequestCard key={`secret-${chat.id}`} projectID={chat.projectID} chatID={chat.id} running={isChatWorking} />}
        <div aria-hidden="true" className="chat-composer-background" />
        <div className="chat-composer">
          <ChatComposer
            chatModel={chat.model}
            onModelSelect={chat.projectID ? selectModel : undefined}
            onModelModeChange={chat.model ? changeModelMode : undefined}
            onProviderChange={(provider, model) => setDefaultModel({ provider, model })}
            aria-label="Message"
            formRef={composerRef}
            openMenu={composerMenu === "notifications" ? null : composerMenu}
            onOpenMenuChange={setComposerMenu}
            initialMode={composerMode}
            mode={composerMode}
            modeSwitchPending={isModeSwitchPending}
            onModeChange={(nextMode) => {
              if (!isModeSwitchPending) setComposerMode(nextMode);
            }}
            onSend={sendFromComposer}
            permissions={chat.projectID ? chat : undefined}
            onPermissionsChange={chat.projectID ? savePermissions : undefined}
            onStopStreaming={() => onStopStreaming(chat.id)}
            projectID={chat.projectID}
            draftKey={composerDraftKey(chat.projectID, chat.id)}
            resetKey={chat.id}
            suggestion={nextPrompt}
            isStreaming={isStreaming || chat.status === "running" || activeSubagents.length > 0}
          />
        </div>
        <div aria-label="Git context and notifications" className="welcome-git-controls">
          {workspaceName ? <span className="chat-readonly-control is-workspace" title={workspacePath}><FolderIcon />{workspaceName}</span> : null}
          {currentBranch ? <span className="chat-readonly-control"><BranchIcon />{currentBranch}</span> : null}
          {currentWorktree ? <span className="chat-readonly-control"><WorktreeIcon />{currentWorktree}</span> : null}
          {chatPreferences.composerQuotaBars ? <ProviderQuotaControl provider={selectedModel?.provider ?? ""} open={composerMenu === "quota"} onOpenChange={(open) => setComposerMenu(open ? "quota" : null)} /> : null}
          <NotificationControl open={composerMenu === "notifications"} onOpenChange={(open) => setComposerMenu(open ? "notifications" : null)} />
        </div>
      </div>
      {deleteTarget ? (
        <div
          className="chat-delete-dialog-backdrop"
          onPointerDown={(event) => {
            if (event.target === event.currentTarget) setDeleteTarget(null);
          }}
          role="presentation"
        >
          <section
            aria-describedby="chat-delete-dialog-description"
            aria-labelledby="chat-delete-dialog-title"
            aria-modal="true"
            className="chat-delete-dialog"
            onPointerDown={(event) => event.stopPropagation()}
            role="dialog"
          >
            <div aria-hidden="true" className="chat-delete-dialog-marker"><CloseIcon /></div>
            <p className="chat-delete-dialog-eyebrow">Delete confirmation</p>
            <h2 id="chat-delete-dialog-title">Delete this message?</h2>
            <p id="chat-delete-dialog-description">The assistant's reply will also be deleted. This action cannot be undone.</p>
            <div className="chat-delete-dialog-actions">
              <button ref={deleteCancelRef} onClick={() => setDeleteTarget(null)} type="button">Cancel</button>
              <button
                className="is-danger"
                onClick={() => {
                  onDeleteMessage(chat.id, deleteTarget.id);
                  setDeleteTarget(null);
                }}
                type="button"
              >
                Delete message
              </button>
            </div>
          </section>
        </div>
      ) : null}
    </section>
    </WidgetScopeContext.Provider>
    </DiagramUnitContext.Provider>
  );
}

function findSubagentTool(messages: ChatMessage[], request: OpenSubagentRequest): { messageID: string; toolID: string } | null {
  for (const message of messages) {
    const tool = message.toolCalls?.find((candidate) => candidate.result?.subchatId === request.subchatID || (request.toolID && candidate.id === request.toolID));
    if (tool) return { messageID: message.id, toolID: tool.id };
  }
  return null;
}

function syntheticSubagentTool(request: OpenSubagentRequest): ChatToolCall {
  const running = request.status === "running" || request.status === "queued";
  return {
    id: request.toolID || request.subchatID,
    input: request.task || request.title,
    name: "subagent",
    result: {
      subchatId: request.subchatID,
      subchatStatus: request.status === "cancelled" || request.status === "done" || request.status === "paused" || request.status === "queued" || request.status === "running"
        ? request.status
        : "running",
      status: running ? "success" : request.status === "done" ? "success" : "error",
    },
    status: running ? "running" : request.status === "done" ? "success" : "error",
  };
}
