import test from "node:test";
import assert from "node:assert/strict";
import { Clock } from "@ngrok/webernetes";
import { createTeachingController } from "./teaching-controller.mjs";
import { cronMinutes, nextCronBoundary, byteSize } from "./teaching-models.mjs";
import { openTeachingLab } from "./teaching.mjs";

const cron = (changes = {}) => ({ name: "sample", schedule: "* * * * *", suspend: false,
  concurrencyPolicy: "Forbid", startingDeadlineSeconds: 120, maxMissedRuns: 2, maxRuns: 2,
  successfulJobsHistoryLimit: 1, failedJobsHistoryLimit: 1,
  job: { completions: 1, parallelism: 1, backoffLimit: 0, outcome: "success" }, ...changes });

function engine(t, at = Date.UTC(2026, 0, 1, 0, 0, 30), create) {
  const clock = new Clock();
  clock.pause();
  const initial = clock.nowMs();
  let observe;
  let watches = 0;
  const pods = [];
  const controller = createTeachingController({
    clock: { nowMs: () => at + clock.nowMs() - initial, isPaused: () => clock.isPaused(),
      pause: () => clock.pause(), step: ms => clock.step(ms),
      setTimeout: (fn, ms) => clock.setTimeout(fn, ms), clearTimeout: id => clock.clearTimeout(id) },
    informer(kind, fn) { observe = fn; watches++; return { stop() { watches--; } }; },
    api: { corev1: { async createNamespacedPod({ body }) {
      const pod = { ...body, metadata: { ...body.metadata, uid: `uid-${pods.length}` }, status: { phase: "Pending" } };
      pods.push(pod);
      if (create) return create(pod, observe);
      observe("add", pod);
      return pod;
    } } },
  }, async () => clock.clear(), "cronjob-v1");
  t.after(() => controller.close());
  const terminal = (pod, code = 0) => ({ ...pod, status: { phase: code ? "Failed" : "Succeeded",
    containerStatuses: [{ name: "task", state: { terminated: { exitCode: code } } }] } });
  return { controller, pods, clock, watches: () => watches, terminal, observe: (...args) => observe(...args) };
}

test("CronJob strict UTC minute math covers hour/day rollover and exact boundaries", () => {
  assert.deepEqual(cronMinutes("*/17 * * * *"), [0, 17, 34, 51]);
  assert.deepEqual(cronMinutes("0,15,59 * * * *"), [0, 15, 59]);
  const at = Date.UTC(2026, 11, 31, 23, 59);
  assert.equal(nextCronBoundary(cronMinutes("*/2 * * * *"), at), Date.UTC(2027, 0, 1));
  assert.equal(nextCronBoundary(cronMinutes("* * * * *"), at - 1), at);
  assert.equal(nextCronBoundary(cronMinutes("* * * * *"), at), at + 60000);
  for (const schedule of ["@hourly", "*/0 * * * *", "*/60 * * * *", "01 * * * *",
    "60 * * * *", "2,1 * * * *", "1,1 * * * *", "* 1 * * *", "* * * * * *", "0-2 * * * *"]) {
    assert.throws(() => cronMinutes(schedule), /schedule/);
  }
});

test("CronJob boundary creates a registry Job once; zero steps and duplicate terminal events cannot recreate", async t => {
  const { controller, pods, observe, terminal } = engine(t);
  controller.createCronJobs([cron()]);
  await controller.step(29999);
  assert.equal(pods.length, 0);
  const value = await controller.step(1);
  const run = value.models.find(model => model.kind === "Job");
  assert.equal(run.name, `sample-${Date.UTC(2026, 0, 1, 0, 1) / 60000}`);
  assert.equal(run.scheduleIdentity, run.name);
  assert.equal(run.status.phase, "Running");
  assert.equal(value.cronJobs[0].status.active, 1);
  assert.equal(value.clockMs, Date.UTC(2026, 0, 1, 0, 1));
  assert.equal(value.cronJobs[0].nextRunMs, value.clockMs + 60000);
  observe("update", terminal(pods[0]));
  observe("update", terminal(pods[0]));
  await controller.step(0);
  assert.equal(pods.length, 1);
  assert.equal(controller.snapshot().cronJobs[0].status.successful, 1);
  assert.ok(Object.isFrozen(value.cronJobs[0].status));
  assert.equal(run.provenance, "markata-model");
  assert.equal(value.native[0].provenance, "native-engine");
});

