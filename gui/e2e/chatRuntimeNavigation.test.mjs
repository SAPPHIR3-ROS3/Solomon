import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import { chromium } from "playwright-core";

const fixtureModule = `
import React from 'react';
import { createRoot } from 'react-dom/client';
import { useChatRuntime } from '/src/chat/useChatRuntime.ts';
import { MessageQueue } from '/src/chat/queue/MessageQueue.tsx';
import '/src/chat/chat.css';
import { saveChat, updateChat } from '/src/chat/chatStore.ts';
import { markNavigationCommit, navigationForChat, navigationReport } from '/src/chat/navigationPerformance.ts';
import { NavigationPerformanceSettings } from '/src/settings/NavigationPerformanceSettings.tsx';
const project = { id: 'project', name: 'Project', path: '/tmp/project' };
window.pending = [];
const originalFetch = window.fetch;
window.fetch = (url, options) => {
  if (!String(url).includes('/__solomon/')) return originalFetch(url, options);
  // Deliberately allow late replies after abort to exercise the request guard.
  return new Promise(resolve => window.pending.push({ method: options?.method ?? "GET", path: new URL(url, location.href).pathname, query: new URL(url, location.href).search, resolve }));
};
window.reply = (suffix, payload, status = 200, contentType = 'application/json') => {
  const index = window.pending.findIndex(request => request.path.endsWith(suffix));
  if (index < 0) throw new Error('No pending request: ' + suffix);
  const [request] = window.pending.splice(index, 1);
  request.resolve(new Response(contentType === 'application/json' ? JSON.stringify(payload) : payload, { status, headers: { 'Content-Type': contentType } }));
};
window.openStream = suffix => {
  const index = window.pending.findIndex(request => request.path.endsWith(suffix));
  if (index < 0) throw new Error('No pending request: ' + suffix);
  const [request] = window.pending.splice(index, 1);
  const body = new ReadableStream({
    start(controller) {
      window.streamEvent = event => controller.enqueue(new TextEncoder().encode('data: ' + JSON.stringify(event) + '\\n\\n'));
      window.closeStream = () => controller.close();
    },
  });
  request.resolve(new Response(body, { headers: { 'Content-Type': 'text/event-stream' } }));
};
window.seed = (id, content) => saveChat({ id, title: id, projectID: project.id, source: 'daemon', status: 'success', messages: [{ id: 'message', role: 'assistant', content }] });
window.change = (id, content) => updateChat(id, chat => ({ ...chat, messages: chat.messages.map(message => ({ ...message, content })) }));
function Fixture() {
  const runtime = useChatRuntime();
  const [showPanel, setShowPanel] = React.useState(false);
  window.showPanel = () => setShowPanel(true);
  window.metrics = navigationReport;
  const navigationID = runtime.selectedChat ? navigationForChat(runtime.selectedChat.projectID, runtime.selectedChat.id) : undefined;
  React.useLayoutEffect(() => markNavigationCommit(navigationID, runtime.selectedChat?.messages.length ?? 0, 0), [navigationID]);
  window.openChat = id => { void runtime.openProjectChat(project, id); };
  window.clearChat = runtime.clearSelection;
  window.seedRunning = id => saveChat({id,title:id,projectID:project.id,source:'daemon',status:'running',messages:[{id:'message',role:'assistant',content:'Streaming answer'}]});
  window.sendMessage = runtime.sendMessage;
  window.deleteMessage = runtime.deleteMessage;
  window.stopChat = runtime.stopChat;
  window.removeQueuedMessage = runtime.removeQueuedMessage;
  window.runtimeState = {error:runtime.error,queues:Object.fromEntries(runtime.queuedMessages),chats:runtime.chats};
  window.navigationState = { id: runtime.selectedChatID, loading: runtime.isLoading, error: runtime.error, branch: runtime.selectedChat?.branch };
  return <><section id="transcript">{runtime.selectedChat?.messages.map(message => <p key={message.id}>{message.content}</p>)}</section><MessageQueue messages={runtime.queuedMessages.get("queue") ?? []} onRemove={id => runtime.removeQueuedMessage("queue", id)} onSendNow={id => runtime.sendQueuedMessageNow("queue", id)} />{showPanel ? <NavigationPerformanceSettings query="" /> : null}</>;
}
createRoot(document.getElementById('root')).render(<Fixture />);
`;
const server = await createServer({
  root: fileURLToPath(new URL("..", import.meta.url)), configFile: false,
  plugins: [{ name: "navigation-fixture", resolveId: id => id === "/__navigation_fixture.tsx" ? id : undefined,
    load: id => id === "/__navigation_fixture.tsx" ? fixtureModule : undefined }],
  server: { host: "127.0.0.1", port: 0, hmr: false }, esbuild: { jsx: "automatic" },
});
await server.listen();
after(() => server.close());
const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync);
assert.ok(executablePath, "Install Chromium or set SOLOMON_TEST_BROWSER");
const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
after(() => browser.close());

