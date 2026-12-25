import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from './support/vite.mjs';

const server = await createServer({ root: fileURLToPath(new URL('..', import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const { attachmentFiles, attachmentPaths, readNativeAttachments } = await server.ssrLoadModule('/src/home/attachments.ts');
const { snapshotComposerImages, chatImageInputs } = await server.ssrLoadModule('/src/chat/chatClient.ts');
after(async () => { delete globalThis.window; await server.close(); });

test('accepts mixed image and document drops without duplicating files', () => {
  const files = [new File(['pixels'], 'photo.png', { type: 'image/png' }), new File(['%PDF'], 'report.pdf', { type: 'application/pdf' })];
  assert.deepEqual(attachmentFiles({ items: [], files }), files);
  assert.deepEqual(attachmentFiles({ items: files.map(file => ({kind: 'file', getAsFile: () => file})), files }), files);
  assert.deepEqual(attachmentPaths({ getData: type => type === 'text/uri-list' ? 'file:///tmp/my%20report.pdf\nfile:///tmp/photo.png' : '' }), ['/tmp/my report.pdf', '/tmp/photo.png']);
});

test('native attachment bridge preserves document bytes and filename', async () => {
  globalThis.window = { go: { main: { ServerBridge: { ReadDroppedFiles: async paths => {
    assert.deepEqual(paths, ['/tmp/report.pdf']);
    return [{ name: 'report.pdf', data: 'data:application/pdf;base64,JVBERg==' }];
  } } } } };
  const [file] = await readNativeAttachments(['/tmp/report.pdf']);
  assert.equal(file.name, 'report.pdf');
  assert.equal(file.type, 'application/pdf');
  assert.equal(await file.text(), '%PDF');
});

test('snapshot and wire payload preserve attachment kind and named tag', async () => {
  const attachment = {id: 1, name: 'report.pdf', tag: '[file-1: report.pdf]', kind: 'file', url: 'data:application/pdf;base64,JVBERg=='};
  const [snapshot] = await snapshotComposerImages([attachment]);
  assert.equal(snapshot.kind, 'file');
  assert.equal(snapshot.tag, attachment.tag);
  assert.deepEqual(chatImageInputs([snapshot]), [{data: attachment.url, name: attachment.name, kind: 'file', tag: attachment.tag}]);
});
