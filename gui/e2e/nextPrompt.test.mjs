import assert from 'node:assert/strict';
import { test } from 'node:test';
import { page, load, nextPrompt } from './composer/fixture.mjs';

const composer = page.locator('textarea[aria-label="Message"]');
const offered = (text) => page.waitForFunction((expected) => document.querySelector('textarea[aria-label="Message"]').placeholder === expected, text);

test('a predicted message is offered in an idle chat and accepted with Tab', async () => {
  nextPrompt.text = 'Run the tests';
  await load();
  await offered('Run the tests');
  await composer.focus();
  await page.keyboard.press('Tab');
  await page.waitForFunction(() => document.querySelector('textarea[aria-label="Message"]').value === 'Run the tests');
  assert.equal(await page.locator('.composer-accept-prompt').count(), 0);
  await page.keyboard.press('Control+z');
  assert.equal(await composer.inputValue(), '');
  await page.locator('.composer-accept-prompt').click();
  assert.equal(await composer.inputValue(), 'Run the tests');
  await page.evaluate(() => window.submitComposer());
  await page.waitForFunction(() => window.lastSentMessage?.content === 'Run the tests');
  await offered('Ask Solomon anything...');
});

test('Escape dismisses the predicted message and Enter never sends it', async () => {
  nextPrompt.text = 'Run the tests';
  await load();
  await offered('Run the tests');
  await composer.focus();
  await page.keyboard.press('Enter');
  assert.equal(await page.evaluate(() => window.lastSentMessage), undefined);
  await page.keyboard.press('Escape');
  await offered('Ask Solomon anything...');
  await page.keyboard.press('Tab');
  assert.equal(await composer.inputValue(), '');
  if (process.env.SOLOMON_TEST_SHOT) {
    await load();
    await offered('Run the tests');
    await page.screenshot({ path: process.env.SOLOMON_TEST_SHOT });
  }
});

test('a chat without a prediction keeps the usual placeholder', async () => {
  nextPrompt.text = '';
  await load();
  await offered('Ask Solomon anything...');
  assert.equal(await page.locator('.composer-accept-prompt').count(), 0);
});
