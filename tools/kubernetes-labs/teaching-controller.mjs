import {
  admitBytes, byteSize, frozen, markerBatch, markerPod, modelProvenance, teachingLimits,
} from "./teaching-models.mjs";

function deadline(promise, ms, operation) {
  let timer;
  const bounded = Promise.race([
    promise,
    new Promise((_, reject) => {
      timer = setTimeout(() => reject(new Error(`${operation} timed out after ${ms} ms`)), ms);
    }),
  ]).finally(() => clearTimeout(timer));
  return { bounded, cancel: () => clearTimeout(timer) };
}

// Internal trusted engine seam, not an author-supplied controller API.
export function createTeachingController(cluster, dispose) {
  const models = new Map();
  const native = new Map();
  const attempted = new Set();
  const ownedPods = new Map();
  const listeners = new Set();
  const startedAt = cluster.clock.nowMs();
  let timer;
  let watch;
  let running;
  let closed = false;
  let failure;
  let cleanup;
  let turns = 0;
  let stepTurns = null;
  let stepping = false;
  let staged;
  let applyTask;
  let applyDeadline;
  let activePayload = [];
  let creatingName;

  const elapsed = () => cluster.clock.nowMs() - startedAt;
  function ensureOpen() {
    if (closed) throw failure ?? new Error("Teaching generation is closed");
  }
  function snapshotFor(nextModels = models, nextNative = native) {
    const value = {
      profile: "marker-v1", version: 1, ...modelProvenance, valid: !closed,
      models: [...nextModels.values()].sort((a, b) => a.name.localeCompare(b.name)),
      native: [...nextNative.values()].sort((a, b) => a.name.localeCompare(b.name)),
      usage: { models: nextModels.size, creations: attempted.size, work: turns,
        retainedBytes: byteSize([[...nextModels.values()], [...nextNative.values()]]) },
    };
    admitBytes(value, teachingLimits.snapshotBytes);
    return frozen(value);
  }
  function admit(nextModels, nextNative, payload = []) {
    admitBytes([[...nextModels.values()], [...nextNative.values()], payload,
      [...ownedPods.entries()],
      ...(staged ? [[...models.values()], [...native.values()], activePayload] : [])]);
    snapshotFor(nextModels, nextNative);
  }
  function notify() {
    if (closed) return;
    const value = snapshotFor();
    try {
      for (const listener of listeners) listener(value);
    } catch (error) {
      invalidate(error);
      throw error;
    }
  }
  function stop(error) {
    if (!closed) {
      closed = true;
      failure = error ?? new Error("Teaching generation is closed");
      if (timer !== undefined) cluster.clock.clearTimeout(timer);
      timer = undefined;
      listeners.clear();
      models.clear();
      native.clear();
      staged = undefined;
      activePayload = [];
      creatingName = undefined;
      ownedPods.clear();
      applyDeadline?.cancel();
    }
    if (!cleanup) {
      let stopped;
      try { stopped = watch?.stop(); }
      catch (error) { stopped = Promise.reject(error); }
      cleanup = (async () => {
        const results = await Promise.allSettled([
          stopped,
          running,
          applyTask,
          Promise.resolve().then(dispose),
        ]);
        const errors = results.filter(result => result.status === "rejected" && result.reason !== failure)
          .map(result => result.reason);
        if (errors.length) throw new AggregateError(errors, "Teaching teardown failed");
      })();
      // Preserve rejection for close()/flush(), without an unhandled background rejection.
      cleanup.catch(() => {});
    }
    return deadline(cleanup, 5000, "Teaching teardown").bounded;
  }
  function invalidate(error) {
    stop(error).catch(() => {});
  }
  function schedule() {
    if (closed || timer !== undefined) return;
    const due = [...models.values()].filter(model => !attempted.has(model.name))
      .map(model => model.dueMs);
    if (due.length === 0) return;
    const delay = Math.max(0, Math.min(...due) - elapsed());
    timer = cluster.clock.setTimeout(() => {
      timer = undefined;
      kick();
    }, delay);
  }
  function consumeWork() {
    if (++turns > teachingLimits.work || (stepTurns !== null && ++stepTurns > teachingLimits.stepWork)) {
      throw new RangeError("Teaching controller work budget exceeded");
    }
  }
  async function reconcile() {
    ensureOpen();
    consumeWork();
    if (elapsed() > teachingLimits.simulatedMs) throw new RangeError("Teaching simulated time budget exceeded");
    const due = [...models.values()].filter(model => !attempted.has(model.name) && model.dueMs <= elapsed());
    if (attempted.size + due.length > teachingLimits.creations) throw new RangeError("Teaching native creation budget exceeded");
    const payload = due.map(markerPod);
    admit(models, native, payload);
    for (const model of due) attempted.add(model.name);
    if (payload.length) {
      activePayload = payload;
      staged = { models: new Map(models), native: new Map(native) };
      applyTask = Promise.resolve().then(async () => {
        for (const pod of payload) {
          ensureOpen();
          creatingName = pod.metadata.name;
          const created = await cluster.api.corev1.createNamespacedPod({
            namespace: "default", body: pod,
          });
          ensureOpen();
          const uid = created?.metadata?.uid;
          if (typeof uid !== "string" || uid.length === 0 || byteSize(uid) > 258
              || created.metadata.name !== creatingName
              || created.metadata.namespace !== "default"
              || created.metadata.labels?.["teaching.markata.dev/profile"] !== "marker-v1"
              || ownedPods.has(uid)
              || (staged.native.has(creatingName) && staged.native.get(creatingName).uid !== uid)) {
            throw new Error("Teaching Pod creation provenance mismatch");
          }
          ownedPods.set(uid, creatingName);
          admit(staged.models, staged.native);
          creatingName = undefined;
        }
      });
      applyDeadline = deadline(applyTask, 15000, "Teaching apply");
      await applyDeadline.bounded;
      applyDeadline = undefined;
      ensureOpen();
      applyTask = undefined;
      models.clear();
      native.clear();
      for (const [key, value] of staged.models) models.set(key, value);
      for (const [key, value] of staged.native) native.set(key, value);
      staged = undefined;
      activePayload = [];
    }
    notify();
  }
  function kick() {
    if (closed || running) return;
    const task = Promise.resolve().then(reconcile);
    running = task;
    task.catch(invalidate).finally(() => {
      if (running === task) running = undefined;
      schedule();
    });
  }
  function observe(event, pod) {
    if (closed || !["add", "update", "delete"].includes(event)) return;
    try {
      const name = pod?.metadata?.name;
      const uid = pod?.metadata?.uid;
      const modelName = typeof name === "string" ? name.slice("teaching-".length) : undefined;
      const trackedName = models.has(modelName) && name === `teaching-${modelName}`;
      const ownedName = ownedPods.get(uid);
      if (!trackedName && ownedName === undefined) return;
      consumeWork();
      if (!trackedName || pod.metadata.namespace !== "default"
          || pod.metadata.labels?.["teaching.markata.dev/profile"] !== "marker-v1"
          || typeof uid !== "string" || !uid
          || (ownedName !== name && creatingName !== name)) {
        throw new Error("Teaching Pod observation provenance mismatch");
      }
      const sourceModels = staged?.models ?? models;
      const sourceNative = staged?.native ?? native;
      const nextNative = new Map(sourceNative);
      const previous = nextNative.get(name);
      if (previous && previous.uid !== uid) throw new Error("Teaching Pod observation provenance mismatch");
      if (event === "delete") {
        if (previous?.uid !== pod.metadata.uid) return;
        nextNative.delete(name);
      } else {
        nextNative.set(name, {
          kind: "Pod", name, uid: pod.metadata.uid ?? null,
          phase: pod.status?.phase ?? "Unknown", provenance: "native-engine",
          label: "Native engine Pod (created by Markata model)",
        });
      }
      const nextModels = new Map(sourceModels);
      nextModels.set(modelName, { ...sourceModels.get(modelName),
        status: { ...modelProvenance, phase: event === "delete" ? "Missing" : "Observed" } });
      admit(nextModels, nextNative);
      if (staged) {
        staged = { models: nextModels, native: nextNative };
        return;
      }
      models.set(modelName, nextModels.get(modelName));
      native.clear();
      for (const [key, value] of nextNative) native.set(key, value);
      notify();
    } catch (error) { invalidate(error); }
  }
  try {
    watch = cluster.informer("pods", observe, {
      namespace: "default", onError: invalidate,
    });
    if (closed) {
      Promise.resolve(watch.stop()).catch(invalidate);
      throw failure;
    }
  } catch (error) {
    invalidate(error);
    throw error;
  }
  async function flush() {
    while (!closed) {
      if (running) { await running; continue; }
      const due = [...models.values()].some(model => !attempted.has(model.name) && model.dueMs <= elapsed());
      if (!due) break;
      if (timer !== undefined) cluster.clock.clearTimeout(timer);
      timer = undefined;
      kick();
    }
    if (failure) throw failure;
    ensureOpen();
    return snapshotFor();
  }
  return Object.freeze({
    createMarkers(inputs) {
      ensureOpen();
      if (running || stepping) throw new Error("Teaching controller is busy");
      const batch = markerBatch(inputs, models, elapsed());
      const next = new Map(models);
      for (const model of batch) next.set(model.name, model);
      admit(next, native, batch.map(markerPod));
      for (const model of batch) models.set(model.name, model);
      schedule();
      notify();
      return snapshotFor();
    },
    async step(ms) {
      ensureOpen();
      if (stepping || running) throw new Error("Teaching controller is busy");
      if (!Number.isInteger(ms) || ms < 0 || ms > teachingLimits.simulatedMs - elapsed()) {
        throw new RangeError("Teaching clock step exceeds the simulated time budget");
      }
      stepping = true;
      stepTurns = 0;
      try {
        if (!cluster.clock.isPaused()) cluster.clock.pause();
        cluster.clock.step(ms);
        // Include no-op clock advances in work accounting.
        if (!running) kick();
        return await flush();
      } finally { stepping = false; stepTurns = null; }
    },
    snapshot: () => snapshotFor(),
    subscribe(listener) {
      ensureOpen();
      if (typeof listener !== "function") throw new TypeError("Expected a teaching snapshot listener");
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    flush,
    close: () => stop(),
  });
}
