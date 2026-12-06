'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const vendor = path.join(__dirname, '../pkg/themes/default/static/assets/vendor/three-r128');

test('bundled 3MF loader parses compressed core models, colored parts, and assembly transforms', async () => {
  const browser = await chromium.launch({headless:true,args:['--no-sandbox']});
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.setContent('<!doctype html><title>Offline 3MF loader proof</title>');
    for (const name of ['three.min.js','fflate.min.js','3MFLoader.js']) {
      await page.addScriptTag({path:path.join(vendor,name)});
    }
    const result = await page.evaluate(() => {
      const model = `<?xml version="1.0" encoding="UTF-8"?>
<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02">
  <resources>
    <basematerials id="1"><base name="Blue" displaycolor="#3366CC"/></basematerials>
    <object id="2" type="model" pid="1" pindex="0">
      <mesh>
        <vertices><vertex x="0" y="0" z="0"/><vertex x="10" y="0" z="0"/><vertex x="0" y="8" z="0"/><vertex x="0" y="0" z="6"/></vertices>
        <triangles><triangle v1="0" v2="2" v3="1"/><triangle v1="0" v2="1" v3="3"/><triangle v1="1" v2="2" v3="3"/><triangle v1="2" v2="0" v3="3"/></triangles>
      </mesh>
    </object>
    <object id="3" type="model"><components>
      <component objectid="2"/>
      <component objectid="2" transform="1 0 0 0 1 0 0 0 1 25 0 0"/>
    </components></object>
  </resources>
  <build><item objectid="3"/></build>
</model>`;
      const relationships = `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel" Target="/3D/3dmodel.model"/></Relationships>`;
      const types = `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/></Types>`;
      const zip = fflate.zipSync({
        '[Content_Types].xml': fflate.strToU8(types),
        '_rels/.rels': fflate.strToU8(relationships),
        '3D/3dmodel.model': fflate.strToU8(model),
      }, {level:6});
      const scene = new THREE.ThreeMFLoader().parse(zip.buffer.slice(zip.byteOffset, zip.byteOffset+zip.byteLength));
      const meshes = [];
      scene.traverse(object => {
        if (object.isMesh) meshes.push({color:object.material.color.getHexString(), vertices:object.geometry.attributes.position.count});
      });
      const bounds = new THREE.Box3().setFromObject(scene);
      return {meshes, min:bounds.min.toArray(), max:bounds.max.toArray(), children:scene.children.length};
    });
    assert.equal(result.children,1);
    assert.equal(result.meshes.length,2);
    assert.ok(result.meshes.every(mesh=>mesh.vertices===12));
    assert.ok(result.meshes.every(mesh=>mesh.color==='3366cc'));
    assert.deepEqual(result.min,[0,0,0]);
    assert.deepEqual(result.max,[35,8,6]);
    assert.deepEqual(errors,[]);
  } finally {await browser.close();}
});
