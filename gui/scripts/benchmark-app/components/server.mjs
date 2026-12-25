import { createReadStream, existsSync, readFileSync } from "node:fs";
import { createServer, request } from "node:http";
import { connect } from "node:net";
import { extname, join } from "node:path";

const types = { ".css": "text/css", ".html": "text/html", ".js": "text/javascript", ".json": "application/json", ".svg": "image/svg+xml", ".wasm": "application/wasm", ".woff2": "font/woff2", ".webmanifest": "application/manifest+json" };

// Serves a build and forwards the API to a disposable daemon. Isolation headers unlock precise timers.
export async function serveBuild(directory, target) {
  const upstream = new URL(target);
  const isolation = { "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Embedder-Policy": "credentialless" };
  const server = createServer((incoming, outgoing) => {
    const { pathname } = new URL(incoming.url, "http://localhost");
    const file = join(directory, pathname);
    if (pathname !== "/" && file.startsWith(directory) && extname(file) && existsSync(file)) {
      outgoing.writeHead(200, { ...isolation, "Content-Type": types[extname(file)] ?? "application/octet-stream", "Cache-Control": "max-age=3600" });
      createReadStream(file).pipe(outgoing);
      return;
    }
    if (incoming.headers.accept?.includes("text/html")) {
      outgoing.writeHead(200, { ...isolation, "Content-Type": "text/html" });
      outgoing.end(readFileSync(join(directory, "index.html")));
      return;
    }
    const headers = { ...incoming.headers, host: upstream.host };
    if (headers.origin) headers.origin = upstream.origin;
    const forwarded = request({ host: upstream.hostname, port: upstream.port, path: incoming.url, method: incoming.method, headers }, response => {
      outgoing.writeHead(response.statusCode, response.headers);
      response.pipe(outgoing);
    });
    forwarded.on("error", () => { if (!outgoing.headersSent) outgoing.writeHead(502); outgoing.end(); });
    incoming.pipe(forwarded);
  });
  server.on("upgrade", (incoming, socket, head) => {
    const peer = connect(Number(upstream.port), upstream.hostname, () => {
      const lines = Object.entries({ ...incoming.headers, host: upstream.host, origin: upstream.origin }).map(([key, value]) => `${key}: ${value}`);
      peer.write(`${incoming.method} ${incoming.url} HTTP/1.1\r\n${lines.join("\r\n")}\r\n\r\n`);
      if (head.length) peer.write(head);
      peer.pipe(socket).pipe(peer);
    });
    peer.on("error", () => socket.destroy());
    socket.on("error", () => peer.destroy());
  });
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  return { url: `http://127.0.0.1:${server.address().port}`, close: () => { server.closeAllConnections(); server.close(); } };
}
