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
import {AgentPermissions} from '/src/settings/AgentPermissions.tsx';
import {PermissionsControl} from '/src/chat/PermissionsControl.tsx';
import '/src/styles.css';
import '/src/chat/chat.css';
import '/src/chat/queue/style.css';
import '/src/chat/scroll/style.css';
const root = createRoot(document.getElementById('root'));
window.permissionChanges = [];
window.go = {app: {ServerBridge: {
 URL: async () => window.location.origin,
 AgentPermissionHelperAvailable: async () => true,
 ChangeAgentFilePermission: async () => {},
 ChangeAgentWebPermission: async () => {},
 ChangeAgentUsagePermission: async (...args) => { window.permissionChanges.push(args); },
 ChangeIsolationBackend: async (...args) => { window.permissionChanges.push(args); },
}}};
window.showAgentPermissions = () => root.render(<AgentPermissions />);
function ComposerPermissions() {
 const [usage,setUsage] = React.useState('ask-execution');
 return <PermissionsControl open onOpenChange={() => {}} onChange={() => {}} onWebChange={() => {}} usageValue={usage} onUsageChange={(value) => { window.permissionChanges.push(value); setUsage(value); }} />;
}
window.showComposerPermissions = () => root.render(<ComposerPermissions />);
window.showDock = () => root.render(<div className="chat-view" style={{ height: 600, position: 'relative', '--chat-composer-surface-top': '180px' }}>
 <div className="welcome-composer-dock chat-composer-dock">
  <button type="button" className="chat-scroll-to-bottom is-visible" />
  <div className="chat-pending-panel" style={{ height: 60 }} />
  <WebApprovalCard chatID="chat" projectID="project" running />
  <div className="chat-composer-background" />
  <div className="chat-composer"><form className="welcome-composer" style={{ height: 100 }} /></div>
 </div>
</div>);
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
  await popup.getByRole('combobox').click();
  await popup.getByRole('option', { name: 'https://studio.itch.io', exact: true }).click();
  await popup.getByRole('button', { name: 'Allow section for this chat' }).click();
  await popup.waitFor({ state: 'detached' });
  assert.deepEqual(decision, { id: 'web-approval', action: 'chat-section', section: 'https://studio.itch.io' });
 } finally {
  await page.unroute(endpoint);
 }
});

test('the approval card stays behind the composer while its menu or URL tooltip is open', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 const url = 'https://example.com/one/two/three/four/five';
 const sections = ['/one/two/three/four', '/one/two/three', '/one/two', '/one', ''].map(path => 'https://example.com' + path);
 await page.route(endpoint, route => route.fulfill({json: [{id: 'layers', mode: 'ask-new-links', reusable: true, url, sections}]}));
 const composerIsInFront = () => page.evaluate(() => {
  const card = document.querySelector('.web-approval').getBoundingClientRect();
  const composer = document.querySelector('.chat-composer');
  const top = composer.getBoundingClientRect().top;
  const overlap = card.bottom - top;
  return overlap > 0 && composer.contains(document.elementFromPoint(card.left + card.width / 2, top + overlap / 2));
 });
 const isInFront = locator => locator.evaluate(node => {
  const box = node.getBoundingClientRect();
  return [0.1, 0.5, 0.9].every(part => node.contains(document.elementFromPoint(box.left + box.width / 2, box.top + box.height * part)));
 });
 try {
  await load();
  await page.evaluate(() => window.showDock());
  const popup = page.getByRole('region', {name: 'Web access request'});
  await popup.waitFor();
  assert.equal(await composerIsInFront(), true);
  await popup.locator('.web-approval-path').focus();
  await popup.getByRole('tooltip').waitFor();
  assert.equal(await composerIsInFront(), true);
  await popup.getByRole('combobox').click();
  const menu = popup.getByRole('listbox');
  await menu.waitFor();
  assert.equal(await composerIsInFront(), true);
  assert.equal(await isInFront(menu), true);
 } finally {await page.unroute(endpoint);}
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


test('Usage popup shows exact host action and accepts a single decision', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 let pending = {id: 'host-command', mode: 'usage', kind: 'usage', tool: 'shell', parentTool: 'orchestrate', toolCallId: 'parent', host: true, arguments: {command: 'echo approved', trueshell: true, intent: 'test host command'}, command: 'echo approved', summary: 'echo approved', intent: 'test host command', reusable: true};
 let decision;
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'POST') {decision = route.request().postDataJSON();pending = undefined;await route.fulfill({status: 204});}
  else await route.fulfill({json: pending ? [pending] : []});
 });
 try {
  await load();
  const popup = page.getByRole('region', {name: 'Usage approval request'});
  await popup.waitFor();
  assert.equal(await popup.locator('pre').innerText(), 'shell → echo approved');
  assert.match(await popup.innerText(), /test host command/);
  assert.doesNotMatch(await popup.innerText(), /[{}]|trueshell/);
  assert.deepEqual(await popup.getByRole('button').allInnerTexts(), ['Allow once', 'Allow command', 'Deny']);
  await popup.getByRole('button', {name: 'Allow once'}).click();
  await popup.waitFor({state: 'detached'});
  assert.deepEqual(decision, {id: 'host-command', action: 'once', section: ''});
 } finally {await page.unroute(endpoint);}
});