async function fixture(t) {
  const page = await browser.newPage();
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
  await page.route("**/__navigation_fixture", route => route.fulfill({ contentType: "text/html", body: '<div id="root"></div><script type="module" src="/__navigation_fixture.tsx"></script>' }));
  await page.goto(`${server.resolvedUrls.local[0]}__navigation_fixture`);
  await page.waitForFunction(() => Boolean(window.openChat));
  return page;
}
const snapshot = (id, content) => ({ id, title: id, status: "done", mode: "agent", messages: [{ id: "message", role: "assistant", content }] });
async function waitForRequest(page, suffix) {
  await page.waitForFunction(suffix => window.pending.some(request => request.path.endsWith(suffix)), suffix);
}
async function reply(page, suffix, payload, status = 200) {
  await waitForRequest(page, suffix);
  await page.evaluate(({ suffix, payload, status }) => window.reply(suffix, payload, status), { suffix, payload, status });
}

test("reconnecting keeps streamed text when the saved transcript is behind", async t => {
  const page = await fixture(t);
  const saved = { ...snapshot("live", "Previous reply"), status: "running" };
  await page.evaluate(() => { window.seedRunning("live"); window.openChat("live"); });
  await reply(page, "/chats/live", saved);
  await waitForRequest(page, "/chats/live/events");
  await page.evaluate(saved => {
    window.openStream("/chats/live/events");
    window.streamEvent({ type: "chat_start", chat: saved, user: { id: "stream-user-new", role: "user", content: "New prompt" }, seq: 1 });
    window.streamEvent({ type: "assistant_start", turn: 0, checkpoint_seq: 4, seq: 2 });
    window.streamEvent({ type: "assistant_delta", turn: 0, channel: "content", delta: "Streaming answer", seq: 3 });
    window.closeStream();
  }, saved);
  await page.getByText("Streaming answer", { exact: true }).waitFor();
  await reply(page, "/chats/live", saved);
  await waitForRequest(page, "/chats/live/events");
  assert.equal(await page.evaluate(() => window.pending.find(request => request.path.endsWith("/chats/live/events")).query), "?starting_after=3");
  await page.evaluate(() => {
    window.openStream("/chats/live/events");
    window.streamEvent({ type: "assistant_delta", turn: 0, channel: "content", delta: " in progress", seq: 4 });
  });
  await page.getByText("Streaming answer in progress", { exact: true }).waitFor();
  assert.deepEqual(await page.locator("#transcript p").allTextContents(), ["Previous reply", "New prompt", "Streaming answer in progress"]);
});

