import http from "node:http";
import { randomBytes } from "node:crypto";
import { once } from "node:events";

const gateway = process.env.SOLOMON_BROWSER_WEB_GATEWAY;
const token = process.env.SOLOMON_BROWSER_WEB_TOKEN;

const socket = process.env.SOLOMON_BROWSER_WEB_SOCKET;
export const managed = Boolean(socket || (gateway && token));
export const browserArguments = managed ? [
  '--disable-background-networking',
  '--disable-quic',
  '--dns-prefetch-disable',
  '--force-webrtc-ip-handling-policy=disable_non_proxied_udp',
] : [];

export async function newContext(browser) {
  if (!managed) return browser.newContext();
  let context;
  const relay = await startSocketRelay(() => context);
  try {
    context = await browser.newContext({
      serviceWorkers: 'block',
      proxy: {
        server: socket ? 'http://127.0.0.1:1' : new URL(gateway).origin,
        bypass: '<-loopback>,127.0.0.1:' + relay.port,
      },
    });
    context.once('close', relay.close);
    await context.addInitScript(installSocketRelay, { endpoint: relay.endpoint });
    return context;
  } catch (error) {
    relay.close();
    if (context) await context.close().catch(() => undefined);
    throw error;
  }
}

export async function verifyInterception(context) {
  if (!managed) return;
  const url = 'http://solomon-browser-check.invalid/';
  const page = await context.newPage();
  try {
    const session = await context.newCDPSession(page);
    let intercepted = false;
    session.once('Fetch.requestPaused', async ({ requestId }) => {
      intercepted = true;
      try {
        await session.send('Fetch.fulfillRequest', { requestId, responseCode: 200 });
      } catch {
        // Navigation will fail if the backend cannot fulfill the request.
      }
    });
    await session.send('Fetch.enable', { patterns: [{ urlPattern: url }] });
    const response = await page.goto(url, { waitUntil: 'commit', timeout: 1000 });
    if (!intercepted || response?.status() !== 200) {
      throw new Error('The browser did not intercept the managed Web check');
    }
  } finally {
    await page.close();
  }
}

const documentRequests = new WeakMap();

// The browser reports only that a request was blocked or timed out. Name the
// request and the reason Solomon gave.
export function explain(page, error) {
  const request = documentRequests.get(page);
  if (!request || !(error instanceof Error)) return error;
  const target = request.url.split(/[?#]/)[0];
  if (request.reason && error.message.includes('ERR_BLOCKED_BY_CLIENT')) {
    return new Error('Solomon did not open ' + target + ': ' + request.reason);
  }
  if (request.pending && error.name === 'TimeoutError') {
    return new Error(target + ' did not open in time: the user may not have answered the Web approval request yet, or the site is slow');
  }
  return error;
}

export async function attach(page) {
  if (!managed) return;
  const session = await page.context().newCDPSession(page);
  const responses = new Map();
  const documents = new Map();
  const navigations = new Map();
  session.on('Page.frameNavigated', ({ frame }) => {
    documents.set(frame.id, frame.url);
  });
  session.on('Page.frameDetached', ({ frameId }) => {
    documents.delete(frameId);
    navigations.delete(frameId);
  });
  session.on('Page.frameRequestedNavigation', ({ frameId, reason, url }) => {
    const from = documents.get(frameId);
    if (from && from !== url && ['scriptInitiated', 'metaTagRefresh', 'httpHeaderRefresh'].includes(reason)) {
      navigations.set(frameId, { from, to: url, kind: reason });
    }
  });
  await session.send('Page.enable');
  const mainFrame = await session.send('Page.getFrameTree').then(tree => tree.frameTree.frame.id, () => undefined);
  session.on('Fetch.requestPaused', async event => {
    const { requestId, redirectedRequestId, request } = event;
    const attempt = { url: request.url, pending: true };
    if (event.resourceType === 'Document' && (!mainFrame || event.frameId === mainFrame)) documentRequests.set(page, attempt);
    try {
      const previous = responses.get(redirectedRequestId);
      responses.delete(redirectedRequestId);
      const navigation = event.resourceType === 'Document' ? navigations.get(event.frameId) : undefined;
      if (navigation) navigations.delete(event.frameId);
      const redirects = previous
        ? [...previous.redirects, { from: previous.url, to: request.url, status: previous.status }]
        : navigation?.to === request.url ? [navigation] : [];
      if (redirects.length >= 20) throw new Error('Browser redirect limit reached');
      const headers = {};
      for (const [name, value] of Object.entries(request.headers)) headers[name] = [value];
      let body;
      if (request.hasPostData) {
        const entries = request.postDataEntries ?? [];
        if (entries.length && entries.every(entry => typeof entry.bytes === 'string')) {
          body = Buffer.concat(entries.map(entry => Buffer.from(entry.bytes, 'base64')));
        } else if (typeof request.postData === 'string' && !headers['Content-Type']?.[0]?.includes('multipart/form-data')) {
          body = Buffer.from(request.postData);
        } else {
          throw new Error('This browser request body is unavailable to the Web policy');
        }
      }
      const response = await requestThroughDaemon({
        url: request.url, method: request.method, headers, body: body?.toString('base64'), redirects,
      });
      if (response.error) throw new Error(response.error);
      if ([301, 302, 303, 307, 308].includes(response.status)) {
        if (responses.size >= 256) responses.delete(responses.keys().next().value);
        responses.set(requestId, { url: request.url, status: response.status, redirects });
      }
      const responseHeaders = Object.entries(response.headers ?? {}).flatMap(([name, values]) =>
        values.map(value => ({ name, value })));
      await session.send('Fetch.fulfillRequest', {
        requestId, responseCode: response.status, responseHeaders, body: response.body ?? '',
      });
    } catch (error) {
      attempt.reason = error instanceof Error ? error.message : String(error);
      await session.send('Fetch.failRequest', { requestId, errorReason: 'BlockedByClient' }).catch(() => undefined);
    } finally {
      attempt.pending = false;
    }
  });
  await session.send('Fetch.enable', { patterns: [
    { urlPattern: 'http://*' }, { urlPattern: 'https://*' },
  ] });
}


async function requestThroughDaemon(input) {
  const data = JSON.stringify(input);
  if (!socket) {
    const response = await fetch(gateway, {
      method: 'POST', redirect: 'error',
      headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
      body: data,
    });
    if (!response.ok) throw new Error('Solomon Web gateway rejected this request');
    return response.json();
  }
  return new Promise((resolve, reject) => {
    const request = http.request({
      socketPath: socket, path: '/request', method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) },
    }, response => {
      const chunks = [];
      response.on('data', chunk => chunks.push(chunk));
      response.on('error', reject);
      response.on('end', () => {
        try {
          if (response.statusCode !== 200) throw new Error('Solomon Web gateway rejected this request');
          resolve(JSON.parse(Buffer.concat(chunks).toString()));
        } catch (error) {
          reject(error);
        }
      });
    });
    request.on('error', reject);
    request.end(data);
  });
}

