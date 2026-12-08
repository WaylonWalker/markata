import test from "node:test";
import assert from "node:assert/strict";
import { fixture, openLab } from "./runtime.mjs";

async function until(predicate, timeout = 20000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    if (predicate()) return;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw new Error("Timed out waiting for simulated controller state");
}

test("fixtures differ only in service selector", () => {
  const good = fixture();
  const bad = fixture({ broken: true });
  assert.deepEqual(good[0], bad[0]);
  assert.equal(good[1].spec.selector.app, "web");
  assert.equal(bad[1].spec.selector.app, "missing");
});

test("independent cluster state, real request results and scaling", { timeout: 90000 }, async () => {
  let healthy, broken;
  const errors = [];
  try {
    healthy = await openLab({ onError: error => errors.push(error) });
    broken = await openLab({ broken: true, onError: error => errors.push(error) });
    await until(() => [healthy, broken].every(lab => lab.snapshot().filter(pod => pod.ready).length === 2));
    const good = await healthy.request();
    assert.equal(good.status, 200);
    const bad = await broken.request();
    assert.ok(bad.error || bad.status >= 400, JSON.stringify(bad));
    await healthy.scale(3);
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 3);
    assert.equal(broken.snapshot().filter(pod => pod.ready).length, 2);
    assert.deepEqual(errors, []);
    await healthy.close();
    await healthy.close();
    await assert.rejects(healthy.request(), /closed/);
  } finally {
    await Promise.allSettled([healthy?.close(), broken?.close()]);
  }
});
