import { SubagentTree } from "./subagents/Tree";
import { useToolTimeline } from "./useToolTimeline";
import { FileChangesCard } from "./FileChangesCard";
import { memo, useEffect, useRef, useState } from "react";
import type { ChatMessage, ChatToolCall } from "./chatTypes";
import type { CheckpointMetadata, IndexedChatMessage } from "./chatViewTypes";
import { ChatAttachments, CheckpointLabel, CompactionCard, InterruptedGenerationMarker } from "./ChatMessageParts";
import { assistantFooterMessage, groupChatTurns, isEmptyAssistantPlaceholder, parseChatBannerError, toolActivityCollapsed, toolCheckpoint } from "./chatMessageUtils";
import { BriefThought, LiveThoughtSummary, MessageFooter, QueueNotice, ReasoningBlock, RetryNotice, WorkedForCounter } from "./ChatMessageFooter";
import { isArchivedMessage } from "./archive";
import { MarkdownContent } from "./MarkdownContent";
import { chatPresentationKey } from "./chatPresentationKey";
import { useStartToolCallsCollapsed, useGUIChatPreferencesState } from "../settings/chatPreferences";

type ChatMessageGroupHandlers = {
  onOpenSubagent?: (messageID: string, toolID: string) => void;
  onRequestDelete?: (message: ChatMessage) => void;
  onRegenerate?: () => void;
  onStopTool?: (messageID: string, toolID: string) => void;
};

export function ChatMessageGroups({ liveWorkedFor, isWorking = liveWorkedFor !== undefined, messages, onOpenSubagent, onRequestDelete, onRegenerate, onStopTool, pendingWorkedFor, rateLimitNotice }: { isWorking?: boolean; liveWorkedFor?: number; messages: IndexedChatMessage[]; pendingWorkedFor?: number; rateLimitNotice?: string } & ChatMessageGroupHandlers) {
  const preferences = useGUIChatPreferencesState();
  const preferencesReady = preferences.ready;
  const autoCollapseToolCalls = preferences.chat.autoCloseToolCalls;
  const startToolCallsCollapsed = preferences.chat.startToolCallsCollapsed;
  const groups = groupChatTurns(messages);
  const lastUserID = groups.flat().filter(entry => entry.message.role === "user" && !isArchivedMessage(entry.message)).at(-1)?.message.id;
  const lastMessage = groups.at(-1)?.[0].message;
  const isPending = isWorking && pendingWorkedFor !== undefined && (lastMessage?.role !== "assistant" || lastMessage.kind === "compaction");


  return (
    <>
      {groups.map((entries, groupIndex) => {
        const first = entries[0];
        const isLast = groupIndex === groups.length - 1;
        if (first.message.kind === "compaction") return <CompactionCard key={chatPresentationKey(first.message)} message={first.message} />;

        if (first.message.role === "assistant") {
          const activeWorkedFor = isWorking && isLast ? liveWorkedFor : undefined;
          return (
            <AssistantTurn
              preferencesReady={preferencesReady}
              autoCollapseToolCalls={autoCollapseToolCalls}
              startToolCallsCollapsed={startToolCallsCollapsed}
              activeWorkedFor={activeWorkedFor}
              isWorking={isWorking && isLast}
              entries={entries}
              key={chatPresentationKey(first.message)}
              onOpenSubagent={onOpenSubagent}
              onStopTool={onStopTool}
              rateLimitNotice={isLast ? rateLimitNotice : undefined}
            />
          );
        }
        return (
          <UserTurn
            entry={first}
            key={chatPresentationKey(first.message)}
            onOpenSubagent={onOpenSubagent}
            onRegenerate={!isWorking && first.message.id === lastUserID ? onRegenerate : undefined}
            onRequestDelete={onRequestDelete}
            onStopTool={onStopTool}
            rateLimitNotice={isLast ? rateLimitNotice : undefined}
          />
        );
      })}
      {isPending ? (
        <div className="chat-turn is-assistant">
          <div className="chat-assistant-footer">
            <WorkedForCounter isLive seconds={pendingWorkedFor} />
          </div>
        </div>
      ) : null}
    </>
  );
}

