import assert from "node:assert/strict";
import { mkdir, mkdtemp, readdir, rm, symlink, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { decodeSnapshot, encodeSnapshot, newSessionID, SessionFile } from "../src/snapshot.ts";

test("a saved session survives encoding and damaged data is ignored", () => {
  const snapshot = { count: 2, digest: "d", calls: ["a"], id: "s", transcript: "{}\n" };
  assert.deepEqual(decodeSnapshot(encodeSnapshot(snapshot)), snapshot);
  assert.equal(decodeSnapshot(""), null);
  assert.equal(decodeSnapshot("bm90IGd6aXA="), null);
});

test("the session file leaves nothing on disk once it is removed", async () => {
  const home = await mkdtemp(join(tmpdir(), "claude-session-"));
  const previous = process.env.CLAUDE_CONFIG_DIR;
  process.env.CLAUDE_CONFIG_DIR = home;
  try {
    const file = (await SessionFile.in(home))!;
    await file.write("one", "transcript");
    const [project] = await readdir(join(home, "projects"));
    await mkdir(join(home, "projects", project, "one"));
    await writeFile(join(home, "projects", project, "other.jsonl"), "kept");
    assert.equal(await file.read("one"), "transcript");
    await file.remove("one");
    assert.deepEqual(await readdir(join(home, "projects", project)), ["other.jsonl"]);
    assert.equal(await file.read("one"), "");
  } finally {
    if (previous === undefined) delete process.env.CLAUDE_CONFIG_DIR;
    else process.env.CLAUDE_CONFIG_DIR = previous;
    await rm(home, { recursive: true });
  }
});

test("transcripts abandoned by a killed sidecar are removed after a day", async () => {
  const home = await mkdtemp(join(tmpdir(), "claude-session-"));
  const cwd = join(home, "cwd");
  const previous = process.env.CLAUDE_CONFIG_DIR;
  process.env.CLAUDE_CONFIG_DIR = home;
  try {
    await mkdir(cwd);
    await (await SessionFile.in(home))!.write("seed", "");
    const [parent] = await readdir(join(home, "projects"));
    const directory = join(home, "projects", parent + "-cwd");
    await mkdir(directory);
    const [old, recent] = [newSessionID(), newSessionID()];
    assert.match(old, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    for (const name of [old, recent, "user-session"]) await writeFile(join(directory, name + ".jsonl"), "");
    const twoDaysAgo = Date.now() / 1000 - 172_800;
    for (const name of [old, "user-session"]) await utimes(join(directory, name + ".jsonl"), twoDaysAgo, twoDaysAgo);
    await symlink(cwd, join(home, "link"), "junction");
    await SessionFile.in(join(home, "link"));
    assert.deepEqual((await readdir(directory)).sort(), [recent + ".jsonl", "user-session.jsonl"]);
  } finally {
    if (previous === undefined) delete process.env.CLAUDE_CONFIG_DIR;
    else process.env.CLAUDE_CONFIG_DIR = previous;
    await rm(home, { recursive: true });
  }
});
