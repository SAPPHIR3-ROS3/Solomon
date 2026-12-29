import assert from "node:assert/strict";
import { mock, test } from "node:test";
import type { QueueStatus } from "../src/gate.ts";
import { plainText, type ChatMessage, type Step, type ToolCall } from "../src/history.ts";
import type { Load } from "../src/resources.ts";
import { ClaudeRunner } from "../src/runner.ts";
import { ResumeError, type SessionSetup } from "../src/session.ts";

type Opened = { setup: SessionSetup; steps: Step[]; closed: boolean; exit: (error: Error) => void };

const settled = () => new Promise<void>((resolve) => setImmediate(resolve));

function harness(opts: { gated?: boolean; broken?: boolean } = {}) {
  const sessions: Opened[] = [];
  const releases: Array<() => void> = [];
  const load: Load = { cpu: 0, memory: 0 };
  const runner = new ClaudeRunner("", {
    sampleMs: 2 ** 30,
    idleMs: 60_000,
    gauge: { async sample() {}, load: () => load },
    open(setup, exit) {
      const opened: Opened = { setup, steps: [], closed: false, exit };
      const index = sessions.push(opened);
      const closing = new AbortController();
      return {
        async ask(step, _onDelta, started) {
          opened.steps.push(step);
          started();
          if (opts.gated) await new Promise<void>((resolve) => { releases.push(resolve); closing.signal.addEventListener("abort", () => resolve(), { once: true }); });
          if (opened.closed) throw new Error("Claude sidecar request cancelled");
          if (opts.broken && setup.saved) throw new ResumeError("unreadable");
          const prompt = plainText(step.prompt);
          if (prompt.includes("fail")) throw new Error("API Error: 500");
          const tools = prompt.endsWith("tool");
          return { content: tools ? "" : "done", toolCalls: tools ? [{ id: "call-" + index, name: "search", arguments: "{}" }] : [], finishReason: tools ? "tool_calls" : "stop" };
        },
        async suggestion() { return setup.suggest ? "run the tests" : ""; },
        async snapshot() { return { id: "session", transcript: "process " + index }; },
        async close() {
          opened.closed = true;
          closing.abort();
          await settled();
        },
      };
    },
  });
  return { runner, sessions, releases, load };
}

const signal = new AbortController().signal;
const user = (content: string): ChatMessage => ({ role: "user", content });
const ask = (runner: ClaudeRunner, messages: ChatMessage[], session?: string, onQueue?: (status: QueueStatus) => void, conversation = "chat") => runner.complete({ model: "m", messages, tools: [], session, conversation }, () => {}, signal, onQueue);
const answered = (messages: ChatMessage[], calls: ToolCall[], output = "found"): ChatMessage[] => [...messages, { role: "assistant", content: "", tool_calls: calls }, ...calls.map((call) => ({ role: "tool", tool_call_id: call.id, content: output }))];
const done = (messages: ChatMessage[], next: string): ChatMessage[] => [...messages, { role: "assistant", content: "done" }, user(next)];

function logged() {
  const lines: Array<Record<string, any>> = [];
  const write = mock.method(process.stdout, "write", (text: string) => {
    if (String(text).startsWith('{"level"')) lines.push(JSON.parse(text));
    return true;
  });
  return { lines, restore: () => write.mock.restore() };
}

test("one process serves a chat until it is idle for the whole limit", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { runner, sessions } = harness();
  let messages = [user("use a tool")];
  const asked = await ask(runner, messages, "");
  assert.equal(asked.session, undefined);
  t.mock.timers.tick(3_600_000);
  assert.equal(sessions[0].closed, false);
  messages = answered(messages, asked.toolCalls);
  let last = await ask(runner, messages, "");
  assert.deepEqual(sessions[0].steps[1], { results: [{ id: "call-1", output: [{ type: "text", text: "found" }] }], prompt: [] });
  t.mock.timers.tick(59_999);
  messages = done(messages, "thanks");
  last = await ask(runner, messages, last.session);
  t.mock.timers.tick(59_999);
  assert.equal(sessions[0].closed, false);
  t.mock.timers.tick(1);
  assert.equal(sessions[0].closed, true);
  await ask(runner, done(messages, "again"), last.session);
  assert.equal(sessions.length, 2);
  assert.equal(sessions[1].setup.saved?.transcript, "process 1");
  assert.equal(plainText(sessions[1].steps[0].prompt), "again");
  await runner.close();
  assert.equal(sessions[1].closed, true);
});

