// Browser contract for md-scrolly and md-section {.sticky}
// (spec/spec/SCROLLYTELLING.md): step activation on scroll at wide and phone
// widths, the md:step event, stage mirroring, no-JS, reduced motion, print,
// and default-token contrast in light and dark.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const read = file => fs.readFileSync(path.join(__dirname, '../pkg/themes/default/static', file), 'utf8');
const css = ['css/variables.css', 'css/main.css', 'css/components.css', 'css/md-scrolly.css'].map(read).join('\n');
const js = read('js/md-scrolly.js');

const filler = height => `<div class="filler" style="height:${height}"><p>Filler.</p></div>`;
const markup = `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<style>${css}</style></head><body><main><article class="post-content">
<h1>Story</h1>${filler('70vh')}
<section id="s1" class="md-scrolly">
<div class="md-stage" data-kind="chart"><p class="stage-copy">Stage</p></div>
<div class="md-step" data-highlight="Q1"><p><strong>Q1 2027.</strong> 1.4 failures. <a href="#next">More</a></p></div>
<div class="md-step" data-highlight="Q2" data-kind="override"><p><strong>Q2.</strong> 1.2 failures.</p></div>
<div class="md-step" data-highlight="Q3" data-value="1.0"><p><strong>Q3.</strong> The ceiling drops to 1.0.</p></div>
<div class="md-step"><p><strong>Q4.</strong> No data on this step.</p></div>
</section>
${filler('40vh')}
<section id="chapter" class="md-section sticky"><div class="md-section-head"><h2 id="t"><span class="md-section-kicker">01</span>
Sticky title</h2><p>Lede.</p></div><div class="md-section-body">${filler('160vh')}</div></section>
<section id="s2" class="md-scrolly"><div class="md-step" data-n="1"><p>A</p></div><div class="md-step" data-n="2"><p>B</p></div></section>
<p id="next">End.</p>
</article></main></body></html>`;

const launch = () => chromium.launch({headless: true, executablePath: process.env.CHROMIUM_EXECUTABLE || undefined, args: ['--no-sandbox']});
const frames = page => page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));

async function open(browser, options = {}) {
  const page = await browser.newPage({viewport: options.viewport || {width: 1280, height: 800}, reducedMotion: options.reducedMotion, colorScheme: options.colorScheme});
  await page.setContent(markup);
  // Count page-level listeners and record every md:step before the runtime loads.
  await page.evaluate(() => {
    window.scrollListeners = 0;
    const add = window.addEventListener;
    window.addEventListener = function (type, ...rest) {
      if (type === 'scroll') window.scrollListeners++;
      return add.call(this, type, ...rest);
    };
    window.events = [];
    document.addEventListener('md:step', e => window.events.push({
      id: e.target.id, index: e.detail.index, data: e.detail.data,
      stepOk: e.detail.step === e.target.querySelectorAll(':scope > .md-step')[e.detail.index],
    }));
  });
  if (options.script !== false) {
    await page.addScriptTag({content: js});
    await frames(page);
  }
  return page;
}

// The reading line from spec/spec/SCROLLYTELLING.md: 45% down the viewport on
// wide screens; on phones 35% into the free space below the stage's current
// bottom edge. Runs in the page.
const lineSource = `window.mdLine = id => {
  const stage = document.querySelector('#' + id + ' > .md-stage');
  const H = innerHeight;
  const under = stage ? stage.getBoundingClientRect().bottom : 0;
  return innerWidth <= 820 && under > 0 && under < H ? under + (H - under) * 0.35 : H * 0.45;
};`;

// Scroll so a step's top sits just above the reading line. The phone line
// moves while the stage sticks, so settle it twice.
async function scrollStepToLine(page, id, index) {
  await page.evaluate(lineSource);
  for (let pass = 0; pass < 2; pass++) {
    await page.evaluate(([id, index]) => {
      const step = document.getElementById(id).querySelectorAll(':scope > .md-step')[index];
      window.scrollBy(0, step.getBoundingClientRect().top - (window.mdLine(id) - 4));
    }, [id, index]);
    await frames(page);
  }
}

