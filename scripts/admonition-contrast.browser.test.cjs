// Regression checks for generic container classes sharing names with admonitions.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const staticRoot = path.join(__dirname, '../pkg/themes/default/static');
const componentsCSS = fs.readFileSync(path.join(staticRoot, 'css/components.css'), 'utf8');
const admonitionsCSS = fs.readFileSync(path.join(staticRoot, 'css/admonitions.css'), 'utf8');
const variablesCSS = fs.readFileSync(path.join(staticRoot, 'css/variables.css'), 'utf8');

function luminance(rgb) {
  const channels = rgb.match(/[\d.]+/g).slice(0, 3).map(Number).map(value => {
    const normalized = value / 255;
    return normalized <= 0.04045 ? normalized / 12.92 : ((normalized + 0.055) / 1.055) ** 2.4;
  });
  return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722;
}

function contrastRatio(foreground, background) {
  const values = [luminance(foreground), luminance(background)].sort((a, b) => b - a);
  return (values[0] + 0.05) / (values[1] + 0.05);
}

test('palette admonitions keep readable surfaces without changing generic containers', async () => {
  const browser = await chromium.launch({headless: true, args: ['--no-sandbox']});
  try {
    const page = await browser.newPage({colorScheme: 'light'});
    await page.setContent(`<!doctype html>
      <html data-palette="ayu-dark"><head><style>
        :root {
          --color-text: #bfbdb6;
          --admonition-warn-bg: #131721;
          --admonition-warn-border: #ff8f40;
          --admonition-note-bg: #131721;
          --admonition-note-border: #59c2ff;
        }
        body { color: var(--color-text); }
      </style><style>${componentsCSS}</style><style>${admonitionsCSS}</style></head>
      <body>
        <div id="warning" class="admonition warning"><p class="admonition-title">Warning</p><p>Warning text</p></div>
        <div id="note" class="admonition note"><p class="admonition-title">Note</p><p>Note text</p></div>
        <div id="generic-warning" class="warning">Generic warning</div>
        <div id="generic-note" class="note">Generic note</div>
        <p id="generic-error" class="error">Generic error</p>
      </body></html>`);

    for (const [id, label] of [['warning', 'warning'], ['note', 'note']]) {
      const colors = await page.locator(`#${id}`).evaluate(element => {
        const body = element.querySelector('p:not(.admonition-title)');
        const title = element.querySelector('.admonition-title');
        return {
          foreground: getComputedStyle(body).color,
          titleForeground: getComputedStyle(title).color,
          surface: getComputedStyle(element).backgroundColor,
        };
      });
      const ratio = contrastRatio(colors.foreground, colors.surface);
      const titleRatio = contrastRatio(colors.titleForeground, colors.surface);
      assert.ok(ratio >= 4.5, `${label} admonition body contrast is ${ratio.toFixed(2)}:1 (${JSON.stringify(colors)})`);
      assert.ok(titleRatio >= 4.5, `${label} admonition title contrast is ${titleRatio.toFixed(2)}:1 (${JSON.stringify(colors)})`);
      assert.equal(colors.surface, 'rgb(19, 23, 33)', `${label} admonition must use its palette surface`);
    }

    assert.equal(await page.locator('#generic-warning').evaluate(element => getComputedStyle(element).backgroundColor), 'rgb(255, 243, 205)');
    assert.equal(await page.locator('#generic-note').evaluate(element => getComputedStyle(element).backgroundColor), 'rgb(231, 233, 235)');
    assert.equal(await page.locator('#generic-error').evaluate(element => getComputedStyle(element).backgroundColor), 'rgb(248, 215, 218)');
    assert.equal(await page.locator('#generic-error').evaluate(element => getComputedStyle(element).paddingTop), '16px');
  } finally {
    await browser.close();
  }
});

