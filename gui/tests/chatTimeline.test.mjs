import assert from "node:assert/strict";
import { test } from "node:test";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
const { ChatMessageGroups } = await server.ssrLoadModule("/src/chat/ChatMessageGroups.tsx");
const { liveWorkedForSeconds, indexChatMessages, groupChatTurns, parseChatBannerError, rateLimitNoticeForModel, toolActivityCollapsed } = await server.ssrLoadModule("/src/chat/chatMessageUtils.ts");
const { reconcileHistoryWindow, tailHistoryStart } = await server.ssrLoadModule("/src/chat/useChatHistoryWindow.ts");
const { chatPresentationKey } = await server.ssrLoadModule("/src/chat/chatPresentationKey.ts");
const { applyLiveStreamEvent, liveChatFromPayload, preserveLiveWorkState } = await server.ssrLoadModule("/src/chat/chatClient.ts");

test("the saved rate limit notice follows the interrupted model when selection changes", () => {
  const previous = { id: "chat", title: "Chat", messages: [], rateLimitResume: { provider: "old", model: "old" } };
  const chat = preserveLiveWorkState(previous, liveChatFromPayload({
    ...previous,
    rateLimitNotice: "Usage limit reached",
    rateLimitResume: { provider: "subscription", model: "limited-model" },
  }, "project"));
  assert.equal(rateLimitNoticeForModel(chat, { provider: "subscription", model: "limited-model" }), chat.rateLimitNotice);
  assert.equal(rateLimitNoticeForModel(chat, { provider: "subscription", model: "other-model" }), undefined);
  assert.equal(rateLimitNoticeForModel(chat, { provider: "other-provider", model: "limited-model" }), undefined);
  assert.equal(rateLimitNoticeForModel(chat, null), chat.rateLimitNotice);
  assert.equal(rateLimitNoticeForModel({ ...chat, rateLimitResume: undefined }, { provider: "subscription", model: "other-model" }), chat.rateLimitNotice);
  const continued = preserveLiveWorkState(chat, liveChatFromPayload({ id: "chat", title: "Chat", messages: [] }, "project"));
  assert.equal(continued.rateLimitNotice, undefined);
  assert.equal(continued.rateLimitResume, undefined);
});

test("the rate limit notice names the provider that failed", () => {
  const notice = "provider: Claude Sub\nsummary: usage limit reached\nmessage: Too many requests";
  const banner = parseChatBannerError(notice);
  assert.equal(banner.source, "Claude Sub");
  assert.equal(banner.title, "Usage limit reached");
  assert.equal(banner.message, "Too many requests");
  const messages = indexChatMessages([{ id: "u1", role: "user", content: "hello" }]);
  assert.match(renderToStaticMarkup(createElement(ChatMessageGroups, { messages, rateLimitNotice: notice, onRequestDelete() {} })), /Claude Sub · Usage limit reached/);
  assert.equal(parseChatBannerError("ChatGPT Sub: usage limit reached").source, "ChatGPT Sub");
});

test("a chat keeps the model picked during a run", () => {
  const running = { id: "chat", projectID: "project", messages: [], source: "daemon", model: { provider: "Claude Sub", model: "opus", reasoningEffort: "high" } };
  const snapshot = (model) => applyLiveStreamEvent(running, { type: "chat_snapshot", chat: { id: "chat", messages: [], model } }).model;
  assert.equal(snapshot({ provider: "ChatGPT Sub", model: "gpt" }).provider, "Claude Sub");
  assert.equal(snapshot({ provider: "Claude Sub", model: "opus", reasoningEffort: "low" }).reasoningEffort, "low");
  assert.equal(snapshot(undefined).model, "opus");
  const limited = applyLiveStreamEvent({ ...running, messages: [{ id: "a", role: "assistant", content: "", stats: { provider: "ChatGPT Sub", model: "gpt" } }] }, { type: "error", error: "usage limit reached" });
  assert.equal(limited.rateLimitResume.provider, "Claude Sub");
});