test("a late subagent refresh cannot roll back a streamed reply", async t => {
  const page = await fixture(t);
  const saved = snapshot("subagent", "Previous answer");
  saved.messages[0].toolCalls = [{
    id: "agent", name: "subagent", status: "success",
    result: { status: "success", subchatId: "child", subchatStatus: "done" },
  }];
  await page.evaluate(() => window.openChat("subagent"));
  await reply(page, "/chats/subagent", saved);
  await waitForRequest(page, "/chats/subagent");

  await page.evaluate(() => window.sendMessage("subagent", { id: "user-local", role: "user", content: "New request" }));
  await waitForRequest(page, "/chats/subagent/messages");
  await page.evaluate(() => {
    window.openStream("/chats/subagent/messages");
    window.streamEvent({ type: "assistant_start", turn: 0, seq: 1 });
    window.streamEvent({ type: "assistant_delta", turn: 0, channel: "content", delta: "New", seq: 2 });
  });
  await page.getByText("New", { exact: true }).waitFor();
  await reply(page, "/chats/subagent", { ...saved, status: "running" });
  await page.evaluate(() => window.streamEvent({ type: "assistant_delta", turn: 0, channel: "content", delta: " answer!", seq: 3 }));
  await page.waitForFunction(() => document.querySelector("#transcript p:last-child")?.textContent?.endsWith(" answer!"));
  const transcript = page.locator("#transcript p");
  assert.deepEqual(await transcript.allTextContents(), ["Previous answer", "New request", "New answer!"]);

  const completed = { ...saved, status: "success", messages: [...saved.messages,
    { id: "m-1", role: "user", content: "New request" },
    { id: "m-2", role: "assistant", content: "New answer!" },
  ] };
  await page.evaluate(() => window.closeStream());
  await reply(page, "/chats/subagent", completed);
  await page.waitForFunction(() => window.runtimeState.chats.some(chat => chat.id === "subagent" && chat.status === "success"));
  assert.deepEqual(await transcript.allTextContents(), ["Previous answer", "New request", "New answer!"]);
  await reply(page, "/chats/subagent", { ...completed, title: "Refreshed title" });
  await page.waitForFunction(() => window.runtimeState.chats.some(chat => chat.title === "Refreshed title"));
});

test("a reloaded page replays the active reply from its start", async t => {
  const page = await fixture(t);
  const history = snapshot("reload", "Previous reply");
  await page.evaluate(() => {
    localStorage.setItem("solomon.chat-stream-cursor.v1.project.reload", "3");
  });
  await page.reload();
  await page.waitForFunction(() => Boolean(window.openChat));
  await page.evaluate(() => window.openChat("reload"));
  await reply(page, "/chats/reload", { ...history, status: "running" });
  await waitForRequest(page, "/chats/reload/events");
  assert.equal(await page.evaluate(() => window.pending.find(request => request.path.endsWith("/chats/reload/events")).query), "?starting_after=0");
  await page.evaluate(history => {
    window.openStream("/chats/reload/events");
    window.streamEvent({ type: "chat_start", chat: history, user: { id: "stream-user-new", role: "user", content: "New prompt" }, seq: 1 });
    window.streamEvent({ type: "assistant_start", turn: 0, checkpoint_seq: 4, seq: 2 });
    window.streamEvent({ type: "assistant_delta", turn: 0, channel: "content", delta: "Live response", seq: 3 });
  }, history);
  await page.getByText("Live response", { exact: true }).waitFor();
  assert.deepEqual(await page.locator("#transcript p").allTextContents(), ["Previous reply", "New prompt", "Live response"]);
});

test("cached threads display before the refresh and remain visible when refresh fails", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.seed('a', 'cached A'); window.seed('b', 'cached B'); window.openChat('a'); });
  await page.getByText("cached A", { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => window.navigationState.loading), false);
  await page.evaluate(() => window.openChat('b'));
  await page.getByText("cached B", { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => window.navigationState.loading), false);
  await reply(page, "/chats/b", { error: "Refresh unavailable" }, 503);
  await page.waitForFunction(() => Boolean(window.navigationState.error));
  assert.equal(await page.locator("#transcript").textContent(), "cached B");
});

