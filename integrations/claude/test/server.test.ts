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
      return { content: "ok", toolCalls: [], finishReason: "stop", usage: { promptTokens: 2, completionTokens: 1, cachedTokens: 1, referenceCostUSD: 0.002 } };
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
    const streamed = await request(address.port, "secret", "/v1/chat/completions", { model: "claude-sonnet-5", stream: true, stream_options: { include_usage: true }, messages: [{ role: "user", content: "Hi" }] });
    assert.equal(streamed.status, 200);
    assert.match(streamed.text, /ok/);
    const usage = streamed.text.split("\n").filter((line) => line.startsWith("data: {")).map((line) => JSON.parse(line.slice(6))).find((chunk) => chunk.usage);
    assert.deepEqual(usage?.choices, []);
    assert.deepEqual(usage?.usage, {
      prompt_tokens: 2, completion_tokens: 1, total_tokens: 3,
      prompt_tokens_details: { cached_tokens: 1 }, reference_cost_usd: 0.002,
    });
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

test("slow streaming completions open early with empty chunks and report late errors in the stream", { timeout: 5000 }, async () => {
  const server = createSidecar("secret", {
    async models() { return []; },
    async complete(input, onDelta) {
      await new Promise((resolve) => setTimeout(resolve, 120));
      if (input.model === "broken") throw new Error("upstream failed");
      onDelta("late answer");
      return { content: "late answer", toolCalls: [], finishReason: "stop" };
    },
  }, { keepaliveMs: 30 });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    assert.ok(address && typeof address !== "string");
    const started = Date.now();
    const response = await fetch("http://127.0.0.1:" + address.port + "/v1/chat/completions", { method: "POST", headers: { authorization: "Bearer secret", "content-type": "application/json" }, body: JSON.stringify({ stream: true }) });
    assert.equal(response.status, 200);
    assert.ok(Date.now() - started < 110, "headers should arrive before the completion finishes");
    const text = await response.text();
    const chunks = text.split("\n").filter((line) => line.startsWith("data: {")).map((line) => JSON.parse(line.slice(6)));
    assert.ok(chunks.some((chunk) => chunk.choices?.[0] && Object.keys(chunk.choices[0].delta).length === 0 && chunk.choices[0].finish_reason === null));
    assert.match(text, /late answer/);
    assert.ok(text.endsWith("data: [DONE]\n\n"));

    const broken = await request(address.port, "secret", "/v1/chat/completions", { model: "broken", stream: true });
    assert.equal(broken.status, 200);
    assert.ok(broken.text.endsWith("data: " + JSON.stringify({ error: { message: "upstream failed", code: 502 } }) + "\n\n"));

    const plain = await request(address.port, "secret", "/v1/chat/completions", { model: "broken" });
    assert.equal(plain.status, 502);
  } finally {
    server.close();
    await once(server, "close");
  }
});

test("sidecar serves plan usage only to authorized callers", async () => {
  const usage = { subscription_type: "pro", rate_limits_available: true, rate_limits: { five_hour: { utilization: 24, resets_at: null } } };
  const server = createSidecar("secret", { ...runner(), async planUsage() { return usage; } });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("no port");
    assert.equal((await request(address.port, "wrong", "/v1/usage")).status, 401);
    assert.deepEqual(JSON.parse((await request(address.port, "secret", "/v1/usage")).text), usage);
  } finally {
    server.close();
    await once(server, "close");
  }
});

test("a stream reports its queue position and carries the saved session", async () => {
  let received: string | undefined;
  const server = createSidecar("secret", {
    async models() { return []; },
    async complete(input, _onDelta, _signal, onQueue) {
      received = input.session;
      onQueue?.({ position: 2, reasons: ["memory"] });
      onQueue?.({ position: 0, reasons: [] });
      return { content: "ok", toolCalls: [], finishReason: "stop", session: input.session === undefined ? undefined : "next" };
    },
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  try {
    const address = server.address();
    assert.ok(address && typeof address === "object");
    const stream = (body: object) => fetch(`http://127.0.0.1:${address.port}/v1/chat/completions`, { method: "POST", headers: { authorization: "Bearer secret" }, body: JSON.stringify({ model: "m", stream: true, messages: [{ role: "user", content: "hi" }], ...body }) }).then((response) => response.text());
    const text = await stream({ prompt_cache_key: "chat", solomon_session: "previous" });
    assert.equal(received, "previous");
    const chunks = text.split("\n\n").filter((line) => line.startsWith("data: {")).map((line) => JSON.parse(line.slice(6)));
    assert.deepEqual(chunks.filter((chunk) => chunk.solomon_queue).map((chunk) => chunk.solomon_queue.position), [2, 0]);
    assert.deepEqual(chunks.filter((chunk) => "solomon_session" in chunk).map((chunk) => [chunk.solomon_session, chunk.choices[0].finish_reason]), [["next", "stop"]]);
    assert.doesNotMatch(await stream({}), /solomon_session/);
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
});

test("Solomon announces the end of a turn", async () => {
  const ended: string[][] = [];
  const server = createSidecar("secret", { ...runner(), endTurn(conversation, reason) { ended.push([conversation, reason]); } });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const address = server.address();
    assert.ok(address && typeof address === "object");
    const end = (token: string, body: object) => request(address.port, token, "/v1/conversations/end", body);
    assert.equal((await end("wrong", { conversation: "chat", reason: "stopped" })).status, 401);
    assert.equal((await end("secret", {})).status, 400);
    assert.equal((await end("secret", { conversation: "chat", reason: "stopped" })).status, 200);
    assert.deepEqual(ended, [["chat", "stopped"]]);
  } finally {
    server.close();
    await once(server, "close");
  }
});