test("the end of a turn starts the idle time of a process that waits for tools", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { runner, sessions, load } = harness();
  const log = logged();
  try {
    let messages = [user("hello")];
    const { session } = await ask(runner, messages, "");
    messages = done(messages, "use a tool");
    let asked = await ask(runner, messages, session);
    runner.endTurn("chat", "stopped");
    messages = [...answered(messages, asked.toolCalls, "interrupted"), user("use another tool")];
    asked = await ask(runner, messages, session);
    assert.deepEqual(sessions[0].steps[2], { results: [{ id: "call-1", output: [{ type: "text", text: "interrupted" }] }], prompt: [{ type: "text", text: "use another tool" }] });
    t.mock.timers.tick(3_600_000);
    assert.equal(sessions[0].closed, false);
    runner.endTurn("chat", "failed");
    t.mock.timers.tick(60_000);
    assert.equal(sessions[0].closed, true);
    messages = [...answered(messages, asked.toolCalls, "late"), user("use a tool")];
    await ask(runner, messages, session);
    assert.equal(sessions[1].setup.saved?.transcript, "process 1");
    assert.match(plainText(sessions[1].steps[0].prompt), /use another tool[^]*late[^]*use a tool$/);
    load.memory = 0.8;
    runner.endTurn("chat", "finished");
    assert.equal(sessions[1].closed, true);
    runner.endTurn("unknown", "finished");
    await runner.close();
    const events = log.lines.map((line) => [line.event, line.reason ?? line.source].filter(Boolean).join(": "));
    assert.deepEqual(events, ["process opened: new chat", "waiting for tools", "turn ended: stopped", "waiting for tools", "turn ended: failed", "process closed: idle for 60 seconds", "process opened: saved session", "waiting for tools", "turn ended: finished", "process closed: CPU or memory above 80%", "turn ended: finished"]);
    assert.ok(log.lines.every((line) => line.level === "info" && line.chat));
  } finally {
    log.restore();
  }
});

test("a failed request or a process that ends by itself is logged and replaced", async () => {
  const { runner, sessions } = harness();
  const log = logged();
  try {
    let messages = [user("hello")];
    const { session } = await ask(runner, messages, "");
    sessions[0].exit(new Error("exit code 1"));
    messages = done(messages, "fail");
    await assert.rejects(ask(runner, messages, session), /500/);
    await ask(runner, [...messages.slice(0, -1), user("retry")], session);
    assert.equal(sessions.length, 3);
    assert.deepEqual(log.lines.filter((line) => line.level === "error").map((line) => [line.event, line.error]), [["process closed", "exit code 1"], ["request failed", "API Error: 500"]]);
    await runner.close();
  } finally {
    log.restore();
  }
});

test("an edited chat, new instructions or an unreadable session start another process", async () => {
  const { runner, sessions } = harness({ broken: true });
  const messages = [user("hello")];
  const { session } = await ask(runner, messages, "");
  await ask(runner, [{ role: "system", content: "changed" }, ...done(messages, "again")], session);
  assert.equal(sessions[0].closed, true);
  assert.deepEqual(sessions.map((entry) => entry.setup.saved?.id), [undefined, "session", undefined]);
  assert.match(plainText(sessions[2].steps[0].prompt), /hello[^]*done[^]*again$/);
  await ask(runner, done([user("edited")], "again"), session);
  assert.equal(sessions[2].closed, true);
  assert.equal(sessions[3].setup.saved, null);
  await runner.close();
});

test("a request without a session field, such as a title, never touches the chat", async () => {
  const { runner, sessions } = harness();
  await ask(runner, [user("hello")], "");
  assert.equal((await ask(runner, [user("title")])).session, undefined);
  assert.equal(sessions[1].setup.save, false);
  assert.deepEqual(sessions.map((entry) => entry.closed), [false, true]);
  await runner.close();
});

test("requests run without a fixed limit while resources are available", async () => {
  const { runner, sessions, releases } = harness({ gated: true });
  const running = Array.from({ length: 30 }, (_, index) => ask(runner, [user("chat " + index)], "", undefined, "chat " + index));
  await settled();
  assert.equal(sessions.length, 30);
  for (const release of releases) release();
  await Promise.all(running);
  await runner.close();
});

