'use strict';
// Input, keymap, scroll-gate, hint, persistence, offscreen, and no-JS proofs
// for the 3D model viewer. Uses real Playwright input where page scrolling
// matters and synthetic WheelEvents where exact deltas matter.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const repo = path.join(__dirname, '..');
const assets = path.join(repo, 'pkg/themes/default/static');
const origin = 'http://markata.test';
const render = (markdown) => execFileSync('go', ['run', './cmd/markata-go', 'render'], {
  cwd: repo, input: markdown, encoding: 'utf8', maxBuffer: 8 * 1024 * 1024,
}).replaceAll('https://dropper.waylonwalker.com', origin);
const one = render('![Bracket](https://dropper.waylonwalker.com/file/bracket.stl)\n');
const three = render([1, 2, 3].map((n) => '![Part ' + n + '](https://dropper.waylonwalker.com/file/part' + n + '.stl)').join('\n\n') + '\n');
const spacer = '<div style="height:1400px" data-spacer></div>';

function box(x, y, z, w, d, h) {
  const v = [[x, y, z], [x + w, y, z], [x + w, y + d, z], [x, y + d, z], [x, y, z + h], [x + w, y, z + h], [x + w, y + d, z + h], [x, y + d, z + h]];
  const t = [[0, 2, 1], [0, 3, 2], [4, 5, 6], [4, 6, 7], [0, 1, 5], [0, 5, 4], [1, 2, 6], [1, 6, 5], [2, 3, 7], [2, 7, 6], [3, 0, 4], [3, 4, 7]];
  return t.map((tri) => 'facet normal 0 0 0\nouter loop\n' + tri.map((i) => 'vertex ' + v[i].join(' ')).join('\n') + '\nendloop\nendfacet').join('\n');
}
const fixture = 'solid bracket\n' + box(0, 0, 0, 45, 20, 5) + '\n' + box(0, 0, 5, 8, 20, 25) + '\nendsolid bracket\n';

async function launch() {
  return chromium.launch({headless: true, executablePath: process.env.CHROMIUM_EXECUTABLE || undefined,
    args: ['--no-sandbox', '--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader']});
}

async function openPage(browser, {markup = one, width = 1100, height = 850, theme = 'dark', contextOptions = {}, before = spacer, after = spacer} = {}) {
  const context = await browser.newContext({viewport: {width, height}, colorScheme: theme, ...contextOptions});
  const page = await context.newPage();
  const errors = [];
  const requests = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.route(origin + '/**', async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname === '/') {
      return route.fulfill({contentType: 'text/html; charset=utf-8', body: '<!doctype html><html data-theme="' + theme + '"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><link rel="stylesheet" href="/css/variables.css"><link rel="stylesheet" href="/css/main.css"><style>body{margin:16px}.post-content{width:100%;max-width:900px;margin:auto}</style></head><body><article class="post-content">' + before + markup + after + '</article><script src="/js/md-3d-model.js"></script></body></html>'});
    }
    if (url.pathname.startsWith('/file/')) {
      requests.push(route.request().method() + ' ' + url.pathname);
      return route.fulfill({contentType: 'application/octet-stream', headers: {'content-length': String(Buffer.byteLength(fixture))}, body: route.request().method() === 'HEAD' ? '' : fixture});
    }
    if (url.pathname.startsWith('/fmt/')) return route.fulfill({contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="768" height="576"><rect width="100%" height="100%" fill="#090c13"/></svg>'});
    const local = path.join(assets, url.pathname.slice(1));
    if (local.startsWith(assets + path.sep) && fs.existsSync(local) && fs.statSync(local).isFile()) return route.fulfill({path: local});
    return route.fulfill({status: 404, body: ''});
  });
  await page.goto(origin + '/');
  return {context, page, errors, requests};
}