test("CronJob Forbid skips an active run honestly, never queues it", async t => {
  const { controller, pods } = engine(t);
  controller.createCronJobs([cron()]);
  await controller.step(30000);
  const value = await controller.step(60000);
  assert.equal(pods.length, 1);
  assert.equal(value.cronJobs[0].status.skipped, 1);
  assert.equal(value.cronJobs[0].decisions.at(-1).reason, "SkippedForbid");
  await controller.step(0);
  assert.equal(controller.snapshot().cronJobs[0].status.skipped, 1);
});

test("CronJob suspend consumes boundaries without resume catch-up or timers after close", async t => {
  const { controller, pods, clock, watches, observe } = engine(t);
  controller.createCronJobs([cron({ suspend: true })]);
  await controller.step(30000);
  assert.equal(controller.snapshot().cronJobs[0].decisions[0].reason, "Suspended");
  controller.setSuspended("sample", false);
  await controller.step(0);
  assert.equal(pods.length, 0);
  await controller.step(60000);
  assert.equal(pods.length, 1);
  let notifications = 0;
  controller.subscribe(() => notifications++);
  await controller.close();
  observe("update", pods[0]);
  assert.equal(notifications, 0);
  assert.equal(watches(), 0);
  assert.equal(clock.pendingTaskCount(), 0);
  assert.deepEqual(controller.snapshot().cronJobs, []);
});

test("CronJob jump caps missed runs and honors inclusive starting deadline", async t => {
  for (const [deadline, cap, expired, missed, scheduled] of [
    [120, 1, 0, 1, Date.UTC(2026, 0, 1, 0, 2)],
    [30, 2, 1, 0, Date.UTC(2026, 0, 1, 0, 2)],
    [29, 2, 2, 0, null],
  ]) {
    const { controller, pods } = engine(t);
    controller.createCronJobs([cron({ startingDeadlineSeconds: deadline, maxMissedRuns: cap })]);
    const value = await controller.step(120000);
    assert.equal(value.cronJobs[0].status.expired, expired);
    assert.equal(value.cronJobs[0].status.missed, missed);
    assert.equal(pods.length, scheduled === null ? 0 : 1);
    if (scheduled !== null) assert.equal(value.models[0].scheduledAtMs, scheduled);
  }
});

