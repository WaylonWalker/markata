'use strict';
// 3MF adapter proofs in Chromium: the bundled loader (colours, assemblies,
// Bambu Production extension parts), the viewer (authored colours on screen,
// lazy loading only on 3MF pages, sliced print jobs left alone), and the
// standalone renderer's asset selection.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const fixtures = require('./md-3mf-fixtures.cjs');

const repo = path.join(__dirname, '..');
const assets = path.join(repo, 'pkg/themes/default/static');
const vendor = path.join(assets, 'assets/vendor/three-r128');
const proof = process.env.MODEL_VIEWER_PROOF_DIR || path.join(repo, 'docs-site/_site/.screenshots/model-viewer');
fs.mkdirSync(proof, {recursive: true});
const origin = 'http://markata.test';
const threeMFAssets = ['markata-3mf-package.js', '3MFLoader.js'];
const launch = () => chromium.launch({headless: true, executablePath: process.env.CHROMIUM_EXECUTABLE || undefined,
  args: ['--no-sandbox', '--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader']});

function render(markdown, args = []) {
  return execFileSync('go', ['run', './cmd/markata-go', 'render', ...args], {cwd: repo, input: markdown, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024});
}

const cycle = fixtures.corePackage(fixtures.model(
  '<object id="1" type="model"><components><component objectid="2"/></components></object>' +
  '<object id="2" type="model"><components><component objectid="1"/></components></object>', '<item objectid="1"/>'));
const missingPart = fixtures.corePackage(fixtures.model(
  '<object id="1" type="model"><components><component xmlns:p="http://schemas.microsoft.com/3dmanufacturing/production/2015/06" p:path="/3D/Objects/missing.model" objectid="1"/></components></object>',
  '<item objectid="1"/>'));