async function openViewer(page, index = 0, how = 'click') {
  const widget = page.locator('.md-3d-model').nth(index);
  await widget.locator('.md-3d-model-trigger').scrollIntoViewIfNeeded();
  if (how === 'tap') await widget.locator('.md-3d-model-trigger').tap();
  else await widget.locator('.md-3d-model-trigger').click();
  await widget.locator('.md-3d-model-fit:enabled').waitFor({timeout: 20000});
  await page.waitForFunction((i) => !document.querySelectorAll('.md-3d-model')[i].querySelector('.md-3d-model-cover'), index);
  return widget;
}

const cubeTransform = (page) => page.locator('[data-markata-view-cube]').first().evaluate((el) => el.style.transform);
// Cube matrices are compared numerically; -0 and 5e-17 noise mean "unchanged".
const sameTransform = (a, b) => {
  const x = (a.match(/-?[\d.]+(?:e-?\d+)?/g) || []).map(Number);
  const y = (b.match(/-?[\d.]+(?:e-?\d+)?/g) || []).map(Number);
  return x.length === y.length && x.every((value, i) => Math.abs(value - y[i]) < 1e-4);
};
const renders = (widget) => widget.locator('.md-3d-model-viewer').evaluate((el) => Number(el.dataset.renderCount || 0));
const canvasCenter = async (page, index = 0) => {
  const rect = await page.locator('.md-3d-model-canvas').nth(index).boundingBox();
  return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2, rect};
};
async function drag(page, from, dx, dy, button = 'left') {
  await page.mouse.move(from.x, from.y);
  await page.mouse.down({button});
  for (let i = 1; i <= 6; i++) await page.mouse.move(from.x + dx * i / 6, from.y + dy * i / 6);
  await page.mouse.up({button});
}
// Synthetic wheel events with exact deltas for device heuristics.
const wheel = (page, events, index = 0) => page.locator('.md-3d-model-canvas canvas').nth(index).evaluate((canvas, list) => {
  const rect = canvas.getBoundingClientRect();
  for (const init of list) {
    canvas.dispatchEvent(new WheelEvent('wheel', {bubbles: true, cancelable: true, clientX: rect.x + rect.width / 2, clientY: rect.y + rect.height / 2, ...init}));
  }
}, events);

