import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from './support/vite.mjs';

const server = await createServer({ root: fileURLToPath(new URL('..', import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const { clipboardImageFiles, nativeImageDropPaths, readNativeClipboardImage } = await server.ssrLoadModule('/src/home/clipboardImages.ts');
after(async () => { delete globalThis.window; await server.close(); });

test('accepts image items and falls back to files without duplicating images', () => {
  const image = new File(['pixels'], 'image.png', { type: 'image/png' });
  const text = new File(['text'], 'text.txt', { type: 'text/plain' });
  assert.deepEqual(clipboardImageFiles({ items: [], files: [image, text] }), [image]);
  assert.deepEqual(clipboardImageFiles({ items: [{ kind: 'file', type: 'image/png', getAsFile: () => image }], files: [image] }), [image]);
  assert.deepEqual(clipboardImageFiles({ items: [{ kind: 'file', type: 'image/png', getAsFile: () => null }], files: [image] }), [image]);
});

test('converts native image bytes into an attachment and preserves empty clipboard behavior', async () => {
  globalThis.window = {};
  assert.deepEqual(await readNativeClipboardImage(), []);
  window.go = { main: { ServerBridge: { ClipboardImage: async () => '' } } };
  assert.deepEqual(await readNativeClipboardImage(), []);
  window.go.main.ServerBridge.ClipboardImage = async () => 'data:image/png;base64,AQID';
  const [image] = await readNativeClipboardImage();
  assert.equal(image.type, 'image/png');
  assert.equal(image.name, 'clipboard.png');
  assert.deepEqual([...new Uint8Array(await image.arrayBuffer())], [1, 2, 3]);
});

test('accepts desktop image files with missing MIME types without accepting other files', async () => {
  for (const [name, type] of [['Screenshot.PNG', 'image/png'], ['photo.jpg', 'image/jpeg'], ['photo.jpeg', 'image/jpeg'], ['picture.webp', 'image/webp']]) {
    const file = new File(['image bytes'], name);
    const [image] = clipboardImageFiles({items: [{kind: 'file', type: '', getAsFile: () => file}], files: [file]});
    assert.equal(image.name, name);
    assert.equal(image.type, type);
    assert.equal(await image.text(), 'image bytes');
  }
  assert.deepEqual(clipboardImageFiles({items: [], files: [new File(['text'], 'notes.txt')]}), []);
});

test('recognizes native URI and multiline path drops without fetching remote URLs', () => {
  const transfer = (uri, text = '') => ({getData: type => type === 'text/uri-list' ? uri : text});
  assert.deepEqual(nativeImageDropPaths(transfer('# comment\r\nfile:///home/user/Screen%201.png\r\nfile:///home/user/Screen%232.jpeg\r\nfile:///home/user/Screen3.webp')), ['/home/user/Screen 1.png', '/home/user/Screen#2.jpeg', '/home/user/Screen3.webp']);
  assert.deepEqual(nativeImageDropPaths(transfer('', '/home/user/Screen 1.png\n"/home/user/Screen 2.jpeg"\n/home/user/Screen 3.webp')), ['/home/user/Screen 1.png', '/home/user/Screen 2.jpeg', '/home/user/Screen 3.webp']);
  assert.deepEqual(nativeImageDropPaths(transfer('file:///C:/Pictures/image.png')), ['C:/Pictures/image.png']);
  for (const value of ['https://example.com/image.png', 'file://remote-host/image.png', 'file:///home/user/notes.txt']) assert.deepEqual(nativeImageDropPaths(transfer(value)), []);
  assert.deepEqual(nativeImageDropPaths(transfer('', 'ordinary text')), []);
});
