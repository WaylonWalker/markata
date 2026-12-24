import test from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { Clock } from "@ngrok/webernetes";
import { createVolumeController } from "./teaching-volumes.mjs";
import { openTeachingLab } from "./teaching.mjs";
import { byteSize, teachingLimits } from "./teaching-models.mjs";

const storage = changes => ({ name: "local", capacity: 128, accessMode: "ReadWriteOnce",
  reclaimPolicy: "Retain", ...changes });
const claim = changes => ({ name: "data", className: "local", capacity: 64,
  accessMode: "ReadWriteOnce", ...changes });
async function labFor(t) {
  const lab = openTeachingLab({ experimental: true, profile: "volume-v1", version: 1 });
  t.after(() => lab.close());
  await lab.ready;
  return lab;
}
async function finish(lab, uid) {
  for (let i = 0; i < 15; i++) {
    const evidence = lab.snapshot().evidence.find(item => item.uid === uid);
    if (evidence) return evidence;
    await lab.step(1000);
    await new Promise(resolve => setImmediate(resolve));
  }
  assert.fail("actual engine Pod did not produce terminal volume evidence");
}

test("volume binding waits for class and checks capacity/access mode without mutation", { timeout: 60000 }, async t => {
  const lab = await labFor(t);
  lab.createClaim(claim());
  assert.equal(lab.snapshot().claims[0].status.phase, "Pending");
  assert.equal(lab.snapshot().claims[0].status.reason, "ClassMissing");
  lab.createStorageClass(storage({ capacity: 32 }));
  assert.equal(lab.snapshot().claims[0].status.reason, "CapacityMismatch");
  assert.equal(lab.snapshot().volumes.length, 0);
  lab.createClaim(claim({ name: "other", capacity: 1, accessMode: "ReadWriteMany" }));
  assert.equal(lab.snapshot().claims[1].status.reason, "AccessModeMismatch");
  assert.throws(() => lab.createClaim(claim({ name: "invalid", accessMode: "ReadOnlyMany" })), /access mode/);
  assert.throws(() => lab.createStorageClass(storage({ image: "arbitrary" })), /fields/);
  assert.throws(() => lab.createStorageClass(storage({ name: "bad", capacity: 2049 })), /capacity/);
  assert.throws(() => lab.createStorageClass(storage()), /identity/);
  assert.equal(lab.snapshot().usage.models, 3);
});