test("resend appears only on the latest user turn between delete and copy", () => {
  const messages = indexChatMessages([
    { id: "u1", role: "user", content: "first" },
    { id: "a1", role: "assistant", content: "reply" },
    { id: "u2", role: "user", content: "latest" },
    { id: "a2", role: "assistant", content: "answer" },
  ]);
  const props = { messages, onRequestDelete() {}, onRegenerate() {} };
  const html = renderToStaticMarkup(createElement(ChatMessageGroups, props));
  assert.equal((html.match(/aria-label="Resend message"/g) ?? []).length, 1);
  const latest = html.slice(html.indexOf("latest"));
  assert.ok(latest.indexOf('aria-label="Delete message"') < latest.indexOf('aria-label="Resend message"'));
  assert.ok(latest.indexOf('aria-label="Resend message"') < latest.indexOf('aria-label="Copy message"'));
  const running = renderToStaticMarkup(createElement(ChatMessageGroups, { ...props, isWorking: true }));
  assert.doesNotMatch(running, /aria-label="Resend message"/);
});

test("streaming retains historical entries and recomputes checkpoints when their context changes", () => {
  const user={id:'u',role:'user',content:'Question'};
  const answer={id:'a',role:'assistant',content:'Answer',toolCalls:[{id:'t',name:'shell'}]};
  const first=indexChatMessages([user,answer]);
  const updated=indexChatMessages([user,answer,{id:'next',role:'assistant',content:'New token'}]);
  assert.equal(first[0],updated[0]);
  assert.equal(first[1],updated[1]);
  const prefixed=[{id:'prefix',role:'user',content:'Previous question'},user,answer];
  const shifted=indexChatMessages(prefixed);
  assert.notEqual(shifted[2],first[1]);
  assert.deepEqual(shifted,indexChatMessages(prefixed.map(message=>({...message}))));
  assert.deepEqual(indexChatMessages([answer]),indexChatMessages([{...answer}]));
});

test("a pending user turn does not attach its live timer to the previous answer", () => {
  const messages = [
    {id:'old-user',role:'user',content:'Earlier question'},
    {id:'old-answer',role:'assistant',content:'Earlier answer',workedFor:14,workStartedAt:1000},
    {id:'new-user',role:'user',content:'Next question'},
  ];
  const chat = {id:'chat',title:'Chat',status:'running',runStartedAt:20000,messages};
  assert.equal(liveWorkedForSeconds(chat,25000),undefined);
  // Defend the renderer too, even if its caller passes a pending run timer.
  const waiting = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages(messages),isWorking:true,liveWorkedFor:5}));
  assert.doesNotMatch(waiting,/chat-worked-for is-live/);
  assert.match(waiting,/worked for 14s/);
  const pending = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages(messages),isWorking:true,pendingWorkedFor:5}));
  assert.doesNotMatch(pending, /thought for/);
  assert.match(pending.slice(pending.indexOf('Next question')), /worked for 5s/);
  assert.equal((pending.match(/chat-worked-for is-live/g)??[]).length,1);
  const running = {...chat,messages:[...messages,{id:'new-answer',role:'assistant',content:'',workStartedAt:22000}]};
  assert.equal(liveWorkedForSeconds(running,25000),3);
  const active = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages(running.messages),isWorking:true,liveWorkedFor:3}));
  assert.equal((active.match(/chat-worked-for is-live/g)??[]).length,1);
  assert.ok(active.indexOf('chat-worked-for is-live')>active.indexOf('Next question'));
  assert.doesNotMatch(active, /thought for/);
  const reasoning = [...messages, { ...running.messages.at(-1), reasoning: "Plan", reasoningStartedAt: Date.now() }];
  const streaming = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages(reasoning),isWorking:true,liveWorkedFor:3}));
  assert.match(streaming, /class="chat-assistant-footer"><div[^>]+class="chat-reasoning chat-reasoning-summary is-live">.*?<\/div><span[^>]+class="chat-worked-for is-live"/);
  assert.equal(liveWorkedForSeconds({...running, messages:[{id:'a', role:'assistant', content:'', workStartedAt:0}]}, 25000), undefined);
});

