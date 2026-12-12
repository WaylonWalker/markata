import assert from "node:assert/strict";
import { test } from "node:test";
import { openTeachingLab } from "./teaching.mjs";

let moduleID = 0;
class ElementStub {
  constructor(root = null) {
    this.root = root;
    this.dataset = {};
    this.isConnected = true;
  }
  hasAttribute(name) { return name === "data-markata-k8s-scope" && this.root === this; }
  closest(selector) {
    assert.equal(selector, "[data-markata-k8s-scope]");
    return this.root;
  }
  querySelectorAll() { return []; }
  querySelector() { return null; }
  setAttribute() {}
  append() {}
  getAnimations() { return []; }
}

async function runtime() {
  delete globalThis.markataKubernetesLabs;
  delete globalThis.markataKubernetesEngine;
  const definitions = new Map();
  globalThis.Element = ElementStub;
  globalThis.HTMLElement = ElementStub;
  globalThis.customElements = {
    get: name => definitions.get(name),
    define(name, constructor) {
      assert.ok(!definitions.has(name), `duplicate registration: ${name}`);
      definitions.set(name, constructor);
    },
  };
  globalThis.document = { documentElement: new ElementStub(), createElement: () => new ElementStub() };
  globalThis.window = {
    matchMedia: () => ({ addEventListener() {}, removeEventListener() {} }),
    addEventListener() {},
  };
  globalThis.MutationObserver = class { observe() {} disconnect() {} };
  await import(`../../pkg/plugins/kubernetes_lab_assets/article.mjs?embedding=${++moduleID}`);
  const root = () => { const element = new ElementStub(); element.root = element; return element; };
  const view = (scope, cluster, fixture = "selector-match") => {
    const name = fixture === "cronjob-v1" ? "markata-k8s-cronjob"
      : fixture === "job-v1" ? "markata-k8s-job" : "markata-k8s-view";
    const component = new (definitions.get(name))(scope);
    component.dataset = { cluster, fixture, schedule: "* * * * *", suspend: "false",
      deadline: "120", missed: "1", runs: "2", successHistory: "1", failureHistory: "1",
      outcome: "success", completions: "1", parallelism: "1", backoffLimit: "0" };
    component.render = () => {};
    component.connectedCallback();
    return component;
  };
  return { root, view, definitions };
}

function engine({ close = async () => {}, ready = Promise.resolve(), teaching = false } = {}) {
  let opened = 0;
  globalThis.markataKubernetesEngine = {
    version: 1,
    openLab() {
      opened++;
      return {
        ready, close, state: () => ({ ready: true }), nodeNames: () => [],
        subscribeProbeResults: () => () => {}, subscribeResourceChanges: () => () => {},
        resourceSnapshot: () => [], waitForConvergence: async () => {},
      };
    },
    ...(teaching && { openTeachingLab(options) { opened++; return openTeachingLab(options); } }),
  };
  return () => opened;
}

test("explicit scopes isolate same-name stores and each admit two labs", async () => {
  const { root, view } = await runtime();
  const first = root(), second = root();
  const a = view(first, "a"), shared = view(first, "a"), b = view(first, "b"), c = view(first, "c");
  const other = view(second, "a"), otherB = view(second, "b");
  assert.equal(a.store, shared.store);
  assert.notEqual(a.store, other.store);
  const opened = engine();
  await Promise.all([a.store.perform("start"), b.store.perform("start"), c.store.perform("start"),
    other.store.perform("start"), otherB.store.perform("start")]);
  assert.equal(opened(), 4);
  assert.equal(c.store.lab, null);
  await Promise.all([markataKubernetesLabs.dispose(first), markataKubernetesLabs.dispose(second)]);
});

test("CronJob, Job and native scenes share the two-live-lab scope cap and reset releases one slot", async () => {
  const { root, view } = await runtime();
  const scope = root();
  const first = view(scope, "schedule", "cronjob-v1"), second = view(scope, "overlap", "cronjob-v1");
  const third = view(scope, "batch", "job-v1"), fourth = view(scope, "native");
  const opened = engine({ teaching: true });
  try {
    await Promise.all([first, second, third, fourth].map(item => item.store.perform("start")));
    assert.equal(opened(), 2);
    assert.ok(first.store.lab && second.store.lab);
    assert.equal(third.store.lab, null);
    assert.equal(fourth.store.lab, null);
    assert.match(third.store.startBlockReason(), /two cluster instances/);
    assert.match(fourth.store.startBlockReason(), /two cluster instances/);
    await first.store.perform("reset");
    await third.store.perform("start");
    assert.equal(opened(), 3);
    assert.ok(third.store.lab);
    assert.equal(fourth.store.lab, null);
    assert.match(fourth.store.startBlockReason(), /two cluster instances/);
  } finally { await markataKubernetesLabs.dispose(scope); }
});

test("disposing a scope never recursively retires descendant scope roots", async () => {
  const { root, view } = await runtime();
  const parent = root(), child = root();
  const a = view(parent, "a"), b = view(child, "b");
  engine();
  await Promise.all([a.store.perform("start"), b.store.perform("start")]);
  // Malformed host nesting cannot turn root disposal into recursive teardown.
  parent.querySelectorAll = () => [child];
  try {
    await markataKubernetesLabs.dispose(parent);
    assert.equal(a.store.closed, true);
    assert.equal(b.store.closed, false);
    assert.ok(b.store.lab);
  } finally { await markataKubernetesLabs.dispose(child); }
});

