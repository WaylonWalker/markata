// Browser regressions for page-scoped assets and calendar view transitions.
// Run: node --test scripts/navigation-media-calendar.browser.test.cjs
const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const calendarCSS = fs.readFileSync(path.join(__dirname, '../pkg/themes/default/static/css/calendar-feed.css'));
const scripts = {
  '/view.js': fs.readFileSync(path.join(__dirname, '../pkg/themes/default/static/js/view-transitions.js')),
  '/conditional.js': fs.readFileSync(path.join(__dirname, '../pkg/themes/default/static/js/conditional-css.js')),
  '/calendar.js': fs.readFileSync(path.join(__dirname, '../pkg/themes/default/static/js/calendar-feed.js')),
  '/lite.js': Buffer.from(
    "window.__liteLoads=(window.__liteLoads||0)+1;" +
    "if (!customElements.get('lite-youtube')) {" +
    "customElements.define('lite-youtube',class extends HTMLElement {" +
    "connectedCallback(){this.setAttribute('data-upgraded','true');}});}"
  ),
};

function pageHTML(name) {
  const calendar = name.startsWith('calendar-');
  const video = name === 'video';
  const body = video
    ? '<h1>Video</h1><lite-youtube videoid="example"></lite-youtube>'
    : calendar
      ? '<h1>Calendar ' + name + '</h1>' +
        '<div class="feed calendar-feed" data-calendar-feed data-calendar-default="list" ' +
        'data-calendar-url-state data-calendar-src="/' + name + '/calendar.json">' +
        '<nav data-calendar-switch hidden>' +
        '<button data-calendar-mode="list" aria-pressed="true">List</button>' +
        '<button data-calendar-mode="calendar" aria-pressed="false">Calendar</button>' +
        '</nav><div data-calendar-primary><a href="/article/">Example post</a></div>' +
        '<div data-calendar-years hidden aria-label="Publishing calendar"></div>' +
        '<p data-calendar-error hidden role="status">Calendar data could not load</p></div>'
      : '<h1>Plain article</h1>';
  const hints = video
    ? ' data-markata-lite-youtube-css="/lite.css" data-markata-lite-youtube-js="/lite.js"'
    : '';
  return [
    '<!doctype html><html data-loading-mode="auto"><head><meta charset="utf-8">',
    '<title>' + name + '</title>',
    calendar ? '<script src="/calendar.js" defer></script>' : '',
    '</head><body>',
    '<div id="view-transition-page"' + hints + '><main>',
    '<a id="to-plain" href="/plain/">Plain</a> ',
    '<a id="to-video" href="/video/">Video</a> ',
    '<a id="to-calendar-a" href="/calendar-a/">Calendar A</a> ',
    '<a id="to-calendar-b" href="/calendar-b/">Calendar B</a>',
    body, '</main></div>',
    '<script>window.VIEW_TRANSITIONS_CONFIG={enabled:true};</script>',
    '<script src="/view.js" defer></script>',
    '<script src="/conditional.js" defer></script>',
    '</body></html>',
  ].join('');
}