test('Usage popup for a network command shows command, link and command grant', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 let pending = {id: 'ssh-devbox', mode: 'usage', kind: 'usage', tool: 'shell', host: true, reusable: true, url: 'tcp://devbox/', address: '10.0.0.5', program: 'ssh', command: 'ssh devbox "strata status"', intent: 'check strata status', arguments: {command: 'ssh devbox "strata status"', trueshell: true}};
 let decision;
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'POST') {decision = route.request().postDataJSON();pending = undefined;await route.fulfill({status: 204});}
  else await route.fulfill({json: pending ? [pending] : []});
 });
 try {
  await load();
  const popup = page.getByRole('region', {name: 'Usage approval request'});
  await popup.waitFor();
  assert.deepEqual(await popup.locator('pre').allInnerTexts(), ['shell → ssh → devbox (10.0.0.5)', 'ssh devbox "strata status"']);
  assert.match(await popup.innerText(), /check strata status/);
  assert.doesNotMatch(await popup.innerText(), /[{}]|trueshell/);
  assert.deepEqual(await popup.getByRole('button').allInnerTexts(), ['Allow once', 'Allow command for link', 'Deny']);
  await popup.getByRole('button', {name: 'Allow command for link'}).click();
  await popup.waitFor({state: 'detached'});
  assert.deepEqual(decision, {id: 'ssh-devbox', action: 'command-link', section: ''});
 } finally {await page.unroute(endpoint);}
});

test('Usage popup for sdk.SSH shows the host and the whole script', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 const script = Array.from({length: 80}, (_, line) => `echo step ${line}`).join('\n');
 const command = `On root@devbox, with sh:\n${script}`;
 const pending = {id: 'sdk-ssh', mode: 'usage', kind: 'usage', tool: 'ssh', host: true, reusable: true, url: 'tcp://devbox/', address: '10.0.0.5', program: 'ssh', command, intent: 'update the server', arguments: {host: 'devbox', command}};
 await page.route(endpoint, async (route) => route.fulfill({json: [pending]}));
 try {
  await load();
  const popup = page.getByRole('region', {name: 'Usage approval request'});
  await popup.waitFor();
  assert.deepEqual(await popup.locator('pre').allInnerTexts(), ['ssh → devbox (10.0.0.5)', command]);
  const full = popup.getByLabel('Full command');
  const size = await full.evaluate((node) => ({visible: node.clientHeight, content: node.scrollHeight, page: innerHeight}));
  assert.ok(size.visible > 60 && size.visible <= size.page * 0.4 + 1 && size.content > size.visible, JSON.stringify(size));
  assert.ok(await popup.getByRole('button', {name: 'Deny'}).isVisible());
 } finally {await page.unroute(endpoint);}
});

test('reading the chats of all projects can be allowed for the chat or always', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 let pending;
 let decision;
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'POST') {decision = route.request().postDataJSON();pending = undefined;await route.fulfill({status: 204});}
  else await route.fulfill({json: pending ? [pending] : []});
 });
 try {
  for (const [label, action] of [['Allow for this chat', 'all-chats-here'], ['Always allow', 'all-chats']]) {
   pending = {id: action, mode: 'usage', kind: 'usage', tool: 'queryChats', reusable: true, allChats: true, intent: 'count the chats', summary: 'Read the chats of all projects\nSELECT count(*) FROM chats', arguments: {sql: 'SELECT count(*) FROM chats', allProjects: true, limit: 5}};
   await load();
   const popup = page.getByRole('region', {name: 'Usage approval request'});
   await popup.waitFor();
   assert.equal(await popup.locator('pre').innerText(), 'queryChats → Read the chats of all projects\nSELECT count(*) FROM chats');
   assert.doesNotMatch(await popup.innerText(), /[{}]|allProjects/);
   assert.deepEqual(await popup.getByRole('button').allInnerTexts(), ['Allow once', 'Allow for this chat', 'Always allow', 'Deny']);
   await popup.getByRole('button', {name: label}).click();
   await popup.waitFor({state: 'detached'});
   assert.deepEqual(decision, {id: action, action, section: ''});
  }
 } finally {await page.unroute(endpoint);}
});

