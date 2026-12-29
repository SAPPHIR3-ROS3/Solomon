import type { Chat, ChatMessage, ChatModel, ChatToolCall, RateLimitResumeSubagent, RateLimitResumeTarget } from "./chatTypes";
import type { LiveChat, ChatStreamEvent } from "./chatClient";
import { liveChatFromPayload } from "./chatClient";
import { isArchivedMessage, retainArchive, separatePresentationKeys } from "./archive";
import { rateLimitNoticeFromEvent } from "./chatMessageUtils";
import { getCachedCurrentModel } from "../projects/models";
import { isRunControl, scriptMovedToBackground, stringValue, numberValue, messageFromPayload, toolCallFromPayload, toolCallsFromPayload, normalizeToolResult, subchatStatusFromPayload, eventTimeMilliseconds } from "./payload";

export function applyLiveStreamEvent(chat: LiveChat, event: ChatStreamEvent, imageOrigin = "", replay = false): LiveChat {
  const type = stringValue(event.type);
  const streamTurn = numberValue(event.turn, undefined);
  if (type === "regenerate_start") {
    let lastUser = chat.messages.length - 1;
    while (lastUser >= 0 && chat.messages[lastUser].role !== "user") lastUser--;
    const sentAt = eventTimeMilliseconds(event);
    const messages = chat.messages.slice(0, lastUser + 1);
    if (lastUser >= 0) messages[lastUser] = { ...messages[lastUser], createdAt: sentAt };
    return { ...chat, messages, rateLimitNotice: undefined, rateLimitResume: undefined, runStartedAt: sentAt };
  }
  if (type === "chat_title") {
    const title = stringValue(event.title).trim();
    return title ? { ...chat, title } : chat;
  }
  if (type === "chat_snapshot") {
    const snapshot = event.chat;
    if (snapshot) {
      const next = liveChatFromPayload(snapshot, chat.projectID, imageOrigin);
      return preserveLiveWorkState(chat, { ...next, fileAccess: chat.fileAccess, webAccess: chat.webAccess, model: liveChatModel(chat.model, next.model) });
    }
    return chat;
  }
  if (type === "chat_start") {
    const runStartedAt = chat.runStartedAt ?? eventTimeMilliseconds(event);
    if (!replay || !event.chat) {
      // Slash commands are not shown optimistically; the server sends the line when it is a skill request.
      // Only a local optimistic message stands for this request: an earlier user message without a reply is history.
      const user = messageFromPayload(event.user, chat.messages.length, imageOrigin);
      const last = chat.messages[chat.messages.length - 1];
      const shown = !user || isOptimisticUserMessage(last);
      return { ...chat, messages: shown ? chat.messages : [...chat.messages, user], runStartedAt, status: "running" };
    }
    const base = retainArchive(chat, liveChatFromPayload(event.chat, chat.projectID, imageOrigin)).next;
    const user = messageFromPayload(event.user, base.messages.length, imageOrigin);
    return {
      ...base,
      fileAccess: chat.fileAccess,
      webAccess: chat.webAccess,
      model: liveChatModel(chat.model, base.model),
      messages: user ? [...base.messages, user] : base.messages,
      runStartedAt,
      status: "running",
    };
  }

  if (type === "assistant_start") {
    const turn = streamTurn ?? chat.messages.length;
    const checkpointSeq = numberValue(event.checkpoint_seq, undefined);
    const checkpointBranch = stringValue(event.checkpoint_branch) || undefined;
    const workStartedAt = eventTimeMilliseconds(event);
    const last = chat.messages.at(-1);
    if (checkpointSeq !== undefined && last?.role === "assistant" && last.kind !== "compaction" && last.streamTurn === streamTurn && last.checkpointSeq === checkpointSeq && last.checkpointBranch === checkpointBranch) {
      return {
        ...chat,
        messages: last.workStartedAt === undefined
          ? [...chat.messages.slice(0, -1), { ...last, workStartedAt }]
          : chat.messages,
        runStartedAt: chat.runStartedAt ?? workStartedAt,
        status: "running",
      };
    }
    const assistant: ChatMessage = {
      checkpointBranch,
      checkpointSeq,
      content: "",
      createdAt: workStartedAt,
      id: `stream-assistant-${turn}-${Date.now()}`,
      reasoning: "",
      role: "assistant",
      streamTurn,
      toolCalls: [],
      workStartedAt,
    };
    if (checkpointSeq !== undefined && chat.messages.some((message) => message.role === "assistant" && message.checkpointSeq === checkpointSeq && message.checkpointBranch === checkpointBranch)) {
      assistant.presentationID = assistant.id;
    }
    return { ...chat, messages: [...chat.messages, assistant], runStartedAt: chat.runStartedAt ?? workStartedAt, status: "running" };
  }

  if (type === "assistant_delta") {
    const channel = stringValue(event.channel);
    if (channel === "cursor_tool") return chat;
    const delta = stringValue(event.delta);
    const timestamp = eventTimeMilliseconds({ ts: event.firstTextAt ?? event.ts });
    if (channel === "reasoning") {
      return updateLastAssistant(chat, (message) => ({
        ...message,
        queue: undefined,
        retry: undefined,
        reasoning: `${message.reasoning ?? ""}${delta}`,
        reasoningStartedAt: message.reasoningStartedAt ?? (delta.trim() && !message.content.trim() ? timestamp : undefined),
      }), streamTurn);
    }
    return updateLastAssistant(chat, (message) => ({
      ...message,
      queue: undefined,
      retry: undefined,
      ...(channel === "content" && delta.trim() ? finishReasoning(message, timestamp) : {}),
      content: `${message.content}${delta}`,
    }), streamTurn);
  }

  if (type === "assistant_retry") {
    const retry = { attempt: numberValue(event.attempt, undefined) ?? 1, maxAttempts: numberValue(event.max_attempts, undefined) ?? 1, offline: event.offline === true, ...(stringValue(event.reason) ? { reason: stringValue(event.reason) } : {}) };
    return updateLastAssistant(chat, (message) => ({ ...message, content: "", reasoning: "", reasoningStartedAt: undefined, thoughtFor: undefined, queue: undefined, retry }), streamTurn);
  }

  if (type === "assistant_queued") {
    const position = numberValue(event.position, undefined) ?? 0;
    const reasons = Array.isArray(event.reasons) ? event.reasons.filter((reason): reason is string => typeof reason === "string") : [];
    return updateLastAssistant(chat, (message) => ({ ...message, retry: undefined, queue: position > 0 ? { position, reasons } : undefined }), streamTurn);
  }

  if (type === "assistant_end") {
    const toolCalls = toolCallsFromPayload(event.tool_calls);
    return updateLastAssistant(chat, (message) => ({
      ...message,
      ...finishReasoning(message, eventTimeMilliseconds(event)),
      queue: undefined,
      retry: undefined,
      content: stringValue(event.content) || message.content,
      reasoning: stringValue(event.reasoning) || message.reasoning,
      toolCalls: toolCalls.length ? mergeSubagentCalls(message.toolCalls, toolCalls) : message.toolCalls,
      streamTurn: undefined,
    }), streamTurn);
  }

  if (type === "user_message") {
    const user = messageFromPayload(event.user, chat.messages.length, imageOrigin);
    if (!user || chat.messages.some((message) => message.requestID === user.requestID)) return chat;
    return { ...chat, messages: [...chat.messages, user], runStartedAt: eventTimeMilliseconds(event) };
  }

  if (type === "tool_start") {
    if (isRunControl(event.name) || stringValue(event.parent_tool_call_id ?? event.parentToolCallID)) return chat;
    if (chat.messages.at(-1)?.role !== "assistant") {
      chat = { ...chat, messages: [...chat.messages, { id: `stream-tool-${stringValue(event.id) || chat.messages.length}`, role: "assistant", content: "", toolCalls: [] }] };
    }
    const incoming = toolCallFromPayload({
      arguments: event.arguments,
      intent: event.intent,
      checkpointBranch: event.checkpoint_branch ?? event.checkpointBranch,
      checkpointSeq: event.checkpoint_seq ?? event.checkpointSeq,
      id: event.id,
      name: event.name,
      status: "running",
    }, chat.messages.length);
    if (chat.messages.some(message => message.toolCalls?.some(tool => tool.id === incoming.id))) {
      return updateTool(chat, incoming.id, tool => mergeSubagentTool(tool, incoming));
    }
    return updateLastAssistant(chat, (message) => {
      const current = message.toolCalls ?? [];
      const existing = current.findIndex((tool) => tool.id === incoming.id);
      const next = [...current];
      if (existing >= 0) next[existing] = mergeSubagentTool(next[existing], incoming);
      else next.push(incoming);
      return { ...message, toolCalls: next };
    });
  }

  if (type === "subagent_start") {
    const id = stringValue(event.id);
    const subchatID = stringValue(event.subchatId ?? event.subchat_id);
    if (!id || !subchatID) return chat;
    const status = subchatStatusFromPayload(event.status) ?? "running";
    return updateTool(chat, id, (tool) => mergeSubagentTool(tool, {
      ...tool,
      result: { status: tool.result?.status ?? "success", subchatId: subchatID, subchatStatus: status },
    }));
  }

  if (type === "tool_result") {
    if (stringValue(event.parent_tool_call_id ?? event.parentToolCallID)) return chat;
    const id = stringValue(event.id);
    const result = normalizeToolResult(event.result, stringValue(event.error));
    return updateTool(chat, id, (tool) => scriptMovedToBackground(tool.name, event.result)
      ? { ...tool, async: true, result, status: "running" }
      : mergeSubagentTool(tool, { ...tool, result, status: result.status }));
  }

  if (type === "chat_interrupted") {
    return { ...updateLastAssistant(stopOpenToolCalls(chat), (message) => ({ ...message, status: "interrupted" })), rateLimitScheduledAt: undefined, runStartedAt: undefined, status: "interrupted" };
  }
  if (type === "error") {
    const rateLimitNotice = rateLimitNoticeFromEvent(event);
    const rateLimitResume = rateLimitNotice ? captureRateLimitResumeTarget(chat) : chat.rateLimitResume;
    const next = rateLimitNotice ? stopOpenToolCalls(chat) : chat;
    return { ...next, rateLimitNotice: rateLimitNotice ?? chat.rateLimitNotice, rateLimitResume, status: "error" };
  }
  if (type === "run_end") {
    const exitCode = numberValue(event.exit_code ?? event.exitCode, undefined);
    const failed = exitCode !== undefined && exitCode !== 0;
    return { ...chat, rateLimitNotice: failed ? chat.rateLimitNotice : undefined, rateLimitResume: failed ? chat.rateLimitResume : undefined, status: failed ? "error" : "success" };
  }
  return chat;
}