const state = (page, id) => page.evaluate(id => {
  const el = document.getElementById(id);
  const steps = [...el.querySelectorAll(':scope > .md-step')];
  const stage = el.querySelector(':scope > .md-stage');
  return {
    active: el.dataset.mdActive,
    activeSteps: steps.map((s, i) => (s.classList.contains('is-active') ? i : -1)).filter(i => i >= 0),
    current: steps.map((s, i) => (s.getAttribute('aria-current') === 'step' ? i : -1)).filter(i => i >= 0),
    stage: stage ? Object.assign({}, stage.dataset) : null,
  };
}, id);

test('wide: first step on load, steps follow scroll, md:step detail and stage mirroring', async () => {
  const browser = await launch();
  try {
    const page = await open(browser);
    assert.equal(await page.evaluate(() => window.scrollListeners), 1, 'one page-level scroll handler for every scrolly');
    let s = await state(page, 's1');
    assert.equal(s.active, '0');
    assert.deepEqual(s.activeSteps, [0]);
    assert.deepEqual(s.current, [0]);
    assert.deepEqual(s.stage, {kind: 'chart', highlight: 'Q1', mdActive: '0'});
    assert.deepEqual(await page.evaluate(() => window.events.filter(e => e.id === 's1')), [{id: 's1', index: 0, data: {highlight: 'Q1'}, stepOk: true}]);

    // Layout: sticky stage in the first column, steps in the second.
    const layout = await page.evaluate(() => {
      const stage = document.querySelector('#s1 > .md-stage').getBoundingClientRect();
      const step = document.querySelector('#s1 > .md-step').getBoundingClientRect();
      return {sticky: getComputedStyle(document.querySelector('#s1 > .md-stage')).position, stageRight: stage.right, stepLeft: step.left};
    });
    assert.equal(layout.sticky, 'sticky');
    assert.ok(layout.stageRight <= layout.stepLeft, 'stage sits beside the steps');

    await scrollStepToLine(page, 's1', 1);
    s = await state(page, 's1');
    assert.deepEqual([s.active, s.activeSteps, s.current], ['1', [1], [1]]);
    assert.deepEqual(s.stage, {kind: 'override', highlight: 'Q2', mdActive: '1'});
    const stageTop = await page.evaluate(() => document.querySelector('#s1 > .md-stage').getBoundingClientRect().top);
    assert.ok(Math.abs(stageTop - 16) <= 2, `stage stuck at --md-stage-top, got ${stageTop}`);

    await scrollStepToLine(page, 's1', 2);
    s = await state(page, 's1');
    assert.deepEqual(s.stage, {kind: 'chart', highlight: 'Q3', value: '1.0', mdActive: '2'}, 'authored stage data is restored');
    // Scrolling within the same step must not fire again.
    await page.evaluate(() => window.scrollBy(0, 3));
    await frames(page);
    await scrollStepToLine(page, 's1', 3);
    s = await state(page, 's1');
    assert.deepEqual(s.stage, {kind: 'chart', mdActive: '3'}, 'a step without data clears copied data');
    assert.deepEqual(await page.evaluate(() => window.events.filter(e => e.id === 's1').map(e => [e.index, e.data, e.stepOk])), [
      [0, {highlight: 'Q1'}, true],
      [1, {highlight: 'Q2', kind: 'override'}, true],
      [2, {highlight: 'Q3', value: '1.0'}, true],
      [3, {}, true],
    ]);

    // Loading the runtime again rescans without duplicating handlers or events.
    await page.addScriptTag({content: js});
    await frames(page);
    assert.equal(await page.evaluate(() => window.scrollListeners), 1);
    assert.equal(await page.evaluate(() => window.events.filter(e => e.id === 's1').length), 4);

    // Bottom of the page: the last step of the final scrolly is active.
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await frames(page);
    s = await state(page, 's2');
    assert.deepEqual([s.active, s.activeSteps, s.current, s.stage], ['1', [1], [1], null]);
    // Focus is never moved or trapped.
    assert.equal(await page.evaluate(() => document.activeElement === document.body), true);
    assert.equal(await page.locator('.md-scrolly [tabindex]').count(), 0);
  } finally {
    await browser.close();
  }
});

