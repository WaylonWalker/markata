'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const repo = path.join(__dirname, '..');
const assets = path.join(repo, 'pkg/themes/default/static');
const output = process.env.MODEL_VIEWER_PROOF_DIR || path.join(repo, 'docs-site/_site/.screenshots/model-viewer');
fs.mkdirSync(output, {recursive:true});
const origin = 'http://markata.test';
// A UUID filename with a caption mirrors real Dropper posts.
const markup = execFileSync('go', ['run', './cmd/markata-go', 'render'], {
  cwd:repo, input:'![b21e74c9-c4ed-45f2-878d-61d752d28863.stl](https://dropper.waylonwalker.com/file/bracket.stl)\nAsymmetric bracket\n',
  encoding:'utf8', maxBuffer:4 * 1024 * 1024,
}).replaceAll('https://dropper.waylonwalker.com', origin);
assert.match(markup, /data-markata-stl-model/);

// An asymmetric closed fixture with flat faces and a raised end, so rotation
// and lighting changes are visible. No network or third-party model required.
function box(x, y, z, w, d, h) {
  const v = [[x,y,z],[x+w,y,z],[x+w,y+d,z],[x,y+d,z],
    [x,y,z+h],[x+w,y,z+h],[x+w,y+d,z+h],[x,y+d,z+h]];
  const triangles = [[0,2,1],[0,3,2],[4,5,6],[4,6,7],[0,1,5],[0,5,4],
    [1,2,6],[1,6,5],[2,3,7],[2,7,6],[3,0,4],[3,4,7]];
  return triangles.map(tri => 'facet normal 0 0 0\nouter loop\n' +
    tri.map(i=>'vertex '+v[i].join(' ')).join('\n') +
    '\nendloop\nendfacet').join('\n');
}
const stl = 'solid bracket\n'+box(0,0,0,45,20,5)+'\n'+box(0,0,5,8,20,25)+'\nendsolid bracket\n';
// STLLoader accepts zero normals but recomputing normals produces a useful fixture.
// Supply actual normals so the production loader behaves identically on all builds.
const syntheticFixture = stl.replace(/facet normal 0 0 0\nouter loop\nvertex ([^\n]+)\nvertex ([^\n]+)\nvertex ([^\n]+)/g,
  (_, a,b,c) => {
    const p=a.split(' ').map(Number), q=b.split(' ').map(Number), r=c.split(' ').map(Number);
    const u=q.map((n,i)=>n-p[i]), v=r.map((n,i)=>n-p[i]);
    const n=[u[1]*v[2]-u[2]*v[1],u[2]*v[0]-u[0]*v[2],u[0]*v[1]-u[1]*v[0]];
    const length=Math.hypot(...n);
    return 'facet normal '+n.map(x=>x/length).join(' ')+'\nouter loop\nvertex '+a+'\nvertex '+b+'\nvertex '+c;
  });

// Opt-in local/live model proof without changing the deterministic CI fixture.
const fixture = process.env.MODEL_VIEWER_STL_PATH ? fs.readFileSync(process.env.MODEL_VIEWER_STL_PATH) : syntheticFixture;

// Fill = the model's projected extent over the limiting canvas dimension.
// Model pixels are blue-dominant and differ from the sampled background;
// the grey contact shadow and overlays are excluded.
async function measureFill(page, file) {
  await page.addStyleTag({content:'.md-3d-model-view-cube,.md-3d-model-actions,.md-3d-model-chip,.md-3d-model-hint{visibility:hidden!important}'});
  const shot = await page.locator('.md-3d-model-canvas canvas').screenshot({path:file});
  const fill = await page.evaluate(async (b64) => {
    const img = new Image(); img.src = 'data:image/png;base64,'+b64; await img.decode();
    const c = document.createElement('canvas'); c.width = img.width; c.height = img.height;
    const g = c.getContext('2d'); g.drawImage(img, 0, 0);
    const d = g.getImageData(0, 0, c.width, c.height).data;
    const o = (Math.floor(c.height/2)*c.width+10)*4; const bg = [d[o], d[o+1], d[o+2]];
    let x0 = Infinity, y0 = Infinity, x1 = -1, y1 = -1; const m = 8;
    for (let y = m; y < c.height-m; y++) for (let x = m; x < c.width-m; x++) {
      const i = (y*c.width+x)*4;
      if (Math.abs(d[i]-bg[0])+Math.abs(d[i+1]-bg[1])+Math.abs(d[i+2]-bg[2]) > 40 && d[i+2]-d[i] > 25) {
        x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y);
      }
    }
    return Math.max((x1-x0+1)/c.width, (y1-y0+1)/c.height);
  }, shot.toString('base64'));
  await page.evaluate(()=>document.querySelectorAll('style').forEach(s=>{if(s.textContent.includes('visibility:hidden!important'))s.remove();}));
  return fill;
}

