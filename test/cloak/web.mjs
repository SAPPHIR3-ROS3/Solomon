import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import http from 'node:http';
import test from 'node:test';

let answer;
const gateway = http.createServer((_request, response) => answer(response));
await new Promise(resolve => gateway.listen(0, '127.0.0.1', resolve));
process.env.SOLOMON_BROWSER_WEB_GATEWAY = 'http://127.0.0.1:' + gateway.address().port + '/request';
process.env.SOLOMON_BROWSER_WEB_TOKEN = 'token';
const web = await import('../../internal/cloak/web.mjs');
test.after(() => { gateway.closeAllConnections(); gateway.close(); });

class Session extends EventEmitter {
  failed = Promise.withResolvers();
  async send(name) {
    if (name === 'Page.getFrameTree') return { frameTree: { frame: { id: 'main' } } };
    if (name === 'Fetch.failRequest') this.failed.resolve();
    return {};
  }
}

async function open(url) {
  const session = new Session();
  const page = { context: () => ({ newCDPSession: async () => session }) };
  await web.attach(page);
  session.emit('Fetch.requestPaused', { requestId: '1', frameId: 'main', resourceType: 'Document', request: { url, method: 'GET', headers: {} } });
  return { page, session };
}

test('a blocked page reports why Solomon refused it', async () => {
  answer = response => response.end(JSON.stringify({ error: 'web request denied: the user denied it' }));
  const { page, session } = await open('http://127.0.0.1:48765/page.html?key=1');
  await session.failed.promise;
  const error = web.explain(page, new Error('page.goto: net::ERR_BLOCKED_BY_CLIENT at http://127.0.0.1:48765/page.html'));
  assert.equal(error.message, 'Solomon did not open http://127.0.0.1:48765/page.html: web request denied: the user denied it');
  const other = new Error('element is not visible');
  assert.equal(web.explain(page, other), other);
});

test('a timeout during an approval says so', async () => {
  answer = () => {};
  const { page } = await open('https://example.test/');
  const timeout = Object.assign(new Error('Timeout 30000ms exceeded'), { name: 'TimeoutError' });
  assert.match(web.explain(page, timeout).message, /may not have answered the Web approval request/);
});