test("uncached threads display before Git metadata and cached threads refresh in place", async t => {
  const page = await fixture(t);
  await page.evaluate(() => window.openChat('new'));
  await page.waitForFunction(() => window.navigationState.loading);
  await reply(page, "/chats/new", snapshot("new", "fresh transcript"));
  await page.getByText("fresh transcript", { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => window.navigationState.loading), false);
  await reply(page, "/branches", { isRepo: true, current: "main", branches: ["main"] });
  await reply(page, "/worktrees", { worktrees: [] });
  await page.waitForFunction(() => window.navigationState.branch === 'main');
  await page.evaluate(() => { window.originalTranscript = document.querySelector('#transcript'); window.openChat('new'); });
  await reply(page, "/chats/new", snapshot("new", "updated transcript"));
  await page.getByText("updated transcript", { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => document.querySelector('#transcript') === window.originalTranscript), true);
});

test("late snapshots cannot reopen previous threads or a cleared selection", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.openChat('a'); window.openChat('b'); });
  await reply(page, "/chats/b", snapshot("b", "selected B"));
  await page.getByText("selected B", { exact: true }).waitFor();
  await reply(page, "/chats/a", snapshot("a", "late A"));
  await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 50)));
  assert.equal(await page.locator("#transcript").textContent(), "selected B");
  await page.evaluate(() => { window.openChat('c'); window.clearChat(); });
  await reply(page, "/chats/c", snapshot("c", "late C"));
  await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 50)));
  assert.equal(await page.evaluate(() => window.navigationState.id), null);
  assert.equal(await page.locator("#transcript").textContent(), "");
});

test("refresh and Git metadata preserve updates received while the request was pending", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.seed('a', 'original'); window.openChat('a'); });
  await waitForRequest(page, "/chats/a");
  await page.evaluate(() => window.change('a', 'new stream content'));
  await reply(page, "/chats/a", snapshot("a", "stale snapshot"));
  await reply(page, "/branches", { isRepo: true, current: "main", branches: ["main"] });
  await page.evaluate(() => window.change('a', 'latest stream content'));
  await reply(page, "/worktrees", { worktrees: [] });
  await page.waitForFunction(() => window.navigationState.branch === 'main');
  assert.equal(await page.locator("#transcript").textContent(), "latest stream content");
});

test("diagnostics record paint, request phases and browser stalls, survive reload and can be copied or cleared", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.seed('metric', 'private message text'); window.openChat('metric'); });
  await page.waitForFunction(() => window.metrics().samples.at(-1)?.paintOpportunityMs !== undefined);
  await page.evaluate(() => new Promise(resolve => setTimeout(() => {
    const end = performance.now() + 100; while (performance.now() < end) {}
    resolve();
  }, 0)));
  await reply(page, "/chats/metric", snapshot("metric", "private updated text"));
  await reply(page, "/branches", { isRepo: true, current: "main", branches: ["main"] });
  await reply(page, "/worktrees", { worktrees: [] });
  await page.waitForFunction(() => window.metrics().samples.at(-1).spans.some(span => span.phase === 'git.worktrees'));
  const report = await page.evaluate(() => window.metrics());
  const sample = report.samples.at(-1);
  assert.equal(sample.cached, true);
  assert.equal(sample.outcome, "ready");
  assert.ok(sample.paintOpportunityMs >= sample.commitMs);
  for (const phase of ['chat.endpoint', 'chat.headers', 'chat.body', 'chat.json', 'chat.normalize', 'chat.total', 'cache.save', 'git.branches', 'git.worktrees']) {
    assert.ok(sample.spans.some(span => span.phase === phase), `missing ${phase}`);
  }
  assert.ok(!JSON.stringify(report).includes('private message'));
  if (report.longTasksSupported) await page.waitForFunction(() => window.metrics().samples.at(-1).longTasks.some(task => task.durationMs >= 90));
  await page.waitForFunction(() => {
    const samples = JSON.parse(localStorage.getItem('solomon.chat-navigation-performance.v1') ?? '[]');
    return samples.at(-1)?.spans.some(span => span.phase === 'git.worktrees');
  });
  await page.reload();
  await page.waitForFunction(() => Boolean(window.metrics));
  assert.equal(await page.evaluate(() => window.metrics().samples.at(-1).id), sample.id);
  await page.evaluate(() => { window.runtime = { ClipboardSetText: async text => { window.copiedReport = text; return true; } }; window.showPanel(); });
  await page.getByRole('button', { name: 'Copy report', exact: true }).click();
  await page.waitForFunction(() => Boolean(window.copiedReport));
  assert.equal(await page.evaluate(() => JSON.parse(window.copiedReport).samples.at(-1).id), sample.id);
  await page.getByRole('button', { name: 'Clear measurements', exact: true }).click();
  assert.equal(await page.evaluate(() => window.metrics().samples.length), 0);
});


