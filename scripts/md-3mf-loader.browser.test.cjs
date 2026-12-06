'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {deflateRawSync, crc32} = require('node:zlib');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const vendor = path.join(__dirname, '../pkg/themes/default/static/assets/vendor/three-r128');

function makeZip(files) {
  const locals=[], centrals=[];
  let offset=0;
  for (const [name,text] of Object.entries(files)) {
    const filename=Buffer.from(name), input=Buffer.from(text), data=deflateRawSync(input);
    const local=Buffer.alloc(30), central=Buffer.alloc(46), crc=crc32(input);
    local.writeUInt32LE(0x04034b50); local.writeUInt16LE(20,4); local.writeUInt16LE(8,8);
    local.writeUInt32LE(crc,14); local.writeUInt32LE(data.length,18); local.writeUInt32LE(input.length,22);
    local.writeUInt16LE(filename.length,26);
    central.writeUInt32LE(0x02014b50); central.writeUInt16LE(20,4); central.writeUInt16LE(20,6); central.writeUInt16LE(8,10);
    central.writeUInt32LE(crc,16); central.writeUInt32LE(data.length,20); central.writeUInt32LE(input.length,24);
    central.writeUInt16LE(filename.length,28); central.writeUInt32LE(offset,42);
    locals.push(local,filename,data); centrals.push(central,filename);
    offset+=local.length+filename.length+data.length;
  }
  const directory=Buffer.concat(centrals), end=Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50); end.writeUInt16LE(Object.keys(files).length,8); end.writeUInt16LE(Object.keys(files).length,10);
  end.writeUInt32LE(directory.length,12); end.writeUInt32LE(offset,16);
  return Buffer.concat([...locals,directory,end]);
}
test('bundled 3MF loader parses compressed core models, colored parts, and assembly transforms', async () => {
  const browser = await chromium.launch({headless:true,args:['--no-sandbox']});
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.setContent('<!doctype html><title>Offline 3MF loader proof</title>');
    for (const name of ['three.min.js','markata-3mf-package.js','3MFLoader.js']) {
      await page.addScriptTag({path:path.join(vendor,name)});
    }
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
    const zip = makeZip({'[Content_Types].xml':types,'_rels/.rels':relationships,'3D/3dmodel.model':model});
    const result = await page.evaluate(async base64 => {
      const bytes=Uint8Array.from(atob(base64),c=>c.charCodeAt(0));
      const files=await Markata3MFPackage.unpack(bytes.buffer);
      const scene = new THREE.ThreeMFLoader().parse(files);
      const meshes = [];
      scene.traverse(object => {
        if (object.isMesh) meshes.push({color:object.material.color.getHexString(), vertices:object.geometry.attributes.position.count});
      });
      const bounds = new THREE.Box3().setFromObject(scene);
      return {meshes, min:bounds.min.toArray(), max:bounds.max.toArray(), children:scene.children.length};
    }, zip.toString('base64'));
    assert.equal(result.children,1);
    assert.equal(result.meshes.length,2);
    assert.ok(result.meshes.every(mesh=>mesh.vertices===12));
    assert.ok(result.meshes.every(mesh=>mesh.color==='3366cc'));
    assert.deepEqual(result.min,[0,0,0]);
    assert.deepEqual(result.max,[35,8,6]);
    assert.deepEqual(errors,[]);
    const malformed=Buffer.from(zip);
    malformed.writeUInt16LE(0xffff,malformed.length-12);
    const oversized=Buffer.from(zip), directoryOffset=oversized.readUInt32LE(oversized.length-6);
    oversized.writeUInt32LE(0xffffffff,directoryOffset+24);
    const unsafe=makeZip({'_rels/.rels':relationships,'../escape':'bad'});
    for(const archive of [malformed,oversized,unsafe,zip.subarray(0,20)]) {
      assert.equal(await page.evaluate(async base64=>{
        try {
          await Markata3MFPackage.unpack(Uint8Array.from(atob(base64),c=>c.charCodeAt(0)).buffer);
          return false;
        } catch {return true;}
      },archive.toString('base64')),true);
    }
  } finally {await browser.close();}
});
