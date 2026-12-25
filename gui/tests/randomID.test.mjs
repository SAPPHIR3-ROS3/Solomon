import assert from "node:assert/strict";
import { webcrypto } from "node:crypto";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const { randomID } = await server.ssrLoadModule("/src/randomID.ts");
after(() => server.close());

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function withCrypto(value, run) {
  const original = Object.getOwnPropertyDescriptor(globalThis, "crypto");
  Object.defineProperty(globalThis, "crypto", { configurable: true, value });
  try { run(); } finally { Object.defineProperty(globalThis, "crypto", original); }
}

test("ids are generated on plain HTTP pages without crypto.randomUUID", () => {
  withCrypto({ getRandomValues: (bytes) => webcrypto.getRandomValues(bytes) }, () => {
    const first = randomID();
    const second = randomID();
    assert.match(first, uuid);
    assert.notEqual(first, second);
  });
});

test("ids are generated without any Web Crypto support", () => {
  withCrypto(undefined, () => assert.match(randomID(), uuid));
});

test("secure pages keep the native UUID generator", () => {
  withCrypto({ randomUUID: () => "native" }, () => assert.equal(randomID(), "native"));
});