test("queued prompts scroll after three rows and can be removed locally during a run", async t => {
  const page = await fixture(t);
  const queue = page.getByRole("list", { name: "Queued messages" });
  await page.evaluate(() => {
    window.seedRunning('queue');
    for (const id of ['a', 'b', 'c']) window.sendMessage('queue',{id,role:'user',content:id});
  });
  await queue.getByRole("button", { name: "Remove queued message 3" }).waitFor();
  const dimensions = element => ({ height: element.clientHeight, content: element.scrollHeight, row: element.firstElementChild.offsetHeight });
  const blur = await queue.evaluate(element => ({
    background: getComputedStyle(element.previousElementSibling).backdropFilter,
    list: getComputedStyle(element).backdropFilter,
    row: getComputedStyle(element.firstElementChild).filter,
  }));
  assert.deepEqual(blur, { background: "blur(18px)", list: "none", row: "none" });
  const three = await queue.evaluate(dimensions);
  assert.equal(three.height, three.row * 3);
  assert.equal(three.height, three.content);

  await page.evaluate(() => window.sendMessage('queue',{id:'d',role:'user',content:'d'}));
  const fourth = queue.getByRole("button", { name: "Remove queued message 4" });
  await fourth.waitFor();
  const four = await queue.evaluate(dimensions);
  assert.equal(four.height, three.height);
  assert.equal(four.content, four.row * 4);
  await fourth.click();
  await page.waitForFunction(() => window.runtimeState.queues.queue?.length === 3);
  assert.deepEqual(await page.evaluate(() => window.runtimeState.queues.queue.map(message => message.id)),['a','b','c']);

  await page.evaluate(() => window.removeQueuedMessage('queue','message'));
  assert.equal(await page.evaluate(() => window.pending.length),0);
  assert.equal(await page.evaluate(() => window.runtimeState.error),'');
});

test("a queued prompt can end the turn and be sent before the others", async t => {
  const page = await fixture(t);
  const queue = page.getByRole("list", { name: "Queued messages" });
  const order = () => page.evaluate(() => window.runtimeState.queues.queue?.map(message => message.id));
  await page.evaluate(() => {
    window.seedRunning('queue');
    window.openChat('queue');
    for (const id of ['a', 'b']) window.sendMessage('queue',{id,role:'user',content:id});
  });
  await reply(page,'/chats/queue',{...snapshot('queue','Working'),status:'running'});
  await waitForRequest(page,'/chats/queue/events');
  await page.evaluate(() => window.openStream('/chats/queue/events'));

  await queue.getByRole("button", { name: "Send queued message 2 now" }).click();
  const first = queue.getByRole("button", { name: "Send queued message 1 now" });
  await waitForRequest(page,'/posted-messages');
  assert.deepEqual(await order(),['b','a']);
  assert.equal(await first.getAttribute("aria-pressed"),"true");
  await reply(page,'/posted-messages',{accepted:false});
  await waitForRequest(page,'/posted-messages/b');
  assert.equal(await page.evaluate(() => window.pending.find(request => request.path.endsWith('/posted-messages/b')).method),'PUT');
  await reply(page,'/posted-messages/b',{accepted:false});
  await page.waitForFunction(() => !window.runtimeState.queues.queue[0].sendNow);

  await first.click();
  await reply(page,'/posted-messages',{accepted:false});
  await reply(page,'/posted-messages/b',{accepted:true});
  assert.equal(await page.evaluate(() => window.pending.some(request => request.path.endsWith('/messages'))),false);
  await page.evaluate(() => { window.streamEvent({type:'run_end',exit_code:0,seq:1}); window.closeStream(); });
  await reply(page,'/chats/queue',snapshot('queue','Working'));
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual(await order(),['a']);
  assert.equal(await page.evaluate(() => window.runtimeState.error),'');
});