test('phone 390px: stage sticks on top at 45vh and the line below it picks the step', async () => {
  const browser = await launch();
  try {
    const page = await open(browser, {viewport: {width: 390, height: 844}});
    await scrollStepToLine(page, 's1', 2);
    const s = await state(page, 's1');
    assert.deepEqual([s.active, s.activeSteps], ['2', [2]]);
    const box = await page.evaluate(() => {
      const stage = document.querySelector('#s1 > .md-stage');
      const r = stage.getBoundingClientRect();
      const step = document.querySelector('#s1 > .md-step.is-active').getBoundingClientRect();
      return {top: r.top, height: r.height, left: r.left, stepLeft: step.left, stepTop: step.top, bg: getComputedStyle(stage).backgroundColor, scroll: document.documentElement.scrollWidth};
    });
    assert.ok(Math.abs(box.height - 844 * 0.45) <= 2, `stage height ${box.height}`);
    assert.ok(Math.abs(box.top) <= 1, `stage stuck flush at --md-sticky-top, got ${box.top}`);
    assert.ok(box.stepTop > box.top + box.height, 'active step is in the free space below the stage');
    assert.equal(box.left, box.stepLeft, 'one column');
    assert.match(box.bg, /^rgb\(/, 'opaque stage background');
    assert.ok(box.scroll <= 390, 'no horizontal overflow');
    await scrollStepToLine(page, 's1', 1);
    assert.equal((await state(page, 's1')).active, '1');
  } finally {
    await browser.close();
  }
});

// A step must activate when its top reaches the documented line, so the step
// the reader is reading is the active one (not one hidden under the stage or
// one still below the viewport).
for (const [width, height] of [[390, 844], [1440, 900]]) {
  test(`activation position at ${width}x${height}: the step activates at the reading line`, async t => {
    const browser = await launch();
    try {
      const page = await open(browser, {viewport: {width, height}, reducedMotion: 'reduce'});
      await page.evaluate(lineSource);
      const switches = await page.evaluate(async () => {
        const el = document.getElementById('s1');
        const steps = [...el.querySelectorAll(':scope > .md-step')];
        const stage = el.querySelector(':scope > .md-stage');
        const tick = () => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
        const start = el.getBoundingClientRect().top + scrollY - 200;
        const end = el.getBoundingClientRect().bottom + scrollY;
        const out = [];
        let last = Number(el.dataset.mdActive);
        for (let y = start; y < end; y += 10) {
          scrollTo(0, y);
          await tick();
          const index = Number(el.dataset.mdActive);
          if (index !== last) {
            const r = steps[index].getBoundingClientRect();
            out.push({from: last, index, top: Math.round(r.top), bottom: Math.round(r.bottom), line: Math.round(window.mdLine('s1')), stageBottom: Math.round(stage.getBoundingClientRect().bottom)});
            last = index;
          }
        }
        return out;
      });
      t.diagnostic(JSON.stringify(switches));
      assert.deepEqual(switches.map(s => [s.from, s.index]), [[0, 1], [1, 2], [2, 3]], 'steps activate one by one in order');
      for (const s of switches) {
        assert.ok(s.top <= s.line + 1, `step ${s.index} top ${s.top} must be at or above the line ${s.line}`);
        assert.ok(s.top >= s.line - 12, `step ${s.index} activated late: top ${s.top}, line ${s.line}`);
        assert.ok(s.top < height && s.bottom > 0, `step ${s.index} is in the viewport`);
        if (width <= 820) assert.ok(s.top >= s.stageBottom, `step ${s.index} is below the stage (${s.top} vs ${s.stageBottom})`);
        const share = width <= 820 ? (s.line - s.stageBottom) / (height - s.stageBottom) : s.line / height;
        assert.ok(Math.abs(share - (width <= 820 ? 0.35 : 0.45)) < 0.01, `line rule ${share}`);
      }
      // First step on load and last step at the bottom still hold.
      await page.evaluate(() => scrollTo(0, 0));
      await frames(page);
      assert.equal((await state(page, 's1')).active, '0');
      await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
      await frames(page);
      assert.equal((await state(page, 's2')).active, '1');
    } finally {
      await browser.close();
    }
  });
}

// A compact horizontal bar chart (130px cap, 3:1 ratio in articles) fills the stage.
for (const [width, height] of [[1440, 900], [390, 844]]) {
  test(`compact bar chart fills the stage at ${width}x${height}`, async () => {
    const browser = await launch();
    try {
      const page = await browser.newPage({viewport: {width, height}});
      await page.setContent(`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}</style></head><body><main><article class="post-content">
<section id="c" class="md-scrolly"><div class="md-stage"><figure class="chartjs-figure chartjs-figure-compact"><figcaption><strong class="chartjs-figure-title">Failed runs by cause</strong></figcaption>
<div class="chartjs-container"><div class="chartjs-canvas"><canvas id="bars" role="img" aria-label="Failed runs by cause"></canvas></div></div></figure></div>
<div class="md-step"><p>One.</p></div><div class="md-step"><p>Two.</p></div></section></article></main></body></html>`);
      await page.addScriptTag({content: read('assets/vendor/chartjs/chart.min.js')});
      // Site order: the runtime first, charts at DOMContentLoaded, then load.
      await page.addScriptTag({content: js});
      await page.evaluate(() => {
        new Chart(document.getElementById('bars'), {type: 'bar', data: {labels: ['Network', 'Disk', 'Timeout'], datasets: [{label: 'Runs', data: [30, 20, 10]}]}, options: {indexAxis: 'y', aspectRatio: 3, animation: false}});
        window.dispatchEvent(new Event('load'));
      });
      await frames(page);
      const box = await page.evaluate(() => ({
        canvas: document.getElementById('bars').getBoundingClientRect().height,
        stage: document.querySelector('#c > .md-stage').getBoundingClientRect().height,
        cap: getComputedStyle(document.getElementById('bars')).maxHeight,
      }));
      assert.equal(box.cap, 'none');
      assert.ok(box.canvas > 180, `compact chart height ${box.canvas} must exceed the 130px article cap`);
      assert.ok(box.canvas >= box.stage * (width <= 820 ? 0.45 : 0.4), `chart fills the stage: ${box.canvas} of ${box.stage}`);
      assert.ok(box.canvas <= box.stage, 'chart stays inside the stage');
    } finally {
      await browser.close();
    }
  });
}

test('no JavaScript: one stacked column, every step visible, nothing dimmed', async () => {
  const browser = await launch();
  try {
    const page = await browser.newPage({javaScriptEnabled: false, viewport: {width: 1280, height: 800}});
    await page.setContent(markup);
    assert.equal(await page.locator('#s1 > .md-step:visible').count(), 4);
    const info = await page.evaluate(() => {
      const stage = document.querySelector('#s1 > .md-stage');
      const steps = [...document.querySelectorAll('#s1 > .md-step')];
      return {
        active: document.querySelector('[data-md-active], .is-active, [aria-current]') !== null,
        stagePosition: getComputedStyle(stage).position,
        stageAbove: stage.getBoundingClientRect().bottom <= steps[0].getBoundingClientRect().top,
        lefts: [...new Set(steps.map(s => Math.round(s.getBoundingClientRect().left)))].length,
        colors: [...new Set(steps.map(s => getComputedStyle(s).color))].length,
        text: getComputedStyle(document.querySelector('.post-content')).color,
        step: getComputedStyle(steps[1]).color,
      };
    });
    assert.equal(info.active, false);
    assert.equal(info.stagePosition, 'static');
    assert.equal(info.stageAbove, true);
    assert.equal(info.lefts, 1);
    assert.equal(info.colors, 1);
  } finally {
    await browser.close();
  }
});

test('reduced motion switches instantly; motion-safe pages tween only colours', async () => {
  const browser = await launch();
  try {
    for (const [reducedMotion, want] of [['reduce', '0s'], ['no-preference', '0.25s']]) {
      const page = await open(browser, {reducedMotion});
      const duration = await page.evaluate(() => getComputedStyle(document.querySelector('#s1 > .md-step')).transitionDuration.split(',')[0].trim());
      assert.equal(duration, want, reducedMotion);
      await scrollStepToLine(page, 's1', 1);
      assert.equal((await state(page, 's1')).active, '1', `${reducedMotion} still activates steps`);
      await page.close();
    }
  } finally {
    await browser.close();
  }
});

test('print shows every step at natural height with the stage once at the top', async () => {
  const browser = await launch();
  try {
    const page = await open(browser);
    await scrollStepToLine(page, 's1', 2);
    await page.emulateMedia({media: 'print'});
    const info = await page.evaluate(() => {
      const el = document.getElementById('s1');
      const stage = el.querySelector(':scope > .md-stage');
      const steps = [...el.querySelectorAll(':scope > .md-step')];
      return {
        stages: el.querySelectorAll('.md-stage').length,
        position: getComputedStyle(stage).position,
        stageFirst: stage.getBoundingClientRect().bottom <= steps[0].getBoundingClientRect().top,
        visible: steps.filter(s => s.getBoundingClientRect().height > 0 && getComputedStyle(s).visibility !== 'hidden').length,
        colors: [...new Set(steps.map(s => getComputedStyle(s).color))].length,
        gaps: steps.slice(1).map((s, i) => s.getBoundingClientRect().top - steps[i].getBoundingClientRect().bottom),
        head: getComputedStyle(document.querySelector('#chapter h2')).position,
      };
    });
    assert.equal(info.stages, 1);
    assert.equal(info.position, 'static');
    assert.equal(info.stageFirst, true);
    assert.equal(info.visible, 4);
    assert.equal(info.colors, 1, 'no dimmed steps in print');
    assert.ok(info.gaps.every(g => g < 40), `steps print at natural spacing: ${info.gaps}`);
    assert.equal(info.head, 'static');
  } finally {
    await browser.close();
  }
});

test('sticky section head sticks inside its own section with an opaque band', async () => {
  const browser = await launch();
  try {
    const page = await open(browser);
    const at = await page.evaluate(() => {
      const section = document.getElementById('chapter');
      window.scrollTo(0, section.getBoundingClientRect().top + scrollY + 400);
      const h2 = section.querySelector('h2');
      return {top: h2.getBoundingClientRect().top, bg: getComputedStyle(h2).backgroundColor, kicker: getComputedStyle(h2.querySelector('.md-section-kicker')).display};
    });
    assert.ok(Math.abs(at.top) <= 1, `head sticks at --md-sticky-top, got ${at.top}`);
    assert.match(at.bg, /^rgb\(/);
    assert.equal(at.kicker, 'inline');
    const after = await page.evaluate(() => {
      window.scrollTo(0, document.documentElement.scrollHeight);
      const section = document.getElementById('chapter').getBoundingClientRect();
      return {h2: document.querySelector('#chapter h2').getBoundingClientRect().bottom, section: section.bottom};
    });
    assert.ok(after.h2 <= after.section + 1, 'head stops at the end of its section');
  } finally {
    await browser.close();
  }
});

test('default tokens pass contrast in light and dark', async () => {
  const browser = await launch();
  try {
    for (const colorScheme of ['light', 'dark']) {
      const page = await open(browser, {colorScheme, reducedMotion: 'reduce'});
      await scrollStepToLine(page, 's1', 1);
      const ratios = await page.evaluate(() => {
        const rgb = value => value.match(/[\d.]+/g).slice(0, 3).map(Number);
        const lum = c => {
          const [r, g, b] = rgb(c).map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; });
          return 0.2126 * r + 0.7152 * g + 0.0722 * b;
        };
        const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
        const steps = document.querySelectorAll('#s1 > .md-step');
        const active = getComputedStyle(steps[1]);
        const idle = getComputedStyle(steps[0]);
        const head = getComputedStyle(document.querySelector('#chapter h2'));
        return {
          idle: ratio(idle.color, idle.backgroundColor),
          active: ratio(active.color, active.backgroundColor),
          border: ratio(active.borderLeftColor, active.backgroundColor),
          sticky: ratio(head.color, head.backgroundColor),
        };
      });
      assert.ok(ratios.idle >= 4.5, `${colorScheme} inactive step text ${ratios.idle}`);
      assert.ok(ratios.active >= 4.5, `${colorScheme} active step text ${ratios.active}`);
      assert.ok(ratios.border >= 3, `${colorScheme} active border ${ratios.border}`);
      assert.ok(ratios.sticky >= 4.5, `${colorScheme} sticky band text ${ratios.sticky}`);
      await page.close();
    }
  } finally {
    await browser.close();
  }
});

