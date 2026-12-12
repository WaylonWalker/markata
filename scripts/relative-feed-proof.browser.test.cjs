const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const { chromium } = require('playwright');
const output = process.env.SCREENSHOT_DIR || 'test-results/feed-relative-time';
const base = process.env.RELATIVE_SITE_URL || 'http://127.0.0.1:8765';
const fixed = new Date('2026-12-06T18:00:00Z');
const expected = [
  ['Standalone M4 Sketch 6 reconstruction','30s ago'],
  ['Constraint solver regression results','30min ago'],
  ['Updated viewport lighting','2h ago'],
  ['Mesh export validation','2d ago']
];
fs.mkdirSync(output,{recursive:true});
(async()=>{
  const browser = await chromium.launch({headless:true,args:['--no-sandbox']});
  try {
    for (const [mode,width,height] of [['dark',1440,1000],['light',412,880]]) {
      const context=await browser.newContext({viewport:{width,height},colorScheme:mode,timezoneId:'America/Chicago',reducedMotion:'reduce'});
      try {
        await context.addInitScript(theme=>localStorage.setItem('color-mode',theme),mode);
        const page=await context.newPage();
        await page.clock.setFixedTime(fixed);
        await page.goto(base+'/activity/',{waitUntil:'networkidle'});
        const card=title=>page.locator('.card').filter({has:page.getByRole('link',{name:title,exact:true})});
        const time=title=>card(title).locator('time.dt-published');
        await time(expected[0][0]).waitFor();
        assert.equal(await page.locator('html').getAttribute('data-theme'),mode);
        for (const [title,label] of expected) assert.equal(await time(title).innerText(),label);
        assert.match(await time('Date-only engineering notes').innerText(),/Dec.*3.*2026/);
        assert.match(await time('Older reconstruction notes').innerText(),/Nov.*1.*2026/);
        assert.equal(await time('Date-only engineering notes').getAttribute('data-feed-time-precision'),null);
        assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth+1));
        await page.screenshot({path:path.join(output,'relative-'+mode+'.png')});
        const first=time(expected[0][0]);
        assert.equal(await first.getAttribute('title'),null,'native title must not stack on the hover card');
        assert.ok(await first.getAttribute('data-hover-native-title'));
        await first.focus();
        await page.locator('.hover-card').waitFor({state:'visible'});
        assert.match(await page.locator('.hover-card').innerText(),/Published/);
        assert.match(await page.locator('.hover-card').innerText(),/11:59:30/);
        await page.screenshot({path:path.join(output,'relative-exact-'+mode+'.png')});
        await page.keyboard.press('Escape');
        await page.goto(base+'/activity/simple/',{waitUntil:'networkidle'});
        assert.ok((await page.locator('time[data-feed-time-precision]').allTextContents()).includes('30s ago'));
      } finally {await context.close();}
    }
    const context=await browser.newContext({javaScriptEnabled:false});
    const page=await context.newPage();
    await page.goto(base+'/activity/');
    const first=page.locator('.card').filter({has:page.getByRole('link',{name:expected[0][0],exact:true})}).locator('time.dt-published');
    assert.match(await first.innerText(),/Dec.*6.*2026/);
    assert.match(await first.getAttribute('title'),/^2026-12-06T17:59:30/);
    await context.close();
  } finally {await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