function installSocketRelay({ endpoint }) {
  const NativeSocket = globalThis.WebSocket;
  class ManagedSocket extends NativeSocket {
    #originalURL;
    constructor(value, protocols) {
      const target = new URL(value, document.baseURI);
      if (target.protocol === 'http:') target.protocol = 'ws:';
      if (target.protocol === 'https:') target.protocol = 'wss:';
      if (!['ws:', 'wss:'].includes(target.protocol) || target.hash) {
        throw new DOMException('Invalid WebSocket URL', 'SyntaxError');
      }
      if (location.protocol === 'https:' && target.protocol === 'ws:' &&
          !['localhost', '127.0.0.1', '[::1]'].includes(target.hostname)) {
        throw new DOMException('Insecure WebSocket from a secure page', 'SecurityError');
      }
      super(endpoint + '?url=' + encodeURIComponent(target.href), protocols);
      this.#originalURL = target.href;
    }
    get url() { return this.#originalURL; }
  }
  globalThis.WebSocket = ManagedSocket;
}

async function startSocketRelay(context) {
  const key = randomBytes(24).toString('hex');
  const connections = new Set();
  const server = http.createServer((_request, response) => {
    response.writeHead(404).end();
  });
  server.on('connection', connection => {
    connections.add(connection);
    connection.on('close', () => connections.delete(connection));
  });
  server.on('upgrade', async (incoming, client, head) => {
    client.on('error', () => client.destroy());
    const route = new URL(incoming.url, 'http://localhost');
    if (route.pathname !== '/' + key) {
      client.destroy();
      return;
    }
    const options = socket ? { socketPath: socket } : {
      hostname: new URL(gateway).hostname,
      port: new URL(gateway).port,
    };
    const headers = { ...incoming.headers };
    delete headers.cookie;
    delete headers.authorization;
    try {
      const target = new URL(route.searchParams.get('url'));
      if (target.protocol === 'ws:' || target.protocol === 'wss:') {
        target.protocol = target.protocol === 'ws:' ? 'http:' : 'https:';
        if (target.origin === headers.origin && context()) {
          const cookies = await context().cookies(target.href);
          const value = cookies.filter(cookie => !cookie.partitionKey)
            .map(cookie => cookie.name + '=' + cookie.value).join('; ');
          if (value) headers.cookie = value;
        }
      }
    } catch {
      client.destroy();
      return;
    }
    if (client.destroyed) return;
    if (token) headers.authorization = 'Bearer ' + token;
    const upstream = http.request({
      ...options, headers, path: '/websocket' + route.search, method: 'GET',
    });
    client.once('close', () => upstream.destroy());
    upstream.on('error', () => client.destroy());
    upstream.on('response', response => {
      response.resume();
      client.end('HTTP/1.1 ' + response.statusCode + ' WebSocket refused\r\nConnection: close\r\n\r\n');
    });
    upstream.on('upgrade', (response, connection, responseHead) => {
      connection.on('error', () => client.destroy());
      client.once('close', () => connection.destroy());
      connection.once('close', () => client.destroy());
      const lines = ['HTTP/1.1 101 Switching Protocols'];
      for (let index = 0; index < response.rawHeaders.length; index += 2) {
        lines.push(response.rawHeaders[index] + ': ' + response.rawHeaders[index + 1]);
      }
      client.write(lines.join('\r\n') + '\r\n\r\n');
      if (responseHead.length) client.write(responseHead);
      if (head.length) connection.write(head);
      client.pipe(connection).pipe(client);
    });
    upstream.end();
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const port = server.address().port;
  return { port, endpoint: 'ws://127.0.0.1:' + port + '/' + key, close: () => {
    for (const connection of connections) connection.destroy();
    server.close();
  } };
}