test('scroll gate: the page scrolls until the reader engages; Esc and leaving release', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser);
    const widget = await openViewer(page);
    const viewer = widget.locator('.md-3d-model-viewer');
    assert.equal(await viewer.getAttribute('data-engaged'), 'true');
    const center = await canvasCenter(page);
    await page.mouse.move(center.x, center.y);
    let scrollY = await page.evaluate(() => scrollY);
    const before = await renders(widget);
    await page.mouse.wheel(0, 240);
    await page.waitForTimeout(250);
    assert.equal(await page.evaluate(() => scrollY), scrollY, 'an engaged viewer owns the wheel');
    assert.ok(await renders(widget) > before, 'wheel zoom renders');

    await page.keyboard.press('Escape');
    assert.equal(await viewer.getAttribute('data-engaged'), 'false');
    await page.mouse.wheel(0, 240);
    await page.waitForFunction((y) => scrollY > y, scrollY);
    assert.ok(await widget.locator('.md-3d-model-chip.is-visible').count() === 1, 'released wheel shows the quiet chip');
    assert.match(await widget.locator('.md-3d-model-chip').textContent(), /Click to interact · Ctrl\+scroll to zoom/);

    // Ctrl+scroll zooms without engaging or zooming the page.
    const now = await canvasCenter(page);
    await page.mouse.move(now.x, now.y);
    scrollY = await page.evaluate(() => scrollY);
    const zoomed = await renders(widget);
    await page.keyboard.down('Control');
    await page.mouse.wheel(0, -120);
    await page.keyboard.up('Control');
    await page.waitForTimeout(200);
    assert.equal(await page.evaluate(() => scrollY), scrollY);
    assert.ok(await renders(widget) > zoomed, 'ctrl+wheel zooms a released viewer');
    assert.equal(await viewer.getAttribute('data-engaged'), 'false');

    // Clicking engages; leaving for more than a second releases again.
    await page.mouse.click(now.x, now.y);
    assert.equal(await viewer.getAttribute('data-engaged'), 'true');
    await page.mouse.move(5, 5);
    await page.waitForTimeout(1200);
    assert.equal(await viewer.getAttribute('data-engaged'), 'false', 'pointer leaving >1s releases');
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('auto layout: left drag orbits, right drag pans, middle drag orbits; wheel mouse hint shows once', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser);
    const widget = await openViewer(page);
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'auto');
    const center = await canvasCenter(page);
    let cube = await cubeTransform(page);
    await drag(page, center, 80, 30);
    assert.notEqual(await cubeTransform(page), cube, 'LMB orbits under auto');
    cube = await cubeTransform(page);
    const panRenders = await renders(widget);
    await drag(page, center, 60, 0, 'right');
    assert.ok(sameTransform(await cubeTransform(page), cube), 'RMB pans without rotating');
    assert.ok(await renders(widget) > panRenders);
    await drag(page, center, -70, 20, 'middle');
    assert.notEqual(await cubeTransform(page), cube, 'MMB orbits under auto');

    // Middle-button evidence already proves a mouse, so a fresh page tests the wheel hint.
    const fresh = await openPage(browser);
    const second = await openViewer(fresh.page);
    await wheel(fresh.page, [{deltaY: 100}, {deltaY: 100}]);
    await second.locator('.md-3d-model-hint[data-hint="wheel-mouse"]').waitFor();
    assert.match(await second.locator('.md-3d-model-hint').textContent(), /middle-drag orbits, Shift\+middle-drag pans/);
    assert.equal(await second.locator('.md-3d-model-hint').getAttribute('aria-live'), 'polite');
    await second.locator('.md-3d-model-hint-close').click();
    assert.equal(await second.locator('.md-3d-model-hint').textContent(), '');
    // Same session: reopening never repeats the tip.
    await second.locator('.md-3d-model-close').click();
    await fresh.page.reload();
    const again = await openViewer(fresh.page);
    await wheel(fresh.page, [{deltaY: 100}, {deltaY: 120}, {deltaY: 100}]);
    await fresh.page.waitForTimeout(200);
    assert.equal(await again.locator('.md-3d-model-hint').textContent(), '', 'hint shown at most once per session');
    assert.deepEqual([...errors, ...fresh.errors], []);
  } finally { await browser.close(); }
});

