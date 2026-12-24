'use strict';
// Exercises the shipped bounded 3MF package reader with Node's native
// DecompressionStream, Blob, and TextDecoder (the same web APIs browsers use).
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const fixtures = require('./md-3mf-fixtures.cjs');

const root = path.join(__dirname, '../pkg/themes/default/static');
const vendor = path.join(root, 'assets/vendor/three-r128');
const reader = fs.readFileSync(path.join(vendor, 'markata-3mf-package.js'), 'utf8');

function loadReader() {
  const context = {TextDecoder, Blob, DecompressionStream, Uint8Array, Uint32Array, DataView, Error, Object, Set};
  context.globalThis = context;
  vm.runInNewContext(reader, context);
  return context.Markata3MFPackage;
}

const arrayBuffer = (buffer) => buffer.buffer.slice(buffer.byteOffset, buffer.byteOffset + buffer.byteLength);

test('reads deflated and stored entries into a null-prototype map', async () => {
  const {unpack} = loadReader();
  for (const store of [false, true]) {
    const zip = fixtures.makeZip({'_rels/.rels': 'rels', '3D/3dmodel.model': '<model/>'}, {store});
    const files = await unpack(arrayBuffer(zip));
    assert.equal(Object.getPrototypeOf(files), null);
    assert.equal(new TextDecoder().decode(files['3D/3dmodel.model']), '<model/>');
  }
});

test('inflates only included entries and lets include reject a package first', async () => {
  const {unpack} = loadReader();
  const zip = fixtures.bambuProject({gcode: true, png: fixtures.tinyPNG()});
  const files = await unpack(arrayBuffer(zip), {include: (name) => /^(?:_rels\/\.rels|3D\/.+)$/i.test(name)});
  assert.deepEqual(Object.keys(files).sort(), ['3D/3dmodel.model', '3D/Objects/object_1.model', '3D/Objects/object_2.model', '3D/_rels/3dmodel.model.rels', '_rels/.rels']);
  await assert.rejects(unpack(arrayBuffer(zip), {include(name) {
    if (/^Metadata\/plate_\d+\.gcode$/i.test(name)) throw new Error('sliced');
    return true;
  }}), /sliced/);
});

test('rejects malformed, oversized, unsafe, duplicate, corrupt, and overlapping archives', async () => {
  const {unpack, limits} = loadReader();
  const valid = fixtures.makeZip({'_rels/.rels': 'rels', '3D/3dmodel.model': '<model/>'});
  const malformed = Buffer.from(valid);
  malformed.writeUInt16LE(0xffff, malformed.length - 12); // directory size
  const oversized = Buffer.from(valid);
  const directory = oversized.readUInt32LE(oversized.length - 6);
  oversized.writeUInt32LE(0xffffffff, directory + 24); // declared expanded size
  const corrupt = Buffer.from(valid);
  corrupt.writeUInt32LE((corrupt.readUInt32LE(directory + 16) ^ 1) >>> 0, directory + 16); // central CRC
  const overlap = Buffer.from(valid);
  const secondCentral = directory + 46 + Buffer.byteLength('_rels/.rels');
  overlap.writeUInt32LE(0, secondCentral + 42); // second entry points at the first
  const cases = {
    malformed, oversized, corrupt, overlap,
    truncated: valid.subarray(0, 20),
    parent: fixtures.makeZip({'_rels/.rels': 'r', '../escape': 'bad'}),
    absolute: fixtures.makeZip({'_rels/.rels': 'r', '/3D/3dmodel.model': 'bad'}),
    backslash: fixtures.makeZip({'_rels/.rels': 'r', '3D\\3dmodel.model': 'bad'}),
    prototype: fixtures.makeZip({'_rels/.rels': 'r', '__proto__/x': 'bad'}),
    duplicate: fixtures.makeZip({'_rels/.rels': 'r', '3D/a.model': 'a', '3d/A.model': 'b'}),
    missingRels: fixtures.makeZip({'3D/3dmodel.model': '<model/>'}),
  };
  for (const [name, archive] of Object.entries(cases)) {
    await assert.rejects(unpack(arrayBuffer(archive)), /Invalid 3MF package/, name);
  }
  assert.ok(limits.entry <= limits.expanded && limits.compressed > 0);
});

test('browser registry and Go classifier enable the same model formats', () => {
  const viewer = fs.readFileSync(path.join(root, 'js/md-3d-model.js'), 'utf8');
  const registry = viewer.slice(viewer.indexOf('const modelAdapters'), viewer.indexOf(']);', viewer.indexOf('const modelAdapters')));
  const formats = [...registry.matchAll(/\['([a-z0-9]+)', \{/g)].map(match => match[1]);
  assert.deepEqual(formats, ['stl', '3mf']);
  const go = fs.readFileSync(path.join(__dirname, '../pkg/plugins/md_video.go'), 'utf8');
  for (const format of formats) assert.match(go, new RegExp('case "\\.' + format + '":'));
  for (const name of ['markata-3mf-package.js', '3MFLoader.js']) {
    assert.ok(fs.existsSync(path.join(vendor, name)), name);
    assert.match(registry, new RegExp(name.replace('.', '\\.')));
  }
});