test("opening a longer transcript keeps the recent page instead of the stale start", () => {
  const short = Array.from({ length: 10 }, (_, index) => ({ id: `m-${index}`, role: index % 2 ? "assistant" : "user" }));
  const opened = { key: "chat", start: tailHistoryStart(short), length: short.length, headID: short[0].id, pinned: true };
  assert.equal(opened.start, 0);
  const full = Array.from({ length: 100 }, (_, index) => ({ id: `m-${index}`, role: index % 2 ? "assistant" : "user" }));
  const replaced = reconcileHistoryWindow(opened, full);
  assert.equal(replaced.start, 40);
  assert.equal(replaced.pinned, true);
  const grown = reconcileHistoryWindow(replaced, [...full, { id: "m-100", role: "assistant" }]);
  assert.equal(grown.start, replaced.start);
  const older = Array.from({ length: 20 }, (_, index) => ({ id: `archive-${index}`, role: index % 2 ? "assistant" : "user" }));
  const kept = reconcileHistoryWindow({ ...replaced, pinned: false, start: 40 }, [...older, ...full]);
  assert.equal(kept.start, 40);
  const pinned = reconcileHistoryWindow(replaced, [...older, ...full]);
  assert.equal(pinned.start, tailHistoryStart([...older, ...full]));
});

test("a running turn keeps tool calls mounted between calls", () => {
  const base = { autoCloseToolCalls: true, hasRunningTools: false, override: undefined, preferencesReady: true, rateLimited: false, startToolCallsCollapsed: true };
  assert.equal(toolActivityCollapsed({ ...base, isWorking: true }), false);
  assert.equal(toolActivityCollapsed({ ...base, isWorking: true, hasRunningTools: true }), false);
  assert.equal(toolActivityCollapsed({ ...base, isWorking: false }), true);
  assert.equal(toolActivityCollapsed({ ...base, isWorking: true, override: true }), true);
});

test("collapsed tool activity hides individual thought blocks", () => {
  const tool = (id) => ({ id, name: "shell", status: "success", result: { output: "done", status: "success" } });
  const indexed = (id, sequence, thoughtFor, reasoning) => ({
    checkpoint: { branch: "", label: "[#" + String(sequence).padStart(3, "0") + "]", sequence },
    index: sequence,
    message: { content: "", id, reasoning, role: "assistant", thoughtFor, toolCalls: [tool(id + "-tool")] },
    toolMessageIDs: new Map(),
  });
  const html = renderToStaticMarkup(createElement(ChatMessageGroups, {
    messages: [
      indexed("a1", 1, 6, "first"),
      indexed("a2", 2, 8, "second"),
      indexed("a3", 3, 5, "third"),
    ],
    rateLimitNotice: "HTTP 429",
  }));
  assert.match(html, /is-tool-activity-collapsed/);
  assert.match(html, /Show 3 tool calls/);
  assert.doesNotMatch(html, /chat-assistant-segment|chat-tool-card|first|second|third/);
});

test("groups intermediate assistant replies into expanded tool activity by default", () => {
  const tool = (id, checkpointSeq) => ({
    checkpointSeq,
    id,
    input: "command",
    intent: "run command",
    name: "shell",
    result: { output: "done", status: "success" },
    status: "success",
  });
  const indexed = (id, sequence, content, reasoning, toolCalls = []) => ({
    checkpoint: { branch: "", label: "[#" + String(sequence).padStart(3, "0") + "]", sequence },
    index: sequence,
    message: { content, id, reasoning, role: "assistant", toolCalls },
    toolMessageIDs: new Map(),
  });
  const messages = [
    indexed("a1", 0, "", "first thought", [tool("t1", 1)]),
    indexed("a2", 2, "intermediate response", "second thought"),
    indexed("a3", 3, "", "third thought", [tool("t2", 4)]),
    indexed("a4", 5, "final response", "final thought"),
  ];
  const html = renderToStaticMarkup(createElement(ChatMessageGroups, { messages, onOpenSubagent: () => {}, onStopTool: () => {} }));
  assert.equal(html.includes("intermediate response"), true);
  assert.equal(html.includes("final response"), true);
  assert.equal((html.match(/chat-tool-activity-controls/g) ?? []).length, 1);
  assert.equal((html.match(/chat-tool-card/g) ?? []).length, 2);
});

const { MessageFooter, WorkedForCounter, ReasoningBlock } = await server.ssrLoadModule("/src/chat/ChatMessageFooter.tsx");