for (const [width, theme] of [[1100,'dark'],[1100,'light'],[390,'dark'],[390,'light']]) {
  test('model viewer '+width+'px '+theme, async () => {
    const browser = await chromium.launch({headless:true, executablePath:process.env.CHROMIUM_EXECUTABLE || undefined,
      args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']});
    try {
      const context = await browser.newContext({viewport:{width,height:850},colorScheme:theme,
        recordVideo:{dir:output, size:{width,height:850}}});
      const page = await context.newPage();
      const errors = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.route(origin+'/**', async route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/') {
          return route.fulfill({contentType:'text/html',body:'<!doctype html><html data-theme="'+theme+'"><head><meta name="viewport" content="width=device-width, initial-scale=1"><link rel="stylesheet" href="/css/variables.css"><link rel="stylesheet" href="/css/main.css"><style>body{margin:16px}.post-content{width:100%;max-width:900px;margin:auto;font-size:26px}</style></head><body><article class="post-content">'+markup+'</article><script src="/js/md-3d-model.js"></script></body></html>'});
        }
        if (url.pathname === '/file/bracket.stl') return route.fulfill({contentType:'application/octet-stream',body:fixture});
        if (url.pathname.startsWith('/fmt/')) return route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="768" height="576"><rect width="100%" height="100%" fill="#18212c"/></svg>'});
        const local = path.join(assets, url.pathname.slice(1));
        if (local.startsWith(assets+path.sep) && fs.existsSync(local) && fs.statSync(local).isFile()) return route.fulfill({path:local});
        return route.fulfill({status:404,body:''});
      });
      await page.goto(origin+'/');
      assert.equal(await page.locator('.md-3d-model-trigger').getAttribute('aria-label'), 'Load interactive 3D view of Asymmetric bracket',
        'a UUID filename alt falls back to the figure caption');
      assert.equal(await page.locator('.md-3d-model-poster-download').getAttribute('href'), origin+'/file/bracket.stl');
      await page.locator('.md-3d-model').screenshot({path:path.join(output, width+'-'+theme+'-poster.png')});
      const viewer = page.locator('.md-3d-model-viewer');
      const canvas = page.locator('.md-3d-model-canvas canvas');
      assert.equal(await canvas.count(),0,'viewer must be lazy');
      await page.locator('.md-3d-model-trigger').click();
      await canvas.waitFor({state:'visible'});
      await page.locator('.md-3d-model-fit:enabled').waitFor();
      const cube = page.locator('[data-markata-view-cube]');
      await page.waitForFunction(()=>!document.querySelector('.md-3d-model-cover'));
      await viewer.screenshot({path:path.join(output, width+'-'+theme+'-iso.png')});
      const fill = await measureFill(page, path.join(output, width+'-'+theme+'-fill.png'));
      console.log('fill', width, theme, fill.toFixed(3));
      assert.ok(fill >= 0.8, 'model should fill at least 80% of the viewport: '+fill);
      assert.equal(await viewer.getAttribute('data-engaged'), 'true', 'a mouse open engages the viewer');
      assert.equal(await page.locator('.md-3d-model-help').getAttribute('open'), null);
      assert.equal(await page.locator('.md-3d-model-binding').first().isVisible(), false);
      const chromeHeight = await viewer.evaluate(el=>el.getBoundingClientRect().bottom-el.querySelector('.md-3d-model-stage').getBoundingClientRect().bottom);
      const canvasWidth = await canvas.evaluate(el=>el.getBoundingClientRect().width);
      assert.ok(canvasWidth >= Math.min(width-64, 700), 'viewer too narrow for viewport: '+canvasWidth);
      assert.ok(chromeHeight<=64, 'secondary controls consume too much height: '+chromeHeight);
      const contrast = await page.locator('.md-3d-model-home').evaluate(el => {
        const luminance = css => css.match(/[\d.]+/g).slice(0,3).map(Number)
          .map(c=>c/255).map(c=>c<=0.04045 ? c/12.92 : ((c+0.055)/1.055)**2.4)
          .reduce((sum,c,i)=>sum+c*[0.2126,0.7152,0.0722][i],0);
        const style = getComputedStyle(el);
        const fg = luminance(style.color), bg = luminance(style.backgroundColor);
        return (Math.max(fg,bg)+0.05)/(Math.min(fg,bg)+0.05);
      });
      assert.ok(contrast>=4.5, 'Home control contrast: '+contrast);
      const placement = await page.evaluate(() => {
        const stage = document.querySelector('.md-3d-model-stage');
        const actions = stage.querySelector('.md-3d-model-actions');
        const cube = stage.querySelector('.md-3d-model-view-cube');
        const a = actions.getBoundingClientRect(), c = cube.getBoundingClientRect();
        return {separate: a.right <= c.left + 2, backdrop: getComputedStyle(cube).backgroundColor};
      });
      assert.ok(placement.separate, 'overlay actions overlap cube');
      assert.equal(placement.backdrop, 'rgba(0, 0, 0, 0)');
      const sizes = await page.evaluate(() => {
        const size = s => parseFloat(getComputedStyle(document.querySelector(s)).fontSize);
        return [size('.md-3d-model-binding kbd'),size('.md-3d-model-binding b'),size('.md-3d-model-fit')];
      });
      for (const size of sizes) assert.ok(size >= 10 && size <= 17, 'viewer typography leaked: '+sizes);
      assert.ok(Math.max(...sizes)-Math.min(...sizes)<=4);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true,'no horizontal overflow');
      const isoImage = await canvas.screenshot();
      const home = async () => {
        await page.locator('.md-3d-model-home').click();
        await page.waitForTimeout(500);
      };
      const face = async name => {
        await page.locator('[data-markata-camera-view="'+name+'"]').click();
        await page.waitForFunction(n=>document.querySelector('[data-markata-camera-view="'+n+'"]').getAttribute('aria-pressed')==='true',name);
        await page.waitForTimeout(500);
        await viewer.screenshot({path:path.join(output,width+'-'+theme+'-'+name+'.png')});
      };
      // Actual cube clicks from the home angle. Dwell briefly at each pose so
      // the video is useful as a visual review, not just a test trace.
      const before = await cube.evaluate(el=>el.style.transform);
      await page.evaluate(() => {
        window.snapFrames = [];
        const cube = document.querySelector('[data-markata-view-cube]');
        const start = performance.now();
        function sample() {
          window.snapFrames.push(cube.style.transform);
          if(performance.now()-start<1500) requestAnimationFrame(sample);
        }
        requestAnimationFrame(sample);
      });
      // Home matches the Dropper poster (front-left-top), so LEFT faces the reader.
      await face('left');
      assert.notDeepEqual(isoImage, await canvas.screenshot(), 'rendered model must rotate as well as cube');
      const after = await cube.evaluate(el=>el.style.transform);
      assert.notEqual(before, after);
      const frames = await page.evaluate(()=>window.snapFrames);
      assert.ok(frames.some(frame=>frame!==before && frame!==after), 'expected intermediate cube poses');
      await home();
      await face('front');
      await home();
      await face('top');
      // Other side: orbit from the canonical angle using the real keyboard controls.
      await home();
      await page.locator('.md-3d-model-canvas').focus();
      for (let i=0;i<36;i++) await page.keyboard.press('ArrowRight');
      await page.waitForTimeout(500);
      await viewer.screenshot({path:path.join(output,width+'-'+theme+'-opposite-oblique.png')});
      await face('back');
      await home();
      // Reduced-motion keyboard navigation still snaps correctly.
      await page.emulateMedia({reducedMotion:'reduce'});
      await page.locator('.md-3d-model-canvas').focus();
      await page.keyboard.press('2');
      await page.waitForFunction(()=>document.querySelector('[data-markata-camera-view="top"]').getAttribute('aria-pressed')==='true');
      await page.locator('.md-3d-model-help summary').click();
      assert.equal(await page.locator('.md-3d-model-help').getAttribute('open'),'');
      assert.equal(await page.locator('.md-3d-model-binding').first().isVisible(), true);
      await page.locator('.md-3d-model-fullscreen').click();
      await page.waitForFunction(()=>document.querySelector('.md-3d-model-fullscreen').getAttribute('aria-pressed')==='true');
      await page.screenshot({path:path.join(output,width+'-'+theme+'-fullscreen.png')});
      await page.locator('.md-3d-model-fullscreen').click();
      await page.locator('.md-3d-model-close').click();
      assert.equal(await canvas.count(),0);
      assert.deepEqual(errors,[]);
      const video = page.video();
      await context.close();
      await video.saveAs(path.join(output,width+'-'+theme+'-cube-clicks.webm'));
    } finally {await browser.close();}
  });
}