function fixture() {
  const requests = [];
  const server = http.createServer((req, res) => {
    const route = new URL(req.url, 'http://localhost').pathname;
    requests.push(route);
    if (route in scripts) {
      res.setHeader('content-type', 'text/javascript');
      return res.end(scripts[route]);
    }
    if (route === '/calendar.css') {
      res.setHeader('content-type', 'text/css');
      return res.end(calendarCSS);
    }
    if (route === '/calendar-preview/') {
      res.setHeader('content-type', 'text/html; charset=utf-8');
      return res.end(`<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1">
        <link rel="stylesheet" href="/calendar.css">
        <style>body{margin:0} main{position:relative;z-index:0;overflow:hidden;padding:12px}
        footer{position:fixed;bottom:0;left:0;right:0;height:120px;background:#bbb;z-index:100}
        .calendar-feed{--color-background:white} .calendar-months{grid-template-columns:repeat(2,minmax(0,1fr))}
        @media(max-width:600px){.calendar-months{grid-template-columns:1fr}}</style></head><body>
        <main><div class="calendar-feed" data-calendar-feed data-calendar-default="calendar">
        <nav data-calendar-switch hidden><button data-calendar-mode="list">List</button><button data-calendar-mode="calendar">Calendar</button></nav>
        <div class="calendar-feed-years" data-calendar-years hidden></div>
        <ul data-calendar-list data-calendar-primary>
        ${Array.from({length:16},(_,i)=>`<li data-calendar-post data-date="2026-12-08" data-description="A post description"><a href="${i === 15 ? '/video/' : '/plain/'}">Post ${i+1}</a></li>`).join('')}
        <li data-calendar-post data-date="2026-12-09"><a href="/video/">Other post</a></li>
        <li data-calendar-post data-date="2025-01-15"><a href="/plain/">Older post</a></li>
        </ul></div><button id="after-calendar">After calendar</button>
        <button id="theme-toggle" style="position:fixed;top:0;right:0;z-index:200">Theme</button></main><footer>Footer above calendar stacking context</footer>
        <script>const themeToggle = document.getElementById('theme-toggle');
        // Safari and macOS Firefox do not focus buttons on click, so focusout
        // cannot be relied on to dismiss the preview.
        themeToggle.addEventListener('mousedown', (event) => event.preventDefault());
        themeToggle.addEventListener('click', (event) => {
          // Mirrors palette-switcher.js and .sidebar-toggle handlers.
          event.stopPropagation();
          window.__themeToggleClicks = (window.__themeToggleClicks || 0) + 1;
        });</script>
        <script src="/calendar.js"></script></body></html>`);
    }
    if (route === '/lite.css') {
      res.setHeader('content-type', 'text/css');
      return res.end('lite-youtube{display:block;min-height:10px}');
    }
    if (/^\/calendar-[ab]\/calendar\.json$/.test(route)) {
      res.setHeader('content-type', 'application/json');
      // Delay data to expose click-order races.
      return setTimeout(() => res.end(JSON.stringify([
        {date:'2026-10-12', href:'/article/', title:'Example post'}
      ])), 450);
    }
    const match = route.match(/^\/(plain|video|calendar-a|calendar-b)\/$/);
    if (match) {
      res.setHeader('content-type', 'text/html; charset=utf-8');
      return res.end(pageHTML(match[1]));
    }
    res.writeHead(404);
    res.end('Not found');
  });
  return { server, requests };
}

async function withBrowser(run, pageOptions = {}) {
  const { server, requests } = fixture();
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const browser = await playwright.chromium.launch({headless:true, args:['--no-sandbox']});
  try {
    const page = await browser.newPage(pageOptions);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const origin = 'http://127.0.0.1:' + server.address().port;
    await run(page, origin, requests, errors);
    assert.deepEqual(errors, [], 'No uncaught errors in page scripts');
  } finally {
    await browser.close();
    await new Promise(resolve => server.close(resolve));
  }
}

async function clickThrough(page, target, marker) {
  await page.locator('#to-' + target).click();
  await page.waitForFunction(
    ({target, marker}) => location.pathname === '/' + target + '/' &&
      Boolean(document.querySelector(marker)),
    {target, marker}
  );
  // History and the new DOM can update before the transition's finish hook
  // publishes metrics, so wait for completion rather than racing that hook.
  await page.waitForFunction(() => Boolean(window.__lastViewTransitionMetrics), null, { timeout: 6000 });
}