export function preserveLiveWorkState(previous: Chat, next: LiveChat): LiveChat {
  ({ previous, next } = retainArchive(previous, next));
  const previousTools = new Map(previous.messages.flatMap((message) => (message.toolCalls ?? []).map((tool) => [tool.id, tool] as const)));
  const seeded = preserveOptimisticMessages(previous, next.messages);
  const presentationIDs = presentationIDsFor(previous.messages, seeded);
  const retainedToolIDs = new Set<string>();
  const messages = seeded.map((message, index) => {
    const previousMessage = previous.messages.find((candidate) => candidate.role === message.role && isArchivedMessage(candidate) === isArchivedMessage(message) && (
      candidate.id === message.id
      || (message.checkpointSeq !== undefined && candidate.checkpointSeq === message.checkpointSeq && candidate.checkpointBranch === message.checkpointBranch)
      || message.toolCalls?.some((tool) => candidate.toolCalls?.some((previousTool) => previousTool.id === tool.id))
    ));
    // A checkpoint can span several assistant messages. Retain a live agent
    // only in its owning message, never copy it into every checkpoint match.
    const retainedTools = previousMessage?.toolCalls?.filter((tool) =>
      !seeded.some((candidate) => candidate !== message && candidate.toolCalls?.some((incoming) => incoming.id === tool.id))
      && !retainedToolIDs.has(tool.id)
    );
    const tools = mergeSubagentCalls(retainedTools, message.toolCalls ?? [], true);
    tools.forEach((tool) => retainedToolIDs.add(tool.id));
    const presentationID = presentationIDs[index];
    return {
      ...message,
      ...(presentationID ? { presentationID } : {}),
      toolCalls: tools.length ? tools.map((tool) => mergeSubagentTool(previousTools.get(tool.id), tool, true)) : message.toolCalls,
    };
  });
  const startedAtByCheckpoint = new Map<number, number>();
  for (const message of previous.messages) {
    if (isArchivedMessage(message)) continue;
    if (message.role !== "assistant" || message.checkpointSeq === undefined || message.workStartedAt === undefined) continue;
    if (!Number.isFinite(message.checkpointSeq) || !Number.isFinite(message.workStartedAt)) continue;
    startedAtByCheckpoint.set(message.checkpointSeq, message.workStartedAt);
  }
  const rateLimitResume = next.rateLimitResume
    ? { ...previous.rateLimitResume, ...next.rateLimitResume }
    : previous.rateLimitResume;
  return {
    ...next,
    model: next.model ?? previous.model,
    status: next.status ?? (previous.status && previous.status !== "running" ? previous.status : undefined),
    messages: separatePresentationKeys(messages).map((message) => {
      if (isArchivedMessage(message) || message.role !== "assistant" || message.workStartedAt !== undefined || message.checkpointSeq === undefined) return message;
      const workStartedAt = startedAtByCheckpoint.get(message.checkpointSeq);
      return workStartedAt === undefined ? message : { ...message, workStartedAt };
    }),
    rateLimitResume: next.rateLimitNotice ? rateLimitResume : undefined,
    runStartedAt: next.runStartedAt ?? previous.runStartedAt,
  };
}