// Review fixes (#2427): each case below failed before its fix.
const page2 = body => `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<style>${css}</style></head><body><main><article class="post-content">${body}</article></main></body></html>`;

async function openBody(browser, body, viewport = {width: 1280, height: 800}) {
  const page = await browser.newPage({viewport, reducedMotion: 'reduce'});
  await page.setContent(page2(body));
  await page.addScriptTag({content: js});
  await frames(page);
  return page;
}

test('a stage taller than the viewport scrolls from its first child', async () => {
  const browser = await launch();
  try {
    const rows = Array.from({length: 40}, (_, i) => `<p>Row ${i}</p>`).join('');
    const page = await openBody(browser, `${filler('50vh')}<section id="tall" class="md-scrolly"><div class="md-stage"><p id="first">First</p>${rows}</div><div class="md-step"><p>A</p></div><div class="md-step"><p>B</p></div></section>${filler('150vh')}`);
    await page.evaluate(() => document.getElementById('tall').scrollIntoView());
    await frames(page);
    const box = await page.evaluate(() => {
      const stage = document.querySelector('#tall > .md-stage');
      stage.scrollTop = 0;
      return {overflow: stage.scrollHeight > stage.clientHeight, first: document.getElementById('first').getBoundingClientRect().top, stage: stage.getBoundingClientRect().top};
    });
    assert.ok(box.overflow, 'the stage content overflows its box');
    assert.ok(box.first >= box.stage - 1, `first child reachable at scrollTop=0: ${box.first} vs stage top ${box.stage}`);
  } finally {
    await browser.close();
  }
});

