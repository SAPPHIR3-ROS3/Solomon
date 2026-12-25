import { readFile } from "node:fs/promises";
import { createServer, request } from "node:http";
import { connect } from "node:net";

const journey = new URL("journey.js", import.meta.url);

export async function startProxy(target, port = 0) {
  const upstream = new URL(target);
  const state = { params: {}, requests: [], waiting: undefined };
  const script = await readFile(journey, "utf8");
  const server = createServer((incoming, outgoing) => {
    const url = new URL(incoming.url, "http://localhost");
    if (url.pathname === "/__benchmark/report") {
      outgoing.end();
      state.waiting?.(JSON.parse(url.searchParams.get("data")));
      return;
    }
    const started = performance.now();
    const headers = { ...incoming.headers, host: upstream.host };
    const isPage = incoming.headers.accept?.includes("text/html");
    if (isPage) for (const name of ["accept-encoding", "if-none-match", "if-modified-since"]) delete headers[name];
    const forwarded = request({ host: upstream.hostname, port: upstream.port, path: incoming.url, method: incoming.method, headers }, response => {
      const entry = { path: url.pathname, status: response.statusCode, bytes: 0, at: started, ms: 0 };
      state.requests.push(entry);
      response.on("data", chunk => { entry.bytes += chunk.length; });
      response.on("end", () => { entry.ms = performance.now() - started; });
      if (!isPage || !response.headers["content-type"]?.includes("text/html")) {
        outgoing.writeHead(response.statusCode, response.headers);
        response.pipe(outgoing);
        return;
      }
      const chunks = [];
      response.on("data", chunk => chunks.push(chunk));
      response.on("end", () => {
        const probe = `<script>${script.replace("__JOURNEY_PARAMS__", () => JSON.stringify(state.params))}</script>`;
        const page = Buffer.from(Buffer.concat(chunks).toString().replace("<head>", () => `<head>${probe}`));
        const { "content-encoding": _, "content-length": __, "transfer-encoding": ___, etag: ____, ...rest } = response.headers;
        outgoing.writeHead(response.statusCode, { ...rest, "content-length": page.length });
        outgoing.end(page);
      });
    });
    forwarded.on("error", () => { if (!outgoing.headersSent) outgoing.writeHead(502); outgoing.end(); });
    incoming.pipe(forwarded);
  });
  server.on("upgrade", (incoming, socket, head) => {
    const peer = connect(Number(upstream.port), upstream.hostname, () => {
      const lines = Object.entries({ ...incoming.headers, host: upstream.host }).map(([name, value]) => `${name}: ${value}`);
      peer.write(`${incoming.method} ${incoming.url} HTTP/1.1\r\n${lines.join("\r\n")}\r\n\r\n`);
      if (head.length) peer.write(head);
      peer.pipe(socket).pipe(peer);
    });
    peer.on("error", () => socket.destroy());
    socket.on("error", () => peer.destroy());
  });
  await new Promise(resolve => server.listen(port, "127.0.0.1", resolve));
  return {
    url: `http://127.0.0.1:${server.address().port}`,
    requests: state.requests,
    expect(params, timeout = 40000) {
      state.params = params;
      state.requests.length = 0;
      return new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error("The page did not report")), timeout);
        state.waiting = result => { clearTimeout(timer); state.waiting = undefined; resolve(result); };
      });
    },
    close: () => { server.closeAllConnections(); server.close(); },
  };
}