test('Lite YouTube initializes only when needed, including after an SPA navigation', {timeout:60000}, async () => {
  await withBrowser(async (page, origin, requests) => {
    await page.goto(origin + '/plain/');
    await page.waitForLoadState('load');
    assert.equal(requests.filter(x => x === '/lite.js').length, 0);
    assert.equal(requests.filter(x => x === '/lite.css').length, 0);

    await clickThrough(page, 'video', 'lite-youtube');
    await page.waitForFunction(() => document.querySelector('lite-youtube')?.getAttribute('data-upgraded') === 'true');
    assert.equal(await page.evaluate(() => window.__liteLoads), 1);
    assert.equal(requests.filter(x => x === '/lite.css').length, 1);

    await clickThrough(page, 'plain', 'h1');
    await clickThrough(page, 'video', 'lite-youtube');
    await page.waitForFunction(() => document.querySelector('lite-youtube')?.getAttribute('data-upgraded') === 'true');
    assert.equal(await page.evaluate(() => window.__liteLoads), 1, 'Custom element must not be registered twice');
    assert.equal(requests.filter(x => x === '/lite.js').length, 1, 'No redundant script download');

    await page.goto(origin + '/video/');
    await page.waitForFunction(() => document.querySelector('lite-youtube')?.getAttribute('data-upgraded') === 'true');
    assert.equal(requests.filter(x => x === '/lite.js').length, 2, 'Full page load initializes normally');
  });
});

test('Calendar latest user intent wins over delayed JSON', {timeout:60000}, async () => {
  await withBrowser(async (page, origin, requests) => {
    await page.goto(origin + '/calendar-a/');
    await page.locator('[data-calendar-switch]').waitFor({state:'visible'});
    await page.getByRole('button', {name:'Calendar'}).click();
    await page.getByRole('button', {name:'List'}).click();
    await page.waitForResponse(response => response.url().includes('/calendar-a/calendar.json'));
    await page.waitForTimeout(100);
    assert.equal(await page.locator('[data-calendar-years]').isHidden(), true, 'Stale response cannot switch to Calendar');
    assert.equal(await page.locator('[data-calendar-primary]').isVisible(), true);
    assert.equal(await page.getByRole('button', {name:'List'}).getAttribute('aria-pressed'), 'true');
    await page.getByRole('button', {name:'Calendar'}).click();
    await page.locator('[data-calendar-years]').waitFor({state:'visible'});
    assert.equal(await page.getByRole('button', {name:'Calendar'}).getAttribute('aria-pressed'), 'true');
    assert.equal(requests.filter(x => x === '/calendar-a/calendar.json').length, 1, 'Metadata is cached across view switches');
  });
});

test('Calendar controls rehydrate on first and repeated View Transitions', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/plain/');
    await clickThrough(page, 'calendar-a', '[data-calendar-feed]');
    await page.locator('[data-calendar-switch]').waitFor({state:'visible'});
    await page.getByRole('button', {name:'Calendar'}).click();
    await page.locator('[data-calendar-years]').waitFor({state:'visible'});

    await clickThrough(page, 'plain', 'h1');
    await clickThrough(page, 'calendar-b', '[data-calendar-feed]');
    await page.locator('[data-calendar-switch]').waitFor({state:'visible'});
    await page.getByRole('button', {name:'Calendar'}).click();
    await page.locator('[data-calendar-years]').waitFor({state:'visible'});

    await clickThrough(page, 'calendar-a', '[data-calendar-feed]');
    await page.locator('[data-calendar-switch]').waitFor({state:'visible'});
    await page.getByRole('button', {name:'Calendar'}).click();
    await page.locator('[data-calendar-years]').waitFor({state:'visible'});
  });
});

test('Calendar hover preview escapes footer and supports real link navigation', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 8, 2026: 16 posts', {exact:true});
    await day.waitFor({state:'visible'});
    // A short preview can overlap the footer, but its anchor must win hit testing.
    const other = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await other.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - (innerHeight - 155)));
    await other.hover();
    const shortLink = page.locator('.calendar-day-preview:popover-open a');
    await shortLink.waitFor({state:'visible'});
    assert.equal(await shortLink.evaluate(el => {
      const r = el.getBoundingClientRect();
      const footer = document.querySelector('footer').getBoundingClientRect();
      const x = r.x + r.width/2;
      const y = Math.max(r.top, footer.top) + 1;
      return y < r.bottom && el.contains(document.elementFromPoint(x,y));
    }), true, 'Preview link must receive clicks where it overlaps the footer');
    // Put the date just above fixed footer; the long list must flip upward.
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - (innerHeight - 180)));
    await day.hover();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    assert.equal(await preview.locator('a').count(), 16);
    const geometry = await preview.evaluate(el => {
      const r = el.getBoundingClientRect();
      const a = el.parentElement.querySelector('summary').getBoundingClientRect();
      return {fits:r.left>=0 && r.right<=innerWidth && r.top>=0 && r.bottom<=innerHeight,
        above:r.bottom<=a.top, scrolls:el.scrollHeight>el.clientHeight,
        topLayer:el.matches(':popover-open')};
    });
    assert.deepEqual(geometry, {fits:true,above:true,scrolls:true,topLayer:true});
    const link = preview.getByRole('link', {name:'Post 1 A post description', exact:true});
    await link.hover();
    assert.equal(await link.evaluate(el => {
      const r = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2));
    }), true, 'Hover must leave the anchor hit-testable');
    await preview.hover();
    await page.mouse.wheel(0, 3000);
    const last = preview.getByRole('link', {name:'Post 16 A post description', exact:true});
    await page.waitForFunction(() => {
      const el = document.querySelector('.calendar-day-preview:popover-open');
      return el && el.scrollTop > 0;
    });
    await last.click();
    await page.waitForURL(origin + '/video/');
  }, {viewport:{width:1000,height:700}});
});