test("Retain survives native Pod replacement with actual SHA-256 read evidence and RWO fencing", { timeout: 60000 }, async t => {
  const lab = await labFor(t);
  lab.createStorageClass(storage());
  lab.createClaim(claim());
  const bound = lab.snapshot();
  assert.equal(bound.claims[0].status.phase, "Bound");
  assert.equal(bound.claims[0].provenance, "markata-model");
  const first = await lab.run({ claimName: "data", operation: "write" });
  assert.equal(lab.snapshot().evidence.length, 0, "create acknowledgement is not run evidence");
  const blocked = await lab.run({ claimName: "data", operation: "write" });
  assert.equal(blocked.reason, "ReadWriteOnceAttached");
  assert.equal(lab.snapshot().usage.creations, 1);
  const written = await finish(lab, first.uid);
  assert.equal(written.operation, "write");
  assert.equal(written.hash, createHash("sha256").update(written.content).digest("hex"));
  assert.equal(written.sequence, 1);
  await lab.deletePod(first.uid);
  assert.equal(lab.snapshot().native.length, 0);
  const second = await lab.run({ claimName: "data", operation: "read" });
  assert.notEqual(second.uid, first.uid);
  const read = await finish(lab, second.uid);
  assert.equal(read.sequence, 2);
  assert.equal(read.hash, written.hash);
  assert.equal(read.content, written.content);
  assert.equal(read.volume, written.volume);
  assert.equal(read.provenance, "native-engine");
  assert.equal(lab.snapshot().native[0].exitCode, 0);
  assert.ok(Object.isFrozen(lab.snapshot().evidence[0]));
  const value = lab.snapshot();
  assert.ok(value.usage.retainedBytes <= teachingLimits.bytes);
  assert.ok(byteSize(value) <= teachingLimits.snapshotBytes);
  assert.ok(value.usage.work <= teachingLimits.work);
  t.diagnostic(`replacement: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
  await lab.close();
  assert.throws(() => lab.snapshot(), /closed/);
  assert.throws(() => lab.run({ claimName: "data", operation: "read" }), /closed/);
});

test("native Running writer exposes no volume bytes, content or hash before its successful exit", { timeout: 60000 }, async t => {
  const lab = await labFor(t);
  lab.createStorageClass(storage());
  lab.createClaim(claim());
  const interim = [];
  lab.subscribe(snapshot => {
    if (snapshot.native.some(pod => pod.phase === "Running") && snapshot.evidence.length === 0) interim.push(snapshot);
  });
  const writer = await lab.run({ claimName: "data", operation: "write" });
  const written = await finish(lab, writer.uid);
  assert.ok(interim.length > 0, "exercise the real engine's Running interval");
  t.diagnostic(`Running volume byte projections: ${interim.map(snapshot => snapshot.volumes[0].bytes)}`);
  for (const snapshot of interim) {
    assert.ok(snapshot.native.some(pod => pod.uid === writer.uid && pod.phase === "Running"));
    assert.equal(snapshot.volumes[0].bytes, null, "a Running UID has no accepted byte-count evidence");
    assert.equal(Object.hasOwn(snapshot.volumes[0], "content"), false);
    assert.equal(Object.hasOwn(snapshot.volumes[0], "hash"), false);
    assert.deepEqual(snapshot.evidence, []);
  }
  assert.equal(lab.snapshot().native[0].phase, "Succeeded");
  assert.equal(lab.snapshot().volumes[0].bytes, written.bytes);
  assert.equal(written.bytes, 30);
});

test("claim recreation never resurrects Retained bytes without explicit compatible rebind", { timeout: 60000 }, async t => {
  const lab = await labFor(t);
  lab.createStorageClass(storage());
  lab.createClaim(claim());
  const identity = lab.snapshot().claims[0].identity;
  const first = await lab.run({ claimName: "data", operation: "write" });
  const written = await finish(lab, first.uid);
  await lab.deletePod(first.uid);
  lab.deleteClaim("data");
  assert.equal(lab.snapshot().volumes[0].status.phase, "Released");
  lab.createClaim(claim({ className: "missing" }));
  assert.notEqual(lab.snapshot().claims[0].identity, identity);
  assert.throws(() => lab.rebind("data", written.volume), /compatible/);
  lab.deleteClaim("data");
  lab.createClaim(claim());
  assert.notEqual(lab.snapshot().claims[0].volume, written.volume);
  const empty = await lab.run({ claimName: "data", operation: "read" });
  const read = await finish(lab, empty.uid);
  assert.equal(read.content, "");
  assert.notEqual(read.hash, written.hash);
  await lab.deletePod(empty.uid);
  lab.deleteClaim("data");
  lab.createClaim(claim());
  assert.equal(lab.snapshot().claims[0].status.reason, "ProvisionLimit");
  lab.rebind("data", written.volume);
  const restored = await lab.run({ claimName: "data", operation: "read" });
  assert.equal((await finish(lab, restored.uid)).hash, written.hash);
});

test("volume quota and model/provision bounds reject before native/data mutation", { timeout: 60000 }, async t => {
  const lab = await labFor(t);
  lab.createStorageClass(storage({ capacity: 1 }));
  lab.createClaim(claim({ capacity: 1 }));
  await assert.rejects(lab.run({ claimName: "data", operation: "write" }), /capacity/);
  assert.equal(lab.snapshot().usage.creations, 0);
  assert.equal(lab.snapshot().volumes[0].bytes, 0);
  await assert.rejects(lab.run({ claimName: "data", operation: "read", value: "arbitrary" }), /fields/);
  lab.createClaim(claim({ name: "two", capacity: 1 }));
  lab.createClaim(claim({ name: "three", capacity: 1 }));
  assert.equal(lab.snapshot().claims[2].status.reason, "ProvisionLimit");
  assert.throws(() => lab.createClaim(claim({ name: "four", capacity: 1 })), /model.*budget/);
  assert.equal(lab.snapshot().claims.length, 3);
});

function fakeEngine(t, create) {
  const clock = new Clock(); clock.pause();
  let image, listener, watches = 0;
  const pods = [];
  const controller = createVolumeController({
    clock,
    registerImage(Image) { image = new Image(); },
    informer(kind, observe) { listener = observe; watches++; return { stop() { watches--; } }; },
    api: { corev1: {
      async createNamespacedPod({ body }) {
        const pod = { ...body, metadata: { ...body.metadata, uid: `uid-${pods.length}` }, status: { phase: "Pending" } };
        pods.push(pod);
        listener("add", pod);
        return create ? create(pod, listener) : pod;
      },
      async deleteNamespacedPod({ name }) { listener("delete", pods.find(pod => pod.metadata.name === name)); },
    } },
  }, async () => clock.clear());
  t.after(() => controller.close());
  const exec = (pod, sleep = async () => {}) => image.exec({
    sleep, err: () => undefined, pod: { config: { metadata: pod.metadata } },
  }, pod.spec.containers[0].command);
  const terminal = pod => ({ ...pod, status: { phase: "Succeeded",
    containerStatuses: [{ name: "task", state: { terminated: { exitCode: 0 } } }] } });
  controller.createStorageClass(storage());
  controller.createClaim(claim());
  return { controller, pods, exec, terminal, clock, watches: () => watches, observe: (...args) => listener(...args) };
}

test("volume provenance rejects forged create/observations and missing actual image run evidence", async t => {
  for (const mutate of [
    pod => ({ ...pod, metadata: { ...pod.metadata, uid: "imposter" } }),
    pod => ({ ...pod, metadata: { ...pod.metadata, labels: {} } }),
    pod => ({ ...pod, metadata: { ...pod.metadata, namespace: "other" } }),
    pod => ({ ...pod, status: { phase: "Unsupported" } }),
    pod => ({ ...pod, status: { phase: "Succeeded",
      containerStatuses: [{ name: "task", state: { terminated: { exitCode: 0 } } }] } }),
  ]) {
    const { controller, pods, observe, clock, watches } = fakeEngine(t);
    await controller.run({ claimName: "data", operation: "write" });
    observe("update", mutate(pods[0]));
    await assert.rejects(controller.flush(), /provenance|phase|run evidence/);
    assert.equal(controller.snapshot().valid, false);
    assert.deepEqual(controller.snapshot().volumes, []);
    assert.deepEqual(controller.snapshot().evidence, []);
    await controller.close();
    assert.equal(clock.pendingTaskCount(), 0);
    assert.equal(watches(), 0);
  }
  const { controller } = fakeEngine(t, pod => ({ ...pod, metadata: { ...pod.metadata, uid: "forged-return" } }));
  await assert.rejects(controller.run({ claimName: "data", operation: "write" }), /provenance/);
  assert.equal(controller.snapshot().valid, false);
});

test("old image epochs are fenced, new volume isolation and lifetime creations survive deletion", async t => {
  const { controller, pods, exec, terminal, observe } = fakeEngine(t);
  const first = await controller.run({ claimName: "data", operation: "write" });
  const gate = Promise.withResolvers();
  const oldRun = exec(pods[0], () => gate.promise);
  await controller.deletePod(first.uid);
  const second = await controller.run({ claimName: "data", operation: "read" });
  gate.resolve();
  assert.equal(await oldRun, 1, "late deleted image cannot write");
  assert.equal(await exec(pods[1]), 0);
  observe("update", terminal(pods[1]));
  assert.equal(controller.snapshot().evidence[0].content, "");
  await controller.deletePod(second.uid);
  for (let i = 2; i < 6; i++) {
    const attempt = await controller.run({ claimName: "data", operation: "read" });
    assert.equal(await exec(pods[i]), 0);
    observe("update", terminal(pods[i]));
    observe("update", terminal(pods[i]));
    await controller.deletePod(attempt.uid);
  }
  assert.equal(controller.snapshot().usage.creations, 6);
  await assert.rejects(controller.run({ claimName: "data", operation: "read" }), /creation budget/);
  assert.equal(controller.snapshot().evidence.length, 5, "duplicates contribute once");
  const snapshot = controller.snapshot();
  assert.ok(snapshot.usage.retainedBytes <= teachingLimits.bytes);
  assert.ok(byteSize(snapshot) <= teachingLimits.snapshotBytes);
  t.diagnostic(`six attempts: snapshot=${byteSize(snapshot)}, retained=${snapshot.usage.retainedBytes}, work=${snapshot.usage.work}`);
});

test("volume work storms dispose owned state and exact serialized admission includes contents", async t => {
  const { controller, pods, observe, clock, watches } = fakeEngine(t);
  await controller.run({ claimName: "data", operation: "write" });
  for (let i = 0; i < teachingLimits.work; i++) observe("update", pods[0]);
  await assert.rejects(controller.flush(), /work budget/);
  await controller.close();
  assert.equal(controller.snapshot().valid, false);
  assert.equal(watches(), 0);
  assert.equal(clock.pendingTaskCount(), 0);
  assert.deepEqual(controller.snapshot().native, []);
  assert.deepEqual(controller.snapshot().claims, []);
});

test("volume cancellation fences in-flight creation and waits for owned teardown", async t => {
  const gate = Promise.withResolvers();
  const { controller, watches, clock } = fakeEngine(t, () => gate.promise);
  const creating = controller.run({ claimName: "data", operation: "write" });
  const rejected = assert.rejects(creating, /closed/);
  await Promise.resolve();
  let complete = false;
  const closing = controller.close().then(() => { complete = true; });
  await Promise.resolve();
  assert.equal(complete, false);
  assert.deepEqual(controller.snapshot().volumes, []);
  gate.resolve();
  await rejected;
  await closing;
  assert.equal(watches(), 0);
  assert.equal(clock.pendingTaskCount(), 0);
  let notifications = 0;
  assert.throws(() => controller.subscribe(() => notifications++), /closed/);
  assert.equal(notifications, 0);
});
