import test from "node:test";
import assert from "node:assert/strict";
import { Cluster } from "@ngrok/webernetes";
import { withBusyState } from "./busy.mjs";
import { allSettledOrThrow } from "./pair.mjs";
import { fixture, openLab } from "./runtime.mjs";

test("node teaching loss evicts old UIDs, reschedules elsewhere and restores the server", { timeout: 90000 }, async () => {
  let cluster;
  const phases = [];
  let lab;
  let updates = 0;
  lab = openLab({ readinessProbe: true, readinessReplicas: 2,
    clusterFactory(options) { cluster = new Cluster(options); return cluster; },
    onChange() { updates++; if (lab?.state().nodeLoss) phases.push(lab.state().nodeLoss.phase); },
  });
  try {
    await lab.ready;
    await until(() => lab.snapshot().length === 2 && lab.snapshot().every(pod => pod.ready) && lab.state().endpointCount === 2);
    const before = lab.snapshot();
    const victim = before.find(pod => pod.node !== "node-1");
    assert.ok(victim);
    const oldNode = lab.resourceSnapshot("nodes").find(node => node.metadata.name === victim.node);
    assert.ok(oldNode, "Node observation is independent of workload placement");
    assert.ok(Object.isFrozen(oldNode));
    assert.equal(lab.resourceSnapshot("nodes").length, 3);
    await assert.rejects(lab.loseNode("node-1"), /non-control-plane/);
    await assert.rejects(lab.restoreNode(victim.node), /not the lost/);
    const originalDelete = cluster.api.corev1.deleteNamespacedPod.bind(cluster.api.corev1);
    cluster.api.corev1.deleteNamespacedPod = async options => {
      assert.equal(lab.resourceSnapshot("nodes").some(node => node.metadata.name === victim.node), false);
      assert.equal(lab.state().nodeLoss.phase, "teaching-eviction");
      assert.ok(lab.snapshot().some(pod => pod.uid === victim.uid), "no replacement before explicit eviction");
      assert.equal(options.body.preconditions.uid, victim.uid);
      return originalDelete(options);
    };
    const loss = await lab.loseNode(victim.node);
    cluster.api.corev1.deleteNamespacedPod = originalDelete;
    assert.deepEqual(loss.removedUIDs, [victim.uid]);
    assert.equal(loss.replacementUIDs.length, 1);
    assert.ok(!before.some(pod => loss.replacementUIDs.includes(pod.uid)));
    assert.ok(lab.snapshot().every(pod => pod.ready && pod.node !== victim.node));
    assert.ok(phases.includes("server-stopped") && phases.includes("teaching-eviction"));
    assert.equal(lab.state().nodeLoss.provenance, "markata-model");
    assert.equal(lab.state().nodeCount, 2);
    await assert.rejects(lab.loseNode("node-3"), /Restore the lost/);
    const request = await lab.request();
    assert.equal(request.status, 200);
    assert.ok(lab.snapshot().some(pod => pod.uid === request.servedBy?.uid));
    const surviving = lab.snapshot();
    await lab.restoreNode(victim.node);
    assert.equal(lab.state().nodeLoss, null);
    assert.equal(lab.state().nodeCount, 3);
    const restored = lab.resourceSnapshot("nodes").find(node => node.metadata.name === victim.node);
    assert.ok(restored && restored.metadata.uid !== oldNode.metadata.uid);
    assert.deepEqual(lab.snapshot(), surviving, "restore does not migrate existing Pods");
  } finally { await lab.close(); }
  assert.equal(cluster.clock.pendingTaskCount(), 0);
  assert.equal(cluster.listenerCount("request"), 0);
  assert.equal(cluster.listenerCount("response"), 0);
  assert.ok(cluster.servers.every(server => server.ctx?.err()));
  const closedUpdates = updates;
  await new Promise(resolve => setTimeout(resolve, 200));
  assert.equal(updates, closedUpdates, "no post-teardown listeners");
  await assert.rejects(lab.loseNode("node-2"), /closed/);
});

test("an empty worker loss creates no replacement and restore accepts new placement", { timeout: 60000 }, async () => {
  const lab = openLab();
  try {
    await lab.ready;
    await until(() => lab.snapshot().length === 2 && lab.snapshot().every(pod => pod.ready) && lab.state().endpointCount === 2);
    assert.equal(lab.snapshot().some(pod => pod.node === "node-3"), false);
    const before = lab.snapshot();
    const loss = await lab.loseNode("node-3");
    assert.deepEqual(loss.removedUIDs, []);
    assert.deepEqual(loss.replacementUIDs, []);
    assert.deepEqual(lab.snapshot(), before);
    await lab.restoreNode("node-3");
    await lab.scale(5);
    assert.ok(lab.snapshot().some(pod => pod.node === "node-3" && pod.ready), "restored kubelet runs new scheduled Pods");
  } finally { await lab.close(); }
});

test("close during restore fences late boot and Node creation", { timeout: 60000 }, async t => {
  let cluster;
  let entered;
  let release;
  const started = new Promise(resolve => { entered = resolve; });
  const delay = new Promise(resolve => { release = resolve; });
  const lab = openLab({ clusterFactory(options) { cluster = new Cluster(options); return cluster; } });
  try {
    await lab.ready;
    await until(() => lab.snapshot().length === 2 && lab.snapshot().every(pod => pod.ready) && lab.state().endpointCount === 2);
    await lab.loseNode("node-3");
    const prototype = Object.getPrototypeOf(cluster.servers[2]);
    const boot = prototype.boot;
    t.mock.method(prototype, "boot", async function(ctx) { entered(); await delay; return boot.call(this, ctx); });
    const restoring = lab.restoreNode("node-3");
    const result = restoring.then(value => ({ value }), error => ({ error }));
    await started;
    const closing = lab.close();
    release();
    await closing;
    assert.match((await result).error.message, /closed/);
    await new Promise(resolve => setTimeout(resolve, 200));
    assert.equal(cluster.clock.pendingTaskCount(), 0);
    assert.equal(lab.resourceSnapshot("nodes").some(node => node.metadata.name === "node-3"), false);
  } finally { release?.(); await lab.close(); }
});

test("close cancels an in-flight node loss without late emissions", { timeout: 60000 }, async () => {
  let cluster;
  let release;
  let entered;
  const started = new Promise(resolve => { entered = resolve; });
  const delayed = new Promise(resolve => { release = resolve; });
  let updates = 0;
  const lab = openLab({ clusterFactory(options) { cluster = new Cluster(options); return cluster; },
    onChange() { updates++; } });
  try {
    await lab.ready;
    await until(() => lab.snapshot().every(pod => pod.ready) && lab.snapshot().length === 2);
    const server = cluster.servers[1];
    const original = server.close.bind(server);
    server.close = async () => { entered(); await delayed; return original(); };
    const losing = lab.loseNode("node-2");
    const lossResult = losing.then(value => ({ value }), error => ({ error }));
    await started;
    await assert.rejects(lab.loseNode("node-3"), /in progress/);
    const closing = lab.close();
    release();
    await closing;
    assert.match((await lossResult).error.message, /closed/);
    assert.equal(cluster.clock.pendingTaskCount(), 0);
    const count = updates;
    await new Promise(resolve => setTimeout(resolve, 200));
    assert.equal(updates, count);
  } finally { release?.(); await lab.close(); }
});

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

test("busy controls recover after startup failure", async () => {
  let busy = false;
  await assert.rejects(withBusyState(async () => {
    assert.equal(busy, true);
    throw new Error("startup failed");
  }, value => { busy = value; }), /startup failed/);
  assert.equal(busy, false);
});

