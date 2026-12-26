import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import { page, load } from './composer/fixture.mjs';

test('a dropped video previews in the composer and opens from the sent message', async () => {
  const clip = (await readFile(new URL('../../test/testdata/video/vp9.webm', import.meta.url))).toString('base64');
  await load();
  await page.evaluate((data) => {
    window.setComposer('Watch ');
    const bytes = Uint8Array.from(atob(data), char => char.charCodeAt(0));
    const transfer = new DataTransfer();
    transfer.items.add(new File([bytes], 'clip.webm', { type: 'video/webm' }));
    document.body.dispatchEvent(new DragEvent('drop', { dataTransfer: transfer, bubbles: true, cancelable: true }));
  }, clip);
  await page.waitForFunction(() => document.querySelector('.welcome-composer .composer-image-preview video')?.videoWidth === 320);
  const preview = await page.evaluate(() => {
    const video = document.querySelector('.welcome-composer .composer-image-preview video');
    video.click();
    const box = video.getBoundingClientRect();
    return { text: document.querySelector('textarea').value, width: Math.round(box.width), height: Math.round(box.height), dialog: !!document.querySelector('.composer-image-lightbox') };
  });
  assert.match(preview.text, /\[img-0: clip\.webm\]/);
  assert.ok(preview.width <= 96 && preview.height <= 96);
  assert.equal(preview.dialog, false);
  await page.evaluate(() => window.submitComposer());
  await page.waitForFunction(() => window.lastSentMessage?.images?.length === 1);
  assert.deepEqual(await page.evaluate(() => window.lastSentMessage.images.map(({ kind, url }) => [kind, url.startsWith('data:video/webm;base64,')])), [['video', true]]);
  await page.waitForFunction(() => document.querySelector('.chat-message .composer-image-preview video')?.videoWidth === 320);
  const thumbnail = await page.evaluate(() => {
    const video = document.querySelector('.chat-message .composer-image-preview video');
    const box = video.closest('figure').getBoundingClientRect();
    const fit = getComputedStyle(video).objectFit;
    video.click();
    return { width: Math.round(box.width), height: Math.round(box.height), fit };
  });
  assert.deepEqual(thumbnail, { width: 96, height: 96, fit: 'cover' });
  await page.waitForFunction(() => document.querySelector('.composer-image-lightbox video[controls]')?.videoWidth === 320);
});