const UserTurn = memo(function UserTurn({ entry, rateLimitNotice, ...handlers }: { entry: IndexedChatMessage; rateLimitNotice?: string } & ChatMessageGroupHandlers) {
  const actions = messageActions(entry, handlers);
  return (
    <>
      <ChatMessageTurn checkpoint={entry.checkpoint} message={entry.message} onOpenSubagent={actions.onOpenSubagent} onRegenerate={handlers.onRegenerate} onRequestDelete={actions.onRequestDelete} onStopTool={actions.onStopTool} />
      {rateLimitNotice ? <RateLimitNotice raw={rateLimitNotice} /> : null}
    </>
  );
});

function messageActions(entry: IndexedChatMessage, handlers: ChatMessageGroupHandlers) {
  const { message, toolMessageIDs } = entry;
  return {
    onOpenSubagent: handlers.onOpenSubagent
      ? (tool: ChatToolCall) => handlers.onOpenSubagent?.(toolMessageIDs.get(tool.id) ?? message.id, tool.id)
      : undefined,
    onRequestDelete: handlers.onRequestDelete && message.role === "user" && !isArchivedMessage(message)
      ? () => handlers.onRequestDelete?.(message)
      : undefined,
    onStopTool: handlers.onStopTool
      ? (toolID: string) => handlers.onStopTool?.(toolMessageIDs.get(toolID) ?? message.id, toolID)
      : undefined,
  };
}

type ToolActivityControl = {
  isCollapsed: boolean;
  onToggleCollapsed: () => void;
};

