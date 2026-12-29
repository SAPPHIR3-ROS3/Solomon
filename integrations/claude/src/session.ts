import { spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { query, type SpawnedProcess, type SpawnOptions } from "@anthropic-ai/claude-agent-sdk";
import type { Block, Step } from "./history.ts";
import { PromptInput } from "./input.ts";
import { options, toolServer, user, workingDirectory } from "./options.ts";
import { RoundReader } from "./reader.ts";
import type { Completion, PlanUsage, ToolDefinition } from "./server.ts";
import { newSessionID, SessionFile, type SavedSession } from "./snapshot.ts";
import { totalCost } from "./usage.ts";

export type Query = AsyncIterable<Record<string, any>> & { supportedModels(): Promise<Array<{ value: string; resolvedModel?: string; supportsEffort?: boolean; supportedEffortLevels?: string[] }>>; usage_EXPERIMENTAL_MAY_CHANGE_DO_NOT_RELY_ON_THIS_API_YET(opts: { skipBehaviors: boolean }): Promise<PlanUsage>; return(value?: unknown): Promise<unknown> };
export type SessionSetup = {
  model: string;
  effort?: string;
  maxOutputTokens?: number;
  system: string;
  tools: ToolDefinition[];
  saved: SavedSession | null;
  save: boolean;
  suggest?: boolean;
};
export type Session = {
  ask(step: Step, onDelta: (text: string) => void, started: () => void): Promise<Completion>;
  snapshot(): Promise<SavedSession | null>;
  // Resolves with the prompt that Claude expects next, or "" once none can arrive.
  suggestion(): Promise<string>;
  close(): Promise<void>;
};
export type OpenSession = (setup: SessionSetup, onExit: (error: Error) => void) => Session;

export class ResumeError extends Error {}

type Round = { reader: RoundReader; started: () => void; resolve: (completion: Completion) => void; reject: (error: Error) => void };
type PendingCall = { answer: Promise<Block[]>; resolve: (output: Block[]) => void; running: boolean };

export class ClaudeSession implements Session {
  private setup: SessionSetup;
  private onExit: (error: Error) => void;
  private input = new PromptInput();
  private abort = new AbortController();
  private calls = new Map<string, PendingCall>();
  private names = new Map<string, string>();
  private round: Round | undefined;
  private backlog: Array<Record<string, any>> = [];
  private live: Query | undefined;
  private file: SessionFile | null = null;
  private id: string;
  private child: ChildProcess | undefined;
  private answerID: string | undefined;
  private cost = 0;
  private answered = false;
  private idle = false;
  private closing: Promise<void> | undefined;
  private failure: Error | undefined;
  private predicted = Promise.withResolvers<string>();
  private pump: Promise<void>;
  constructor(executable: string, setup: SessionSetup, onExit: (error: Error) => void) {
    this.setup = setup;
    this.onExit = onExit;
    this.id = setup.saved?.id ?? newSessionID();
    this.pump = this.run(executable).then(() => new Error("Claude process ended before a response"), (error) => error instanceof Error ? error : new Error(String(error))).then((error) => this.ended(error));
  }

  async ask(step: Step, onDelta: (text: string) => void, started: () => void): Promise<Completion> {
    if (this.closing) throw new Error("Claude sidecar request cancelled");
    if (this.failure) throw this.failure;
    this.idle = false;
    this.predicted.resolve("");
    this.predicted = Promise.withResolvers<string>();
    const reader = new RoundReader(this.names, onDelta);
    const completion = new Promise<Completion>((resolve, reject) => { this.round = { reader, started, resolve, reject }; });
    completion.catch(() => undefined);
    if (step.prompt.length || !step.results.length) await this.input.push(user(step.prompt));
    for (const { id, output } of step.results) this.call(id).resolve(output);
    const waiting = this.backlog;
    this.backlog = [];
    for (const message of waiting) this.receive(message);
    return completion;
  }

  async snapshot(): Promise<SavedSession | null> {
    if (!this.file) return null;
    const transcript = await this.file.read(this.id);
    return this.answerID && transcript.includes(this.answerID) ? { id: this.id, transcript } : null;
  }

  suggestion(): Promise<string> {
    return this.predicted.promise;
  }

  close(): Promise<void> {
    this.predicted.resolve("");
    this.closing ??= this.shutdown();
    return this.closing;
  }

  private async shutdown() {
    this.settle((round) => round.reject(new Error("Claude sidecar request cancelled")));
    await this.kill();
    this.abort.abort();
    this.input.end();
    await this.live?.return().catch(() => undefined);
    await this.pump;
    if (this.file) await this.file.remove(this.id);
  }

  // The SDK lets the CLI go on for seconds after an abort, long enough to write an answer that
  // was cancelled into the transcript that the next process resumes.
  private async kill() {
    const { child } = this;
    if (child?.pid === undefined || child.exitCode !== null || child.signalCode !== null) return;
    const exited = once(child, "exit");
    child.kill("SIGKILL");
    await exited;
  }

  private spawn({ command, args, cwd, env, signal }: SpawnOptions): SpawnedProcess {
    if (this.closing) throw new Error("Claude sidecar request cancelled");
    const child = spawn(command, args, { cwd, env, signal, stdio: ["pipe", "pipe", "pipe"], windowsHide: true });
    child.stderr.on("data", (text) => process.stderr.write(text));
    this.child = child;
    return child;
  }

  private async run(executable: string) {
    const { setup } = this;
    if (setup.save) this.file = await SessionFile.in(workingDirectory());
    if (setup.saved) {
      if (!this.file) throw new Error("the working directory path is too long");
      await this.file.write(setup.saved.id, setup.saved.transcript);
    }
    if (this.closing) return;
    const { names, server } = toolServer(setup.tools, (id) => this.running(id));
    for (const [sdkName, name] of names) this.names.set(sdkName, name);
    this.live = query({
      prompt: this.input,
      options: {
        ...options(executable, setup.model, setup.system, this.abort, setup.effort, setup.maxOutputTokens),
        includePartialMessages: true,
        maxTurns: setup.save ? undefined : 1,
        mcpServers: { solomon: server },
        persistSession: this.file !== null,
        promptSuggestions: setup.suggest,
        ...(setup.saved ? { resume: this.id } : { sessionId: this.id }),
        spawnClaudeCodeProcess: (request) => this.spawn(request),
      },
    }) as Query;
    for await (const message of this.live) this.receive(message);
  }

  private receive(message: Record<string, any>) {
    if (this.idle) {
      if (message.type === "prompt_suggestion") this.predicted.resolve(String(message.suggestion ?? ""));
      if (message.event?.type === "message_start") this.onExit(new Error("Claude continued without a request"));
      return;
    }
    if (!this.round) {
      this.backlog.push(message);
      return;
    }
    this.round.started();
    this.advance((reader) => reader.read(message), message);
    for (const [id, call] of this.calls) if (call.running) this.advance((reader) => reader.running(id));
  }

  private advance(next: (reader: RoundReader) => Completion | null, message?: Record<string, any>) {
    const reader = this.round?.reader;
    if (!reader) return;
    try {
      const completion = next(reader);
      if (!completion) return;
      if (message?.type === "result") {
        const cost = totalCost(message);
        if (cost !== undefined && cost >= this.cost && completion.usage) completion.usage.referenceCostUSD = cost - this.cost;
        this.cost = cost ?? this.cost;
      }
      this.answered = true;
      this.idle = !completion.toolCalls.length;
      this.answerID = reader.answerID;
      this.settle((round) => round.resolve(completion));
    } catch (error) {
      this.fail(error instanceof Error ? error : new Error(String(error)));
    }
  }

  private call(id: string): PendingCall {
    let call = this.calls.get(id);
    if (!call) {
      const { promise, resolve } = Promise.withResolvers<Block[]>();
      call = { answer: promise, resolve, running: false };
      this.calls.set(id, call);
    }
    return call;
  }

  private async running(id: string): Promise<Block[]> {
    const call = this.call(id);
    call.running = true;
    this.advance((reader) => reader.running(id));
    const output = await call.answer;
    this.calls.delete(id);
    return output;
  }

  private settle(finish: (round: Round) => void) {
    const round = this.round;
    this.round = undefined;
    if (round) finish(round);
  }

  private fail(error: Error) {
    this.settle((round) => round.reject(this.setup.saved && !this.answered && !this.closing && round.reader.resumable ? new ResumeError(error.message) : error));
  }

  private ended(error: Error) {
    if (this.closing) return;
    this.failure = error;
    this.predicted.resolve("");
    this.input.end();
    if (this.round) this.fail(error);
    else this.onExit(error);
  }
}