async function runningQueue(page, ids) {
  await page.evaluate(ids => {
    window.seedRunning('queue');
    window.openChat('queue');
    for (const id of ids) window.sendMessage('queue',{id,role:'user',content:id});
  }, ids);
  await reply(page,'/chats/queue',{...snapshot('queue','Working'),status:'running'});
  await waitForRequest(page,'/chats/queue/events');
  await page.evaluate(() => window.openStream('/chats/queue/events'));
}
const queueState = page => page.evaluate(() => ({
  queue: (window.runtimeState.queues.queue ?? []).map(message => message.id),
  sends: window.pending.filter(request => request.path.endsWith('/chats/queue/messages')).length,
  shown: window.runtimeState.chats.find(chat => chat.id === 'queue').messages.map(message => message.content),
  status: window.runtimeState.chats.find(chat => chat.id === 'queue').status,
}));

test("stopping a run sends the next queued prompt once the server has stopped", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a','b']);
  await page.evaluate(() => window.stopChat('queue'));
  await reply(page,'/stop',{stopping:true});
  await reply(page,'/chats/queue',{...snapshot('queue','Working'),status:'running'});
  await waitForRequest(page,'/chats/queue');
  assert.deepEqual(await queueState(page),{queue:['a','b'],sends:0,shown:['Working'],status:'interrupted'});
  await reply(page,'/chats/queue',{...snapshot('queue','Working'),status:''});
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual(await queueState(page),{queue:['b'],sends:1,shown:['Working','a'],status:'running'});

  await page.evaluate(() => window.stopChat('queue'));
  await reply(page,'/stop',{stopping:true});
  await reply(page,'/chats/queue',{...snapshot('queue','Working'),status:''});
  await page.waitForFunction(() => !window.runtimeState.queues.queue);
  assert.equal((await queueState(page)).shown.at(-1),'b');
});

test("a prompt delivered just before the stop is not sent again", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a','b']);
  await page.evaluate(() => window.stopChat('queue'));
  await reply(page,'/stop',{stopping:true});
  const stopped = snapshot('queue','Working');
  await reply(page,'/chats/queue',{...stopped,messages:[...stopped.messages,{id:'saved',requestId:'a',role:'user',content:'a'}]});
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual(await queueState(page),{queue:[],sends:1,shown:['Working','a','b'],status:'running'});
});

test("a failed run holds the queue but not a prompt sent now", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a','b']);
  const arrow = page.getByRole("button", { name: "Send queued message 2 now" });
  const fail = async seq => {
    await page.evaluate(seq => { window.streamEvent({type:'error',error:'boom',seq}); window.closeStream(); },seq);
    await reply(page,'/chats/queue',snapshot('queue','Working'));
  };
  await arrow.click();
  await reply(page,'/posted-messages',{accepted:false});
  await reply(page,'/posted-messages/b',{accepted:true});
  await fail(1);
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual((await queueState(page)).queue,['a']);

  await page.evaluate(() => window.openStream('/chats/queue/messages'));
  await fail(1);
  await page.waitForFunction(() => window.runtimeState.chats.find(chat => chat.id === 'queue').status === 'error');
  await page.waitForTimeout(200);
  assert.deepEqual((({queue,sends}) => ({queue,sends}))(await queueState(page)),{queue:['a'],sends:0});
  await page.getByRole("button", { name: "Send queued message 1 now" }).click();
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual((await queueState(page)).queue,[]);
});