test("two actual clusters converge, route, repair, scale, replace a Pod and close", { timeout: 90000 }, async () => {
  const errors = [];
  const updates = { healthy: 0, broken: 0 };
  const changes = { healthy: [], broken: [] };
  const healthy = await openLab({ onError: error => errors.push(error), onChange: () => updates.healthy++ });
  const broken = await openLab({ broken: true, onError: error => errors.push(error), onChange: () => updates.broken++ });
  const unsubscribeHealthy = healthy.subscribeResourceChanges(change => changes.healthy.push(change));
  const unsubscribeBroken = broken.subscribeResourceChanges(change => changes.broken.push(change));
  try {
    await Promise.all([healthy.ready, broken.ready]);
    await Promise.all([healthy.waitForConvergence(), broken.waitForConvergence()]);
    assert.equal(healthy.state().nodeCount, 3);
    assert.equal(broken.state().nodeCount, 3);
    await until(() => [healthy, broken].every(lab => lab.snapshot().filter(pod => pod.ready).length === 2));
    await until(() => healthy.state().endpointCount === 2);
    assert.equal(broken.state().endpointCount, 0);

    for (const lab of [healthy, broken]) {
      assert.equal(lab.resourceSnapshot("pods").length, 2);
      assert.equal(lab.resourceSnapshot("deployments").length, 1);
      assert.equal(lab.resourceSnapshot("replicasets").length, 1);
      assert.equal(lab.resourceSnapshot("services").length, 1);
      assert.equal(lab.resourceSnapshot("endpointslices").length, 1);
      const [deployment] = lab.resourceSnapshot("deployments");
      assert.ok(Object.isFrozen(deployment));
      assert.ok(Object.isFrozen(deployment.spec));
      assert.throws(() => { deployment.spec.replicas = 99; }, TypeError);
      assert.equal(lab.resourceSnapshot("nodes").length, 3);
      assert.throws(() => lab.resourceSnapshot("secrets"), /Unsupported Kubernetes lab resource kind/);
    }
    assert.equal(healthy.resourceSnapshot("services")[0].spec.selector.app, "web");
    assert.equal(broken.resourceSnapshot("services")[0].spec.selector.app, "missing");
    assert.ok(changes.healthy.some(change => change.kind === "pods" && change.type === "add"));
    assert.ok(changes.healthy.some(change => change.kind === "deployments" && change.type === "add"));

    const healthyResult = await healthy.request();
    assert.deepEqual(healthyResult, {
      status: 200, body: "hello from Markata's simulated HTTP server\n", error: null, code: null,
      servedBy: healthyResult.servedBy,
    });
    assert.ok(healthy.snapshot().some(pod => pod.uid === healthyResult.servedBy?.uid
      && pod.name === healthyResult.servedBy.name));
    const failed = await broken.request();
    assert.equal(failed.status, null);
    assert.equal(failed.code, "ECONNREFUSED");
    await assert.rejects(healthy.request("https://example.com/"), /External and caller-supplied network targets are disabled/);

    const before = healthy.snapshot();
    assert.ok(Object.isFrozen(before[0]));
    assert.throws(() => { before[0].name = "tampered"; }, TypeError);
    assert.notEqual(healthy.snapshot()[0].name, "tampered");

    const { removedUID: replacedUID, replacementUID } = await healthy.replacePod();
    assert.ok(healthy.snapshot().some(pod => pod.uid === replacementUID));
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 2
      && !healthy.snapshot().some(pod => pod.uid === replacedUID));
    assert.equal(new Set(healthy.snapshot().map(pod => pod.uid)).size, 2);

    await assert.rejects(healthy.deletePod("not-a-fixture-pod"), /not part of the currently observed fixed workload/);
    const beforeDelete = new Set(healthy.resourceSnapshot("pods").map(pod => pod.metadata.uid));
    const victimName = healthy.snapshot().find(pod => pod.ready).name;
    const removedUID = await healthy.deletePod(victimName);
    assert.ok(changes.healthy.some(change => change.kind === "pods" && change.type === "delete"
      && change.resource.metadata.uid === removedUID));
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 2
      && !healthy.snapshot().some(pod => pod.uid === removedUID));
    assert.equal(new Set(healthy.snapshot().map(pod => pod.uid)).size, 2);
    const afterDelete = new Set(healthy.resourceSnapshot("pods").map(pod => pod.metadata.uid));
    assert.equal([...beforeDelete].filter(uid => !afterDelete.has(uid)).length, 1);
    assert.equal([...afterDelete].filter(uid => !beforeDelete.has(uid)).length, 1,
      "the replacement must be observed with a new UID");

    let detachedEvents = 0;
    const detach = healthy.subscribeResourceChanges(() => detachedEvents++);
    detach();
    await healthy.scale(3);
    await until(() => healthy.snapshot().filter(pod => pod.ready).length === 3);
    assert.equal(healthy.resourceSnapshot("deployments")[0].spec.replicas, 3);
    assert.equal(healthy.resourceSnapshot("pods").length, 3);
    assert.equal(detachedEvents, 0, "an unsubscribed listener receives no subsequent informer events");
    assert.ok(changes.healthy.some(change => change.kind === "replicasets" && change.type === "update"));
    assert.equal(broken.snapshot().filter(pod => pod.ready).length, 2);

    assert.equal(broken.resourceSnapshot("endpointslices").flatMap(slice => slice.endpoints ?? []).length, 0);
    await broken.setBroken(false);
    await until(() => broken.state().endpointCount === 2);
    assert.equal((await broken.request()).status, 200);
    assert.equal(broken.state().endpointCount, 2);
    assert.equal(broken.resourceSnapshot("services")[0].spec.selector.app, "web");
    assert.equal(broken.resourceSnapshot("endpointslices").flatMap(slice => slice.endpoints ?? [])
      .filter(endpoint => endpoint.conditions?.ready !== false).length, 2);
    assert.ok(changes.broken.some(change => change.kind === "services" && change.type === "update"));
    assert.ok(changes.broken.some(change => change.kind === "endpointslices" && change.type === "update"));
    assert.equal(updates.healthy, changes.healthy.length,
      "the existing onChange callback runs for every observed kind change");
    assert.equal(updates.broken, changes.broken.length,
      "the existing onChange callback includes Service and EndpointSlice changes");
    assert.deepEqual(errors, []);

    unsubscribeHealthy();
    const beforeClose = { ...updates };
    const changesBeforeClose = { healthy: changes.healthy.length, broken: changes.broken.length };
    await Promise.all([healthy.close(), broken.close()]);
    await Promise.all([healthy.close(), broken.close()]);
    await new Promise(resolve => setTimeout(resolve, 150));
    assert.deepEqual(updates, beforeClose, "informers must not update subscribers after close");
    assert.deepEqual({ healthy: changes.healthy.length, broken: changes.broken.length }, changesBeforeClose,
      "unsubscribed resource listeners must stay silent");
    assert.equal(healthy.resourceSnapshot("pods").length, 3,
      "the healthy lab retains its own scaled workload snapshot");
    assert.equal(broken.resourceSnapshot("pods").length, 2,
      "the repaired lab retains its independent workload snapshot");
    await assert.rejects(healthy.request(), /closed/);
    await assert.rejects(broken.request(), /closed/);
  } finally {
    await Promise.all([healthy.close(), broken.close()]);
  }
});

function controlledLab(options = {}) {
  const callbacks = new Map();
  const events = new Map();
  const cluster = {
    servers: [],
    registerImage() {},
    on(kind, callback) { events.set(kind, callback); },
    async init() {},
    informer(kind, callback) {
      callbacks.set(kind, callback);
      return { stop() {} };
    },
    async apply() {},
    api: { corev1: { async deleteNamespacedPod() {} } },
    async close() {},
  };
  const lab = openLab({ ...options, clusterFactory: () => cluster });
  const pod = uid => ({
    metadata: { name: `web-${uid}`, uid, labels: { app: "web" } },
    status: { conditions: [{ type: "Ready", status: "True" }] },
  });
  return { lab, cluster, callbacks, events, pod };
}

for (const replicas of [1, 3]) {
  test(`${replicas} replica traffic identity matches response chains for six sequential requests`, { timeout: 60000 }, async () => {
    const responses = [];
    const lab = openLab({ replicas, clusterFactory: options => {
      const cluster = new Cluster(options);
      cluster.on("response", event => {
        if (event.request.url.href === "http://192.168.1.1:31003/") responses.push(event);
      });
      return cluster;
    } });
    try {
      await lab.ready;
      await lab.waitForConvergence();
      await until(() => lab.snapshot().filter(pod => pod.ready).length === replicas);
      for (let index = 0; index < 6; index++) {
        const result = await lab.request();
        assert.equal(result.status, 200);
        assert.ok(result.servedBy, `request ${index + 1} must identify its answering Pod`);
        const answeringPod = responses[index].chain.find(hop => hop.type === "pod").resource;
        assert.deepEqual(result.servedBy, { uid: answeringPod.metadata.uid, name: answeringPod.metadata.name });
        assert.ok(lab.snapshot().some(pod => pod.uid === result.servedBy.uid && pod.name === result.servedBy.name));
      }
    } finally { await lab.close(); }
  });
}