test('a short stage stays vertically centred on wide screens', async () => {
  const browser = await launch();
  try {
    const page = await openBody(browser, `${filler('20vh')}<section id="short" class="md-scrolly"><div class="md-stage"><p id="only">42</p></div><div class="md-step"><p>A</p></div><div class="md-step"><p>B</p></div></section>${filler('150vh')}`);
    const gap = await page.evaluate(() => {
      const stage = document.querySelector('#short > .md-stage').getBoundingClientRect();
      const p = document.getElementById('only').getBoundingClientRect();
      return {above: p.top - stage.top, below: stage.bottom - p.bottom};
    });
    assert.ok(Math.abs(gap.above - gap.below) <= 2, `centred: ${JSON.stringify(gap)}`);
  } finally {
    await browser.close();
  }
});

test('a scrolly without a stage uses the full width on wide screens', async () => {
  const browser = await launch();
  try {
    const page = await openBody(browser, `${filler('40vh')}<section id="ns" class="md-scrolly"><div class="md-step"><p>A</p></div><div class="md-step"><p>B</p></div></section>
<section id="after" class="md-scrolly"><div class="md-step"><p>C</p></div><div class="md-stage"><p>Stage last</p></div><div class="md-step"><p>D</p></div></section>${filler('150vh')}`);
    const box = await page.evaluate(() => {
      const r = el => el.getBoundingClientRect();
      const ns = r(document.getElementById('ns'));
      const steps = [...document.querySelectorAll('#ns > .md-step')].map(r);
      const late = document.getElementById('after');
      const stage = r(late.querySelector(':scope > .md-stage'));
      const lateSteps = [...late.querySelectorAll(':scope > .md-step')].map(r);
      return {ns, steps, stage, lateSteps, active: document.getElementById('ns').dataset.mdActive};
    });
    assert.equal(box.active, '0', 'stage-less scrolly is live');
    for (const s of box.steps) {
      assert.ok(Math.abs(s.left - box.ns.left) <= 1 && Math.abs(s.width - box.ns.width) <= 1, `step fills the scrolly: ${s.left}/${s.width} vs ${box.ns.left}/${box.ns.width}`);
    }
    // A stage written after a step still gets its own column (browsers with :has).
    for (const s of box.lateSteps) assert.ok(s.left >= box.stage.right, 'steps sit beside a late stage');
  } finally {
    await browser.close();
  }
});