function liveChatModel(current: ChatModel | undefined, incoming: ChatModel | undefined): ChatModel | undefined {
  if (!current || (incoming?.provider === current.provider && incoming.model === current.model)) return incoming ?? current;
  return current;
}

function captureRateLimitResumeTarget(chat: LiveChat): RateLimitResumeTarget {
  const existing = chat.rateLimitResume;
  const lastStats = [...chat.messages].reverse().find((message) => message.role === "assistant" && (message.stats?.model || message.stats?.provider))?.stats;
  const cached = getCachedCurrentModel();
  const seen = new Set<string>();
  const subagents: RateLimitResumeSubagent[] = [];
  for (const message of chat.messages) {
    for (const tool of message.toolCalls ?? []) {
      if (tool.name !== "subagent") continue;
      const subchatID = tool.result?.subchatId;
      if (!subchatID || seen.has(subchatID)) continue;
      const subStatus = tool.result?.subchatStatus ?? tool.status;
      if (subStatus !== "running" && subStatus !== "queued" && subStatus !== "interrupted" && subStatus !== "paused") continue;
      seen.add(subchatID);
      subagents.push({
        subchatID,
        provider: tool.provider,
        model: tool.model,
        reasoningEffort: tool.reasoningEffort,
        fastMode: tool.fastMode,
      });
    }
  }
  return {
    provider: existing?.provider || chat.model?.provider || lastStats?.provider || cached?.provider || undefined,
    model: existing?.model || chat.model?.model || lastStats?.model || cached?.model || undefined,
    reasoningEffort: existing?.reasoningEffort || lastStats?.reasoningEffort || undefined,
    fastMode: existing?.fastMode,
    subagents: subagents.length ? subagents : existing?.subagents,
  };
}

