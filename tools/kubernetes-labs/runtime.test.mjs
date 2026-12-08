import test from "node:test";
import assert from "node:assert/strict";
import { allSettledOrThrow } from "./pair.mjs";
import { fixture, openLab } from "./runtime.mjs";

async function until(predicate, timeout = 20000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    if (predicate()) return;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw new Error("Timed out waiting for simulated controller state");
}

test("fixtures differ only in Service selector", () => {
  const good = fixture();
  const bad = fixture({ broken: true });
  assert.deepEqual(good[0], bad[0]);
  assert.equal(good[1].spec.selector.app, "web");
  assert.equal(bad[1].spec.selector.app, "missing");
});

test("paired operations keep their caller waiting after an early rejection", async () => {
  let releaseSlow;
  let settled = false;
  const slow = new Promise(resolve => { releaseSlow = resolve; });
  const paired = allSettledOrThrow([Promise.reject(new Error("first failed")), slow])
    .finally(() => { settled = true; });
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(settled, false);
  releaseSlow("finished");
  await assert.rejects(paired, /first failed/);
  assert.equal(settled, true);
});

test("two actual clusters converge, route, repair, scale, replace a Pod and close", { timeout: 90000 }, async () => {
  const errors = [];
  const updates = { healthy: 0, broken: 0 };
  const healthy = await openLab({ onError: error => errors.push(error), onChange: () => updates.healthy++ });
  const broken = await openLab({ broken: true, onError: error => errors.push(error), onChange: () => updates.broken++ });
  try {
    await Promise.all([healthy.waitForConvergence(), broken.waitForConvergence()]);
    assert.equal(healthy.state().nodeCount, 3);
    assert.equal(broken.state().nodeCount, 3);
    await until(() => [healthy, broken].every(lab => lab.snapshot().filter(pod => pod.ready).length === 2));
    await until(() => healthy.state().endpointCount === 2);
    assert.equal(broken.state().endpointCount, 0);

    assert.deepEqual(await healthy.request(), {
      status: 200, body: "hello from Markata's simulated HTTP server\n", error: null, code: null,
    });
    const failed = await broken.request();
    assert.equal(failed.status, null);
    assert.equal(failed.code, "ECONNREFUSED");
    await assert.rejects(healthy.request("https://example.com/"), /External and caller-supplied network targets are disabled/);

    const before = healthy.snapshot();
    assert.ok(Object.isFrozen(before[0]));
    assert.throws(() => { before[0].name = "tampered"; }, TypeError);
    assert.notEqual(healthy.snapshot()[0].name, "tampered");

    const removedUID = await healthy.replacePod();
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 2
      && !healthy.snapshot().some(pod => pod.uid === removedUID));
    assert.equal(new Set(healthy.snapshot().map(pod => pod.uid)).size, 2);

    await healthy.scale(3);
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 3);
    assert.equal(broken.snapshot().filter(pod => pod.ready).length, 2);

    await broken.setBroken(false);
    assert.equal((await broken.request()).status, 200);
    assert.equal(broken.state().endpointCount, 2);
    assert.deepEqual(errors, []);

    const beforeClose = { ...updates };
    await Promise.all([healthy.close(), broken.close()]);
    await Promise.all([healthy.close(), broken.close()]);
    await new Promise(resolve => setTimeout(resolve, 150));
    assert.deepEqual(updates, beforeClose, "informers must not update subscribers after close");
    await assert.rejects(healthy.request(), /closed/);
    await assert.rejects(broken.request(), /closed/);
  } finally {
    await Promise.all([healthy.close(), broken.close()]);
  }
});

test("closing a cluster cancels pending scaling and settles teardown", { timeout: 30000 }, async () => {
  let updates = 0;
  const lab = await openLab({ onChange: () => updates++ });
  try {
    await lab.waitForConvergence();
    const pendingScale = lab.scale(5);
    const closing = lab.close();
    const [scaleResult, closeResult] = await Promise.allSettled([pendingScale, closing]);
    assert.equal(closeResult.status, "fulfilled");
    assert.equal(scaleResult.status, "rejected");
    assert.match(String(scaleResult.reason), /closed/);
    const afterClose = updates;
    await new Promise(resolve => setTimeout(resolve, 150));
    assert.equal(updates, afterClose, "no queued informer updates may run after close resolves");
  } finally {
    await lab.close();
  }
});
