import {
  admitBytes, byteSize, cronBatch, cronMinutes, frozen, jobBatch, jobPod, jobStatus, markerBatch, markerPod,
  modelProvenance, nextCronBoundary, teachingLimits,
} from "./teaching-models.mjs";

export function deadline(promise, ms, operation) {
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
  const isJob = profile === "job-v1" || profile === "cronjob-v1";
  const nativeProfile = isJob ? "job-v1" : profile;
  const cronJobs = new Map();
  const models = new Map();
  const native = new Map();
  const attempted = new Set();
  const ownedPods = new Map();
  const podModels = new Map();
  const terminal = new Map();
  const listeners = new Set();
  const startedAt = cluster.clock.nowMs();
  let timer;
  let timerDue;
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
    const cronViews = [...cronJobs.values()].map(model => {
      const jobs = [...nextModels.values()].filter(job => job.cronJob === model.name);
      return { ...model, nextRunMs: nextCronBoundary(cronMinutes(model.schedule), cluster.clock.nowMs()),
        status: { ...model.status, active: jobs.filter(job => !["Complete", "Failed"].includes(job.status.phase)).length,
          successful: jobs.filter(job => job.status.phase === "Complete").length,
          failed: jobs.filter(job => job.status.phase === "Failed").length } };
    });
    const value = {
      profile, version: 1, ...modelProvenance, valid: !closed,
      ...(profile === "cronjob-v1" && { clockMs: cluster.clock.nowMs(), elapsedMs: elapsed(), cronJobs: cronViews }),
      models: [...nextModels.values()].sort((a, b) => a.name.localeCompare(b.name)),
      native: [...nextNative.values()].sort((a, b) => a.name.localeCompare(b.name)),
      usage: { models: nextModels.size + cronJobs.size, creations: attempted.size, work: turns,
        retainedBytes: byteSize([[...nextModels.values()], [...nextNative.values()], ...cronViews]) },
    };
    admitBytes(value, teachingLimits.snapshotBytes);
    return frozen(value);
  }
  function admit(nextModels, nextNative, payload = []) {
    admitBytes([[...nextModels.values()], [...nextNative.values()], payload,
      [...ownedPods.entries()], [...podModels.entries()], [...terminal.entries()], [...cronJobs.values()],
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
      timerDue = undefined;
      listeners.clear();
      models.clear();
      cronJobs.clear();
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
    if (closed) return;
    const due = isJob ? [
      ...(jobPayload().length ? [elapsed()] : []),
      ...[...cronJobs.values()].map(model => nextCronBoundary(cronMinutes(model.schedule), model.processedThroughMs) - startedAt),
    ]
      : [...models.values()].filter(model => !attempted.has(model.name)).map(model => model.dueMs);
    if (due.length === 0) return;
    const earliest = Math.min(...due);
    if (timer !== undefined && timerDue <= earliest) return;
    if (timer !== undefined) cluster.clock.clearTimeout(timer);
    timerDue = earliest;
    const delay = Math.max(0, earliest - elapsed());
    timer = cluster.clock.setTimeout(() => {
      timer = undefined;
      timerDue = undefined;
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
  function trimCronHistory() {
    for (const cron of cronJobs.values()) {
      let trimmed = 0;
      for (const [phase, limit] of [["Complete", cron.successfulJobsHistoryLimit], ["Failed", cron.failedJobsHistoryLimit]]) {
        const jobs = [...models.values()].filter(job => job.cronJob === cron.name && job.status.phase === phase)
          .sort((a, b) => a.scheduledAtMs - b.scheduledAtMs);
        for (const job of jobs.slice(0, Math.max(0, jobs.length - limit))) {
          models.delete(job.name);
          for (const [name, owner] of podModels) if (owner === job.name) native.delete(name);
          trimmed++;
        }
      }
      if (trimmed) cronJobs.set(cron.name, { ...cron, status: { ...cron.status, trimmed: cron.status.trimmed + trimmed } });
    }
  }
  function reconcileCronJobs() {
    const now = cluster.clock.nowMs();
    for (const cron of cronJobs.values()) {
      const due = [];
      for (let at = nextCronBoundary(cronMinutes(cron.schedule), cron.processedThroughMs); at <= now;
        at = nextCronBoundary(cronMinutes(cron.schedule), at)) due.push(at);
      const eligible = due.filter(at => now - at <= cron.startingDeadlineSeconds * 1000);
      const recent = eligible.slice(-cron.maxMissedRuns);
      const status = { ...cron.status, expired: cron.status.expired + due.length - eligible.length,
        missed: cron.status.missed + eligible.length - recent.length };
      const decisions = [...cron.decisions];
      for (const at of recent) {
        const identity = `${cron.name}-${at / 60000}`;
        const active = [...models.values()].some(job => job.cronJob === cron.name && !["Complete", "Failed"].includes(job.status.phase));
        const reason = cron.suspend ? "Suspended" : status.created >= cron.maxRuns ? "RunLimit"
          : active ? "SkippedForbid" : "Created";
        if (reason === "Created") {
          const [job] = jobBatch([{ ...cron.job, name: cron.name }], new Map());
          models.set(identity, { ...job, name: identity, cronJob: cron.name, scheduleIdentity: identity, scheduledAtMs: at });
          status.created++;
        } else status.skipped++;
        decisions.push({ ...modelProvenance, identity, scheduledAtMs: at, reason });
      }
      cronJobs.set(cron.name, { ...cron, status, decisions: decisions.slice(-2), processedThroughMs: now });
    }
    admit(models, native);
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
    trimCronHistory();
    reconcileCronJobs();
    const due = isJob ? jobPayload()
      : [...models.values()].filter(model => !attempted.has(model.name) && model.dueMs <= elapsed())
        .map(model => ({ model, pod: markerPod(model) }));
    if (attempted.size + due.length > teachingLimits.creations) throw new RangeError("Teaching native creation budget exceeded");
    const payload = due.map(item => item.pod);
    admit(models, native, payload);
    for (const { model, pod } of due) {
      attempted.add(isJob ? pod.metadata.name : model.name);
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
              || created.metadata.labels?.["teaching.markata.dev/profile"] !== nativeProfile
              || ownedPods.has(uid)
              || (staged.native.has(creatingName) && staged.native.get(creatingName).uid !== uid)) {
            throw new Error("Teaching Pod creation provenance mismatch");
          }
          ownedPods.set(uid, creatingName);
          if (isJob) {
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
    trimCronHistory();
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
      const modelName = isJob ? podModels.get(name)
        : typeof name === "string" ? name.slice("teaching-".length) : undefined;
      const trackedName = models.has(modelName) && (isJob || name === `teaching-${modelName}`);
      const retiredName = profile === "cronjob-v1" && podModels.has(name) && !models.has(modelName);
      const jobName = isJob && typeof name === "string"
        && [...models.keys()].some(key => name.startsWith(`teaching-${key}-`));
      const ownedName = ownedPods.get(uid);
      if (!trackedName && !jobName && !retiredName && ownedName === undefined) return;
      consumeWork();
      if ((!trackedName && !retiredName) || pod.metadata.namespace !== "default"
          || pod.metadata.labels?.["teaching.markata.dev/profile"] !== nativeProfile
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
        if (isJob && !terminal.has(uid)) throw new Error("Teaching active Pod disappeared");
        nextNative.delete(name);
      } else {
        const phase = pod.status?.phase ?? "Unknown";
        const exitCode = pod.status?.containerStatuses?.find(container => container.name === "task")?.state?.terminated?.exitCode;
        if (isJob && ["Succeeded", "Failed"].includes(phase)) {
          if (!Number.isInteger(exitCode) || (phase === "Succeeded" ? exitCode !== 0 : exitCode === 0)) {
            throw new Error("Teaching terminal Pod exit evidence mismatch");
          }
          const prior = terminal.get(uid);
          if (prior && (prior.phase !== phase || prior.exitCode !== exitCode)) {
            throw new Error("Teaching terminal Pod evidence changed");
          }
          terminal.set(uid, { name, phase, exitCode });
        }
        if (retiredName) return;
        nextNative.set(name, {
          kind: "Pod", name, uid: pod.metadata.uid ?? null,
          phase: terminal.get(uid)?.phase ?? phase, ...(isJob && { exitCode: terminal.get(uid)?.exitCode ?? null }),
          provenance: "native-engine",
          label: "Native engine Pod (created by Markata model)",
        });
      }
      if (retiredName) return;
      const nextModels = new Map(sourceModels);
      const model = sourceModels.get(modelName);
      const records = jobRecords(modelName, nextNative);
      nextModels.set(modelName, { ...model, status: isJob ? jobStatus(model, records)
        : { ...modelProvenance, phase: event === "delete" ? "Missing" : "Observed" } });
      admit(nextModels, nextNative);
      if (staged) {
        staged = { models: nextModels, native: nextNative };
        return;
      }
      models.set(modelName, nextModels.get(modelName));
      native.clear();
      for (const [key, value] of nextNative) native.set(key, value);
      trimCronHistory();
      notify();
      if (isJob) schedule();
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
      const due = isJob ? jobPayload().length > 0
        || [...cronJobs.values()].some(model => nextCronBoundary(cronMinutes(model.schedule), model.processedThroughMs) <= cluster.clock.nowMs())
        : [...models.values()].some(model => !attempted.has(model.name) && model.dueMs <= elapsed());
      if (!due) break;
      if (timer !== undefined) cluster.clock.clearTimeout(timer);
      timer = undefined;
      timerDue = undefined;
      kick();
    }
    if (failure) throw failure;
    ensureOpen();
    return snapshotFor();
  }
  return Object.freeze({
    createCronJobs(inputs) {
      ensureOpen();
      if (profile !== "cronjob-v1") throw new TypeError("Unsupported teaching operation");
      if (running || stepping) throw new Error("Teaching controller is busy");
      const batch = cronBatch(inputs, cronJobs, cluster.clock.nowMs());
      admitBytes([[...cronJobs.values(), ...batch], [...models.values()], [...native.values()],
        [...ownedPods.entries()], [...podModels.entries()], [...terminal.entries()]]);
      for (const model of batch) cronJobs.set(model.name, model);
      try { admit(models, native); }
      catch (error) { for (const model of batch) cronJobs.delete(model.name); throw error; }
      schedule();
      notify();
      return snapshotFor();
    },
    setSuspended(name, suspend) {
      ensureOpen();
      if (profile !== "cronjob-v1") throw new TypeError("Unsupported teaching operation");
      if (running || stepping) throw new Error("Teaching controller is busy");
      if (!cronJobs.has(name) || typeof suspend !== "boolean") throw new TypeError("Unsupported CronJob suspension");
      const model = cronJobs.get(name);
      cronJobs.set(name, { ...model, suspend });
      notify();
      return snapshotFor();
    },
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