test("correlated identity is frozen, serializable and retained after Pod observations change", async () => {
  const { lab, cluster, callbacks, events, pod } = controlledLab({ readinessProbe: true });
  await lab.ready;
  const answeringPod = pod("answer");
  const url = new URL("http://192.168.1.1:31003/");
  callbacks.get("pods")("add", answeringPod);
  callbacks.get("services")("add", { metadata: { name: "web", uid: "service" } });
  callbacks.get("endpointslices")("add", {
    metadata: { name: "web", uid: "slice", labels: { "kubernetes.io/service-name": "web" },
      ownerReferences: [{ kind: "Service", name: "web", uid: "service" }] }, endpoints: [],
  });
  cluster.fetch = async () => {
    events.get("request")({ request: { url, header: { "x-webernetes-request-id": ["user"] } } });
    events.get("response")({ request: { url, header: { "X-Webernetes-Request-Id": ["user"] } },
      chain: [{ type: "pod", resource: answeringPod }] });
    return { status: 200, body: "hello" };
  };
  try {
    const result = await lab.request();
    assert.deepEqual(result.servedBy, { uid: "answer", name: "web-answer" });
    assert.ok(Object.isFrozen(result));
    assert.ok(Object.isFrozen(result.servedBy));
    assert.throws(() => { result.servedBy.name = "changed"; }, TypeError);
    assert.deepEqual(JSON.parse(JSON.stringify(result)), {
      status: 200, body: "hello", error: null, code: null, servedBy: { uid: "answer", name: "web-answer" },
    });
    callbacks.get("pods")("delete", answeringPod);
    assert.deepEqual(lab.state().lastRequest, result);
    assert.ok(Object.isFrozen(lab.state().lastRequest.servedBy));
  } finally { await lab.close(); }
});

test("missing, competing and ambiguous response evidence keeps answering identity unknown", async () => {
  const { lab, cluster, callbacks, events, pod } = controlledLab();
  await lab.ready;
  const answeringPod = pod("answer");
  callbacks.get("pods")("add", answeringPod);
  callbacks.get("services")("add", { metadata: { name: "web", uid: "service" } });
  callbacks.get("endpointslices")("add", {
    metadata: { name: "web", uid: "slice", labels: { "kubernetes.io/service-name": "web" },
      ownerReferences: [{ kind: "Service", name: "web", uid: "service" }] }, endpoints: [],
  });
  const request = (id = "user", target = "http://192.168.1.1:31003/") =>
    ({ url: new URL(target), header: id === null ? {} : { "X-Webernetes-Request-Id": [id] } });
  const cases = [
    { name: "no response event", responses: [] },
    { name: "missing request ID", id: null },
    { name: "conflicting header IDs", header: { "X-Webernetes-Request-Id": ["user", "other"] } },
    { name: "conflicting header casing", header: { "X-Webernetes-Request-Id": ["user"], "x-webernetes-request-id": ["other"] } },
    { name: "wrong response ID", responseRequest: request("other") },
    { name: "probe response", responseRequest: request("user", "http://10.0.0.2:8080/readyz") },
    { name: "competing same-target request", competing: true },
    { name: "missing Pod chain", chain: [] },
    { name: "multiple Pod hops", chain: [answeringPod, pod("other")].map(resource => ({ type: "pod", resource })) },
    { name: "unobserved UID", chain: [{ type: "pod", resource: pod("other") }] },
    { name: "wrong name", chain: [{ type: "pod", resource: { metadata: { uid: "answer", name: "wrong" } } }] },
    { name: "multiple matching responses", duplicate: true },
  ];
  try {
    for (const scenario of cases) {
      cluster.fetch = async () => {
        const userRequest = request(scenario.id === null ? null : "user");
        if (scenario.header) userRequest.header = scenario.header;
        events.get("request")({ request: userRequest });
        if (scenario.competing) events.get("request")({ request: request("other") });
        const response = { request: scenario.responseRequest ?? request(),
          chain: scenario.chain ?? [{ type: "pod", resource: answeringPod }] };
        if (scenario.responses === undefined) events.get("response")(response);
        if (scenario.duplicate) events.get("response")(response);
        return { status: 200, body: "hello" };
      };
      assert.equal((await lab.request()).servedBy, null, scenario.name);
    }
    cluster.fetch = async () => { throw Object.assign(new Error("refused"), { code: "ECONNREFUSED" }); };
    assert.equal((await lab.request()).servedBy, null, "routing failure has no answering Pod");
  } finally { await lab.close(); }
});

test("a pending fetch rejects concurrent user requests and releases the correlation lock", async () => {
  const { lab, cluster, callbacks, events, pod } = controlledLab();
  await lab.ready;
  const answeringPod = pod("answer");
  callbacks.get("pods")("add", answeringPod);
  callbacks.get("services")("add", { metadata: { name: "web", uid: "service" } });
  callbacks.get("endpointslices")("add", {
    metadata: { name: "web", uid: "slice", labels: { "kubernetes.io/service-name": "web" },
      ownerReferences: [{ kind: "Service", name: "web", uid: "service" }] }, endpoints: [],
  });
  let release;
  let started;
  const gate = new Promise(resolve => { release = resolve; });
  const dispatch = new Promise(resolve => { started = resolve; });
  cluster.fetch = async () => {
    const request = { url: new URL("http://192.168.1.1:31003/"), header: { "X-Webernetes-Request-Id": ["user"] } };
    events.get("request")({ request });
    started();
    await gate;
    events.get("response")({ request, chain: [{ type: "pod", resource: answeringPod }] });
    return { status: 200, body: "hello" };
  };
  try {
    const first = lab.request();
    await dispatch;
    const second = assert.rejects(lab.request(), /A simulated request is already in flight/);
    await new Promise(resolve => setImmediate(resolve));
    release();
    await second;
    assert.deepEqual((await first).servedBy, { uid: "answer", name: "web-answer" });
    assert.deepEqual((await lab.request()).servedBy, { uid: "answer", name: "web-answer" });
  } finally { release(); await lab.close(); }
});

test("real readiness probes overlap a pending user fetch without supplying its identity", { timeout: 60000 }, async () => {
  let release;
  let started;
  const gate = new Promise(resolve => { release = resolve; });
  const dispatch = new Promise(resolve => { started = resolve; });
  const responses = [];
  const lab = openLab({ readinessProbe: true, clusterFactory: options => {
    const cluster = new Cluster(options);
    cluster.on("response", event => responses.push(event));
    const fetch = cluster.fetch.bind(cluster);
    cluster.fetch = async (...args) => { started(); await gate; return fetch(...args); };
    return cluster;
  } });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    const pending = lab.request();
    await dispatch;
    const before = responses.length;
    await until(() => responses.slice(before).some(event => event.request.url.pathname === "/readyz"));
    const probe = responses.slice(before).find(event => event.request.url.pathname === "/readyz");
    release();
    const result = await pending;
    const user = responses.find(event => event.request.url.href === "http://192.168.1.1:31003/");
    assert.ok(user);
    assert.notEqual(probe.request.header["X-Webernetes-Request-Id"][0], user.request.header["X-Webernetes-Request-Id"][0]);
    const answeringPod = user.chain.find(hop => hop.type === "pod").resource;
    assert.deepEqual(result.servedBy, { uid: answeringPod.metadata.uid, name: answeringPod.metadata.name });
  } finally { release(); await lab.close(); }
});