test("CronJob trims oldest success/failure history, keeps identities and validates late owned events", async t => {
  for (const outcome of ["success", "failure"]) {
    const { controller, pods, observe, terminal } = engine(t);
    controller.createCronJobs([cron({ job: { ...cron().job, outcome } })]);
    await controller.step(30000);
    const first = terminal(pods[0], outcome === "failure" ? 1 : 0);
    observe("update", first);
    await controller.flush();
    await controller.step(60000);
    observe("update", terminal(pods[1], outcome === "failure" ? 1 : 0));
    let value = await controller.flush();
    assert.equal(value.models.length, 1);
    assert.equal(value.models[0].scheduledAtMs, Date.UTC(2026, 0, 1, 0, 2));
    assert.equal(value.native.length, 1);
    assert.equal(value.cronJobs[0].status.trimmed, 1);
    observe("update", first);
    value = await controller.step(0);
    assert.equal(value.models.length, 1);
    assert.equal(pods.length, 2);
    assert.equal(value.usage.creations, 2);
    t.diagnostic(`${outcome} history: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
    observe("update", { ...first, metadata: { ...first.metadata,
      ...(outcome === "success" ? { labels: {} } : { uid: "unowned" }) } });
    await assert.rejects(controller.flush(), /provenance/);
  }
});

test("CronJob zero history does not restore or refund runs; admission is atomic and reservations persist", async t => {
  const { controller, pods, observe, terminal } = engine(t);
  for (const changes of [{ concurrencyPolicy: "Allow" }, { schedule: "@daily" }, { maxRuns: 6 },
    { maxMissedRuns: 3 }, { successfulJobsHistoryLimit: -1 }, { suspend: 1 },
    { job: { ...cron().job, backoffLimit: 3 } }, { arbitrary: true }]) {
    assert.throws(() => controller.createCronJobs([cron(changes)]));
    assert.deepEqual(controller.snapshot().cronJobs, []);
  }
  controller.createCronJobs([cron({ maxRuns: 1, successfulJobsHistoryLimit: 0 })]);
  await controller.step(30000);
  observe("update", terminal(pods[0]));
  await controller.flush();
  assert.equal(controller.snapshot().models.length, 0);
  await controller.step(60000);
  assert.equal(pods.length, 1);
  assert.equal(controller.snapshot().cronJobs[0].decisions.at(-1).reason, "RunLimit");
  assert.throws(() => controller.createCronJobs([cron({ name: "another", maxRuns: 5 })]), /budget/);
});

test("CronJob Job retries preempt a later schedule timer instead of waiting for another minute", async t => {
  const { controller, pods, clock, observe, terminal } = engine(t);
  controller.createCronJobs([cron({ maxRuns: 1, job: { ...cron().job, backoffLimit: 1, outcome: "failure" } })]);
  await controller.step(30000);
  observe("update", terminal(pods[0], 1));
  clock.step(0);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(pods.length, 2, "retry reconciles on the engine's zero-delay wakeup");
  observe("update", terminal(pods[1], 1));
  const value = await controller.flush();
  assert.equal(value.models[0].status.phase, "Failed");
  assert.equal(value.cronJobs[0].status.failed, 1);
  assert.equal(value.usage.creations, 2);
});

test("CronJob reservations admit six model slots but reject another batch without mutation", async t => {
  const { controller, pods, terminal, observe } = engine(t);
  controller.createCronJobs(["first", "second", "third"].map(name => cron({ name, maxRuns: 1 })));
  assert.throws(() => controller.createCronJobs([cron({ name: "extra", maxRuns: 1 })]), /budget/);
  assert.equal(controller.snapshot().cronJobs.length, 3);
  let value = await controller.step(30000);
  assert.equal(value.usage.models, 6);
  assert.equal(pods.length, 3);
  for (const pod of pods) observe("update", terminal(pod));
  value = await controller.flush();
  assert.ok(byteSize(value) <= 16384);
  assert.ok(value.usage.retainedBytes <= 32768);
  t.diagnostic(`six model slots: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
});

test("CronJob repeated steps exhaust work explicitly and remove the pending engine schedule", async t => {
  const { controller, clock, watches } = engine(t);
  controller.createCronJobs([cron()]);
  for (let i = 0; i < 64; i++) await controller.step(0);
  await assert.rejects(controller.step(0), /work budget/);
  await controller.close();
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
  assert.deepEqual(controller.snapshot().cronJobs, []);
});

test("CronJob close during scheduled native creation fences late publication and awaits cleanup", async t => {
  const gate = Promise.withResolvers();
  const { controller, clock, watches } = engine(t, undefined, () => gate.promise);
  controller.createCronJobs([cron()]);
  const stepping = controller.step(30000);
  const rejected = assert.rejects(stepping, /closed/);
  await Promise.resolve();
  await Promise.resolve();
  let closed = false;
  const closing = controller.close().then(() => { closed = true; });
  assert.equal(clock.pendingTaskCount(), 0);
  assert.equal(watches(), 0);
  await Promise.resolve();
  assert.equal(closed, false);
  gate.resolve();
  await rejected;
  await closing;
  assert.deepEqual(controller.snapshot().cronJobs, []);
  assert.deepEqual(controller.snapshot().models, []);
});

test("pinned engine CronJob creates finite job-v1 Pods and trims inside unchanged budgets", { timeout: 60000 }, async t => {
  const lab = openTeachingLab({ experimental: true, profile: "cronjob-v1", version: 1, seed: 2423 });
  t.after(() => lab.close());
  await lab.ready;
  lab.createCronJobs([cron()]);
  for (let run = 1; run <= 2; run++) {
    const value = lab.snapshot();
    await lab.step(value.cronJobs[0].nextRunMs - value.clockMs);
    for (let i = 0; i < 12 && lab.snapshot().cronJobs[0].status.active; i++) {
      await lab.step(1000);
      await new Promise(resolve => setImmediate(resolve));
    }
    assert.equal(lab.snapshot().cronJobs[0].status.active, 0);
    assert.equal(lab.snapshot().cronJobs[0].status.created, run);
  }
  const value = lab.snapshot();
  assert.equal(value.models.length, 1);
  assert.equal(value.models[0].status.phase, "Complete");
  assert.equal(value.cronJobs[0].status.trimmed, 1);
  assert.equal(value.native[0].exitCode, 0);
  assert.ok(value.usage.work <= 64);
  assert.ok(byteSize(value) <= 16384);
  t.diagnostic(`native CronJob: snapshot=${byteSize(value)}, retained=${value.usage.retainedBytes}, work=${value.usage.work}`);
});
