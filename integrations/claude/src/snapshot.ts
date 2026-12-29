import { randomUUID } from "node:crypto";
import { realpathSync } from "node:fs";
import { mkdir, readdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { gunzipSync, gzipSync } from "node:zlib";
import type { Mark } from "./history.ts";
import { log } from "./log.ts";

export type SavedSession = { id: string; transcript: string };
export type Snapshot = Mark & SavedSession;

const version = 1;
const maxEncodedLength = 24_000_000;
const maxProjectName = 200;
const idPrefix = "50100000-";
const abandonedMs = 24 * 60 * 60 * 1000;

export function encodeSnapshot(snapshot: Snapshot): string {
  const encoded = gzipSync(JSON.stringify({ version, ...snapshot })).toString("base64");
  if (encoded.length <= maxEncodedLength) return encoded;
  log("warning", "session too large to save", { bytes: encoded.length });
  return "";
}

export function decodeSnapshot(encoded: string): Snapshot | null {
  if (!encoded) return null;
  try {
    const { version: found, ...snapshot } = JSON.parse(gunzipSync(Buffer.from(encoded, "base64")).toString("utf8"));
    return found === version && typeof snapshot.id === "string" && typeof snapshot.transcript === "string" && Array.isArray(snapshot.calls) ? snapshot : null;
  } catch {
    return null;
  }
}

export function newSessionID(): string {
  return idPrefix + randomUUID().slice(idPrefix.length);
}

export class SessionFile {
  private static swept = new Set<string>();
  private directory: string;
  private constructor(directory: string) {
    this.directory = directory;
  }

  static async in(cwd: string): Promise<SessionFile | null> {
    // The CLI keeps Windows short names, which only the non-native realpath leaves alone.
    const project = realpathSync(cwd).replace(/[^a-zA-Z0-9]/g, "-");
    if (project.length > maxProjectName) return null;
    const directory = join(process.env.CLAUDE_CONFIG_DIR || join(homedir(), ".claude"), "projects", project);
    const file = new SessionFile(directory);
    if (!SessionFile.swept.has(directory)) {
      SessionFile.swept.add(directory);
      await file.removeAbandoned();
    }
    return file;
  }

  private async removeAbandoned() {
    for (const name of await readdir(this.directory).catch(() => [] as string[])) {
      if (!name.startsWith(idPrefix) || !name.endsWith(".jsonl")) continue;
      const info = await stat(join(this.directory, name)).catch(() => null);
      if (info && Date.now() - info.mtimeMs > abandonedMs) await this.remove(name.slice(0, -".jsonl".length));
    }
  }

  async write(id: string, transcript: string) {
    await mkdir(this.directory, { recursive: true, mode: 0o700 });
    await writeFile(this.path(id), transcript, { mode: 0o600 });
  }

  read(id: string): Promise<string> {
    return readFile(this.path(id), "utf8").catch(() => "");
  }

  async remove(id: string) {
    await rm(this.path(id), { force: true });
    await rm(join(this.directory, id), { force: true, recursive: true });
  }

  private path(id: string) {
    return join(this.directory, id + ".jsonl");
  }
}