const AssistantTurn = memo(function AssistantTurn({
  preferencesReady,
  autoCollapseToolCalls,
  startToolCallsCollapsed,
  activeWorkedFor,
  entries,
  isWorking,
  onOpenSubagent,
  onStopTool,
  rateLimitNotice,
}: {
  preferencesReady: boolean;
  autoCollapseToolCalls: boolean;
  startToolCallsCollapsed: boolean;
  activeWorkedFor?: number;
  entries: IndexedChatMessage[];
  isWorking: boolean;
  onOpenSubagent?: ChatMessageGroupHandlers["onOpenSubagent"];
  onStopTool?: ChatMessageGroupHandlers["onStopTool"];
  rateLimitNotice?: string;
}) {
  const footerMessage = assistantFooterMessage(entries);
  const toolCalls = entries.flatMap(({ message }) => message.toolCalls ?? []);
  const hasToolCalls = toolCalls.length > 0;
  const lastToolEntryIndex = entries.reduce((lastIndex, entry, index) => (
    entry.message.toolCalls?.length ? index : lastIndex
  ), -1);
  const lastMessage = entries.at(-1)?.message;
  const activeGenerationMessageID = isWorking && !lastMessage?.toolCalls?.length ? lastMessage?.id : undefined;
  const liveReasoningStart = activeGenerationMessageID && lastMessage?.thoughtFor === undefined ? lastMessage?.reasoningStartedAt : undefined;
  const [collapsedOverride, setCollapsedOverride] = useState<boolean | undefined>(undefined);
  const wasWorking = useRef(isWorking);
  useEffect(() => {
    if (!preferencesReady) return;
    if (autoCollapseToolCalls && !isWorking) setCollapsedOverride(true);
    else if (isWorking && !wasWorking.current) setCollapsedOverride(undefined);
    wasWorking.current = isWorking;
  }, [autoCollapseToolCalls, isWorking, preferencesReady]);
  const hasRunningTools = toolCalls.some((tool) => (tool.status ?? tool.result?.status ?? "running") === "running");
  const isToolActivityCollapsed = toolActivityCollapsed({
    autoCloseToolCalls: autoCollapseToolCalls,
    hasRunningTools,
    isWorking,
    override: collapsedOverride,
    preferencesReady,
    rateLimited: Boolean(rateLimitNotice),
    startToolCallsCollapsed,
  });
  const responseEntries = hasToolCalls ? entries.slice(lastToolEntryIndex + 1) : [];
  const rawActivityEntries = hasToolCalls ? entries.slice(0, lastToolEntryIndex + 1) : entries;
  const activityEntries = withActivityCheckpoints(rawActivityEntries, toolCalls);
  const shownActivityEntries = activityEntries.filter((entry) => !isEmptyAssistantPlaceholder(entry.message));
  const isActivityHidden = hasToolCalls && isToolActivityCollapsed;
  const hasShownActivity = useRef(false);
  if (!isActivityHidden) hasShownActivity.current = true;
  const timelineRef = useToolTimeline();
  const timelineClassName = [
    "chat-assistant-timeline",
    hasToolCalls ? "has-tool-activity" : "",
    isActivityHidden ? "is-tool-activity-collapsed" : "",
  ].filter(Boolean).join(" ");

  function toggleToolActivity() {
    setCollapsedOverride(!isToolActivityCollapsed);
  }

  return (
    <div className="chat-turn is-assistant">
      <div className={timelineClassName} ref={timelineRef}>
        {(hasShownActivity.current ? shownActivityEntries : []).map((entry, entryIndex) => {
          const actions = messageActions(entry, { onOpenSubagent, onStopTool });
          const toolActivity = hasToolCalls ? {
            isCollapsed: isToolActivityCollapsed,
            onToggleCollapsed: toggleToolActivity,
          } : undefined;
          return (
            <AssistantMessageBlock
              checkpoint={entry.checkpoint}
              isWorking={entry.message.id === activeGenerationMessageID}
              key={chatPresentationKey(entry.message)}
              message={entry.message}
              onOpenSubagent={actions.onOpenSubagent}
              onStopTool={actions.onStopTool}
              suppressBriefThought={isRepeatedBriefThought(shownActivityEntries, entryIndex)}
              suppressThoughtFor={liveReasoningStart !== undefined && entry.message.id === activeGenerationMessageID}
              toolActivity={toolActivity}
            />
          );
        })}
        {hasToolCalls ? (
          <ToolActivityCollapseControl
            isCollapsed={isToolActivityCollapsed}
            onToggleCollapsed={toggleToolActivity}
            entries={activityEntries}
            toolCalls={toolCalls}
            rateLimitNotice={rateLimitNotice}
          />
        ) : rateLimitNotice ? <RateLimitNotice raw={rateLimitNotice} /> : null}
      </div>
      {responseEntries.filter(({ message }) => !isEmptyAssistantPlaceholder(message)).map(({ checkpoint, message }) => (
        <AssistantMessageBlock
          checkpoint={checkpoint}
          key={chatPresentationKey(message)}
          isWorking={message.id === activeGenerationMessageID}
          message={message}
          suppressThoughtFor={liveReasoningStart !== undefined && message.id === activeGenerationMessageID}
        />
      ))}
      {!isWorking ? entries.flatMap(({ message }) => message.fileChanges?.length ? [<FileChangesCard key={chatPresentationKey(message)} changes={message.fileChanges} />] : []) : null}
      <div className="chat-assistant-footer">
        {isWorking && lastMessage?.queue ? <QueueNotice queue={lastMessage.queue} /> : null}
        {isWorking && lastMessage?.retry ? <RetryNotice retry={lastMessage.retry} /> : null}
        {liveReasoningStart !== undefined ? <LiveThoughtSummary startedAt={liveReasoningStart} /> : null}
        {(activeWorkedFor !== undefined || footerMessage.workedFor !== undefined) ? (
          <WorkedForCounter isLive={activeWorkedFor !== undefined} seconds={activeWorkedFor ?? footerMessage.workedFor!} />
        ) : null}
        {activeWorkedFor !== undefined ? null : (
          <MessageFooter message={footerMessage} />
        )}
      </div>
    </div>
  );
}, (previous, next) => previous.preferencesReady === next.preferencesReady
  && previous.autoCollapseToolCalls === next.autoCollapseToolCalls
  && previous.startToolCallsCollapsed === next.startToolCallsCollapsed
  && previous.activeWorkedFor === next.activeWorkedFor
  && previous.isWorking === next.isWorking
  && previous.onOpenSubagent === next.onOpenSubagent
  && previous.onStopTool === next.onStopTool
  && previous.rateLimitNotice === next.rateLimitNotice
  && previous.entries.length === next.entries.length
  && previous.entries.every((entry, index) => entry === next.entries[index]));