for (const resource of ["cpu", "memory"] as const) {
  test(`${resource} at 80% queues every request and closes idle processes`, async () => {
    const { runner, sessions, releases, load } = harness({ gated: true });
    const parent = [user("use a tool")];
    const asking = ask(runner, parent, "");
    const idle = ask(runner, [user("hello")], "", undefined, "idle");
    await settled();
    releases[0]();
    releases[1]();
    const asked = await asking;
    await idle;
    load[resource] = 0.8;
    const statuses: QueueStatus[][] = [[], [], []];
    const requests = [[user("busy")], answered(parent, asked.toolCalls), [user("last")]];
    const running = requests.map((history, index) => ask(runner, history, "", (status) => statuses[index].push(status), ["busy", "chat", "last"][index]));
    await settled();
    assert.deepEqual(sessions.map((entry) => entry.closed), [false, true, false]);
    assert.deepEqual(statuses, [[], [{ position: 1, reasons: [resource] }], [{ position: 2, reasons: [resource] }]]);
    releases[2]();
    await running[0];
    await settled();
    assert.equal(sessions[2].closed, true);
    assert.equal(sessions.length, 3);
    assert.equal(sessions[0].steps.length, 2);
    assert.deepEqual(statuses[1].at(-1), { position: 0, reasons: [] });
    assert.deepEqual(statuses[2].at(-1), { position: 1, reasons: [resource] });
    load[resource] = 0.79;
    await runner.refresh();
    await settled();
    assert.equal(sessions.length, 4);
    releases[3]();
    releases[4]();
    await Promise.all(running);
    await runner.close();
  });
}

test("the process of a queued request stays open until its turn", async () => {
  const { runner, sessions, releases, load } = harness({ gated: true });
  const first = ask(runner, [user("hello")], "");
  await settled();
  releases[0]();
  const { session } = await first;
  const busy = ask(runner, [user("busy")], "", undefined, "busy");
  await settled();
  load.cpu = 1;
  const next = ask(runner, done([user("hello")], "again"), session);
  await runner.refresh();
  assert.equal(sessions[0].closed, false);
  releases[1]();
  await busy;
  await settled();
  releases[2]();
  await next;
  assert.equal(sessions[0].steps.length, 2);
  await runner.close();
});

test("a cancelled request leaves the queue, or closes its process, at once", async () => {
  const { runner, sessions, load, releases } = harness({ gated: true });
  load.cpu = 1;
  const controllers = [new AbortController(), new AbortController()];
  const cancellable = (content: string, index: number) => runner.complete({ model: "m", messages: [user(content)], tools: [], session: "", conversation: content }, () => {}, controllers[index].signal);
  const busy = cancellable("busy", 0);
  const cancelled = cancellable("cancelled", 1);
  const next: QueueStatus[] = [];
  const last = ask(runner, [user("last")], undefined, (status) => next.push(status));
  controllers[1].abort();
  await assert.rejects(cancelled, /cancelled/);
  assert.deepEqual(next.map((status) => status.position), [2, 1]);
  await settled();
  controllers[0].abort();
  await assert.rejects(busy, /cancelled/);
  assert.equal(sessions[0].closed, true);
  await settled();
  releases.at(-1)!();
  await last;
  assert.equal(sessions.length, 2);
  await runner.close();
});

test("closing stops running and queued requests", async () => {
  const { runner, sessions, load } = harness({ gated: true });
  load.memory = 1;
  const running = assert.rejects(ask(runner, [user("running")], ""), /cancelled/);
  const queued = assert.rejects(ask(runner, [user("queued")], ""), /shutting down/);
  await settled();
  await runner.close();
  await Promise.all([running, queued]);
  assert.equal(sessions[0].closed, true);
});

test("a suggestion comes only from an idle chat that asked for it", async () => {
  const { runner, sessions } = harness();
  const complete = (conversation: string, suggest: boolean, content: string) => runner.complete({ model: "m", messages: [user(content)], tools: [], session: "", conversation, suggest }, () => {}, signal);
  await complete("asked", true, "hello");
  await complete("silent", false, "hello");
  await complete("busy", true, "use a tool");
  assert.deepEqual(sessions.map((session) => session.setup.suggest), [true, false, true]);
  assert.deepEqual(await Promise.all(["asked", "silent", "busy", "unknown"].map((id) => runner.suggestion(id))), ["run the tests", "", "", ""]);
  await runner.close();
});