test('bundled 3MF loader keeps authored colours, assembly transforms, and Bambu p:path parts', async () => {
  const browser = await launch();
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.setContent('<!doctype html><title>Offline 3MF loader proof</title>');
    for (const name of ['three.min.js', ...threeMFAssets]) await page.addScriptTag({path: path.join(vendor, name)});
    const parse = (zip) => page.evaluate(async (base64) => {
      try {
        const bytes = Uint8Array.from(atob(base64), c => c.charCodeAt(0));
        const files = await Markata3MFPackage.unpack(bytes.buffer);
        const scene = new THREE.ThreeMFLoader().parse(files);
        scene.updateMatrixWorld(true);
        const meshes = [];
        scene.traverse(object => {
          if (!object.isMesh) return;
          const material = object.material;
          const colors = object.geometry.attributes.color;
          meshes.push({
            // 3MF colours are sRGB; the loader stores linear values for sRGB output.
            linear: material.color.getHexString(),
            srgb: material.color.clone().convertLinearToSRGB().getHexString(),
            vertex: colors ? new THREE.Color(colors.getX(0), colors.getY(0), colors.getZ(0)).convertLinearToSRGB().getHexString() : null,
            themed: !!material.userData.markataDefaultMaterial,
            vertices: object.geometry.attributes.position.count,
          });
        });
        const bounds = new THREE.Box3().setFromObject(scene);
        return {meshes, min: bounds.min.toArray().map(Math.round), max: bounds.max.toArray().map(Math.round), children: scene.children.length};
      } catch (error) { return {error: error.message}; }
    }, zip.toString('base64'));

    // The #2257 regression: getHexString() is linear, so compare in sRGB.
    const blue = await parse(fixtures.blueComponents());
    assert.equal(blue.children, 1);
    assert.equal(blue.meshes.length, 2);
    assert.ok(blue.meshes.every(mesh => mesh.vertices === 12));
    assert.ok(blue.meshes.every(mesh => mesh.srgb === '3366cc' && mesh.linear !== '3366cc'), JSON.stringify(blue.meshes));
    assert.deepEqual([blue.min, blue.max], [[0, 0, 0], [35, 8, 6]]);

    const colored = await parse(fixtures.coloredAssembly());
    assert.equal(colored.children, 2, 'two build items');
    assert.deepEqual(colored.meshes.map(m => m.srgb === 'cc3333' ? 'red' : m.vertex), ['red', '33aa44', '33aa44']);
    assert.ok(colored.meshes.every(mesh => !mesh.themed));
    assert.deepEqual([colored.min, colored.max], [[0, 0, 0], [50, 20, 16]]);

    // Root object id 1 (a 1 mm cube) collides with sub-model ids and is unused.
    const bambu = await parse(fixtures.bambuProject({png: fixtures.tinyPNG()}));
    assert.equal(bambu.error, undefined);
    assert.equal(bambu.children, 2);
    assert.deepEqual(bambu.meshes.map(mesh => mesh.vertices), [8, 8, 8], 'three indexed boxes');
    assert.ok(bambu.meshes.every(mesh => mesh.themed), 'uncoloured parts take the theme colour');
    assert.deepEqual([bambu.min, bambu.max], [[90, 90, 0], [146, 110, 22]]);

    const plain = await parse(fixtures.plainPart());
    assert.ok(plain.meshes.length === 1 && plain.meshes[0].themed);
    assert.match((await parse(cycle)).error, /cycle/);
    assert.match((await parse(missingPart)).error, /missing model part/);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

// Model pixels are classified by hue so lighting changes do not matter.
async function measureColors(page, locator, file) {
  const style = await page.addStyleTag({content: '.md-3d-model-view-cube,.md-3d-model-actions,.md-3d-model-chip,.md-3d-model-hint{visibility:hidden!important}'});
  const shot = await locator.screenshot({path: file});
  await style.evaluate(node => node.remove());
  return page.evaluate(async (b64) => {
    const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode();
    const c = document.createElement('canvas'); c.width = img.width; c.height = img.height;
    const g = c.getContext('2d'); g.drawImage(img, 0, 0);
    const d = g.getImageData(0, 0, c.width, c.height).data;
    const counts = {red: 0, green: 0, blue: 0};
    for (let i = 0; i < d.length; i += 4) {
      const [r, gr, b] = [d[i], d[i + 1], d[i + 2]];
      if (r - Math.max(gr, b) > 50) counts.red++;
      else if (gr - Math.max(r, b) > 40) counts.green++;
      else if (b - r > 30 && b > 120) counts.blue++;
    }
    return counts;
  }, shot.toString('base64'));
}

test('3MF widgets render authored colours, assemblies, and Bambu projects; loaders load only on 3MF pages', async () => {
  const markup = render([
    '![Coloured assembly](/assets/models/colored.3mf)',
    '![Bambu project](/assets/models/bambu.3mf)',
    '![Plain part](/assets/models/plain.3mf)',
    '![Sliced plate](/assets/models/plate.gcode.3mf)',
  ].join('\n\n'));
  const stlMarkup = render('![Bracket](/assets/models/part.stl)');
  const models = {
    '/assets/models/colored.3mf': fixtures.coloredAssembly(),
    '/assets/models/bambu.3mf': fixtures.bambuProject({png: fixtures.tinyPNG()}),
    '/assets/models/plain.3mf': fixtures.plainPart(),
    '/assets/models/part.stl': 'solid p\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 20 0 0\nvertex 0 10 0\nendloop\nendfacet\nendsolid p\n',
  };
  const browser = await launch();
  try {
    const page = await browser.newPage({viewport: {width: 1100, height: 900}});
    const errors = [];
    const scripts = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.route('**/*', async route => {
      const url = new URL(route.request().url());
      if (url.pathname === '/post/' || url.pathname === '/stl/') {
        const body = url.pathname === '/post/' ? markup : stlMarkup;
        return route.fulfill({contentType: 'text/html', body: '<!doctype html><html><head><link rel="stylesheet" href="/css/variables.css"><link rel="stylesheet" href="/css/main.css"><style>.post-content{width:100%;max-width:900px;margin:auto}</style></head><body><article class="post-content">' + body + '</article><script src="/js/md-3d-model.js"></script></body></html>'});
      }
      if (models[url.pathname]) return route.fulfill({contentType: 'application/octet-stream', body: models[url.pathname]});
      if (url.pathname.startsWith('/assets/vendor/')) scripts.push(path.basename(url.pathname));
      const file = path.join(assets, url.pathname.slice(1));
      if (file.startsWith(assets + path.sep) && fs.existsSync(file) && fs.statSync(file).isFile()) return route.fulfill({path: file});
      return route.fulfill({status: 404, body: ''});
    });

    await page.goto(origin + '/stl/');
    await page.locator('.md-3d-model-trigger').click();
    await page.locator('.md-3d-model-fit:enabled').waitFor({timeout: 15000});
    assert.ok(scripts.includes('STLLoader.js'));
    assert.ok(!scripts.some(name => threeMFAssets.includes(name)), 'STL pages never load 3MF assets: ' + scripts);

    scripts.length = 0;
    await page.goto(origin + '/post/');
    const widgets = page.locator('[data-markata-model][data-model-format="3mf"]');
    assert.equal(await widgets.count(), 3);
    assert.equal(await page.locator('img[src="/assets/models/plate.gcode.3mf"]').count(), 1, 'sliced print job stays an image');
    assert.match(await widgets.first().locator('.md-3d-model-badge').innerText(), /3D · 3MF/);
    assert.equal(await widgets.first().locator('.md-3d-model-download').innerText(), 'Download 3MF');
    assert.deepEqual(scripts, [], 'no viewer scripts before selection');

    const results = {};
    for (const [index, name] of ['colored', 'bambu', 'plain'].entries()) {
      const widget = widgets.nth(index);
      await widget.locator('.md-3d-model-trigger').click();
      await widget.locator('.md-3d-model-fit:enabled').waitFor({timeout: 15000});
      await page.waitForTimeout(400);
      results[name] = await measureColors(page, widget.locator('.md-3d-model-stage'), path.join(proof, '3mf-' + name + '.png'));
      await widget.locator('.md-3d-model-close').click();
    }
    assert.deepEqual(scripts.filter(name => threeMFAssets.includes(name)), threeMFAssets, 'each 3MF asset loads once, in order');
    assert.ok(results.colored.red > 500 && results.colored.green > 200, 'authored colours: ' + JSON.stringify(results.colored));
    for (const name of ['bambu', 'plain']) {
      assert.ok(results[name].blue > 500 && results[name].red < 20 && results[name].green < 20, name + ' uses the theme colour: ' + JSON.stringify(results[name]));
    }
    await page.screenshot({path: path.join(proof, '3mf-page.png'), fullPage: true});
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});

test('standalone render selects only the loaders for formats present and works inline', async () => {
  const ids = (markdown) => JSON.parse(render(markdown, ['--json'])).assets.map(asset => asset.id).filter(id => id.startsWith('assets/vendor/'));
  const prefix = 'assets/vendor/three-r128/';
  const shared = ['three.min.js', 'OrbitControls.js', 'BufferGeometryUtils.js'].map(name => prefix + name);
  assert.deepEqual(ids('![Part](/a.3mf)'), [...shared, ...threeMFAssets.map(name => prefix + name)]);
  assert.deepEqual(ids('![Part](/a.stl)'), [...shared, prefix + 'STLLoader.js']);
  assert.deepEqual(ids('![Plate](/a.gcode.3mf)'), []);

  const inline = JSON.parse(render('![Coloured](/assets/models/colored.3mf)', ['--json', '--inline-assets']));
  const browser = await launch();
  try {
    const page = await browser.newPage({viewport: {width: 900, height: 800}});
    const errors = [];
    const requests = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.route('**/*', async route => {
      const url = new URL(route.request().url());
      requests.push(url.pathname);
      if (url.pathname === '/doc/') {
        return route.fulfill({contentType: 'text/html', body: '<!doctype html><html><head>' + inline.head_html + '</head><body><article class="post-content">' + inline.html + '</article>' + inline.body_end_html + '</body></html>'});
      }
      if (url.pathname === '/assets/models/colored.3mf') return route.fulfill({contentType: 'application/octet-stream', body: fixtures.coloredAssembly()});
      return route.fulfill({status: 404, body: ''});
    });
    await page.goto(origin + '/doc/');
    await page.locator('.md-3d-model-trigger').click();
    await page.locator('.md-3d-model-fit:enabled').waitFor({timeout: 15000});
    assert.ok(!requests.some(name => name.startsWith('/assets/vendor/')), 'inline assets need no script fetches: ' + requests);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});