function withActivityCheckpoints(entries: IndexedChatMessage[], toolCalls: ChatToolCall[]): IndexedChatMessage[] {
  const toolCheckpointKeys = new Set(
    toolCalls
      .map(toolCheckpoint)
      .filter((checkpoint): checkpoint is CheckpointMetadata => checkpoint !== undefined)
      .map(checkpointKey),
  );
  const usedCheckpointKeys = new Set<string>();
  const allSequences = [
    ...entries.flatMap(({ checkpoint }) => checkpoint ? [checkpoint.sequence] : []),
    ...toolCalls.map(toolCheckpoint).filter((checkpoint): checkpoint is CheckpointMetadata => checkpoint !== undefined).map((checkpoint) => checkpoint.sequence),
  ];
  let nextSequence = allSequences.length ? Math.max(...allSequences) : -1;
  let fallbackBranch = entries.find(({ checkpoint }) => checkpoint)?.checkpoint?.branch ?? "";

  return entries.map((entry) => {
    const checkpoint = entry.checkpoint;
    if (checkpoint?.branch !== undefined) fallbackBranch = checkpoint.branch;
    const key = checkpoint ? checkpointKey(checkpoint) : "";
    const needsGeneratedCheckpoint = !checkpoint || (
      !entry.message.toolCalls?.length && (toolCheckpointKeys.has(key) || usedCheckpointKeys.has(key))
    );
    if (!needsGeneratedCheckpoint) {
      usedCheckpointKeys.add(key);
      return entry;
    }

    nextSequence += 1;
    const generated = {
      branch: checkpoint?.branch ?? fallbackBranch,
      label: activityCheckpointLabel(nextSequence, checkpoint?.branch ?? fallbackBranch),
      sequence: nextSequence,
    };
    usedCheckpointKeys.add(checkpointKey(generated));
    return { ...entry, checkpoint: generated };
  });
}

function checkpointKey(checkpoint: CheckpointMetadata) {
  return checkpoint.sequence + ":" + checkpoint.branch;
}

function activityCheckpointLabel(sequence: number, branch: string) {
  return "[#" + String(sequence).padStart(3, "0") + branch + "]";
}

function isEmptyBriefThought(message: ChatMessage) {
  if (message.reasoning?.trim()) return false;
  const thoughtFor = message.thoughtFor;
  return Boolean(message.content.trim() || message.toolCalls?.length || (thoughtFor !== undefined && thoughtFor > 0));
}

function isRepeatedBriefThought(entries: IndexedChatMessage[], index: number) {
  const message = entries[index]?.message;
  if (!message || !isEmptyBriefThought(message)) return false;
  const previous = entries[index - 1]?.message;
  return previous !== undefined && isEmptyBriefThought(previous);
}

function AssistantMessageBlock({ checkpoint, isWorking = false, message, onOpenSubagent, onStopTool, suppressBriefThought = false, suppressThoughtFor = false, toolActivity }: { checkpoint?: CheckpointMetadata; isWorking?: boolean; message: ChatMessage; onOpenSubagent?: (tool: ChatToolCall) => void; onStopTool?: (toolID: string) => void; suppressBriefThought?: boolean; suppressThoughtFor?: boolean; toolActivity?: ToolActivityControl }) {
  return (
    <div className={message.toolCalls?.length ? "chat-assistant-segment has-tool-activity" : "chat-assistant-segment"}>
      <ChatMessageBody checkpoint={checkpoint} isWorking={isWorking} message={message} onOpenSubagent={onOpenSubagent} onStopTool={onStopTool} suppressBriefThought={suppressBriefThought} suppressThoughtFor={suppressThoughtFor} toolActivity={toolActivity} />
      {message.status === "interrupted" ? <InterruptedGenerationMarker /> : null}
    </div>
  );
}

