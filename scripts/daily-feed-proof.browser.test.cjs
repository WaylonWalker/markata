const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {chromium} = require('playwright');
const output = process.env.SCREENSHOT_DIR || 'test-results/feed-daily';
const base = process.env.DAILY_SITE_URL || 'http://127.0.0.1:8765';
fs.mkdirSync(output,{recursive:true});

(async () => {
  const browser = await chromium.launch({headless:true,args:['--no-sandbox']});
  try {
    for (const [mode,width,height] of [['dark',1440,1000],['light',412,880]]) {
      const context = await browser.newContext({viewport:{width,height},colorScheme:mode,reducedMotion:'reduce'});
      try {
        await context.addInitScript(theme => localStorage.setItem("color-mode", theme), mode);
        const page = await context.newPage();
        await page.goto(base+'/activity/daily/',{waitUntil:'networkidle'});
        await page.locator('.daily-post').first().waitFor();
        assert.equal(await page.locator('html').getAttribute('data-theme'),mode);
        const firstHourTop = await page.locator('.daily-hour-heading').first().evaluate(el=>el.getBoundingClientRect().top);
        const firstRowTop = await page.locator('.daily-post').first().evaluate(el=>el.getBoundingClientRect().top);
        assert.ok(firstHourTop < (width > 600 ? 330 : 360), 'dense activity header: '+firstHourTop);
        assert.ok(firstRowTop - firstHourTop <= 36, 'compact hourly heading: '+(firstRowTop-firstHourTop));
        assert.equal(await page.locator('.daily-post').count(),100);
        assert.deepEqual(await page.locator('.daily-hour-heading').allTextContents(),
          ['20:0012 on this page','19:0060 on this page','18:0028 on this page']);
        assert.match(await page.locator('.daily-day-heading').innerText(),/148 posts/);
        assert.equal(await page.locator('.daily-post-title').first().innerText(),'M4 reconstruction validation');
        assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth+1),'no horizontal overflow');
        await page.screenshot({path:path.join(output,'daily-'+mode+'.png')});
        const media = page.locator('.daily-post .card-media-inventory summary').first();
        if (width > 600) {
          await media.hover();
          await page.screenshot({path:path.join(output,"daily-hover-dark.png")});
          await page.mouse.move(1,1);
        }
        await media.click();
        assert.equal(await media.locator('..').evaluate(e=>e.open),true);
        await page.screenshot({path:path.join(output,'daily-media-'+mode+'.png')});
        await media.click();
        await page.locator('.daily-date-jump summary').click();
        await page.screenshot({path:path.join(output,'daily-jump-'+mode+'.png')});
        await page.locator('.daily-date-jump summary').click();
        await page.locator('.daily-page-nav a').last().click();
        await page.waitForURL('**/page/2/');
        assert.equal(await page.locator('.daily-post').count(),48);
        assert.deepEqual(await page.locator('.daily-hour-heading').allTextContents(),
          ['18:0032 on this page','17:0016 on this page']);
        await page.locator('.daily-day-nav a[rel=next]').click();
        await page.waitForURL('**/2026-12-04/');
        assert.equal(await page.locator('.daily-post').count(),1);
        assert.match(await page.locator('.daily-hour-heading').innerText(),/Time not specified/);
        await page.locator('.daily-view-switch a').first().click();
        await page.waitForURL('**/activity/');
        assert.ok(await page.locator('a[href="/activity/daily/"]').count()>0);
      } finally {await context.close();}
    }
    const context=await browser.newContext({javaScriptEnabled:false});
    const page=await context.newPage();
    await page.goto(base+'/activity/daily/');
    assert.equal(await page.locator('.daily-post').count(),100);
    assert.equal(await page.locator('.daily-hour-heading').count(),3);
    await page.locator('.daily-page-nav a').last().click();
    assert.equal(await page.locator('.daily-post').count(),48);
    await context.close();
  } finally {await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
