import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const documents = new Map();
let root = process.cwd(), buffered = Buffer.alloc(0);

function send(message) {
  const body = Buffer.from(JSON.stringify({ jsonrpc: "2.0", ...message }));
  process.stdout.write(`Content-Length: ${body.length}\r\n\r\n`);
  process.stdout.write(body);
}

function places(word) {
  return readdirSync(root).filter(name => name.endsWith(".py")).sort().flatMap(name => {
    const uri = pathToFileURL(path.join(root, name)).href;
    const text = documents.get(uri) ?? readFileSync(path.join(root, name), "utf8");
    return text.split("\n").flatMap((line, number) => [...line.matchAll(new RegExp(`\\b${word}\\b`, "g"))].map(match => ({
      uri, line, range: { start: { line: number, character: match.index }, end: { line: number, character: match.index + word.length } },
    })));
  });
}

function wordAt({ textDocument, position }) {
  const line = documents.get(textDocument.uri).split("\n")[position.line];
  return [...line.matchAll(/\w+/g)].find(match => match.index <= position.character && position.character <= match.index + match[0].length)[0];
}

function answer(method, params) {
  if (method === "initialize") {
    if (params.rootUri) root = fileURLToPath(params.rootUri);
    return { capabilities: { positionEncoding: "utf-16", textDocumentSync: 1, definitionProvider: true, referencesProvider: true, renameProvider: true } };
  }
  if (method === "textDocument/definition") return places(wordAt(params)).filter(place => new RegExp(`^def ${wordAt(params)}\\b`).test(place.line)).map(({ uri, range }) => ({ uri, range }));
  if (method === "textDocument/references") return places(wordAt(params)).map(({ uri, range }) => ({ uri, range }));
  if (method === "textDocument/rename") {
    const changes = {};
    for (const { uri, range } of places(wordAt(params))) (changes[uri] ??= []).push({ range, newText: params.newName });
    return { changes };
  }
  return null;
}

process.stdin.on("data", data => {
  buffered = Buffer.concat([buffered, data]);
  for (;;) {
    const end = buffered.indexOf("\r\n\r\n");
    if (end < 0) return;
    const length = Number(/content-length: (\d+)/i.exec(buffered.subarray(0, end).toString())[1]);
    if (buffered.length < end + 4 + length) return;
    const message = JSON.parse(buffered.subarray(end + 4, end + 4 + length).toString());
    buffered = buffered.subarray(end + 4 + length);
    if (message.method === "exit") process.exit(0);
    if (message.method === "textDocument/didOpen") documents.set(message.params.textDocument.uri, message.params.textDocument.text);
    if (message.method === "textDocument/didChange") documents.set(message.params.textDocument.uri, message.params.contentChanges.at(-1).text);
    if (message.method === "textDocument/didClose") documents.delete(message.params.textDocument.uri);
    if (message.method && message.id !== undefined) send({ id: message.id, result: answer(message.method, message.params) });
  }
});
process.stdin.on("end", () => process.exit(0));