function ChatMessageTurn({ checkpoint, message, onOpenSubagent, onRequestDelete, onRegenerate, onStopTool }: { checkpoint?: CheckpointMetadata; message: ChatMessage; onOpenSubagent?: (tool: ChatToolCall) => void; onRequestDelete?: () => void; onRegenerate?: () => void; onStopTool?: (toolID: string) => void }) {
  return (
    <div className={`chat-turn is-${message.role}`} data-checkpoint={checkpoint?.label}>
      <ChatMessageBody checkpoint={checkpoint} message={message} onOpenSubagent={onOpenSubagent} onStopTool={onStopTool} />
      {message.status === "interrupted" ? <InterruptedGenerationMarker /> : null}
      <MessageFooter message={message} onRegenerate={onRegenerate} onRequestDelete={onRequestDelete} />
    </div>
  );
}

function ChatMessageBody({ checkpoint, isWorking = false, message, onOpenSubagent, onStopTool, suppressBriefThought = false, suppressThoughtFor = false, toolActivity }: { checkpoint?: CheckpointMetadata; isWorking?: boolean; message: ChatMessage; onOpenSubagent?: (tool: ChatToolCall) => void; onStopTool?: (toolID: string) => void; suppressBriefThought?: boolean; suppressThoughtFor?: boolean; toolActivity?: ToolActivityControl }) {
  const preferences = useGUIChatPreferencesState();
  const [reasoningCollapsedOverride, setReasoningCollapsedOverride] = useState<boolean | undefined>(undefined);
  const isReasoningCollapsed = reasoningCollapsedOverride ?? preferences.chat.startReasoningCollapsed;
  const toggleReasoning = () => setReasoningCollapsedOverride(!isReasoningCollapsed);
  return (
    <article className={"chat-message is-" + message.role}>
      {checkpoint && !(message.role === "assistant" && message.toolCalls?.length) ? <CheckpointLabel label={checkpoint.label} /> : null}
      {message.images?.length ? <ChatAttachments images={message.images} /> : null}
      {message.role === "assistant" && (!toolActivity?.isCollapsed || message.reasoning?.trim()) ? <ReasoningBlock isLive={isWorking && !message.content.trim() && message.thoughtFor === undefined && message.reasoningStartedAt !== undefined} isCollapsed={isReasoningCollapsed} message={message} onToggle={toggleReasoning} suppressBriefThought={suppressBriefThought} suppressThoughtFor={suppressThoughtFor} /> : null}
      {message.content.trim() || !message.toolCalls?.length ? <div className="chat-response-content" data-message-id={message.id}><MarkdownContent content={message.content} preserveLineBreaks={message.role === "user"} isStreaming={isWorking} /></div> : null}
      {message.toolCalls?.length ? (
        <ToolActivity
          isCollapsed={toolActivity?.isCollapsed}
          onOpenSubagent={onOpenSubagent}
          onStopTool={onStopTool}
          onToggleCollapsed={toolActivity?.onToggleCollapsed}
          toolCalls={message.toolCalls}
        />
      ) : null}
    </article>
  );
}

function ToolActivity({ isCollapsed: controlledIsCollapsed, onOpenSubagent, onStopTool, onToggleCollapsed, toolCalls }: { isCollapsed?: boolean; onOpenSubagent?: (tool: ChatToolCall) => void; onStopTool?: (toolID: string) => void; onToggleCollapsed?: () => void; toolCalls: ChatToolCall[] }) {
  const startToolCallsCollapsed = useStartToolCallsCollapsed();
  const [localIsCollapsed, setLocalIsCollapsed] = useState<boolean | undefined>(undefined);
  const isControlled = onToggleCollapsed !== undefined;
  const hasRunningTools = toolCalls.some((tool) => (tool.status ?? tool.result?.status ?? "running") === "running");
  const isCollapsed = controlledIsCollapsed ?? (!hasRunningTools && (localIsCollapsed ?? startToolCallsCollapsed));
  const collapseLabel = toolActivityCollapseLabel(isCollapsed, toolCalls.length);

  function toggleCollapsed() {
    if (onToggleCollapsed) {
      onToggleCollapsed();
      return;
    }
    setLocalIsCollapsed(!isCollapsed);
  }

  return (
    <section aria-label="Tool activity" className={"chat-tool-activity" + (isCollapsed ? " is-collapsed" : "")} onClick={(event) => event.stopPropagation()}>
      {isCollapsed ? <CollapsedToolCheckpoints toolCalls={toolCalls} /> : null}
      {!isCollapsed ? <SubagentTree tools={toolCalls} onOpenSubagent={onOpenSubagent} onStopTool={onStopTool} /> : null}
      {!isControlled ? (
        <button aria-expanded={!isCollapsed} aria-label={collapseLabel} className="chat-tool-collapse-all" onClick={toggleCollapsed} type="button">
          {collapseLabel}
        </button>
      ) : null}
    </section>
  );
}

