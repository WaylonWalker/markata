'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '../pkg/themes/default/static');
const THREE = require(path.join(root, 'assets/vendor/three-r128/three.min.js'));
const source = fs.readFileSync(path.join(root, 'js/md-3d-model.js'), 'utf8');

// Exercise the actual private viewer functions with the shipped Three.js math.
// No WebGL or test-only globals are required in production.
function fixture(reducedMotion = false) {
  const window = {
    location: {href: 'https://example.test/post/'},
    matchMedia: () => ({matches: reducedMotion}),
    addEventListener() {},
  };
  const document = {currentScript: null, baseURI: window.location.href, readyState: 'complete', addEventListener() {}, querySelectorAll: () => []};
  const context = {window, document, URL, performance: {now: () => 1000}};
  const instrumented = source.replace(/\}\)\(\);\s*$/, 'window.testAPI = {beginCameraView, advanceCameraView, updateViewCube, classifyWheel, createInputEvidence, observeWheel, observePointer, resolveNavigationPreference, wheelBinding, navigationLayouts, measureView, fitOrthographic, fitPerspective, readModelResponse, decodedLength};\n})();');
  assert.notEqual(instrumented, source);
  vm.runInNewContext(instrumented, context);
  const camera = new THREE.PerspectiveCamera(35, 1, 0.1, 100);
  const target = new THREE.Vector3(2, 3, 4);
  camera.up.set(0, 0, 1);
  camera.position.copy(target).add(new THREE.Vector3(0, -10, 0));
  camera.lookAt(target);
  const controls = {target, update() {camera.lookAt(target);}};
  const state = {};
  const cube = {style: {}};
  const viewCube = {querySelector: () => cube, querySelectorAll: () => []};
  return {camera, controls, state, cube, viewCube, ...window.testAPI};
}

function near(actual, expected, epsilon = 1e-6) {
  assert.ok(Math.abs(actual - expected) < epsilon, actual + ' differs from ' + expected);
}

test('face snap animates camera and cube from the same pose without changing target or distance', () => {
  const f = fixture();
  const {camera, controls, state} = f;
  const initial = camera.position.clone();
  const target = controls.target.clone();
  f.updateViewCube(f.viewCube, camera, target, THREE);
  const initialCube = f.cube.style.transform;
  f.beginCameraView(state, camera, controls, THREE, 'right');
  near(camera.position.distanceTo(initial), 0);
  assert.ok(state.viewTransition);
  f.advanceCameraView(state, camera, controls, THREE, 1160);
  assert.ok(camera.position.distanceTo(initial) > 0.5);
  assert.ok(camera.position.distanceTo(target.clone().add(new THREE.Vector3(10, 0, 0))) > 0.5);
  near(camera.position.distanceTo(target), 10);
  f.updateViewCube(f.viewCube, camera, target, THREE);
  assert.notEqual(f.cube.style.transform, initialCube);
  f.advanceCameraView(state, camera, controls, THREE, 1320);
  near(camera.position.distanceTo(target.clone().add(new THREE.Vector3(10, 0, 0))), 0);
  near(controls.target.distanceTo(target), 0);
  assert.equal(state.viewTransition, null);
});

test('reduced motion snaps immediately and preserves zoom', () => {
  const f = fixture(true);
  f.camera.zoom = 1.7;
  f.beginCameraView(f.state, f.camera, f.controls, THREE, 'top');
  assert.equal(f.state.viewTransition, null);
  near(f.camera.position.distanceTo(f.controls.target.clone().add(new THREE.Vector3(0, 0, 10))), 0);
  near(f.camera.zoom, 1.7);
  near(f.camera.up.y, 1); // TOP face reads upright in the camera-aligned cube.
});

test('an interrupted snap starts from the current interpolated pose', () => {
  const f = fixture();
  f.beginCameraView(f.state, f.camera, f.controls, THREE, 'right');
  f.advanceCameraView(f.state, f.camera, f.controls, THREE, 1160);
  const current = f.camera.position.clone();
  f.beginCameraView(f.state, f.camera, f.controls, THREE, 'back');
  near(f.camera.position.distanceTo(current), 0);
  f.advanceCameraView(f.state, f.camera, f.controls, THREE, 1320);
  near(f.camera.position.distanceTo(f.controls.target.clone().add(new THREE.Vector3(0, 10, 0))), 0);
});

