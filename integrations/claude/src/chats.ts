import { continuation, markOf, replay, resumption, systemPrompt, type ChatMessage, type Mark, type Step } from "./history.ts";
import { log, reasonOf, shortID, type Level } from "./log.ts";
import type { Completion, ToolDefinition } from "./server.ts";
import { ResumeError, type OpenSession, type Session } from "./session.ts";
import { decodeSnapshot, encodeSnapshot, type Snapshot } from "./snapshot.ts";

export const idleMs = 60_000;

export type CompletionInput = { conversation?: string; session?: string; model: string; messages: ChatMessage[]; tools: ToolDefinition[]; reasoningEffort?: string; maxOutputTokens?: number; suggest?: boolean };

type State = "answering" | "waiting for tools" | "idle" | "reserved" | "closed";
type Chat = { id?: string; setup: string; session: Session; state: State; openedAt: number; mark?: Mark; timer?: ReturnType<typeof setTimeout>; closed?: Promise<void> };
type Request = { input: CompletionInput; onDelta: (text: string) => void; signal: AbortSignal; started: () => void };

function setupOf(input: CompletionInput): string {
  return JSON.stringify([input.model, input.reasoningEffort, input.maxOutputTokens, systemPrompt(input.messages), input.tools]);
}

export class Chats {
  private chats = new Map<string, Chat>();
  private closing = new Set<Promise<void>>();
  private open: OpenSession;
  private overloaded: () => boolean;
  private idleMs: number;
  constructor(open: OpenSession, overloaded: () => boolean, idle: number) {
    this.open = open;
    this.overloaded = overloaded;
    this.idleMs = idle;
  }

  get idle(): number {
    return [...this.chats.values()].filter((chat) => chat.state === "idle").length;
  }

  // A reserved process outlives its idle time while its next request is still queued.
  reserve(input: CompletionInput): () => void {
    const chat = this.held(input);
    if (chat?.state !== "idle") return () => undefined;
    clearTimeout(chat.timer);
    chat.state = "reserved";
    return () => {
      if (chat.state === "reserved") this.rest(chat);
    };
  }

  async answer(input: CompletionInput, onDelta: (text: string) => void, signal: AbortSignal, started: () => void): Promise<Completion> {
    const request: Request = { input, onDelta, signal, started };
    for (let chat = this.held(input); chat; chat = this.held(input)) {
      const reason = this.mismatch(chat, input);
      const step = reason ? null : continuation(chat.mark!, input.messages);
      if (step) return this.ask(chat, step, request);
      await this.retire(chat, reason || "the chat history changed");
    }
    if (signal.aborted) throw new Error("Claude sidecar request cancelled");
    const saved = decodeSnapshot(input.session ?? "");
    const prompt = saved && resumption(saved, input.messages);
    if (prompt) {
      try {
        return await this.ask(this.start(input, saved, "saved session"), { prompt, results: [] }, request);
      } catch (error) {
        if (!(error instanceof ResumeError) || signal.aborted) throw error;
        await this.held(input)?.closed;
      }
    }
    const replayed = input.messages.some((message) => message.role === "assistant");
    const source = !replayed ? "new chat" : prompt ? "replayed text: the saved session is unreadable" : saved ? "replayed text: the chat history changed" : "replayed text: no saved session";
    return this.ask(this.start(input, null, source), { prompt: replay(input.messages), results: [] }, request);
  }

  endTurn(conversation: string, reason: string) {
    const chat = this.chats.get(conversation);
    log("info", "turn ended", { chat: shortID(conversation), reason, process: chat?.state ?? "none" });
    if (chat?.state === "waiting for tools") this.rest(chat);
  }

  async suggestion(conversation: string): Promise<string> {
    const chat = this.chats.get(conversation);
    return chat?.state === "idle" ? chat.session.suggestion() : "";
  }

  evict() {
    for (const chat of this.chats.values()) if (chat.state === "idle") void this.retire(chat, "CPU or memory above 80%");
  }

  async close() {
    for (const chat of this.chats.values()) void this.retire(chat, "Solomon is closing");
    await Promise.all(this.closing);
  }