function ToolActivityCollapseControl({ entries, isCollapsed, onToggleCollapsed, rateLimitNotice, toolCalls }: { entries: IndexedChatMessage[]; isCollapsed: boolean; onToggleCollapsed: () => void; rateLimitNotice?: string; toolCalls: ChatToolCall[] }) {
  const collapseLabel = toolActivityCollapseLabel(isCollapsed, toolCalls.length);
  const hasReasoning = entries.some(({ message }) => Boolean(message.reasoning?.trim()));

  return (
    <section aria-label="Tool activity" className={"chat-tool-activity chat-tool-activity-controls" + (isCollapsed ? " is-collapsed" : "")}>
      {isCollapsed ? <CollapsedActivityCheckpoints entries={entries} toolCalls={toolCalls} /> : null}
      {isCollapsed && !hasReasoning ? (
        <div className="chat-tool-collapsed-summary">
          <BriefThought />
        </div>
      ) : null}
      <button aria-expanded={!isCollapsed} aria-label={collapseLabel} className="chat-tool-collapse-all" onClick={onToggleCollapsed} type="button">
        {collapseLabel}
      </button>
      {rateLimitNotice ? <RateLimitNotice raw={rateLimitNotice} /> : null}
    </section>
  );
}

export function RateLimitNotice({ raw }: { raw: string }) {
  const banner = parseChatBannerError(raw);
  const label = [banner.source, banner.title, banner.resetLabel].filter(Boolean).join(" · ");
  return <p className="chat-rate-limit" role="status">{label}</p>;
}

function toolActivityCollapseLabel(isCollapsed: boolean, count: number) {
  return isCollapsed ? "Show " + count + " tool calls" : "Collapse tool calls";
}

function CollapsedActivityCheckpoints({ entries, toolCalls }: { entries: IndexedChatMessage[]; toolCalls: ChatToolCall[] }) {
  const checkpoints = [
    ...entries.flatMap(({ checkpoint }) => checkpoint ? [checkpoint] : []),
    ...toolCalls.map(toolCheckpoint).filter((checkpoint): checkpoint is CheckpointMetadata => checkpoint !== undefined),
  ];
  return <CollapsedCheckpointRail checkpoints={checkpoints} />;
}

function CollapsedToolCheckpoints({ toolCalls }: { toolCalls: ChatToolCall[] }) {
  return <CollapsedCheckpointRail checkpoints={toolCalls.map(toolCheckpoint).filter((checkpoint): checkpoint is CheckpointMetadata => checkpoint !== undefined)} />;
}

function CollapsedCheckpointRail({ checkpoints }: { checkpoints: CheckpointMetadata[] }) {
  const uniqueCheckpoints = checkpoints
    .filter((checkpoint, index, all) => all.findIndex((candidate) => candidate.sequence === checkpoint.sequence && candidate.branch === checkpoint.branch) === index)
    .sort((left, right) => left.sequence - right.sequence);
  if (uniqueCheckpoints.length === 0) return null;

  const first = uniqueCheckpoints[0];
  const last = uniqueCheckpoints[uniqueCheckpoints.length - 1];
  const hasHiddenCheckpoints = uniqueCheckpoints.length > 2;

  return (
    <div aria-label="Activity checkpoints" className={"chat-tool-checkpoints-collapsed" + (uniqueCheckpoints.length === 1 ? " is-single" : "")}>
      <CheckpointLabel label={first.label} />
      {hasHiddenCheckpoints ? <span aria-hidden="true" className="chat-tool-checkpoints-ellipsis">...</span> : null}
      {uniqueCheckpoints.length > 1 ? <CheckpointLabel label={last.label} /> : null}
    </div>
  );
}


export { SubagentChatPanel } from "./subagents/Panel";
