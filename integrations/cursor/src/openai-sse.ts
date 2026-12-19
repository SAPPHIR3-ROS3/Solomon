import type { ServerResponse } from "node:http";

export const JSON_RESPONSE_HEADERS: Record<string, string> = {
  "Content-Type": "application/json",
  "X-Content-Type-Options": "nosniff",
};

export const SSE_RESPONSE_HEADERS: Record<string, string> = {
  "Content-Type": "text/event-stream",
  "Cache-Control": "no-cache",
  Connection: "keep-alive",
  "X-Content-Type-Options": "nosniff",
};

export function sendJsonResponse(res: ServerResponse, statusCode: number, payload: unknown): void {
  if (res.headersSent || res.writableEnded || res.destroyed) {
    return;
  }
  res.writeHead(statusCode, JSON_RESPONSE_HEADERS);
  res.end(JSON.stringify(payload));
}

function ensureSSEHeaders(res: ServerResponse): void {
  if (!res.headersSent && !res.writableEnded && !res.destroyed) {
    res.writeHead(200, SSE_RESPONSE_HEADERS);
  }
}

export function writeSSE(res: ServerResponse, payload: unknown): boolean {
  if (res.writableEnded || res.destroyed) {
    return false;
  }
  ensureSSEHeaders(res);
  try {
    res.write(`data: ${JSON.stringify(payload)}\n\n`);
    return true;
  } catch {
    return false;
  }
}

export function finishSSE(res: ServerResponse): void {
  if (res.writableEnded || res.destroyed) {
    return;
  }
  ensureSSEHeaders(res);
  try {
    res.write("data: [DONE]\n\n");
    res.end();
  } catch {
  }
}

export function chunkDelta(
  id: string,
  model: string,
  delta: Record<string, unknown>,
  finishReason: string | null = null,
): Record<string, unknown> {
  return {
    id,
    object: "chat.completion.chunk",
    created: Math.floor(Date.now() / 1000),
    model,
    choices: [
      {
        index: 0,
        delta,
        finish_reason: finishReason,
      },
    ],
  };
}

export type OpenAIUsagePayload = {
  estimated?: boolean;
  reasoning_tokens_estimated?: boolean;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  prompt_tokens_details?: { cached_tokens: number };
  cache_creation_input_tokens?: number;
  completion_tokens_details?: { reasoning_tokens: number };
};

export function usageChunk(
  id: string,
  model: string,
  usage: OpenAIUsagePayload,
  proxyCorrection?: string,
): Record<string, unknown> {
  const chunk: Record<string, unknown> = {
    id,
    object: "chat.completion.chunk",
    created: Math.floor(Date.now() / 1000),
    model,
    choices: [{ index: 0, delta: {}, finish_reason: null }],
    usage,
  };
  const correction = proxyCorrection?.trim();
  if (correction) {
    chunk.solomon_proxy_correction = correction;
  }
  return chunk;
}
