import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from './support/vite.mjs';

const server = await createServer({ root: fileURLToPath(new URL('..', import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const { attachmentFiles, attachmentKind, attachmentLimitError, attachmentPaths, fileFromDataURL, normalizeAttachment, readNativeAttachments } = await server.ssrLoadModule('/src/home/attachments.ts');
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

test('videos are recognized, limited apart from other files and sent with the images', async () => {
  assert.equal(attachmentKind(new File(['x'], 'clip.mov', { type: 'video/quicktime' })), 'video');
  assert.equal(attachmentKind(new File(['x'], 'clip.MKV')), 'video');
  assert.equal(attachmentKind(new File(['x'], 'clip.avi', { type: 'video/x-msvideo' })), 'file');
  assert.equal(normalizeAttachment(new File(['x'], 'clip.mp4')).type, 'video/mp4');
  const size = 1024 * 1024;
  assert.equal(attachmentLimitError([{ kind: 'video', size: 60 * size }, { kind: 'image', size: 5 * size }]), '');
  assert.match(attachmentLimitError([{ kind: 'video', size: 40 * size }, { kind: 'video', size: 30 * size }]), /64 MiB/);
  assert.match(attachmentLimitError([{ kind: 'image', size: 6 * size }]), /5 MiB/);
  const attachment = { id: 2, name: 'clip.mp4', tag: '[img-2: clip.mp4]', kind: 'video', url: 'data:video/mp4;base64,AAAA' };
  const [snapshot] = await snapshotComposerImages([attachment]);
  assert.equal(snapshot.kind, 'video');
  assert.deepEqual(chatImageInputs([snapshot]), [{ data: attachment.url, name: attachment.name, kind: undefined, tag: attachment.tag }]);
});

test('large native files are decoded in chunks without losing bytes', async () => {
  const bytes = Buffer.alloc(7 * 1024 * 1024 + 1, 0).map((_, index) => index % 251);
  const file = fileFromDataURL(`data:video/mp4;base64,${bytes.toString('base64')}`, 'clip.mp4');
  assert.equal(file.type, 'video/mp4');
  assert.equal(file.name, 'clip.mp4');
  assert.ok(bytes.equals(Buffer.from(await file.arrayBuffer())));
  assert.throws(() => fileFromDataURL('https://example.com/clip.mp4', 'clip.mp4'), /Invalid file attachment response/);
});
