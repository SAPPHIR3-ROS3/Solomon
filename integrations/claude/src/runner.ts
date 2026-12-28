import { randomUUID } from "node:crypto";
import { createSdkMcpServer, query, tool } from "@anthropic-ai/claude-agent-sdk";
import { z } from "zod";
import { nextAction, plainText, type Action, type Block, type ChatMessage, type ToolCall } from "./history.ts";
import { connectionFailure } from "./connection.ts";
import { ClaudeRateLimitError, isClaudeLimitNotice } from "./rateLimit.ts";
import { TurnUsage } from "./usage.ts";
import type { Completion, PlanUsage, ToolDefinition } from "./server.ts";

type Query = AsyncIterable<Record<string, any>> & { supportedModels(): Promise<Array<{ value: string; resolvedModel?: string; supportsEffort?: boolean; supportedEffortLevels?: string[] }>>; usage_EXPERIMENTAL_MAY_CHANGE_DO_NOT_RELY_ON_THIS_API_YET(opts: { skipBehaviors: boolean }): Promise<PlanUsage>; return(value?: unknown): Promise<unknown> };
type Event = { kind: "sdk"; message: Record<string, any> } | { kind: "tool"; call: ToolCall };

const maxSessions = 8;
const idleMs = 30 * 60 * 1000;
const admitTimeoutMs = 120 * 1000;

class PushStream<T> {
  private items: T[] = [];
  private waiters: Array<(result: IteratorResult<T>) => void> = [];
  private ended = false;
  push(value: T) {
    if (this.ended) return;
    const waiter = this.waiters.shift();
    if (waiter) waiter({ value, done: false });
    else this.items.push(value);
  }
  end() {
    this.ended = true;
    for (const waiter of this.waiters) waiter({ value: undefined as T, done: true });
    this.waiters = [];
  }
  next(): Promise<IteratorResult<T>> {
    const value = this.items.shift();
    if (value !== undefined) return Promise.resolve({ value, done: false });
    if (this.ended) return Promise.resolve({ value: undefined as T, done: true });
    return new Promise((resolve) => this.waiters.push(resolve));
  }
  [Symbol.asyncIterator]() { return this; }
  drainTools() {
    const calls: Array<{ kind: "tool"; call: { id: string; name: string; arguments: string } }> = [];
    const rest: Array<{ kind: "sdk"; message: Record<string, any> } | { kind: "tool"; call: { id: string; name: string; arguments: string } }> = [];
    for (const item of this.items) {
      if (item.kind === "tool") calls.push(item);
      else rest.push(item);
    }
    this.items = rest;
    return calls;
  }
}

function childEnv(): Record<string, string | undefined> {
  for (const key of ["ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL"]) {
    if (process.env[key]) throw new Error("Unset " + key + " before using the Claude subscription sidecar");
  }
  const env: Record<string, string | undefined> = { ...process.env, CLAUDE_AGENT_SDK_CLIENT_APP: "solomon-sidecar" };
  delete env.SOLOMON_CLAUDE_TOKEN;
  return env;
}

function schemaFor(parameters: unknown) {
  const record = parameters && typeof parameters === "object" ? parameters as { properties?: Record<string, { type?: string }>; required?: string[] } : {};
  const shape: Record<string, z.ZodType> = {};
  for (const [key, value] of Object.entries(record.properties || {})) {
    let field: z.ZodType = value?.type === "string" ? z.string() : value?.type === "number" || value?.type === "integer" ? z.number() : value?.type === "boolean" ? z.boolean() : z.unknown();
    if (!(record.required || []).includes(key)) field = field.optional();
    shape[key] = field;
  }
  return z.object(shape).passthrough();
}

