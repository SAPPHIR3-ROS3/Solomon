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
import {SidePanel} from '/src/shell/SidePanel.tsx';
import {ChatSettings} from '/src/settings/ChatSettings.tsx';
import '/src/styles.css';
import '/src/pulse.css';
import '/src/typography.css';
import '/src/theme/themes.css';
const noop = () => {};
const none = new Set();
createRoot(document.getElementById('root')).render(<div className="app-shell" style={{'--settings-panel-width': '300px', '--left-panel-width': '300px'}}>
 <SidePanel appUpdate={{status: null}} armedTerminalProjectIds={[]} runningTerminalProjectIds={[]} bottomInset={0} focusedChatID={null}
  isActiveAgentsOpen={false} isCustomizationOpen={false} onNewProjectChat={noop} onOpenNewProject={noop} onOpenTemporaryWorkspace={noop}
  onOpenProjectChat={(project, id) => { window.opened = project.id + '/' + id; }} onOpenProjectTerminal={noop} onDeleteChat={noop}
  onOpenChatContextMenu={noop} onOpenSettings={noop} onToggleActiveAgents={noop} onToggleCustomization={noop} onWidthChange={noop}
  streamingChatIDs={none} unreadCompletedChatIDs={none} temporaryWorkspace={null} width={300} />
 {location.search ? <main style={{gridColumn: 2}}><ChatSettings query="side panel" /></main> : null}
</div>);
`;
const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-completed-chats-'));
const server = await createServer({
 root: fileURLToPath(new URL('..', import.meta.url)),
 cacheDir,
 configFile: false,
 esbuild: { jsx: 'automatic' },
 server: { host: '127.0.0.1', port: 0, hmr: false },
 plugins: [{
  name: 'completed-chats-fixture',
  resolveId: id => id === '/__completed.tsx' ? id : undefined,
  load: id => id === '/__completed.tsx' ? fixture : undefined,
  configureServer(dev) {
   dev.middlewares.use((request, response, next) => {
    if (request.url.split('?')[0] !== '/__completed') { next(); return; }
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><div id="root"></div><script type="module" src="/__completed.tsx"></script>');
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

const longTitle = 'Old chat 2 with a very long title that would wrap over many lines in the side panel';

async function openPanel(search = '') {
 const page = await browser.newPage({ viewport: { width: 1000, height: 900 } });
 page.setDefaultTimeout(10000);
 const requests = [];
 const minutes = count => new Date(Date.now() - count * 60000).toISOString();
 const chat = (id, title, age, completed = false) => ({ id, title, lastMessageAt: minutes(age), completed });
 const projects = [
  { id: 'one', name: 'Solomon', path: '/solomon', pinnedChats: ['pinned'], chats: [chat('pinned', 'Pinned chat', 90), chat('busy', 'Rework the sidebar', 1), chat('many', 'Review the release', 2), chat('idle', 'Fix the CI', 3), ...[1, 2, 3, 4].map(n => chat(`old-${n}`, n === 2 ? longTitle : `Old chat ${n}`, 20000 + n * 10, true))] },
  { id: 'two', name: 'Website', path: '/website', chats: [...[1, 2, 3].map(n => chat(`site-${n}`, `Site chat ${n}`, 20005 + n * 10, true))] },
 ];
 let version = 'v2';
 const count = () => projects.forEach(project => { project.chatCount = project.chats.length; project.completedCount = project.chats.filter(item => item.completed).length; });
 count();
 const agent = (id, provider, status = 'running', children = []) => ({ kind: 'subagent', id, title: id, status, provider, projectID: 'one', rootChatID: 'busy', children });
 await page.route('**/__solomon/**', async route => {
  const path = new URL(route.request().url()).pathname;
  if (path.endsWith('/chat-completion')) {
   const change = route.request().postDataJSON();
   requests.push(change);
   for (const project of projects) for (const item of project.chats) if (item.id === change.chatID) item.completed = change.completed;
   count();
   return route.fulfill({ json: { completed: change.completed } });
  }
  if (path === '/__solomon/projects') return route.fulfill({ json: { projects: version === 'v2' ? projects : projects.map(project => ({ ...project, completedCount: 0, chats: project.chats.map(item => ({ ...item, completed: false })) })), sidebarVersion: version, userName: 'Fixture' } });
  if (path === '/__solomon/gui-settings') {
   const change = route.request().method() === 'PATCH' ? route.request().postDataJSON() : undefined;
   if (change) requests.push(change);
   const days = change?.advanced.complete_chats_after_days ?? 7;
   version = change?.advanced.sidebar_version ?? version;
   return route.fulfill({ json: { chat: { autoCloseToolCalls: false, startToolCallsCollapsed: false }, advanced: { complete_chats_after_days: days, sidebar_version: version } } });
  }
  if (path === '/__solomon/active-agents') return route.fulfill({ json: { awaitingInput: [], projects: [{ id: 'one', name: 'Solomon', agents: [
   { kind: 'chat', id: 'busy', title: 'busy', status: 'running', projectID: 'one', children: [agent('a', 'anthropic', 'running', [agent('b', 'openai')]), agent('c', 'cursor'), agent('d', 'google', 'queued'), agent('parent', 'openai', 'completed', [])] },
   { kind: 'chat', id: 'many', title: 'many', status: 'running', projectID: 'one', children: Array.from({ length: 6 }, (_, n) => ({ ...agent(`m${n}`, 'anthropic'), rootChatID: 'many' })) },
  ] }] } });
  return route.fulfill({ status: 404, json: {} });
 });
 await page.goto(server.resolvedUrls.local[0] + '__completed' + search);
 await page.locator('.side-panel-chat-subagents').first().waitFor();
 const section = page.getByRole('region', { name: 'Completed chats' });
 const titles = locator => locator.locator('.side-panel-chat').evaluateAll(rows => rows.map(row => row.title));
 const active = () => titles(page.locator('.side-panel-project-children'));
 const completed = () => titles(section);
 const settled = (read, want) => assert.doesNotReject(async () => {
  for (let attempt = 0; attempt < 50; attempt++) {
   if (JSON.stringify(await read()) === JSON.stringify(want)) return;
   await page.waitForTimeout(100);
  }
  assert.deepEqual(await read(), want);
 });
 const setVersion = next => { version = next; };
 return { page, requests, section, active, completed, settled, setVersion };
}

test('chats move between their project and one shared Completed section', async () => {
 const { page, requests, section, active, completed, settled } = await openPanel();
 const row = text => page.locator('.side-panel-chat-row', { hasText: text });
 await settled(active, ['Pinned chat', 'Rework the sidebar', 'Review the release', 'Fix the CI']);
 await settled(completed, ['Old chat 1', 'Site chat 1', longTitle, 'Site chat 2', 'Old chat 3']);
 assert.equal(await section.locator('small').first().textContent(), '7');
 assert.deepEqual(await section.locator('.side-panel-chat small').allTextContents(), ['Solomon', 'Website', 'Solomon', 'Website', 'Solomon']);
 const rows = await section.locator('.side-panel-chat').evaluateAll(items => items.map(item => {
  const [title, project, time] = ['span', 'small', 'time'].map(tag => item.querySelector(tag).getBoundingClientRect());
  return { height: item.getBoundingClientRect().height, twoLines: title.height < 24 && title.left === project.left && title.right <= item.getBoundingClientRect().right && project.top >= title.bottom && time.top >= title.bottom };
 }));
 assert.ok(rows.every(row => row.twoLines && row.height === rows[0].height), JSON.stringify(rows));
 const anchored = async () => {
  const gap = await page.evaluate(() => document.querySelector('.side-panel-user').getBoundingClientRect().top - document.querySelector('.side-panel-completed').getBoundingClientRect().bottom);
  assert.ok(Math.abs(gap) < 1, `gap above the user bar: ${gap}`);
 };
 await anchored();
 await page.setViewportSize({ width: 1000, height: 460 });
 await anchored();
 assert.equal(await page.evaluate(() => {
  const list = document.querySelector('.side-panel-projects');
  const completed = document.querySelector('.side-panel-completed-list');
  const bar = element => [element.getBoundingClientRect().right, element.offsetWidth - element.clientWidth, getComputedStyle(element, '::-webkit-scrollbar-thumb').backgroundColor].join();
  if (bar(list) !== bar(completed)) return `${bar(list)} differs from ${bar(completed)}`;
  return list.clientHeight > 100 && list.scrollHeight > list.clientHeight && completed.scrollHeight > completed.clientHeight;
 }), true);
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT.replace('.png', '-short.png'), clip: { x: 0, y: 0, width: 320, height: 460 } });
 await page.setViewportSize({ width: 1000, height: 900 });
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT, clip: { x: 0, y: 0, width: 320, height: 900 } });

 assert.equal(await row('Pinned chat').getByRole('button', { name: 'Complete chat' }).count(), 0);
 const heights = await page.locator('.side-panel-project-children .side-panel-chat-row').evaluateAll(rows => rows.map(item => item.getBoundingClientRect().height));
 assert.equal(new Set(heights).size, 1, `rows differ in height: ${heights}`);
 assert.equal(await row('Rework the sidebar').getByRole('button', { name: 'Complete chat' }).isDisabled(), true);
 await row('Fix the CI').getByRole('button', { name: 'Complete chat' }).click();
 await settled(active, ['Pinned chat', 'Rework the sidebar', 'Review the release']);
 await settled(completed, ['Fix the CI', 'Old chat 1', 'Site chat 1', longTitle, 'Site chat 2']);
 assert.equal(await page.evaluate(() => window.opened), undefined);

 await section.getByRole('button', { name: 'Show more' }).click();
 await settled(async () => (await completed()).length, 8);
 assert.equal(await section.getByRole('button', { name: 'Show more' }).count(), 0);
 await section.locator('.side-panel-chat', { hasText: 'Site chat 1' }).click();
 assert.equal(await page.evaluate(() => window.opened), 'two/site-1');
 await row('Site chat 1').hover();
 await row('Site chat 1').getByRole('button', { name: 'Reopen chat' }).click();
 await settled(active, ['Pinned chat', 'Rework the sidebar', 'Review the release', 'Site chat 1']);
 assert.deepEqual(requests, [{ chatID: 'idle', completed: true }, { chatID: 'site-1', completed: false }]);

 const toggle = section.getByRole('button', { name: /^Completed/ });
 const arrow = () => toggle.locator('svg').evaluate(icon => getComputedStyle(icon).transform);
 await settled(arrow, 'matrix(0, 1, -1, 0, 0, 0)');
 await toggle.click();
 await settled(completed, []);
 await settled(arrow, 'matrix(0, -1, 1, 0, 0, 0)');
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT.replace('.png', '-folded.png'), clip: { x: 0, y: 780, width: 320, height: 120 } });
 await page.reload();
 await toggle.waitFor();
 assert.equal(await toggle.getAttribute('aria-expanded'), 'false');
 await page.close();
});

test('active subagents show up to four overlapping provider icons, then one with a count', async () => {
 const { page } = await openPanel();
 const four = page.getByRole('img', { name: '4 active subagents' });
 const six = page.getByRole('img', { name: '6 active subagents' });
 await four.waitFor();
 assert.equal(await page.locator('.side-panel-chat-subagents').count(), 2);
 assert.equal(await four.locator('i').count(), 4);
 assert.equal(await four.locator('b').count(), 0);
 assert.equal(await six.locator('i').count(), 1);
 assert.equal(await six.locator('b').textContent(), '6');
 const boxes = await four.locator('i').evaluateAll(icons => icons.map(icon => icon.getBoundingClientRect()).map(({ left, right }) => ({ left, right })));
 assert.ok(boxes[1].left < boxes[0].right && boxes[1].left > boxes[0].left);
 const footer = await page.locator('.side-panel-chat-footer', { has: four }).evaluate(element => ({ stack: element.firstElementChild.getBoundingClientRect().right, button: element.lastElementChild.getBoundingClientRect().left }));
 assert.ok(footer.stack < footer.button);
 await page.close();
});

test('the inactivity limit is saved from the chat settings', async () => {
 const { page, requests } = await openPanel('?settings');
 const input = page.locator('#complete-chats-after-days');
 await page.waitForFunction(() => document.querySelector('#complete-chats-after-days')?.disabled === false);
 assert.equal(await input.inputValue(), '7');
 const saved = page.waitForResponse(response => response.request().method() === 'PATCH');
 await input.fill('0');
 await saved;
 assert.deepEqual(requests, [{ advanced: { complete_chats_after_days: 0 } }]);
 await page.close();
});

test('the classic list comes back from the chat settings and from other clients', async () => {
 const { page, requests, section, active, completed, settled, setVersion } = await openPanel('?settings');
 const inbox = ['Pinned chat', 'Rework the sidebar', 'Review the release', 'Fix the CI'];
 await settled(active, inbox);
 const toggle = page.getByRole('switch', { name: 'Inbox side panel' });
 await page.waitForFunction(() => document.querySelector('[role=switch]')?.disabled === false);
 assert.equal(await toggle.getAttribute('aria-checked'), 'true');
 await toggle.click();
 await settled(active, [...inbox, 'Old chat 1', 'Site chat 1', 'Site chat 2', 'Site chat 3']);
 assert.equal(await toggle.getAttribute('aria-checked'), 'false');
 assert.equal(await section.count(), 0);
 assert.equal(await page.locator('.side-panel-chat-footer').count(), 0);
 assert.equal(await page.locator('#complete-chats-after-days').count(), 0);
 if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT.replace('.png', '-v1.png') });
 await page.getByRole('button', { name: 'Show more' }).click();
 await settled(async () => (await active()).length, 11);
 assert.equal(await page.getByRole('button', { name: 'Show more' }).count(), 0);
 assert.deepEqual(requests, [{ advanced: { sidebar_version: 'v1' } }]);
 setVersion('v2');
 await page.evaluate(() => window.dispatchEvent(new Event('focus')));
 await settled(active, inbox);
 await settled(async () => (await completed()).length, 5);
 await page.close();
});
