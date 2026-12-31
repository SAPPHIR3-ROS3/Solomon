import { AutoSaveSetting } from "./AutoSaveSetting";
import { setCompleteChatsAfterDays, setInboxSidebar, setMemoryCapture, setMemoryByMeaning, setShowFileChanges, setFloatingLettersDensity, setFloatingLetters, setAutoCollapseToolCalls, setStartToolCallsCollapsed, setStartReasoningCollapsed, setComposerQuotaBars, useGUIChatPreferencesState, refreshChatPreferences } from "./chatPreferences";
import "./chat-settings.css";

const completion = {
  id: "complete-chats-after-days",
  label: "Complete inactive chats",
  description: "Days without activity before a chat moves to Completed in the side panel. Use 0 to complete chats only by hand. Pinned chats never move.",
};

export function ChatSettings({ query }: { query: string }) {
  const preferences = useGUIChatPreferencesState();
  const autoCollapse = preferences.chat.autoCloseToolCalls;
  const startCollapsed = preferences.chat.startToolCallsCollapsed;
  const isInbox = preferences.advanced.sidebar_version !== "v1";
  const settings = [
    {
      id: "inbox-side-panel",
      label: "Inbox side panel",
      description: "Show active chats under each project and finished ones in a shared Completed section. Turn this off for the classic list with the latest chats of each project.",
      enabled: isInbox,
      setEnabled: setInboxSidebar,
    },
    {
      id: "file-changes",
      label: "File changes",
      description: "Show this chat’s accumulated file changes below editing turns until committed. Expand folders in the chat or see the full tree in the terminal.",
      enabled: preferences.advanced.show_file_changes !== false,
      setEnabled: setShowFileChanges,
    },
    {
      id: "start-reasoning-collapsed",
      label: "Start reasoning collapsed",
      description: "Show model reasoning collapsed by default. Click to expand it at any time.",
      enabled: preferences.chat.startReasoningCollapsed,
      setEnabled: setStartReasoningCollapsed,
    },
    {
      id: "auto-close-tool-calls",
      label: "Auto-close tool calls",
      description: "Collapse tool activity when the model finishes its response. You can reopen it at any time.",
      enabled: autoCollapse,
      setEnabled: setAutoCollapseToolCalls,
    },
    {
      id: "start-tool-calls-collapsed",
      label: "Start tool calls collapsed",
      description: "Collapse the whole tool-call sequence from the start. Each call still opens only its intent until you expand it.",
      enabled: startCollapsed,
      setEnabled: setStartToolCallsCollapsed,
    },
    {
      id: "memory-capture",
      label: "Automatic memories",
      description: "Read completed chats, from the newest to the oldest, and save what is worth remembering. Choose the reading model and pace in Memory. Uses provider quota, no local download.",
      enabled: preferences.advanced["memory.capture"] === true,
      setEnabled: setMemoryCapture,
    },
    {
      id: "memory-by-meaning",
      label: "Search memories by meaning",
      description: "Find memories even when they use other words or another language. Turning it on downloads a 310 MB model once; it runs on this computer and uses about as much memory while searching.",
      enabled: preferences.advanced["memory.search_by_meaning"] === true,
      setEnabled: setMemoryByMeaning,
    },
    {
      id: "composer-quota-bars",
      label: "Composer quota bars",
      description: "Show provider quota bars next to the composer. Turn this off to hide them.",
      enabled: preferences.chat.composerQuotaBars,
      setEnabled: setComposerQuotaBars,
    },
    {
      id: "floating-letters",
      label: "Floating letters",
      description: "Let letters drift through the chat and compose the model’s response token by token, even when it arrives in fast bursts. Choose a low, medium, high or max letter density. Respects reduced motion preferences.",
      enabled: preferences.chat.floatingLetters,
      setEnabled: setFloatingLetters,
    },
  ];
  const showCompletion = isInbox && `${completion.label} ${completion.description}`.toLowerCase().includes(query.trim().toLowerCase());
  const matches = settings.filter(({ label, description }) => `${label} ${description}`.toLowerCase().includes(query.trim().toLowerCase()));

  return (
    <section aria-label="Chat settings" className="settings-models">
      <header className="settings-models-header"><h1>Chat</h1></header>
      <div className="settings-models-content">
        {showCompletion ? <AutoSaveSetting {...completion} min={0} max={3650} save={setCompleteChatsAfterDays}
          saved={String(preferences.advanced.complete_chats_after_days ?? 7)} /> : null}
        {matches.map(({ id, label, description, enabled, setEnabled }) => (
          <div className="settings-model-row settings-chat-row" key={id}>
            <div className="settings-model-row-copy">
              <strong id={`${id}-label`}>{label}</strong>
              <small id={`${id}-description`}>{description}</small>
              {id === "floating-letters" && enabled ? (
                <fieldset className="settings-letter-density" disabled={!preferences.ready || preferences.saving || !enabled}>
                  <legend>Letter density</legend>
                  {(["low", "medium", "high", "max"] as const).map(density => (
                    <label key={density}>
                      <input type="radio" name="floating-letters-density" value={density}
                        checked={preferences.chat.floatingLettersDensity === density}
                        onChange={() => void setFloatingLettersDensity(density)} />
                      <span>{density === "low" ? "Low" : density === "medium" ? "Medium" : density === "high" ? "High" : "Max"}</span>
                    </label>
                  ))}
                </fieldset>
              ) : null}
            </div>
            <button
              aria-checked={enabled}
              aria-describedby={`${id}-description`}
              aria-labelledby={`${id}-label`}
              className={`settings-model-toggle${enabled ? " is-enabled" : ""}`}
              disabled={!preferences.ready || preferences.saving}
              onClick={() => void setEnabled(!enabled)}
              role="switch"
              type="button"
            ><span /></button>
          </div>
        ))}
        {!preferences.ready && !preferences.error ? <p className="settings-models-empty">Loading chat settings…</p> : null}
        {preferences.error ? (
          <div className="settings-chat-error" role="alert">
            <p>{preferences.error}</p>
            <button className="settings-chat-retry" disabled={preferences.saving} onClick={() => void refreshChatPreferences()} type="button">Retry</button>
          </div>
        ) : null}
        {!matches.length && !showCompletion ? <p className="settings-models-empty">No chat settings match this search.</p> : null}
      </div>
    </section>
  );
}