test('Calendar touch preview fits narrow viewport and closes on switching views', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 8, 2026: 16 posts', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - (innerHeight - 180)));
    await day.tap();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    assert.equal(await preview.evaluate(el => {
      const r = el.getBoundingClientRect();
      return r.left>=0 && r.right<=innerWidth && r.top>=0 && r.bottom<=innerHeight;
    }), true);
    await page.keyboard.press('Escape');
    await preview.waitFor({state:'hidden'});
    await day.tap();
    await preview.waitFor({state:'visible'});
    await page.getByRole('button', {name:'List'}).tap();
    await preview.waitFor({state:'hidden'});
    assert.equal(await page.locator('[data-calendar-years]').isHidden(), true);
  }, {viewport:{width:390,height:700},isMobile:true,hasTouch:true});
});

test('Calendar keyboard links, focus exit and Escape restore native disclosure focus', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - innerHeight / 2));
    await page.keyboard.press('Tab');
    await day.focus();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    const link = preview.getByRole('link', {name:'Other post'});
    await page.keyboard.press('Tab');
    assert.equal(await link.evaluate(el => el === document.activeElement), true);
    await page.keyboard.press('Escape');
    await preview.waitFor({state:'hidden'});
    assert.equal(await day.evaluate(el => el === document.activeElement), true);
    await page.keyboard.press('Enter');
    await preview.waitFor({state:'visible'});
    await page.keyboard.press('Tab');
    assert.equal(await link.evaluate(el => el === document.activeElement), true);
    await page.keyboard.press('Shift+Tab');
    assert.equal(await day.evaluate(el => el === document.activeElement), true);
    await page.keyboard.press('Tab');
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('#after-calendar').evaluate(el => el === document.activeElement), true);
    await preview.waitFor({state:'hidden'});
    await day.focus();
    await preview.waitFor({state:'visible'});
    await page.keyboard.press('Tab');
    await page.keyboard.press('Enter');
    await page.waitForURL(origin + '/video/');
  });
});

test('Calendar narrow desktop uses client viewport margins and dismisses on outside click and year change', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    await page.addStyleTag({content:'html {overflow-y: scroll} ::-webkit-scrollbar {width: 24px}'});
    const day = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - innerHeight / 2));
    await day.hover();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    assert.equal(await preview.evaluate(el => {
      const r = el.getBoundingClientRect();
      return r.left >= 7.9 && r.right <= document.documentElement.clientWidth - 7.9;
    }), true);
    await page.locator('footer').click({position:{x:2,y:10}});
    await preview.waitFor({state:'hidden'});
    await day.hover();
    await preview.waitFor({state:'visible'});
    await page.getByRole('button', {name:'← 2025'}).click();
    await preview.waitFor({state:'hidden'});
    await page.getByLabel('January 15, 2025: 1 post', {exact:true}).waitFor({state:'visible'});
  }, {viewport:{width:320,height:700}});
});