function stopOpenToolCalls(chat: LiveChat): LiveChat {
  return {
    ...chat,
    messages: chat.messages.map((message) => ({
      ...message,
      toolCalls: message.toolCalls?.map((tool) => {
        const subRunning = tool.result?.subchatStatus === "running" || tool.result?.subchatStatus === "queued";
        if (tool.status !== "running" && !subRunning) return tool;
        return {
          ...tool,
          status: "interrupted",
          result: subRunning && tool.result ? { ...tool.result, subchatStatus: "interrupted" } : tool.result,
        };
      }),
    })),
  };
}

// The composer inserts the user's message with a local "user-" id before the server echoes it.
function isOptimisticUserMessage(message: ChatMessage | undefined): boolean {
  return message?.role === "user" && message.id.startsWith("user-");
}

function preserveOptimisticMessages(previous: Chat, nextMessages: ChatMessage[]): ChatMessage[] {
  if (nextMessages.length > 0) return nextMessages;

  const optimisticMessages = previous.messages.filter(isOptimisticUserMessage);
  return optimisticMessages.length ? [...optimisticMessages] : nextMessages;
}

function localUserIdentity(message: ChatMessage): string | undefined {
  if (message.role !== "user" || message.checkpointSeq !== undefined) return undefined;
  const identity = message.presentationID ?? message.id;
  return identity.startsWith("user-") || identity.startsWith("stream-user-") ? identity : undefined;
}

function carriedPresentationID(message: ChatMessage | undefined): string | undefined {
  if (!message) return undefined;
  return message.presentationID ?? (message.checkpointSeq === undefined ? message.id : undefined);
}

