import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from './support/vite.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));

const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: 'automatic' } });
after(() => server.close());
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
const { MarkdownContent } = await server.ssrLoadModule('/src/chat/MarkdownContent.tsx');
const tag = (id) => '[' + 'img-' + id + ']';
const render = (content) => renderToStaticMarkup(createElement(MarkdownContent, { content }));
const badges = (html) => (html.match(/class="composer-image-tag chat-image-tag(?: composer-(?:file|chat)-tag)?"/g) ?? []).length;

test('sent user text keeps image badges, literal formatting and line breaks after reopening', () => {
  const content = '[img-0] **literal**\n  [img-12] <script>alert(1)</script>\n[terminal-L3-L7]';
  const renderUser = value => renderToStaticMarkup(createElement(MarkdownContent, { content: value, preserveLineBreaks: true }));
  const html = renderUser(content);
  assert.equal(badges(html), 2);
  assert.ok(html.includes('chat-terminal-tag'));
  assert.ok(html.includes(' **literal**\n  <span'));
  assert.ok(html.includes('&lt;script&gt;alert(1)&lt;/script&gt;\n'));
  assert.equal(renderUser(JSON.parse(JSON.stringify({ content })).content), html);
});

test('sent and reopened content renders identical badges without metadata', () => {
  const content = 'Before ' + tag(0) + ' ' + tag(12) + ' ' + tag(0) + ' after';
  const saved = JSON.parse(JSON.stringify({ content }));
  const html = render(content);
  assert.equal(badges(html), 3);
  assert.equal(render(saved.content), html);
  assert.ok(html.includes('>' + tag(12) + '</span>'));
  assert.equal(saved.content, content);
});

test('preserves emphasis, lists and GFM tables', () => {
  const html = render('**' + tag(1) + '**\n\n- ' + tag(2) + '\n\n| Image |\n| --- |\n| ' + tag(3) + ' |');
  assert.equal(badges(html), 3);
  for (const element of ['strong', 'li', 'table', 'td']) assert.ok(html.includes('<' + element));
});

test('does not decorate inline, fenced or indented code', () => {
  const tick = String.fromCharCode(96);
  const html = render(tick + tag(1) + tick + '\n\n' + tick.repeat(3) + 'text\n' + tag(2) + '\n' + tick.repeat(3) + '\n\n    ' + tag(3));
  assert.equal(badges(html), 0);
  assert.ok(html.includes('<code>' + tag(1) + '</code>'));
  assert.ok(html.includes('chat-code-block'));
});

test('preserves links, reference links and image alt text', () => {
  const html = render('[' + tag(1) + '](./file.png) [' + tag(2) + '][ref] ![' + tag(3) + '](./image.png)\n\n[ref]: https://example.com');
  assert.equal(badges(html), 0);
  assert.ok(html.includes('href="./file.png"'));
  assert.ok(html.includes('chat-file-link'));
  assert.ok(html.includes('alt="' + tag(3) + '"'));
  assert.ok(html.includes('href="https://example.com"'));
});

test('leaves malformed tags and ordinary Markdown unchanged', () => {
  assert.equal(badges(render(tag('x') + tag(-1) + tag('') + '**bold**')), 0);
  assert.equal(render('Plain **bold**'), '<p>Plain <strong>bold</strong></p>');
});

test('does not enable raw HTML execution', () => {
  const html = render('<script>alert(1)</script>\n\n' + tag(0));
  assert.ok(!html.includes('<script>'));
  assert.equal(badges(html), 1);
});
test('keeps a lone image tag that Markdown would treat as a reference link', () => {
  const html = render(tag(0));
  assert.equal(badges(html), 1);
  assert.ok(html.includes('>' + tag(0) + '</span>'));
});

test('decorates terminal selection tags', () => {
  const tag = '[terminal-L3-L7]';
  const html = render('Output ' + tag + ' after');
  assert.equal((html.match(/chat-terminal-tag/g) ?? []).length, 1);
  assert.ok(html.includes('>' + tag + '</span>'));
});

 test('recovers standalone single-backtick text trees without flattening indentation', () => {
  const tick = String.fromCharCode(96);
  const tree = 'Nome corso.zip\n└── Nome corso/\n    ├── indice.html\n    └── Comunicazioni/';
  const html = render('La struttura:\n\n' + tick + 'text\n' + tree + '\n' + tick);
  assert.equal(html, render('La struttura:\n\n' + tick.repeat(3) + 'text\n' + tree + '\n' + tick.repeat(3)));
  assert.ok(html.includes('class="chat-line-indent">    </span><span class="chat-line-body">├── indice.html</span>'));
  assert.equal((html.match(/class="chat-code-line"/g) ?? []).length, 4);
});

test('leaves ordinary multiline inline code and existing fences unchanged', () => {
  const tick = String.fromCharCode(96);
  assert.equal(render(tick + 'first\nsecond' + tick), '<p><code>first second</code></p>');
  const fenced = tick.repeat(3) + 'text\n' + tick + 'text\nexample\n' + tick + '\n' + tick.repeat(3);
  assert.equal((render(fenced).match(/class="chat-code-block"/g) ?? []).length, 1);
  assert.ok(render(fenced).includes('>text</div>') === false);
  assert.equal((render(tick.repeat(3) + 'text\nunclosed').match(/class="chat-code-block"/g) ?? []).length, 1);
  assert.equal(render(tick + 'text\nunclosed').includes('chat-code-block'), false);
  assert.equal(render(tick + 'text\nunclosed').includes('<code>'), false);
});

test('recovers a Java snippet with single-backtick delimiters as one code block', () => {
  const code = 'import java.util.HashMap;\npublic class Main {\n    record Key(String name) {\n        @Override\n        public int hashCode() { return 4; }\n    }\n\n    public static void main(String[] args) {\n        var map = new HashMap<Key, Integer>();\n    }\n}';
  const html = render('`java\n' + code + '\n`');
  assert.equal(html, render('```java\n' + code + '\n```'));
  assert.equal((html.match(/class="chat-code-block"/g) ?? []).length, 1);
  assert.ok(html.includes('>Java</div>'));
  assert.equal((html.match(/class="chat-code-line"/g) ?? []).length, code.split('\n').length);
});

 test('markdown images use the interactive image viewer', () => {
  const html = render('![Generated sailboat](/images/sailboat.png)');
  assert.ok(html.includes('class="chat-markdown-image"'));
  assert.ok(html.includes('aria-label="Enlarge Generated sailboat"'));
  assert.ok(html.includes('src="/images/sailboat.png"'));
  assert.ok(html.includes('type="button"'));
});

test('named image, document and chat tags keep their badges after reopening', () => {
  const content = '[img-4: screenshot.png] [file-123-0: report.pdf] [chat-124-0: Planning]';
  const html = render(content);
  assert.equal(badges(html), 3);
  assert.ok(html.includes('>[img-4: screenshot.png]</span>'));
  assert.ok(html.includes('composer-file-tag">[file-123-0: report.pdf]</span>'));
  assert.ok(html.includes('composer-chat-tag">[chat-124-0: Planning]</span>'));
  assert.equal(render(JSON.parse(JSON.stringify({content})).content), html);
});