test('Calendar native disclosure fallback retains article links without Popover API', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.addInitScript(() => {
      Object.defineProperty(HTMLElement.prototype, 'showPopover', {value:undefined, configurable:true});
    });
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - innerHeight / 2));
    await day.hover();
    const preview = page.locator('.calendar-day details[open] .calendar-day-preview');
    await preview.waitFor({state:'visible'});
    assert.equal(await preview.getAttribute('popover'), null);
    await preview.getByRole('link', {name:'Other post'}).click();
    await page.waitForURL(origin + '/video/');
  }, {viewport:{width:1000,height:700}});
});

test('Calendar hover preview closes after pointer leaves but survives moving into it', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - innerHeight / 2));
    await day.hover();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    // Cross the gap between the day and its preview in small steps so the
    // pointer briefly leaves both; the grace delay must keep it open.
    const link = preview.getByRole('link', {name:'Other post'});
    const box = await link.boundingBox();
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, {steps:12});
    await page.waitForTimeout(500);
    assert.equal(await preview.isVisible(), true, 'Moving into the preview keeps it open');
    await page.mouse.move(5, 5, {steps:4});
    await preview.waitFor({state:'hidden'});
    assert.equal(await page.locator('.calendar-day details[open]').count(), 0);

    // Click-opened previews are pinned and ignore pointer leave.
    await day.click();
    await preview.waitFor({state:'visible'});
    await page.mouse.move(5, 5, {steps:4});
    await page.waitForTimeout(500);
    assert.equal(await preview.isVisible(), true, 'Click-opened preview stays open');
    await page.keyboard.press('Escape');
    await preview.waitFor({state:'hidden'});

    // Keyboard-opened previews also ignore pointer pass-through.
    await page.keyboard.press('Enter');
    await preview.waitFor({state:'visible'});
    await day.hover();
    await page.mouse.move(5, 5, {steps:4});
    await page.waitForTimeout(500);
    assert.equal(await preview.isVisible(), true, 'Keyboard-opened preview stays open');
    await page.keyboard.press('Escape');
    await preview.waitFor({state:'hidden'});

    // Keyboard focus pins a preview that hover opened.
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('#after-calendar').evaluate(el => el === document.activeElement), true);
    await day.hover();
    await preview.waitFor({state:'visible'});
    // Shift+Tab reaches the open preview's link, which belongs to the day.
    await page.keyboard.press('Shift+Tab');
    assert.equal(await link.evaluate(el => el === document.activeElement), true);
    await page.mouse.move(5, 5, {steps:4});
    await page.waitForTimeout(500);
    assert.equal(await preview.isVisible(), true, 'Focused hover preview stays open');
  }, {viewport:{width:1000,height:700}});
});

test('Calendar preview closes when an outside control stops click propagation', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    const day = page.getByLabel('December 9, 2026: 1 post', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - innerHeight / 2));
    await day.click();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    await page.locator('#theme-toggle').click();
    await preview.waitFor({state:'hidden'});
    assert.equal(await page.evaluate(() => window.__themeToggleClicks), 1, 'Theme toggle still receives its click');
  }, {viewport:{width:1000,height:700}});
});

test('Calendar preview keeps a usable height in a short viewport', {timeout:60000}, async () => {
  await withBrowser(async (page, origin) => {
    await page.goto(origin + '/calendar-preview/');
    await page.addStyleTag({content:'footer {display:none}'});
    const day = page.getByLabel('December 8, 2026: 16 posts', {exact:true});
    await day.waitFor({state:'visible'});
    await day.evaluate(el => window.scrollBy(0, el.getBoundingClientRect().top - (innerHeight - el.offsetHeight) / 2));
    await day.hover();
    const preview = page.locator('.calendar-day-preview:popover-open');
    await preview.waitFor({state:'visible'});
    const geometry = await preview.evaluate(el => {
      const r = el.getBoundingClientRect();
      return {usable:r.height >= 120, fits:r.top >= 0 && r.bottom <= innerHeight, scrolls:el.scrollHeight > el.clientHeight};
    });
    assert.deepEqual(geometry, {usable:true, fits:true, scrolls:true});
  }, {viewport:{width:1000,height:200}});
});