function presentationIDsFor(previous: ChatMessage[], next: ChatMessage[]): Array<string | undefined> {
  const previousByID = new Map(previous.map((message) => [message.id, message]));
  const strong = next.map((message) => {
    const candidate = previousByID.get(message.id);
    return candidate?.role === message.role ? candidate : undefined;
  });
  const claimed = new Set(strong.filter((message) => message !== undefined));
  next.forEach((message, index) => {
    if (strong[index]) return;
    const match = previous.find((candidate) => !claimed.has(candidate) && candidate.role === message.role && isArchivedMessage(candidate) === isArchivedMessage(message) && (
      (message.checkpointSeq !== undefined && candidate.checkpointSeq === message.checkpointSeq && candidate.checkpointBranch === message.checkpointBranch)
      || message.toolCalls?.some((tool) => candidate.toolCalls?.some((previousTool) => previousTool.id === tool.id))
    ));
    if (match) claimed.add(match);
    strong[index] = match;
  });
  const locals = previous.filter((message) => !claimed.has(message) && localUserIdentity(message));
  const used = new Set<ChatMessage>();
  const paired = new Map<number, ChatMessage>();
  const openIndexes = next.flatMap((message, index) => !strong[index] && message.role === "user" ? [index] : []);
  for (const index of openIndexes) {
    const match = locals.find((candidate) => !used.has(candidate) && candidate.content === next[index].content);
    if (!match) continue;
    used.add(match);
    paired.set(index, match);
  }
  const leftoverLocals = locals.filter((candidate) => !used.has(candidate));
  const leftoverIndexes = openIndexes.filter((index) => !paired.has(index));
  if (leftoverLocals.length === 1 && leftoverIndexes.length === 1) paired.set(leftoverIndexes[0], leftoverLocals[0]);
  return next.map((_, index) => carriedPresentationID(strong[index] ?? paired.get(index)));
}

function updateLastAssistant(chat: LiveChat, update: (message: ChatMessage) => ChatMessage, streamTurn?: number): LiveChat {
  const last = chat.messages.at(-1);
  if (last?.role !== "assistant" || last.kind === "compaction" || (streamTurn !== undefined && last.streamTurn !== streamTurn)) return chat;
  return { ...chat, messages: [...chat.messages.slice(0, -1), update(last)] };
}

function finishReasoning(message: ChatMessage, timestamp: number): Partial<ChatMessage> {
  if (message.reasoningStartedAt === undefined || message.thoughtFor !== undefined) return {};
  return { thoughtFor: Math.max(0, (timestamp - message.reasoningStartedAt) / 1000) };
}


function updateTool(chat: LiveChat, id: string, update: (tool: ChatToolCall) => ChatToolCall): LiveChat {
  if (!id) return chat;
  return {
    ...chat,
    messages: chat.messages.map((message) => message.toolCalls?.some((tool) => tool.id === id)
      ? { ...message, toolCalls: message.toolCalls.map((tool) => tool.id === id ? update(tool) : tool) }
      : message),
  };
}

function mergeSubagentTool(previous: ChatToolCall | undefined, incoming: ChatToolCall, authoritative = false): ChatToolCall {
  if (incoming.name !== "subagent") return incoming;
  const incomingState = incoming.result?.subchatStatus;
  if (incomingState) {
    incoming = { ...incoming, status: incomingState === "running" || incomingState === "queued" ? "running" : incomingState === "done" ? "success" : "error" };
  }
  if (!previous?.result?.subchatId) return incoming;
  if (incoming.result?.subchatId && incoming.result.subchatId !== previous.result.subchatId) return incoming;
  const currentStatus = previous.result.subchatStatus;
  const nextStatus = incoming.result?.subchatStatus;
  const terminal = currentStatus && currentStatus !== "running" && currentStatus !== "queued";
  const preserveFinal = !authoritative && terminal && (!nextStatus || nextStatus === "running" || nextStatus === "queued");
  const failed = incoming.result?.status === "error" || incoming.status === "error" || incoming.status === "interrupted";
  const finishedSync = incoming.sync && incoming.status === "success" && incoming.result?.status === "success";
  const subchatStatus = preserveFinal ? currentStatus : nextStatus ?? (failed ? "failed" : finishedSync ? "done" : currentStatus);
  const result = { ...previous.result, ...incoming.result, subchatStatus };
  const status = subchatStatus === "running" || subchatStatus === "queued" ? "running"
    : subchatStatus === "done" ? "success" : subchatStatus ? "error" : incoming.status;
  return { ...incoming, subagentDepth: incoming.subagentDepth ?? previous.subagentDepth, parentSubchatId: incoming.parentSubchatId ?? previous.parentSubchatId, result, status };
}

function mergeSubagentCalls(previous: ChatToolCall[] | undefined, incoming: ChatToolCall[], authoritative = false): ChatToolCall[] {
  const incomingByID = new Map(incoming.map((tool) => [tool.id, tool]));
  const retained = (previous ?? []).flatMap((tool) => {
    const next = incomingByID.get(tool.id);
    incomingByID.delete(tool.id);
    return next ? [mergeSubagentTool(tool, next, authoritative)] : tool.name === "subagent" ? [tool] : [];
  });
  return [...retained, ...incomingByID.values()];
}
