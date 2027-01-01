import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { test } from 'node:test';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { chromium } from 'playwright-core';
import { launchDesktopWebKit } from '../scripts/webkit-driver.mjs';

test('renders diagrams and recovers from invalid streaming source', async () => {
  const fixture = `import React from 'react';
    import {createRoot} from 'react-dom/client';
    import {flushSync} from 'react-dom';
    import {MarkdownContent} from '/src/chat/MarkdownContent.tsx';
    import '/src/theme/themes.css';
    import {diagramSize, DiagramUnitContext} from '/src/chat/diagramSizing.ts';
    window.diagramSize=diagramSize;
    import {themeDiagram} from '/src/chat/diagramTheme.ts';
    window.themeDiagram=themeDiagram;
    window.runtime={ClipboardSetText:async text=>{window.copied=text;return true;}};
    const root=createRoot(document.getElementById('root'));
    window.show=(content,isStreaming=true,unit=600)=>flushSync(()=>root.render(<DiagramUnitContext.Provider value={unit}><MarkdownContent content={content} isStreaming={isStreaming}/></DiagramUnitContext.Provider>));`;
  const cacheDir = await mkdtemp(join(tmpdir(), 'solomon-mermaid-'));
  const server = await createServer({
    cacheDir,
    root: fileURLToPath(new URL('..', import.meta.url)), configFile: false,
    optimizeDeps: { noDiscovery: true, include: ['react', 'react-dom/client', 'react-dom', 'react/jsx-runtime', 'react/jsx-dev-runtime', 'react-markdown', 'remark-gfm', 'remark-math', 'rehype-katex', 'katex', '@shikijs/core', '@shikijs/engine-oniguruma', '@shikijs/engine-oniguruma/wasm-inlined', 'mermaid', '@mermaid-js/layout-elk', '@mermaid-js/plugin-math'] },
    esbuild: { jsx: 'automatic' }, server: { host: '127.0.0.1', port: 0, hmr: false },
    plugins: [{
      name: 'mermaid-fixture',
      resolveId: id => id === '/fixture.tsx' ? id : undefined,
      load: id => id === '/fixture.tsx' ? fixture : undefined,
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          if (req.url !== '/fixture') return next();
          res.setHeader('Content-Type', 'text/html');
          res.end('<!doctype html><div id="root"></div><script>window.errors=[];window.addEventListener("error",e=>window.errors.push(e.message));window.addEventListener("unhandledrejection",e=>window.errors.push(String(e.reason)));</script><script type="module" src="/fixture.tsx"></script>');
        });
      },
    }],
  });
  let browser;
  try {
    await server.listen();
    const executablePath = process.env.SOLOMON_TEST_BROWSER || ['/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome'].find(existsSync);
    browser = process.env.SOLOMON_TEST_ENGINE === 'webkitgtk' ? await launchDesktopWebKit() : await chromium.launch({ executablePath, headless: true, args: ['--no-sandbox'] });
    const page = await browser.newPage();
    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/fixture`);
    await page.waitForFunction(() => typeof window.show === 'function' || window.errors?.length);
    assert.deepEqual(await page.evaluate(() => window.errors), []);
    const show = code => page.evaluate(content => window.show(content), '```mermaid\n' + code + '\n```');
    await show('flowchart TD\nA[Il tool termina] --> B[Ricevi output]\nB --> C{Output comprimibile?}');
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview img')?.naturalWidth > 0 || document.querySelector('.chat-mermaid-status')?.title);
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    assert.match(decodeURIComponent(await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').getAttribute('src'))), /Ricevi/);
    assert.equal(await page.evaluate(() => document.querySelector('pre')), null);
    await page.evaluate(() => document.querySelector('button[aria-label="Copy SVG"]').click());
    await page.waitForFunction(() => window.copied?.startsWith('<svg'));
    assert.match(await page.evaluate(() => window.copied), /#0d3566/);
    assert.match(await page.evaluate(() => window.copied), /#3b8fd1/);
    await page.evaluate(() => [...document.querySelectorAll('.chat-mermaid-switch button')].find(button => button.textContent === 'Source').click());
    await page.waitForFunction(() => !!document.querySelector('pre'));
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-preview')), null);
    await page.evaluate(() => document.querySelector('button[aria-label="Copy text"]').click());
    await page.waitForFunction(() => window.copied?.startsWith('flowchart TD'));
    assert.match(await page.evaluate(() => window.copied), /Output comprimibile/);
    await page.evaluate(() => document.querySelector('.chat-mermaid-switch button').click());
    const previousImage = await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').src);
    await show('not a valid diagram');
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'true');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').src), previousImage);
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-status')?.textContent.includes('Preview unavailable'));
    assert.equal(await page.evaluate(() => document.querySelector('button[aria-label="Copy SVG"]').disabled), true);
    await page.evaluate(() => [...document.querySelectorAll('.chat-mermaid-switch button')].find(button => button.textContent === 'Source').click());
    await page.waitForFunction(() => !!document.querySelector('pre'));
    assert.match(await page.evaluate(() => document.querySelector('pre').innerText), /not a valid diagram/);
    await page.evaluate(() => document.querySelector('.chat-mermaid-switch button').click());
    await show('sequenceDiagram\nAlice->>Bob: Hello');
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false' && !document.querySelector('.chat-mermaid-status')?.title);
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview img')?.naturalWidth > 0 || document.querySelector('.chat-mermaid-status')?.title);
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    assert.match(decodeURIComponent(await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').getAttribute('src'))), /Hello/);
    await page.evaluate(() => window.show('```js\nconst x = 1;\n```'));
    await page.waitForFunction(() => !document.querySelector('.chat-mermaid-preview'));
    await show('sequenceDiagram\nAlice->>Bob: Hello');
    await page.waitForFunction(() => !!document.querySelector('.chat-mermaid-preview'));
    const restored = await page.evaluate(() => {
      const preview = document.querySelector('.chat-mermaid-preview');
      return {
        pending: preview.getAttribute('aria-busy'),
        animation: getComputedStyle(preview.querySelector('img')).animationName,
        transition: getComputedStyle(preview).transitionProperty,
        height: preview.style.height,
      };
    });
    assert.deepEqual(restored, { pending: 'false', animation: 'none', transition: 'none', height: '' });
    await show('zenuml\n title Accesso\n Utente->Server.accedi() {\n Server->Database.verifica()\n }');
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview img')?.naturalWidth > 0);
    const zenSVG = decodeURIComponent(await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').src));
    assert.match(zenSVG, /Accesso/);
    assert.match(zenSVG, /Database/);
    const zenColors = await page.evaluate(() => {
      const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
      const holder = document.createElement('div');
      holder.style.position = 'absolute';
      holder.style.visibility = 'hidden';
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const colors = {
        background: getComputedStyle(holder.querySelector('.zenuml-frame-background')).fill,
        participant: getComputedStyle(holder.querySelector('.zenuml-participant-box rect')).fill,
        label: getComputedStyle(holder.querySelector('.zenuml-participant text')).fill,
        line: getComputedStyle(holder.querySelector('.zenuml-message-line')).stroke,
        arrow: getComputedStyle(holder.querySelector('.zenuml-arrowhead-filled path')).fill,
      };
      holder.remove();
      return colors;
    });
    assert.deepEqual(zenColors, {
      background: 'rgb(8, 42, 84)', participant: 'rgb(13, 53, 102)',
      label: 'rgb(232, 229, 223)', line: 'rgb(59, 143, 209)',
      arrow: 'rgb(59, 143, 209)',
    });
    await page.waitForFunction(() => localStorage.getItem('solomon.mermaid.svg.v10')?.includes('zenuml-participant'));

    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/fixture`);
    await page.waitForFunction(() => typeof window.show === 'function');
    await page.evaluate(() => window.show('```mermaid\nsequenceDiagram\nAlice->>Bob: Hello\n```', false));
    await page.waitForFunction(() => !!document.querySelector('.chat-mermaid-preview'));
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-preview').getAttribute('aria-busy')), 'false');
    assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.chat-mermaid-preview img')).animationName), 'none');
    await page.evaluate(() => window.show('```mermaid\nflowchart LR\nCompleted-->Direct\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.chat-mermaid-preview')).transitionProperty), 'none');
    assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.chat-mermaid-preview img')).animationName), 'none');
    await page.setViewportSize({ width: 360, height: 700 });
    await page.evaluate(() => window.show('```mermaid\nflowchart LR\nA-->B\nB-->C\nD-->E\nE-->F\nG-->D\nE-->A\nG-->C\nA-->F\nE-->G\nF-->A\nD-->G\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    const readRoutes = () => page.evaluate(() => {
      const image = document.querySelector('.chat-mermaid-preview img');
      const preview = image.closest('.chat-mermaid-preview');
      const svg = new DOMParser().parseFromString(decodeURIComponent(image.src.split(',').slice(1).join(',')), 'image/svg+xml');
      return {
        fits: image.getBoundingClientRect().right <= preview.getBoundingClientRect().right && preview.scrollWidth === preview.clientWidth,
        edges: [...svg.querySelectorAll('.edgePaths > .edge')].map(edge => ({
          id: edge.getAttribute('data-id'),
          d: edge.querySelector('path').getAttribute('d'),
          arrows: edge.querySelectorAll('.marker').length,
        })),
      };
    });
    const assertSeparate = ({ fits, edges }, count) => {
      assert.ok(fits);
      assert.equal(edges.length, count);
      assert.ok(edges.every(edge => edge.arrows === 1));
      const runs = edges.flatMap(({ id, d }) => {
        let previous;
        return [...d.matchAll(/([MLA])([^MLA]*)/g)].flatMap(([, command, body]) => {
          const [x, y] = body.match(/-?[\d.]+/g).map(Number).slice(-2);
          const start = previous;
          previous = { x, y };
          if (command !== 'L') return [];
          const axis = Math.abs(start.x - x) < 0.01 ? 'y' : 'x';
          const lane = axis === 'x' ? 'y' : 'x';
          return [{ id, axis, lane: previous[lane], from: Math.min(start[axis], previous[axis]), to: Math.max(start[axis], previous[axis]) }];
        });
      });
      assert.deepEqual(runs.filter((run, index) => runs.slice(0, index).some(other =>
        run.id !== other.id && run.axis === other.axis && Math.abs(run.lane - other.lane) < 3 &&
        Math.min(run.to, other.to) - Math.max(run.from, other.from) > 0.01,
      )), []);
    };
    assertSeparate(await readRoutes(), 11);
    const layoutOf = async source => {
      await page.evaluate(content => window.show(content, false), `\`\`\`mermaid\n${source}\n\`\`\``);
      await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
      return page.evaluate(() => {
        const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
        const root = new DOMParser().parseFromString(svg, 'image/svg+xml').documentElement;
        return [root.getAttribute('viewBox'), ...[...root.querySelectorAll('[transform^="translate("]')].map(node => node.getAttribute('transform'))];
      });
    };
    const withLayout = (layout, source) => `---\nconfig:\n  layout: ${layout}\n---\n${source}`;
    const branches = 'flowchart LR\nA-->B\nB-->C\nD-->E\nE-->F\nG-->D\nE-->A\nG-->C\nA-->F\nE-->G\nF-->A\nD-->G';
    const standard = await layoutOf(branches);
    assert.deepEqual(standard, await layoutOf(withLayout('elk', branches)));
    assert.notDeepEqual(standard, await layoutOf(withLayout('dagre', branches)));
    const mindmap = 'mindmap\n  root((Root))\n    One\n    Two\n    Three';
    assert.notDeepEqual(await layoutOf(mindmap), await layoutOf(withLayout('elk', mindmap)));
    for (const [source, count] of [
      ['S-->B & G & F\nB-->D\nG-->D\nD-->C\nD-->C\nC-->E\nE-->B & F', 10],
      ['S --> B\nS --> C\nB --> D\nC --> E\nD --> C\nD --> F\nE --> B\nE --> F\nG --> D', 9],
      ['A-->B & C & D & E & F & G & H\nB & C & D & E & F & G & H-->Z', 14],
      ['A-->B\nA-->B\nA-->B\nA-->B\nA-->B\nA-->B', 6],
    ]) {
      await page.evaluate(content => window.show(content, false), `\`\`\`mermaid\nflowchart LR\n${source}\n\`\`\``);
      await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
      assertSeparate(await readRoutes(), count);
    }
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.evaluate(() => window.show('```mermaid\ntreemap-beta\n"Progetto"\n  "Frontend"\n    "GUI": 40\n    "TUI": 25\n  "Backend"\n    "API": 20\n    "Storage": 15\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    const treemapColors = await page.evaluate(() => {
      const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const leaf = holder.querySelector('.treemapLeaf');
      const colors = { fill: getComputedStyle(leaf).fill, stroke: getComputedStyle(leaf).stroke, opacity: getComputedStyle(leaf).fillOpacity };
      holder.remove();
      return colors;
    });
    assert.ok(['rgb(8, 42, 84)', 'rgb(13, 53, 102)'].includes(treemapColors.fill));
    assert.equal(treemapColors.stroke, 'rgb(59, 143, 209)');
    assert.equal(treemapColors.opacity, '1');
    await page.evaluate(() => window.show('```mermaid\nradar-beta\n axis v["Velocità"], q["Qualità"], s["Semplicità"]\n curve a["Soluzione A"]{8,9,7}\n curve b["Soluzione B"]{5,6,8}\n max 10\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    const radarColors = await page.evaluate(() => {
      const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const colors = {
        first: getComputedStyle(holder.querySelector('.radarCurve-0')).stroke,
        second: getComputedStyle(holder.querySelector('.radarCurve-1')).stroke,
        legend: getComputedStyle(holder.querySelector('.radarLegendBox-1')).fill,
        grid: getComputedStyle(holder.querySelector('.radarGraticule')).fill,
      };
      holder.remove();
      return colors;
    });
    assert.deepEqual(radarColors, { first: 'rgb(59, 143, 209)', second: 'rgb(255, 199, 4)', legend: 'rgb(255, 199, 4)', grid: 'none' });
    await page.evaluate(() => window.show('```mermaid\nrequirementDiagram\n requirement accesso {\n id: R1\n text: Accesso autenticato\n risk: high\n verifymethod: test\n }\n element verifica {\n type: test\n }\n verifica - verifies -> accesso\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    const sizing = await page.evaluate(() => ({
      compact: window.diagramSize('<svg viewBox="0 0 300 200"/>', 600),
      fitted: window.diagramSize('<svg viewBox="0 0 400 600"/>', 600),
      tall: window.diagramSize('<svg viewBox="0 0 400 1800"/>', 600),
    }));
    assert.deepEqual(sizing.compact, { width: 300, height: 200, units: 1 });
    assert.deepEqual(sizing.fitted, { width: 320, height: 480, units: 1 });
    assert.deepEqual(sizing.tall, { width: 373, height: 1680, units: 3 });
    const radarCode = '```mermaid\nradar-beta\n axis A,B,C\n curve a{1,2,3}\n```';
    await page.evaluate(content => window.show(content, false, 450), radarCode);
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    const beforeResize = await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').src);
    await page.evaluate(content => window.show(content, false, 700), radarCode);
    await page.waitForFunction(() => Number(document.querySelector('.chat-mermaid-preview img').dataset.diagramUnits) === 1);
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-preview img').src), beforeResize);
    await page.evaluate(() => window.show('```mermaid\nsankey-beta\n\nEntrate,Sviluppo,60\nEntrate,Infrastruttura,25\nEntrate,Supporto,15\nSviluppo,GUI,35\nSviluppo,TUI,25\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    const sankeyColors = await page.evaluate(() => {
      const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const result = {
        blend: getComputedStyle(holder.querySelector('.link')).mixBlendMode,
        opacity: getComputedStyle(holder.querySelector('.link path')).strokeOpacity,
        labelsOnTop: Boolean(holder.querySelector('.links').compareDocumentPosition(holder.querySelector('.node-labels')) & Node.DOCUMENT_POSITION_FOLLOWING),
        source: holder.querySelector('.nodes .node rect').getAttribute('fill'),
        gradients: holder.querySelectorAll('.links linearGradient').length,
        target: holder.querySelectorAll('.nodes .node rect')[1].getAttribute('fill'),
        stroke: holder.querySelector('.link path').getAttribute('stroke'),
      };
      holder.remove();
      return result;
    });
    assert.equal(sankeyColors.blend, 'normal');
    assert.equal(sankeyColors.opacity, '0.5');
    assert.equal(sankeyColors.labelsOnTop, true);
    assert.equal(sankeyColors.source, '#3b8fd1');
    assert.equal(sankeyColors.gradients, 0);
    assert.equal(sankeyColors.stroke, sankeyColors.target);
    const crowdedLinks = ['A,B', 'A,C', 'A,D', 'B,E', 'C,F', 'D,G', 'E,H', 'F,I', 'G,J', 'H,K', 'I,L', 'J,M'];
    for (const [linkColor, end] of [['target', 1], ['source', 0], ['#123456', -1]]) {
      const code = `---\nconfig:\n  sankey:\n    linkColor: '${linkColor}'\n---\nsankey-beta\n\n${crowdedLinks.map(link => `${link},5`).join('\n')}`;
      await page.evaluate(content => window.show(content, false), `\`\`\`mermaid\n${code}\n\`\`\``);
      await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
      assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
      const crowded = await page.evaluate(() => {
        const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
        const documentSVG = new DOMParser().parseFromString(svg, 'image/svg+xml');
        const colors = [...documentSVG.querySelectorAll('.nodes .node rect')].map(node => {
          const fill = node.getAttribute('fill');
          const pattern = fill.match(/^url\(#(.+)\)$/)?.[1];
          return { fill, colors: pattern ? [...documentSVG.getElementById(pattern).children].map(band => band.getAttribute('fill')) : [fill] };
        });
        return { nodes: colors, strokes: [...documentSVG.querySelectorAll('.links path')].map(path => path.getAttribute('stroke')) };
      });
      const names = [...'ABCDEFGHIJKLM'];
      assert.equal(crowded.nodes.length, names.length);
      assert.equal(new Set(crowded.nodes.map(node => node.colors.join())).size, names.length);
      assert.ok(crowded.nodes.slice(0, 10).every(node => node.colors.length === 1));
      assert.ok(crowded.nodes.slice(10).every(node => node.colors.length === 2));
      crowdedLinks.forEach((link, index) => {
        const ends = link.split(',').map(name => crowded.nodes[names.indexOf(name)]);
        assert.notEqual(ends[0].colors[0], ends[1].colors[0], link);
        assert.equal(crowded.strokes[index], end < 0 ? linkColor : ends[end].fill, `${linkColor} ${link}`);
      });
    }
    await page.evaluate(() => window.show('```mermaid\nkanban\n todo[Da fare]\n  task1[Scrivere test]\n  task2[Aggiornare documentazione]\n doing[In corso]\n  task3[Renderer TUI]\n done[Completato]\n  task4[Prototipo]\n```', false));
    await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
    assert.equal(await page.evaluate(() => document.querySelector('.chat-mermaid-status')?.title || ''), '');
    const kanbanColors = await page.evaluate(() => {
      const svg = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const section = getComputedStyle(holder.querySelector('.sections rect'));
      const card = getComputedStyle(holder.querySelector('.items rect'));
      const result = { background: section.fill, border: section.stroke, card: card.fill, cardBorder: card.stroke };
      holder.remove();
      return result;
    });
    assert.deepEqual(kanbanColors, { background: 'rgb(8, 42, 84)', border: 'rgb(23, 72, 117)', card: 'rgb(13, 53, 102)', cardBorder: 'rgb(59, 143, 209)' });
    const formulas = async source => {
      await page.evaluate(content => window.show(content, false), `\`\`\`mermaid\n${source}\n\`\`\``);
      await page.waitForFunction(() => document.querySelector('.chat-mermaid-preview')?.getAttribute('aria-busy') === 'false');
      return page.evaluate(() => {
        const holder = document.createElement('div');
        holder.innerHTML = decodeURIComponent(document.querySelector('.chat-mermaid-preview img').src.split(',').slice(1).join(','));
        document.body.appendChild(holder);
        const context = document.createElement('canvas').getContext('2d');
        const pixel = color => {
          context.fillStyle = color;
          context.fillRect(0, 0, 1, 1);
          return [...context.getImageData(0, 0, 1, 1).data.slice(0, 3)];
        };
        const result = {
          math: [...holder.querySelectorAll('[role=math]')].map(node => ({ tex: node.getAttribute('aria-label'), glyphs: node.querySelectorAll('path').length, fill: pixel(getComputedStyle(node).fill) })),
          text: [...holder.querySelectorAll('text')].map(node => node.textContent).join(' '),
        };
        holder.remove();
        return result;
      });
    };
    const flowMath = await formulas(String.raw`flowchart LR
      A["Input $$x^2$$"] -->|"$$\nabla L$$"| B["$$\frac{1$$"]
      B --> C["$$\href{javascript:alert(1)}{x}$$"]`);
    assert.deepEqual(flowMath.math.map(({ tex, fill }) => ({ tex, fill })), [String.raw`\nabla L`, 'x^2'].map(tex => ({ tex, fill: [232, 229, 223] })));
    assert.ok(flowMath.math.every(({ glyphs }) => glyphs >= 2));
    assert.ok(flowMath.text.includes('Input') && flowMath.text.includes(String.raw`$$\frac{1$$`));
    const mindMath = await formulas('mindmap\n  root((Root))\n    a["$$x^2$$"]');
    assert.deepEqual(mindMath.math.map(({ fill }) => fill), [[8, 42, 84]]);
    const mergedEnds = await page.evaluate(() => {
      const routes = [
        'M0,10L75,10A5,5 0 0,1 80,15L80,95A5,5 0 0,0 85,100L113,100',
        'M0,40L65,40A5,5 0 0,1 70,45L70,95A5,5 0 0,0 75,100L113,100',
        'M0,100L113,100',
        'M0,160L65,160A5,5 0 0,0 70,155L70,105A5,5 0 0,1 75,100L113,100',
        'M0,190L75,190A5,5 0 0,0 80,185L80,105A5,5 0 0,1 85,100L113,100',
      ];
      const diagram = (paths, radius) => `<svg xmlns="http://www.w3.org/2000/svg"><g class="edgePaths">${paths.map((path, index) => `
        <g class="edge" data-id="L_${index}"><path d="${path}" fill="none"/><path class="marker" d="M120,${path.split(',').at(-1)}l-8,4v-8Z"/></g>`).join('')}</g>
        <g class="edgeLabels"/><g class="nodes"><g class="node" transform="translate(180,100)"><rect x="-60" y="-23.5" width="120" height="47" rx="${radius}"/></g></g></svg>`;
      const read = svg => [...new DOMParser().parseFromString(svg, 'image/svg+xml').querySelectorAll('.edge')].map(edge => {
        const numbers = edge.querySelector('path').getAttribute('d').match(/-?[\d.]+/g).map(Number);
        const [, shiftX, shiftY, scale] = /translate\((.+),(.+)\) scale\((.+)\)/.exec(edge.querySelector('.marker').getAttribute('transform') ?? '') ?? [0, 0, 0, 1];
        return { d: edge.querySelector('path').getAttribute('d'), x: numbers.at(-2), y: numbers.at(-1), head: { x: 120 * scale + Number(shiftX), y: 100 * scale + Number(shiftY) } };
      });
      const apart = ['M0,90L113,90', 'M0,110L113,110'];
      return {
        square: read(window.themeDiagram(diagram(routes, 0))),
        round: read(window.themeDiagram(diagram(routes, 23.5))),
        apart: read(window.themeDiagram(diagram(apart, 0))).map(edge => edge.d),
        original: apart,
      };
    });
    for (const ends of [mergedEnds.square, mergedEnds.round]) {
      ends.slice(1).forEach((end, index) => assert.ok(end.y - ends[index].y >= 7));
      assert.ok(ends[0].y > 76.5 && ends.at(-1).y < 123.5);
      assert.equal(ends[2].d.match(/[LA]/g).length, 1);
      assert.equal(ends[2].y, 100);
      for (const end of ends) {
        assert.ok(Math.abs(end.head.y - end.y) < 0.05);
        assert.ok(end.head.x > end.x && end.head.x - end.x <= 7.05);
      }
    }
    assert.ok(mergedEnds.square.every(end => Math.abs(end.head.x - 120) < 0.05));
    assert.ok(mergedEnds.round[0].head.x > 125 && Math.abs(mergedEnds.round[2].head.x - 120) < 0.05);
    assert.deepEqual(mergedEnds.apart, mergedEnds.original);
    const themedPaints = await page.evaluate(() => {
      const svg = window.themeDiagram(`<svg xmlns="http://www.w3.org/2000/svg">
        <style>.box {fill:rgb(0, 0, 0)} .label {fill:#222} .edge {stroke:black} .transparent {fill:none}</style>
        <rect class="box" width="20" height="20"/><text class="label">Label</text>
        <path class="edge" stroke="#000"/><path class="arrow" fill="black"/>
        <rect class="inline" style="fill:#111;stroke:rgb(0,0,0)"/>
        <circle class="colored" fill="#ffc704"/><rect class="transparent"/>
        <rect class="clear" fill="transparent"/>
      </svg>`);
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const value = (selector, property) => getComputedStyle(holder.querySelector(selector))[property];
      const result = { box: value('.box','fill'), label: value('.label','fill'), edge: value('.edge','stroke'), arrow: value('.arrow','fill'), inline: value('.inline','fill'), colored: value('.colored','fill'), none: value('.transparent','fill'), clear: value('.clear','fill'), stable: window.themeDiagram(svg) === svg };
      holder.remove();
      return result;
    });
    assert.deepEqual(themedPaints, { box:'rgb(8, 42, 84)', label:'rgb(232, 229, 223)', edge:'rgb(59, 143, 209)', arrow:'rgb(59, 143, 209)', inline:'rgb(8, 42, 84)', colored:'rgb(255, 199, 4)', none:'none', clear:'rgba(0, 0, 0, 0)', stable:true });
    const variablePaints = await page.evaluate(() => {
      const svg = window.themeDiagram(`<svg xmlns="http://www.w3.org/2000/svg" style="--size:var(--absent-size,16px);--box:var(--absent-box,#0d3566);--ink:var(--absent-ink,var(--dark));--dark:#000" font-size="var(--size)">
        <rect class="box" fill="var(--box)" stroke="var(--ink)"/><text class="label" fill="var(--ink)">Label</text>
        <g class="mindmap-node"><path fill="#ffc704"/><text class="light" fill="#e8e5df">Light</text></g>
        <g class="mindmap-node"><path fill="#237a52"/><text class="dark" fill="#e8e5df">Dark</text></g>
      </svg>`);
      const holder = document.createElement('div');
      holder.innerHTML = svg;
      document.body.appendChild(holder);
      const value = (selector, property) => getComputedStyle(holder.querySelector(selector))[property];
      const result = { size: value('svg','fontSize'), box: value('.box','fill'), border: value('.box','stroke'), label: value('.label','fill'), light: value('.light','fill'), dark: value('.dark','fill') };
      holder.remove();
      return result;
    });
    assert.deepEqual(variablePaints, { size:'16px', box:'rgb(13, 53, 102)', border:'rgb(59, 143, 209)', label:'rgb(232, 229, 223)', light:'rgb(8, 42, 84)', dark:'rgb(232, 229, 223)' });
    const many = Array.from({ length: 30 }, () => '```mermaid\nflowchart LR\nShared-->Result\n```').join('\n\n');
    await page.evaluate(content => window.show(content, false), many);
    await page.waitForFunction(() => document.querySelectorAll('.chat-mermaid-preview img').length === 30 && !document.querySelector('.chat-mermaid-preview[aria-busy="true"]'));
    assert.equal(await page.evaluate(() => new Set([...document.querySelectorAll('.chat-mermaid-preview img')].map(image => image.src)).size), 1);
    await page.evaluate(() => window.show('Other chat', false));
    await page.waitForFunction(() => !document.querySelector('.chat-mermaid-preview'));
    await page.evaluate(content => window.show(content, false), many);
    await page.waitForFunction(() => document.querySelectorAll('.chat-mermaid-preview').length === 30);
    assert.equal(await page.evaluate(() => document.querySelectorAll('.chat-mermaid-preview[aria-busy="true"]').length), 0);




  } finally {
    await browser?.close();
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  }
});
