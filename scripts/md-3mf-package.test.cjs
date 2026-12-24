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

test('rejects declared sizes deflate cannot produce before allocating them', async () => {
  const {unpack} = loadReader();
  const zip = fixtures.makeZip({'_rels/.rels': 'rels', '3D/3dmodel.model': '<model/>'});
  const directory = zip.readUInt32LE(zip.length - 6);
  const second = directory + 46 + Buffer.byteLength('_rels/.rels');
  const compressed = zip.readUInt32LE(second + 20);
  const offset = zip.readUInt32LE(second + 42);
  // A few-byte entry claiming the full 128 MiB entry budget (and the
  // matching local header, so only the ratio check can catch it).
  const lie = Buffer.from(zip);
  lie.writeUInt32LE(128 * 1024 * 1024, second + 24);
  lie.writeUInt32LE(128 * 1024 * 1024, offset + 22);
  assert.ok(lie.length < 1024);
  const started = process.memoryUsage().arrayBuffers;
  await assert.rejects(unpack(arrayBuffer(lie)), /entry metadata/);
  assert.ok(process.memoryUsage().arrayBuffers - started < 16 * 1024 * 1024, 'no declared-size allocation');
  // The largest legal ratio is still accepted metadata.
  const legal = Buffer.from(zip);
  legal.writeUInt32LE(compressed * 1032 + 64, second + 24);
  legal.writeUInt32LE(compressed * 1032 + 64, offset + 22);
  await assert.rejects(unpack(arrayBuffer(legal)), /inflated size mismatch/);
});

test('rejects an oversized central directory and a ZIP64 locator', async () => {
  const {unpack, limits} = loadReader();
  assert.equal(limits.entries, 4096);
  assert.equal(limits.compressed, 128 * 1024 * 1024);
  assert.equal(limits.directory, 4 * 1024 * 1024);
  const zip = fixtures.makeZip({'_rels/.rels': 'rels'});
  const directory = zip.readUInt32LE(zip.length - 6);
  const locator = Buffer.alloc(20);
  locator.writeUInt32LE(0x07064b50);
  // Insert the locator between the directory and the end record and grow the
  // declared directory so the bounds still line up.
  const withLocator = Buffer.concat([zip.subarray(0, zip.length - 22), locator, zip.subarray(zip.length - 22)]);
  withLocator.writeUInt32LE(withLocator.readUInt32LE(withLocator.length - 10) + 20, withLocator.length - 10);
  await assert.rejects(unpack(arrayBuffer(withLocator)), /ZIP64/);
  const huge = Buffer.from(zip);
  huge.writeUInt32LE(limits.directory + 1, huge.length - 10);
  await assert.rejects(unpack(arrayBuffer(huge)), /oversized directory/);
  assert.ok(directory > 0);
});
