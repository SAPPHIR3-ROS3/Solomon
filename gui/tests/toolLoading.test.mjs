import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { applyLiveStreamEvent } = await server.ssrLoadModule("/src/chat/events.ts");
const { ToolCallCard } = await server.ssrLoadModule("/src/chat/ChatToolActivity.tsx");
const { ToolsOpened } = await server.ssrLoadModule("/src/chat/tools/useOpenedOnce.ts");
const opened = (tool) => createElement(ToolsOpened.Provider, { value: true }, createElement(ToolCallCard, { tool }));
const { toolCallFromPayload } = await server.ssrLoadModule("/src/chat/payload.ts");

test("SDK failures mark the orchestration card red and preserve script output", () => {
  const result = {
    ok: true,
    output: "Processed remaining files",
    sdk_tool_calls: [{ name: "readFile", result: { error: "startLine beyond file" } }],
  };
  const started = applyLiveStreamEvent({ messages: [] }, { type: "tool_start", id: "call", name: "orchestrate" });
  const completed = applyLiveStreamEvent(started, { type: "tool_result", id: "call", result });
  const saved = toolCallFromPayload({ id: "call", name: "orchestrate", status: "success", result }, 0);
  for (const tool of [completed.messages[0].toolCalls[0], saved]) {
    const html = renderToStaticMarkup(opened(tool));
    assert.match(html, /chat-code-mode-card is-error/);
    assert.match(html, /chat-tool-status-dot/);
    assert.match(html, /readFile: startLine beyond file/);
    assert.match(html, /Processed remaining files/);
    assert.equal(html.match(/<pre>/g)?.length, 1);
  }
});

test("the shell exit code is shown once while additional output is retained", () => {
  for (const detail of ["", "Processed remaining files"]) {
    const tool = toolCallFromPayload({
      name: "orchestrate",
      result: { ok: true, output: `shell exit 1: ${detail}`, sdk_tool_calls: [{ name: "shell", result: { exit: 1 } }] },
    }, 0);
    const html = renderToStaticMarkup(opened(tool));
    assert.match(html, /shell: Command exited with code 1\./);
    assert.match(html, /The command produced no diagnostic output/);
    assert.doesNotMatch(html, /shell exit 1:/);
    assert.equal(html.match(/<pre>/g)?.length, 1);
    if (detail) assert.ok(html.includes(detail));
  }
});

test("shell diagnostics are shown once when the script also prints them", () => {
  const tool = toolCallFromPayload({
    name: "orchestrate",
    result: {
      ok: true,
      output: "shell exit 98: listen: address already in use",
      sdk_tool_calls: [{ name: "shell", result: { exit: 98, output: "listen: address already in use\n" } }],
    },
  }, 0);
  const html = renderToStaticMarkup(opened(tool));
  assert.match(html, /shell: listen: address already in use/);
  assert.equal(html.match(/address already in use/g)?.length, 1);
  assert.doesNotMatch(html, /Tool call failed/);
});

test("an incomplete tool start immediately renders a loading card and fills the same card later", () => {
  const initial = { messages: [{ id: "user", role: "user", content: "Run" }] };
  const started = applyLiveStreamEvent(initial, { type: "tool_start", id: "call-1" });
  const tool = started.messages.at(-1).toolCalls[0];
  const loading = renderToStaticMarkup(opened(tool));
  assert.match(loading, /chat-tool-card is-running/);
  assert.match(loading, /Loading tool call/);
  assert.match(loading, /role="status"/);
  assert.doesNotMatch(loading, /Intent missing/);
  const ready = applyLiveStreamEvent(started, { type: "tool_start", id: "call-1", name: "shell", arguments: { intent: "List files", command: "ls" } });
  assert.equal(ready.messages.length, 2);
  assert.equal(ready.messages.at(-1).toolCalls.length, 1);
  const filled = renderToStaticMarkup(opened(ready.messages.at(-1).toolCalls[0]));
  assert.match(filled, /List files/);
  assert.doesNotMatch(filled, /Loading tool call/);
});

test("generated videos are told apart from images", () => {
  const tool = toolCallFromPayload({ id: "call", name: "orchestrate", status: "success", images: [
    { mime: "video/mp4", name: "fox.mp4", url: "/__solomon/a" }, { mime: "image/png", name: "fox.png", url: "/__solomon/b" }] }, 0);
  assert.deepEqual(tool.images.map(image => image.kind), ["video", undefined]);
});