const plain = (value) => JSON.parse(JSON.stringify(value));
const wheelEvent = (deltaY, extra = {}) => ({deltaY, deltaX: 0, deltaMode: 0, ctrlKey: false, shiftKey: false, timeStamp: 0, ...extra});

test('navigation preference: reader choice, then author default, then auto', () => {
  const f = fixture();
  assert.deepEqual(plain(f.resolveNavigationPreference('blender', 'slicer')), {layout: 'blender', explicit: true});
  assert.deepEqual(plain(f.resolveNavigationPreference('auto', 'slicer')), {layout: 'auto', explicit: true});
  assert.deepEqual(plain(f.resolveNavigationPreference(null, 'onshape')), {layout: 'onshape', explicit: false});
  assert.deepEqual(plain(f.resolveNavigationPreference('maya', 'nonsense')), {layout: 'auto', explicit: false});
  for (const name of ['auto', 'slicer', 'trackpad', 'solidworks', 'fusion', 'onshape', 'blender', 'tinkercad', 'three']) {
    assert.ok(f.navigationLayouts[name], name + ' layout missing');
  }
});

test('every layout binds orbit and a usable wheel; slicer and trackpad orbit with the left button', () => {
  const {navigationLayouts} = fixture();
  for (const [name, layout] of Object.entries(navigationLayouts)) {
    assert.ok(layout.bindings.some((b) => b.action === 'orbit' && !b.wheel && !b.touch), name + ' cannot orbit');
    assert.ok(layout.bindings.some((b) => b.wheel), name + ' has no wheel binding');
  }
  for (const name of ['auto', 'slicer', 'trackpad', 'three']) {
    assert.ok(navigationLayouts[name].bindings.some((b) => b.action === 'orbit' && b.button === 0 && !b.mods.length), name);
  }
  const onshape = navigationLayouts.onshape.bindings;
  assert.equal(onshape.find((b) => b.button === 2 && !b.mods.length).action, 'orbit');
  assert.equal(onshape.find((b) => b.button === 1 && !b.mods.length).action, 'pan');
  const slicer = navigationLayouts.slicer.bindings;
  assert.equal(slicer.find((b) => b.button === 2).action, 'pan');
});

test('trackpad wheel: two-finger scroll pans, pinch (ctrl) zooms; mouse layouts zoom', () => {
  const f = fixture();
  const trackpad = f.navigationLayouts.trackpad.bindings;
  assert.equal(f.wheelBinding(trackpad, wheelEvent(4.5)).action, 'pan');
  assert.equal(f.wheelBinding(trackpad, wheelEvent(3, {shiftKey: true})).action, 'pan');
  assert.equal(f.wheelBinding(trackpad, wheelEvent(-2.25, {ctrlKey: true})).action, 'zoom');
  const solidworks = f.navigationLayouts.solidworks.bindings;
  assert.equal(f.wheelBinding(solidworks, wheelEvent(100)).action, 'zoom');
  assert.equal(f.wheelBinding(solidworks, wheelEvent(-1.5, {ctrlKey: true})).action, 'zoom');
});

test('wheel heuristics separate notched mice, trackpads, and pinch', () => {
  const {classifyWheel} = fixture();
  assert.deepEqual(plain(classifyWheel(wheelEvent(3, {deltaMode: 1}), -Infinity)), {device: 'mouse', weight: 3});
  assert.deepEqual(plain(classifyWheel(wheelEvent(100), -Infinity)), {device: 'mouse', weight: 2});
  assert.deepEqual(plain(classifyWheel(wheelEvent(-120), -Infinity)), {device: 'mouse', weight: 2});
  assert.deepEqual(plain(classifyWheel(wheelEvent(53), -Infinity)), {device: 'mouse', weight: 1});
  assert.deepEqual(plain(classifyWheel(wheelEvent(2.75), -Infinity)), {device: 'trackpad', weight: 2});
  assert.deepEqual(plain(classifyWheel(wheelEvent(0, {deltaX: 6}), -Infinity)), {device: 'trackpad', weight: 3});
  assert.deepEqual(plain(classifyWheel(wheelEvent(-1.4, {ctrlKey: true}), -Infinity)), {device: 'trackpad', weight: 3});
  assert.deepEqual(plain(classifyWheel(wheelEvent(100, {ctrlKey: true}), -Infinity)), {device: null, weight: 0});
  // Shift+wheel on a mouse becomes horizontal scroll; it is not trackpad evidence.
  assert.deepEqual(plain(classifyWheel(wheelEvent(0, {deltaX: 100, shiftKey: true}), -Infinity)), {device: null, weight: 0});
  assert.deepEqual(plain(classifyWheel(wheelEvent(8, {timeStamp: 1000}), 990)), {device: 'trackpad', weight: 2});
  assert.deepEqual(plain(classifyWheel(wheelEvent(8, {timeStamp: 1000}), 500)), {device: 'trackpad', weight: 1});
});