test('the stage stays stuck for more than 99 steps', async () => {
  const browser = await launch();
  try {
    const steps = Array.from({length: 120}, (_, i) => `<div class="md-step"><p>Step ${i}</p></div>`).join('');
    const page = await openBody(browser, `<section id="many" class="md-scrolly"><div class="md-stage"><p>Stage</p></div>${steps}</section>${filler('50vh')}`);
    await page.evaluate(() => document.querySelectorAll('#many > .md-step')[110].scrollIntoView({block: 'center'}));
    await frames(page);
    const box = await page.evaluate(() => {
      const stage = document.querySelector('#many > .md-stage');
      return {top: stage.getBoundingClientRect().top, rows: getComputedStyle(stage).gridRowEnd};
    });
    assert.equal(box.rows, 'span 120', 'the stage spans one grid row per step');
    assert.ok(Math.abs(box.top - 16) <= 2, `stage still stuck at step 110, top ${box.top}`);
  } finally {
    await browser.close();
  }
});

for (const viewport of [{width: 1280, height: 800}, {width: 390, height: 844}]) {
  test(`keyboard focus activates the step that holds focus at ${viewport.width}x${viewport.height}`, async () => {
    const browser = await launch();
    try {
      const steps = [0, 1, 2, 3].map(i => `<div class="md-step"><p>Step ${i} <a id="l${i}" href="#x">link ${i}</a></p></div>`).join('');
      const page = await openBody(browser, `<p><a id="top" href="#x">top</a></p>${filler('60vh')}<section id="kb" class="md-scrolly"><div class="md-stage"><p>Stage</p></div>${steps}</section>${filler('30vh')}<p><a id="after" href="#x">after</a></p>${filler('150vh')}`, viewport);
      await page.focus('#top');
      for (const i of [0, 1, 2, 3]) {
        await page.keyboard.press('Tab');
        await frames(page);
        const got = await page.evaluate(() => ({focus: document.activeElement.id, active: document.getElementById('kb').dataset.mdActive}));
        assert.deepEqual(got, {focus: `l${i}`, active: String(i)}, 'forward tab');
      }
      await page.focus('#after');
      for (const i of [3, 2, 1, 0]) {
        await page.keyboard.press('Shift+Tab');
        await frames(page);
        const got = await page.evaluate(() => ({focus: document.activeElement.id, active: document.getElementById('kb').dataset.mdActive}));
        assert.deepEqual(got, {focus: `l${i}`, active: String(i)}, 'backward tab');
      }
      // After focus leaves, scrolling picks steps by the line rule again.
      await page.evaluate(() => document.activeElement.blur());
      await scrollStepToLine(page, 'kb', 2);
      assert.equal(await page.evaluate(() => document.getElementById('kb').dataset.mdActive), '2');
    } finally {
      await browser.close();
    }
  });
}