test("definition options reject unsupported and conflicting inputs before construction", () => {
  const invalid = [
    { unknown: true }, { broken: "false" }, { readinessProbe: "true" }, { seed: 1.5 },
    { readinessProbe: true, replicas: 1 }, { readinessProbe: true, broken: true },
  ];
  for (const options of invalid) {
    let constructions = 0;
    assert.throws(() => openLab({
      ...options, clusterFactory: () => { constructions++; throw new Error("constructed"); },
    }), TypeError);
    assert.equal(constructions, 0);
  }
});

test("observation waits own one timer and settle on the informer event without polling", async t => {
  const { lab, callbacks } = controlledLab();
  await lab.ready;
  const nativeSetTimeout = globalThis.setTimeout;
  let timers = 0;
  t.mock.method(globalThis, "setTimeout", (...args) => { timers++; return nativeSetTimeout(...args); });
  try {
    const waiting = lab.waitForConvergence(500);
    assert.equal(timers, 1);
    let settled = false;
    waiting.then(() => { settled = true; });
    callbacks.get("services")("add", { metadata: { name: "web", uid: "service" } });
    callbacks.get("endpointslices")("add", {
      metadata: { name: "web", uid: "slice", labels: { "kubernetes.io/service-name": "web" },
        ownerReferences: [{ kind: "Service", name: "web", uid: "service" }] },
      endpoints: [],
    });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(settled, true, "an event must resolve the wait before a polling interval");
    await waiting;
    assert.equal(timers, 1);
    const pending = lab.scale(2);
    await new Promise(resolve => setImmediate(resolve));
    await lab.close();
    await assert.rejects(pending, /closed/);
  } finally {
    await lab.close();
  }
});

test("repeated deletes do not attach reactions to a lab-lifetime promise", async t => {
  const { lab, cluster, callbacks, pod } = controlledLab();
  await lab.ready;
  const reactions = new Map();
  const nativeThen = Promise.prototype.then;
  t.mock.method(Promise.prototype, "then", function (...args) {
    reactions.set(this, (reactions.get(this) ?? 0) + 1);
    return nativeThen.apply(this, args);
  });
  try {
    for (let index = 0; index < 12; index++) {
      const victim = pod(String(index));
      callbacks.get("pods")("add", victim);
      cluster.api.corev1.deleteNamespacedPod = async () => callbacks.get("pods")("delete", victim);
      assert.equal(await lab.deletePod(victim.metadata.name), String(index));
    }
    assert.ok([...reactions.values()].every(count => count < 12),
      "completed operations must not accumulate reactions on the close signal");
  } finally {
    t.mock.restoreAll();
    await lab.close();
  }
});

test("Pod delete and replacement timeouts close the lab", async () => {
  for (const operation of ["delete", "replace"]) {
    const { lab, cluster, callbacks, pod } = controlledLab({ convergenceTimeout: 30 });
    await lab.ready;
    const victim = pod("old");
    callbacks.get("pods")("add", victim);
    if (operation === "delete") cluster.api.corev1.deleteNamespacedPod = () => new Promise(() => {});
    else cluster.api.corev1.deleteNamespacedPod = async () => callbacks.get("pods")("delete", victim);
    let closes = 0;
    cluster.close = async () => { closes++; };
    try {
      await assert.rejects(operation === "delete" ? lab.deletePod("web-old") : lab.replacePod(),
        error => error.code === "MARKATA_LAB_TIMEOUT");
      assert.equal(closes, 1);
      await assert.rejects(lab.scale(1), /closed/);
    } finally {
      await lab.close();
    }
  }
});

test("Pod timeout keeps the primary error when cleanup fails", async () => {
  const { lab, cluster, callbacks, pod } = controlledLab({ convergenceTimeout: 20 });
  await lab.ready;
  callbacks.get("pods")("add", pod("old"));
  cluster.api.corev1.deleteNamespacedPod = () => new Promise(() => {});
  cluster.close = async () => { throw new Error("cleanup failed"); };
  await assert.rejects(lab.deletePod("web-old"), error => error instanceof AggregateError
    && error.cause.code === "MARKATA_LAB_TIMEOUT" && /cleanup failed/.test(String(error.errors[1])));
  cluster.close = async () => {};
  await lab.close();
});

test("replacePod resolves only with a newly observed UID, not another existing Pod", async () => {
  const { lab, cluster, callbacks, pod } = controlledLab();
  await lab.ready;
  const victim = pod("old");
  callbacks.get("pods")("add", victim);
  callbacks.get("pods")("add", pod("survivor"));
  cluster.api.corev1.deleteNamespacedPod = async () => callbacks.get("pods")("delete", victim);
  try {
    let settled = false;
    const replacing = lab.replacePod().then(value => { settled = true; return value; });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(settled, false);
    callbacks.get("pods")("add", pod("new"));
    assert.deepEqual(await replacing, { removedUID: "old", replacementUID: "new" });
  } finally {
    await lab.close();
  }
});

test("scale and selector mutations share one API-plus-observation deadline and close on timeout", async () => {
  for (const operation of ["scale", "selector"]) {
    for (const stalledAPI of [true, false]) {
      const { lab, cluster } = controlledLab({ convergenceTimeout: 40 });
      await lab.ready;
      cluster.apply = () => stalledAPI ? new Promise(() => {})
        : new Promise(resolve => setTimeout(resolve, 30));
      let closes = 0;
      cluster.close = async () => { closes++; };
      const started = Date.now();
      try {
        const mutation = operation === "scale" ? lab.scale(2) : lab.setBroken(false);
        await assert.rejects(Promise.race([
          mutation,
          new Promise((_, reject) => setTimeout(() => reject(new Error("unbounded mutation")), 200)),
        ]), error => error.code === "MARKATA_LAB_TIMEOUT");
        assert.ok(Date.now() - started < 180);
        assert.equal(closes, 1);
      } finally {
        await lab.close();
      }
    }
  }
});

test("API elapsed time is deducted from scale and selector observation budgets", async t => {
  for (const operation of ["scale", "selector"]) {
    const { lab, cluster } = controlledLab({ convergenceTimeout: 40 });
    await lab.ready;
    let now = 1000;
    const delays = [];
    const nativeSetTimeout = globalThis.setTimeout;
    t.mock.method(Date, "now", () => now);
    t.mock.method(globalThis, "setTimeout", (callback, delay, ...args) => {
      delays.push(delay);
      return nativeSetTimeout(callback, delay, ...args);
    });
    cluster.apply = async () => { now += 30; };
    try {
      await assert.rejects(operation === "scale" ? lab.scale(2) : lab.setBroken(false),
        error => error.code === "MARKATA_LAB_TIMEOUT");
      assert.deepEqual(delays.slice(0, 2), [40, 10]);
    } finally {
      t.mock.restoreAll();
      await lab.close();
    }
  }
});

