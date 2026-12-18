import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdir } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const repository = fileURLToPath(new URL("../../..", import.meta.url));
let built;

function buildDaemon() {
  if (process.env.SOLOMON_TEST_BINARY) return Promise.resolve(process.env.SOLOMON_TEST_BINARY);
  built ??= (async () => {
    const directory = path.join(tmpdir(), "solomon-gui-test-daemon");
    await mkdir(directory, { recursive: true });
    const binary = path.join(directory, process.platform === "win32" ? "solomon.exe" : "solomon");
    await promisify(execFile)("go", ["build", "-o", binary, "./cmd/solomon"], { cwd: repository });
    return binary;
  })();
  return built;
}

async function freePort() {
  const listener = createServer();
  listener.listen(0, "127.0.0.1");
  await once(listener, "listening");
  const { port } = listener.address();
  await new Promise(resolve => listener.close(resolve));
  return port;
}

export async function startDaemon(home) {
  const binary = await buildDaemon();
  const port = await freePort();
  const url = `http://127.0.0.1:${port}`;
  const child = spawn(binary, ["server", "run"], {
    cwd: home,
    env: { ...process.env, SOLOMON_HOME: home, SOLOMON_SERVER_PORT: String(port) },
    stdio: ["ignore", "pipe", "pipe"],
  });
  let log = "";
  child.stdout.on("data", data => { log += data; });
  child.stderr.on("data", data => { log += data; });
  const stop = async () => {
    if (child.exitCode !== null || child.signalCode !== null) return;
    const exited = once(child, "exit");
    child.kill("SIGTERM");
    await Promise.race([exited, new Promise(resolve => setTimeout(resolve, 5000))]);
    if (child.exitCode === null && child.signalCode === null) { child.kill("SIGKILL"); await exited; }
  };
  for (let attempt = 0; attempt < 400; attempt++) {
    if (child.exitCode !== null) throw new Error(`daemon exited: ${log}`);
    try { if ((await (await fetch(`${url}/health`)).json()).ok) return { url, proxy: { "/__solomon": { target: url, ws: true } }, stop }; } catch {}
    await new Promise(resolve => setTimeout(resolve, 50));
  }
  await stop();
  throw new Error(`daemon did not start: ${log}`);
}
