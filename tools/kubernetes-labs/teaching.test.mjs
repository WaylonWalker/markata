import test from "node:test";
import assert from "node:assert/strict";
import { Clock } from "@ngrok/webernetes";
import { createTeachingController } from "./teaching-controller.mjs";
import { admitBytes, byteSize, teachingLimits } from "./teaching-models.mjs";
import { openTeachingLab } from "./teaching.mjs";

function engine(t, apply) {
  const clock = new Clock();
  clock.pause();
  let callback;
  let watches = 0;
  let disposals = 0;
  const applied = [];
  const cluster = {
    clock,
    informer(kind, listener) {
      assert.equal(kind, "pods");
      watches++;
      callback = listener;
      return { stop() { watches--; } };
    },
    async apply(batch) {
      applied.push(...batch);
      if (apply) return apply(batch);
      for (const pod of batch) callback("add", { ...pod,
        metadata: { ...pod.metadata, uid: `uid-${pod.metadata.name}` },
        status: { phase: "Pending" },
      });
    },
  };
  const controller = createTeachingController(cluster, async () => { disposals++; clock.clear(); });
  t.after(() => controller.close());
  return { controller, clock, applied,
    observe: (...args) => callback(...args),
    watches: () => watches, disposals: () => disposals };
}

test("closed profiles reject before engine allocation", () => {
  for (const options of [
    {}, { experimental: true, profile: "Job", version: 1 },
    { experimental: true, profile: "marker-v1", version: 2 },
    { experimental: true, profile: "marker-v1", version: 1, manifests: [] },
    { experimental: "true", profile: "marker-v1", version: 1 },
  ]) assert.throws(() => openTeachingLab(options), /Teaching|teaching/);
});

test("whole typed batches reject unknown fields and duplicate identities without mutation", t => {
  const { controller, applied, clock } = engine(t);
  for (const batch of [
    [{ name: "one", delayMs: 1 }, { name: "two", delayMs: 1, secret: "no" }],
    [{ name: "one", delayMs: 1 }, { name: "one", delayMs: 1 }],
    [{ name: "one", delayMs: 1 }, { name: "bad/name", delayMs: 1 }],
    [{ name: "one", delayMs: 1 }, { name: "two", delayMs: 120001 }],
  ]) {
    assert.throws(() => controller.createMarkers(batch));
    assert.equal(controller.snapshot().models.length, 0);
    assert.equal(applied.length, 0);
    assert.equal(clock.pendingTaskCount(), 0);
  }
});

test("creation ceilings include every generated native attempt and reject the seventh model atomically", async t => {
  const { controller, applied } = engine(t);
  const batch = Array.from({ length: 6 }, (_, i) => ({ name: `sample-${i}`, delayMs: 1 }));
  controller.createMarkers(batch);
  assert.throws(() => controller.createMarkers([{ name: "extra", delayMs: 1 }]), /creation budget/);
  assert.equal(controller.snapshot().models.length, 6);
  await controller.step(1);
  assert.equal(applied.length, 6);
  assert.equal(controller.snapshot().usage.creations, 6);
  t.diagnostic(`six-marker fixture: snapshot=${byteSize(controller.snapshot())} bytes, retained=${controller.snapshot().usage.retainedBytes} bytes, apply=${byteSize(applied)} bytes, work=${controller.snapshot().usage.work}`);
  await controller.step(0);
  assert.equal(applied.length, 6, "repeated reconciles cannot recreate or refund creation slots");
});

test("UTF-8 byte admission measures the exact inclusive ceiling", () => {
  const value = "x".repeat(teachingLimits.bytes - 2);
  assert.equal(byteSize(value), 32768);
  assert.equal(admitBytes(value), 32768);
  assert.throws(() => admitBytes(`${value}x`), /32769 > 32768/);
  assert.equal(byteSize("é"), 4);
  assert.throws(() => admitBytes("é", 3), /4 > 3/);
});

