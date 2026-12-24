(function () {
  if (window.__markataSTLViewerInstalled) return;
  window.__markataSTLViewerInstalled = true;

  const currentScript = document.currentScript;
  const assetBase = currentScript && currentScript.src
    ? new URL('../assets/vendor/three-r128/', currentScript.src).href
    : new URL('/assets/vendor/three-r128/', document.baseURI).href;
  const viewerSelector = '[data-markata-model], [data-markata-stl-model]';
  // Only registered formats may select loaders. Never load a script named by markup.
  const modelAdapters = new Map([
    ['stl', {
      loader: 'STLLoader.js',
      ready: (three) => !!three.STLLoader,
      createModel: createSTLModel,
      prepareURL: (source) => source.searchParams.set('markata_stl', '1'),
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
  const dependenciesPromises = new Map();
  let sharedDependenciesPromise;
  const cameraViews = {
    iso: { direction: [2.1, -2.4, 1.8], up: [0, 0, 1] },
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
  const navigationLayouts = {
    solidworks: { label: 'SolidWorks', bindings: [
      { action: 'orbit', button: 1, mods: [], chord: 'MMB', label: 'Orbit' },
      { action: 'pan', button: 1, mods: ['ctrl'], chord: 'Ctrl/Cmd+MMB', label: 'Pan' },
      { action: 'zoom', button: 1, mods: ['shift'], chord: 'Shift+MMB', label: 'Zoom' },
      { action: 'zoom', wheel: true, mods: [], chord: 'Wheel', label: 'Zoom' },
    ] },
    fusion: { label: 'Fusion', bindings: [
      { action: 'pan', button: 1, mods: [], chord: 'MMB', label: 'Pan' },
      { action: 'orbit', button: 1, mods: ['shift'], chord: 'Shift+MMB', label: 'Orbit' },
      { action: 'zoom', button: 1, mods: ['ctrl', 'shift'], chord: 'Ctrl+Shift+MMB', label: 'Zoom' },
      { action: 'zoom', wheel: true, mods: [], chord: 'Wheel', label: 'Zoom' },
    ] },
    blender: { label: 'Blender', bindings: [
      { action: 'orbit', button: 1, mods: [], chord: 'MMB', label: 'Orbit' },
      { action: 'pan', button: 1, mods: ['shift'], chord: 'Shift+MMB', label: 'Pan' },
      { action: 'zoom', button: 1, mods: ['ctrl'], chord: 'Ctrl/Cmd+MMB', label: 'Zoom' },
      { action: 'zoom', wheel: true, mods: [], chord: 'Wheel', label: 'Zoom' },
    ] },
    tinkercad: { label: 'Tinkercad', bindings: [
      { action: 'pan', button: 1, mods: [], chord: 'MMB', label: 'Pan' },
      { action: 'orbit', button: 2, mods: [], chord: 'RMB', label: 'Orbit' },
      { action: 'zoom', button: 1, mods: ['ctrl', 'shift'], chord: 'Ctrl+Shift+MMB', label: 'Zoom' },
      { action: 'zoom', wheel: true, mods: [], chord: 'Wheel', label: 'Zoom' },
    ] },
    three: { label: 'Web / Three.js', bindings: [
      { action: 'orbit', button: 0, mods: [], chord: 'LMB', label: 'Orbit' },
      { action: 'pan', button: 0, mods: ['any-nav-mod'], chord: 'Ctrl/Shift+LMB', label: 'Pan' },
      { action: 'zoom', button: 1, mods: [], chord: 'MMB', label: 'Zoom' },
      { action: 'pan', button: 2, mods: [], chord: 'RMB', label: 'Pan' },
      { action: 'zoom', wheel: true, mods: [], chord: 'Wheel', label: 'Zoom' },
    ] },
  };

  function getSavedNavigationLayout() {
    try {
      const name = localStorage.getItem('markata:3d-nav-layout');
      return navigationLayouts[name] ? name : 'solidworks';
    } catch {
      return 'solidworks';
    }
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

  function renderNavigation(widget, state) {
    const select = widget.querySelector('[data-markata-nav-layout]');
    const host = widget.querySelector('[data-markata-nav-bindings]');
    const layout = navigationLayouts[state.navLayout];
    if (!select || !host || !layout) return;
    select.value = state.navLayout;
    host.replaceChildren();
    for (const binding of layout.bindings) {
      const row = document.createElement('span');
      row.className = 'md-3d-model-binding';
      row.dataset.action = binding.action;
      row.setAttribute('role', 'listitem');
      const hasModifier = (binding.mods || []).some((modifier) => ['ctrl', 'shift', 'alt', 'any-nav-mod'].includes(modifier));
      const active = state.activeBinding === binding
        || (!state.activeBinding && hasModifier && bindingMatchesModifiers(binding, state.modifiers));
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

  function bindCADNavigation(element, widget, state, camera, controls, THREE) {
    let drag = null;
    const getBinding = (event) => navigationLayouts[state.navLayout].bindings.find((binding) => (
      !binding.wheel && binding.button === event.button && bindingMatchesModifiers(binding, modifiersFor(event))
    ));
    const onPointerMove = (event) => {
      if (!drag || drag.pointerId !== event.pointerId) return;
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
    };
    const onPointerDown = (event) => {
      state.viewTransition = null;
      if (event.pointerType !== 'mouse') return;
      event.preventDefault();
      event.stopImmediatePropagation();
      const binding = getBinding(event);
      if (!binding) return;
      drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, action: binding.action };
      element.setPointerCapture(event.pointerId);
      state.activeBinding = binding;
      renderNavigation(widget, state);
    };
    const onPointerUp = (event) => {
      if (drag?.pointerId !== event.pointerId) return;
      drag = null;
      state.activeBinding = null;
      renderNavigation(widget, state);
    };
    const onWheel = (event) => {
      state.viewTransition = null;
      const binding = navigationLayouts[state.navLayout].bindings.find((item) => item.wheel);
      if (!binding) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      state.activeBinding = binding;
      renderNavigation(widget, state);
      zoomCameraBy(camera, controls, event.deltaY);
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
      state.activeBinding = null;
      state.modifiers = { ctrl: false, shift: false, alt: false };
      window.clearTimeout(state.wheelTimer);
      renderNavigation(widget, state);
    };
    element.addEventListener('pointerdown', onPointerDown, true);
    element.addEventListener('pointermove', onPointerMove, true);
    element.addEventListener('wheel', onWheel, { capture: true, passive: false });
    element.addEventListener('contextmenu', onContextMenu, true);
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
      window.removeEventListener('pointerup', onPointerUp, true);
      window.removeEventListener('pointercancel', onPointerUp, true);
      window.removeEventListener('keydown', updateModifiers, true);
      window.removeEventListener('keyup', updateModifiers, true);
      window.removeEventListener('blur', clearNavigation);
      window.clearTimeout(state.wheelTimer);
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
        if (!adapter.ready(three)) await loadScript(adapter.loader);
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

  // Adapters return an owned Object3D, not just a BufferGeometry. Future
  // scene formats can retain materials, transforms and assembly hierarchies.
  function createSTLModel(THREE, buffer) {
    let geometry = new THREE.STLLoader().parse(buffer);
    try {
      if (THREE.BufferGeometryUtils && !geometry.index) {
        const smoothed = THREE.BufferGeometryUtils.mergeVertices(geometry, 0.0001);
        geometry.dispose();
        geometry = smoothed;
        geometry.computeVertexNormals();
      }
      const material = new THREE.MeshStandardMaterial({
        color: 0x8294a9,
        metalness: 0.0,
        roughness: 0.84,
      });
      return new THREE.Mesh(geometry, material);
    } catch (error) {
      geometry.dispose();
      throw error;
    }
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

  function disposeViewer(state) {
    state.closed = true;
    if (state.animationFrame) cancelAnimationFrame(state.animationFrame);
    if (state.resizeObserver) state.resizeObserver.disconnect();
    if (state.fallbackResize) window.removeEventListener('resize', state.fallbackResize);
    if (state.abortController) state.abortController.abort();
    if (state.disposeOrbitInput) state.disposeOrbitInput();
    if (state.disposeFullscreen) state.disposeFullscreen();
    if (state.keyboardHandler) state.mount.removeEventListener('keydown', state.keyboardHandler);
    if (state.controls) state.controls.dispose();
    disposeModel(state.model);
    if (state.renderer) {
      state.renderer.dispose();
      state.renderer.domElement.remove();
    }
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

  function handleViewerKeydown(event, camera, controls, THREE, fitCamera, setView) {
    const step = Math.PI / 36;
    const stepPixels = step / 0.009;
    let handled = true;
    if (event.altKey || event.ctrlKey || event.metaKey) return;

    if (event.key.startsWith('Arrow')) {
      const dx = event.key === 'ArrowRight' ? stepPixels : event.key === 'ArrowLeft' ? -stepPixels : 0;
      const dy = event.key === 'ArrowDown' ? stepPixels : event.key === 'ArrowUp' ? -stepPixels : 0;
      rotateCameraBy(camera, controls, THREE, dx, dy);
    } else if (event.key.toLowerCase() === 'f') {
      fitCamera();
    } else if (event.key === '+' || event.key === '=' || event.key === 'Add') {
      if (camera.isOrthographicCamera) {
        camera.zoom = Math.min(controls.maxZoom, camera.zoom * 1.2);
        camera.updateProjectionMatrix();
      } else {
        const offset = camera.position.clone().sub(controls.target);
        offset.setLength(Math.max(controls.minDistance, offset.length() / 1.2));
        camera.position.copy(controls.target).add(offset);
      }
      controls.update();
    } else if (event.key === '-' || event.key === '_' || event.key === 'Subtract') {
      if (camera.isOrthographicCamera) {
        camera.zoom = Math.max(controls.minZoom, camera.zoom / 1.2);
        camera.updateProjectionMatrix();
      } else {
        const offset = camera.position.clone().sub(controls.target);
        offset.setLength(Math.min(controls.maxDistance, offset.length() * 1.2));
        camera.position.copy(controls.target).add(offset);
      }
      controls.update();
    } else if (event.key === '0') {
      setView('iso');
    } else if (event.key === '1') {
      setView('front');
    } else if (event.key === '2') {
      setView('top');
    } else if (event.key === '3') {
      setView('right');
    } else {
      handled = false;
    }

    if (handled) {
      event.preventDefault();
      event.stopPropagation();
    }
  }

  async function openViewer(widget, trigger) {
    if (activeViewers.has(widget)) return;

    const stage = widget.querySelector('.md-3d-model-viewer');
    const mount = widget.querySelector('.md-3d-model-canvas');
    if (!stage || !mount) return;

    const state = {
      closed: false,
      mount,
      navLayout: getSavedNavigationLayout(),
      modifiers: { ctrl: false, shift: false, alt: false },
      activeBinding: null,
    };
    activeViewers.set(widget, state);
    renderNavigation(widget, state);
    trigger.hidden = true;
    trigger.setAttribute('aria-expanded', 'true');
    stage.hidden = false;
    const fitButton = widget.querySelector('.md-3d-model-fit');
    if (fitButton) fitButton.disabled = true;
    setStatus(widget, 'Loading the 3D model…');

    try {
      const adapter = getModelAdapter(widget);
      const THREE = await ensureThree(adapter);
      if (state.closed) return;

      const rawSource = widget.dataset.modelUrl;
      const source = new URL(rawSource, document.baseURI);
      if (!['http:', 'https:'].includes(source.protocol) || source.username || source.password) {
        throw new Error('Unsupported model URL');
      }
      // Legacy widgets were exclusively trusted Dropper URLs. New direct
      // assets use normal same-origin credentials and never forward cookies
      // to arbitrary external hosts.
      const dropper = widget.dataset.modelSource === 'dropper' ||
        (!widget.dataset.modelSource && widget.hasAttribute('data-markata-stl-model'));
      // Dropper may have an older edge-cached response for the bare file URL
      // without the current CORS headers. A viewer-specific query key gets a
      // fresh response while keeping the source URL and its access options.
      if (dropper) adapter.prepareURL(source);
      state.abortController = new AbortController();
      let buffer;
      if (!dropper && window.markataEditorPreview && window.parent !== window &&
          !/^[a-z][a-z0-9+.-]*:/i.test(rawSource) && !rawSource.startsWith('//')) {
        buffer = await requestWorkspaceModel(rawSource, state.abortController.signal);
      } else {
        const response = await fetch(source.href, {
          credentials: dropper ? 'include' : 'same-origin',
          signal: state.abortController.signal,
        });
        if (!response.ok) throw new Error(`Model request failed (${response.status})`);
        buffer = await response.arrayBuffer();
      }
      if (state.closed) return;
      const object = await adapter.createModel(THREE, buffer);
      if (state.closed) {
        disposeModel(object);
        return;
      }
      state.model = object;
      const { model, radius } = prepareModel(THREE, object, source);

      const scene = new THREE.Scene();
      scene.background = new THREE.Color(0x0b1118);
      scene.add(model);
      scene.add(new THREE.HemisphereLight(0xeef2f7, 0x536073, 0.65));
      const keyLight = new THREE.DirectionalLight(0xffffff, 1.05);
      keyLight.position.set(radius * -1.5, radius * -2, radius * 3);
      scene.add(keyLight);
      const fillLight = new THREE.DirectionalLight(0xe4e9f2, 0.38);
      fillLight.position.set(radius * 2, radius, radius * 0.5);
      scene.add(fillLight);

      const width = Math.max(mount.clientWidth, 1);
      const height = Math.max(mount.clientHeight, 1);
      const aspect = width / height;
      let cameraHalfHeight = radius * 1.5;
      const projection = source.searchParams.get('projection');
      let camera;
      if (projection === 'perspective') {
        camera = new THREE.PerspectiveCamera(35, aspect, radius / 1000, radius * 40);
      } else {
        camera = new THREE.OrthographicCamera(
          -cameraHalfHeight * aspect,
          cameraHalfHeight * aspect,
          cameraHalfHeight,
          -cameraHalfHeight,
          radius / 1000,
          radius * 40,
        );
      }
      camera.up.set(0, 0, 1);
      camera.position.set(radius * 2.1, -radius * 2.4, radius * 1.8);
      camera.lookAt(0, 0, 0);

      const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: false });
      state.renderer = renderer;
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.setSize(width, height);
      renderer.outputEncoding = THREE.sRGBEncoding;
      renderer.toneMapping = THREE.ACESFilmicToneMapping;
      renderer.toneMappingExposure = 1.0;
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
      state.disposeOrbitInput = bindCADNavigation(renderer.domElement, widget, state, camera, controls, THREE);
      const viewCube = widget.querySelector('.md-3d-model-view-cube');
      state.viewer = stage;
      state.setCameraView = (name) => beginCameraView(state, camera, controls, THREE, name);
      state.toggleFullscreen = async () => {
        if (document.fullscreenElement === stage) {
          await document.exitFullscreen().catch(() => stage.classList.add('is-expanded'));
        } else if (stage.classList.contains('is-expanded')) {
          stage.classList.remove('is-expanded');
        } else if (stage.requestFullscreen) {
          await stage.requestFullscreen().catch(() => stage.classList.add('is-expanded'));
        } else {
          stage.classList.add('is-expanded');
        }
        updateFullscreenButton(widget, stage);
      };
      state.exitFullscreen = () => {
        stage.classList.remove('is-expanded');
        if (document.fullscreenElement === stage) document.exitFullscreen().catch(() => {});
      };
      const fullscreenChange = () => updateFullscreenButton(widget, stage);
      const fullscreenEscape = (event) => {
        if (event.key === 'Escape' && stage.classList.contains('is-expanded')) {
          stage.classList.remove('is-expanded');
          updateFullscreenButton(widget, stage);
        }
      };
      document.addEventListener('fullscreenchange', fullscreenChange);
      window.addEventListener('keydown', fullscreenEscape);
      state.disposeFullscreen = () => {
        document.removeEventListener('fullscreenchange', fullscreenChange);
        window.removeEventListener('keydown', fullscreenEscape);
        stage.classList.remove('is-expanded');
        updateFullscreenButton(widget, stage);
      };
      updateFullscreenButton(widget, stage);

      const fitCamera = () => {
        state.viewTransition = null;
        const bounds = new THREE.Box3().setFromObject(model);
        if (bounds.isEmpty()) return;
        const center = bounds.getCenter(new THREE.Vector3());
        const sphere = bounds.getBoundingSphere(new THREE.Sphere());
        const fitRadius = Math.max(sphere.radius, 0.01);
        let direction = camera.position.clone().sub(controls.target);
        if (direction.lengthSq() < 0.0001) direction.set(1, -1, 0.8);
        direction.normalize();

        controls.reset();
        controls.target.copy(center);
        const nextAspect = Math.max(mount.clientWidth / Math.max(mount.clientHeight, 1), 0.01);
        let distance = fitRadius * 2;
        if (camera.isOrthographicCamera) {
          cameraHalfHeight = fitRadius * 1.12 * Math.max(1, 1 / nextAspect);
          camera.zoom = 1;
          camera.left = -cameraHalfHeight * nextAspect;
          camera.right = cameraHalfHeight * nextAspect;
          camera.top = cameraHalfHeight;
          camera.bottom = -cameraHalfHeight;
        } else {
          const halfVerticalFov = THREE.MathUtils.degToRad(camera.fov) / 2;
          const halfHorizontalFov = Math.atan(Math.tan(halfVerticalFov) * nextAspect);
          distance = fitRadius / Math.sin(Math.min(halfVerticalFov, halfHorizontalFov)) * 1.12;
          camera.aspect = nextAspect;
          camera.near = Math.max(0.001, distance - fitRadius * 2);
          camera.far = Math.max(distance + fitRadius * 2, camera.near + 1);
          controls.maxDistance = Math.max(radius * 20, distance * 2);
        }
        camera.position.copy(center).addScaledVector(direction, distance);
        camera.lookAt(center);
        camera.updateProjectionMatrix();
        controls.update();
        controls.saveState();
      };
      state.fitCamera = fitCamera;
      fitCamera();
      if (fitButton) fitButton.disabled = false;
      updateViewCube(viewCube, camera, controls.target, THREE);

      state.keyboardHandler = (event) => {
        if (!event.altKey && !event.ctrlKey && !event.metaKey &&
            (event.key.startsWith('Arrow') || ['+', '=', '-', '_', 'Add', 'Subtract', 'f', 'F'].includes(event.key))) {
          state.viewTransition = null;
        }
        handleViewerKeydown(event, camera, controls, THREE, fitCamera, state.setCameraView);
      };
      mount.addEventListener('keydown', state.keyboardHandler);
      mount.focus({ preventScroll: true });

      Object.assign(state, { renderer, controls });
      const resize = () => {
        if (state.closed) return;
        const nextWidth = Math.max(mount.clientWidth, 1);
        const nextHeight = Math.max(mount.clientHeight, 1);
        renderer.setSize(nextWidth, nextHeight);
        if (camera.isPerspectiveCamera) {
          camera.aspect = nextWidth / nextHeight;
        } else {
          cameraHalfHeight = Math.max(cameraHalfHeight, radius * 1.12 / Math.max(nextWidth / nextHeight, 0.01));
          camera.left = -cameraHalfHeight * nextWidth / nextHeight;
          camera.right = cameraHalfHeight * nextWidth / nextHeight;
          camera.top = cameraHalfHeight;
          camera.bottom = -cameraHalfHeight;
        }
        camera.updateProjectionMatrix();
      };
      if (window.ResizeObserver) {
        state.resizeObserver = new ResizeObserver(resize);
        state.resizeObserver.observe(mount);
      } else {
        state.fallbackResize = resize;
        window.addEventListener('resize', resize);
      }
      setStatus(widget, '');

      const render = (now = performance.now()) => {
        if (state.closed) return;
        if (!advanceCameraView(state, camera, controls, THREE, now)) controls.update();
        updateViewCube(viewCube, camera, controls.target, THREE);
        renderer.render(scene, camera);
        state.animationFrame = requestAnimationFrame(render);
      };
      render();
    } catch (error) {
      if (state.closed || error.name === 'AbortError') return;
      disposeViewer(state);
      activeViewers.delete(widget);
      stage.hidden = false;
      trigger.hidden = true;
      trigger.setAttribute('aria-expanded', 'false');
      setStatus(widget, 'Could not load this model. Check the file link and try again.');
      console.error('Markata 3D viewer failed to load a model:', error);
    }
  }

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
      if (widget) openViewer(widget, trigger);
      return;
    }

    const close = event.target.closest('.md-3d-model-close');
    if (!close) return;
    const widget = close.closest(viewerSelector);
    const state = widget && activeViewers.get(widget);
    if (!widget) return;
    if (state) {
      if (state.exitFullscreen) state.exitFullscreen();
      disposeViewer(state);
      activeViewers.delete(widget);
    }
    widget.querySelector('.md-3d-model-viewer').hidden = true;
    const fitButton = widget.querySelector('.md-3d-model-fit');
    if (fitButton) fitButton.disabled = true;
    const triggerButton = widget.querySelector('.md-3d-model-trigger');
    triggerButton.hidden = false;
    triggerButton.setAttribute('aria-expanded', 'false');
    triggerButton.focus({ preventScroll: true });
    setStatus(widget, '');
  });

  document.addEventListener('change', (event) => {
    const select = event.target.closest('[data-markata-nav-layout]');
    if (!select || !navigationLayouts[select.value]) return;
    const widget = select.closest(viewerSelector);
    const state = widget && activeViewers.get(widget);
    if (!state) return;
    state.navLayout = select.value;
    state.activeBinding = null;
    try {
      localStorage.setItem('markata:3d-nav-layout', state.navLayout);
    } catch {
      // Keep the selected layout for the current viewer if storage is unavailable.
    }
    renderNavigation(widget, state);
  });
})();
