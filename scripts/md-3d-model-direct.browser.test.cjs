'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const repo = path.join(__dirname,'..');
const assets = path.join(repo,'pkg/themes/default/static');
const origin = 'http://markata.test';
const remote = 'https://models.example.test';
const markdown = [
  '![Local](/assets/models/part.stl?rx=30)',
  '![Relative](./part.STL)',
  '![Remote]('+remote+'/part.stl?download=1)',
].join('\n\n');
const markup = execFileSync('go',['run','./cmd/markata-go','render'],{
  cwd:repo,input:markdown,encoding:'utf8',maxBuffer:4*1024*1024,
});
const fixture = 'solid part\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 20 0 0\nvertex 0 10 0\nendloop\nendfacet\nendsolid part\n';

test('published local assets and direct external models load on click without Dropper transforms', async ()=>{
  const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_EXECUTABLE||undefined,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']});
  try {
    const page=await browser.newPage({viewport:{width:1100,height:850}});
    const modelRequests=[];
    const errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/*', async route=>{
      const url=new URL(route.request().url());
      if(url.origin===origin && url.pathname==='/post/') {
        return route.fulfill({contentType:'text/html',body:'<!doctype html><html><head><link rel="stylesheet" href="/css/variables.css"><link rel="stylesheet" href="/css/main.css"><style>.post-content{width:100%;max-width:900px;margin:auto}</style></head><body><article class="post-content">'+markup+'</article><script src="/js/md-3d-model.js"></script></body></html>'});
      }
      if(/\.stl$/i.test(url.pathname)) {
        if(route.request().method()==='GET') modelRequests.push(url.href);
        return route.fulfill({contentType:'application/octet-stream',headers:{'access-control-allow-origin':'*'},body:fixture});
      }
      const file=path.join(assets,url.pathname.slice(1));
      if(url.origin===origin && file.startsWith(assets+path.sep) && fs.existsSync(file) && fs.statSync(file).isFile()) return route.fulfill({path:file});
      return route.fulfill({status:404,body:''});
    });
    await page.goto(origin+'/post/');
    const widgets=page.locator('[data-markata-model]');
    assert.equal(await widgets.count(),3);
    assert.equal(modelRequests.length,0,'no eager model fetches');
    assert.equal(await page.locator('.md-3d-model-trigger img').count(),0,'no derived poster for direct assets');
    for(let i=0;i<3;i++){
      const widget=widgets.nth(i);
      await widget.locator('.md-3d-model-trigger').click();
      await widget.locator('.md-3d-model-fit:enabled').waitFor({timeout:15000});
      assert.equal(await widget.locator('canvas').count(),1);
      await widget.locator('.md-3d-model-close').click();
    }
    assert.deepEqual(modelRequests,[origin+'/assets/models/part.stl?rx=30',origin+'/post/part.STL',remote+'/part.stl?download=1']);
    assert.deepEqual(errors,[]);
  } finally {await browser.close();}
});
