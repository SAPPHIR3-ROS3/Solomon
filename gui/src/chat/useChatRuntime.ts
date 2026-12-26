import type { FileAccessLevel, WebAccessLevel, UsageAccessLevel } from "./permissionDefaults";
import { useSubagentRefresh } from "./useSubagentRefresh";
import { deletePersistedMessage, removeQueuedMessage, settleChatStop } from "./messageDeletion";
import { useDaemonStream } from "./useDaemonStream";
import { usePostedMessages } from "./queue/usePostedMessages";
import { isSlashCommand } from "./slashCommands";
import { recordProjectChatActivity } from "../projects/chatActivity";
import { beginNavigation, cancelNavigation, failNavigation, markNavigationSelection, measureNavigation, measureNavigationSync, setNavigationCache } from "./navigationPerformance";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { applyLiveStreamEvent, sendProjectCommand, chatImageInputs, controlLiveSubchat, createLiveChat, deleteLiveChat, fetchChangedLiveChat, fetchLiveChat, fetchLiveSubchat, preserveLiveWorkState, renameLiveChat, setRateLimitResume, snapshotComposerImages, streamLiveChatEvents, streamLiveChatMessage, type LiveChat } from "./chatClient";
import { forgetChatStreamCursor, forgetRememberedActiveChat, getChat, getChatStreamCursor, getUnreadCompletedChatIDs, rememberActiveChat, saveUnreadCompletedChatIDs, removeChat, saveChat, updateChat, useChatStore } from "./chatStore";
import { collapseArchive, currentMessages, retainArchive, separatePresentationKeys } from "./archive";
import { subagentIsActive, subagentStatus } from "./subagents/status";
import type { Chat, ChatMessage } from "./chatTypes";
import { markChatCompletionRead } from "./unreadCompletion";
import type { ComposerImageAttachment, ComposerTerminalClip } from "./composerTypes";
import { PROJECTS_CHANGED_EVENT, type Project } from "../projects/projects";
import { getCachedCurrentModel } from "../projects/models";
import { selectionSaved } from "../projects/selection";
import { fetchProjectContext } from "./projectContext";
import { setSnapshotVersion, snapshotVersion } from "./snapshotVersions";

export type ChatRuntime = {
  chats: Chat[];
  selectedChat: Chat | null;
  selectedChatID: string | null;
  isLoading: boolean;
  error: string;
  streamingChatIDs: ReadonlySet<string>;
  unreadCompletedChatIDs: ReadonlySet<string>;
  removeQueuedMessage: (chatID: string, messageID: string) => void;
  queuedMessages: ReadonlyMap<string, readonly ChatMessage[]>;
  clearSelection: () => void;
  openProjectChat: (project: Project, chatID: string, navigationID?: number) => Promise<void>;
  sendNewProjectMessage: (project: Project, content: string, images?: ComposerImageAttachment[], clips?: ComposerTerminalClip[], fileAccess?: FileAccessLevel, webAccess?: WebAccessLevel, usageAccess?: UsageAccessLevel) => Promise<void>;
  sendMessage: (chatID: string, message: ChatMessage) => void;
  renameChat: (projectID: string, chatID: string, title: string) => Promise<void>;
  deleteChat: (projectID: string, chatID: string) => Promise<void>;
  deleteMessage: (chatID: string, messageID: string) => Promise<void>;
  stopChat: (chatID: string) => void;
  stopTool: (chatID: string, messageID: string, toolID: string) => void;
  resumeRateLimit: (chatID: string, armed: boolean) => Promise<void>;
  loadSubchat: (subchatID: string) => Promise<LiveChat>;
};