function options(executable: string, model: string, system: string, abort: AbortController, effort?: string, maxOutputTokens?: number) {
  return {
    model: model || undefined,
    effort: ["low", "medium", "high", "xhigh", "max"].includes(effort ?? "") ? effort as "low" | "medium" | "high" | "xhigh" | "max" : undefined,
    cwd: process.env.SOLOMON_CLAUDE_CWD || process.cwd(),
    abortController: abort,
    tools: [] as string[],
    skills: [] as string[],
    settingSources: [] as Array<"user" | "project" | "local">,
    permissionMode: "default" as const,
    persistSession: false,
    pathToClaudeCodeExecutable: executable || undefined,
    systemPrompt: system ? { type: "preset" as const, preset: "claude_code" as const, append: system } : { type: "preset" as const, preset: "claude_code" as const },
    env: { ...childEnv(), ...(maxOutputTokens ? { CLAUDE_CODE_MAX_OUTPUT_TOKENS: String(maxOutputTokens) } : {}) },
    disallowedTools: ["Bash", "Read", "Edit", "Write", "Grep", "Glob", "WebFetch", "WebSearch", "Task", "Skill", "NotebookEdit"],
    canUseTool: async (name: string) => name.startsWith("mcp__solomon__") ? { behavior: "allow" as const } : { behavior: "deny" as const, message: "Solomon executes this tool" },
  };
}

export function user(prompt: Block[]) {
  const content = prompt.some((block) => block.type === "image") ? prompt : plainText(prompt);
  return { type: "user", message: { role: "user", content }, parent_tool_use_id: null };
}

export function toolContent(output: Block[]) {
  const content = output.map((block) => block.type === "text" ? { type: "text" as const, text: block.text } : { type: "image" as const, data: block.source.data, mimeType: block.source.media_type });
  return { content: content.length ? content : [{ type: "text" as const, text: "" }] };
}

// LiveSession is one official SDK conversation. Like the Cursor sidecar's per-request agents,
// sessions share no state, so title generation or a subagent never disturbs a chat that is
// waiting on Solomon's tool results.
export type PoolSession = {
  readonly model: string;
  readonly effort?: string;
  readonly maxOutputTokens?: number;
  accepted: ChatMessage[];
  produced: { content: string; tools: ToolCall[] } | null;
  busy: boolean;
  used: number;
  readonly awaitingTools: boolean;
  run(action: Action, tools: ToolDefinition[], onDelta: (text: string) => void, signal: AbortSignal): Promise<Completion>;
  close(): Promise<void>;
};