test("oversized native observations invalidate instead of retaining raw oversized state", async t => {
  const { controller, observe, clock, watches } = engine(t);
  controller.createMarkers([{ name: "sample", delayMs: 1 }]);
  observe("add", { metadata: { name: "teaching-sample", uid: "x".repeat(32768),
    labels: { "teaching.markata.dev/profile": "marker-v1" } } });
  await assert.rejects(controller.flush(), /byte budget/);
  assert.equal(controller.snapshot().valid, false);
  assert.deepEqual(controller.snapshot().models, []);
  await controller.close();
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
});

test("snapshot budget rejects before the retained-byte ceiling and never publishes overflow", async t => {
  const { controller, observe } = engine(t);
  controller.createMarkers([{ name: "sample", delayMs: 1 }]);
  observe("add", { metadata: { name: "teaching-sample", uid: "x".repeat(16384),
    labels: { "teaching.markata.dev/profile": "marker-v1" } } });
  await assert.rejects(controller.flush(), /byte budget.* > 16384/);
  assert.equal(controller.snapshot().valid, false);
});

test("work and simulated-time ceilings enforce no-op advances too", async t => {
  const { controller, clock, watches } = engine(t);
  for (let i = 0; i < teachingLimits.work; i++) await controller.step(0);
  assert.equal(controller.snapshot().usage.work, 64);
  await assert.rejects(controller.step(0), /work budget/);
  assert.equal(controller.snapshot().valid, false);
  await controller.close();
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
  const second = engine(t);
  await assert.rejects(second.controller.step(120001), /time budget/);
  await second.controller.step(120000);
  await assert.rejects(second.controller.step(1), /time budget/);
});

test("partial apply invalidates the generation and disposes after the in-flight call", async t => {
  const partial = [];
  let observe;
  const fixture = engine(t, async batch => {
    partial.push(batch[0]);
    observe("add", { ...batch[0], metadata: { ...batch[0].metadata, uid: "partial" } });
    throw new Error("second object apply failed");
  });

  const { controller, applied, watches, disposals } = fixture;
  observe = fixture.observe;
  const snapshots = [];
  controller.subscribe(value => snapshots.push(value));
  controller.createMarkers([{ name: "one", delayMs: 1 }, { name: "two", delayMs: 1 }]);
  const before = snapshots.length;
  await assert.rejects(controller.step(1), /second object apply failed/);
  assert.equal(applied.length, 2);
  assert.equal(partial.length, 1, "fake engine reproduces non-atomic Cluster.apply");
  assert.equal(snapshots.length, before);
  assert.equal(controller.snapshot().valid, false);
  assert.deepEqual(controller.snapshot().native, []);
  assert.throws(() => controller.createMarkers([{ name: "three", delayMs: 1 }]), /apply failed/);
  await controller.close();
  assert.equal(watches(), 0);
  assert.equal(disposals(), 1);
});

test("per-step work budget bounds observation storms before publishing the apply batch", async t => {
  let observe;
  const fixture = engine(t, async batch => {
    for (let i = 0; i < 8; i++) {
      observe("update", { ...batch[0], metadata: { ...batch[0].metadata, uid: "sample" } });
    }
  });
  observe = fixture.observe;
  fixture.controller.createMarkers([{ name: "sample", delayMs: 1 }]);
  await assert.rejects(fixture.controller.step(1), /work budget/);
  assert.equal(fixture.controller.snapshot().valid, false);
  assert.deepEqual(fixture.controller.snapshot().native, []);
  await fixture.controller.close();
  assert.equal(fixture.watches(), 0);
});

test("cleanup errors remain explicit and native disposal still runs", async () => {
  const clock = new Clock();
  clock.pause();
  let disposed = false;
  const controller = createTeachingController({
    clock,
    informer: () => ({ stop() { throw new Error("watch stop failed"); } }),
  }, async () => { disposed = true; });
  await assert.rejects(controller.close(), error =>
    error instanceof AggregateError && error.errors[0].message === "watch stop failed");
  assert.equal(disposed, true);
});