test('input evidence is probabilistic and needs agreement before switching', () => {
  const f = fixture();
  const evidence = f.createInputEvidence({coarse: false, fine: true, hover: true});
  assert.equal(evidence.device, 'mouse');
  assert.equal(f.observeWheel(evidence, wheelEvent(53)), null, 'one ambiguous event is not enough');
  assert.equal(f.observeWheel(evidence, wheelEvent(60, {timeStamp: 300})), 'mouse');
  assert.equal(evidence.confirmed, 'mouse');
  // A trackpad burst overturns the mouse guess only after enough evidence.
  assert.equal(f.observeWheel(evidence, wheelEvent(1.5, {timeStamp: 400})), null);
  assert.equal(f.observeWheel(evidence, wheelEvent(2.5, {timeStamp: 410})), 'trackpad');
  // A pressed middle button proves a wheel mouse.
  assert.equal(f.observePointer(evidence, {pointerType: 'mouse', button: 1, buttons: 4}), 'mouse');
  assert.equal(evidence.middle, true);
  assert.equal(f.observePointer(evidence, {pointerType: 'touch', button: 0, buttons: 1}), 'touch');
  const phone = f.createInputEvidence({coarse: true, fine: false, hover: false});
  assert.equal(phone.device, 'touch');
  // A mouse plugged into a tablet switches the guess back on first use.
  assert.equal(f.observePointer(phone, {pointerType: 'mouse', button: 0, buttons: 1}), 'mouse');
});

// Old behaviour: fit the bounding sphere with a 1.12 margin.
function sphereFill(points, quaternion, aspect, f) {
  const extent = f.measureView(points, quaternion, THREE);
  const box = new THREE.Box3();
  for (let i = 0; i < points.length; i += 3) box.expandByPoint(new THREE.Vector3(points[i], points[i + 1], points[i + 2]));
  const radius = box.getBoundingSphere(new THREE.Sphere()).radius;
  const half = radius * 1.12 * Math.max(1, 1 / aspect);
  return Math.max((extent.maxX - extent.minX) / (2 * half * aspect), (extent.maxY - extent.minY) / (2 * half));
}

function boxPoints(x, y, z) {
  const points = [];
  for (const a of [-x / 2, x / 2]) for (const b of [-y / 2, y / 2]) for (const c of [-z / 2, z / 2]) points.push(a, b, c);
  return new Float32Array(points);
}

function viewQuaternion(direction) {
  const camera = new THREE.OrthographicCamera();
  camera.up.set(0, 0, 1);
  camera.position.set(...direction);
  camera.lookAt(0, 0, 0);
  return camera.quaternion.clone();
}

test('orthographic fit fills at least 80% of the limiting dimension for long parts', () => {
  const f = fixture();
  const points = boxPoints(100, 12, 8);
  for (const [name, direction] of [['front', [0, -1, 0]], ['iso', [-2.1, -2.4, 1.8]], ['top', [0, 0.001, 1]]]) {
    const quaternion = viewQuaternion(direction);
    for (const aspect of [4 / 3, 1, 0.6]) {
      const extent = f.measureView(points, quaternion, THREE);
      const half = f.fitOrthographic(extent, aspect, 0.86);
      const fill = Math.max((extent.maxX - extent.minX) / (2 * half * aspect), (extent.maxY - extent.minY) / (2 * half));
      assert.ok(Math.abs(fill - 0.86) < 1e-6, name + ' ' + aspect + ' fill ' + fill);
      if (aspect > 1 && name !== 'top') assert.ok(fill > sphereFill(points, quaternion, aspect, f) + 0.15, name + ' should beat the sphere fit');
      assert.ok((extent.maxX - extent.minX) <= 2 * half * aspect + 1e-6 && (extent.maxY - extent.minY) <= 2 * half + 1e-6, 'model clipped');
    }
  }
});

