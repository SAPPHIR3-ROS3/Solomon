import { execFile, spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";
import { createInput } from "./webkit-driver/input.mjs";

// An isolated GTK window under Xvfb: the same WebKitGTK engine as Wails on
// Linux, without attaching to or restarting the user's desktop application.
export async function launchDesktopWebKit() {
  const dir = await mkdtemp(join(tmpdir(), "solomon-webkit-"));
  const binary = join(dir, "driver");
  const cleanup = () => rm(dir, { recursive: true, force: true });
  try {
    await promisify(execFile)("go", ["build", "-tags", "webkitdriver", "-o", binary, "./gui/scripts/webkit-driver"], { cwd: fileURLToPath(new URL("../../", import.meta.url)), env: {...process.env, CGO_ENABLED: "1"} });
  } catch (error) {
    await cleanup();
    throw error;
  }
  const child = spawn("xvfb-run", ["-a", binary], { stdio: ["pipe", "pipe", "pipe"], env: {...process.env, GDK_BACKEND: "x11", WAYLAND_DISPLAY: "", SOLOMON_TEST_ISOLATED_DISPLAY: "1"} });
  const pending = new Map();
  let sequence = 0;
  let stderr = "";
  child.stderr.on("data", chunk => { stderr = (stderr + chunk).slice(-4000); });
  const fail = error => { for (const task of pending.values()) { clearTimeout(task.timer); task.reject(error); } pending.clear(); };
  child.on("error", fail);
  child.once("close", () => cleanup().catch(error => console.error(error)));
  child.on("exit", code => fail(new Error(`WebKitGTK driver exited (${code}): ${stderr}`)));
  createInterface({ input: child.stdout }).on("line", line => {
    let reply;
    try { reply = JSON.parse(line); } catch { return; }
    const task = pending.get(reply.id);
    if (!task) return;
    pending.delete(reply.id);
    clearTimeout(task.timer);
    if (reply.error) task.reject(new Error(reply.error)); else task.resolve(reply.value);
  });
  const request = (method, args = {}) => new Promise((resolve, reject) => {
    const id = ++sequence;
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`WebKitGTK ${method} timed out: ${stderr}`)); }, 60000);
    pending.set(id, { resolve, reject, timer });
    child.stdin.write(JSON.stringify({ id, method, ...args }) + "\n");
  });
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
  let timeout = 60000;
  const run = expression => request("evaluate", { script: `JSON.parse(JSON.stringify((${expression}) ?? null))` });
  const waitFor = async expression => {
    const deadline = Date.now() + timeout;
    while (Date.now() < deadline) { if (await run(`Boolean(${expression})`)) return; await pause(20); }
    throw new Error(`WebKitGTK condition timed out: ${expression}`);
  };
  const call = (fn, arg) => `(${fn.toString()})(${JSON.stringify(arg) ?? "undefined"})`;
  const evaluate = (fn, arg) => run(call(fn, arg));
  const waitForFunction = (fn, arg) => waitFor(call(fn, arg));
  const version = await request("version");
  return {
    version: () => version,
    newPage: async () => ({
      setDefaultTimeout: value => { timeout = value; },
      on: () => {}, // Errors are collected in the injected page script below.
      goto: async url => {
        await request("goto", { url });
        const deadline = Date.now() + timeout;
        while (!await request("loaded")) { if (Date.now() > deadline) throw new Error("WebKitGTK load timed out"); await pause(20); }
      },
      evaluate, waitForFunction, waitForTimeout: pause,
      setViewportSize: async ({ width, height }) => {
        await request("resize", { x: width, y: height });
        await waitFor(`innerWidth === ${width} && innerHeight === ${height}`);
      },
      ...createInput({ request, run, waitFor }),
      nativeDrop: (paths, x, y) => request("nativeDrop", {paths, x, y}),
    }),
    close: async () => {
      if (child.exitCode === null) { await request("close"); child.stdin.end(); }
    },
  };
}
