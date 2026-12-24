(function () {
  if (window.__markataSTLViewerInstalled) return;
  window.__markataSTLViewerInstalled = true;

  const currentScript = document.currentScript;
  const assetBase = currentScript && currentScript.src
    ? new URL('../assets/vendor/three-r128/', currentScript.src).href
    : new URL('/assets/vendor/three-r128/', document.baseURI).href;
  const viewerSelector = '[data-markata-model], [data-markata-stl-model]';
  // Only registered formats may select loaders. Never load a script named by markup.
  // Loaders are bundled names under assets/vendor/three-r128/, loaded in order.
  const modelAdapters = new Map([
    ['stl', {
      loaders: ['STLLoader.js'],
      ready: (three) => !!three.STLLoader,
      createModel: createSTLModel,
      prepareURL: (source) => source.searchParams.set('markata_stl', '1'),
    }],
    ['3mf', {
      loaders: ['markata-3mf-package.js', '3MFLoader.js'],
      // Matches Markata3MFPackage.limits.compressed and the Go build limit;
      // the download stops here instead of buffering a larger file.
      maxBytes: 128 * 1024 * 1024,
      ready: (three) => !!three.ThreeMFLoader && !!window.Markata3MFPackage,
      createModel: create3MFModel,
      prepareURL: (source) => source.searchParams.set('markata_3mf', '1'),
    }],
  ]);
  function getModelAdapter(widget) {
    const format = widget.dataset.modelFormat ||
      (widget.hasAttribute('data-markata-stl-model') ? 'stl' : '');
    const adapter = modelAdapters.get(format);
    if (!adapter) throw new Error('Unsupported 3D model format');
    return adapter;
  }
  const activeViewers = new WeakMap();
  const enhancedWidgets = new WeakSet();
  const dependenciesPromises = new Map();
  const modelSizes = new Map();
  const shownHints = new Set();
  // WebGL contexts are scarce. Opening another viewer returns the oldest to its poster.
  const maxLiveViewers = 2;
  const liveViewers = [];
  const layoutStorageKey = 'markata:3d-nav-layout';
  const hintStorageKey = 'markata:3d-hints';
  // Fraction of the limiting viewport dimension the fitted model fills.
  const fitFill = 0.86;
  const defaultModelColor = '#8fb3df';
  let sharedDependenciesPromise;
  let inputEvidence;
  let themeWatcher;
  let lastPointerType = 'mouse';
  // The reader's explicit layout for this page, kept even when storage is blocked.
  let readerLayout = null;
  const probedSizes = new Set();
  let colorContext;
  const cameraViews = {
    // Home matches the Dropper poster pose: front-left-top.
    iso: { direction: [-2.1, -2.4, 1.8], up: [0, 0, 1] },
    front: { direction: [0, -1, 0], up: [0, 0, 1] },
    back: { direction: [0, 1, 0], up: [0, 0, 1] },
    left: { direction: [-1, 0, 0], up: [0, 0, 1] },
    right: { direction: [1, 0, 0], up: [0, 0, 1] },
    top: { direction: [0, 0, 1], up: [0, 1, 0] },
    bottom: { direction: [0, 0, -1], up: [0, -1, 0] },
    'iso-front-left-top': { direction: [-1, -1, 1], up: [0, 0, 1] },
    'iso-front-right-top': { direction: [1, -1, 1], up: [0, 0, 1] },
    'iso-back-left-top': { direction: [-1, 1, 1], up: [0, 0, 1] },
    'iso-back-right-top': { direction: [1, 1, 1], up: [0, 0, 1] },
    'iso-front-left-bottom': { direction: [-1, -1, -1], up: [0, 0, 1] },
    'iso-front-right-bottom': { direction: [1, -1, -1], up: [0, 0, 1] },
    'iso-back-left-bottom': { direction: [-1, 1, -1], up: [0, 0, 1] },
    'iso-back-right-bottom': { direction: [1, 1, -1], up: [0, 0, 1] },
  };
  const viewShortcuts = { 0: 'iso', 1: 'front', 2: 'top', 3: 'right', 4: 'back', 5: 'left', 6: 'bottom' };

  const actionLabels = { orbit: 'Orbit', pan: 'Pan', zoom: 'Zoom' };
  const mouse = (action, button, mods, chord) => ({ action, button, mods, chord, label: actionLabels[action] });
  const wheel = (action, mods, chord) => ({ action, wheel: true, mods, chord, label: actionLabels[action] });
  const touch = (action, chord) => ({ action, touch: true, chord, label: actionLabels[action] });
  const wheelZoom = wheel('zoom', [], 'Wheel');
  // Touch always uses OrbitControls: one finger orbits, two fingers pinch and pan.
  const touchBindings = [touch('orbit', '1 finger'), touch('zoom', 'Pinch'), touch('pan', '2 fingers')];
  const navigationLayouts = {
    // Auto resolves to the mouse table, or to the trackpad table once a
    // trackpad or touch screen is detected. It never changes an explicit choice.
    auto: { label: 'Auto (detect)', bindings: [
      mouse('orbit', 0, [], 'Drag'),
      mouse('pan', 0, ['any-nav-mod'], 'Shift/Ctrl+drag'),
      mouse('pan', 2, [], 'Right-drag'),
      mouse('orbit', 1, [], 'MMB'),
      mouse('pan', 1, ['shift'], 'Shift+MMB'),
      mouse('zoom', 1, ['ctrl'], 'Ctrl/Cmd+MMB'),
      wheelZoom,
    ] },
    slicer: { label: 'Slicer (Prusa, Bambu, Orca)', bindings: [
      mouse('orbit', 0, [], 'LMB'),
      mouse('pan', 2, [], 'RMB'),
      mouse('pan', 1, [], 'MMB'),
      wheelZoom,
    ] },
    trackpad: { label: 'Trackpad / Touch', bindings: [
      mouse('orbit', 0, [], 'Drag'),
      mouse('pan', 0, ['shift'], 'Shift+drag'),
      mouse('pan', 2, [], 'Right-drag'),
      wheel('zoom', ['ctrl'], 'Pinch / Ctrl+scroll'),
      wheel('pan', [], 'Two-finger scroll'),
      ...touchBindings,
    ] },
    solidworks: { label: 'SolidWorks', bindings: [
      mouse('orbit', 1, [], 'MMB'),
      mouse('pan', 1, ['ctrl'], 'Ctrl/Cmd+MMB'),
      mouse('zoom', 1, ['shift'], 'Shift+MMB'),
      wheelZoom,
    ] },
    fusion: { label: 'Fusion', bindings: [
      mouse('pan', 1, [], 'MMB'),
      mouse('orbit', 1, ['shift'], 'Shift+MMB'),
      mouse('zoom', 1, ['ctrl', 'shift'], 'Ctrl+Shift+MMB'),
      wheelZoom,
    ] },
    onshape: { label: 'Onshape', bindings: [
      mouse('orbit', 2, [], 'RMB'),
      mouse('pan', 1, [], 'MMB'),
      mouse('pan', 2, ['ctrl'], 'Ctrl/Cmd+RMB'),
      wheelZoom,
    ] },
    blender: { label: 'Blender', bindings: [
      mouse('orbit', 1, [], 'MMB'),
      mouse('pan', 1, ['shift'], 'Shift+MMB'),
      mouse('zoom', 1, ['ctrl'], 'Ctrl/Cmd+MMB'),
      wheelZoom,
    ] },
    tinkercad: { label: 'Tinkercad', bindings: [
      mouse('pan', 1, [], 'MMB'),
      mouse('orbit', 2, [], 'RMB'),
      mouse('zoom', 1, ['ctrl', 'shift'], 'Ctrl+Shift+MMB'),
      wheelZoom,
    ] },
    three: { label: 'Web / Three.js', bindings: [
      mouse('orbit', 0, [], 'LMB'),
      mouse('pan', 0, ['any-nav-mod'], 'Ctrl/Shift+LMB'),
      mouse('zoom', 1, [], 'MMB'),
      mouse('pan', 2, [], 'RMB'),
      wheelZoom,
    ] },
  };

  function readStorage(storage, key) {
    try { return window[storage].getItem(key); } catch { return null; }
  }

  function writeStorage(storage, key, value) {
    try { window[storage].setItem(key, value); } catch { /* Keep in-memory state only. */ }
  }

  function savedNavigationLayout() {
    return readerLayout || readStorage('localStorage', layoutStorageKey);
  }

  // Reader choice wins, then the author's frontmatter/config default, then auto.
  function resolveNavigationPreference(saved, authored) {
    if (navigationLayouts[saved]) return { layout: saved, explicit: true };
    if (navigationLayouts[authored]) return { layout: authored, explicit: false };
    return { layout: 'auto', explicit: false };
  }

  function mediaMatches(query) {
    try { return !!window.matchMedia(query).matches; } catch { return false; }
  }

  // Device detection is probabilistic. Media queries give the first guess;
  // pointer and wheel events add evidence. A positive score means trackpad.
  function createInputEvidence(media) {
    const touchOnly = media.coarse && !media.fine;
    return { device: touchOnly ? 'touch' : 'mouse', score: 0, confirmed: null, middle: false, lastWheel: -Infinity };
  }

  function classifyWheel(event, previousTime) {
    const dx = Math.abs(event.deltaX || 0);
    const dy = Math.abs(event.deltaY || 0);
    if (event.deltaMode === 1 || event.deltaMode === 2) return { device: 'mouse', weight: 3 };
    // Trackpad pinch arrives as ctrl+wheel with small or fractional deltas.
    if (event.ctrlKey) {
      return dy && (!Number.isInteger(event.deltaY) || dy < 40) ? { device: 'trackpad', weight: 3 } : { device: null, weight: 0 };
    }
    if (dx && !event.shiftKey) return { device: 'trackpad', weight: 3 };
    if (!dy) return { device: null, weight: 0 };
    if (!Number.isInteger(event.deltaY)) return { device: 'trackpad', weight: 2 };
    if (dy >= 50) return { device: 'mouse', weight: dy % 100 === 0 || dy % 120 === 0 ? 2 : 1 };
    const dense = event.timeStamp - previousTime < 40;
    return { device: 'trackpad', weight: dense ? 2 : 1 };
  }

  // Returns the newly confirmed device, or null when nothing changed.
  function settleEvidence(evidence) {
    const before = evidence.device;
    if (evidence.score >= 2) evidence.device = 'trackpad';
    else if (evidence.score <= -2) evidence.device = 'mouse';
    const confirmed = Math.abs(evidence.score) >= 2 ? evidence.device : evidence.confirmed;
    const changed = confirmed !== evidence.confirmed || before !== evidence.device;
    evidence.confirmed = confirmed;
    return changed ? evidence.device : null;
  }

  function observeWheel(evidence, event) {
    const { device, weight } = classifyWheel(event, evidence.lastWheel);
    evidence.lastWheel = event.timeStamp;
    if (!device) return null;
    evidence.score = Math.max(-6, Math.min(6, evidence.score + (device === 'trackpad' ? weight : -weight)));
    return settleEvidence(evidence);
  }

  function observePointer(evidence, event) {
    if (event.pointerType === 'touch') {
      const changed = evidence.device !== 'touch';
      evidence.device = 'touch';
      evidence.confirmed = 'touch';
      return changed ? 'touch' : null;
    }
    if (event.pointerType !== 'mouse') return null;
    const wasTouch = evidence.device === 'touch';
    if (wasTouch) {
      evidence.device = 'mouse';
      evidence.confirmed = null;
    }
    // Only a pressed middle button proves a wheel mouse exists.
    if (event.button === 1 || (event.buttons & 4)) {
      evidence.middle = true;
      evidence.score = Math.min(evidence.score, -3);
    }
    return settleEvidence(evidence) || (wasTouch ? evidence.device : null);
  }

  function getInputEvidence() {
    if (!inputEvidence) {
      inputEvidence = createInputEvidence({
        coarse: mediaMatches('(pointer: coarse)'),
        fine: mediaMatches('(any-pointer: fine)'),
        hover: mediaMatches('(any-hover: hover)'),
      });
    }
    return inputEvidence;
  }

  function activeBindings(state) {
    if (state.navLayout === 'auto' && getInputEvidence().device !== 'mouse') return navigationLayouts.trackpad.bindings;
    return navigationLayouts[state.navLayout].bindings;
  }

  function modifiersFor(event) {
    return {
      ctrl: event.ctrlKey || event.metaKey,
      shift: event.shiftKey,
      alt: event.altKey,
    };
  }

  function bindingMatchesModifiers(binding, modifiers) {
    const required = binding.mods || [];
    if (required.includes('any-nav-mod')) return (modifiers.ctrl || modifiers.shift) && !modifiers.alt;
    return Boolean(modifiers.ctrl) === required.includes('ctrl')
      && Boolean(modifiers.shift) === required.includes('shift')
      && Boolean(modifiers.alt) === required.includes('alt');
  }

  function wheelBinding(bindings, event) {
    const wheels = bindings.filter((binding) => binding.wheel);
    const modifiers = modifiersFor(event);
    return wheels.find((binding) => bindingMatchesModifiers(binding, modifiers))
      || (modifiers.ctrl ? wheelZoom : null)
      || wheels.find((binding) => !binding.mods.length)
      || wheelZoom;
  }

  function renderNavigation(widget, state) {
    const select = widget.querySelector('[data-markata-nav-layout]');
    const host = widget.querySelector('[data-markata-nav-bindings]');
    const layout = navigationLayouts[state.navLayout];
    if (!select || !host || !layout) return;
    const device = getInputEvidence().device;
    select.value = state.navLayout;
    if (state.viewer) state.viewer.dataset.navDevice = device;
    host.replaceChildren();
    const rows = activeBindings(state).slice();
    if (device === 'touch' && !rows.some((binding) => binding.touch)) rows.push(...touchBindings);
    if (state.navLayout === 'auto') {
      rows.unshift({ note: true, chord: 'Auto', label: device === 'mouse' ? 'Mouse detected' : device === 'touch' ? 'Touch detected' : 'Trackpad detected' });
    }
    for (const binding of rows) {
      const row = document.createElement('span');
      row.className = 'md-3d-model-binding';
      if (binding.action) row.dataset.action = binding.action;
      row.setAttribute('role', 'listitem');
      const hasModifier = (binding.mods || []).some((modifier) => ['ctrl', 'shift', 'alt', 'any-nav-mod'].includes(modifier));
      const active = state.activeBinding === binding
        || (!state.activeBinding && hasModifier && !binding.wheel && bindingMatchesModifiers(binding, state.modifiers));
      if (active) row.classList.add('is-active');
      row.setAttribute('aria-current', String(active));
      const chord = document.createElement('kbd');
      chord.textContent = binding.chord;
      const action = document.createElement('b');
      action.textContent = binding.label;
      row.append(chord, action);
      host.append(row);
    }
  }

  function rotateCameraBy(camera, controls, THREE, dx, dy) {
    const target = controls.target;
    const offset = camera.position.clone().sub(target);
    const rotate = (rotation) => {
      offset.applyQuaternion(rotation);
      camera.up.applyQuaternion(rotation).normalize();
      camera.quaternion.premultiply(rotation);
    };
    const yaw = new THREE.Quaternion().setFromAxisAngle(camera.up.clone().normalize(), -dx * 0.009);
    rotate(yaw);
    const right = new THREE.Vector3(1, 0, 0).applyQuaternion(camera.quaternion).normalize();
    const pitch = new THREE.Quaternion().setFromAxisAngle(right, dy * 0.009);
    rotate(pitch);
    camera.position.copy(target).add(offset);
    camera.lookAt(target);
    controls.update();
  }

  // Interpolate the camera's orientation on a sphere around the orbit target,
  // not the model geometry. Both viewport and cube use the same frame pose.
  function beginCameraView(state, camera, controls, THREE, name) {
    const view = cameraViews[name];
    if (!view) return;
    const target = controls.target.clone();
    const distance = Math.max(camera.position.distanceTo(target), 0.01);
    const destination = camera.clone();
    destination.up.set(...view.up);
    destination.position.copy(target).add(new THREE.Vector3(...view.direction).normalize().multiplyScalar(distance));
    destination.lookAt(target);
    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    state.viewTransition = {
      start: performance.now(),
      duration: reducedMotion ? 0 : 320,
      from: camera.quaternion.clone(),
      to: destination.quaternion.clone(),
      up: destination.up.clone(),
      target,
      distance,
    };
    advanceCameraView(state, camera, controls, THREE, performance.now());
    if (state.requestRender) state.requestRender();
  }

  function advanceCameraView(state, camera, controls, THREE, now) {
    const transition = state.viewTransition;
    if (!transition) return false;
    const t = transition.duration ? Math.max(0, Math.min(1, (now - transition.start) / transition.duration)) : 1;
    const eased = t * t * (3 - 2 * t);
    camera.quaternion.copy(transition.from).slerp(transition.to, eased);
    camera.position.copy(transition.target).add(
      new THREE.Vector3(0, 0, transition.distance).applyQuaternion(camera.quaternion),
    );
    camera.up.set(0, 1, 0).applyQuaternion(camera.quaternion);
    if (t === 1) {
      camera.up.copy(transition.up);
      state.viewTransition = null;
      controls.update();
    }
    return true;
  }

  function updateViewCube(viewCube, camera, target, THREE) {
    if (!viewCube) return;
    const direction = camera.position.clone().sub(target).normalize();
    const inverse = camera.quaternion.clone().invert();
    // CSS cube axes: right = +X, down = -Z, front = -Y.
    // Express these axes in camera space; CSS screen Y increases downward.
    // A matrix avoids Euler wraparound and pole jumps during view snaps.
    const axes = [
      new THREE.Vector3(1, 0, 0),
      new THREE.Vector3(0, 0, -1),
      new THREE.Vector3(0, -1, 0),
    ].map((axis) => axis.applyQuaternion(inverse));
    const cube = viewCube.querySelector('[data-markata-view-cube]');
    if (cube) {
      const matrix = axes.flatMap((axis) => [axis.x, -axis.y, axis.z, 0]);
      cube.style.transform = 'matrix3d(' + [...matrix, 0, 0, 0, 1].join(',') + ')';
    }

    let activeView = null;
    for (const [name, view] of Object.entries(cameraViews)) {
      if (direction.dot(new THREE.Vector3(...view.direction).normalize()) > 0.9995) {
        activeView = name;
        break;
      }
    }
    for (const button of viewCube.querySelectorAll('[data-markata-camera-view]')) {
      button.setAttribute('aria-pressed', String(button.dataset.markataCameraView === activeView));
    }
  }

  // Extent of world points in camera space for a camera orientation.
  function measureView(points, quaternion, THREE) {
    const inverse = quaternion.clone().invert();
    const point = new THREE.Vector3();
    const extent = { minX: Infinity, maxX: -Infinity, minY: Infinity, maxY: -Infinity, minZ: Infinity, maxZ: -Infinity };
    for (let i = 0; i < points.length; i += 3) {
      point.set(points[i], points[i + 1], points[i + 2]).applyQuaternion(inverse);
      if (point.x < extent.minX) extent.minX = point.x;
      if (point.x > extent.maxX) extent.maxX = point.x;
      if (point.y < extent.minY) extent.minY = point.y;
      if (point.y > extent.maxY) extent.maxY = point.y;
      if (point.z < extent.minZ) extent.minZ = point.z;
      if (point.z > extent.maxZ) extent.maxZ = point.z;
    }
    return extent;
  }

  // Half height of an orthographic frustum that shows the projected extent at
  // `fill` of the limiting viewport dimension.
  function fitOrthographic(extent, aspect, fill) {
    const width = Math.max(extent.maxX - extent.minX, 1e-6);
    const height = Math.max(extent.maxY - extent.minY, 1e-6);
    return Math.max(height / 2, width / 2 / Math.max(aspect, 0.01)) / fill;
  }

  // Camera distance from the extent centre that keeps every projected point
  // inside `fill` of a perspective frustum.
  function fitPerspective(points, quaternion, extent, halfVerticalFov, aspect, fill, THREE) {
    const tanV = Math.tan(halfVerticalFov) * fill;
    const tanH = Math.tan(halfVerticalFov) * Math.max(aspect, 0.01) * fill;
    const cx = (extent.minX + extent.maxX) / 2;
    const cy = (extent.minY + extent.maxY) / 2;
    const cz = (extent.minZ + extent.maxZ) / 2;
    const inverse = quaternion.clone().invert();
    const point = new THREE.Vector3();
    let distance = 0;
    for (let i = 0; i < points.length; i += 3) {
      point.set(points[i], points[i + 1], points[i + 2]).applyQuaternion(inverse);
      const z = point.z - cz;
      distance = Math.max(distance, z + Math.abs(point.x - cx) / tanH, z + Math.abs(point.y - cy) / tanV);
    }
    return distance;
  }

  // World-space vertex positions used for framing. Large meshes are sampled.
  function collectFramePoints(object, THREE, limit = 120000) {
    const meshes = [];
    let total = 0;
    object.updateMatrixWorld(true);
    object.traverse((child) => {
      const position = child.isMesh && child.geometry && child.geometry.attributes.position;
      if (position) {
        meshes.push([child, position]);
        total += position.count;
      }
    });
    const stride = Math.max(1, Math.ceil(total / limit));
    const points = [];
    const point = new THREE.Vector3();
    for (const [mesh, position] of meshes) {
      for (let i = 0; i < position.count; i += stride) {
        point.fromBufferAttribute(position, i).applyMatrix4(mesh.matrixWorld);
        points.push(point.x, point.y, point.z);
      }
    }
    return new Float32Array(points);
  }

  function zoomCameraBy(camera, controls, delta) {
    const factor = Math.exp(delta * 0.0025);
    if (camera.isOrthographicCamera) {
      camera.zoom = Math.max(controls.minZoom, Math.min(controls.maxZoom, camera.zoom / factor));
      camera.updateProjectionMatrix();
    } else {
      const offset = camera.position.clone().sub(controls.target);
      const distance = Math.max(controls.minDistance, Math.min(controls.maxDistance, offset.length() * factor));
      offset.setLength(distance);
      camera.position.copy(controls.target).add(offset);
    }
    controls.update();
  }

  function panCameraBy(element, camera, controls, THREE, dx, dy) {
    const height = Math.max(element.clientHeight, 1);
    const distance = camera.position.distanceTo(controls.target);
    const unitsPerPixel = camera.isOrthographicCamera
      ? (camera.top - camera.bottom) / Math.max(camera.zoom, 0.01) / height
      : (2 * distance * Math.tan(camera.fov * Math.PI / 360)) / height;
    const right = new THREE.Vector3(1, 0, 0).applyQuaternion(camera.quaternion);
    const up = new THREE.Vector3(0, 1, 0).applyQuaternion(camera.quaternion);
    const shift = right.multiplyScalar(-dx * unitsPerPixel).addScaledVector(up, dy * unitsPerPixel);
    camera.position.add(shift);
    controls.target.add(shift);
    controls.update();
  }

  function hintSeen(id) {
    if (shownHints.has(id)) return true;
    try {
      const seen = JSON.parse(readStorage('sessionStorage', hintStorageKey) || '[]');
      if (Array.isArray(seen) && seen.includes(id)) {
        shownHints.add(id);
        return true;
      }
    } catch { /* Ignore malformed session state. */ }
    return false;
  }

  // Tips are polite, dismissible, never modal, and shown at most once per session.
  function showHint(state, id, message, layouts = []) {
    const box = state.hint;
    if (!box || state.closed || hintSeen(id)) return;
    shownHints.add(id);
    writeStorage('sessionStorage', hintStorageKey, JSON.stringify([...shownHints]));
    const text = document.createElement('span');
    text.textContent = message;
    const parts = [text];
    for (const name of layouts) {
      const button = document.createElement('button');
      button.type = 'button';
      button.dataset.markataHintLayout = name;
      button.textContent = 'Use ' + navigationLayouts[name].label.replace(/ \(.*\)$/, '');
      parts.push(button);
    }
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'md-3d-model-hint-close';
    close.setAttribute('aria-label', 'Dismiss tip');
    close.textContent = '×';
    parts.push(close);
    box.dataset.hint = id;
    box.replaceChildren(...parts);
    window.clearTimeout(state.hintTimer);
    state.hintTimer = window.setTimeout(() => hideHint(state), 12000);
  }

  function hideHint(state) {
    window.clearTimeout(state.hintTimer);
    if (!state.hint) return;
    state.hint.replaceChildren();
    delete state.hint.dataset.hint;
  }

  function showChip(state, message) {
    if (!state.chip) return;
    state.chip.textContent = message;
    state.chip.classList.add('is-visible');
    window.clearTimeout(state.chipTimer);
    state.chipTimer = window.setTimeout(() => state.chip.classList.remove('is-visible'), 1600);
  }

  function orbitChord(state) {
    const orbit = activeBindings(state).find((binding) => binding.action === 'orbit' && !binding.wheel && !binding.touch);
    if (!orbit) return 'another button';
    return orbit.chord.replace('MMB', 'the middle button').replace('RMB', 'the right button').replace('LMB', 'the left button');
  }

  // Pointer engagement gates wheel and touch input so the page keeps
  // scrolling until the reader clicks, taps, or opens full screen. Releasing
  // also releases the keyboard.
  function setEngaged(state, engaged) {
    if (state.closed) return;
    state.engaged = engaged;
    if (state.viewer) state.viewer.dataset.engaged = String(engaged);
    if (state.controls) state.controls.enabled = engaged;
    if (state.renderer) state.renderer.domElement.style.touchAction = engaged ? 'none' : 'pan-y';
    if (engaged) {
      window.clearTimeout(state.leaveTimer);
      setKeysEngaged(state, true);
    }
  }

  // Esc, focus leaving, blur, and scrolling offscreen release pointer and keys.
  function releaseViewer(state) {
    setEngaged(state, false);
    setKeysEngaged(state, false);
  }

  // Keyboard focus captures viewer keys only; the wheel still needs a click.
  function setKeysEngaged(state, engaged) {
    if (state.closed) return;
    state.keysEngaged = engaged;
    if (state.viewer) state.viewer.dataset.keysEngaged = String(engaged);
  }

  function focusMount(state, keys) {
    state.ignoreFocus = !keys;
    state.mount.focus({ preventScroll: true });
    state.ignoreFocus = false;
  }

  function onDeviceChange(state, device) {
    for (const widget of liveViewers) {
      const other = activeViewers.get(widget);
      if (other) renderNavigation(widget, other);
    }
    if (state.navLayout !== 'auto') return;
    if (device === 'mouse' && getInputEvidence().middle === false) {
      showHint(state, 'wheel-mouse', 'Mouse detected: drag or middle-drag orbits, Shift+middle-drag pans, the wheel zooms.');
    } else if (device === 'trackpad') {
      showHint(state, 'trackpad', 'Trackpad detected: drag to orbit, Shift+drag or two-finger scroll to pan, pinch to zoom.');
    }
  }

  function bindCADNavigation(element, widget, state, camera, controls, THREE) {
    let drag = null;
    let tap = null;
    const evidence = getInputEvidence();
    const getBinding = (event) => activeBindings(state).find((binding) => (
      !binding.wheel && !binding.touch && binding.button === event.button && bindingMatchesModifiers(binding, modifiersFor(event))
    ));
    const noteDevice = (device) => { if (device) onDeviceChange(state, device); };
    const onPointerMove = (event) => {
      if (tap && tap.pointerId === event.pointerId && Math.hypot(event.clientX - tap.x, event.clientY - tap.y) > 12) {
        tap = null;
        if (!state.engaged) showChip(state, 'Tap to interact · swipe to scroll');
      }
      if (!drag || drag.pointerId !== event.pointerId) return;
      if (drag.hint) {
        // An unbound left-drag under a middle/right-button layout earns one tip.
        if (Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 12) return;
        drag = null;
        showHint(state, 'lmb-orbit', 'This layout orbits with ' + orbitChord(state) + '. Drag to orbit with:', ['slicer', 'trackpad']);
        return;
      }
      const dx = event.clientX - drag.x;
      const dy = event.clientY - drag.y;
      drag.x = event.clientX;
      drag.y = event.clientY;
      event.preventDefault();
      event.stopImmediatePropagation();
      if (drag.action === 'orbit') {
        // Match CAD navigation: dragging down orbits the camera upward.
        rotateCameraBy(camera, controls, THREE, dx, -dy);
      } else if (drag.action === 'pan') {
        panCameraBy(element, camera, controls, THREE, dx, dy);
      } else if (drag.action === 'zoom') {
        zoomCameraBy(camera, controls, dy);
      }
      state.requestRender();
    };
    const onPointerDown = (event) => {
      noteDevice(observePointer(evidence, event));
      if (event.pointerType === 'touch') {
        // OrbitControls handles engaged touch; a tap engages the viewer.
        if (!state.engaged) tap = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, time: event.timeStamp };
        return;
      }
      state.viewTransition = null;
      event.preventDefault();
      event.stopImmediatePropagation();
      setEngaged(state, true);
      focusMount(state, true);
      if (state.navLayout === 'three' && event.button === 1) {
        showHint(state, 'mmb-web', 'Middle button found. CAD layouts orbit with it:', ['solidworks', 'blender']);
      }
      const binding = getBinding(event);
      if (!binding) {
        if (event.button === 0 && !event.ctrlKey && !event.shiftKey && !event.altKey && !event.metaKey) {
          drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, action: null, hint: true };
        }
        return;
      }
      drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, action: binding.action };
      element.setPointerCapture(event.pointerId);
      state.activeBinding = binding;
      renderNavigation(widget, state);
    };
    const onPointerUp = (event) => {
      if (tap && tap.pointerId === event.pointerId) {
        const quick = event.type === 'pointerup' && event.timeStamp - tap.time < 500;
        tap = null;
        if (quick && !state.engaged) {
          setEngaged(state, true);
          focusMount(state, true);
        }
      }
      if (drag?.pointerId !== event.pointerId) return;
      drag = null;
      state.activeBinding = null;
      renderNavigation(widget, state);
    };
    const onWheel = (event) => {
      // OrbitControls never sees the wheel; this viewer owns zoom and the gate.
      event.stopImmediatePropagation();
      noteDevice(observeWheel(evidence, event));
      if (!state.engaged && !event.ctrlKey) {
        showChip(state, 'Click to interact · Ctrl+scroll to zoom');
        return;
      }
      event.preventDefault();
      state.viewTransition = null;
      const binding = wheelBinding(activeBindings(state), event);
      const scale = event.deltaMode === 1 ? 33 : event.deltaMode === 2 ? 400 : 1;
      if (binding.action === 'pan') {
        panCameraBy(element, camera, controls, THREE, -event.deltaX * scale, -event.deltaY * scale);
      } else {
        const pinch = event.ctrlKey && Math.abs(event.deltaY) < 40;
        zoomCameraBy(camera, controls, event.deltaY * scale * (pinch ? 4 : 1));
      }
      state.activeBinding = binding;
      renderNavigation(widget, state);
      state.requestRender();
      window.clearTimeout(state.wheelTimer);
      state.wheelTimer = window.setTimeout(() => {
        state.activeBinding = null;
        renderNavigation(widget, state);
      }, 260);
    };
    const updateModifiers = (event) => {
      state.modifiers = modifiersFor(event);
      if (!state.activeBinding) renderNavigation(widget, state);
    };
    const clearNavigation = () => {
      if (drag && element.hasPointerCapture(drag.pointerId)) element.releasePointerCapture(drag.pointerId);
      drag = null;
      tap = null;
      state.activeBinding = null;
      state.modifiers = { ctrl: false, shift: false, alt: false };
      window.clearTimeout(state.wheelTimer);
      releaseViewer(state);
      renderNavigation(widget, state);
    };
    const onLeave = (event) => {
      window.clearTimeout(state.leaveTimer);
      // Touch fires pointerleave after every pointerup; only a mouse can wander off.
      if (drag || event.pointerType === 'touch') return;
      state.leaveTimer = window.setTimeout(() => { if (!drag && !isFullscreen(state)) setEngaged(state, false); }, 1000);
    };
    const onEnter = () => window.clearTimeout(state.leaveTimer);
    const stageBox = state.stageBox;
    element.addEventListener('pointerdown', onPointerDown, true);
    element.addEventListener('pointermove', onPointerMove, true);
    element.addEventListener('wheel', onWheel, { capture: true, passive: false });
    element.addEventListener('contextmenu', onContextMenu, true);
    stageBox.addEventListener('pointerleave', onLeave);
    stageBox.addEventListener('pointerenter', onEnter);
    window.addEventListener('pointerup', onPointerUp, true);
    window.addEventListener('pointercancel', onPointerUp, true);
    window.addEventListener('keydown', updateModifiers, true);
    window.addEventListener('keyup', updateModifiers, true);
    window.addEventListener('blur', clearNavigation);
    return () => {
      element.removeEventListener('pointerdown', onPointerDown, true);
      element.removeEventListener('pointermove', onPointerMove, true);
      element.removeEventListener('wheel', onWheel, true);
      element.removeEventListener('contextmenu', onContextMenu, true);
      stageBox.removeEventListener('pointerleave', onLeave);
      stageBox.removeEventListener('pointerenter', onEnter);
      window.removeEventListener('pointerup', onPointerUp, true);
      window.removeEventListener('pointercancel', onPointerUp, true);
      window.removeEventListener('keydown', updateModifiers, true);
      window.removeEventListener('keyup', updateModifiers, true);
      window.removeEventListener('blur', clearNavigation);
      window.clearTimeout(state.wheelTimer);
      window.clearTimeout(state.leaveTimer);
    };

    function onContextMenu(event) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }

  function loadScript(name) {
    return new Promise((resolve, reject) => {
      const script = document.createElement('script');
      script.src = new URL(name, assetBase).href;
      script.async = false;
      script.dataset.markataThreeAsset = name;
      script.onload = resolve;
      script.onerror = () => reject(new Error(`Could not load ${name}`));
      document.head.appendChild(script);
    });
  }

  function ensureSharedThree() {
    if (!sharedDependenciesPromise) {
      sharedDependenciesPromise = (async () => {
        if (!window.THREE) await loadScript('three.min.js');
        if (!window.THREE.OrbitControls) await loadScript('OrbitControls.js');
        if (!window.THREE.BufferGeometryUtils) await loadScript('BufferGeometryUtils.js');
        return window.THREE;
      })().catch((error) => {
        sharedDependenciesPromise = null;
        throw error;
      });
    }
    return sharedDependenciesPromise;
  }

  function ensureThree(adapter) {
    if (!dependenciesPromises.has(adapter)) {
      const pending = (async () => {
        const three = await ensureSharedThree();
        if (!adapter.ready(three)) {
          for (const name of adapter.loaders) await loadScript(name);
        }
        if (!adapter.ready(three)) throw new Error('Model loader did not initialize');
        return three;
      })().catch((error) => {
        dependenciesPromises.delete(adapter);
        throw error;
      });
      dependenciesPromises.set(adapter, pending);
    }
    return dependenciesPromises.get(adapter);
  }

  // Smooth curved tessellation but keep hard CAD edges sharp: average only
  // the face normals within `angle` of each face at a shared position.
  function creaseNormals(THREE, source, angle) {
    const geometry = source.index ? source.toNonIndexed() : source;
    const position = geometry.attributes.position.array;
    const faces = position.length / 9;
    const faceNormals = new Float32Array(faces * 3);
    const a = new THREE.Vector3();
    const b = new THREE.Vector3();
    const c = new THREE.Vector3();
    geometry.computeBoundingBox();
    const tolerance = Math.max(geometry.boundingBox.getSize(a).length() * 1e-6, 1e-9);
    const shared = new Map();
    const keys = new Array(faces * 3);
    for (let f = 0; f < faces; f++) {
      const o = f * 9;
      a.set(position[o + 3] - position[o], position[o + 4] - position[o + 1], position[o + 5] - position[o + 2]);
      b.set(position[o + 6] - position[o], position[o + 7] - position[o + 1], position[o + 8] - position[o + 2]);
      c.crossVectors(a, b).normalize();
      faceNormals[f * 3] = c.x || 0;
      faceNormals[f * 3 + 1] = c.y || 0;
      faceNormals[f * 3 + 2] = c.z || 0;
      for (let v = 0; v < 3; v++) {
        const p = o + v * 3;
        const key = Math.round(position[p] / tolerance) + ',' + Math.round(position[p + 1] / tolerance) + ',' + Math.round(position[p + 2] / tolerance);
        keys[f * 3 + v] = key;
        const list = shared.get(key);
        if (list) list.push(f);
        else shared.set(key, [f]);
      }
    }
    const cos = Math.cos(angle);
    const normals = new Float32Array(position.length);
    for (let f = 0; f < faces; f++) {
      const nx = faceNormals[f * 3];
      const ny = faceNormals[f * 3 + 1];
      const nz = faceNormals[f * 3 + 2];
      for (let v = 0; v < 3; v++) {
        let x = 0;
        let y = 0;
        let z = 0;
        for (const other of shared.get(keys[f * 3 + v])) {
          const ox = faceNormals[other * 3];
          const oy = faceNormals[other * 3 + 1];
          const oz = faceNormals[other * 3 + 2];
          if (nx * ox + ny * oy + nz * oz >= cos) {
            x += ox;
            y += oy;
            z += oz;
          }
        }
        const length = Math.hypot(x, y, z) || 1;
        const n = (f * 3 + v) * 3;
        normals[n] = x / length;
        normals[n + 1] = y / length;
        normals[n + 2] = z / length;
      }
    }
    geometry.setAttribute('normal', new THREE.BufferAttribute(normals, 3));
    if (geometry !== source) source.dispose();
    return geometry;
  }

  // Adapters return an owned Object3D, not just a BufferGeometry. Future
  // scene formats can retain materials, transforms and assembly hierarchies.
  function createSTLModel(THREE, buffer) {
    let geometry = new THREE.STLLoader().parse(buffer);
    try {
      geometry = creaseNormals(THREE, geometry, Math.PI / 6);
      const material = new THREE.MeshStandardMaterial({
        color: defaultModelColor,
        metalness: 0.0,
        roughness: 0.62,
        // Push faces back so feature edges never z-fight.
        polygonOffset: true,
        polygonOffsetFactor: 1,
        polygonOffsetUnits: 1,
      });
      material.color.convertSRGBToLinear();
      // The theme may recolour materials the viewer created, never adapter-authored ones.
      material.userData.markataThemed = true;
      return new THREE.Mesh(geometry, material);
    } catch (error) {
      geometry.dispose();
      throw error;
    }
  }

  // Only the root relationships, model parts, and textures are inflated. A
  // sliced print job (plate G-code) is rejected before anything is inflated.
  const threeMFPartPattern = /^(?:_rels\/\.rels|3D\/.+)$/i;
  const threeMFGCodePattern = /^Metadata\/plate_\d+\.gcode$/i;

  async function create3MFModel(THREE, buffer) {
    const files = await window.Markata3MFPackage.unpack(buffer, {
      include(name) {
        if (threeMFGCodePattern.test(name)) {
          throw new Error('This 3MF is a sliced print job (G-code), not a model');
        }
        return threeMFPartPattern.test(name);
      },
    });
    const object = new THREE.ThreeMFLoader().parse(files);
    try {
      return finish3MFModel(THREE, object);
    } catch (error) {
      disposeModel(object);
      throw error;
    }
  }

  // Match the STL look: crease-aware normals and the viewer's lit material.
  // Authored base material, colour group, and per-triangle colours are kept;
  // only uncoloured parts take the themed --md-model-color.
  function finish3MFModel(THREE, object) {
    const geometries = new Map();
    const materials = new Map();
    const meshes = [];
    object.traverse((child) => { if (child.isMesh) meshes.push(child); });
    if (!meshes.length) throw new Error('3MF package has no printable meshes');
    for (const mesh of meshes) {
      if (!geometries.has(mesh.geometry)) geometries.set(mesh.geometry, creaseNormals(THREE, mesh.geometry, Math.PI / 6));
      mesh.geometry = geometries.get(mesh.geometry);
      const source = mesh.material;
      if (!materials.has(source)) {
        const themed = !!source.userData.markataDefaultMaterial;
        const material = new THREE.MeshStandardMaterial({
          color: themed ? defaultModelColor : 0xffffff,
          metalness: Number.isFinite(source.metalness) ? source.metalness : 0.0,
          roughness: Number.isFinite(source.roughness) ? source.roughness : 0.62,
          vertexColors: !!source.vertexColors,
          map: source.map || null,
          polygonOffset: true,
          polygonOffsetFactor: 1,
          polygonOffsetUnits: 1,
        });
        if (themed) {
          material.color.convertSRGBToLinear();
          material.userData.markataThemed = true;
        } else {
          // 3MFLoader already converted authored sRGB colours to linear.
          material.color.copy(source.color);
          material.name = source.name;
        }
        if (source.opacity < 1) {
          material.opacity = source.opacity;
          material.transparent = true;
        }
        materials.set(source, material);
        source.map = null;
        source.dispose();
      }
      mesh.material = materials.get(source);
    }
    return object;
  }

  function disposeModel(model) {
    if (!model) return;
    const geometries = new Set();
    const materials = new Set();
    const textures = new Set();
    model.traverse((object) => {
      if (object.geometry) geometries.add(object.geometry);
      for (const material of [].concat(object.material || [])) {
        if (!material) continue;
        materials.add(material);
        for (const value of Object.values(material)) {
          if (value && value.isTexture) textures.add(value);
        }
      }
    });
    textures.forEach((texture) => texture.dispose());
    materials.forEach((material) => material.dispose());
    geometries.forEach((geometry) => geometry.dispose());
  }

  function prepareModel(THREE, object, source) {
    const bounds = new THREE.Box3().setFromObject(object);
    if (bounds.isEmpty() || ![...bounds.min.toArray(), ...bounds.max.toArray()].every(Number.isFinite)) {
      throw new Error('Model has no finite geometry');
    }
    // Center through a wrapper, never mutate the adapter's geometry/transforms.
    const centered = new THREE.Group();
    centered.add(object);
    centered.position.copy(bounds.getCenter(new THREE.Vector3())).negate();
    const model = new THREE.Group();
    model.add(centered);
    model.rotation.order = 'XYZ';
    model.rotation.set(
      (Number(source.searchParams.get('rx')) || 0) * Math.PI / 180,
      (Number(source.searchParams.get('ry')) || 0) * Math.PI / 180,
      (Number(source.searchParams.get('rz')) || 0) * Math.PI / 180,
    );
    const sphere = bounds.getBoundingSphere(new THREE.Sphere());
    return { model, radius: Math.max(sphere.radius, 0.01) };
  }

  // Use a one-shot channel to ask the authenticated editor parent for local
  // model bytes. The frame remains sandboxed without allow-same-origin.
  function requestWorkspaceModel(raw, signal) {
    return new Promise((resolve, reject) => {
      if (signal.aborted) { reject(new DOMException('Aborted', 'AbortError')); return; }
      const channel = new MessageChannel();
      const cleanup = () => {
        clearTimeout(timer);
        signal.removeEventListener('abort', abort);
        channel.port1.close();
      };
      const abort = () => { cleanup(); reject(new DOMException('Aborted', 'AbortError')); };
      const timer = setTimeout(() => { cleanup(); reject(new Error('Local model request timed out')); }, 35000);
      signal.addEventListener('abort', abort, { once: true });
      channel.port1.onmessage = (event) => {
        cleanup();
        if (event.data?.buffer instanceof ArrayBuffer) resolve(event.data.buffer);
        else reject(new Error('Local model is unavailable'));
      };
      window.parent.postMessage({ type: 'preview-model-request', url: raw }, '*', [channel.port2]);
    });
  }

  // Resolve the fetch policy for a widget without touching the network.
  function modelRequest(widget) {
    const rawSource = widget.dataset.modelUrl || '';
    const source = new URL(rawSource, document.baseURI);
    if (!['http:', 'https:'].includes(source.protocol) || source.username || source.password) {
      throw new Error('Unsupported model URL');
    }
    // Legacy widgets were exclusively trusted Dropper URLs. New direct
    // assets use normal same-origin credentials and never forward cookies
    // to arbitrary external hosts.
    const dropper = widget.dataset.modelSource === 'dropper' ||
      (!widget.dataset.modelSource && widget.hasAttribute('data-markata-stl-model'));
    const download = source.href;
    // Dropper may have an older edge-cached response for the bare file URL
    // without the current CORS headers. A viewer-specific query key gets a
    // fresh response while keeping the source URL and its access options.
    if (dropper) getModelAdapter(widget).prepareURL(source);
    const workspace = !dropper && !!window.markataEditorPreview && window.parent !== window &&
      !/^[a-z][a-z0-9+.-]*:/i.test(rawSource) && !rawSource.startsWith('//');
    return { rawSource, source, download, workspace, credentials: dropper ? 'include' : 'same-origin' };
  }

  // Content-Length is the encoded size when a response is compressed, so it
  // is no use for a size badge or a progress total.
  function decodedLength(response) {
    const encoding = (response.headers.get('content-encoding') || '').trim().toLowerCase();
    if (encoding && encoding !== 'identity') return 0;
    return Number(response.headers.get('content-length')) || 0;
  }

  function modelTooLarge(maxBytes) {
    return new Error('Model is larger than the ' + formatBytes(maxBytes) + ' limit for this format');
  }

  // maxBytes caps the download while it streams, before any format parser.
  async function readModelResponse(response, onProgress, maxBytes = Infinity) {
    let total = decodedLength(response);
    if (total > maxBytes) {
      if (response.body && response.body.cancel) response.body.cancel().catch(() => {});
      throw modelTooLarge(maxBytes);
    }
    if (!response.body || !response.body.getReader) {
      const buffer = await response.arrayBuffer();
      if (buffer.byteLength > maxBytes) throw modelTooLarge(maxBytes);
      onProgress(buffer.byteLength, total || buffer.byteLength);
      return buffer;
    }
    const reader = response.body.getReader();
    const chunks = [];
    let received = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      received += value.byteLength;
      if (received > maxBytes) {
        reader.cancel().catch(() => {});
        throw modelTooLarge(maxBytes);
      }
      chunks.push(value);
      // Cross-origin responses hide Content-Encoding; outgrowing the length shows it.
      if (total && received > total) total = 0;
      onProgress(received, total);
    }
    const bytes = new Uint8Array(received);
    let offset = 0;
    for (const chunk of chunks) {
      bytes.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return bytes.buffer;
  }

  function formatBytes(bytes) {
    if (!(bytes > 0)) return '';
    if (bytes >= 1e6) return (bytes / 1e6).toFixed(1) + ' MB';
    return Math.max(1, Math.round(bytes / 1e3)) + ' KB';
  }

  function setModelSize(widget, bytes) {
    if (!(bytes > 0)) return;
    modelSizes.set(widget.dataset.modelUrl, bytes);
    const size = formatBytes(bytes);
    const format = (widget.dataset.modelFormat || 'stl').toUpperCase();
    for (const slot of widget.querySelectorAll('[data-markata-model-size]')) slot.textContent = size;
    for (const link of widget.querySelectorAll('.md-3d-model-download, .md-3d-model-poster-download')) {
      link.setAttribute('aria-label', 'Download ' + format + ' model (' + size + ')');
    }
  }

  // One HEAD per URL, and none once the GET for the model has started.
  function prefetchModelSize(widget) {
    const url = widget.dataset.modelUrl;
    if (modelSizes.has(url) || probedSizes.has(url) || activeViewers.has(widget)) return;
    probedSizes.add(url);
    if (navigator.connection && navigator.connection.saveData) return;
    let request;
    try { request = modelRequest(widget); } catch { return; }
    if (request.workspace) return;
    fetch(request.source.href, { method: 'HEAD', credentials: request.credentials })
      .then((response) => { if (response.ok && !modelSizes.has(url)) setModelSize(widget, decodedLength(response)); })
      .catch(() => {});
  }

  // First words of the instructions md_video writes after the model name.
  const canvasInstructions = 'Use the selected mouse layout';
  const filenamePattern = /^(?:[\w-]+\.(?:stl|3mf|obj|step|stp|glb|gltf|ply)|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}.*|pasted-image.*)$/i;

  // UUID filenames make poor labels. Prefer the surrounding figure caption.
  function describeModel(widget) {
    const image = widget.querySelector('.md-3d-model-trigger img');
    const trigger = widget.querySelector('.md-3d-model-trigger');
    const alt = ((image && image.getAttribute('alt')) ||
      (trigger && (trigger.getAttribute('aria-label') || '').replace(/^Load interactive 3D view(?: of )?/, '')) || '').trim();
    const figure = widget.closest('figure');
    const caption = figure && figure.querySelector('figcaption');
    const captionText = caption ? caption.textContent.replace(/\s+/g, ' ').trim() : '';
    if (alt && !filenamePattern.test(alt)) return alt;
    return captionText || '';
  }

  function enhanceWidget(widget) {
    if (enhancedWidgets.has(widget)) return;
    enhancedWidgets.add(widget);
    const trigger = widget.querySelector('.md-3d-model-trigger');
    if (!trigger) return;
    const name = describeModel(widget);
    const image = trigger.querySelector('img');
    // A missing poster (for example a format the host cannot render) falls
    // back to the text trigger instead of a broken image.
    if (image) {
      const dropPoster = () => image.remove();
      if (image.complete && image.getAttribute('src') && image.naturalWidth === 0) dropPoster();
      else image.addEventListener('error', dropPoster, { once: true });
    }
    if (name) {
      trigger.setAttribute('aria-label', 'Load interactive 3D view of ' + name);
      if (image && filenamePattern.test(image.getAttribute('alt') || '')) image.setAttribute('alt', name);
      const mount = widget.querySelector('.md-3d-model-canvas');
      if (mount) {
        // Keep the generated instructions; never parse the old name, which
        // may itself contain ". ", and never treat the name as a pattern.
        const label = mount.getAttribute('aria-label') || '';
        const start = label.indexOf(canvasInstructions);
        mount.setAttribute('aria-label', 'Interactive 3D model of ' + name + '. ' + (start >= 0 ? label.slice(start) : ''));
      }
    }
    const prefetch = () => prefetchModelSize(widget);
    trigger.addEventListener('pointerenter', prefetch, { once: true });
    trigger.addEventListener('focus', prefetch, { once: true });
    // A linked image keeps its authored destination as the only poster link.
    if (!widget.closest('.md-3d-model-linked')) {
      let request;
      try { request = modelRequest(widget); } catch { return; }
      const link = document.createElement('a');
      link.className = 'md-3d-model-poster-download';
      link.href = request.download;
      link.setAttribute('download', '');
      link.setAttribute('aria-label', 'Download ' + (widget.dataset.modelFormat || 'stl').toUpperCase() + ' model');
      link.innerHTML = '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4v11m-5-5 5 5 5-5M5 20h14"/></svg><span>Download</span>';
      trigger.after(link);
    }
    if (modelSizes.has(widget.dataset.modelUrl)) setModelSize(widget, modelSizes.get(widget.dataset.modelUrl));
  }

  function enhanceAll() {
    document.querySelectorAll(viewerSelector).forEach(enhanceWidget);
  }

  // Resolve any CSS colour (including var() and color-mix()) to RGBA bytes.
  function cssColor(host, value, fallback) {
    const probe = document.createElement('span');
    probe.style.display = 'none';
    probe.style.color = fallback;
    if (value) probe.style.color = value;
    host.append(probe);
    const computed = getComputedStyle(probe).color;
    probe.remove();
    colorContext = colorContext || document.createElement('canvas').getContext('2d', { willReadFrequently: true });
    colorContext.clearRect(0, 0, 1, 1);
    colorContext.fillStyle = fallback;
    colorContext.fillStyle = computed;
    colorContext.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = colorContext.getImageData(0, 0, 1, 1).data;
    return { r: r / 255, g: g / 255, b: b / 255, a: a / 255 };
  }

  // Documented --md-model-* tokens default to the poster colour and palette.
  function readViewerTheme(widget) {
    const style = getComputedStyle(widget);
    const token = (name) => style.getPropertyValue(name).trim();
    return {
      model: cssColor(widget, token('--md-model-color'), defaultModelColor),
      edge: cssColor(widget, token('--md-model-edge'), 'rgba(15, 23, 42, 0.55)'),
      grid: cssColor(widget, token('--md-model-grid') || token('--color-border'), '#394451'),
      shadow: cssColor(widget, token('--md-model-shadow'), 'rgba(0, 0, 0, 0.32)'),
    };
  }

  function applyViewerTheme(state) {
    if (state.closed || !state.scene) return;
    const THREE = window.THREE;
    const theme = readViewerTheme(state.widget);
    const setColor = (color, value) => color.setRGB(value.r, value.g, value.b).convertSRGBToLinear();
    state.model.traverse((object) => {
      for (const material of [].concat(object.material || [])) {
        if (material && material.userData.markataThemed) setColor(material.color, theme.model);
      }
    });
    if (state.edgeMaterial) {
      setColor(state.edgeMaterial.color, theme.edge);
      state.edgeMaterial.opacity = theme.edge.a;
    }
    if (state.shadowMaterial) {
      setColor(state.shadowMaterial.color, theme.shadow);
      state.shadowMaterial.opacity = theme.shadow.a;
    }
    if (state.grid) {
      for (const material of [].concat(state.grid.material)) setColor(material.color, theme.grid);
    }
    if (THREE) state.requestRender();
  }

  function watchTheme() {
    if (themeWatcher) return;
    const refresh = () => {
      for (const widget of liveViewers) {
        const state = activeViewers.get(widget);
        if (state) applyViewerTheme(state);
      }
    };
    themeWatcher = new MutationObserver(refresh);
    themeWatcher.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class', 'style', 'data-theme', 'data-palette', 'data-aesthetic'],
    });
    try {
      window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', refresh);
    } catch { /* Older browsers keep the initial palette. */ }
    // palette-switcher.js sets data-palette before palette.css loads, so also
    // refresh on its event and whenever a stylesheet finishes loading.
    window.addEventListener('palette-change', refresh);
    document.addEventListener('load', (event) => {
      const target = event.target;
      if (target && target.tagName === 'LINK' && /\bstylesheet\b/i.test(target.rel || '')) refresh();
    }, true);
  }

  function createGroundShadow(THREE, bounds) {
    const canvas = document.createElement('canvas');
    canvas.width = 64;
    canvas.height = 64;
    const context = canvas.getContext('2d');
    const gradient = context.createRadialGradient(32, 32, 0, 32, 32, 32);
    gradient.addColorStop(0, 'rgba(255,255,255,1)');
    gradient.addColorStop(0.55, 'rgba(255,255,255,0.45)');
    gradient.addColorStop(1, 'rgba(255,255,255,0)');
    context.fillStyle = gradient;
    context.fillRect(0, 0, 64, 64);
    const texture = new THREE.CanvasTexture(canvas);
    const material = new THREE.MeshBasicMaterial({ map: texture, transparent: true, depthWrite: false, color: 0x000000, opacity: 0.32 });
    const size = bounds.getSize(new THREE.Vector3());
    // A front-facing plane is invisible from below, so it never hides the part.
    const shadow = new THREE.Mesh(new THREE.PlaneGeometry(1, 1), material);
    shadow.scale.set(Math.max(size.x, size.y * 0.3) * 1.45, Math.max(size.y, size.x * 0.3) * 1.45, 1);
    shadow.position.set((bounds.min.x + bounds.max.x) / 2, (bounds.min.y + bounds.max.y) / 2, bounds.min.z - size.z * 0.002);
    shadow.renderOrder = -1;
    return shadow;
  }

  function isFullscreen(state) {
    return document.fullscreenElement === state.viewer || (state.viewer && state.viewer.classList.contains('is-expanded'));
  }

  function disposeViewer(state) {
    state.closed = true;
    if (state.frame) cancelAnimationFrame(state.frame);
    if (state.resizeObserver) state.resizeObserver.disconnect();
    if (state.visibilityObserver) state.visibilityObserver.disconnect();
    if (state.fallbackResize) window.removeEventListener('resize', state.fallbackResize);
    if (state.abortController) state.abortController.abort();
    if (state.disposeOrbitInput) state.disposeOrbitInput();
    if (state.disposeFullscreen) state.disposeFullscreen();
    if (state.keyboardHandler) state.mount.removeEventListener('keydown', state.keyboardHandler);
    if (state.focusHandlers) state.focusHandlers();
    if (state.controls) state.controls.dispose();
    window.clearTimeout(state.hintTimer);
    window.clearTimeout(state.chipTimer);
    disposeModel(state.model);
    for (const extra of state.extras || []) disposeModel(extra);
    for (const node of [state.cover, state.chip, state.hint]) if (node) node.remove();
    if (state.viewer) {
      delete state.viewer.dataset.engaged;
      delete state.viewer.dataset.navDevice;
    }
    if (state.renderer) {
      state.renderer.dispose();
      // Release the GPU context now rather than waiting for garbage collection.
      state.renderer.forceContextLoss();
      state.renderer.domElement.remove();
    }
    const index = liveViewers.indexOf(state.widget);
    if (index >= 0) liveViewers.splice(index, 1);
  }

  function setStatus(widget, message) {
    const status = widget.querySelector('.md-3d-model-status');
    if (status) status.textContent = message;
  }

  function updateFullscreenButton(widget, viewer) {
    const button = widget.querySelector('.md-3d-model-fullscreen');
    if (!button) return;
    const expanded = document.fullscreenElement === viewer || viewer.classList.contains('is-expanded');
    button.setAttribute('aria-pressed', String(expanded));
    const label = expanded ? 'Exit full screen' : 'Full screen';
    button.setAttribute('aria-label', label);
    button.title = label;
    const text = button.querySelector('span');
    if (text) text.textContent = label;
    else button.textContent = label;
  }

  function handleViewerKeydown(event, state, camera, controls, THREE, element) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const step = Math.PI / 36;
    const stepPixels = step / 0.009;
    const key = event.key;
    let handled = true;
    if (key === 'Escape') {
      // The fullscreen handlers exit first; a second Escape releases the viewer.
      if (isFullscreen(state)) return;
      releaseViewer(state);
      showChip(state, 'Released · click to interact');
    } else if (key === '?') {
      const help = state.widget.querySelector('.md-3d-model-help');
      if (help) help.open = !help.open;
    } else if (key === 'Enter') {
      setKeysEngaged(state, true);
    } else if (key.startsWith('Arrow')) {
      // Released viewers leave arrow keys to the page.
      if (!state.keysEngaged) return;
      state.viewTransition = null;
      const x = key === 'ArrowRight' ? 1 : key === 'ArrowLeft' ? -1 : 0;
      const y = key === 'ArrowDown' ? 1 : key === 'ArrowUp' ? -1 : 0;
      if (event.shiftKey) panCameraBy(element, camera, controls, THREE, x * 32, y * 32);
      else rotateCameraBy(camera, controls, THREE, x * stepPixels, y * stepPixels);
    } else if (key.toLowerCase() === 'f') {
      state.fitCamera();
    } else if (key === '+' || key === '=' || key === 'Add') {
      state.viewTransition = null;
      zoomCameraBy(camera, controls, -73);
    } else if (key === '-' || key === '_' || key === 'Subtract') {
      state.viewTransition = null;
      zoomCameraBy(camera, controls, 73);
    } else if (viewShortcuts[key]) {
      state.setCameraView(viewShortcuts[key]);
    } else {
      handled = false;
    }

    if (handled) {
      event.preventDefault();
      event.stopPropagation();
      state.requestRender();
    }
  }

  function createOverlay(className, attributes = {}) {
    const node = document.createElement('div');
    node.className = className;
    for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
    return node;
  }

  // Keep the poster in place while bytes stream in, then fade to the first frame.
  function createCover(widget) {
    const cover = createOverlay('md-3d-model-cover');
    const poster = widget.querySelector('.md-3d-model-trigger img');
    if (poster) {
      const image = poster.cloneNode();
      image.removeAttribute('loading');
      image.alt = '';
      cover.append(image);
    }
    const progress = createOverlay('md-3d-model-progress', {
      role: 'progressbar', 'aria-label': 'Model download', 'aria-valuemin': '0', 'aria-valuemax': '100',
    });
    progress.append(document.createElement('span'));
    cover.append(progress);
    return cover;
  }

  function updateProgress(state, received, total) {
    const progress = state.cover && state.cover.querySelector('.md-3d-model-progress');
    if (!progress) return;
    if (!total) {
      progress.classList.add('is-indeterminate');
      progress.style.removeProperty('--progress');
      progress.removeAttribute('aria-valuenow');
      progress.removeAttribute('aria-valuetext');
      return;
    }
    const percent = Math.min(99, Math.floor(received / total * 100));
    progress.style.setProperty('--progress', percent + '%');
    progress.setAttribute('aria-valuenow', String(percent));
    progress.setAttribute('aria-valuetext', percent + '% of ' + formatBytes(total));
  }

  function revealViewer(state) {
    const cover = state.cover;
    if (!cover) return;
    state.cover = null;
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      cover.remove();
      return;
    }
    cover.classList.add('is-done');
    window.setTimeout(() => cover.remove(), 260);
  }

  function closeViewer(widget, options = {}) {
    const state = activeViewers.get(widget);
    if (state) {
      if (state.exitFullscreen) state.exitFullscreen();
      disposeViewer(state);
      activeViewers.delete(widget);
    }
    const viewer = widget.querySelector('.md-3d-model-viewer');
    if (viewer) viewer.hidden = true;
    const fitButton = widget.querySelector('.md-3d-model-fit');
    if (fitButton) fitButton.disabled = true;
    const triggerButton = widget.querySelector('.md-3d-model-trigger');
    if (triggerButton) {
      triggerButton.hidden = false;
      triggerButton.setAttribute('aria-expanded', 'false');
      if (options.focus !== false) triggerButton.focus({ preventScroll: true });
    }
    setStatus(widget, '');
  }

  async function openViewer(widget, trigger, openedBy) {
    if (activeViewers.has(widget)) return;
    enhanceWidget(widget);

    const viewer = widget.querySelector('.md-3d-model-viewer');
    const stageBox = widget.querySelector('.md-3d-model-stage');
    const mount = widget.querySelector('.md-3d-model-canvas');
    if (!viewer || !mount || !stageBox) return;

    const preference = resolveNavigationPreference(savedNavigationLayout(), widget.dataset.modelNavigation);
    const state = {
      closed: false,
      widget,
      viewer,
      stageBox,
      mount,
      navLayout: preference.layout,
      modifiers: { ctrl: false, shift: false, alt: false },
      activeBinding: null,
      engaged: false,
      visible: true,
      dirty: true,
      frame: 0,
      renderCount: 0,
      extras: [],
      requestRender() {},
    };
    activeViewers.set(widget, state);
    liveViewers.push(widget);
    while (liveViewers.length > maxLiveViewers) closeViewer(liveViewers[0], { focus: false });
    state.cover = createCover(widget);
    state.chip = createOverlay('md-3d-model-chip', { 'aria-hidden': 'true' });
    state.hint = createOverlay('md-3d-model-hint', { role: 'status', 'aria-live': 'polite' });
    stageBox.append(state.cover, state.chip, state.hint);
    renderNavigation(widget, state);
    trigger.hidden = true;
    trigger.setAttribute('aria-expanded', 'true');
    viewer.hidden = false;
    // A mouse open engages the pointer; a keyboard open engages keys only. A
    // touch tap only opens, so swipes still scroll until the reader taps it.
    const engage = openedBy === 'mouse' || openedBy === 'pen';
    const engageKeys = openedBy !== 'touch';
    setEngaged(state, engage);
    const fitButton = widget.querySelector('.md-3d-model-fit');
    if (fitButton) fitButton.disabled = true;
    probedSizes.add(widget.dataset.modelUrl);
    const knownSize = modelSizes.get(widget.dataset.modelUrl);
    setStatus(widget, 'Loading the 3D model' + (knownSize ? ' (' + formatBytes(knownSize) + ')' : '') + '…');

    try {
      const adapter = getModelAdapter(widget);
      const request = modelRequest(widget);
      state.abortController = new AbortController();
      // Fetch bytes and scripts together; neither depends on the other.
      const threePromise = ensureThree(adapter);
      let buffer;
      if (request.workspace) {
        buffer = await requestWorkspaceModel(request.rawSource, state.abortController.signal);
        if (adapter.maxBytes && buffer.byteLength > adapter.maxBytes) throw modelTooLarge(adapter.maxBytes);
      } else {
        const source = request.source;
        const response = await fetch(source.href, {
          credentials: request.credentials,
          signal: state.abortController.signal,
        });
        if (!response.ok) throw new Error(`Model request failed (${response.status})`);
        const total = decodedLength(response);
        if (total > 0) {
          setModelSize(widget, total);
          setStatus(widget, 'Loading the 3D model (' + formatBytes(total) + ')…');
        }
        buffer = await readModelResponse(response, (received, length) => updateProgress(state, received, length), adapter.maxBytes);
        // The decoded byte count is the true file size, whatever the encoding.
        setModelSize(widget, buffer.byteLength);
      }
      const THREE = await threePromise;
      if (state.closed) return;
      const object = await adapter.createModel(THREE, buffer);
      if (state.closed) {
        disposeModel(object);
        return;
      }
      state.model = object;
      const source = request.source;
      const { model, radius } = prepareModel(THREE, object, source);

      const scene = new THREE.Scene();
      state.scene = scene;
      scene.add(model);
      const bounds = new THREE.Box3().setFromObject(model);
      if (source.searchParams.get('edges') !== '0') {
        state.edgeMaterial = new THREE.LineBasicMaterial({ color: 0x0f172a, transparent: true, opacity: 0.55 });
        const meshes = [];
        object.traverse((child) => { if (child.isMesh) meshes.push(child); });
        for (const mesh of meshes) mesh.add(new THREE.LineSegments(new THREE.EdgesGeometry(mesh.geometry, 30), state.edgeMaterial));
      }
      const shadow = createGroundShadow(THREE, bounds);
      state.shadowMaterial = shadow.material;
      state.extras.push(shadow);
      scene.add(shadow);
      if (['1', 'mm'].includes(source.searchParams.get('grid'))) {
        // Model units are treated as millimetres: 10 mm cells.
        const span = Math.max(10, Math.ceil(Math.max(bounds.max.x - bounds.min.x, bounds.max.y - bounds.min.y) * 1.6 / 10) * 10);
        const grid = new THREE.GridHelper(span, span / 10, 0x394451, 0x394451);
        grid.rotation.x = Math.PI / 2;
        grid.position.set((bounds.min.x + bounds.max.x) / 2, (bounds.min.y + bounds.max.y) / 2, bounds.min.z - radius * 0.004);
        grid.material.transparent = true;
        grid.material.opacity = 0.6;
        state.grid = grid;
        state.extras.push(grid);
        scene.add(grid);
      }
      const hemisphere = new THREE.HemisphereLight(0xf4f7fb, 0x4a5361, 0.62);
      hemisphere.position.set(0, 0, 1);
      scene.add(hemisphere);

      const width = Math.max(mount.clientWidth, 1);
      const height = Math.max(mount.clientHeight, 1);
      const aspect = width / height;
      const projection = source.searchParams.get('projection');
      let camera;
      if (projection === 'perspective') {
        camera = new THREE.PerspectiveCamera(35, aspect, radius / 1000, radius * 40);
      } else {
        camera = new THREE.OrthographicCamera(-radius * aspect, radius * aspect, radius, -radius, radius / 100, radius * 12);
      }
      // Key and rim lights follow the camera so every view stays readable.
      const key = new THREE.DirectionalLight(0xffffff, 0.62);
      key.position.set(-0.55, 0.75, 1);
      const rim = new THREE.DirectionalLight(0xdbe6ff, 0.42);
      rim.position.set(0.9, 0.35, -0.8);
      for (const light of [key, rim]) {
        const lightTarget = new THREE.Object3D();
        lightTarget.position.set(0, 0, -1);
        camera.add(light, lightTarget);
        light.target = lightTarget;
      }
      scene.add(camera);
      camera.up.set(...cameraViews.iso.up);
      camera.position.set(...cameraViews.iso.direction).setLength(radius * 4);
      camera.lookAt(0, 0, 0);

      const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
      state.renderer = renderer;
      renderer.setClearColor(0x000000, 0);
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.setSize(width, height);
      renderer.outputEncoding = THREE.sRGBEncoding;
      renderer.domElement.setAttribute('aria-hidden', 'true');
      mount.replaceChildren(renderer.domElement);

      const controls = new THREE.OrbitControls(camera, renderer.domElement);
      state.controls = controls;
      controls.target.set(0, 0, 0);
      controls.enableDamping = true;
      controls.dampingFactor = 0.08;
      controls.minDistance = radius * 0.15;
      controls.maxDistance = radius * 20;
      controls.minZoom = 0.2;
      controls.maxZoom = 20;
      controls.update();
      setEngaged(state, state.engaged);
      state.disposeOrbitInput = bindCADNavigation(renderer.domElement, widget, state, camera, controls, THREE);
      const viewCube = widget.querySelector('.md-3d-model-view-cube');
      state.setCameraView = (name) => beginCameraView(state, camera, controls, THREE, name);
      state.toggleFullscreen = async () => {
        if (document.fullscreenElement === viewer) {
          await document.exitFullscreen().catch(() => viewer.classList.add('is-expanded'));
        } else if (viewer.classList.contains('is-expanded')) {
          viewer.classList.remove('is-expanded');
        } else if (viewer.requestFullscreen) {
          await viewer.requestFullscreen().catch(() => viewer.classList.add('is-expanded'));
        } else {
          viewer.classList.add('is-expanded');
        }
        if (isFullscreen(state)) setEngaged(state, true);
        updateFullscreenButton(widget, viewer);
      };
      state.exitFullscreen = () => {
        viewer.classList.remove('is-expanded');
        if (document.fullscreenElement === viewer) document.exitFullscreen().catch(() => {});
      };
      const fullscreenChange = () => {
        if (document.fullscreenElement === viewer) setEngaged(state, true);
        updateFullscreenButton(widget, viewer);
      };
      const fullscreenEscape = (event) => {
        if (event.key === 'Escape' && viewer.classList.contains('is-expanded')) {
          viewer.classList.remove('is-expanded');
          updateFullscreenButton(widget, viewer);
        }
      };
      document.addEventListener('fullscreenchange', fullscreenChange);
      window.addEventListener('keydown', fullscreenEscape);
      state.disposeFullscreen = () => {
        document.removeEventListener('fullscreenchange', fullscreenChange);
        window.removeEventListener('keydown', fullscreenEscape);
        viewer.classList.remove('is-expanded');
        updateFullscreenButton(widget, viewer);
      };
      updateFullscreenButton(widget, viewer);

      // Frame the projected vertices, not a bounding sphere, so long parts
      // fill the viewport from any direction.
      const framePoints = collectFramePoints(model, THREE);
      let fitHalfHeight = radius;
      let fitAspect = aspect;
      const applyOrthographicFrustum = (nextAspect) => {
        camera.left = -fitHalfHeight * nextAspect;
        camera.right = fitHalfHeight * nextAspect;
        camera.top = fitHalfHeight;
        camera.bottom = -fitHalfHeight;
      };
      const fitCamera = () => {
        state.viewTransition = null;
        const quaternion = camera.quaternion.clone();
        const extent = measureView(framePoints, quaternion, THREE);
        if (!Number.isFinite(extent.minX)) return;
        const center = new THREE.Vector3(
          (extent.minX + extent.maxX) / 2,
          (extent.minY + extent.maxY) / 2,
          (extent.minZ + extent.maxZ) / 2,
        ).applyQuaternion(quaternion);
        const backward = new THREE.Vector3(0, 0, 1).applyQuaternion(quaternion);
        const nextAspect = Math.max(mount.clientWidth / Math.max(mount.clientHeight, 1), 0.01);
        let distance;
        if (camera.isOrthographicCamera) {
          state.fitExtent = extent;
          fitAspect = nextAspect;
          fitHalfHeight = fitOrthographic(extent, nextAspect, fitFill);
          camera.zoom = 1;
          applyOrthographicFrustum(nextAspect);
          distance = radius * 4;
        } else {
          camera.aspect = nextAspect;
          distance = fitPerspective(framePoints, quaternion, extent, THREE.MathUtils.degToRad(camera.fov) / 2, nextAspect, fitFill, THREE);
          camera.near = Math.max(radius / 1000, distance - radius * 4);
          camera.far = distance + radius * 8;
          controls.maxDistance = Math.max(radius * 20, distance * 2);
        }
        controls.target.copy(center);
        camera.position.copy(center).addScaledVector(backward, distance);
        camera.lookAt(center);
        camera.updateProjectionMatrix();
        controls.update();
        controls.saveState();
        state.requestRender();
      };
      state.fitCamera = fitCamera;

      state.keyboardHandler = (event) => handleViewerKeydown(event, state, camera, controls, THREE, renderer.domElement);
      mount.addEventListener('keydown', state.keyboardHandler);
      const onFocusIn = () => { if (!state.ignoreFocus) setKeysEngaged(state, true); };
      const onFocusOut = (event) => { if (!widget.contains(event.relatedTarget) && !isFullscreen(state)) releaseViewer(state); };
      mount.addEventListener('focusin', onFocusIn);
      widget.addEventListener('focusout', onFocusOut);
      state.focusHandlers = () => {
        mount.removeEventListener('focusin', onFocusIn);
        widget.removeEventListener('focusout', onFocusOut);
      };

      const resize = () => {
        if (state.closed) return;
        const nextWidth = Math.max(mount.clientWidth, 1);
        const nextHeight = Math.max(mount.clientHeight, 1);
        const nextAspect = nextWidth / nextHeight;
        renderer.setSize(nextWidth, nextHeight);
        if (camera.isPerspectiveCamera) {
          camera.aspect = nextAspect;
        } else {
          // Keep the fitted model inside the viewport when the box narrows.
          if (state.fitExtent && Math.abs(nextAspect - fitAspect) > 1e-3) {
            fitHalfHeight = fitOrthographic(state.fitExtent, nextAspect, fitFill);
            fitAspect = nextAspect;
          }
          applyOrthographicFrustum(nextAspect);
        }
        camera.updateProjectionMatrix();
        state.requestRender();
      };
      if (window.ResizeObserver) {
        state.resizeObserver = new ResizeObserver(resize);
        state.resizeObserver.observe(mount);
      } else {
        state.fallbackResize = resize;
        window.addEventListener('resize', resize);
      }

      // Render on demand: input, transitions, damping, resize, and theme
      // changes schedule one frame. Offscreen viewers do not render.
      const frame = (now) => {
        state.frame = 0;
        if (state.closed || !state.visible || state.contextLost) return;
        state.dirty = false;
        if (!advanceCameraView(state, camera, controls, THREE, now)) controls.update();
        updateViewCube(viewCube, camera, controls.target, THREE);
        renderer.render(scene, camera);
        state.renderCount += 1;
        viewer.dataset.renderCount = String(state.renderCount);
        if (state.viewTransition) state.requestRender();
        if (state.cover) revealViewer(state);
      };
      state.requestRender = () => {
        if (state.closed) return;
        state.dirty = true;
        if (!state.visible || state.frame || state.contextLost) return;
        state.frame = requestAnimationFrame(frame);
      };
      controls.addEventListener('change', state.requestRender);
      // On-demand rendering never redraws by itself, so a restored context
      // (backgrounded tab, GPU reset) must request a frame explicitly.
      // three.js prevents the default on loss so the browser may restore.
      renderer.domElement.addEventListener('webglcontextlost', () => {
        state.contextLost = true;
        if (state.frame) cancelAnimationFrame(state.frame);
        state.frame = 0;
      });
      renderer.domElement.addEventListener('webglcontextrestored', () => {
        if (state.closed) return;
        state.contextLost = false;
        applyViewerTheme(state);
        state.requestRender();
      });
      if (window.IntersectionObserver) {
        state.visibilityObserver = new IntersectionObserver((entries) => {
          const entry = entries[entries.length - 1];
          state.visible = entry.isIntersecting;
          viewer.dataset.paused = String(!state.visible);
          if (!state.visible) {
            if (state.frame) cancelAnimationFrame(state.frame);
            state.frame = 0;
            if (!isFullscreen(state)) releaseViewer(state);
          } else if (state.dirty) {
            state.requestRender();
          }
        });
        state.visibilityObserver.observe(viewer);
      }

      watchTheme();
      applyViewerTheme(state);
      fitCamera();
      if (fitButton) fitButton.disabled = false;
      focusMount(state, engageKeys);
      setStatus(widget, '');
      state.requestRender();
    } catch (error) {
      if (state.closed || error.name === 'AbortError') return;
      disposeViewer(state);
      activeViewers.delete(widget);
      viewer.hidden = false;
      trigger.hidden = true;
      trigger.setAttribute('aria-expanded', 'false');
      setStatus(widget, 'Could not load this model. Check the file link and try again.');
      console.error('Markata 3D viewer failed to load a model:', error);
    }
  }

  // An explicit choice applies to every live viewer and survives blocked storage.
  function selectLayout(widget, state, name) {
    if (!navigationLayouts[name]) return;
    readerLayout = name;
    writeStorage('localStorage', layoutStorageKey, name);
    for (const live of liveViewers) {
      const other = activeViewers.get(live);
      if (!other) continue;
      other.navLayout = name;
      other.activeBinding = null;
      renderNavigation(live, other);
    }
  }

  document.addEventListener('pointerdown', (event) => {
    lastPointerType = event.pointerType || 'mouse';
    // A tap outside an engaged viewer releases it; mice release on focusout.
    if (event.pointerType !== 'touch') return;
    for (const widget of liveViewers) {
      const state = activeViewers.get(widget);
      if (state && state.engaged && !widget.contains(event.target) && !isFullscreen(state)) releaseViewer(state);
    }
  }, true);

  document.addEventListener('click', (event) => {
    const viewButton = event.target.closest('[data-markata-camera-view]');
    if (viewButton) {
      const widget = viewButton.closest(viewerSelector);
      const state = widget && activeViewers.get(widget);
      if (state && state.setCameraView) {
        state.setCameraView(viewButton.dataset.markataCameraView);
        widget.querySelector('.md-3d-model-canvas').focus({ preventScroll: true });
      }
      return;
    }

    const hintLayout = event.target.closest('[data-markata-hint-layout], .md-3d-model-hint-close');
    if (hintLayout) {
      const widget = hintLayout.closest(viewerSelector);
      const state = widget && activeViewers.get(widget);
      if (!state) return;
      if (hintLayout.dataset.markataHintLayout) selectLayout(widget, state, hintLayout.dataset.markataHintLayout);
      hideHint(state);
      focusMount(state, true);
      return;
    }

    const fit = event.target.closest('.md-3d-model-fit');
    if (fit) {
      const widget = fit.closest(viewerSelector);
      const state = widget && activeViewers.get(widget);
      if (state && state.fitCamera) {
        state.fitCamera();
        widget.querySelector('.md-3d-model-canvas').focus({ preventScroll: true });
      }
      return;
    }

    const fullscreen = event.target.closest('.md-3d-model-fullscreen');
    if (fullscreen) {
      const widget = fullscreen.closest(viewerSelector);
      const state = widget && activeViewers.get(widget);
      if (state && state.toggleFullscreen) state.toggleFullscreen();
      return;
    }

    const trigger = event.target.closest('.md-3d-model-trigger');
    if (trigger) {
      const widget = trigger.closest(viewerSelector);
      const pointerType = event.pointerType || (event.detail ? lastPointerType : 'keyboard');
      if (widget) openViewer(widget, trigger, pointerType);
      return;
    }

    const close = event.target.closest('.md-3d-model-close');
    if (!close) return;
    const widget = close.closest(viewerSelector);
    if (widget) closeViewer(widget);
  });

  document.addEventListener('change', (event) => {
    const select = event.target.closest('[data-markata-nav-layout]');
    if (!select || !navigationLayouts[select.value]) return;
    const widget = select.closest(viewerSelector);
    const state = widget && activeViewers.get(widget);
    if (state) selectLayout(widget, state, select.value);
  });

  // A view-transitions body swap removes live viewers and brings new widgets.
  window.addEventListener('view-transition-complete', () => {
    for (const widget of liveViewers.slice()) {
      if (widget.isConnected) continue;
      const state = activeViewers.get(widget);
      if (state) disposeViewer(state);
      activeViewers.delete(widget);
    }
    enhanceAll();
  });

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', enhanceAll, { once: true });
  else enhanceAll();
})();
