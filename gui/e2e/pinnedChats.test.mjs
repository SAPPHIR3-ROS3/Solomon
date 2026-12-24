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
import React, {useState} from 'react';
import {createRoot} from 'react-dom/client';
import {ChatListButton} from '/src/shell/sidebar/elements.tsx';
import {ChatPin, useChatPins, usePinDrag, visibleProjectChats} from '/src/shell/sidebar/Pins.tsx';
import '/src/styles.css';
import '/src/theme/themes.css';
const noop = () => {};
const chats = ['a', 'b', 'c', 'd'].map(id => ({id, title: id === 'b' ? 'A much longer title that wraps over several lines in the side panel' : 'Chat ' + id, lastMessageAt: '2026-10-20T10:00:00Z'}));
function Panel() {
 const [project, setProject] = useState({id: 'p', chats, pinnedChats: ['a', 'b', 'c']});
 const pins = useChatPins((id, pinnedChats) => setProject(current => ({...current, pinnedChats})));
 const drag = usePinDrag(pins.change);
 return <div className="app-shell" style={{display: 'block', width: 280}}><div className="side-panel-project-children">
  {visibleProjectChats(drag.ordered(project), 10).map(chat => {
   const pinned = project.pinnedChats.includes(chat.id);
   return <div data-chat={chat.id} key={chat.id} {...drag.row('p', chat.id, pinned)}>
    <ChatListButton onClick={noop} onContextMenu={noop} onContextMenuKey={noop} timeLabel="now" chatID={chat.id} projectID="p" title={chat.title} />
    <ChatPin pinned={pinned} timeLabel="now" toggle={noop} />
   </div>;
  })}
 </div></div>;
}
createRoot(document.getElementById('root')).render(<Panel />);
`;
const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-pinned-chats-'));
const server = await createServer({
 root: fileURLToPath(new URL('..', import.meta.url)),
 cacheDir,
 configFile: false,
 esbuild: { jsx: 'automatic' },
 server: { host: '127.0.0.1', port: 0, hmr: false },
 plugins: [{
  name: 'pinned-chats-fixture',
  resolveId: id => id === '/__pins.tsx' ? id : undefined,
  load: id => id === '/__pins.tsx' ? fixture : undefined,
  configureServer(dev) {
   dev.middlewares.use((request, response, next) => {
    if (request.url !== '/__pins') { next(); return; }
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><div id="root"></div><script type="module" src="/__pins.tsx"></script>');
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

async function openPanel(respond) {
 const page = await browser.newPage({ viewport: { width: 500, height: 400 } });
 page.setDefaultTimeout(10000);
 const requests = [];
 const pins = ['a', 'b', 'c'];
 await page.route('**/chat-pins', async route => {
  const request = route.request().postDataJSON();
  requests.push(request);
  const from = pins.indexOf(request.chatID), to = pins.indexOf(request.target);
  [pins[from], pins[to]] = [pins[to], pins[from]];
  await respond(route, [...pins]);
 });
 await page.goto(server.resolvedUrls.local[0] + '__pins');
 await page.locator('[data-chat="d"]').waitFor();
 const rows = {};
 for (const id of ['a', 'b', 'c', 'd']) rows[id] = await page.locator(`[data-chat="${id}"]`).boundingBox();
 const order = expected => page.waitForFunction(want => [...document.querySelectorAll('[data-chat]')].map(row => row.dataset.chat).join('') === want, expected);
 const line = expected => page.waitForFunction(want => [...document.querySelectorAll('.is-pin-before, .is-pin-after')].map(row => `${row.classList.contains('is-pin-before') ? 'before' : 'after'} ${row.dataset.chat}`).join() === want, expected);
 const hover = async (id, fraction) => {
  const box = rows[id];
  await page.mouse.move(box.x + 80, box.y + box.height * fraction, { steps: 4 });
  await page.mouse.move(box.x + 81, box.y + box.height * fraction);
 };
 const grab = async (id, part) => {
  const box = await page.locator(`[data-chat="${id}"] ${part}`).boundingBox();
  await page.mouse.move(box.x + Math.min(40, box.width / 2), box.y + box.height / 2);
  await page.mouse.down();
 };
 const faded = expected => page.waitForFunction(want => [...document.querySelectorAll('[data-chat]')].filter(row => [...row.children].every(child => getComputedStyle(child).opacity === '0.5')).map(row => row.dataset.chat).join() === want, expected);
 return { page, requests, order, line, hover, grab, faded };
}

for (const part of ['.side-panel-chat', '.side-panel-chat-pin']) {
 test(`dragging ${part} shows only an insertion line and reorders on drop`, async () => {
  let release;
  const saved = new Promise(resolve => { release = resolve; });
  const { page, requests, order, line, hover, grab, faded } = await openPanel(async (route, json) => {
   await saved;
   await route.fulfill({ json });
  });
  await grab('a', part);
  await hover('b', .25);
  await line('');
  await hover('b', .75);
  await line('after b');
  await faded('a');
  await order('abcd');
  await hover('d', .5);
  await line('');
  await hover('c', .75);
  await line('after c');
  await order('abcd');
  if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT });
  assert.equal(requests.length, 0);
  await page.mouse.up();
  await order('bcad');
  await line('');
  await faded('');
  release();
  await page.waitForTimeout(200);
  await order('bcad');
  assert.deepEqual(requests, [{ action: 'swap', chatID: 'a', target: 'b' }, { action: 'swap', chatID: 'a', target: 'c' }]);
  await page.close();
 });
}

test('unpinned drops do nothing and a failed save restores the order', async () => {
 const { page, requests, order, line, hover, grab, faded } = await openPanel(route => route.fulfill({ status: 500, json: {} }));
 await grab('c', '.side-panel-chat');
 await hover('a', .25);
 await line('before a');
 await hover('d', .5);
 await page.mouse.up();
 await line('');
 await order('abcd');
 await grab('d', '.side-panel-chat');
 await hover('a', .25);
 await line('');
 await faded('d');
 await page.mouse.up();
 await faded('');
 assert.equal(requests.length, 0);
 await grab('c', '.side-panel-chat');
 await hover('a', .25);
 await line('before a');
 const response = page.waitForResponse('**/chat-pins');
 await page.mouse.up();
 await response;
 await order('abcd');
 assert.deepEqual(requests, [{ action: 'swap', chatID: 'c', target: 'b' }]);
 await page.close();
});