test('perspective fit keeps every point inside the frustum at the requested fill', () => {
  const f = fixture();
  const points = boxPoints(80, 20, 30);
  const quaternion = viewQuaternion([-2.1, -2.4, 1.8]);
  const halfFov = THREE.MathUtils.degToRad(35) / 2;
  const aspect = 4 / 3;
  const extent = f.measureView(points, quaternion, THREE);
  const distance = f.fitPerspective(points, quaternion, extent, halfFov, aspect, 0.86, THREE);
  const center = new THREE.Vector3((extent.minX + extent.maxX) / 2, (extent.minY + extent.maxY) / 2, (extent.minZ + extent.maxZ) / 2).applyQuaternion(quaternion);
  const camera = new THREE.PerspectiveCamera(35, aspect, 0.1, 10000);
  camera.quaternion.copy(quaternion);
  camera.position.copy(center).add(new THREE.Vector3(0, 0, distance).applyQuaternion(quaternion));
  camera.updateMatrixWorld();
  let maxNdc = 0;
  for (let i = 0; i < points.length; i += 3) {
    const p = new THREE.Vector3(points[i], points[i + 1], points[i + 2]).project(camera);
    maxNdc = Math.max(maxNdc, Math.abs(p.x), Math.abs(p.y));
  }
  assert.ok(maxNdc <= 0.86 + 1e-6, 'clipped beyond fill: ' + maxNdc);
  assert.ok(maxNdc >= 0.8, 'fit leaves too much margin: ' + maxNdc);
});

function fakeResponse(headers, chunks) {
  let index = 0;
  return {
    headers: {get: (name) => headers[name.toLowerCase()] ?? null},
    body: {getReader: () => ({read: async () => index < chunks.length ? {done: false, value: chunks[index++]} : {done: true}})},
  };
}

test('encoded responses never drive the size badge or a progress percentage', async () => {
  const f = fixture();
  assert.equal(f.decodedLength(fakeResponse({'content-length': '1200'}, [])), 1200);
  assert.equal(f.decodedLength(fakeResponse({'content-length': '1200', 'content-encoding': 'identity'}, [])), 1200);
  assert.equal(f.decodedLength(fakeResponse({'content-length': '300', 'content-encoding': 'gzip'}, [])), 0);
  assert.equal(f.decodedLength(fakeResponse({'content-length': '300', 'content-encoding': 'br'}, [])), 0);
  // Cross-origin responses hide Content-Encoding: once bytes outgrow the
  // advertised length, progress turns indeterminate instead of passing 100%.
  const totals = [];
  const buffer = await f.readModelResponse(
    fakeResponse({'content-length': '300'}, [new Uint8Array(200), new Uint8Array(200), new Uint8Array(200)]),
    (received, total) => totals.push([received, total]),
  );
  assert.equal(buffer.byteLength, 600);
  assert.deepEqual(plain(totals), [[200, 300], [400, 0], [600, 0]]);
});

test('a format download cap stops streaming before buffering past the limit', async () => {
  const f = fixture();
  let reads = 0, cancelled = false, bodyCancelled = false;
  const streaming = (headers, size, count) => ({
    headers: {get: (name) => headers[name.toLowerCase()] ?? null},
    body: {
      cancel: async () => { bodyCancelled = true; },
      getReader: () => ({
        read: async () => (reads++ < count ? {done: false, value: new Uint8Array(size)} : {done: true}),
        cancel: async () => { cancelled = true; },
      }),
    },
  });
  // An advertised length over the cap is refused without reading the body.
  await assert.rejects(f.readModelResponse(streaming({'content-length': '1000'}, 100, 10), () => {}, 500), /larger than/);
  assert.equal(reads, 0);
  assert.ok(bodyCancelled);
  // A missing or hidden length stops at the first chunk past the cap.
  await assert.rejects(f.readModelResponse(streaming({}, 100, 1000), () => {}, 500), /larger than/);
  assert.equal(reads, 6);
  assert.ok(cancelled);
  reads = 0;
  const ok = await f.readModelResponse(streaming({}, 100, 5), () => {}, 500);
  assert.equal(ok.byteLength, 500);
});