test("closing a cluster cancels pending scaling and settles teardown", { timeout: 30000 }, async () => {
  let updates = 0;
  const lab = await openLab({ onChange: () => updates++ });
  try {
    await lab.ready;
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

test("deletePod bounds a stalled API delete with its informer convergence deadline", { timeout: 30000 }, async () => {
  const apiDeleteStarted = Promise.withResolvers();
  const lab = openLab({
    convergenceTimeout: 100,
    clusterFactory: options => {
      const cluster = new Cluster(options);
      cluster.api.corev1.deleteNamespacedPod = () => {
        apiDeleteStarted.resolve();
        return new Promise(() => {});
      };
      return cluster;
    },
  });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    await until(() => lab.snapshot().length > 0);
    const startedAt = Date.now();
    const deleting = lab.deletePod(lab.snapshot()[0].name);
    await apiDeleteStarted.promise;
    await assert.rejects(deleting, error => error.code === "MARKATA_LAB_TIMEOUT"
      && /Observed deletion of Pod/.test(error.message));
    assert.ok(Date.now() - startedAt < 1000, "the API request must share the bounded convergence deadline");
  } finally {
    await lab.close();
  }
});

test("closing during a stalled API delete settles the pending delete caller", { timeout: 30000 }, async () => {
  const apiDeleteStarted = Promise.withResolvers();
  const lab = openLab({
    clusterFactory: options => {
      const cluster = new Cluster(options);
      cluster.api.corev1.deleteNamespacedPod = () => {
        apiDeleteStarted.resolve();
        return new Promise(() => {});
      };
      return cluster;
    },
  });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    await until(() => lab.snapshot().length > 0);
    const deleting = lab.deletePod(lab.snapshot()[0].name);
    await apiDeleteStarted.promise;
    const closeStartedAt = Date.now();
    await lab.close();
    await assert.rejects(deleting, /Cluster is closed/);
    assert.ok(Date.now() - closeStartedAt < 1000, "close must interrupt the delete wait promptly");
  } finally {
    await lab.close();
  }
});

test("dispose during actual Cluster.init cancels startup before informers attach", { timeout: 30000 }, async () => {
  let cluster;
  let enteredInit;
  const initEntered = new Promise(resolve => { enteredInit = resolve; });
  let updates = 0;
  const lab = openLab({
    onChange: () => updates++,
    clusterFactory: options => {
      cluster = new Cluster(options);
      const init = cluster.init.bind(cluster);
      cluster.init = () => {
        const running = init();
        enteredInit();
        return running;
      };
      return cluster;
    },
  });
  await initEntered;
  const closing = lab.close();
  await closing;
  await assert.rejects(lab.ready, /closed|context canceled/i);
  assert.equal(lab.state().closed, true);
  assert.ok(cluster.ctx.err(), "Cluster.close must cancel the upstream cluster context");
  assert.equal(cluster.clock.pendingTaskCount(), 0, "server work created during init must not outlive close");
  assert.equal(updates, 0, "startup disposal must not attach informers or notify subscribers");
  await assert.rejects(lab.request(), /closed/);
});

test("bounded close stops a delayed real node boot before it schedules kubelet tasks", { timeout: 30000 }, async () => {
  let cluster;
  let releaseRuntimeProbe;
  let enteredRuntimeProbe;
  let closeCalls = 0;
  let realRuntimeProbeFinished = false;
  let tasksAfterRuntimeProbe;
  const runtimeProbeEntered = new Promise(resolve => { enteredRuntimeProbe = resolve; });
  const runtimeProbeGate = new Promise(resolve => { releaseRuntimeProbe = resolve; });
  const lab = openLab({
    cleanupTimeout: 100,
    clusterFactory: options => {
      cluster = new Cluster(options);
      const close = cluster.close.bind(cluster);
      cluster.close = () => { closeCalls++; return close(); };
      const firstServer = cluster.servers[0];
      const kubelet = firstServer.kubelet;
      const updateRuntimeUp = kubelet.updateRuntimeUp.bind(kubelet);
      kubelet.updateRuntimeUp = async (...args) => {
        const result = await updateRuntimeUp(...args);
        realRuntimeProbeFinished = true;
        enteredRuntimeProbe();
        await runtimeProbeGate;
        tasksAfterRuntimeProbe = cluster.clock.pendingTaskCount();
        return result;
      };
      return cluster;
    },
  });
  const readySettled = lab.ready.then(
    value => ({ status: "fulfilled", value }),
    error => ({ status: "rejected", error }),
  );

  await runtimeProbeEntered;
  assert.ok(cluster.servers[0].ctx, "the first real server boot must be in progress");
  const closing = lab.close();
  const completion = lab.cleanupCompletion();
  let completed = false;
  const confirmed = completion.then(() => { completed = true; return true; }, () => false);
  await assert.rejects(closing, error => error.code === "MARKATA_LAB_TIMEOUT"
    && /Cluster teardown timed out after 100 ms/.test(error.message));
  assert.equal(lab.cleanupCompletion(), completion);
  assert.equal(completed, false, "the bounded rejection must not report cleanup complete");
  assert.equal(closeCalls, 0, "public close must not clear the clock while init still owns it");
  assert.equal(cluster.servers[0].kubelet.runtimeStatusUpdaterPromise, undefined);

  releaseRuntimeProbe();
  assert.equal(await confirmed, true, "cleanup must complete without another caller invoking close");
  const startup = await readySettled;
  assert.equal(startup.status, "rejected");
  await until(() => closeCalls === 1 && cluster.clock.pendingTaskCount() === 0, 5000);
  assert.equal(realRuntimeProbeFinished, true, "the actual first-node runtime probe must finish");
  assert.equal(tasksAfterRuntimeProbe, 0,
    "the closed kubelet continuation must stop before scheduling its runtime timers");
  assert.equal(cluster.servers[0].kubelet.runtimeStatusUpdaterPromise, undefined);
  assert.equal(cluster.servers[0].kubelet.statusManagerPromise, undefined);
  assert.equal(cluster.servers[0].kubelet.containerGCPromise, undefined);
  assert.equal(cluster.servers.slice(1).some(server => server.ctx), false,
    "closed initialization must stop before starting later nodes");
  await new Promise(resolve => setTimeout(resolve, 150));
  assert.equal(cluster.clock.pendingTaskCount(), 0, "late init work must be cleared by final teardown");
  assert.equal(lab.cleanupCompletion(), completion, "late cleanup must retain its successful confirmation");
});

test("startup timeout closes an initializer that ignores cancellation and blocks late continuation", { timeout: 30000 }, async () => {
  let cluster;
  let releaseInit;
  let updates = 0;
  const startedAt = Date.now();
  const lab = openLab({
    startupTimeout: 100,
    cleanupTimeout: 300,
    onChange: () => updates++,
    clusterFactory: options => {
      cluster = new Cluster(options);
      cluster.init = () => new Promise(resolve => { releaseInit = resolve; });
      return cluster;
    },
  });
  await assert.rejects(lab.ready, error => {
    const primary = error instanceof AggregateError ? error.errors[0] : error;
    return /Cluster startup timed out/.test(String(primary));
  });
  assert.equal(lab.state().closed, true);
  assert.ok(cluster.ctx.err(), "startup timeout must close the actual Cluster");
  assert.equal(cluster.clock.pendingTaskCount(), 0);
  assert.ok(Date.now() - startedAt < 1000, "startup timeout plus cleanup must remain bounded");
  releaseInit();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(updates, 0, "late init completion must not install informers or notify subscribers");
});

test("startup failure stays primary when cluster teardown also fails", async () => {
  const startupError = new Error("primary startup failure");
  const cleanupError = new Error("secondary close failure");
  const lab = openLab({
    clusterFactory: options => {
      const cluster = new Cluster(options);
      cluster.init = async () => { throw startupError; };
      cluster.close = async () => { throw cleanupError; };
      return cluster;
    },
  });
  await assert.rejects(lab.ready, error => error instanceof AggregateError
    && error.errors[0] === startupError
    && error.errors[1] === cleanupError
    && error.cause === startupError);
});

test("cluster close can be retried after cleanup rejects", { timeout: 30000 }, async () => {
  let cluster;
  let closeAttempts = 0;
  const lab = openLab({
    clusterFactory: options => {
      cluster = new Cluster(options);
      const close = cluster.close.bind(cluster);
      cluster.close = async () => {
        closeAttempts++;
        if (closeAttempts === 1) throw new Error("temporary cluster close failure");
        return close();
      };
      return cluster;
    },
  });

  await lab.ready;
  await assert.rejects(lab.close(), /temporary cluster close failure/);
  assert.equal(lab.cleanupCompletion(), undefined, "failed attempts must not report confirmed cleanup");
  assert.equal(closeAttempts, 1);

  await lab.close();
  assert.equal(closeAttempts, 2);
  assert.equal(lab.state().closed, true);
  assert.equal(cluster.clock.pendingTaskCount(), 0);
});

test("close deadlines leave cluster and informer cleanup tracked until both finish", { timeout: 30000 }, async () => {
  const clusterGate = Promise.withResolvers();
  const informerGate = Promise.withResolvers();
  const clusterStopped = Promise.withResolvers();
  let closeCalls = 0;
  let stopCalls = 0;
  let closeEvents = 0;
  const lab = openLab({
    cleanupTimeout: 100,
    onCloseStart: () => closeEvents++,
    clusterFactory: options => {
      const cluster = new Cluster(options);
      const close = cluster.close.bind(cluster);
      cluster.close = async () => {
        closeCalls++;
        await clusterGate.promise;
        await close();
        clusterStopped.resolve();
      };
      const informer = cluster.informer.bind(cluster);
      cluster.informer = (resource, callback, informerOptions) => {
        const watch = informer(resource, callback, informerOptions);
        if (resource === "pods") {
          const stop = watch.stop.bind(watch);
          watch.stop = async () => {
            stopCalls++;
            await informerGate.promise;
            await stop();
          };
        }
        return watch;
      };
      return cluster;
    },
  });
  try {
    await lab.ready;
    const closing = lab.close();
    const completion = lab.cleanupCompletion();
    let success = false;
    const confirmed = completion.then(() => { success = true; return true; }, () => false);
    assert.equal(lab.state().closed, true);
    assert.equal(closeEvents, 1, "the close callback runs before teardown settles");
    await assert.rejects(closing, { code: "MARKATA_LAB_TIMEOUT" });
    assert.equal(lab.cleanupCompletion(), completion);
    assert.equal(success, false);
    assert.equal(stopCalls, 1, "informer shutdown starts even if cluster shutdown stalls");

    clusterGate.resolve();
    await clusterStopped.promise;
    await assert.rejects(lab.close(), { code: "MARKATA_LAB_TIMEOUT" });
    assert.equal(success, false, "stopping the cluster alone cannot confirm cleanup");
    assert.deepEqual([closeCalls, stopCalls, closeEvents], [1, 1, 1], "retry waits on the existing cleanup");

    informerGate.resolve();
    assert.equal(await confirmed, true);
    assert.equal(lab.cleanupCompletion(), completion);
  } finally {
    clusterGate.resolve();
    informerGate.resolve();
    await lab.close();
  }
});

test("dispose during a real in-flight fetch cancels it and leaves no post-close updates", { timeout: 30000 }, async () => {
  let cluster;
  let updates = 0;
  const events = [];
  const lab = openLab({
    onChange: () => updates++,
    onEvent: event => { events.push(event); },
    clusterOptions: {
      latencyProvider: {
        clusterNetworkRequestLatency: () => 60000,
        clusterNetworkResponseLatency: () => 0,
        containerTerminationLatency: () => 0,
      },
    },
    clusterFactory: options => { cluster = new Cluster(options); return cluster; },
  });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    await until(() => lab.snapshot().filter(pod => pod.ready).length === 2);
    const request = lab.request();
    await until(() => events.some(event => event.type === "request"), 5000);
    const beganClose = Date.now();
    await lab.close();
    await assert.rejects(request, /Cluster is closed/);
    assert.ok(Date.now() - beganClose < 2000, "Cluster.close should cancel the upstream fetch context promptly");
    assert.ok(cluster.ctx.err());
    assert.ok(cluster.servers.every(server => server.ctx?.err()), "each node context must be cancelled");
    assert.equal(cluster.clock.pendingTaskCount(), 0, "Cluster.close must clear its pending simulated timers");
    const afterClose = updates;
    const eventsAfterClose = events.length;
    await new Promise(resolve => setTimeout(resolve, 150));
    assert.equal(updates, afterClose);
    assert.equal(events.length, eventsAfterClose, "network subscribers must stay silent after close");
  } finally {
    await lab.close();
  }
});

