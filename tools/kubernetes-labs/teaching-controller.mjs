import {
  admitBytes, byteSize, frozen, jobBatch, jobPod, jobStatus, markerBatch, markerPod, modelProvenance, teachingLimits,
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
export function createTeachingController(cluster, dispose, profile = "marker-v1") {
  const models = new Map();
  const native = new Map();
  const attempted = new Set();
  const ownedPods = new Map();
  const podModels = new Map();
  const terminal = new Map();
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
      profile, version: 1, ...modelProvenance, valid: !closed,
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
      [...ownedPods.entries()], [...podModels.entries()], [...terminal.entries()],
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
      podModels.clear();
      terminal.clear();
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
    const due = profile === "job-v1" ? (jobPayload().length ? [elapsed()] : [])
      : [...models.values()].filter(model => !attempted.has(model.name)).map(model => model.dueMs);
    if (due.length === 0) return;
    const delay = Math.max(0, Math.min(...due) - elapsed());
    timer = cluster.clock.setTimeout(() => {
      timer = undefined;
      kick();
    }, delay);
  }
  function jobPayload() {
    const payload = [];
    for (const model of models.values()) {
      if (["Complete", "Failed"].includes(model.status.phase)) continue;
      const { succeeded, failed, active } = model.status;
      const count = Math.min(model.parallelism - active, model.completions - succeeded - active,
        model.backoffLimit + 1 - failed - active,
        model.completions + model.backoffLimit - [...podModels.values()].filter(name => name === model.name).length);
      const previous = [...podModels.values()].filter(name => name === model.name).length;
      for (let i = 1; i <= count; i++) payload.push({ model, pod: jobPod(model, previous + i) });
    }
    return payload;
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
    const due = profile === "job-v1" ? jobPayload()
      : [...models.values()].filter(model => !attempted.has(model.name) && model.dueMs <= elapsed())
        .map(model => ({ model, pod: markerPod(model) }));
    if (attempted.size + due.length > teachingLimits.creations) throw new RangeError("Teaching native creation budget exceeded");
    const payload = due.map(item => item.pod);
    admit(models, native, payload);
    for (const { model, pod } of due) {
      attempted.add(profile === "job-v1" ? pod.metadata.name : model.name);
      podModels.set(pod.metadata.name, model.name);
    }
    if (payload.length) {
      activePayload = payload;
      staged = { models: new Map(models), native: new Map(native) };
      admit(staged.models, staged.native, payload);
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
              || created.metadata.labels?.["teaching.markata.dev/profile"] !== profile
              || ownedPods.has(uid)
              || (staged.native.has(creatingName) && staged.native.get(creatingName).uid !== uid)) {
            throw new Error("Teaching Pod creation provenance mismatch");
          }
          ownedPods.set(uid, creatingName);
          if (profile === "job-v1") {
            const name = podModels.get(creatingName);
            const model = staged.models.get(name);
            staged.models.set(name, { ...model, status: jobStatus(model, jobRecords(name, staged.native)) });
          }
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
      const modelName = profile === "job-v1" ? podModels.get(name)
        : typeof name === "string" ? name.slice("teaching-".length) : undefined;
      const trackedName = models.has(modelName) && (profile === "job-v1" || name === `teaching-${modelName}`);
      const jobName = profile === "job-v1" && typeof name === "string"
        && [...models.keys()].some(key => name.startsWith(`teaching-${key}-`));
      const ownedName = ownedPods.get(uid);
      if (!trackedName && !jobName && ownedName === undefined) return;
      consumeWork();
      if (!trackedName || pod.metadata.namespace !== "default"
          || pod.metadata.labels?.["teaching.markata.dev/profile"] !== profile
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
        if (profile === "job-v1" && !terminal.has(uid)) throw new Error("Teaching active Pod disappeared");
        nextNative.delete(name);
      } else {
        const phase = pod.status?.phase ?? "Unknown";
        const exitCode = pod.status?.containerStatuses?.find(container => container.name === "task")?.state?.terminated?.exitCode;
        if (profile === "job-v1" && ["Succeeded", "Failed"].includes(phase)) {
          if (!Number.isInteger(exitCode) || (phase === "Succeeded" ? exitCode !== 0 : exitCode === 0)) {
            throw new Error("Teaching terminal Pod exit evidence mismatch");
          }
          const prior = terminal.get(uid);
          if (prior && (prior.phase !== phase || prior.exitCode !== exitCode)) {
            throw new Error("Teaching terminal Pod evidence changed");
          }
          terminal.set(uid, { name, phase, exitCode });
        }
        nextNative.set(name, {
          kind: "Pod", name, uid: pod.metadata.uid ?? null,
          phase: terminal.get(uid)?.phase ?? phase, ...(profile === "job-v1" && { exitCode: terminal.get(uid)?.exitCode ?? null }),
          provenance: "native-engine",
          label: "Native engine Pod (created by Markata model)",
        });
      }
      const nextModels = new Map(sourceModels);
      const model = sourceModels.get(modelName);
      const records = jobRecords(modelName, nextNative);
      nextModels.set(modelName, { ...model, status: profile === "job-v1" ? jobStatus(model, records)
        : { ...modelProvenance, phase: event === "delete" ? "Missing" : "Observed" } });
      admit(nextModels, nextNative);
      if (staged) {
        staged = { models: nextModels, native: nextNative };
        return;
      }
      models.set(modelName, nextModels.get(modelName));
      native.clear();
      for (const [key, value] of nextNative) native.set(key, value);
      notify();
      if (profile === "job-v1") schedule();
    } catch (error) { invalidate(error); }
  }
  function jobRecords(modelName, sourceNative) {
    return [...podModels.entries()].filter(([, owner]) => owner === modelName)
      .map(([name]) => [...terminal.values()].find(record => record.name === name)
        ?? sourceNative.get(name) ?? { phase: "Pending" });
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
      const due = profile === "job-v1" ? jobPayload().length > 0
        : [...models.values()].some(model => !attempted.has(model.name) && model.dueMs <= elapsed());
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
      if (profile !== "marker-v1") throw new TypeError("Unsupported teaching operation");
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
    createJobs(inputs) {
      ensureOpen();
      if (profile !== "job-v1") throw new TypeError("Unsupported teaching operation");
      if (running || stepping) throw new Error("Teaching controller is busy");
      const batch = jobBatch(inputs, models);
      const next = new Map(models);
      for (const model of batch) next.set(model.name, model);
      admit(next, native);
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