test('a scrolly removed from the page fires no more events', async () => {
  const browser = await launch();
  try {
    const page = await open(browser);
    const fired = await page.evaluate(async () => {
      const el = document.getElementById('s1');
      const seen = [];
      el.addEventListener('md:step', e => seen.push(e.detail.index));
      el.remove();
      scrollTo(0, document.documentElement.scrollHeight);
      await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
      dispatchEvent(new Event('resize'));
      await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
      return seen;
    });
    assert.deepEqual(fired, []);
    assert.equal((await state(page, 's2')).active, '1', 'the remaining scrolly still works');
  } finally {
    await browser.close();
  }
});

// Sticky bands sit under the site header only when it really sticks. The
// docs layout marks its header .site-header--sticky. search.css (loaded later
// in base.html) must not reset that position (#2437), but a site stylesheet
// can still make the header scroll away, and then bands sit flush at the top.
const siteCSS = (names, extra = '') => names.map(read).join('\n') + extra;
const unstickHeader = '\n.site-header { position: relative; }';
const allSiteCSS = ['css/variables.css', 'css/main.css', 'css/components.css', 'css/layouts.css', 'css/md-scrolly.css', 'css/search.css'];
const docsPage = (styles, script) => `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<style>${styles}</style></head><body><div class="layout layout--docs">
<header class="site-header site-header--minimal site-header--sticky" style="height:64px"><a href="/">Docs</a></header>
<main><article class="post-content">${filler('80vh')}
<section id="band-section" class="md-section sticky"><div class="md-section-head"><h2><span class="md-section-kicker">01</span>
Band</h2><p>Lede.</p></div><div class="md-section-body">${filler('200vh')}</div></section>${filler('100vh')}
</article></main></div>${script ? `<script>${js}</script>` : ''}</body></html>`;