test("routing informer permits a request when a selector mismatch has zero endpoints", { timeout: 30000 }, async () => {
  const lab = openLab({ broken: true });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    assert.equal(lab.state().ready, true);
    assert.equal(lab.state().endpointSliceObserved, true);
    assert.equal(lab.state().endpointCount, 0);
    await until(() => lab.snapshot().filter(pod => pod.ready).length === 2);
    const result = await lab.request();
    assert.equal(result.status, null);
    assert.equal(result.code, "ECONNREFUSED");
  } finally {
    await lab.close();
  }
});

test("routing stays pending if the EndpointSlice informer has delivered no event", { timeout: 30000 }, async () => {
  const lab = openLab({
    replicas: 0,
    clusterFactory: options => {
      const cluster = new Cluster(options);
      const informer = cluster.informer.bind(cluster);
      cluster.informer = (resource, callback, informerOptions) => resource === "endpointslices"
        ? informer(resource, () => {}, informerOptions)
        : informer(resource, callback, informerOptions);
      return cluster;
    },
  });
  try {
    await lab.ready;
    assert.equal(lab.state().endpointSliceObserved, false);
    assert.equal(lab.state().ready, false);
    await assert.rejects(lab.waitForConvergence(100), /EndpointSlice informers/);
  } finally {
    await lab.close();
  }
});

test("Service and EndpointSlice observations must belong to the current Service lifecycle", async () => {
  const callbacks = new Map();
  const deliveredKinds = [];
  let fetchCalls = 0;
  const endpointSliceA = {
    metadata: {
      namespace: "default",
      name: "web-a",
      uid: "slice-uid-a",
      resourceVersion: "11",
      labels: { "kubernetes.io/service-name": "web" },
      ownerReferences: [{ kind: "Service", name: "web", uid: "service-uid-1" }],
    },
    endpoints: [{ conditions: { ready: true } }],
  };
  const service = {
    metadata: { namespace: "default", name: "web", uid: "service-uid-1", resourceVersion: "10" },
    spec: { selector: { app: "web" } },
  };
  const lab = openLab({
    clusterFactory: () => ({
      servers: [],
      registerImage() {},
      on() {},
      async init() {},
      informer(kind, callback) {
        callbacks.set(kind, callback);
        return { stop() {} };
      },
      async apply() {
        deliveredKinds.push("endpointslices");
        callbacks.get("endpointslices")("add", endpointSliceA);
        deliveredKinds.push("services");
        callbacks.get("services")("add", service);
      },
      async fetch() {
        fetchCalls++;
        return { status: 200, body: "ok" };
      },
      async close() {},
    }),
  });
  try {
    await lab.ready;
    assert.ok(deliveredKinds.indexOf("endpointslices") < deliveredKinds.indexOf("services"));
    assert.equal(lab.state().ready, true, "a later Service event recomputes an already-observed EndpointSlice route");
    assert.equal(lab.state().endpointCount, 1);

    const recreatedService = { ...service, metadata: { ...service.metadata, uid: "service-uid-2", resourceVersion: "20" } };
    callbacks.get("services")("add", recreatedService);
    assert.equal(lab.state().ready, false, "a new Service UID invalidates route readiness before its old delete arrives");
    assert.equal(lab.state().endpointSliceObserved, false, "old slices are not current route evidence");
    assert.equal(lab.state().endpointCount, 0, "old slices do not contribute to current endpoint counts");

    const pendingRequest = lab.request();
    await new Promise(resolve => setTimeout(resolve, 0));
    assert.equal(fetchCalls, 0, "requests do not reach the old route while the new Service awaits a slice");

    callbacks.get("services")("delete", service);
    assert.equal(lab.state().ready, false, "a delayed old-UID delete leaves the new Service awaiting a slice");
    assert.deepEqual(lab.resourceSnapshot("services").map(current => current.metadata.uid), ["service-uid-2"]);

    callbacks.get("endpointslices")("update", endpointSliceA);
    assert.equal(lab.state().ready, false, "an identical delayed old-owner event is not current evidence");
    const staleQueuedSlice = {
      ...endpointSliceA,
      metadata: { ...endpointSliceA.metadata, resourceVersion: "21" },
    };
    callbacks.get("endpointslices")("update", staleQueuedSlice);
    assert.equal(lab.state().ready, false, "a newer revision with the old Service owner cannot reopen routing");
    assert.equal(lab.state().endpointCount, 0);

    const endpointSliceB = {
      ...endpointSliceA,
      metadata: {
        ...endpointSliceA.metadata,
        name: "web-b",
        uid: "slice-uid-b",
        resourceVersion: "22",
        ownerReferences: [{ kind: "Service", name: "web", uid: "service-uid-2" }],
      },
    };
    callbacks.get("endpointslices")("add", endpointSliceB);
    assert.equal(lab.state().ready, true, "a fresh EndpointSlice observation restores route readiness");
    assert.equal(lab.state().endpointCount, 1);
    assert.deepEqual(await pendingRequest, { status: 200, body: "ok", error: null, code: null, servedBy: null });
    assert.equal(fetchCalls, 1, "the request runs after current EndpointSlice evidence arrives");
    assert.equal(lab.state().ready, true, "a delayed delete for the previous Service UID cannot invalidate its replacement route");
    assert.equal(lab.state().selectorApp, "web");
    assert.equal(lab.state().endpointCount, 1);
    assert.deepEqual(lab.resourceSnapshot("services").map(current => current.metadata.uid), ["service-uid-2"], "the Service snapshot keeps only the current same-name identity");
    assert.deepEqual(lab.resourceSnapshot("endpointslices").map(current => current.metadata.uid), ["slice-uid-b"], "only slices owned by the current Service appear in snapshots");

    const nextService = { ...service, metadata: { ...service.metadata, uid: "service-uid-3", resourceVersion: "30" } };
    const endpointSliceC = {
      ...endpointSliceA,
      metadata: {
        ...endpointSliceA.metadata,
        name: "web-c",
        uid: "slice-uid-c",
        resourceVersion: "31",
        ownerReferences: [{ kind: "Service", name: "web", uid: "service-uid-3" }],
      },
    };
    callbacks.get("endpointslices")("add", endpointSliceC);
    assert.equal(lab.state().ready, true, "a slice for a not-yet-observed replacement does not change the current route");
    assert.equal(lab.state().endpointCount, 1);
    callbacks.get("services")("update", nextService);
    assert.equal(lab.state().ready, true, "a cached newer slice owned by the replacement Service is reevaluated on its Service event");
    assert.equal(lab.state().endpointCount, 1);
    assert.deepEqual(lab.resourceSnapshot("endpointslices").map(current => current.metadata.uid), ["slice-uid-c"], "the snapshot refreshes to the replacement Service's cached slice");

    callbacks.get("services")("delete", recreatedService);
    assert.equal(lab.state().ready, true, "a delayed delete for the previous Service still leaves the current route available");
    callbacks.get("services")("delete", nextService);
    assert.equal(lab.state().ready, false, "deleting the current Service invalidates routing");
    callbacks.get("endpointslices")("delete", endpointSliceC);
    assert.equal(lab.state().ready, false, "deleting the current EndpointSlice invalidates routing");
  } finally {
    await lab.close();
  }
});