test("a late reply to send now never ends the turn that answers the prompt", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a']);
  await page.getByRole("button", { name: "Send queued message 1 now" }).click();
  await waitForRequest(page,'/posted-messages');
  await page.evaluate(() => window.stopChat('queue'));
  await reply(page,'/stop',{stopping:true});
  await reply(page,'/chats/queue',snapshot('queue','Working'));
  await waitForRequest(page,'/chats/queue/messages');
  await reply(page,'/posted-messages',{accepted:false});
  await page.waitForTimeout(200);
  assert.equal(await page.evaluate(() => window.pending.some(request => request.path.endsWith('/posted-messages/a'))),false);
});

test("a prompt removed while it is being handed over is taken back afterwards", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a']);
  await page.getByRole("button", { name: "Send queued message 1 now" }).click();
  await waitForRequest(page,'/posted-messages');
  await page.evaluate(() => window.removeQueuedMessage('queue','a'));
  await reply(page,'/posted-messages/a',{withdrawn:false});
  await reply(page,'/posted-messages',{accepted:true});
  await waitForRequest(page,'/posted-messages/a');
  assert.equal(await page.evaluate(() => window.pending.find(request => request.path.endsWith('/posted-messages/a')).method),'DELETE');
});

const busy = {error:'chat is already running'};
const otherRun = page => page.evaluate(chat => {
  window.openStream('/chats/queue/events');
  window.streamEvent({type:'chat_start',chat,user:{id:'stream-user-other',role:'user',content:'other'},seq:1});
}, {...snapshot('queue','Working'),status:'running'});

test("a prompt refused because another window started a run returns to the queue", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.seed('queue','Working'); window.openChat('queue'); });
  await reply(page,'/chats/queue',snapshot('queue','Working'));
  await page.evaluate(() => window.sendMessage('queue',{id:'a',role:'user',content:'a'}));
  await waitForRequest(page,'/chats/queue/messages');
  await page.evaluate(() => window.sendMessage('queue',{id:'b',role:'user',content:'b'}));
  await reply(page,'/chats/queue/messages',busy,409);
  await waitForRequest(page,'/chats/queue/events');
  await otherRun(page);
  await page.getByText('other',{exact:true}).waitFor();
  assert.deepEqual(await queueState(page),{queue:['a','b'],sends:0,shown:['Working','other'],status:'running'});
  assert.equal(await page.evaluate(() => window.runtimeState.error),'');

  await page.evaluate(() => window.closeStream());
  const done = snapshot('queue','Working');
  done.messages.push({id:'other',role:'user',content:'other'},{id:'reply',role:'assistant',content:'Done'});
  await reply(page,'/chats/queue',done);
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual(await queueState(page),{queue:['b'],sends:1,shown:['Working','other','Done','a'],status:'running'});
});

test("a refused prompt can be sent now and survives stopping the other run", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a']);
  const arrow = page.getByRole("button", { name: "Send queued message 1 now" });
  await arrow.click();
  await reply(page,'/posted-messages',{accepted:false});
  await reply(page,'/posted-messages/a',{accepted:true});
  await page.evaluate(() => window.closeStream());
  await reply(page,'/chats/queue',snapshot('queue','Working'));
  await reply(page,'/chats/queue/messages',busy,409);
  await waitForRequest(page,'/chats/queue/events');
  await otherRun(page);
  await arrow.click();
  await reply(page,'/posted-messages',{accepted:false});
  await reply(page,'/posted-messages/a',{accepted:true});
  await page.evaluate(() => window.stopChat('queue'));
  await waitForRequest(page,'/stop');
  assert.doesNotMatch(await page.evaluate(() => window.pending.find(request => request.path.endsWith('/stop')).query),/request_id=a/);
  await reply(page,'/stop',{stopping:true});
  await reply(page,'/chats/queue',snapshot('queue','Working'));
  await waitForRequest(page,'/chats/queue/messages');
  assert.deepEqual((await queueState(page)).queue,[]);
});

