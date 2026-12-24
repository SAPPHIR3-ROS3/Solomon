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
import {ChatListButton} from '/src/shell/sidebar/elements.tsx';
import {ShowMoreChats} from '/src/shell/ShowMoreChats.tsx';
import {watchPulseAnimations} from '/src/animationSync.ts';
import '/src/styles.css';
import '/src/pulse.css';
import '/src/theme/themes.css';
watchPulseAnimations();
const root = createRoot(document.getElementById('root'));
const noop = () => {};
const props = {onClick: noop, onContextMenu: noop, onContextMenuKey: noop, timeLabel: 'now'};
window.show = (waiting) => root.render(<div className="app-shell" style={{display: 'block', width: 280}}>
 <ChatListButton {...props} chatID="a" title="Working" isWorking />
 <ChatListButton {...props} chatID="b" title="Waiting" isWorking isAwaitingInput={waiting} />
 <ShowMoreChats isAwaitingInput={waiting} project={{chats: [], chatCount: 9}} visible={5} step={5} onProjects={noop} onCount={noop} />
 <div className={'side-panel-project-head' + (waiting ? ' is-awaiting-input' : '')}><button className="side-panel-project-trigger"><span>Project</span></button></div>
</div>);
window.show(false);
`;
const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-awaiting-input-'));
const server = await createServer({
 root: fileURLToPath(new URL('..', import.meta.url)),
 cacheDir,
 configFile: false,
 esbuild: { jsx: 'automatic' },
 server: { host: '127.0.0.1', port: 0, hmr: false },
 plugins: [{
  name: 'awaiting-input-fixture',
  resolveId: id => id === '/__awaiting.tsx' ? id : undefined,
  load: id => id === '/__awaiting.tsx' ? fixture : undefined,
  configureServer(dev) {
   dev.middlewares.use((request, response, next) => {
    if (request.url !== '/__awaiting') { next(); return; }
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><div id="root"></div><script type="module" src="/__awaiting.tsx"></script>');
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

test('a chat awaiting input gets a yellow outline pulsing in step with running chats', async () => {
 const page = await browser.newPage({ viewport: { width: 400, height: 300 } });
 page.setDefaultTimeout(10000);
 await page.goto(server.resolvedUrls.local[0] + '__awaiting');
 await page.locator('.side-panel-chat-working-dot').first().waitFor();
 await page.waitForTimeout(500);
 await page.evaluate(() => window.show(true));
 await page.locator('.side-panel-chat.is-awaiting-input').waitFor();
 assert.equal(await page.locator('.is-awaiting-input').count(), 3);
 await page.waitForFunction(() => document.getAnimations().length === 5 && document.getAnimations().every(animation => animation.startTime === 0));
 const state = await page.evaluate(() => {
  const outline = getComputedStyle(document.querySelector('.is-awaiting-input'), '::after');
  return {
   color: outline.borderTopColor,
   style: outline.borderTopStyle,
   gap: parseFloat(outline.top) + parseFloat(outline.bottom),
   outline: outline.opacity,
   dots: [...document.querySelectorAll('.side-panel-chat-working-dot')].map(dot => getComputedStyle(dot).opacity),
  };
 });
 assert.equal(state.color, 'rgb(255, 199, 4)');
 assert.equal(state.style, 'solid');
 assert.equal(state.gap, 3);
 assert.deepEqual(state.dots, [state.outline, state.outline]);
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT });
 await page.evaluate(() => window.show(false));
 await page.waitForFunction(() => document.getAnimations().length === 2);
});