test("request rechecks route evidence immediately before dispatch", async () => {
  const callbacks = new Map();
  const serviceA = {
    metadata: { namespace: "default", name: "web", uid: "service-uid-a", resourceVersion: "10" },
    spec: { selector: { app: "web" } },
  };
  const serviceB = {
    ...serviceA,
    metadata: { ...serviceA.metadata, uid: "service-uid-b", resourceVersion: "20" },
  };
  const sliceA = {
    metadata: {
      namespace: "default", name: "web-a", uid: "slice-uid-a", resourceVersion: "11",
      labels: { "kubernetes.io/service-name": "web" },
      ownerReferences: [{ kind: "Service", name: "web", uid: "service-uid-a" }],
    },
    endpoints: [{ conditions: { ready: true } }],
  };
  const sliceB = {
    ...sliceA,
    metadata: {
      ...sliceA.metadata, name: "web-b", uid: "slice-uid-b", resourceVersion: "21",
      ownerReferences: [{ kind: "Service", name: "web", uid: "service-uid-b" }],
    },
  };
  let fetchCalls = 0;
  let injected = false;
  let lab;
  const realSetTimeout = globalThis.setTimeout;
  lab = openLab({
    requestTimeout: 2000,
    clusterFactory: () => ({
      servers: [],
      registerImage() {},
      on() {},
      async init() {},
      informer(kind, callback) {
        callbacks.set(kind, callback);
        return { stop() {} };
      },
      async apply() { callbacks.get("services")("add", serviceA); },
      async fetch() {
        fetchCalls++;
        assert.equal(lab.resourceSnapshot("services")[0]?.metadata.uid, "service-uid-b");
        assert.equal(lab.state().ready, true, "dispatch requires current route evidence");
        return { status: 200, body: "ok" };
      },
      async close() {},
    }),
  });
  try {
    await lab.ready;
    globalThis.setTimeout = (callback, delay, ...args) => {
      if (!injected && delay === 100) {
        injected = true;
        return realSetTimeout(() => {
          callbacks.get("endpointslices")("add", sliceA);
          callback();
          queueMicrotask(() => callbacks.get("services")("update", serviceB));
        }, 0, ...args);
      }
      return realSetTimeout(callback, delay, ...args);
    };

    const pendingRequest = lab.request();
    await until(() => injected && lab.resourceSnapshot("services")[0]?.metadata.uid === "service-uid-b");
    assert.equal(fetchCalls, 0, "the request continuation observes the invalidated route before dispatch");
    callbacks.get("endpointslices")("add", sliceB);
    assert.deepEqual(await pendingRequest, { status: 200, body: "ok", error: null, code: null, servedBy: null });
    assert.equal(fetchCalls, 1, "the request dispatches once after replacement route evidence arrives");
  } finally {
    globalThis.setTimeout = realSetTimeout;
    await lab.close();
  }
});

test("request preserves startup errors instead of converting them to network results", async () => {
  const startupError = new Error("engine initialization failed");
  const lab = openLab({
    clusterFactory: options => {
      const cluster = new Cluster(options);
      cluster.init = async () => { throw startupError; };
      return cluster;
    },
  });
  await assert.rejects(lab.request(), error => error === startupError);
  await lab.close();
});

test("request uses one deadline for delayed route convergence and slow engine fetch", { timeout: 30000 }, async () => {
  const requestTimeout = 450;
  const routeDelay = 250;
  const responseDelay = 300;
  const queuedEndpointEvents = [];
  const events = [];
  let holdEndpointEvents = true;
  let delayRequest = false;
  let slowFetchStarted = false;
  let releaseRouteTimer;
  let cluster;
  let cancelledAt;
  const lab = openLab({
    requestTimeout,
    onEvent: event => events.push(event),
    clusterOptions: {
      latencyProvider: {
        clusterNetworkRequestLatency: () => {
          if (delayRequest) {
            slowFetchStarted = true;
            return responseDelay;
          }
          return 0;
        },
        clusterNetworkResponseLatency: () => 0,
        containerTerminationLatency: () => 0,
      },
    },
    clusterFactory: options => {
      cluster = new Cluster(options);
      const cancelContext = cluster.cancelContext.bind(cluster);
      cluster.cancelContext = () => {
        cancelledAt ??= Date.now();
        return cancelContext();
      };
      const informer = cluster.informer.bind(cluster);
      cluster.informer = (resource, callback, informerOptions) => resource === "endpointslices"
        ? informer(resource, (event, value) => {
          if (holdEndpointEvents) queuedEndpointEvents.push(() => callback(event, value));
          else callback(event, value);
        }, informerOptions)
        : informer(resource, callback, informerOptions);
      return cluster;
    },
  });
  try {
    await lab.ready;
    await until(() => queuedEndpointEvents.length > 0);
    delayRequest = true;
    const startedAt = Date.now();
    releaseRouteTimer = setTimeout(() => {
      holdEndpointEvents = false;
      for (const deliver of queuedEndpointEvents.splice(0)) deliver();
    }, routeDelay);
    await assert.rejects(lab.request(), error => error.code === "MARKATA_LAB_TIMEOUT"
      && /Simulated request timed out after 450 ms/.test(error.message));
    clearTimeout(releaseRouteTimer);
    releaseRouteTimer = undefined;
    const elapsed = Date.now() - startedAt;
    const deadlineAt = cancelledAt - startedAt;
    assert.ok(deadlineAt >= requestTimeout - 40, `shared deadline fired early at ${deadlineAt} ms`);
    assert.ok(deadlineAt < requestTimeout + 100, `shared deadline exceeded its bound at ${deadlineAt} ms`);
    assert.ok(elapsed < requestTimeout + 1000, `timeout cleanup was unexpectedly slow at ${elapsed} ms`);
    assert.ok(events.some(event => event.type === "request"), "request must reach the actual engine");
    assert.equal(slowFetchStarted, true, "engine request latency must consume the remaining budget");
    assert.equal(lab.state().closed, true);
  } finally {
    clearTimeout(releaseRouteTimer);
    await lab.close();
  }
});

