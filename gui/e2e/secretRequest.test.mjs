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
import {SecretRequestCard} from '/src/chat/SecretRequestCard.tsx';
import '/src/styles.css';
import '/src/chat/chat.css';
import '/src/chat/queue/style.css';
import '/src/theme/themes.css';
import '/src/typography.css';
const root = createRoot(document.getElementById('root'));
window.showCard = (daemon) => {
 window.go = daemon ? {app: {ServerBridge: {URL: async () => daemon}}} : undefined;
 root.render(<div className="chat-view" style={{ height: 600, position: 'relative' }}>
  <div className="welcome-composer-dock chat-composer-dock">
   <input aria-label="Message" />
   <SecretRequestCard chatID="chat" projectID="project" running />
   <div className="chat-composer"><form className="welcome-composer" style={{ height: 100 }} /></div>
  </div>
 </div>);
};
`;
const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-secret-request-'));
const server = await createServer({
 root: fileURLToPath(new URL('..', import.meta.url)),
 cacheDir,
 configFile: false,
 esbuild: { jsx: 'automatic' },
 server: { host: '127.0.0.1', port: 0, hmr: false },
 plugins: [{
  name: 'secret-request-fixture',
  resolveId: id => id === '/__secret.tsx' ? id : undefined,
  load: id => id === '/__secret.tsx' ? fixture : undefined,
  configureServer(dev) {
   dev.middlewares.use((request, response, next) => {
    if (request.url !== '/__secret') { next(); return; }
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><div id="root"></div><script type="module" src="/__secret.tsx"></script>');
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

const endpoint = '**/__solomon/secret-requests?*';
const request = { id: 'one', label: 'Password for root@server', reason: 'Restart nginx' };

async function openCard(respond) {
 const page = await browser.newPage({ viewport: { width: 720, height: 600 } });
 page.setDefaultTimeout(10000);
 let pending = [request];
 const answers = [];
 await page.route(endpoint, async route => {
  if (route.request().method() !== 'POST') { await route.fulfill({ json: pending }); return; }
  answers.push(route.request().postDataJSON());
  const failure = respond?.(answers.length);
  if (failure) { await route.fulfill(failure); return; }
  pending = [];
  await route.fulfill({ status: 204 });
 });
 await page.goto(server.resolvedUrls.local[0] + '__secret');
 await page.waitForFunction(() => typeof window.showCard === 'function');
 await page.evaluate(() => window.showCard());
 const card = page.getByRole('region', { name: 'Secret request' });
 await card.waitFor();
 return { answers, card, page };
}

test('a secret is typed in a hidden field and sent once', async () => {
 const { answers, card, page } = await openCard();
 const field = card.getByLabel(request.label);
 assert.match(await card.innerText(), /Restart nginx/);
 assert.equal(await field.getAttribute('type'), 'password');
 assert.equal(await field.evaluate(node => node === document.activeElement), false);
 assert.equal(await card.getByText('not encrypted').count(), 0);
 assert.equal(await card.getByRole('button', { name: 'Send' }).isDisabled(), true);
 await field.fill('hunter2');
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT });
 assert.equal(await page.content().then(html => html.includes('hunter2')), false);
 assert.equal(await field.evaluate(node => node.closest('[data-text-history="local"]') !== null), true);
 await field.press('Enter');
 await card.waitFor({ state: 'detached' });
 assert.deepEqual(answers, [{ id: 'one', value: 'hunter2' }]);
 await page.close();
});

test('a secret request can be declined', async () => {
 const { answers, card, page } = await openCard();
 await card.getByRole('button', { name: 'Decline' }).click();
 await card.waitFor({ state: 'detached' });
 assert.deepEqual(answers, [{ id: 'one', decline: true }]);
 await page.close();
});

test('a refused secret shows the reason and can be sent again', async () => {
 const { answers, card, page } = await openCard(count => count === 1 ? { status: 400, json: { error: 'the secret is too long' } } : undefined);
 await card.getByLabel(request.label).fill('hunter2');
 await card.getByRole('button', { name: 'Send' }).click();
 assert.equal(await card.getByRole('alert').innerText(), 'the secret is too long');
 await card.getByRole('button', { name: 'Send' }).click();
 await card.waitFor({ state: 'detached' });
 assert.equal(answers.length, 2);
 await page.close();
});

test('a server without secret requests is asked only once', async () => {
 const page = await browser.newPage();
 let calls = 0;
 await page.clock.install();
 await page.route(endpoint, async route => {
  calls++;
  await route.fulfill({ status: 404, json: { error: 'no endpoint' } });
 });
 await page.goto(server.resolvedUrls.local[0] + '__secret');
 await page.waitForFunction(() => typeof window.showCard === 'function');
 const answered = page.waitForResponse(endpoint);
 await page.evaluate(() => window.showCard());
 await (await answered).finished();
 await page.clock.runFor(10000);
 assert.equal(calls, 1);
 await page.close();
});
