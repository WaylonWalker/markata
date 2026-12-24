'use strict';
// Tiny, programmatically built 3MF fixtures for the model viewer tests. Every
// mesh is generated here; no third-party model files are vendored.
const {deflateRawSync, crc32} = require('node:zlib');

const coreNS = 'http://schemas.microsoft.com/3dmanufacturing/core/2015/02';
const materialNS = 'http://schemas.microsoft.com/3dmanufacturing/material/2015/02';
const productionNS = 'http://schemas.microsoft.com/3dmanufacturing/production/2015/06';
const modelRel = 'http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel';
const thumbnailRel = 'http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail';

const contentTypes = '<?xml version="1.0" encoding="UTF-8"?>\n<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">' +
  '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>' +
  '<Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>' +
  '<Default Extension="png" ContentType="image/png"/></Types>';

function relationships(targets) {
  return '<?xml version="1.0" encoding="UTF-8"?>\n<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">' +
    targets.map(([type, target], i) => `<Relationship Id="rel${i}" Type="${type}" Target="${target}"/>`).join('') +
    '</Relationships>';
}

// makeZip writes a deflated ZIP with exact local and central headers.
function makeZip(files, {store = false} = {}) {
  const locals = [], centrals = [];
  let offset = 0;
  for (const [name, content] of Object.entries(files)) {
    const filename = Buffer.from(name), input = Buffer.isBuffer(content) ? content : Buffer.from(content);
    const data = store ? input : deflateRawSync(input);
    const method = store ? 0 : 8;
    const local = Buffer.alloc(30), central = Buffer.alloc(46), crc = crc32(input);
    local.writeUInt32LE(0x04034b50); local.writeUInt16LE(20, 4); local.writeUInt16LE(method, 8);
    local.writeUInt32LE(crc, 14); local.writeUInt32LE(data.length, 18); local.writeUInt32LE(input.length, 22);
    local.writeUInt16LE(filename.length, 26);
    central.writeUInt32LE(0x02014b50); central.writeUInt16LE(20, 4); central.writeUInt16LE(20, 6); central.writeUInt16LE(method, 10);
    central.writeUInt32LE(crc, 16); central.writeUInt32LE(data.length, 20); central.writeUInt32LE(input.length, 24);
    central.writeUInt16LE(filename.length, 28); central.writeUInt32LE(offset, 42);
    locals.push(local, filename, data); centrals.push(central, filename);
    offset += local.length + filename.length + data.length;
  }
  const directory = Buffer.concat(centrals), end = Buffer.alloc(22);
  const count = Object.keys(files).length;
  end.writeUInt32LE(0x06054b50); end.writeUInt16LE(count, 8); end.writeUInt16LE(count, 10);
  end.writeUInt32LE(directory.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, directory, end]);
}

// A closed axis-aligned box as 3MF <vertices>/<triangles>. `attrs(i)` adds
// per-triangle property attributes.
function boxMesh([x, y, z], [w, d, h], attrs = () => '') {
  const v = [[x,y,z],[x+w,y,z],[x+w,y+d,z],[x,y+d,z],[x,y,z+h],[x+w,y,z+h],[x+w,y+d,z+h],[x,y+d,z+h]];
  const t = [[0,2,1],[0,3,2],[4,5,6],[4,6,7],[0,1,5],[0,5,4],[1,2,6],[1,6,5],[2,3,7],[2,7,6],[3,0,4],[3,4,7]];
  return '<mesh><vertices>' + v.map(p => `<vertex x="${p[0]}" y="${p[1]}" z="${p[2]}"/>`).join('') +
    '</vertices><triangles>' + t.map((tri, i) => `<triangle v1="${tri[0]}" v2="${tri[1]}" v3="${tri[2]}"${attrs(i)}/>`).join('') +
    '</triangles></mesh>';
}

function model(resources, build, namespaces = '') {
  return `<?xml version="1.0" encoding="UTF-8"?>\n<model unit="millimeter" xml:lang="en-US" xmlns="${coreNS}"${namespaces}>` +
    `<resources>${resources}</resources><build>${build}</build></model>`;
}

function corePackage(rootModel, extra = {}) {
  return makeZip({
    '[Content_Types].xml': contentTypes,
    '_rels/.rels': relationships([[modelRel, '/3D/3dmodel.model']]),
    '3D/3dmodel.model': rootModel,
    ...extra,
  });
}

// Base material red body plus a colour-group green block: authored colours.
function coloredAssembly() {
  return corePackage(model(
    '<basematerials id="1"><base name="Red PLA" displaycolor="#CC3333"/><base name="Blue PLA" displaycolor="#3366CCFF"/></basematerials>' +
    `<m:colorgroup id="5"><m:color color="#33AA44"/></m:colorgroup>` +
    `<object id="2" type="model" pid="1" pindex="0">${boxMesh([0,0,0],[30,20,6])}</object>` +
    `<object id="3" type="model" pid="5" pindex="0">${boxMesh([0,0,0],[10,10,10])}</object>` +
    '<object id="4" type="model"><components><component objectid="2"/>' +
    '<component objectid="3" transform="1 0 0 0 1 0 0 0 1 10 5 6"/></components></object>',
    '<item objectid="4"/><item objectid="3" transform="1 0 0 0 1 0 0 0 1 40 0 0"/>',
    ` xmlns:m="${materialNS}"`,
  ));
}

