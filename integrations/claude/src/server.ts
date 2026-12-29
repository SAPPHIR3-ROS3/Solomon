import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { timingSafeEqual } from "node:crypto";
import { normalizeMessages, type ChatMessage } from "./history.ts";
import { ClaudeRateLimitError } from "./rateLimit.ts";

import type { Usage } from "./usage.ts";
import { failureStatus } from "./failure.ts";
import type { QueueStatus } from "./gate.ts";

export type ToolDefinition = { type?: string; function?: { name?: string; description?: string; parameters?: unknown } };
export type Completion = { content: string; toolCalls: Array<{ id: string; name: string; arguments: string }>; finishReason: string; usage?: Usage; session?: string };
export type PlanUsage = { subscription_type: string | null; rate_limits_available: boolean; rate_limits: Record<string, unknown> | null };
export type Runner = {
  models(): Promise<string[]>;
  modelCatalog?(): Promise<Array<{ id: string; supported_reasoning_levels?: string[] }>>;
  planUsage?(): Promise<PlanUsage>;
  complete(input: { conversation?: string; session?: string; model: string; messages: ChatMessage[]; tools: ToolDefinition[]; reasoningEffort?: string; maxOutputTokens?: number; suggest?: boolean }, onDelta: (text: string) => void, signal: AbortSignal, onQueue?: (status: QueueStatus) => void): Promise<Completion>;
  endTurn?(conversation: string, reason: string): void;
  suggestion?(conversation: string): Promise<string>;
};

type CompletionRequest = { prompt_cache_key?: string; solomon_session?: string; solomon_suggestions?: boolean; reasoning_effort?: string; model?: string; messages?: ChatMessage[]; tools?: ToolDefinition[]; stream?: boolean; stream_options?: { include_usage?: boolean }; max_completion_tokens?: number };

function authorized(header: string | undefined, token: string): boolean {
  const value = Buffer.from(header || "");
  const expected = Buffer.from("Bearer " + token);
  return value.length === expected.length && timingSafeEqual(value, expected);
}

function send(res: ServerResponse, status: number, body: unknown) {
  const payload = JSON.stringify(body);
  res.writeHead(status, { "content-type": "application/json", "content-length": Buffer.byteLength(payload) });
  res.end(payload);
}

function writeDelta(res: ServerResponse, model: string, delta: unknown, finish: string | null, extra: Record<string, unknown> = {}) {
  res.write("data: " + JSON.stringify({ id: "chatcmpl-claude", object: "chat.completion.chunk", created: Math.floor(Date.now() / 1000), model, choices: [{ index: 0, delta, finish_reason: finish }], ...extra }) + "\n\n");
}

async function readBody(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of req) {
    const buffer = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk);
    size += buffer.length;
    if (size > 64_000_000) throw new Error("request is too large");
    chunks.push(buffer);
  }
  return Buffer.concat(chunks).toString("utf8");
}

export type SidecarOptions = { keepaliveMs?: number };

// The SDK yields whole assistant messages, so a long answer produces no delta for minutes;
// streaming requests open early and send empty chunks to stay within client header and idle timeouts.
const defaultKeepaliveMs = 10_000;

// Requests run concurrently: each chat has its own Claude process, so a title or a subagent
// never disturbs a chat that is waiting for Solomon's tool results.
export function createSidecar(token: string, runner: Runner, opts: SidecarOptions = {}) {
  const keepaliveMs = opts.keepaliveMs ?? defaultKeepaliveMs;
  return createServer((req, res) => {
    void handle(req, res, token, runner, keepaliveMs);
  });
}