test("global engine wins, invalid global reports only safe text, repeated registration reuses registry", async () => {
  const { root, view, definitions } = await runtime();
  const scope = root(), a = view(scope, "a");
  const opened = engine();
  await a.store.perform("start");
  assert.equal(opened(), 1);
  const registry = markataKubernetesLabs, constructor = definitions.get("markata-k8s-view");
  await import(`../../pkg/plugins/kubernetes_lab_assets/article.mjs?embedding=${++moduleID}`);
  assert.equal(markataKubernetesLabs, registry);
  assert.equal(definitions.get("markata-k8s-view"), constructor);
  await registry.dispose(scope);
  const b = view(root(), "b");
  globalThis.markataKubernetesEngine = { version: 2, openLab() { throw Error("private engine details"); } };
  await b.store.perform("start");
  assert.match(b.store.message, /Unable to initialize/);
  assert.doesNotMatch(b.store.message, /private|version|engine\.mjs/);
  await registry.dispose(b.store.article.element);
});

test("attached and detached disposal invalidates synchronously, shares cleanup and retains slots", async () => {
  const { root, view } = await runtime();
  const scope = root(), a = view(scope, "a"), b = view(scope, "b");
  let finish;
  const closing = new Promise(resolve => { finish = resolve; });
  engine({ close: () => closing });
  await Promise.all([a.store.perform("start"), b.store.perform("start")]);
  const disposal = markataKubernetesLabs.dispose(scope);
  assert.equal(a.store.closed, true);
  assert.equal(a.store.views.size, 0);
  assert.equal(markataKubernetesLabs.dispose(scope), disposal);
  const replacement = view(scope, "a");
  await replacement.store.perform("start");
  assert.equal(replacement.store.lab, null);
  finish();
  await disposal;
  await replacement.store.perform("start");
  assert.ok(replacement.store.lab);
  scope.isConnected = false;
  await markataKubernetesLabs.dispose(scope);
  await markataKubernetesLabs.dispose(scope);
  await assert.rejects(markataKubernetesLabs.dispose(new ElementStub()), TypeError);
  await assert.rejects(markataKubernetesLabs.dispose(null), TypeError);
});

test("disposal cancels initialization and cleanup failure can be retried without freeing ownership", async () => {
  const { root, view } = await runtime();
  const scope = root(), a = view(scope, "a");
  let finish;
  const ready = new Promise(resolve => { finish = resolve; });
  engine({ ready });
  const starting = a.store.perform("start");
  const disposal = markataKubernetesLabs.dispose(scope);
  finish();
  await Promise.all([starting, disposal]);
  assert.equal(a.store.lab, null);
  const b = view(scope, "b");
  let fail = true;
  engine({ close: async () => { if (fail) throw Error("private cleanup details"); } });
  await b.store.perform("start");
  await assert.rejects(markataKubernetesLabs.dispose(scope), /Unable to close/);
  assert.ok(b.store.lab);
  assert.doesNotMatch(b.store.message, /private/);
  fail = false;
  await markataKubernetesLabs.dispose(scope);
  assert.equal(b.store.lab, null);
});

test("disposal cancels store timers, detaches observers and ignores late startup", async () => {
  const { root, view } = await runtime();
  const scope = root(), a = view(scope, "a");
  let finish;
  const ready = new Promise(resolve => { finish = resolve; });
  engine({ ready });
  const starting = a.store.perform("start");
  await Promise.resolve();
  await Promise.resolve();
  assert.ok(a.store.lab);
  const wait = a.store.wait(60000);
  const disposal = markataKubernetesLabs.dispose(scope);
  assert.equal(a.disposed, true);
  assert.equal(a.store.waits.size, 0);
  assert.equal(a.store.unsubscribeResources, null);
  assert.equal(a.store.unsubscribeProbes, null);
  await Promise.all([wait, disposal]);
  const message = a.store.message;
  finish();
  await starting;
  assert.equal(a.store.message, message);
  assert.equal(a.store.startConverged, false);
});

test("a conflicting registry is rejected visibly instead of overwritten", async () => {
  await runtime();
  const conflict = { version: 2, dispose() {} };
  globalThis.markataKubernetesLabs = conflict;
  await assert.rejects(import(`../../pkg/plugins/kubernetes_lab_assets/article.mjs?embedding=${++moduleID}`),
    /Incompatible Kubernetes labs runtime/);
  assert.equal(markataKubernetesLabs, conflict);
});

test("Start reserves capacity before notifying and synchronous retirement prevents initialization", async () => {
  const { root, view } = await runtime();
  const scope = root(), a = view(scope, "a"), b = view(scope, "b"), c = view(scope, "c");
  const opened = engine();
  let starts;
  a.render = () => {
    if (a.store.busy && !starts) {
      starts = [];
      starts.push(b.store.perform("start"), c.store.perform("start"));
    }
  };
  await a.store.perform("start");
  await Promise.all(starts);
  assert.equal(opened(), 2);
  await markataKubernetesLabs.dispose(scope);
  const next = view(root(), "next");
  let disposal;
  next.render = () => {
    if (next.store.busy && !disposal) disposal = markataKubernetesLabs.dispose(next.store.article.element);
  };
  await next.store.perform("start");
  await disposal;
  assert.equal(opened(), 2);
  assert.equal(next.store.lab, null);
});