class LiveSession implements PoolSession {
  readonly model: string;
  readonly effort?: string;
  readonly maxOutputTokens?: number;
  accepted: ChatMessage[] = [];
  produced: { content: string; tools: ToolCall[] } | null = null;
  busy = false;
  used = Date.now();
  private executable: string;
  private live: Query | null = null;
  private input = new PushStream<Record<string, unknown>>();
  private abort = new AbortController();
  private events = new PushStream<Event>();
  private pending = new Map<string, (output: Block[]) => void>();
  private usage = new TurnUsage();
  constructor(executable: string, model: string, effort?: string, maxOutputTokens?: number) {
    this.maxOutputTokens = maxOutputTokens;
    this.effort = effort;
    this.executable = executable;
    this.model = model;
  }
  // awaitingTools is true while SDK tool callbacks wait for Solomon's results; closing the
  // session then would answer them with empty output and lose the round.
  get awaitingTools() { return this.pending.size > 0; }
  async run(action: Action, tools: ToolDefinition[], onDelta: (text: string) => void, signal: AbortSignal): Promise<Completion> {
    if (signal.aborted) throw new Error("Claude sidecar request cancelled");
    const abort = () => {
      this.abort.abort();
      this.events.end();
    };
    signal.addEventListener("abort", abort, { once: true });
    try {
      if (action.type === "reject") throw new Error(action.reason);
      if (action.type === "start") this.start(action.system, action.prompt, tools);
      if (action.type === "user") this.input.push(user(action.prompt));
      if (action.type === "tools") {
        for (const result of action.results) {
          const resolve = this.pending.get(result.id);
          if (!resolve) throw new Error("Claude sidecar has no matching live tool call");
          this.pending.delete(result.id);
          resolve(result.output);
        }
      }
      return await this.read(onDelta, signal);
    } finally {
      signal.removeEventListener("abort", abort);
    }
  }
  private start(system: string, prompt: Block[], tools: ToolDefinition[]) {
    const definitions = tools.flatMap((entry) => {
      const name = entry.function?.name || "";
      if (!name) return [];
      return [tool(name, entry.function?.description || name, schemaFor(entry.function?.parameters), async (args) => {
        const id = randomUUID();
        const output = await new Promise<Block[]>((resolve) => {
          this.pending.set(id, resolve);
          this.events.push({ kind: "tool", call: { id, name, arguments: JSON.stringify(args || {}) } });
        });
        return toolContent(output);
      })];
    });
    const live = query({ prompt: this.input as AsyncIterable<any>, options: { ...options(this.executable, this.model, system, this.abort, this.effort, this.maxOutputTokens), mcpServers: { solomon: createSdkMcpServer({ name: "solomon", tools: definitions }) } } }) as Query;
    this.live = live;
    void this.pump(live);
    this.input.push(user(prompt));
  }
  private async pump(live: Query) {
    try {
      for await (const message of live) this.events.push({ kind: "sdk", message: message as Record<string, any> });
    } catch (error) {
      if (!this.abort.signal.aborted) throw error;
    } finally {
      this.events.end();
    }
  }
  private async read(onDelta: (text: string) => void, signal: AbortSignal): Promise<Completion> {
    let content = "";
    let limitNotice: string | undefined;
    let resetsAt: number | undefined;
    const calls: ToolCall[] = [];
    while (true) {
      if (signal.aborted) throw new Error("Claude sidecar request cancelled");
      const event = await this.events.next();
      if (signal.aborted) throw new Error("Claude sidecar request cancelled");
      if (event.done) throw new Error("Claude sidecar session ended before a response");
      if (event.value.kind === "tool") {
        calls.push(event.value.call);
        await new Promise((resolve) => setTimeout(resolve, 100));
        if (signal.aborted) throw new Error("Claude sidecar request cancelled");
        for (const extra of this.events.drainTools()) calls.push(extra.call);
        return { content, toolCalls: calls, finishReason: "tool_calls", usage: this.usage.take() };
      }
      const message = event.value.message;
      const unreachable = connectionFailure(message);
      if (unreachable) throw unreachable;
      if (message.type === "rate_limit_event") {
        const info = message.rate_limit_info;
        resetsAt = info?.status === "rejected" && Number.isSafeInteger(info.resetsAt) && info.resetsAt > 0 ? info.resetsAt : undefined;
      }
      if (message.type === "assistant") {
        const blocks = message.message?.content || [];
        const assistantText = blocks.filter((block: { type: string }) => block.type === "text").map((block: { text: string }) => block.text).join("");
        if (message.error === "rate_limit" || isClaudeLimitNotice(assistantText)) {
          limitNotice = assistantText;
          continue;
        }
        this.usage.assistant(message.message?.id, message.message?.usage);
        for (const block of blocks) if (block.type === "text" && block.text) { content += block.text; onDelta(block.text); }
      }
      if (message.type === "result") {
        const result = String(message.result || "");
        if (limitNotice !== undefined || ((message.is_error || resetsAt !== undefined) && isClaudeLimitNotice(result))) {
          throw new ClaudeRateLimitError(limitNotice || result, resetsAt);
        }
        if (message.is_error || (message.subtype && message.subtype !== "success")) {
          const reason = result || "Claude sidecar request failed";
          throw new Error(/not logged in/i.test(reason) ? "Claude Sub is not logged in: run /connect and choose Claude Sub to sign in with the Claude CLI" : reason);
        }
        return { content, toolCalls: [], finishReason: message.subtype === "success" && message.stop_reason === "max_tokens" ? "length" : "stop", usage: this.usage.take(message) };
      }
    }
  }
  async close() {
    this.abort.abort();
    for (const resolve of this.pending.values()) resolve([]);
    this.pending.clear();
    this.input.end();
    if (this.live) await this.live.return().catch(() => undefined);
  }
}

export type RunnerOptions = {
  createSession?: (model: string, effort?: string, maxOutputTokens?: number) => PoolSession;
  admitTimeoutMs?: number;
};