async function handle(req: IncomingMessage, res: ServerResponse, token: string, runner: Runner, keepaliveMs: number) {
  let keepalive: ReturnType<typeof setTimeout> | undefined;
  try {
    if (!authorized(req.headers.authorization, token)) return send(res, 401, { error: { message: "unauthorized" } });
    const url = new URL(req.url || "/", "http://127.0.0.1");
    if (req.method === "GET" && url.pathname === "/health") return send(res, 200, { ok: true });
    if (req.method === "GET" && (url.pathname === "/v1/models" || url.pathname === "/models")) {
      const ids = await runner.models();
      return send(res, 200, { object: "list", data: runner.modelCatalog ? await runner.modelCatalog() : ids.map((id) => ({ id, object: "model" })) });
    }
    if (req.method === "GET" && url.pathname === "/v1/usage" && runner.planUsage) return send(res, 200, await runner.planUsage());
    if (req.method === "GET" && url.pathname === "/v1/conversations/suggestion" && runner.suggestion) {
      const conversation = url.searchParams.get("conversation");
      if (!conversation) return send(res, 400, { error: { message: "missing conversation" } });
      return send(res, 200, { suggestion: await runner.suggestion(conversation) });
    }
    if (req.method === "POST" && url.pathname === "/v1/conversations/end" && runner.endTurn) {
      const { conversation, reason } = JSON.parse(await readBody(req)) as { conversation?: string; reason?: string };
      if (!conversation) return send(res, 400, { error: { message: "missing conversation" } });
      runner.endTurn(conversation, reason || "finished");
      return send(res, 200, { ok: true });
    }
    if (req.method !== "POST" || (url.pathname !== "/v1/chat/completions" && url.pathname !== "/chat/completions")) return send(res, 404, { error: { message: "not found" } });
    const request = JSON.parse(await readBody(req)) as CompletionRequest;
    const controller = new AbortController();
    res.once("close", () => {
      if (!res.writableFinished) controller.abort();
    });
    if (res.destroyed) return;
    let streamed = false;
    const open = () => {
      if (streamed) return;
      res.writeHead(200, { "content-type": "text/event-stream", "cache-control": "no-cache" });
      streamed = true;
    };
    const maxOutputTokens = request.max_completion_tokens;
    if (maxOutputTokens !== undefined && (!Number.isSafeInteger(maxOutputTokens) || maxOutputTokens < 1)) return send(res, 400, { error: { message: "invalid max_completion_tokens" } });
    if (request.stream && keepaliveMs > 0) {
      const tick = () => {
        if (controller.signal.aborted || res.writableEnded) return;
        open();
        writeDelta(res, request.model || "claude", {}, null);
        keepalive = setTimeout(tick, keepaliveMs);
      };
      keepalive = setTimeout(tick, keepaliveMs);
    }
    const completion = await runner.complete({ conversation: request.prompt_cache_key, session: request.solomon_session, model: request.model || "", reasoningEffort: request.reasoning_effort, maxOutputTokens, suggest: request.solomon_suggestions === true, messages: normalizeMessages(request.messages || []), tools: request.tools || [] }, (text) => {
      if (controller.signal.aborted || !request.stream || !text) return;
      open();
      writeDelta(res, request.model || "claude", { content: text }, null);
    }, controller.signal, (status) => {
      if (controller.signal.aborted || !request.stream) return;
      open();
      writeDelta(res, request.model || "claude", {}, null, { solomon_queue: status });
    });
    clearTimeout(keepalive);
    if (controller.signal.aborted) return;
    const session = completion.session === undefined ? {} : { solomon_session: completion.session };
    const message = { role: "assistant", content: completion.content, tool_calls: completion.toolCalls.map((call) => ({ id: call.id, type: "function", function: { name: call.name, arguments: call.arguments } })) };
    const usage = completion.usage && {
      prompt_tokens: completion.usage.promptTokens,
      completion_tokens: completion.usage.completionTokens,
      total_tokens: completion.usage.completionTokens === undefined ? undefined : completion.usage.promptTokens + completion.usage.completionTokens,
      prompt_tokens_details: { cached_tokens: completion.usage.cachedTokens, cache_write_tokens: completion.usage.cacheWriteTokens },
      reference_cost_usd: completion.usage.referenceCostUSD,
    };
    if (!request.stream) return send(res, 200, { id: "chatcmpl-claude", object: "chat.completion", model: request.model || "claude", choices: [{ index: 0, message, finish_reason: completion.finishReason }], usage, ...session });
    if (!streamed) res.writeHead(200, { "content-type": "text/event-stream", "cache-control": "no-cache" });
    if (completion.toolCalls.length) writeDelta(res, request.model || "claude", { tool_calls: completion.toolCalls.map((call, index) => ({ index, id: call.id, type: "function", function: { name: call.name, arguments: call.arguments } })) }, null);
    writeDelta(res, request.model || "claude", {}, completion.finishReason, session);
    if (request.stream_options?.include_usage && usage) {
      res.write("data: " + JSON.stringify({ id: "chatcmpl-claude", object: "chat.completion.chunk", created: Math.floor(Date.now() / 1000), model: request.model || "claude", choices: [], usage }) + "\n\n");
    }
    res.end("data: [DONE]\n\n");
  } catch (error) {
    clearTimeout(keepalive);
    if (res.destroyed) return;
    if (error instanceof ClaudeRateLimitError) {
      const payload = { error: error.payload() };
      if (!res.headersSent) send(res, 429, payload);
      else res.end("data: " + JSON.stringify(payload) + "\n\n");
      return;
    }
    const message = error instanceof Error ? error.message : "Claude sidecar request failed";
    const status = failureStatus(message);
    if (!res.headersSent) send(res, status, { error: { message } });
    else res.end("data: " + JSON.stringify({ error: { message, code: status } }) + "\n\n");
  }
}
