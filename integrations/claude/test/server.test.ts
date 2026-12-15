import assert from "node:assert/strict";
import { once } from "node:events";
import test from "node:test";
import { createSidecar, type Runner } from "../src/server.ts";
import { ClaudeRateLimitError, isClaudeLimitNotice } from "../src/rateLimit.ts";

function runner(): Runner {
  const seen: string[][] = [];
  return {
    async models() { return ["claude-sonnet-5"]; },
    async complete(input, onDelta) {
      seen.push(input.messages.map((message) => message.role));
      if (input.messages.at(-1)?.content === "tool") {
        return { content: "", toolCalls: [{ id: "call-1", name: "search", arguments: "{}" }], finishReason: "tool_calls", usage: { promptTokens: 1, completionTokens: 1 } };
      }
      onDelta("ok");
      return { content: "ok", toolCalls: [], finishReason: "stop", usage: { promptTokens: 2, completionTokens: 1 } };
    },
  };
}

async function request(port: number, token: string, path: string, body?: unknown) {
  const response = await fetch("http://127.0.0.1:" + port + path, { method: body ? "POST" : "GET", headers: { authorization: "Bearer " + token, "content-type": "application/json" }, body: body ? JSON.stringify(body) : undefined });
  return { status: response.status, text: await response.text() };
}

test("Claude limits use HTTP 429 or an SSE error after the first delta", async () => {
  const notice = "You've hit your 5-hour limit · resets 9:20pm (Europe/Rome)";
  const reset = 1797366000;
  assert.equal(isClaudeLimitNotice(notice), true);
  assert.equal(isClaudeLimitNotice("You've hit your 5-hour limit for this exercise."), false);
  const server = createSidecar("secret", {
    async models() { return []; },
    async complete(input, onDelta) {
      if (input.model === "partial") onDelta("first delta");
      throw new ClaudeRateLimitError(notice, reset);
    },
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    assert.ok(address && typeof address !== "string");
    const payload = JSON.stringify({ error: { type: "rate_limit_error", message: notice, resets_at: reset } });
    const failed = await request(address.port, "secret", "/v1/chat/completions", { stream: true });
    assert.deepEqual(failed, { status: 429, text: payload });
    const partial = await request(address.port, "secret", "/v1/chat/completions", { model: "partial", stream: true });
    assert.equal(partial.status, 200);
    assert.match(partial.text, /first delta/);
    assert.ok(partial.text.endsWith("data: " + payload + "\n\n"));
  } finally {
    server.close();
    await once(server, "close");
  }
});

test("sidecar authenticates health, models and streaming completions", async () => {
  const server = createSidecar("secret", runner());
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("no port");
    assert.equal((await request(address.port, "wrong", "/health")).status, 401);
    assert.equal((await request(address.port, "secret", "/health")).text, JSON.stringify({ ok: true }));
    assert.match((await request(address.port, "secret", "/v1/models")).text, /claude-sonnet-5/);
    const streamed = await request(address.port, "secret", "/v1/chat/completions", { model: "claude-sonnet-5", stream: true, messages: [{ role: "user", content: "Hi" }] });
    assert.equal(streamed.status, 200);
    assert.match(streamed.text, /ok/);
    assert.match(streamed.text, /\[DONE\]/);
  } finally {
    server.close();
    await once(server, "close");
  }
});

test("a fresh request is served while another completion is still open", async () => {
  let release = () => {};
  const blocked = new Promise<void>((resolve) => { release = resolve; });
  const server = createSidecar("secret", {
    async models() { return []; },
    async complete(input) {
      if (input.messages.at(-1)?.content === "slow") await blocked;
      return { content: String(input.messages.at(-1)?.content), toolCalls: [], finishReason: "stop", usage: { promptTokens: 1, completionTokens: 1 } };
    },
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("no port");
    const slow = request(address.port, "secret", "/v1/chat/completions", { model: "m", messages: [{ role: "user", content: "slow" }] });
    const title = await request(address.port, "secret", "/v1/chat/completions", { model: "m", messages: [{ role: "user", content: "title" }] });
    assert.match(title.text, /"content":"title"/);
    release();
    assert.match((await slow).text, /"content":"slow"/);
  } finally {
    server.close();
    await once(server, "close");
  }
});

test("disconnecting after the first delta aborts the active Claude request", { timeout: 5000 }, async () => {
  const { promise: canceled, resolve: confirmAbort } = Promise.withResolvers<void>();
  const server = createSidecar("secret", {
    async models() { return []; },
    async complete(_input, onDelta, signal) {
      onDelta("first delta");
      await new Promise<void>((resolve) => signal.addEventListener("abort", () => resolve(), { once: true }));
      confirmAbort();
      signal.throwIfAborted();
      throw new Error("Claude request was not aborted");
    },
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const controller = new AbortController();
  try {
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("no port");
    const response = await fetch("http://127.0.0.1:" + address.port + "/v1/chat/completions", {
      method: "POST",
      headers: { authorization: "Bearer secret", "content-type": "application/json" },
      body: JSON.stringify({ model: "m", stream: true, messages: [{ role: "user", content: "stop" }] }),
      signal: controller.signal,
    });
    const first = await response.body?.getReader().read();
    assert.match(new TextDecoder().decode(first?.value), /first delta/);
    controller.abort();
    await canceled;
  } finally {
    controller.abort();
    server.closeAllConnections();
    server.close();
    await once(server, "close");
  }
});