test("the queue waits when the server goes away during a run", async t => {
  const page = await fixture(t);
  await runningQueue(page,['a']);
  await page.evaluate(() => { window.streamEvent({type:'chat_interrupted'}); window.closeStream(); });
  await reply(page,'/chats/queue',{error:'shutting down'},503);
  await page.waitForFunction(() => window.runtimeState.error !== '');
  await page.waitForTimeout(200);
  assert.deepEqual((({queue,sends}) => ({queue,sends}))(await queueState(page)),{queue:['a'],sends:0});
});

test("streaming deletion waits for shutdown before deleting or sending the queue", async t => {
  const page = await fixture(t);
  await page.evaluate(() => {
    window.seedRunning('running');
    window.sendMessage('running',{id:'queued-next',role:'user',content:'Next'});
    window.sendMessage('running',{id:'queued-remove',role:'user',content:'Remove'});
  });
  await page.waitForFunction(() => window.runtimeState.queues.running?.length === 2);
  await page.evaluate(() => { window.deletionFinished = false; void window.deleteMessage('running','message').then(() => { window.deletionFinished = true; }); });
  const running = {...snapshot('running','Streaming answer'),status:'running'};
  await reply(page,'/chats/running',running);
  await waitForRequest(page,'/stop');
  await page.evaluate(() => window.removeQueuedMessage('running','queued-remove'));
  await page.waitForFunction(() => window.runtimeState.queues.running?.length === 1);
  await reply(page,'/stop',{});
  await reply(page,'/chats/running',running);
  assert.equal(await page.evaluate(() => window.pending.some(request => request.path.endsWith('/messages/message') || request.path.endsWith('/messages'))),false);
  await reply(page,'/chats/running',snapshot('running','Stopped answer'));
  await waitForRequest(page,'/messages/message');
  assert.equal(await page.evaluate(() => window.pending.some(request => request.path.endsWith('/messages'))),false);
  await reply(page,'/messages/message',{...snapshot('running',''),messages:[]});
  await page.waitForFunction(() => window.deletionFinished);
  await waitForRequest(page,'/messages');
  assert.equal(await page.evaluate(() => window.runtimeState.error),'');
  assert.equal(await page.evaluate(() => window.runtimeState.queues.running?.length ?? 0),0);
});


test("stream completion preserves Git metadata loaded after stream attachment", async t => {
  const page = await fixture(t);
  await page.evaluate(() => { window.seedRunning('metadata'); window.openChat('metadata'); });
  await waitForRequest(page,'/events');
  await reply(page,'/chats/metadata',{...snapshot('metadata','Streaming'),status:'running'});
  await reply(page,'/branches',{isRepo:true,current:'main',branches:['main']});
  await reply(page,'/worktrees',{worktrees:[{path:'/tmp/project',branch:'main',current:true,bare:false}]});
  await page.waitForFunction(() => window.runtimeState.chats.find(chat => chat.id === 'metadata')?.worktree === 'local');
  await page.evaluate(() => {
    const index = window.pending.findIndex(request => request.path.endsWith('/events'));
    const [request] = window.pending.splice(index,1);
    request.resolve(new Response('',{headers:{'Content-Type':'text/event-stream'}}));
  });
  await reply(page,'/chats/metadata',snapshot('metadata','Finished'));
  await page.getByText('Finished',{exact:true}).waitFor();
  const context = await page.evaluate(() => { const chat = window.runtimeState.chats.find(chat => chat.id === 'metadata'); return {branch:chat.branch,worktree:chat.worktree}; });
  assert.deepEqual(context,{branch:'main',worktree:'local'});
});