// The PR #2257 regression fixture: one base-material part placed twice.
function blueComponents() {
  return corePackage(model(
    '<basematerials id="1"><base name="Blue" displaycolor="#3366CC"/></basematerials>' +
    '<object id="2" type="model" pid="1" pindex="0"><mesh><vertices><vertex x="0" y="0" z="0"/><vertex x="10" y="0" z="0"/>' +
    '<vertex x="0" y="8" z="0"/><vertex x="0" y="0" z="6"/></vertices><triangles><triangle v1="0" v2="2" v3="1"/>' +
    '<triangle v1="0" v2="1" v3="3"/><triangle v1="1" v2="2" v3="3"/><triangle v1="2" v2="0" v3="3"/></triangles></mesh></object>' +
    '<object id="3" type="model"><components><component objectid="2"/>' +
    '<component objectid="2" transform="1 0 0 0 1 0 0 0 1 25 0 0"/></components></object>',
    '<item objectid="3"/>',
  ));
}

// Uncoloured parts take the themed --md-model-color.
function plainPart() {
  return corePackage(model(`<object id="1" type="model">${boxMesh([0,0,0],[40,20,10])}</object>`, '<item objectid="1"/>'));
}

// Shaped like a Bambu Studio / OrcaSlicer project: a root model whose objects
// are Production extension components pointing at 3D/Objects/*.model parts,
// with colliding object ids across parts, plate renders, and slicer configs.
function bambuProject({gcode = false, png} = {}) {
  const ns = ` xmlns:p="${productionNS}" xmlns:BambuStudio="http://schemas.bambulab.com/package/2021" requiredextensions="p"`;
  const uuid = (n) => `p:UUID="0000000${n}-61cb-4c03-9d28-80fed5dfa1dc"`;
  const root = `<?xml version="1.0" encoding="UTF-8"?>\n<model unit="millimeter" xml:lang="en-US" xmlns="${coreNS}"${ns}>` +
    '<metadata name="Application">BambuStudio-01.10.00.00</metadata><metadata name="BambuStudio:3mfVersion">1</metadata><resources>' +
    `<object id="2" ${uuid(1)} type="model"><components><component p:path="/3D/Objects/object_1.model" objectid="1" ${uuid(2)} transform="1 0 0 0 1 0 0 0 1 0 0 0"/></components></object>` +
    `<object id="4" ${uuid(3)} type="model"><components><component p:path="/3D/Objects/object_2.model" objectid="1" ${uuid(4)} transform="1 0 0 0 1 0 0 0 1 0 0 0"/>` +
    `<component p:path="/3D/Objects/object_2.model" objectid="3" ${uuid(5)} transform="1 0 0 0 1 0 0 0 1 0 0 12"/></components></object>` +
    `<object id="1" ${uuid(6)} type="model">${boxMesh([0,0,0],[1,1,1])}</object>` +
    `</resources><build ${uuid(7)}><item objectid="2" ${uuid(8)} transform="1 0 0 0 1 0 0 0 1 100 100 2" printable="1"/>` +
    `<item objectid="4" ${uuid(9)} transform="1 0 0 0 1 0 0 0 1 140 100 4" printable="1"/></build></model>`;
  const part = (resources) => `<?xml version="1.0" encoding="UTF-8"?>\n<model unit="millimeter" xml:lang="en-US" xmlns="${coreNS}"${ns}>` +
    `<metadata name="BambuStudio:3mfVersion">1</metadata><resources>${resources}</resources><build/></model>`;
  const files = {
    '[Content_Types].xml': contentTypes,
    '_rels/.rels': relationships([[modelRel, '/3D/3dmodel.model'], [thumbnailRel, '/Metadata/plate_1.png']]),
    '3D/3dmodel.model': root,
    '3D/_rels/3dmodel.model.rels': relationships([[modelRel, '/3D/Objects/object_1.model'], [modelRel, '/3D/Objects/object_2.model']]),
    // Object id 1 exists in the root and in both sub-models.
    '3D/Objects/object_1.model': part(`<object id="1" ${uuid(10)} type="model">${boxMesh([-10,-10,-2],[20,20,4])}</object>`),
    '3D/Objects/object_2.model': part(`<object id="1" ${uuid(11)} type="model">${boxMesh([-6,-6,-4],[12,12,8])}</object>` +
      `<object id="3" ${uuid(12)} type="model">${boxMesh([-3,-3,0],[6,6,6])}</object>`),
    'Metadata/model_settings.config': '<?xml version="1.0" encoding="UTF-8"?>\n<config><object id="2"><metadata key="extruder" value="1"/></object></config>',
    'Metadata/project_settings.config': '{"filament_colour":["#FFFFFF"]}',
  };
  if (png) files['Metadata/plate_1.png'] = png;
  if (gcode) files['Metadata/plate_1.gcode'] = '; HEADER_BLOCK_START\nG28\n';
  return makeZip(files);
}

// A minimal valid 2x2 PNG, built without image libraries.
function tinyPNG([r, g, b] = [51, 102, 204]) {
  const chunk = (type, data) => {
    const out = Buffer.alloc(12 + data.length);
    out.writeUInt32BE(data.length, 0); out.write(type, 4, 'ascii'); data.copy(out, 8);
    out.writeUInt32BE(crc32(Buffer.concat([Buffer.from(type, 'ascii'), data])), 8 + data.length);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(2, 0); header.writeUInt32BE(2, 4); header[8] = 8; header[9] = 2;
  const row = Buffer.from([0, r, g, b, r, g, b]);
  const {deflateSync} = require('node:zlib');
  return Buffer.concat([Buffer.from([137,80,78,71,13,10,26,10]), chunk('IHDR', header),
    chunk('IDAT', deflateSync(Buffer.concat([row, row]))), chunk('IEND', Buffer.alloc(0))]);
}

module.exports = {makeZip, relationships, model, corePackage, coloredAssembly, blueComponents, plainPart, bambuProject, tinyPNG, boxMesh, modelRel};
