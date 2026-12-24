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
  };
  const document = {currentScript: null, baseURI: window.location.href, addEventListener() {}};
  const context = {window, document, URL, performance: {now: () => 1000}};
  const instrumented = source.replace(/\}\)\(\);\s*$/, 'window.testAPI = {beginCameraView, advanceCameraView, updateViewCube};\n})();');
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