test("the readiness probe changes real routing without restarting the Pod", { timeout: 90000 }, async () => {
  const lab = openLab({ readinessProbe: true });
  const independent = openLab({ readinessProbe: true });
  try {
    const [initial] = await Promise.all([lab.setProbeFailed(false), independent.setProbeFailed(false)]);
    assert.ok(Object.isFrozen(initial));
    assert.equal(initial.probeResponseStatus, 200);
    assert.equal(initial.endpointCount, 1);
    assert.equal(initial.lastRequest, null);
    assert.equal((await lab.request()).status, 200);
    const [healthyPod] = lab.snapshot();
    assert.ok(healthyPod.uid);
    assert.ok(Object.isFrozen(healthyPod));
    assert.notEqual(independent.snapshot()[0].uid, healthyPod.uid);
    assert.equal(healthyPod.restartCount, 0);
    assert.equal(healthyPod.ready, true);

    await assert.rejects(lab.setProbeFailed("503"), /boolean/);
    await assert.rejects(lab.scale(2), /fixed workload/);
    await assert.rejects(lab.replacePod(), /fixed workload/);
    await assert.rejects(lab.setBroken(true), /fixed workload/);

    const unready = await lab.setProbeFailed(true);
    assert.equal(unready.endpointCount, 0);
    assert.equal(unready.probeResponseStatus, 503);
    assert.deepEqual(lab.snapshot(), [{ ...healthyPod, ready: false }]);
    const failed = await lab.request();
    assert.equal(failed.status, null);
    assert.equal(failed.code, "ECONNREFUSED");
    assert.deepEqual(lab.state().lastRequest, failed);
    assert.ok(Object.isFrozen(lab.state().lastRequest));
    assert.equal(independent.state().probeResponseStatus, 200);
    assert.equal((await independent.request()).status, 200);

    const recovered = await lab.setProbeFailed(false);
    assert.equal(recovered.endpointCount, 1);
    assert.equal(recovered.probeResponseStatus, 200);
    assert.deepEqual(lab.snapshot(), [healthyPod]);
    assert.equal((await lab.request()).status, 200);
    assert.equal(lab.state().lastRequest.status, 200);
    await lab.setProbeFailed(true);
  } finally {
    await Promise.all([lab.close(), independent.close()]);
  }

  assert.equal(lab.state().closed, true);
  await assert.rejects(lab.setProbeFailed(false), /closed/);
  await assert.rejects(lab.request(), /closed/);

  const reset = openLab({ readinessProbe: true });
  try {
    await reset.ready;
    await until(() => reset.state().endpointCount === 1 && reset.snapshot()[0]?.ready);
    assert.equal(reset.snapshot()[0].restartCount, 0);
    assert.equal(reset.state().probeResponseStatus, 200);
    assert.equal(reset.state().lastRequest, null);
    assert.equal((await reset.request()).status, 200);
  } finally {
    await reset.close();
  }
});

test("readinessReplicas is limited to one or two readiness-probe Pods", () => {
  for (const options of [
    { readinessReplicas: 2 }, { readinessProbe: true, readinessReplicas: 3 }, { readinessProbe: true, readinessReplicas: 0 },
    { readinessProbe: true, readinessReplicas: "2" }, { readinessProbe: true, replicas: 2 },
  ]) {
    let constructions = 0;
    assert.throws(() => openLab({ ...options, clusterFactory: () => { constructions++; throw new Error("constructed"); } }), TypeError);
    assert.equal(constructions, 0);
  }
  assert.equal(fixture({ readinessProbe: true })[0].spec.replicas, 1, "existing readiness callers keep one Pod");
  const pair = fixture({ readinessProbe: true, readinessReplicas: 2 });
  assert.equal(pair[0].spec.replicas, 2);
  const pairProbe = pair[0].spec.template.spec.containers[0].readinessProbe;
  assert.equal(pairProbe.initialDelaySeconds, 3, "the two-Pod fixture delays its first probe");
  const { initialDelaySeconds, ...probeWithoutDelay } = pairProbe;
  assert.deepEqual(probeWithoutDelay, fixture({ readinessProbe: true })[0].spec.template.spec.containers[0].readinessProbe);
  assert.equal(pair[0].spec.selector.matchLabels.app, "web");
  assert.deepEqual(pair[1], fixture({ readinessProbe: true })[1]);
});

test("a per-Pod readiness failure shifts traffic to the other Ready Pod", { timeout: 90000 }, async () => {
  const lab = openLab({ readinessProbe: true, readinessReplicas: 2 });
  const results = [];
  const unsubscribe = lab.subscribeProbeResults(result => results.push(result));
  try {
    await lab.ready;
    const nodes = lab.nodeNames();
    assert.ok(Object.isFrozen(nodes));
    assert.deepEqual(nodes, ["node-1", "node-2", "node-3"]);
    await until(() => lab.snapshot().filter(pod => pod.ready).length === 2 && lab.state().endpointCount === 2);
    const before = lab.snapshot();
    assert.ok(before.every(pod => nodes.includes(pod.node)), "Pods run on reported nodes");
    assert.deepEqual(lab.state().failingProbePods, []);
    const [healthy, victim] = before;

    await assert.rejects(lab.setProbeFailed(true, "web-not-observed"), /not part of the currently observed/);
    await assert.rejects(lab.setProbeFailed(true, 5), TypeError);
    const failed = await lab.setProbeFailed(true, victim.name);
    assert.equal(failed.endpointCount, 1);
    assert.equal(failed.probeResponseStatus, 503);
    assert.deepEqual(failed.failingProbePods, [victim.name]);
    assert.ok(Object.isFrozen(failed.failingProbePods));
    const during = lab.snapshot();
    assert.equal(during.find(pod => pod.uid === healthy.uid).ready, true);
    assert.equal(during.find(pod => pod.uid === victim.uid).ready, false);
    for (let i = 0; i < 4; i++) {
      const response = await lab.request();
      assert.equal(response.status, 200);
      assert.deepEqual(response.servedBy, { uid: healthy.uid, name: healthy.name }, "only the Ready Pod answers");
    }
    assert.ok(results.some(result => result.pod.uid === victim.uid && result.status === 503), "the failing probe result is observed");
    assert.ok(results.some(result => result.pod.uid === healthy.uid && result.status === 200));
    assert.ok(results.every(result => Object.isFrozen(result) && before.some(pod => pod.uid === result.pod.uid && pod.name === result.pod.name)));

    const recovered = await lab.setProbeFailed(false, victim.name);
    assert.equal(recovered.endpointCount, 2);
    assert.equal(recovered.probeResponseStatus, 200);
    assert.deepEqual(lab.snapshot(), before, "same Pods, UIDs, and restart counts after recovery");
    const served = new Set();
    for (let i = 0; i < 4; i++) served.add((await lab.request()).servedBy?.uid);
    assert.deepEqual([...served].sort(), before.map(pod => pod.uid).sort(), "both Pods answer again");

    unsubscribe();
    const count = results.length;
    await new Promise(resolve => setTimeout(resolve, 1300));
    assert.equal(results.length, count, "unsubscribed listeners receive no probe results");
    const all = await lab.setProbeFailed(true);
    assert.equal(all.endpointCount, 0, "omitting the Pod name keeps the all-Pods behavior");
    assert.deepEqual(all.failingProbePods, []);
  } finally {
    await lab.close();
  }
  let lateResults = 0;
  lab.subscribeProbeResults(() => { lateResults++; })();
  await new Promise(resolve => setTimeout(resolve, 200));
  assert.equal(lateResults, 0, "a closed lab delivers no probe results");
});

test("probe results are not offered for non-readiness fixtures", async () => {
  const lab = openLab();
  try {
    const unsubscribe = lab.subscribeProbeResults(() => assert.fail("no probe results"));
    assert.equal(typeof unsubscribe, "function");
    await lab.ready;
    assert.equal("failingProbePods" in lab.state(), false);
  } finally {
    await lab.close();
  }
});
