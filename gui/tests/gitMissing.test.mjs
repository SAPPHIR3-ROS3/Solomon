import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const originalFetch = globalThis.fetch, originalWindow = globalThis.window;
globalThis.window = Object.assign(new EventTarget(), { location: new URL("http://localhost/") });
after(() => { globalThis.fetch = originalFetch; globalThis.window = originalWindow; return server.close(); });
const git = await server.ssrLoadModule("/src/projects/git.ts");

const respond = (status, body) => { globalThis.fetch = async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }); };

test("missing Git surfaces a specific error on every read", async () => {
  respond(424, { error: "Git executable not found in PATH", code: "git_missing" });
  for (const read of [git.fetchProjectGitStatus, git.fetchProjectBranches, git.fetchProjectGitHistory, git.fetchProjectWorktrees, git.fetchHomeDirectoryBranches, git.fetchHomeDirectoryWorktrees]) {
    await assert.rejects(read("project"), (error) => error instanceof git.GitMissingError && error.message === git.GIT_MISSING_MESSAGE);
  }
});

test("other failures keep the generic error", async () => {
  respond(500, { error: "boom" });
  await assert.rejects(git.fetchProjectGitStatus("project"), (error) => !(error instanceof git.GitMissingError) && /Unable to read project Git status: 500/.test(error.message));
});

test("non repository folders resolve normally", async () => {
  respond(200, { staged: {}, changes: {}, isRepo: false });
  assert.equal((await git.fetchProjectGitStatus("project")).isRepo, false);
});