  private held(input: CompletionInput): Chat | undefined {
    return input.session !== undefined && input.conversation ? this.chats.get(input.conversation) : undefined;
  }

  private mismatch(chat: Chat, input: CompletionInput): string {
    if (chat.state === "closed") return "closing";
    if (chat.state === "answering") return "replaced by a newer request";
    return chat.setup === setupOf(input) ? "" : "the model, instructions or tools changed";
  }

  private start(input: CompletionInput, saved: Snapshot | null, source: string): Chat {
    const save = input.session !== undefined && Boolean(input.conversation);
    const setup = { model: input.model, effort: input.reasoningEffort, maxOutputTokens: input.maxOutputTokens, system: systemPrompt(input.messages), tools: input.tools, saved, save, suggest: save && input.suggest };
    const session = this.open(setup, (error) => void this.retire(chat, "Claude process failed", error));
    const chat: Chat = { id: save ? input.conversation : undefined, setup: setupOf(input), session, state: "answering", openedAt: Date.now() };
    const previous = this.held(input);
    if (previous) void this.retire(previous, "replaced by a newer request");
    if (chat.id) this.chats.set(chat.id, chat);
    log("info", "process opened", { chat: shortID(input.conversation), model: input.model, source });
    return chat;
  }

  private async ask(chat: Chat, step: Step, { input, onDelta, signal, started }: Request): Promise<Completion> {
    clearTimeout(chat.timer);
    chat.state = "answering";
    const cancel = () => void this.retire(chat, "request cancelled");
    signal.addEventListener("abort", cancel, { once: true });
    try {
      if (signal.aborted) throw new Error("Claude sidecar request cancelled");
      const completion = await chat.session.ask(step, onDelta, started);
      if (!chat.id) {
        void this.retire(chat, "answered");
        return completion;
      }
      chat.mark = markOf(input.messages, completion);
      if (completion.toolCalls.length) {
        this.settle(chat, "waiting for tools");
        log("info", "waiting for tools", { chat: shortID(chat.id), calls: completion.toolCalls.map((call) => call.name) });
        return completion;
      }
      const snapshot = await chat.session.snapshot();
      if (snapshot) completion.session = encodeSnapshot({ ...snapshot, ...chat.mark }) || undefined;
      else log("warning", "session not saved", { chat: shortID(chat.id) });
      this.rest(chat);
      return completion;
    } catch (error) {
      const unreadable = error instanceof ResumeError && !signal.aborted;
      void this.retire(chat, signal.aborted ? "request cancelled" : unreadable ? "saved session not resumed" : "request failed", unreadable ? error : undefined);
      throw error;
    } finally {
      signal.removeEventListener("abort", cancel);
    }
  }

  private settle(chat: Chat, state: State): boolean {
    if (chat.state === "closed") return false;
    chat.state = state;
    return true;
  }

  private rest(chat: Chat) {
    if (!this.settle(chat, "idle")) return;
    if (this.overloaded()) {
      void this.retire(chat, "CPU or memory above 80%");
      return;
    }
    chat.timer = setTimeout(() => void this.retire(chat, "idle for " + this.idleMs / 1000 + " seconds"), this.idleMs);
    chat.timer.unref();
  }

  private retire(chat: Chat, reason: string, error?: unknown): Promise<void> {
    if (chat.closed) return chat.closed;
    clearTimeout(chat.timer);
    const level: Level = error === undefined ? "info" : error instanceof ResumeError ? "warning" : "error";
    log(level, "process closed", { chat: shortID(chat.id), reason, state: chat.state, open_ms: Date.now() - chat.openedAt, ...(error === undefined ? {} : { error: reasonOf(error) }) });
    chat.state = "closed";
    chat.closed = chat.session.close().catch((failure) => log("error", "process not closed cleanly", { chat: shortID(chat.id), error: reasonOf(failure) })).then(() => {
      if (chat.id && this.chats.get(chat.id) === chat) this.chats.delete(chat.id);
      this.closing.delete(chat.closed!);
    });
    this.closing.add(chat.closed);
    return chat.closed;
  }
}