for (const [label, files, extra, want] of [
  ['docs layout, header stays sticky (search.css after layouts.css)', allSiteCSS, '', 'under'],
  ['header really sticky (no search.css)', ['css/variables.css', 'css/main.css', 'css/components.css', 'css/layouts.css', 'css/md-scrolly.css'], '', 'under'],
  ['site stylesheet makes the header scroll away', allSiteCSS, unstickHeader, 'flush'],
]) {
  for (const viewport of [{width: 1280, height: 800}, {width: 390, height: 844}]) {
    test(`sticky band, ${label}, ${viewport.width}px`, async () => {
      const browser = await launch();
      try {
        const page = await browser.newPage({viewport});
        await page.setContent(docsPage(siteCSS(files, extra), true));
        await frames(page);
        const box = await page.evaluate(async () => {
          const section = document.getElementById('band-section');
          scrollTo(0, section.getBoundingClientRect().top + scrollY + 600);
          await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
          const header = document.querySelector('.site-header');
          return {
            position: getComputedStyle(header).position,
            headerBottom: header.getBoundingClientRect().bottom,
            band: document.querySelector('#band-section h2').getBoundingClientRect().top,
          };
        });
        if (want === 'flush') {
          assert.notEqual(box.position, 'sticky');
          assert.ok(box.headerBottom < 0, 'the header has scrolled away');
          assert.ok(Math.abs(box.band) <= 1, `band flush at the top, got ${box.band}`);
        } else {
          assert.equal(box.position, 'sticky');
          assert.ok(Math.abs(box.band - box.headerBottom) <= 1, `band ${box.band} under the header bottom ${box.headerBottom}`);
        }
      } finally {
        await browser.close();
      }
    });
  }
}
