import test from "node:test";
import assert from "node:assert/strict";
import { Clock } from "@ngrok/webernetes";
import { createTeachingController } from "./teaching-controller.mjs";
import { byteSize, teachingLimits } from "./teaching-models.mjs";
import { openTeachingLab } from "./teaching.mjs";

const job = (changes = {}) => ({ name: "sample", completions: 1, parallelism: 1,
  backoffLimit: 2, outcome: "success", ...changes });

function engine(t, create) {
  const clock = new Clock();
  clock.pause();
  let observe;
  let watches = 0;
  const pods = [];
  const controller = createTeachingController({
    clock,
    informer(kind, listener) { observe = listener; watches++; return { stop() { watches--; } }; },
    api: { corev1: { async createNamespacedPod({ body }) {
      const pod = { ...body, metadata: { ...body.metadata, uid: `uid-${pods.length}` }, status: { phase: "Pending" } };
      pods.push(pod);
      if (create) return create(pod, observe);
      observe("add", pod);
      return pod;
    } } },
  }, async () => clock.clear(), "job-v1");
  t.after(() => controller.close());
  const terminal = (pod, code = 0) => ({ ...pod, status: {
    phase: code === 0 ? "Succeeded" : "Failed",
    containerStatuses: [{ name: "task", state: { terminated: { exitCode: code } } }],
  } });
  return { controller, pods, clock, watches: () => watches, terminal,
    observe: (...args) => observe(...args) };
}

test("Job completion counts owned terminal UIDs once, not repeated events or apply returns", async t => {
  const { controller, pods, observe, terminal } = engine(t);
  controller.createJobs([job()]);
  await controller.step(0);
  assert.equal(controller.snapshot().models[0].status.succeeded, 0);
  assert.equal(pods[0].spec.restartPolicy, "Never");
  observe("update", { ...pods[0], status: { phase: "Running" } });
  observe("update", terminal(pods[0]));
  observe("update", terminal(pods[0]));
  observe("update", pods[0]);
  observe("delete", terminal(pods[0]));
  const value = await controller.flush();
  assert.equal(pods.length, 1);
  assert.equal(value.models[0].status.succeeded, 1);
  assert.equal(value.models[0].status.phase, "Complete");
  assert.equal(value.models[0].status.conditions[0].provenance, "markata-model");
  assert.equal(value.native.length, 0);
});