test('the permission to read the chats of all projects can be revoked', async () => {
 const endpoint = '**/__solomon/web-access/grants?*';
 const grant = {url: '', section: false, allChats: true};
 let removed;
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'DELETE') {removed = route.request().postDataJSON();await route.fulfill({status: 204});}
  else await route.fulfill({json: {domains: 0, matches: removed ? [] : [grant]}});
 });
 try {
  await load();
  await page.evaluate(() => window.showWebGrants());
  await page.getByRole('button', {name: '0 approved domains'}).click();
  await page.getByText('Read the chats and memories of all projects').waitFor();
  await page.getByRole('button', {name: 'Revoke'}).click();
  await page.getByText('Read the chats and memories of all projects').waitFor({state: 'detached'});
  assert.deepEqual(removed, grant);
 } finally {await page.unroute(endpoint);}
});

test('Usage popup falls back to arguments when display fields are missing', async () => {
 const endpoint = '**/__solomon/web-access/pending?*';
 let pending = {id: 'legacy', mode: 'usage', kind: 'usage', tool: 'shell', host: true, arguments: {command: 'ls -la ~/projects', trueshell: true, intent: 'list project folders'}};
 await page.route(endpoint, async (route) => {
  if (route.request().method() === 'POST') {pending = undefined;await route.fulfill({status: 204});}
  else await route.fulfill({json: pending ? [pending] : []});
 });
 try {
  await load();
  const popup = page.getByRole('region', {name: 'Usage approval request'});
  await popup.waitFor();
  assert.equal(await popup.locator('pre').innerText(), 'shell → ls -la ~/projects');
  assert.match(await popup.innerText(), /list project folders/);
  assert.doesNotMatch(await popup.innerText(), /[{}]|trueshell/);
  await popup.getByRole('button', {name: 'Deny'}).click();
  await popup.waitFor({state: 'detached'});
 } finally {await page.unroute(endpoint);}
});

test('Usage settings expose default, maximum and available backends; composer respects maximum', async () => {
 const defaults = {files: 'workspace', maxFiles: 'system', web: 'ask', maxWeb: 'ask-new-links', usage: 'ask-execution', maxUsage: 'ask-execution', backend: 'internal'};
 await page.route('**/__solomon/agent-permissions', route => route.fulfill({json: defaults}));
 await page.route('**/__solomon/agent-permissions/backends', route => route.fulfill({json: [{name: 'internal', available: true}, {name: 'docker', available: true}, {name: 'podman', available: false}]}));
 try {
  await load();
  await page.evaluate(() => window.showAgentPermissions());
  const maximum = page.getByRole('combobox', {name: 'Usage maximum', exact: true});
  await maximum.click();
  await page.getByRole('option', {name: 'Read only', exact: true}).click();
  await page.waitForFunction(() => window.permissionChanges.length === 1);
  assert.deepEqual(await page.evaluate(() => window.permissionChanges[0]), ['read-only', 'maximum']);
  await page.getByRole('combobox', {name: 'Usage backend', exact: true}).click();
  assert.equal(await page.getByRole('option', {name: 'Podman'}).count(), 0);
  await page.getByRole('option', {name: 'Docker', exact: true}).click();
  await page.waitForFunction(() => window.permissionChanges.length === 2);
  assert.deepEqual(await page.evaluate(() => window.permissionChanges[1]), ['docker']);
  await page.evaluate(() => window.showComposerPermissions());
  const usage = page.getByRole('group', {name: 'Usage', exact: true});
  await usage.getByRole('button', {name: 'Read only', exact: true}).click();
  assert.equal(await usage.getByRole('button', {name: 'Read only', exact: true}).getAttribute('aria-pressed'), 'true');
  assert.equal(await usage.getByRole('button', {name: 'Full access', exact: true}).isDisabled(), true);
 } finally {await page.unroute('**/__solomon/agent-permissions');await page.unroute('**/__solomon/agent-permissions/backends');}
});