export function useChatRuntime(): ChatRuntime {
  const chats = useChatStore();
  const [selectedChatID, setSelectedChatID] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState("");
  const [streamingChatIDs, setStreamingChatIDs] = useState<Set<string>>(() => new Set());
  const [unreadCompletedChatIDs, setUnreadCompletedChatIDs] = useState<Set<string>>(getUnreadCompletedChatIDs);
  const [queuedMessages, setQueuedMessages] = useState<Map<string, ChatMessage[]>>(() => new Map());
  const deletingMessages = useRef(new Set<string>());
  const messageQueues = useRef(new Map<string, ChatMessage[]>());
  const streams = useRef(new Map<string, AbortController>());
  const streamRetryTimers = useRef(new Map<string, number>());
  const streamRetryAttempts = useRef(new Map<string, number>());
  const sendRequestIDs = useRef(new Map<string, string>());
  const stopRequested = useRef(new Set<string>());
  const selectedChatIDRef = useRef<string | null>(null);
  const loadController = useRef<AbortController | null>(null);
  const loadRequest = useRef(0);
  const navigationIDRef = useRef<number | undefined>(undefined);
  const createController = useRef<AbortController | null>(null);
  const createRequest = useRef(0);

  useEffect(() => {
    selectedChatIDRef.current = selectedChatID;
  }, [selectedChatID]);

  useEffect(() => {
    saveUnreadCompletedChatIDs(unreadCompletedChatIDs);
  }, [unreadCompletedChatIDs]);

  const selectedChat = useMemo(
    () => chats.find((chat) => chat.id === selectedChatID) ?? null,
    [chats, selectedChatID],
  );
  const selectedSubagentsTracked = (selectedChat ? currentMessages(selectedChat) : []).some((message) => (
    message.toolCalls?.some((tool) => tool.name === "subagent" && (Boolean(tool.result?.subchatId) || subagentIsActive(subagentStatus(tool))))
  ));

  useSubagentRefresh(selectedChat, selectedSubagentsTracked || selectedChat?.rateLimitScheduledAt !== undefined, deletingMessages, streams);

  const cancelPendingRequests = useCallback(() => {
    cancelNavigation(navigationIDRef.current);
    loadRequest.current += 1;
    loadController.current?.abort();
    loadController.current = null;
    createRequest.current += 1;
    createController.current?.abort();
    createController.current = null;
    setIsLoading(false);
  }, []);

  useEffect(() => () => {
    loadController.current?.abort();
    createController.current?.abort();
    streams.current.forEach((controller) => controller.abort());
    streamRetryTimers.current.forEach((timer) => window.clearTimeout(timer));
    streamRetryTimers.current.clear();
  }, []);

  const clearSelection = useCallback(() => {
    cancelPendingRequests();
    forgetRememberedActiveChat();
    selectedChatIDRef.current = null;
    setSelectedChatID(null);
    setError("");
  }, [cancelPendingRequests]);

  const markStreaming = useCallback((chatID: string, streaming: boolean) => {
    setStreamingChatIDs((current) => {
      const next = new Set(current);
      if (streaming) next.add(chatID);
      else next.delete(chatID);
      return next;
    });
  }, []);

  const publishMessageQueues = useCallback(() => {
    setQueuedMessages(new Map(messageQueues.current));
  }, []);

  const attachDaemonStream = useDaemonStream({ streams, streamRetryTimers, streamRetryAttempts, stopRequested, selectedChatIDRef, markStreaming, setError, setUnreadCompletedChatIDs });

  const sendDaemonMessage = useCallback((chat: Chat, message: ChatMessage) => {
    if (!chat.projectID || streams.current.has(chat.id) || stopRequested.current.has(chat.id)) return;
    forgetChatStreamCursor(chat.projectID, chat.id);
    const isCommand = isSlashCommand(message.content);
    sendRequestIDs.current.set(chat.id, message.id);
    updateChat(chat.id, (current) => ({ ...current, messages: isCommand ? current.messages : [...current.messages, message], rateLimitNotice: undefined, rateLimitResume: undefined, rateLimitResetAt: undefined, rateLimitScheduledAt: undefined, runStartedAt: Date.now(), status: "running" }));
    setError("");
    attachDaemonStream(chat, (signal, onEvent) => streamLiveChatMessage(
      chat.projectID!,
      chat.id,
      message.content,
      chatImageInputs(message.images),
      message.clips ?? [],
      message.fileAccess,
      message.webAccess,
      message.id,
      signal,
      onEvent,
      message.usageAccess,
      chat.model ?? getCachedCurrentModel() ?? undefined,
    ), (signal, onEvent) => streamLiveChatEvents(chat.projectID!, chat.id, getChatStreamCursor(chat.projectID!, chat.id), signal, onEvent));
  }, [attachDaemonStream]);

  const reconnectDaemonStream = useCallback((chat: Chat) => {
    if (!chat.projectID || streams.current.has(chat.id)) return;
    attachDaemonStream(chat, (signal, onEvent) => streamLiveChatEvents(chat.projectID!, chat.id, getChatStreamCursor(chat.projectID!, chat.id), signal, onEvent));
  }, [attachDaemonStream]);

  useEffect(() => {
    if (!selectedChat?.projectID || selectedChat.status !== "running" || stopRequested.current.has(selectedChat.id)) return;
    const currentStream = streams.current.get(selectedChat.id);
    if (currentStream && !currentStream.signal.aborted) return;
    if (currentStream) streams.current.delete(selectedChat.id);
    reconnectDaemonStream(selectedChat);
  }, [reconnectDaemonStream, selectedChat]);

  const sendNextQueuedMessage = useCallback((chat: Chat) => {
    const queue = messageQueues.current.get(chat.id);
    if (!queue?.length) return;
    const [message, ...remaining] = queue;
    if (remaining.length) messageQueues.current.set(chat.id, remaining);
    else messageQueues.current.delete(chat.id);
    publishMessageQueues();
    sendDaemonMessage(chat, message);
  }, [publishMessageQueues, sendDaemonMessage]);

  const sendMessage = useCallback((chatID: string, message: ChatMessage) => {
    const chat = getChat(chatID);
    if (!chat?.projectID) return;
    recordProjectChatActivity(chat.projectID, chatID);
    const isRunning = streams.current.has(chatID) || deletingMessages.current.has(chatID) || stopRequested.current.has(chatID) || chat.status === "running";
    if (isRunning || messageQueues.current.has(chatID)) {
      messageQueues.current.set(chatID, [...(messageQueues.current.get(chatID) ?? []), message]);
      publishMessageQueues();
      if (!isRunning) sendNextQueuedMessage(chat);
      return;
    }
    sendDaemonMessage(chat, message);
  }, [publishMessageQueues, sendDaemonMessage, sendNextQueuedMessage]);

  const withdrawPosted = usePostedMessages({ chats, queues: messageQueues, queuedMessages, publish: publishMessageQueues });

  useEffect(() => {
    for (const chatID of messageQueues.current.keys()) {
      const chat = getChat(chatID);
      // Wait for the stream and its final snapshot before starting the next turn.
      // A requested stop must finish on the server before the next turn starts.
      if (!chat?.projectID || streams.current.has(chatID) || deletingMessages.current.has(chatID) || stopRequested.current.has(chatID) || (chat.status !== "success" && chat.status !== undefined)) continue;
      sendNextQueuedMessage(chat);
    }
  }, [chats, streamingChatIDs, queuedMessages, sendNextQueuedMessage]);

  const sendNewProjectMessage = useCallback(async (project: Project, content: string, composerImages: ComposerImageAttachment[] = [], composerClips: ComposerTerminalClip[] = [], fileAccess?: FileAccessLevel, webAccess?: WebAccessLevel, usageAccess?: UsageAccessLevel) => {
    if (createController.current) return;
    const controller = new AbortController();
    const requestID = createRequest.current + 1;
    createRequest.current = requestID;
    createController.current = controller;
    setIsLoading(true);
    setError("");
    try {
      if (isSlashCommand(content)) {
        if (composerImages.length || composerClips.length) throw new Error("Send attachments separately from slash commands");
        if (!await sendProjectCommand(project.id, content, controller.signal)) {
          window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
          return;
        }
      }
      const [images] = await Promise.all([snapshotComposerImages(composerImages), selectionSaved()]);
      if (controller.signal.aborted || requestID !== createRequest.current) return;
      const [chat, projectContext] = await Promise.all([
        createLiveChat(project.id, "", controller.signal, { fileAccess, webAccess, usageAccess }, getCachedCurrentModel() ?? undefined),
        fetchProjectContext(project.id, controller.signal),
      ]);
      if (controller.signal.aborted || requestID !== createRequest.current) return;
      const contextualChat = {
        ...chat,
        branch: chat.branch ?? projectContext.branch,
        workspaceName: project.name,
        workspacePath: project.path,
        worktree: chat.worktree ?? projectContext.worktree,
      };
      saveChat(contextualChat);
      rememberActiveChat(project.id, contextualChat.id);
      selectedChatIDRef.current = contextualChat.id;
      setSelectedChatID(contextualChat.id);
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
      sendMessage(contextualChat.id, {
        createdAt: Date.now(),
        id: `user-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        clips: composerClips,
        images,
        role: "user",
        content,
      });
    } catch (reason: unknown) {
      if (controller.signal.aborted || requestID !== createRequest.current) return;
      setError(reason instanceof Error ? reason.message : "Unable to create chat");
      throw reason;
    } finally {
      if (createRequest.current === requestID) {
        createController.current = null;
        setIsLoading(false);
      }
    }
  }, [sendMessage]);

  const openProjectChat = useCallback(async (project: Project, chatID: string, navigationID?: number) => {
    cancelPendingRequests();
    const traceID = navigationID ?? beginNavigation(project.id, chatID);
    navigationIDRef.current = traceID;
    const controller = new AbortController();
    const requestID = loadRequest.current;
    loadController.current = controller;
    const entering = selectedChatIDRef.current !== chatID;
    const storedChat = entering ? updateChat(chatID, collapseArchive) : getChat(chatID);
    const cachedChat = storedChat?.projectID === project.id ? storedChat : null;
    setNavigationCache(traceID, Boolean(cachedChat));
    selectedChatIDRef.current = cachedChat?.id ?? null;
    setSelectedChatID(cachedChat?.id ?? null);
    setError("");
    setIsLoading(!cachedChat);
    if (cachedChat) {
      markNavigationSelection(traceID);
      rememberActiveChat(project.id, chatID);
      setUnreadCompletedChatIDs((current) => markChatCompletionRead(current, chatID));
      if (cachedChat.status === "running") reconnectDaemonStream(cachedChat);
    }
    // Git metadata must not delay displaying the transcript.
    const projectContextRequest = fetchProjectContext(project.id, controller.signal, traceID);
    try {
      const snapshot = await measureNavigation(traceID, "chat.total", () => fetchChangedLiveChat(project.id, chatID, snapshotVersion(cachedChat), controller.signal, traceID));
      if (requestID !== loadRequest.current) return;
      const current = getChat(chatID);
      // A stream or user action may have updated the cache during the request.
      // Keep those newer changes rather than replacing them with an older snapshot.
      const isNewer = Boolean(current && current !== cachedChat);
      if (!snapshot && !current) return;
      const chat = !snapshot || isNewer
        ? current!
        : current ? entering ? collapseArchive(preserveLiveWorkState(current, snapshot)) : preserveLiveWorkState(current, snapshot) : snapshot;
      if (snapshot) measureNavigationSync(traceID, "cache.save", () => setSnapshotVersion(saveChat({
        ...chat,
        runStartedAt: chat.status === "running" ? chat.runStartedAt ?? Date.now() : undefined,
        branch: chat.branch ?? cachedChat?.branch,
        worktree: chat.worktree ?? cachedChat?.worktree,
        workspaceName: project.name,
        workspacePath: project.path,
      }), isNewer ? undefined : snapshotVersion(snapshot)));
      rememberActiveChat(project.id, chat.id);
      setUnreadCompletedChatIDs((current) => markChatCompletionRead(current, chat.id));
      selectedChatIDRef.current = chat.id;
      setSelectedChatID(chat.id);
      markNavigationSelection(traceID);
      setIsLoading(false);
      const contextualChat = getChat(chat.id);
      if (contextualChat?.status === "running") reconnectDaemonStream(contextualChat);
      const projectContext = await projectContextRequest;
      if (requestID !== loadRequest.current) return;
      updateChat(chat.id, (latest) => {
        const branch = latest.branch ?? projectContext.branch;
        const worktree = latest.worktree ?? projectContext.worktree;
        return branch === latest.branch && worktree === latest.worktree ? latest : setSnapshotVersion({ ...latest, branch, worktree }, snapshotVersion(latest));
      });
    } catch (reason: unknown) {
      if (requestID !== loadRequest.current || isAbortError(reason)) return;
      failNavigation(traceID);
      setError(reason instanceof Error ? reason.message : "Unable to load chat");
    } finally {
      if (requestID === loadRequest.current) {
        loadController.current = null;
        setIsLoading(false);
      }
    }
  }, [cancelPendingRequests, reconnectDaemonStream]);
  const removeFromQueue = useCallback((chatID: string, messageID: string) => {
    const removed = removeQueuedMessage(messageQueues.current, chatID, messageID);
    if (removed) {
      withdrawPosted(chatID, messageID);
      publishMessageQueues();
    }
    return removed;
  }, [publishMessageQueues, withdrawPosted]);

  const deleteMessage = useCallback(async (chatID: string, messageID: string) => {
    if (removeFromQueue(chatID, messageID)) return;
    const chat = getChat(chatID);
    if (!chat?.projectID || deletingMessages.current.has(chatID)) return;
    setError("");
    deletingMessages.current.add(chatID);
    stopRequested.current.add(chatID);
    streams.current.get(chatID)?.abort();
    streams.current.delete(chatID);
    markStreaming(chatID, false);
    const timer = streamRetryTimers.current.get(chatID);
    if (timer !== undefined) window.clearTimeout(timer);
    streamRetryTimers.current.delete(chatID);
    try {
      const latest = await deletePersistedMessage(chat, messageID);
      forgetChatStreamCursor(chat.projectID, chatID);
      saveSnapshot(chat, latest);
      setError("");
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
    } catch (reason: unknown) {
      await fetchLiveChat(chat.projectID, chatID).then((latest) => updateChat(chatID, (current) => ({ ...current, ...latest }))).catch(() => undefined);
      setError(reason instanceof Error ? reason.message : "Unable to delete message");
    } finally {
      deletingMessages.current.delete(chatID);
      stopRequested.current.delete(chatID);
      updateChat(chatID, (current) => ({ ...current }));
      publishMessageQueues();
    }
  }, [markStreaming, publishMessageQueues, removeFromQueue]);
  const renameChat = useCallback(async (projectID: string, chatID: string, title: string) => {
    const current = getChat(chatID);
    try {
      const renamed = await renameLiveChat(projectID, chatID, title);
      if (current) saveSnapshot(current, renamed);
      setError("");
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
    } catch (reason: unknown) {
      const message = reason instanceof Error ? reason.message : "Unable to rename chat";
      setError(message);
      throw reason instanceof Error ? reason : new Error(message);
    }
  }, []);

  const deleteChat = useCallback(async (projectID: string, chatID: string) => {
    try {
      await deleteLiveChat(projectID, chatID);
      streams.current.get(chatID)?.abort();
      const retryTimer = streamRetryTimers.current.get(chatID);
      if (retryTimer !== undefined) window.clearTimeout(retryTimer);
      streamRetryTimers.current.delete(chatID);
      streamRetryAttempts.current.delete(chatID);
      forgetChatStreamCursor(projectID, chatID);
      setUnreadCompletedChatIDs((current) => markChatCompletionRead(current, chatID));
      messageQueues.current.delete(chatID);
      sendRequestIDs.current.delete(chatID);
      publishMessageQueues();
      removeChat(chatID);
      if (selectedChatIDRef.current === chatID) {
        cancelPendingRequests();
        forgetRememberedActiveChat();
        setUnreadCompletedChatIDs((current) => markChatCompletionRead(current, chatID));
        selectedChatIDRef.current = null;
        setSelectedChatID(null);
      }
      setError("");
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
    } catch (reason: unknown) {
      const message = reason instanceof Error ? reason.message : "Unable to delete chat";
      setError(message);
      throw reason instanceof Error ? reason : new Error(message);
    }
  }, [cancelPendingRequests, publishMessageQueues]);

  const stopChat = useCallback((chatID: string) => {
    const chat = getChat(chatID);
    if (!chat?.projectID) return;
    if (deletingMessages.current.has(chatID) || stopRequested.current.has(chatID)) return;
    stopRequested.current.add(chatID);
    const retryTimer = streamRetryTimers.current.get(chatID);
    if (retryTimer !== undefined) window.clearTimeout(retryTimer);
    streamRetryTimers.current.delete(chatID);
    streamRetryAttempts.current.delete(chatID);
    streams.current.get(chatID)?.abort();
    streams.current.delete(chatID);
    markStreaming(chatID, false);
    updateChat(chatID, (current) => applyLiveStreamEvent(current as LiveChat, { type: "chat_interrupted" }));
    void settleChatStop(chat.projectID, chatID, true, sendRequestIDs.current.get(chatID)).then((latest) => {
      forgetChatStreamCursor(chat.projectID!, chatID);
      updateChat(chatID, (current) => applyLiveStreamEvent(preserveLiveWorkState(current, latest), { type: "chat_interrupted" }));
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
    }).catch((reason: unknown) => {
      updateChat(chatID, (current) => ({ ...current, status: chat.status }));
      setError(reason instanceof Error ? reason.message : "Unable to stop chat");
    }).finally(() => {
      stopRequested.current.delete(chatID);
      updateChat(chatID, (current) => ({ ...current }));
    });
  }, [markStreaming]);

	const stopTool = useCallback((chatID: string, messageID: string, toolID: string) => {
		const chat = getChat(chatID);
		const parent = chat?.messages.find((message) => message.id === messageID);
		const tool = parent?.toolCalls?.find((candidate) => candidate.id === toolID);
		if (!chat?.projectID || !tool) return;
		const subchatID = tool.result?.subchatId;
		if (!subchatID) {
			stopChat(chatID);
			return;
		}
		void controlLiveSubchat(chat.projectID, subchatID, "stop")
			.then(() => fetchLiveChat(chat.projectID!, chatID))
			.then((latest) => saveSnapshot(chat, latest))
			.catch((reason: unknown) => setError(reason instanceof Error ? reason.message : "Unable to stop subchat"));
  }, [stopChat]);

  const loadSubchat = useCallback(async (subchatID: string): Promise<LiveChat> => {
    const chat = selectedChatID ? getChat(selectedChatID) : null;
    if (!chat?.projectID) throw new Error("No project selected");
		const subchat = await fetchLiveSubchat(chat.projectID, subchatID);
		if (subchat.subchatStatus) {
			const running = subchat.subchatStatus === "running" || subchat.subchatStatus === "queued";
			const toolStatus = running ? "running" : subchat.subchatStatus === "done" ? "success" : "error";
			updateChat(chat.id, (current) => ({
				...current,
				messages: current.messages.map((message) => ({
					...message,
					toolCalls: message.toolCalls?.map((tool) => tool.result?.subchatId !== subchatID
						? tool
						: { ...tool, result: { ...tool.result, subchatStatus: subchat.subchatStatus }, status: toolStatus }),
				})),
			}));
    }
    return subchat;
  }, [selectedChatID]);

  const resumeRateLimit = useCallback(async (chatID: string, armed: boolean) => {
    const chat = getChat(chatID);
    if (!chat?.projectID || !chat.rateLimitNotice) return;
    setError("");
    try {
      const rateLimitScheduledAt = await setRateLimitResume(chat.projectID, chatID, armed);
      updateChat(chatID, (current) => ({ ...current, rateLimitScheduledAt }));
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : "Unable to resume after rate limit");
    }
  }, []);

  return {
    chats, selectedChat, selectedChatID, isLoading, error,
    streamingChatIDs, unreadCompletedChatIDs, queuedMessages,
    removeQueuedMessage: removeFromQueue,
    clearSelection, openProjectChat, sendNewProjectMessage, sendMessage,
    renameChat, deleteChat, deleteMessage,
    stopChat, stopTool, resumeRateLimit, loadSubchat,
  };
}

function saveSnapshot(chat: Chat, latest: LiveChat) {
  const { next } = retainArchive(getChat(chat.id) ?? chat, latest);
  saveChat({ ...next, messages: separatePresentationKeys(next.messages), workspaceName: chat.workspaceName, workspacePath: chat.workspacePath, branch: chat.branch, worktree: chat.worktree });
}

function isAbortError(reason: unknown): boolean {
  return reason instanceof DOMException && reason.name === "AbortError";
}
