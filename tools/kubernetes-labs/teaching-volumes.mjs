import { BaseImage } from "@ngrok/webernetes";
import { deadline } from "./teaching-controller.mjs";
import { admitBytes, byteSize, frozen, modelProvenance, teachingLimits, teachingVersion } from "./teaching-models.mjs";

const value = "hello from the teaching volume";
const utf8 = text => new TextEncoder().encode(text);
const status = (phase, reason = phase) => ({ ...modelProvenance, phase, reason });
function fields(input, keys) {
  if (!input || Object.getPrototypeOf(input) !== Object.prototype
      || Object.keys(input).length !== keys.length || Object.keys(input).some(key => !keys.includes(key))) {
    throw new TypeError("Unsupported volume fields");
  }
}
function name(input) {
  if (typeof input !== "string" || !/^[a-z][a-z0-9-]{0,30}[a-z0-9]$|^[a-z]$/.test(input)) {
    throw new TypeError("Expected a generic volume DNS identity");
  }
}
function capacity(input) {
  if (!Number.isInteger(input) || input < 1 || input > 2048) throw new RangeError("Teaching capacity must be 1–2048 bytes");
}
function accessMode(input, provisioner = false) {
  if (input !== "ReadWriteOnce" && (provisioner || input !== "ReadWriteMany")) throw new TypeError("Unsupported teaching access mode");
}

