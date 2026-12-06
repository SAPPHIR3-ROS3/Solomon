import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { existsSync } from 'node:fs';
import { mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { chromium } from 'playwright-core';

const fixture = `
import React from 'react';
import {createRoot} from 'react-dom/client';
import {WebApprovalCard} from '/src/chat/WebApprovalCard.tsx';
import {WebGrants} from '/src/settings/WebGrants.tsx';
import '/src/styles.css';
import '/src/chat/queue/style.css';
const root = createRoot(document.getElementById('root'));
window.showWebGrants = () => root.render(<WebGrants />);
root.render(<WebApprovalCard chatID="chat" projectID="project" running />);
`;
const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-web-permissions-'));
const server = await createServer({
 root: fileURLToPath(new URL('..', import.meta.url)),
 cacheDir,
 configFile: false,
 esbuild: { jsx: 'automatic' },
 server: { host: '127.0.0.1', port: 0, hmr: false },
 plugins: [{
  name: 'web-permissions-fixture',
  resolveId: id => id === '/__permissions.tsx' ? id : undefined,
  load: id => id === '/__permissions.tsx' ? fixture : undefined,
  configureServer(dev) {
   dev.middlewares.use((request, response, next) => {
    if (request.url !== '/__permissions') { next(); return; }
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><div id="root"></div><script type="module" src="/__permissions.tsx"></script>');
   });
  },
 }],
});
await server.listen();
const browser = await chromium.launch({
 executablePath: process.env.SOLOMON_TEST_BROWSER || ['/usr/bin/chromium', '/usr/bin/google-chrome'].find(existsSync),
 headless: true,
 args: ['--no-sandbox'],
});
after(async () => {
 await browser.close();
 await server.close();
 await rm(cacheDir, { recursive: true, force: true });
});
const page = await browser.newPage({ viewport: { width: 720, height: 600 } });
page.setDefaultTimeout(10000);
const load = async () => {
 await page.goto(server.resolvedUrls.local[0] + '__permissions');
 await page.waitForFunction(() => typeof window.showWebGrants === 'function');
};

test('web permission popup shows redirect and truncated URL, then sends a section decision', async () => {
 const longURL = 'https://studio.itch.io/demo/devlog/' + 'long-update-title-'.repeat(28);
 let approval = {
  id: 'web-approval', mode: 'ask-new-links', reusable: true, url: longURL,
  sections: ['https://studio.itch.io/demo', 'https://studio.itch.io'],
  redirects: [{ from: 'https://example.com/short', to: longURL, status: 302 }],
 };
 let decision;
 const endpoint = '**/__solomon/web-access/pending?*';
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'POST') {
   decision = route.request().postDataJSON();
   approval = undefined;
   await route.fulfill({ status: 204 });
  } else {
   await route.fulfill({ json: approval ? [approval] : [] });
  }
 });
 try {
  await load();
  const popup = page.getByRole('region', { name: 'Web access request' });
  await popup.waitFor();
  assert.match(await popup.locator('summary').innerText(), /1 redirect · 302/);
  const target = popup.locator('.chat-rate-limit-resume-models');
  assert.equal(await target.evaluate(node => node.scrollWidth > node.clientWidth), true);
  await target.focus();
  assert.equal(await popup.getByRole('tooltip').innerText(), longURL);
  await popup.getByRole('combobox').selectOption('https://studio.itch.io');
  await popup.getByRole('button', { name: 'Allow section for this chat' }).click();
  await popup.waitFor({ state: 'detached' });
  assert.deepEqual(decision, { id: 'web-approval', action: 'chat-section', section: 'https://studio.itch.io' });
 } finally {
  await page.unroute(endpoint);
 }
});

test('approved domains expand into search and allow revoking a result', async () => {
 const endpoint = '**/__solomon/web-access/grants?*';
 const match = { url: 'https://studio.itch.io/demo', section: true };
 let removed;
 let searched;
 await page.route(endpoint, async (route) => {
  const request = route.request();
  if (request.method() === 'DELETE') {
   removed = request.postDataJSON();
   await route.fulfill({ status: 204 });
  } else {
   const query = new URL(request.url()).searchParams.get('q');
   if (query) searched = query;
   await route.fulfill({ json: { domains: removed ? 0 : 1, matches: query === 'studio' && !removed ? [match] : [] } });
  }
 });
 try {
  await load();
  await page.evaluate(() => window.showWebGrants());
  await page.getByRole('button', { name: '1 approved domain' }).click();
  await page.getByRole('searchbox').fill('studio');
  await page.getByRole('button', { name: 'Revoke' }).click();
  await page.getByRole('button', { name: '0 approved domains' }).waitFor();
  assert.equal(searched, 'studio');
  assert.deepEqual(removed, match);
 } finally {
  await page.unroute(endpoint);
 }
});