test("listener failures invalidate and unsubscribe instead of leaving a live mutated registry", async t => {
  const { controller, watches } = engine(t);
  controller.subscribe(() => { throw new Error("view failed"); });
  assert.throws(() => controller.createMarkers([{ name: "sample", delayMs: 1 }]), /view failed/);
  assert.equal(controller.snapshot().valid, false);
  assert.deepEqual(controller.snapshot().models, []);
  await controller.close();
  assert.equal(watches(), 0);
});

test("cancel removes timers/listeners synchronously and fences late observations", async t => {
  const { controller, clock, watches, observe } = engine(t);
  let updates = 0;
  controller.subscribe(() => updates++);
  controller.createMarkers([{ name: "sample", delayMs: 1000 }]);
  assert.equal(clock.pendingTaskCount(), 1);
  const closing = controller.close();
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
  observe("add", { metadata: { name: "teaching-sample",
    labels: { "teaching.markata.dev/profile": "marker-v1" } } });
  clock.step(1000);
  assert.equal(updates, 1);
  await closing;
  assert.equal(watches(), 0);
  await assert.rejects(controller.step(1), /closed/);
});

test("cancel during apply waits for settlement without late success publication", async t => {
  const gate = Promise.withResolvers();
  const { controller, disposals } = engine(t, () => gate.promise);
  controller.createMarkers([{ name: "sample", delayMs: 1 }]);
  const stepping = controller.step(1);
  const rejected = assert.rejects(stepping, /closed/);
  await Promise.resolve();
  await Promise.resolve();
  let settled = false;
  const closing = controller.close().then(() => { settled = true; });
  await Promise.resolve();
  assert.equal(settled, false);
  gate.resolve();
  await rejected;
  await closing;
  assert.equal(disposals(), 1);
  assert.deepEqual(controller.snapshot().native, []);
});

test("model/status/native provenance is frozen and step replay is deterministic", async t => {
  async function replay() {
    const { controller, applied } = engine(t);
    controller.createMarkers([{ name: "later", delayMs: 20 }, { name: "first", delayMs: 10 }]);
    await controller.step(9);
    assert.equal(applied.length, 0);
    await controller.step(1);
    assert.equal(applied.length, 1);
    const value = await controller.step(10);
    for (const model of value.models) {
      assert.equal(model.provenance, "markata-model");
      assert.equal(model.status.provenance, "markata-model");
      assert.equal(model.status.label, "Markata teaching model");
      assert.equal(model.status.phase, "Observed");
      assert.ok(Object.isFrozen(model.status));
    }
    assert.equal(value.native[0].provenance, "native-engine");
    assert.ok(Object.isFrozen(value.native));
    assert.throws(() => { value.models[0].status.phase = "Complete"; }, TypeError);
    return value;
  }
  assert.deepEqual(await replay(), await replay());
});

test("actual teaching lab cancellation during startup fences operations and settles cleanup", { timeout: 15000 }, async () => {
  const lab = openTeachingLab({ experimental: true, profile: "marker-v1", version: 1 });
  const rejected = assert.rejects(lab.ready, /closed/);
  await lab.close();
  await rejected;
  assert.throws(() => lab.createMarkers([{ name: "sample", delayMs: 1 }]), /closed/);
});

test("actual pinned engine creates native Pods for the separately labeled teaching registry", { timeout: 45000 }, async t => {
  const lab = openTeachingLab({ experimental: true, profile: "marker-v1", version: 1 });
  t.after(() => lab.close());
  await lab.ready;
  lab.createMarkers([{ name: "sample", delayMs: 10 }]);
  await lab.step(10);
  for (let i = 0; i < 30 && lab.snapshot().native.length === 0; i++) {
    await lab.step(100);
    await new Promise(resolve => setImmediate(resolve));
  }
  const value = lab.snapshot();
  assert.equal(value.native.length, 1);
  assert.equal(value.native[0].name, "teaching-sample");
  assert.equal(value.native[0].provenance, "native-engine");
  assert.equal(value.models[0].status.phase, "Observed");
  await lab.close();
  assert.throws(() => lab.snapshot(), /closed/);
});