export class ClaudeRunner {
  private executable: string;
  private sessions: PoolSession[] = [];
  private modelNames: string[] | null = null;
 private modelEntries: Array<{ id: string; supported_reasoning_levels?: string[] }> = [];
  private createSession: (model: string, effort?: string, maxOutputTokens?: number) => PoolSession;
  private admitTimeoutMs: number;
  private waiters: Array<() => void> = [];
  constructor(executable: string, opts: RunnerOptions = {}) {
    this.executable = executable;
    this.createSession = opts.createSession || ((model, effort, limit) => new LiveSession(executable, model, effort, limit));
    this.admitTimeoutMs = opts.admitTimeoutMs ?? admitTimeoutMs;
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
    const input = new PushStream<Record<string, unknown>>();
    const abort = new AbortController();
    const live = query({ prompt: input as AsyncIterable<any>, options: options(this.executable, "", "", abort) }) as Query;
    let timer: ReturnType<typeof setTimeout> | undefined;
    try {
      return await Promise.race([request(live), new Promise<never>((_, reject) => { timer = setTimeout(() => reject(new Error(timeout)), 30000); })]);
    } finally {
      clearTimeout(timer);
      abort.abort();
      input.end();
      await live.return();
    }
  }
  async modelCatalog() {
    await this.models();
    return this.modelEntries;
  }
  async complete(input: { model: string; messages: ChatMessage[]; tools: ToolDefinition[]; reasoningEffort?: string; maxOutputTokens?: number }, onDelta: (text: string) => void, signal: AbortSignal): Promise<Completion> {
    const deadline = Date.now() + this.admitTimeoutMs;
    if (signal.aborted) throw new Error("Claude sidecar request cancelled");
    let claim = this.claim(input);
    while (!claim) {
      if (Date.now() >= deadline) throw new Error("Claude sidecar is at capacity: " + maxSessions + " conversations are running or waiting on tool results");
      await this.changed(deadline, signal);
      if (signal.aborted) throw new Error("Claude sidecar request cancelled");
      claim = this.claim(input);
    }
    const { session, action } = claim;
    try {
      const completion = await session.run(action, input.tools, onDelta, signal);
      session.accepted = input.messages;
      session.produced = { content: completion.content, tools: completion.toolCalls };
      return completion;
    } catch (error) {
      await this.drop(session);
      throw error;
    } finally {
      session.busy = false;
      session.used = Date.now();
      this.notify();
    }
  }
  async close() {
    await Promise.all(this.sessions.map((session) => this.drop(session)));
  }
  // claim matches and reserves a session synchronously, so concurrent requests never share one
  // and the pool never exceeds maxSessions. It reuses the session whose history the request
  // extends before evicting anything, and only evicts sessions that are neither running nor
  // waiting on tool results. It returns null when the request has to wait for a free slot.
  private claim(input: { model: string; messages: ChatMessage[]; reasoningEffort?: string; maxOutputTokens?: number }): { session: PoolSession; action: Action } | null {
    const now = Date.now();
    for (const session of this.sessions.filter((entry) => !entry.busy && !entry.awaitingTools && now - entry.used > idleMs)) void this.drop(session);
    for (const session of this.sessions) {
      if (session.busy || session.model !== input.model || session.effort !== input.reasoningEffort || session.maxOutputTokens !== input.maxOutputTokens) continue;
      const action = nextAction(session.accepted, session.produced, input.messages);
      if (action.type !== "reject") {
        session.busy = true;
        return { session, action };
      }
    }
    const action = nextAction([], null, input.messages);
    if (action.type === "reject") throw new Error(action.reason);
    if (this.sessions.length >= maxSessions) {
      const victim = this.sessions.filter((entry) => !entry.busy && !entry.awaitingTools).sort((left, right) => left.used - right.used)[0];
      if (!victim) return null;
      void this.drop(victim);
    }
    const session = this.createSession(input.model, input.reasoningEffort, input.maxOutputTokens);
    session.busy = true;
    this.sessions.push(session);
    return { session, action };
  }
  // Resolves on a pool change, the deadline, or cancellation, whichever comes first.
  private changed(deadline: number, signal: AbortSignal) {
    return new Promise<void>((resolve) => {
      const wake = () => {
        clearTimeout(timer);
        signal.removeEventListener("abort", wake);
        this.waiters = this.waiters.filter((waiter) => waiter !== wake);
        resolve();
      };
      const timer = setTimeout(wake, Math.max(0, deadline - Date.now()));
      signal.addEventListener("abort", wake, { once: true });
      this.waiters.push(wake);
    });
  }
  private notify() {
    const waiters = this.waiters;
    this.waiters = [];
    for (const wake of waiters) wake();
  }
  // drop removes the session synchronously, so callers can free its slot without awaiting the CLI.
  private async drop(session: PoolSession) {
    if (!this.sessions.includes(session)) return;
    this.sessions = this.sessions.filter((entry) => entry !== session);
    this.notify();
    await session.close();
  }
}