test("Job failures allow backoffLimit retries and stop with a derived Failed condition", async t => {
  const { controller, pods, observe, terminal, clock, watches } = engine(t);
  controller.createJobs([job({ outcome: "failure" })]);
  for (let i = 0; i < 3; i++) {
    await controller.step(0);
    assert.equal(pods.length, i + 1);
    observe("update", terminal(pods[i], 1));
    observe("update", terminal(pods[i], 1));
    await controller.flush();
  }
  await controller.step(0);
  assert.equal(pods.length, 3);
  const value = controller.snapshot();
  assert.equal(value.models[0].status.failed, 3);
  assert.equal(value.models[0].status.phase, "Failed");
  assert.equal(value.models[0].status.active, 0);
  assert.equal(value.native[0].provenance, "native-engine");
  assert.ok(Object.isFrozen(value.models[0].status.conditions));
  t.diagnostic(`failed Job: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
  let updates = 0;
  controller.subscribe(() => updates++);
  await controller.close();
  observe("update", terminal(pods[0], 1));
  assert.equal(updates, 0);
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
});

test("Job parallelism bounds active attempts and completions without double creates", async t => {
  const { controller, pods, observe, terminal } = engine(t);
  controller.createJobs([job({ completions: 4, parallelism: 2 })]);
  await controller.step(0);
  assert.equal(pods.length, 2);
  assert.equal(controller.snapshot().models[0].status.active, 2);
  observe("update", terminal(pods[0]));
  observe("update", terminal(pods[0]));
  await controller.flush();
  assert.equal(pods.length, 3);
  assert.equal(controller.snapshot().models[0].status.active, 2);
  observe("update", terminal(pods[1]));
  await controller.flush();
  assert.equal(pods.length, 4);
  observe("update", terminal(pods[2]));
  observe("update", terminal(pods[3]));
  const value = await controller.flush();
  assert.equal(value.models[0].status.succeeded, 4);
  assert.equal(value.models[0].status.active, 0);
  assert.equal(value.models[0].status.phase, "Complete");
  assert.equal(value.usage.creations, 4);
  t.diagnostic(`parallel Job: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
});

test("Job admission reserves lifetime attempts and rejects unsupported batches before mutation", t => {
  const { controller, pods, clock } = engine(t);
  for (const batch of [
    [job({ image: "arbitrary" })], [job({ completions: 4, backoffLimit: 3 })],
    [job({ parallelism: 2 })], [job({ backoffLimit: -1 })], [job({ outcome: "other" })],
    [job(), job()], [job(), job({ name: "second", completions: 4 })],
  ]) {
    assert.throws(() => controller.createJobs(batch));
    assert.equal(controller.snapshot().models.length, 0);
    assert.equal(pods.length, 0);
    assert.equal(clock.pendingTaskCount(), 0);
  }
  controller.createJobs([job({ completions: 4, parallelism: 2 })]);
  assert.throws(() => controller.createJobs([job({ name: "extra", backoffLimit: 0 })]), /creation budget/);
  assert.equal(controller.snapshot().models.length, 1);
});

test("Job provenance continuity rejects unowned UIDs, label loss and conflicting terminal evidence", async t => {
  for (const mutate of [
    pod => ({ ...pod, metadata: { ...pod.metadata, uid: "unowned" } }),
    pod => ({ ...pod, metadata: { ...pod.metadata, labels: {} } }),
    pod => ({ ...pod, metadata: { ...pod.metadata, namespace: "other" } }),
    pod => ({ ...pod, status: { phase: "Succeeded" } }),
  ]) {
    const { controller, pods, observe } = engine(t);
    controller.createJobs([job()]);
    await controller.step(0);
    observe("update", mutate(pods[0]));
    await assert.rejects(controller.flush(), /provenance|exit evidence/);
    assert.equal(controller.snapshot().valid, false);
    assert.deepEqual(controller.snapshot().native, []);
  }
  const { controller, pods, observe, terminal } = engine(t);
  controller.createJobs([job()]);
  await controller.step(0);
  observe("update", terminal(pods[0]));
  observe("update", terminal(pods[0], 1));
  await assert.rejects(controller.flush(), /evidence changed/);
});

test("Job early observations stay private until successful owned UID admission", async t => {
  const { controller } = engine(t, (pod, observe) => {
    observe("add", { ...pod, metadata: { ...pod.metadata, uid: "imposter" } });
    assert.deepEqual(controller.snapshot().native, []);
    return pod;
  });
  controller.createJobs([job()]);
  await assert.rejects(controller.step(0), /provenance/);
  assert.equal(controller.snapshot().valid, false);
});

test("Job observation storms enforce step work budget and cancel pending retries", async t => {
  const { controller, clock, watches } = engine(t, (pod, observe) => {
    for (let i = 0; i < teachingLimits.stepWork; i++) observe("update", pod);
    return pod;
  });
  controller.createJobs([job()]);
  await assert.rejects(controller.step(0), /work budget/);
  await controller.close();
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
});

test("Job history reaches six attempts but never refunds a slot after terminal deletion", async t => {
  const { controller, pods, observe, terminal } = engine(t);
  controller.createJobs([job({ backoffLimit: 5, outcome: "failure" })]);
  for (let i = 0; i < 6; i++) {
    await controller.step(0);
    observe("update", terminal(pods[i], 1));
    observe("delete", terminal(pods[i], 1));
    await controller.flush();
  }
  const value = await controller.step(0);
  assert.equal(pods.length, 6);
  assert.equal(value.usage.creations, 6);
  assert.equal(value.models[0].status.failed, 6);
  assert.equal(value.models[0].status.phase, "Failed");
  assert.throws(() => controller.createJobs([job({ name: "extra", backoffLimit: 0 })]), /creation budget/);
});

test("Job cancellation during a native batch fences late work and waits for owned cleanup", async t => {
  const gate = Promise.withResolvers();
  const { controller, clock, watches } = engine(t, () => gate.promise);
  controller.createJobs([job()]);
  const stepping = controller.step(0);
  const rejected = assert.rejects(stepping, /closed/);
  await Promise.resolve();
  await Promise.resolve();
  let closed = false;
  const closing = controller.close().then(() => { closed = true; });
  assert.equal(watches(), 0);
  assert.equal(clock.pendingTaskCount(), 0);
  await Promise.resolve();
  assert.equal(closed, false);
  gate.resolve();
  await rejected;
  await closing;
  assert.deepEqual(controller.snapshot().models, []);
});

test("pinned engine finite images actually exit 0 and 1 with observed Pod phases", { timeout: 60000 }, async t => {
  for (const outcome of ["success", "failure"]) {
    const lab = openTeachingLab({ experimental: true, profile: "job-v1", version: 1 });
    t.after(() => lab.close());
    await lab.ready;
    const phases = new Set();
    lab.subscribe(value => value.native.forEach(pod => phases.add(pod.phase)));
    lab.createJobs([job({ outcome, backoffLimit: 0 })]);
    for (let i = 0; i < 50 && !["Complete", "Failed"].includes(lab.snapshot().models[0].status.phase); i++) {
      await lab.step(250);
      await new Promise(resolve => setImmediate(resolve));
    }
    const value = lab.snapshot();
    assert.equal(value.models[0].status.phase, outcome === "success" ? "Complete" : "Failed");
    assert.ok(phases.has("Pending"));
    assert.ok(phases.has("Running"));
    assert.equal(value.native[0].exitCode, outcome === "success" ? 0 : 1);
    t.diagnostic(`native ${outcome}: snapshot=${byteSize(value)}, work=${value.usage.work}, phases=${[...phases]}`);
    await lab.close();
  }
});

test("pinned engine retry and parallel histories remain inside unchanged teaching budgets", { timeout: 60000 }, async t => {
  for (const input of [job({ outcome: "failure" }), job({ completions: 4, parallelism: 2 })]) {
    const lab = openTeachingLab({ experimental: true, profile: "job-v1", version: 1 });
    t.after(() => lab.close());
    await lab.ready;
    let maxActive = 0;
    lab.subscribe(value => { maxActive = Math.max(maxActive, value.models[0]?.status.active ?? 0); });
    lab.createJobs([input]);
    for (let i = 0; i < 55 && !["Complete", "Failed"].includes(lab.snapshot().models[0].status.phase); i++) {
      await lab.step(250);
      await new Promise(resolve => setImmediate(resolve));
    }
    const value = lab.snapshot();
    assert.equal(value.models[0].status.phase, input.outcome === "failure" ? "Failed" : "Complete");
    assert.equal(value.native.length, input.outcome === "failure" ? 3 : 4);
    assert.ok(maxActive <= input.parallelism);
    assert.ok(value.usage.work <= teachingLimits.work);
    assert.ok(byteSize(value) <= teachingLimits.snapshotBytes);
    t.diagnostic(`native ${input.outcome} history: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}, maxActive=${maxActive}`);
    await lab.close();
  }
});
