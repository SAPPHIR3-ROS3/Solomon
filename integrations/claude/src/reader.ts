import { connectionFailure } from "./connection.ts";
import type { ToolCall } from "./history.ts";
import { ClaudeRateLimitError, isClaudeLimitNotice } from "./rateLimit.ts";
import type { Completion } from "./server.ts";
import { RequestUsage } from "./usage.ts";

export class RoundReader {
  answerID: string | undefined;
  private content = "";
  private calls = new Map<string, ToolCall>();
  private usage = new RequestUsage();
  private streaming = false;
  private limitNotice: string | undefined;
  private resetsAt: number | undefined;
  private answered = false;
  private invalid = false;
  private names: Map<string, string>;
  private onDelta: (text: string) => void;
  constructor(names: Map<string, string>, onDelta: (text: string) => void) {
    this.names = names;
    this.onDelta = onDelta;
  }

  get resumable() { return !this.content && !this.calls.size && this.limitNotice === undefined && (!this.answered || this.invalid); }

  read(message: Record<string, any>): Completion | null {
    const unreachable = connectionFailure(message);
    if (unreachable) {
      this.answered = true;
      throw unreachable;
    }
    if (message.type === "rate_limit_event") {
      const info = message.rate_limit_info;
      this.resetsAt = info?.status === "rejected" && Number.isSafeInteger(info.resetsAt) && info.resetsAt > 0 ? info.resetsAt : undefined;
    }
    if (message.type === "stream_event") return this.stream(message.event);
    if (message.type === "assistant") this.assistant(message);
    return message.type === "result" ? this.result(message) : null;
  }

  // A call that runs outside a streamed message comes from the CLI's non-streaming fallback.
  running(id: string): Completion | null {
    return !this.streaming && this.calls.has(id) ? this.toolCalls() : null;
  }

  private stream(event: Record<string, any>): Completion | null {
    if (event.type === "message_start") {
      this.streaming = true;
      this.usage.update(event.message?.usage);
    }
    if (event.type === "message_delta") this.usage.update(event.usage);
    if (event.type !== "message_stop") return null;
    this.streaming = false;
    this.usage.finishMessage();
    return this.calls.size ? this.toolCalls() : null;
  }

  private assistant(message: Record<string, any>) {
    const blocks: Array<Record<string, any>> = message.message?.content || [];
    const text = blocks.filter((block) => block.type === "text").map((block) => block.text).join("");
    this.answered = true;
    if (message.error === "rate_limit" || isClaudeLimitNotice(text)) {
      this.limitNotice = text;
      return;
    }
    if (message.error) {
      this.invalid = message.error === "invalid_request";
      return;
    }
    this.answerID = message.message?.id;
    for (const block of blocks) {
      if (block.type === "text" && block.text) {
        this.content += block.text;
        this.onDelta(block.text);
      }
      const name = block.type === "tool_use" ? this.names.get(block.name) : undefined;
      if (name) this.calls.set(block.id, { id: block.id, name, arguments: JSON.stringify(block.input || {}) });
    }
  }

  private toolCalls(): Completion {
    return { content: this.content, toolCalls: [...this.calls.values()], finishReason: "tool_calls", usage: this.usage.total() };
  }

  private result(message: Record<string, any>): Completion {
    const text = String(message.result || "");
    if (this.limitNotice !== undefined || ((message.is_error || this.resetsAt !== undefined) && isClaudeLimitNotice(text))) {
      throw new ClaudeRateLimitError(this.limitNotice || text, this.resetsAt);
    }
    if (message.is_error || (message.subtype && message.subtype !== "success")) {
      const reason = text || message.errors?.[0] || "Claude sidecar request failed";
      throw new Error(/not logged in/i.test(reason) ? "Claude Sub is not logged in: run /connect and choose Claude Sub to sign in with the Claude CLI" : reason);
    }
    return { content: this.content, toolCalls: [], finishReason: message.stop_reason === "max_tokens" ? "length" : "stop", usage: this.usage.total(message) };
  }
}