const types=['note','info','tip','hint','success','warning','caution','important','danger','error','bug','example','quote','abstract','aside','chat','chat-reply','details'];
const fixture = types.map(type => {
  if (type==='aside') return '<aside id="aside" class="admonition aside"><p class="admonition-title">Aside</p><p>Readable note text</p></aside>';
  if (type==='details') return '<details id="details" class="admonition note" open><summary class="admonition-title">Details</summary><p>Readable note text</p></details>';
  return '<div id="'+type+'" class="admonition '+type+'"><p class="admonition-title">'+type+'</p><p>Readable note text</p></div>';
}).join('');
const rgb = (r,g,b) => 'rgb('+r+', '+g+', '+b+')';
async function colorsOf(locator){
  return locator.evaluate(el=>{
    const body=el.querySelector('p:not(.admonition-title)')||el;
    const title=el.querySelector('.admonition-title')||el;
    return {surface:getComputedStyle(el).backgroundColor,foreground:getComputedStyle(body).color,titleForeground:getComputedStyle(title).color,
      border:getComputedStyle(el).borderTopColor,semanticSurface:getComputedStyle(el).getPropertyValue('--color-surface').trim()};
  });
}
function assertReadable(colors, label){
  for(const key of ['foreground','titleForeground']){
    const ratio=contrastRatio(colors[key],colors.surface);
    assert.ok(ratio>=4.5,label+' '+key+' contrast '+ratio.toFixed(2)+':1 '+JSON.stringify(colors));
  }
}
test('missing component tokens follow active semantic surface, including all aliases and OS mismatch',async ()=>{
  const browser=await chromium.launch({headless:true,args:['--no-sandbox']});
  try{
    const cases=[
      {name:'default light',scheme:'light',expected:rgb(249,250,251),custom:''},
      {name:'default dark',scheme:'dark',expected:rgb(31,41,55),custom:''},
      // A user-defined explicit dark theme does not have to follow OS dark preference.
      {name:'custom dark with light OS',scheme:'light',expected:rgb(41,46,41),custom:':root { --color-surface:#292e29; --color-text:#eae6d9; }'},
      {name:'custom light with dark OS',scheme:'dark',expected:rgb(244,243,237),custom:':root { --color-surface:#f4f3ed; --color-text:#1d211f; }'},
    ];
    for(const scenario of cases){
      const page=await browser.newPage({colorScheme:scenario.scheme});
      await page.setContent('<!doctype html><html><head><style>'+variablesCSS+'</style><style>'+componentsCSS+'</style><style>'+admonitionsCSS+'</style><style>body{color:var(--color-text)}'+scenario.custom+'</style></head><body>'+fixture+'</body></html>');
      for(const type of types){
        const c=await colorsOf(page.locator('#'+type));
        assert.equal(c.surface,scenario.expected,scenario.name+' '+type);
        assertReadable(c,scenario.name+' '+type);
      }
      await page.close();
    }
  }finally{await browser.close();}
});
test('canonical palette component tokens cover aliases; explicit alias override wins',async ()=>{
  const browser=await chromium.launch({headless:true,args:['--no-sandbox']});
  try{
    const page=await browser.newPage({colorScheme:'light'});
    const tokenCSS=':root {--color-text:#eae6d9;--color-surface:#292e29;--admonition-note-bg:#172935;--admonition-note-border:#59c2ff;--admonition-warn-bg:#312820;--admonition-tip-bg:#1e3126;--admonition-error-bg:#3a2324;--admonition-info-bg:#1e2834;--admonition-info-border:#84bfff;}';
    await page.setContent('<!doctype html><html><head><style>'+variablesCSS+'</style><style>'+componentsCSS+'</style><style>'+admonitionsCSS+'</style><style>'+tokenCSS+'</style></head><body>'+fixture+'</body></html>');
    const expected={note:rgb(23,41,53),info:rgb(30,40,52),hint:rgb(30,49,38),success:rgb(30,49,38),caution:rgb(49,40,32),danger:rgb(58,35,36),bug:rgb(58,35,36)};
    for(const [name,surface] of Object.entries(expected)){
      const c=await colorsOf(page.locator('#'+name));assert.equal(c.surface,surface,name);assertReadable(c,name);
    }
    assert.equal((await colorsOf(page.locator('#info'))).border,rgb(132,191,255));
    await page.close();
  }finally{await browser.close();}
});
test('real generated Markata page respects balanced and minimal aesthetics in both schemes',{skip:!process.env.MARKATA_ADMONITION_SITE_URL},async()=>{
  const browser=await chromium.launch({headless:true,args:['--no-sandbox']});
  try{
    for(const scheme of ['dark','light'])for(const aesthetic of ['balanced','minimal']){
      const page=await browser.newPage({colorScheme:scheme,viewport:{width:1100,height:800}});
      // Existing supported preference keys, not injected candidate CSS.
      await page.addInitScript(({scheme,aesthetic})=>{
        localStorage.setItem('color-mode',scheme);
        localStorage.setItem('theme-aesthetic',aesthetic);
      },{scheme,aesthetic});
      const requests=[], failures=[];
      page.on('response',r=>{if(/\.css(?:$|\?)/.test(r.url()))requests.push([r.status(),r.url()]);});
      page.on('requestfailed',r=>failures.push([r.url(),r.failure()?.errorText]));
      page.on('pageerror',error=>failures.push(['pageerror',error.message]));
      await page.goto(process.env.MARKATA_ADMONITION_SITE_URL,{waitUntil:'domcontentloaded'});
      await page.waitForFunction(a=>document.documentElement.dataset.aesthetic===a,aesthetic);
      for(const type of ['note','info','warning','tip','danger']){
        const selector='.admonition.'+type,el=page.locator(selector).first();
        await el.waitFor();await el.scrollIntoViewIfNeeded();
        try{
          await page.waitForFunction(({selector,aesthetic})=>{
            const node=document.querySelector(selector);if(!node)return false;
            const style=getComputedStyle(node);
            return style.getPropertyValue('--admonition-fallback-bg').trim()!==''&&
              (aesthetic==='minimal'?style.backgroundColor==='rgba(0, 0, 0, 0)':style.backgroundColor!=='rgba(0, 0, 0, 0)');
          },{selector,aesthetic},{timeout:12000});
        }catch(error){
          console.log('Generated CSS diagnostics',JSON.stringify({scheme,aesthetic,type,requests,failures,styles:await page.locator('link[rel=stylesheet]').evaluateAll(els=>els.map(e=>[e.href,!!e.sheet]))}));
          throw error;
        }
        const c=await colorsOf(el);
        // Minimal intentionally removes surface fills. Composite the actual
        // ancestor solid background colors rather than treating transparency
        // as black. Balanced must retain the ordinary admonition surface.
        if(aesthetic==='minimal'){
          assert.equal(c.surface,'rgba(0, 0, 0, 0)');
          c.effectiveSurface=await el.evaluate(e=>{
            const canvas=document.createElement('canvas');canvas.width=canvas.height=1;
            const ctx=canvas.getContext('2d');ctx.fillStyle='#fff';ctx.fillRect(0,0,1,1);
            const chain=[];for(let n=e;n;n=n.parentElement)chain.unshift(n);
            for(const n of chain){ctx.fillStyle=getComputedStyle(n).backgroundColor;ctx.fillRect(0,0,1,1);}
            const d=ctx.getImageData(0,0,1,1).data;return 'rgb('+[...d].slice(0,3).join(', ')+')';
          });
        }
        assertReadable({...c,surface:c.effectiveSurface||c.surface},scheme+' '+aesthetic+' actual Markata '+type);
        if(type==='note'){
          console.log('Generated note '+scheme+' '+aesthetic,JSON.stringify({colors:c,requests,failures}));
          if(process.env.SCREENSHOT_DIR){
            fs.mkdirSync(process.env.SCREENSHOT_DIR,{recursive:true});
            await el.screenshot({path:path.join(process.env.SCREENSHOT_DIR,'generated-'+scheme+'-'+aesthetic+'.png')});
          }
        }
      }
      await page.close();
    }
  }finally{await browser.close();}
});