test("reasoning controls require actual text rather than first-token timing", () => {
  for (const reasoning of [undefined, '', ' \n\t']) {
    const message = {id:'no-reasoning',role:'assistant',content:'Answer',reasoning,thoughtFor:4,stats:{ttftSeconds:4}};
    for (const isCollapsed of [false,true]) {
      const html = renderToStaticMarkup(createElement(ReasoningBlock,{message,isCollapsed,onToggle:()=>{}}));
      assert.match(html,/thought briefly/);
      assert.doesNotMatch(html,/role="button"|tabindex|aria-expanded|thought for/);
    }
    const html = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages([message])}));
    assert.match(html,/thought briefly/);
    assert.doesNotMatch(html,/Model reasoning|thought for/);
  }
  for (const thoughtFor of [undefined,3]) {
    const message = {id:'reasoning',role:'assistant',content:'Answer',reasoning:'Reasoning text',thoughtFor};
    const html = renderToStaticMarkup(createElement(ChatMessageGroups,{messages:indexChatMessages([message])}));
    assert.match(html,/chat-reasoning-copy/);
    assert.match(html,/Reasoning text/);
  }
});

test("thought for runs only while reasoning streams", () => {
  const originalNow = Date.now;
  Date.now = () => 15000;
  try {
    const waiting = renderToStaticMarkup(createElement(ReasoningBlock,{message:{id:"live",role:"assistant",content:"",reasoning:"",workStartedAt:10000},isCollapsed:true,isLive:true,onToggle(){}}));
    assert.doesNotMatch(waiting, /thought for|thought briefly/);
    const reasoning = renderToStaticMarkup(createElement(ReasoningBlock,{message:{id:"live",role:"assistant",content:"",reasoning:"Streaming reasoning",workStartedAt:10000,reasoningStartedAt:13000},isCollapsed:true,isLive:true,onToggle(){}}));
    assert.match(reasoning, /thought for 2s/);
    assert.match(reasoning, /is-live/);
    assert.doesNotMatch(reasoning, /chat-reasoning-copy/);
    const suppressed = renderToStaticMarkup(createElement(ReasoningBlock,{message:{id:"live",role:"assistant",content:"",reasoning:"Streaming reasoning",reasoningStartedAt:13000},isCollapsed:true,isLive:true,suppressThoughtFor:true,onToggle(){}}));
    assert.equal(suppressed, "");
    const tool = renderToStaticMarkup(createElement(ChatMessageGroups,{isWorking:true,liveWorkedFor:5,messages:indexChatMessages([{id:"u",role:"user",content:"Go"},{id:"a",role:"assistant",content:"",workStartedAt:10000,toolCalls:[{id:"t",name:"shell",status:"running"}]}])}));
    assert.match(tool, /worked for 5s/);
    assert.doesNotMatch(tool, /thought for 5s/);
    const reply = renderToStaticMarkup(createElement(ChatMessageGroups,{isWorking:true,liveWorkedFor:5,messages:indexChatMessages([{id:"u",role:"user",content:"Go"},{id:"a",role:"assistant",content:"Hello",workStartedAt:10000}])}));
    assert.doesNotMatch(reply, /thought for 5s/);
    const completed = renderToStaticMarkup(createElement(ReasoningBlock,{message:{id:"live",role:"assistant",content:"",reasoning:"Done",thoughtFor:3,workStartedAt:10000},isCollapsed:true,onToggle(){}}));
    assert.match(completed, /thought for 3s/);
    assert.doesNotMatch(completed, /is-live/);
    const historical = renderToStaticMarkup(createElement(ReasoningBlock,{message:{id:"old",role:"assistant",content:"Answer",reasoning:"Old reasoning",stats:{ttftSeconds:8}},isCollapsed:true,onToggle(){}}));
    assert.doesNotMatch(historical, /thought for/);
  } finally {
    Date.now = originalNow;
  }
});