// Private image-side store: no native mounts or author-supplied executable/data.
export function createVolumeController(cluster, dispose) {
  const classes = new Map(), claims = new Map(), volumes = new Map(), attempts = new Map();
  const native = new Map(), evidence = [], listeners = new Set();
  const startedAt = cluster.clock.nowMs();
  let closed = false, failure, cleanup, busy = false, applyTask, applying;
  let identities = 0, provisions = 0, creations = 0, sequence = 0, work = 0, stepWork = null;
  let deletionWait;
  let operationDeadline;
  let watch;
  function ensureOpen() { if (closed) throw failure ?? new Error("Teaching generation is closed"); }
  function available() { ensureOpen(); if (busy) throw new Error("Teaching controller is busy"); }
  function consume() {
    ensureOpen();
    if (++work > teachingLimits.work || (stepWork !== null && ++stepWork > teachingLimits.stepWork)) {
      throw new RangeError("Teaching controller work budget exceeded");
    }
  }
  function observedBytes(volumeName) {
    const latest = [...attempts.values()].findLast(attempt => attempt.volume === volumeName);
    if (latest?.operation === "write" && !evidence.some(item => item.uid === latest.uid)) return null;
    return evidence.findLast(item => item.volume === volumeName)?.bytes ?? (latest ? null : 0);
  }
  function projection() {
    return { profile: "volume-v1", version: 1, ...modelProvenance, valid: !closed,
      classes: [...classes.values()], claims: [...claims.values()],
      volumes: [...volumes.values()].map(({ content, attachment, ...volume }) => ({
        ...volume, bytes: observedBytes(volume.name),
        attachment: attachment ? { uid: attachment.uid, epoch: attachment.epoch } : null,
      })), native: [...native.values()], evidence: [...evidence],
      refusal: lastRefusal,
      usage: { models: classes.size + claims.size + volumes.size, creations, provisions, work,
        retainedBytes: byteSize(retained()) } };
  }
  let lastRefusal = null;
  function retained() {
    return [[...classes.values()], [...claims.values()], [...volumes.values()],
      [...attempts.values()], [...native.values()], evidence, applying, lastRefusal];
  }
  function snapshot() {
    const result = projection();
    admitBytes(result, teachingLimits.snapshotBytes);
    return frozen(result);
  }
  function admit() {
    if (classes.size + claims.size + volumes.size > teachingLimits.models) throw new RangeError("Teaching model budget exceeded");
    admitBytes(retained());
    snapshot();
  }
  function notify() {
    if (closed) return;
    try {
      admit();
      const result = snapshot();
      for (const listener of listeners) listener(result);
    } catch (error) { invalidate(error); throw error; }
  }
  function stop(error) {
    if (!closed) {
      closed = true;
      failure = error ?? new Error("Teaching generation is closed");
      listeners.clear();
      classes.clear(); claims.clear(); volumes.clear(); attempts.clear(); native.clear(); evidence.length = 0;
      applying = undefined; lastRefusal = null;
      operationDeadline?.cancel();
      deletionWait?.reject(failure);
      deletionWait = undefined;
    }
    if (!cleanup) {
      cleanup = Promise.allSettled([Promise.resolve().then(() => watch?.stop()),
        Promise.resolve().then(dispose), applyTask]).then(results => {
        const errors = results.filter(item => item.status === "rejected" && item.reason !== failure).map(item => item.reason);
        if (errors.length) throw new AggregateError(errors, "Teaching volume teardown failed");
      });
      cleanup.catch(() => {});
    }
    return deadline(cleanup, 5000, "Teaching teardown").bounded;
  }
  function invalidate(error) { stop(error).catch(() => {}); }
  async function boundedOperation(promise, operation) {
    const bound = deadline(promise, 15000, operation);
    operationDeadline = bound;
    try { return await bound.bounded; }
    finally { if (operationDeadline === bound) operationDeadline = undefined; }
  }
  function bindPending() {
    for (const claim of claims.values()) {
      if (claim.status.phase === "Bound") continue;
      const storage = classes.get(claim.className);
      const reason = !storage ? "ClassMissing" : storage.capacity < claim.capacity ? "CapacityMismatch"
        : storage.accessMode !== claim.accessMode ? "AccessModeMismatch"
          : provisions >= 2 ? "ProvisionLimit" : null;
      if (reason) { claim.status = status("Pending", reason); continue; }
      if (classes.size + claims.size + volumes.size >= teachingLimits.models) throw new RangeError("Teaching model budget exceeded");
      const volumeName = `volume-${provisions + 1}`;
      const volume = { apiVersion: teachingVersion, kind: "PersistentVolume", name: volumeName,
        ...modelProvenance, className: storage.name, capacity: storage.capacity, accessMode: storage.accessMode,
        reclaimPolicy: "Retain", claimIdentity: claim.identity, status: status("Bound"),
        content: "", epoch: 0, attachment: null };
      volumes.set(volumeName, volume);
      claim.volume = volumeName; claim.status = status("Bound"); provisions++;
    }
  }
  function transaction(action) {
    available();
    try { consume(); } catch (error) { invalidate(error); throw error; }
    const before = structuredClone({ classes: [...classes], claims: [...claims], volumes: [...volumes], identities, provisions });
    try { admitBytes([retained(), before]); action(); bindPending(); admitBytes([retained(), before]); admit(); }
    catch (error) {
      classes.clear(); claims.clear(); volumes.clear();
      for (const [key, item] of before.classes) classes.set(key, item);
      for (const [key, item] of before.claims) claims.set(key, item);
      for (const [key, item] of before.volumes) volumes.set(key, item);
      identities = before.identities; provisions = before.provisions;
      throw error;
    }
    try { notify(); } catch (error) { invalidate(error); throw error; }
    return snapshot();
  }
  function active(attempt) {
    ensureOpen();
    const volume = volumes.get(attempt.volume);
    if (!volume || volume.attachment?.name !== attempt.name || volume.epoch !== attempt.epoch
        || volume.attachment.uid !== attempt.uid || attempt.deleting
        || claims.get(attempt.claimName)?.identity !== attempt.claimIdentity) {
      throw new Error("Teaching attachment epoch fenced");
    }
    return volume;
  }
  function publish(attempt) {
    const pod = native.get(attempt.name);
    if (!attempt.result || !pod || pod.uid !== attempt.uid || pod.phase !== "Succeeded") return;
    if (pod.exitCode !== 0) throw new Error("Teaching volume exit evidence mismatch");
    if (!evidence.some(item => item.uid === pod.uid)) evidence.push({
      ...attempt.result, uid: pod.uid, pod: pod.name, ...{ provenance: "native-engine",
        label: "Actual native engine image run · Markata teaching store" },
    });
  }
  async function execute(ctx, argv) {
    const attempt = attempts.get(argv[1]);
    try {
      if (!attempt || argv.length !== 2 || argv[0] !== "volume-task") throw new Error("Teaching image provenance mismatch");
      await ctx.sleep(1000);
      consume();
      const metadata = ctx.pod.config.metadata;
      if (metadata.uid !== attempt.uid || metadata.name !== attempt.name || metadata.namespace !== "default" || ctx.err()) {
        throw new Error("Teaching image Pod provenance mismatch");
      }
      const volume = active(attempt);
      const content = attempt.operation === "write" ? value : volume.content;
      const digest = await crypto.subtle.digest("SHA-256", utf8(content));
      active(attempt);
      const result = { sequence: sequence + 1, operation: attempt.operation, claimIdentity: attempt.claimIdentity,
        volume: volume.name, content, bytes: utf8(content).length,
        hash: Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, "0")).join("") };
      const previous = volume.content;
      volume.content = content; attempt.result = result;
      try { admit(); } catch (error) { volume.content = previous; attempt.result = null; throw error; }
      sequence++;
      return 0;
    } catch (error) {
      if (!closed && !attempt?.deleting) invalidate(error);
      return 1;
    }
  }
  class VolumeImage extends BaseImage {
    static imageName = "markata/volume-task";
    static imageVersion = "1.0";
    defaultCommand = ["volume-task"];
    async exec(ctx, argv) { return execute(ctx, argv); }
  }
  function observe(event, pod) {
    if (closed || !["add", "update", "delete"].includes(event)) return;
    const attempt = attempts.get(pod?.metadata?.name);
    if (!attempt && ![...attempts.values()].some(item => item.uid === pod?.metadata?.uid)) return;
    try {
      consume();
      if (!attempt || pod.metadata.namespace !== "default"
          || pod.metadata.labels?.["teaching.markata.dev/profile"] !== "volume-v1"
          || typeof pod.metadata.uid !== "string" || !pod.metadata.uid || byteSize(pod.metadata.uid) > 258
          || (attempt.uid && attempt.uid !== pod.metadata.uid)) throw new Error("Teaching volume Pod provenance mismatch");
      if (!attempt.uid) {
        if (applying?.metadata.name !== attempt.name) throw new Error("Teaching early Pod provenance mismatch");
        if (attempt.earlyUID && attempt.earlyUID !== pod.metadata.uid) throw new Error("Teaching early Pod provenance mismatch");
        attempt.earlyUID = pod.metadata.uid;
        attempt.early = { phase: pod.status?.phase ?? "Unknown",
          containerStatuses: [{ name: "task", state: { terminated: {
            exitCode: pod.status?.containerStatuses?.find(item => item.name === "task")?.state?.terminated?.exitCode,
          } } }] };
        admit();
        return;
      }
      if (event === "delete") {
        if (!attempt.deleting) throw new Error("Teaching attached Pod disappeared");
        native.delete(attempt.name); attempt.deleted = true;
        deletionWait?.resolve();
      } else if (!attempt.deleting) {
        const phase = pod.status?.phase ?? "Unknown";
        if (!["Unknown", "Pending", "Running", "Succeeded", "Failed"].includes(phase)) {
          throw new Error("Teaching volume Pod phase mismatch");
        }
        const exitCode = pod.status?.containerStatuses?.find(item => item.name === "task")?.state?.terminated?.exitCode ?? null;
        if (["Succeeded", "Failed"].includes(phase)
            && (!Number.isInteger(exitCode) || (phase === "Succeeded" ? exitCode !== 0 : exitCode === 0))) {
          throw new Error("Teaching volume terminal exit evidence mismatch");
        }
        const previous = native.get(attempt.name);
        if (["Succeeded", "Failed"].includes(previous?.phase)) {
          if (["Succeeded", "Failed"].includes(phase) && (previous.phase !== phase || previous.exitCode !== exitCode)) {
            throw new Error("Teaching volume terminal evidence changed");
          }
        } else native.set(attempt.name, { kind: "Pod", name: attempt.name, uid: attempt.uid, phase, exitCode,
          provenance: "native-engine", label: "Native engine Pod (Markata volume image)" });
        if (phase === "Failed") throw new Error("Teaching volume image failed");
        if (phase === "Succeeded" && !attempt.result) throw new Error("Teaching volume image run evidence missing");
        publish(attempt);
      }
      notify();
    } catch (error) { invalidate(error); }
  }
  try {
    cluster.registerImage(VolumeImage);
    watch = cluster.informer("pods", observe, { namespace: "default", onError: invalidate });
  } catch (error) { invalidate(error); throw error; }
  return Object.freeze({
    createStorageClass(input) {
      fields(input, ["name", "capacity", "accessMode", "reclaimPolicy"]);
      name(input.name); capacity(input.capacity); accessMode(input.accessMode, true);
      if (input.reclaimPolicy !== "Retain") throw new TypeError("Unsupported reclaim policy");
      return transaction(() => {
        if (classes.has(input.name)) throw new TypeError("Duplicate teaching identity");
        classes.set(input.name, { apiVersion: teachingVersion, kind: "StorageClass", ...input, ...modelProvenance });
      });
    },
    createClaim(input) {
      fields(input, ["name", "className", "capacity", "accessMode"]);
      name(input.name); name(input.className); capacity(input.capacity); accessMode(input.accessMode);
      return transaction(() => {
        if (claims.has(input.name)) throw new TypeError("Duplicate teaching identity");
        claims.set(input.name, { apiVersion: teachingVersion, kind: "PersistentVolumeClaim", ...input,
          ...modelProvenance, identity: `claim-${++identities}`, volume: null, status: status("Pending") });
      });
    },
    deleteClaim(claimName) {
      return transaction(() => {
        const claim = claims.get(claimName);
        if (!claim) throw new TypeError("Unknown teaching claim");
        const volume = volumes.get(claim.volume);
        if (volume?.attachment) throw new Error("Delete the attached Pod before deleting its claim");
        if (volume) { volume.status = status("Released"); volume.claimIdentity = null; }
        claims.delete(claimName);
      });
    },
    rebind(claimName, volumeName) {
      return transaction(() => {
        const claim = claims.get(claimName), volume = volumes.get(volumeName);
        if (!claim || !volume || claim.status.phase !== "Pending" || volume.status.phase !== "Released"
            || volume.attachment || claim.className !== volume.className
            || claim.capacity > volume.capacity || claim.accessMode !== volume.accessMode) {
          throw new TypeError("Expected a compatible Pending claim and Released volume");
        }
        volume.claimIdentity = claim.identity; volume.status = status("Bound");
        claim.volume = volume.name; claim.status = status("Bound", "ExplicitRebind");
      });
    },
    async run(input) {
      available(); fields(input, ["claimName", "operation"]);
      if (!["write", "read"].includes(input.operation)) throw new TypeError("Unsupported volume operation");
      const claim = claims.get(input.claimName), volume = volumes.get(claim?.volume);
      if (!volume || claim.status.phase !== "Bound") throw new Error("Teaching claim is not Bound");
      if (volume.attachment) {
        try { consume(); } catch (error) { invalidate(error); throw error; }
        lastRefusal = { ...modelProvenance, reason: "ReadWriteOnceAttached", volume: volume.name, uid: volume.attachment.uid };
        notify(); return frozen(lastRefusal);
      }
      if (input.operation === "write" && utf8(value).length > volume.capacity) throw new RangeError("Teaching volume capacity exceeded");
      if (creations >= teachingLimits.creations) throw new RangeError("Teaching native creation budget exceeded");
      const attemptName = `teaching-volume-${creations + 1}`;
      const pod = { apiVersion: "v1", kind: "Pod", metadata: { name: attemptName, namespace: "default",
        labels: { "teaching.markata.dev/profile": "volume-v1" } },
        spec: { restartPolicy: "Never", containers: [{ name: "task", image: "markata/volume-task:1.0",
          command: ["volume-task", attemptName] }] } };
      admitBytes([retained(), pod]);
      const attempt = { name: attemptName, claimName: claim.name, claimIdentity: claim.identity,
        volume: volume.name, operation: input.operation, epoch: volume.epoch + 1, uid: null, result: null };
      attempts.set(attemptName, attempt); volume.epoch++; volume.attachment = { name: attemptName, uid: null, epoch: volume.epoch };
      applying = pod; creations++; busy = true; lastRefusal = null;
      try {
        consume(); admit();
        applyTask = Promise.resolve().then(() => cluster.api.corev1.createNamespacedPod({ namespace: "default", body: pod }));
        const created = await boundedOperation(applyTask, "Teaching apply");
        ensureOpen();
        const uid = created?.metadata?.uid;
        if (typeof uid !== "string" || !uid || byteSize(uid) > 258 || (attempt.earlyUID && attempt.earlyUID !== uid)
            || created.metadata.name !== attemptName || created.metadata.namespace !== "default"
            || created.metadata.labels?.["teaching.markata.dev/profile"] !== "volume-v1"
            || [...attempts.values()].some(item => item !== attempt && item.uid === uid)) {
          throw new Error("Teaching volume create provenance mismatch");
        }
        attempt.uid = uid; volume.attachment.uid = uid;
        if (attempt.early) {
          const observed = attempt.early;
          delete attempt.early;
          observe("add", { metadata: { name: attemptName, uid, namespace: "default",
            labels: { "teaching.markata.dev/profile": "volume-v1" } }, status: observed });
          ensureOpen();
        }
        applying = undefined;
        notify();
        return frozen({ uid, name: attemptName });
      } catch (error) { invalidate(error); throw error; }
      finally { busy = false; applyTask = undefined; }
    },
    async deletePod(uid) {
      available();
      const attempt = [...attempts.values()].find(item => item.uid === uid && !item.deleted);
      if (!attempt) throw new TypeError("Unknown teaching Pod UID");
      const volume = active(attempt);
      attempt.deleting = true; volume.epoch++; busy = true;
      deletionWait = Promise.withResolvers();
      deletionWait.promise.catch(() => {});
      try {
        consume();
        applyTask = Promise.resolve().then(() => cluster.api.corev1.deleteNamespacedPod({
          namespace: "default", name: attempt.name, body: { gracePeriodSeconds: 0 },
        }));
        await boundedOperation(applyTask, "Teaching deletion");
        ensureOpen();
        await boundedOperation(deletionWait.promise, "Teaching deletion observation");
        ensureOpen();
        volume.attachment = null;
        notify();
        return snapshot();
      } catch (error) { invalidate(error); throw error; }
      finally { busy = false; applyTask = undefined; deletionWait = undefined; }
    },
    async step(ms) {
      available();
      if (!Number.isInteger(ms) || ms < 0 || ms > teachingLimits.simulatedMs - (cluster.clock.nowMs() - startedAt)) {
        throw new RangeError("Teaching clock step exceeds the simulated time budget");
      }
      busy = true; stepWork = 0;
      try {
        consume(); cluster.clock.step(ms);
        await new Promise(resolve => setImmediateOrTimeout(resolve));
        ensureOpen(); notify(); return snapshot();
      } catch (error) { invalidate(error); throw error; }
      finally { busy = false; stepWork = null; }
    },
    snapshot,
    subscribe(listener) {
      ensureOpen();
      if (typeof listener !== "function") throw new TypeError("Expected a teaching snapshot listener");
      listeners.add(listener); return () => listeners.delete(listener);
    },
    async flush() { ensureOpen(); return snapshot(); },
    close: () => stop(),
  });
}

function setImmediateOrTimeout(resolve) {
  if (typeof setImmediate === "function") setImmediate(resolve);
  else setTimeout(resolve, 0);
}