test('trackpad detection: fractional and horizontal deltas switch auto to trackpad gestures', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser);
    const widget = await openViewer(page);
    const viewer = widget.locator('.md-3d-model-viewer');
    assert.equal(await viewer.getAttribute('data-nav-device'), 'mouse');
    const cube = await cubeTransform(page);
    const before = await renders(widget);
    await wheel(page, [{deltaY: 3.5, deltaX: 1.25}, {deltaY: 4.75, deltaX: 0.5}, {deltaY: 2.25}]);
    assert.equal(await viewer.getAttribute('data-nav-device'), 'trackpad');
    await widget.locator('.md-3d-model-hint[data-hint="trackpad"]').waitFor();
    assert.match(await widget.locator('.md-3d-model-hint').textContent(), /two-finger scroll to pan, pinch to zoom/);
    // Two-finger scroll pans: the camera moves without rotating.
    await page.waitForTimeout(100);
    assert.ok(sameTransform(await cubeTransform(page), cube), 'two-finger scroll pans without rotating');
    assert.ok(await renders(widget) > before);
    const help = await widget.locator('[data-markata-nav-bindings]').textContent();
    assert.match(help, /Trackpad detected/);
    assert.match(help, /Two-finger scroll/);
    // Pinch arrives as ctrl+wheel and zooms.
    const pinch = await renders(widget);
    await wheel(page, [{deltaY: -2.5, ctrlKey: true}, {deltaY: -3.25, ctrlKey: true}]);
    await page.waitForTimeout(100);
    assert.ok(await renders(widget) > pinch);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('MMB layouts tip left-drag readers toward Slicer or Trackpad; choice persists and never auto-switches', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser);
    let widget = await openViewer(page);
    await widget.locator('[data-markata-nav-layout]').selectOption('solidworks');
    const center = await canvasCenter(page);
    const cube = await cubeTransform(page);
    await drag(page, center, 80, 20);
    assert.ok(sameTransform(await cubeTransform(page), cube), 'SolidWorks LMB does not orbit');
    const hint = widget.locator('.md-3d-model-hint[data-hint="lmb-orbit"]');
    await hint.waitFor();
    assert.match(await hint.textContent(), /This layout orbits with the middle button/);
    await hint.locator('[data-markata-hint-layout="slicer"]').click();
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'slicer');
    assert.equal(await page.evaluate(() => localStorage.getItem('markata:3d-nav-layout')), 'slicer');
    await drag(page, center, 80, 20);
    assert.notEqual(await cubeTransform(page), cube, 'Slicer LMB orbits');
    // An explicit layout never auto-switches on device evidence.
    await wheel(page, [{deltaY: 1.5, deltaX: 2}, {deltaY: 2.5, deltaX: 1}]);
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'slicer');
    await page.reload();
    widget = await openViewer(page);
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'slicer', 'layout persists across loads');
    const rows = await widget.locator('[data-markata-nav-bindings]').textContent();
    assert.match(rows, /RMB\s*Pan/);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('author default from frontmatter/config seeds the layout until the reader chooses', async () => {
  const browser = await launch();
  try {
    const authored = one.replace('data-model-navigation="auto"', 'data-model-navigation="onshape"');
    assert.notEqual(authored, one);
    const {page, errors} = await openPage(browser, {markup: authored});
    let widget = await openViewer(page);
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'onshape');
    const center = await canvasCenter(page);
    const cube = await cubeTransform(page);
    await drag(page, center, 80, 20, 'right');
    assert.notEqual(await cubeTransform(page), cube, 'Onshape RMB orbits');
    await widget.locator('[data-markata-nav-layout]').selectOption('trackpad');
    await page.reload();
    widget = await openViewer(page);
    assert.equal(await widget.locator('[data-markata-nav-layout]').inputValue(), 'trackpad', 'reader choice beats the author default');
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('keyboard: arrows rotate, Shift+arrows pan, +/- zoom, 0-6 views, F fits, ? help, Esc releases', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser);
    const widget = await openViewer(page);
    await widget.locator('.md-3d-model-canvas').focus();
    const press = async (key) => { await page.keyboard.press(key); await page.waitForTimeout(380); };
    const home = await cubeTransform(page);
    let cube = home;
    await press('ArrowRight');
    assert.notEqual(await cubeTransform(page), cube, 'arrow rotates');
    cube = await cubeTransform(page);
    let count = await renders(widget);
    await press('Shift+ArrowLeft');
    assert.ok(sameTransform(await cubeTransform(page), cube), 'shift+arrow pans');
    assert.ok(await renders(widget) > count);
    count = await renders(widget);
    await press('+');
    await press('-');
    assert.ok(await renders(widget) > count, 'plus and minus zoom');
    for (const [key, view] of [['1', 'front'], ['4', 'back'], ['5', 'left'], ['6', 'bottom'], ['2', 'top'], ['3', 'right']]) {
      await press(key);
      assert.equal(await widget.locator('[data-markata-camera-view="' + view + '"]').getAttribute('aria-pressed'), 'true', key + ' snaps to ' + view);
    }
    await press('0');
    assert.ok(sameTransform(await cubeTransform(page), home), '0 returns to the home (iso) view');
    await press('f');
    await press('?');
    assert.equal(await widget.locator('.md-3d-model-help').getAttribute('open'), '');
    assert.match(await widget.locator('[data-markata-nav-bindings]').textContent(), /Auto/);
    await press('Escape');
    assert.equal(await widget.locator('.md-3d-model-viewer').getAttribute('data-engaged'), 'false');
    // Released: arrows belong to the page again.
    cube = await cubeTransform(page);
    await press('ArrowRight');
    assert.ok(sameTransform(await cubeTransform(page), cube), 'released arrows do not rotate');
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('render on demand, pause offscreen, cap live viewers, release WebGL on close', async () => {
  const browser = await launch();
  try {
    const {page, errors, requests} = await openPage(browser, {markup: three, before: '', after: spacer + spacer});
    assert.deepEqual(requests, [], 'no model bytes before a click');
    const first = await openViewer(page, 0);
    await page.waitForTimeout(300);
    const idle = await renders(first);
    await page.waitForTimeout(700);
    assert.equal(await renders(first), idle, 'an idle viewer renders nothing');

    await first.locator('.md-3d-model-canvas').focus();
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await page.waitForFunction(() => document.querySelector('.md-3d-model-viewer').dataset.paused === 'true');
    const paused = await renders(first);
    await page.keyboard.press('1');
    await page.waitForTimeout(500);
    assert.equal(await renders(first), paused, 'offscreen viewers do not render');
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.waitForFunction((n) => Number(document.querySelector('.md-3d-model-viewer').dataset.renderCount) > n, paused);

    await openViewer(page, 1);
    await openViewer(page, 2);
    assert.equal(await page.locator('.md-3d-model-canvas canvas').count(), 2, 'at most two live WebGL viewers');
    assert.equal(await page.locator('.md-3d-model-trigger').first().isVisible(), true, 'the oldest viewer returns to its poster');
    assert.equal(await page.locator('.md-3d-model').first().locator('.md-3d-model-viewer').isHidden(), true);
    const lost = await page.locator('.md-3d-model').nth(1).locator('canvas').evaluate((canvas) => {
      const gl = canvas.getContext('webgl2') || canvas.getContext('webgl');
      return new Promise((resolve) => {
        canvas.addEventListener('webglcontextlost', () => resolve(true), {once: true});
        canvas.closest('.md-3d-model').querySelector('.md-3d-model-close').click();
        setTimeout(() => resolve(gl ? gl.isContextLost() : false), 500);
      });
    });
    assert.equal(lost, true, 'closing releases the WebGL context');
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('touch: a tap opens without capturing swipes; tapping the canvas engages one-finger orbit', async () => {
  const browser = await launch();
  try {
    const {page, errors} = await openPage(browser, {width: 390, height: 844, contextOptions: {hasTouch: true, isMobile: true}});
    const widget = await openViewer(page, 0, 'tap');
    const viewer = widget.locator('.md-3d-model-viewer');
    assert.equal(await viewer.getAttribute('data-engaged'), 'false', 'a touch open does not capture the page');
    const canvas = widget.locator('.md-3d-model-canvas canvas');
    assert.equal(await canvas.evaluate((el) => getComputedStyle(el).touchAction), 'pan-y');
    assert.equal(await viewer.getAttribute('data-nav-device'), 'touch');
    const client = await page.context().newCDPSession(page);
    const center = await canvasCenter(page);
    const scrollY = await page.evaluate(() => scrollY);
    const swipe = async (x, y, dx, dy) => {
      await client.send('Input.dispatchTouchEvent', {type: 'touchStart', touchPoints: [{x, y}]});
      for (let i = 1; i <= 8; i++) await client.send('Input.dispatchTouchEvent', {type: 'touchMove', touchPoints: [{x: x + dx * i / 8, y: y + dy * i / 8}]});
      await client.send('Input.dispatchTouchEvent', {type: 'touchEnd', touchPoints: []});
    };
    // A CDP swipe ends in a fling that keeps scrolling for ~30 frames after
    // touchEnd. Wait for scrollend so later scroll comparisons start at rest.
    await page.evaluate(() => { window.__scrollEnded = new Promise((resolve) => addEventListener('scrollend', resolve, {once: true})); });
    await swipe(center.x, center.y + 60, 0, -180);
    await page.evaluate(() => window.__scrollEnded);
    assert.ok(await page.evaluate(() => scrollY) > scrollY + 50, 'a swipe over a released viewer scrolls the page');
    assert.equal(await viewer.getAttribute('data-engaged'), 'false', 'a swipe scrolls and does not engage');
    // The fling can carry the canvas centre off screen; bring it back instantly.
    await canvas.scrollIntoViewIfNeeded();
    const after = await canvasCenter(page);
    await page.touchscreen.tap(after.x, after.y);
    await page.waitForFunction(() => document.querySelector('.md-3d-model-viewer').dataset.engaged === 'true');
    assert.equal(await canvas.evaluate((el) => getComputedStyle(el).touchAction), 'none');
    const cube = await cubeTransform(page);
    const settled = await page.evaluate(() => scrollY);
    await swipe(after.x - 60, after.y, 120, 0);
    await page.waitForFunction((before) => document.querySelector('[data-markata-view-cube]').style.transform !== before, cube);
    // Let one more frame land so any page scroll from the gesture would show.
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.equal(await page.evaluate(() => scrollY), settled, 'an engaged viewer keeps the gesture');
    const rows = await widget.locator('[data-markata-nav-bindings]').textContent();
    assert.match(rows, /1 finger\s*Orbit/);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('poster badge, size, theme tokens, and no-JS fallback link', async () => {
  const browser = await launch();
  try {
    const {page, errors, requests} = await openPage(browser);
    const widget = page.locator('.md-3d-model');
    assert.match(await widget.locator('.md-3d-model-badge').textContent(), /3D · STL/);
    await widget.locator('.md-3d-model-trigger').hover();
    await page.waitForFunction(() => document.querySelector('[data-markata-model-size]').textContent !== '');
    assert.match(await widget.locator('[data-markata-model-size]').textContent(), /^\d+ KB$/);
    assert.deepEqual(requests, ['HEAD /file/bracket.stl'], 'hover asks only for the size');
    await openViewer(page);
    assert.equal(requests[1], 'GET /file/bracket.stl');
    assert.match(await widget.locator('.md-3d-model-download').getAttribute('aria-label'), /Download STL model \(\d+ KB\)/);
    // Theme tokens are re-read when the root style or theme changes.
    const sample = async () => {
      const shot = await page.locator('.md-3d-model-canvas canvas').screenshot();
      return page.evaluate(async (b64) => {
        const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode();
        const copy = document.createElement('canvas'); copy.width = img.width; copy.height = img.height;
        const g = copy.getContext('2d'); g.drawImage(img, 0, 0);
        let red = 0;
        const d = g.getImageData(0, 0, copy.width, copy.height).data;
        for (let i = 0; i < d.length; i += 16) if (d[i] > 150 && d[i + 1] < 120 && d[i + 2] < 120) red++;
        return red;
      }, shot.toString('base64'));
    };
    assert.equal(await sample(), 0, 'default material is not red');
    await page.evaluate(() => document.documentElement.style.setProperty('--md-model-color', '#e4572e'));
    await page.waitForTimeout(200);
    assert.ok(await sample() > 50, 'model colour token applies without reload');
    assert.deepEqual(errors, []);

    const noJS = await browser.newContext({javaScriptEnabled: false});
    const plain = await noJS.newPage();
    await plain.route(origin + '/**', (route) => route.fulfill({contentType: 'text/html; charset=utf-8', body: '<!doctype html><meta charset="utf-8"><article class="post-content">' + one + '</article>'}));
    await plain.goto(origin + '/');
    const link = plain.getByRole('link', {name: 'Open original 3D model'});
    assert.equal(await link.getAttribute('href'), origin + '/file/bracket.stl');
    assert.equal(await link.isVisible(), true);
  } finally { await browser.close(); }
});