test("il contatore illumina le lettere in onda durante il lavoro e diventa giallo alla fine", async () => {
  const active = renderToStaticMarkup(createElement(WorkedForCounter, { isLive: true, seconds: 12 }));
  const completed = renderToStaticMarkup(createElement(WorkedForCounter, { isLive: false, seconds: 12 }));
  assert.match(active, /class="chat-worked-for is-live"/);
  assert.match(completed, /class="chat-worked-for"/);
  assert.doesNotMatch(completed, /is-live/);
  assert.equal((active.match(/class="chat-worked-for-wave"/g) ?? []).length, 1);
  assert.doesNotMatch(active, /chat-worked-for-letter|animation-delay/);
  assert.match(active, /aria-label="worked for 12s"/);
  assert.match(active, /aria-hidden="true" class="chat-worked-for-wave"/);
  assert.doesNotMatch(completed, /chat-worked-for-letter/);
  assert.match(completed, /worked for 12s/);
  const css = await readFile(new URL("../src/chat/chat.css", import.meta.url), "utf8");
  const pulse = await readFile(new URL("../src/pulse.css", import.meta.url), "utf8");
  assert.match(css, /\.chat-worked-for\s*\{[^}]*color: var\(--color-crown-gold\)/);
  assert.match(css, /\.chat-worked-for\.is-live\s*\{[^}]*color: var\(--color-text-muted\)/);
  assert.match(pulse, /\.app-shell \.chat-worked-for\.is-live \.chat-worked-for-wave(?:\s*,[^{}]+)?\s*\{[^}]*animation: chat-worked-for-glow/);
  assert.doesNotMatch(pulse, /\.chat-worked-for\.is-live\s*\{\s*animation:/);
  assert.match(pulse, /from \{ background-position: -3ch 0; \}/);
  assert.match(pulse, /to \{ background-position: 28ch 0; \}/);
  assert.match(pulse, /background-repeat: no-repeat;/);
  assert.match(pulse, /background-size: 3ch 100%;/);
  assert.match(pulse, /background-clip: text;/);
  assert.match(pulse, /@media \(prefers-reduced-motion: reduce\)\s*\{\s*\.app-shell \.chat-worked-for\.is-live \.chat-worked-for-wave(?:\s*,[^{}]+)?\s*\{\s*animation: none;/);
});

test("the footer displays recorded times and omits unknown historical times", () => {
  for (const createdAt of [1700000000000, undefined, NaN]) {
    const message = { id: "timestamp", role: "user", content: "text", createdAt };
    const html = renderToStaticMarkup(createElement(MessageFooter, { index: 0, message }));
    if (Number.isFinite(createdAt)) assert.ok(html.includes(`dateTime="${new Date(createdAt).toISOString()}"`));
    else assert.doesNotMatch(html, /<time/);
  }
});

test("il footer mostra copia, dati e ora in questo ordine", () => {
  for (const role of ["assistant", "user"]) {
    const message = { id: "footer-order", role, content: "test", createdAt: 1700000000000, stats: {} };
    const html = renderToStaticMarkup(createElement(MessageFooter, { index: 0, message, onRequestDelete: role === "user" ? () => {} : undefined }));
    const copy = html.indexOf('class="chat-copy-message"');
    const stats = html.indexOf('class="chat-stats-control"');
    const time = html.indexOf("<time");
    const remove = html.indexOf('class="chat-delete-message"');
    assert.ok(copy >= 0 && time > copy);
    if (role === "assistant") {
      assert.ok(stats > copy && stats < time);
      assert.equal(remove, -1);
    } else {
      assert.equal(stats, -1);
      assert.ok(remove >= 0 && remove < copy);
    }
  }
});

test("il footer e il popover dei dati sono allineati a destra", async () => {
  const css = await readFile(new URL("../src/chat/chat.css", import.meta.url), "utf8");
  assert.match(css, /\.chat-message-footer\s*\{[^}]*justify-content: flex-end;/);
  assert.match(css, /\.chat-stats-popover\s*\{[^}]*right: 0;/);
});

test("presentation keys stay stable when a snapshot adds checkpoint sequence", () => {
  const optimistic = { id: "user-123", role: "user", content: "hello [img-1]", images: [{ name: "shot.png", url: "blob:shot" }] };
  let chat = { id: "chat", projectID: "project", source: "daemon", title: "Chat", messages: [optimistic] };
  const userKey = chatPresentationKey(chat.messages[0]);
  chat = applyLiveStreamEvent(chat, { type: "chat_snapshot", chat: { id: "chat", messages: [
    { id: "m-0", role: "user", content: "hello", checkpointSeq: 0, images: [{ name: "shot.png", url: "/img/1" }] },
  ] } });
  assert.equal(chatPresentationKey(chat.messages[0]), userKey);
  assert.equal(chat.messages[0].presentationID, "user-123");
  chat = applyLiveStreamEvent(chat, { type: "chat_snapshot", chat: { id: "chat", messages: [
    { id: "m-0", role: "user", content: "hello", checkpointSeq: 0 },
  ] } });
  assert.equal(chatPresentationKey(chat.messages[0]), userKey);

  let tools = { id: "chat", projectID: "project", source: "daemon", title: "Chat", messages: [] };
  tools = applyLiveStreamEvent(tools, { type: "tool_start", id: "tool-1", name: "shell", arguments: { command: "ls" }, checkpoint_seq: 2 });
  const toolKey = chatPresentationKey(tools.messages[0]);
  assert.equal(tools.messages[0].checkpointSeq, undefined);
  tools = applyLiveStreamEvent(tools, { type: "chat_snapshot", chat: { id: "chat", messages: [
    { id: "m-1", role: "assistant", content: "", checkpointSeq: 1, toolCalls: [{ id: "tool-1", name: "shell", checkpointSeq: 2, status: "success", result: { status: "success", output: "done" } }] },
  ] } });
  assert.equal(chatPresentationKey(tools.messages[0]), toolKey);
  assert.equal(tools.messages[0].checkpointSeq, 1);

  let streamed = { id: "chat", projectID: "project", source: "daemon", title: "Chat", messages: [] };
  streamed = applyLiveStreamEvent(streamed, { type: "assistant_start", turn: 0, checkpoint_seq: 3 });
  const assistantKey = chatPresentationKey(streamed.messages[0]);
  assert.equal(assistantKey, "assistant:checkpoint:3");
  streamed = applyLiveStreamEvent(streamed, { type: "chat_snapshot", chat: { id: "chat", messages: [
    { id: "m-2", role: "assistant", content: "done", checkpointSeq: 3 },
  ] } });
  assert.equal(chatPresentationKey(streamed.messages[0]), assistantKey);
  assert.equal(streamed.messages[0].presentationID, undefined);
});

await server.close();

test("streaming keeps the answer below tool activity through completion", () => {
  const originalNow = Date.now;
  Date.now = () => 15000;
  try {
    const tool = { id: "t", name: "shell", status: "success", result: { output: "done", status: "success" } };
    const base = [
      { id: "u", role: "user", content: "Go" },
      { id: "tools", role: "assistant", content: "", workStartedAt: 10000, toolCalls: [tool] },
    ];
    const waiting = renderToStaticMarkup(createElement(ChatMessageGroups, {
      isWorking: true,
      liveWorkedFor: 5,
      messages: indexChatMessages([...base, { id: "pending", role: "assistant", content: "", workStartedAt: 12000 }]),
    }));
    const waitingCollapse = waiting.indexOf("chat-tool-collapse-all");
    assert.equal(waiting.indexOf('data-message-id="pending"'), -1);
    assert.ok(waiting.indexOf('data-message-id="tools"') < waitingCollapse);
    assert.doesNotMatch(waiting, /thought for 5s/);
    const partial = renderToStaticMarkup(createElement(ChatMessageGroups, {
      isWorking: true,
      liveWorkedFor: 6,
      messages: indexChatMessages([...base, { id: "pending", role: "assistant", content: "Partial answer", reasoning: "Still thinking", workStartedAt: 12000 }]),
    }));
    const partialCollapse = partial.indexOf("chat-tool-collapse-all");
    assert.ok(partial.indexOf("Still thinking") > partialCollapse);
    assert.ok(partial.indexOf("Partial answer") > partialCollapse);
    assert.doesNotMatch(partial, /thought for 3s/);
    const collapsed = renderToStaticMarkup(createElement(ChatMessageGroups, {
      isWorking: true,
      liveWorkedFor: 6,
      rateLimitNotice: "Rate limit",
      messages: indexChatMessages([...base, { id: "pending", role: "assistant", content: "Partial answer", reasoning: "Still thinking", workStartedAt: 12000 }]),
    }));
    assert.match(collapsed, /Show 1 tool calls/);
    assert.ok(collapsed.indexOf("Still thinking") > collapsed.indexOf("chat-tool-collapse-all"));
    assert.ok(collapsed.indexOf("Partial answer") > collapsed.indexOf("chat-tool-collapse-all"));
    const done = renderToStaticMarkup(createElement(ChatMessageGroups, {
      isWorking: false,
      messages: indexChatMessages([...base, { id: "pending", role: "assistant", content: "Final answer", reasoning: "Last thought", thoughtFor: 4, workStartedAt: 12000 }]),
    }));
    const doneCollapse = done.indexOf("chat-tool-collapse-all");
    assert.ok(done.indexOf("Last thought") > doneCollapse);
    assert.ok(done.indexOf("Final answer") > doneCollapse);
    assert.ok(done.indexOf('data-message-id="tools"') < doneCollapse);
  } finally {
    Date.now = originalNow;
  }
});

test("completed work duration is visible on every assistant turn", () => {
 const messages = [
  {id:"u1", role:"user", content:"First"},
  {id:"a1", role:"assistant", content:"First answer", workedFor:14},
  {id:"u2", role:"user", content:"Second"},
  {id:"a2", role:"assistant", content:"Second answer", workedFor:27},
 ];
 const html = renderToStaticMarkup(createElement(ChatMessageGroups, {messages:indexChatMessages(messages)}));
 assert.match(html, /worked for 14s/);
 assert.match(html, /worked for 27s/);
});

test("persisted internal corrections keep assistant work in one visible turn", async () => {
  const messages = indexChatMessages([
    { id: "u", role: "user", content: "Continue" },
    { id: "a1", role: "assistant", content: "Working" },
    { id: "correction", role: "user", content: "Your previous native API tool call was rejected. Every native tool call requires a non-empty string intent. Retry with a native Solomon tool_call whose JSON arguments match the declared schema and include a non-empty intent string. Do not emit XML, markdown pseudo-calls, or plain-text tool narration unless you mean to answer without tools." },
    { id: "a2", role: "assistant", content: "Recovered" },
  ]);
  assert.deepEqual(groupChatTurns(messages).map(group => group.map(entry => entry.message.id)), [["u"], ["a1", "a2"]]);
  const html = renderToStaticMarkup(createElement(ChatMessageGroups, { messages }));
  assert.doesNotMatch(html, /Your previous native API tool call/);
  assert.match(html, /Working/);
  assert.match(html, /Recovered/);
});


test("inter-tool reasoning stays before its tool and stops while it runs", () => {
  const messages = indexChatMessages([
    { id: "a", role: "assistant", content: "", toolCalls: [{ id: "t1", name: "shell", intent: "First tool", status: "success" }] },
    { id: "b", role: "assistant", content: "", reasoning: "Between tools", toolCalls: [{ id: "t2", name: "shell", intent: "Second tool", status: "running" }] },
  ]);
  const html = renderToStaticMarkup(createElement(ChatMessageGroups, { messages, isWorking: true }));
  const first = html.indexOf("First tool");
  const reasoning = html.indexOf("Between tools");
  const second = html.indexOf("Second tool");
  assert.ok(first >= 0 && first < reasoning && reasoning < second);
  assert.doesNotMatch(html, /thought for|chat-reasoning[^\"]*is-live/);
});

test("a message renders reasoning, text and tools in generation order", () => {
  const tool = { id: "t", name: "shell", intent: "Run the tool", status: "running" };
  const render = (message) => renderToStaticMarkup(createElement(ChatMessageGroups, { isWorking: true, messages: indexChatMessages([{ id: "a", role: "assistant", ...message }]) }));
  const html = render({ content: "Text before the tool", reasoning: "Initial reasoning", toolCalls: [tool] });
  const reasoning = html.indexOf("Initial reasoning");
  const text = html.indexOf("Text before the tool");
  const call = html.indexOf("Run the tool");
  assert.ok(reasoning >= 0 && reasoning < text && text < call);
  const silent = render({ content: "", reasoning: "Initial reasoning", toolCalls: [tool] });
  assert.doesNotMatch(silent, /chat-response-content/);
});
