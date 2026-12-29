import { query } from "@anthropic-ai/claude-agent-sdk";
import { Chats, idleMs, type CompletionInput } from "./chats.ts";
import { Gate, type QueueStatus } from "./gate.ts";
import { assertSupported } from "./history.ts";
import { PromptInput } from "./input.ts";
import { log, reasonOf, shortID } from "./log.ts";
import { options } from "./options.ts";
import { SystemGauge, type Gauge } from "./resources.ts";
import type { Completion, PlanUsage } from "./server.ts";
import { ClaudeSession, type OpenSession, type Query } from "./session.ts";

const sampleMs = 2000;

export type RunnerOptions = { open?: OpenSession; gauge?: Gauge; sampleMs?: number; idleMs?: number };

export class ClaudeRunner {
  private executable: string;
  private chats: Chats;
  private gate: Gate;
  private closing = new AbortController();
  private modelNames: string[] | null = null;
  private modelEntries: Array<{ id: string; supported_reasoning_levels?: string[] }> = [];
  constructor(executable: string, opts: RunnerOptions = {}) {
    this.executable = executable;
    const open: OpenSession = opts.open ?? ((setup, onExit) => new ClaudeSession(executable, setup, onExit));
    this.gate = new Gate(opts.gauge ?? new SystemGauge(), opts.sampleMs ?? sampleMs, { count: () => this.chats.idle, evict: () => this.chats.evict() });
    this.chats = new Chats(open, () => this.gate.overloaded(), opts.idleMs ?? idleMs);
  }
  async models(): Promise<string[]> {
    if (this.modelNames) return this.modelNames;
    const models = await this.ask("Claude model discovery timed out", (live) => live.supportedModels());
    // The newest models are listed only as aliases ("opus", "sonnet"); their concrete IDs live in resolvedModel.
    this.modelEntries = models.map((model) => ({ id: model.resolvedModel || model.value, supported_reasoning_levels: model.supportedEffortLevels ?? (model.supportsEffort === false ? [] : undefined) }));
    this.modelNames = [...new Set(models.map((model) => model.resolvedModel || model.value).filter(Boolean))];
    return this.modelNames;
  }
  async planUsage(): Promise<PlanUsage> {
    const usage = await this.ask("Claude usage timed out", (live) => live.usage_EXPERIMENTAL_MAY_CHANGE_DO_NOT_RELY_ON_THIS_API_YET({ skipBehaviors: true }));
    return { subscription_type: usage.subscription_type, rate_limits_available: usage.rate_limits_available, rate_limits: usage.rate_limits };
  }
  private async ask<T>(timeout: string, request: (live: Query) => Promise<T>): Promise<T> {
    const prompt = new PromptInput();
    const abort = new AbortController();
    const live = query({ prompt, options: options(this.executable, "", "", abort) }) as Query;
    let timer: ReturnType<typeof setTimeout> | undefined;
    try {
      return await Promise.race([request(live), new Promise<never>((_, reject) => { timer = setTimeout(() => reject(new Error(timeout)), 30000); })]);
    } finally {
      clearTimeout(timer);
      abort.abort();
      prompt.end();
      await live.return();
    }
  }
  async modelCatalog() {
    await this.models();
    return this.modelEntries;
  }
  async complete(input: CompletionInput, onDelta: (text: string) => void, caller: AbortSignal, onQueue: (status: QueueStatus) => void = () => {}): Promise<Completion> {
    assertSupported(input.messages);
    const signal = AbortSignal.any([caller, this.closing.signal]);
    const release = this.chats.reserve(input);
    const slot = await this.gate.enter(input.conversation, onQueue, signal).catch((error) => {
      release();
      throw error;
    });
    try {
      return await this.chats.answer(input, onDelta, signal, slot.started);
    } catch (error) {
      if (!signal.aborted) log("error", "request failed", { chat: shortID(input.conversation), error: reasonOf(error) });
      throw error;
    } finally {
      slot.leave();
    }
  }
  endTurn(conversation: string, reason: string) {
    this.chats.endTurn(conversation, reason);
  }
  suggestion(conversation: string) {
    return this.chats.suggestion(conversation);
  }
  refresh() {
    return this.gate.refresh();
  }
  async close() {
    this.gate.close();
    this.closing.abort();
    await this.chats.close();
  }
}
