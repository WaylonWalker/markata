import test from "node:test";
import assert from "node:assert/strict";
import { Cluster } from "@ngrok/webernetes";
import { withBusyState } from "./busy.mjs";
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
      assert.throws(() => lab.resourceSnapshot("nodes"), /Unsupported Kubernetes lab resource kind/);
    }
    assert.equal(healthy.resourceSnapshot("services")[0].spec.selector.app, "web");
    assert.equal(broken.resourceSnapshot("services")[0].spec.selector.app, "missing");
    assert.ok(changes.healthy.some(change => change.kind === "pods" && change.type === "add"));
    assert.ok(changes.healthy.some(change => change.kind === "deployments" && change.type === "add"));

    const healthyResult = await healthy.request();
    assert.equal(healthyResult.status, 200);
    assert.equal(healthyResult.servedBy?.uid, healthy.snapshot().find(pod => pod.uid === healthyResult.servedBy.uid)?.uid);
    const failed = await broken.request();
    assert.equal(failed.status, null);
    assert.equal(failed.code, "ECONNREFUSED");
    assert.equal(failed.servedBy, null);
    await assert.rejects(healthy.request("https://example.com/"), /External and caller-supplied network targets are disabled/);

    const before = healthy.snapshot();
    assert.ok(Object.isFrozen(before[0]));
    assert.throws(() => { before[0].name = "tampered"; }, TypeError);
    assert.notEqual(healthy.snapshot()[0].name, "tampered");

    const replacedUID = await healthy.replacePod();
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
    assert.equal(result.servedBy, null);
  } finally {
    await lab.close();
  }
});

for (const replicas of [1, 3]) {
  test(`${replicas} replica traffic identity matches snapshot for six sequential requests`, { timeout: 60000 }, async () => {
    const lab = await openLab({ replicas });
    try {
      await lab.ready;
      await lab.waitForConvergence();
      await until(() => lab.snapshot().filter(pod => pod.ready).length === replicas);
      for (let index = 0; index < 6; index++) {
        const result = await lab.request();
        assert.equal(result.status, 200);
        assert.ok(result.servedBy, `request ${index + 1} must include verified Pod identity`);
        assert.ok(lab.snapshot().some(pod => pod.uid === result.servedBy.uid && pod.name === result.servedBy.name));
      }
    } finally { await lab.close(); }
  });
}

test("a second request is rejected while the first fetch owns the identity correlation lock", { timeout: 30000 }, async () => {
  let releaseFetch;
  let fetchStarted;
  const started = new Promise(resolve => { fetchStarted = resolve; });
  const gate = new Promise(resolve => { releaseFetch = resolve; });
  let cluster;
  const lab = openLab({ clusterFactory: options => {
    cluster = new Cluster(options);
    const fetch = cluster.fetch.bind(cluster);
    cluster.fetch = async (...args) => {
      fetchStarted();
      await gate;
      return fetch(...args);
    };
    return cluster;
  } });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    await until(() => lab.snapshot().filter(pod => pod.ready).length === 2);
    const firstRequest = lab.request();
    await started;
    await assert.rejects(lab.request(), /A simulated request is already in flight/);
    releaseFetch();
    const result = await firstRequest;
    assert.equal(result.status, 200);
    assert.ok(result.servedBy);
    assert.ok(lab.snapshot().some(pod => pod.uid === result.servedBy.uid && pod.name === result.servedBy.name));
  } finally {
    releaseFetch();
    await lab.close();
  }
});

test("unrelated probe responses cannot claim identity and competing same-target requests make it unknown", { timeout: 30000 }, async () => {
  let releaseFetch;
  let fetchStarted;
  const started = new Promise(resolve => { fetchStarted = resolve; });
  const gate = new Promise(resolve => { releaseFetch = resolve; });
  let cluster;
  const lab = openLab({ clusterFactory: options => {
    cluster = new Cluster(options);
    const fetch = cluster.fetch.bind(cluster);
    cluster.fetch = async (...args) => { fetchStarted(); await gate; return fetch(...args); };
    return cluster;
  } });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    await until(() => lab.snapshot().filter(pod => pod.ready).length === 2);
    const request = lab.request();
    await started;
    cluster.emit("response", { request: { url: new URL("http://10.0.0.2:8080/readyz"), header: {} },
      chain: [{ type: "pod", resource: lab.resourceSnapshot("pods")[0] }] });
    releaseFetch();
    const result = await request;
    assert.ok(result.servedBy);
  } finally { releaseFetch(); await lab.close(); }

  let releaseSecondFetch;
  let fetchStartedAgain;
  const secondStarted = new Promise(resolve => { fetchStartedAgain = resolve; });
  const secondGate = new Promise(resolve => { releaseSecondFetch = resolve; });
  const ambiguousLab = openLab({ clusterFactory: options => {
    cluster = new Cluster(options);
    const fetch = cluster.fetch.bind(cluster);
    cluster.fetch = async (...args) => { fetchStartedAgain(); await secondGate; return fetch(...args); };
    return cluster;
  } });
  try {
    await ambiguousLab.ready;
    await ambiguousLab.waitForConvergence();
    await until(() => ambiguousLab.snapshot().filter(pod => pod.ready).length === 2);
    const request = ambiguousLab.request();
    await secondStarted;
    cluster.emit("request", { request: { url: new URL("http://192.168.1.1:31003/"),
      header: { "X-Webernetes-Request-Id": ["unrelated-request"] } }, chain: [] });
    releaseSecondFetch();
    assert.equal((await request).servedBy, null);
  } finally { releaseSecondFetch(); await ambiguousLab.close(); }
});

test("real readiness probe traffic cannot be attributed to a pending user fetch", { timeout: 60000 }, async () => {
  let releaseFetch;
  let fetchStarted;
  const started = new Promise(resolve => { fetchStarted = resolve; });
  const gate = new Promise(resolve => { releaseFetch = resolve; });
  const events = [];
  let cluster;
  const lab = openLab({ readinessProbe: true, onEvent: event => events.push(event), clusterFactory: options => {
    cluster = new Cluster(options);
    cluster.on("request", event => events.push({ raw: "request", event }));
    cluster.on("response", event => events.push({ raw: "response", event }));
    const fetch = cluster.fetch.bind(cluster);
    cluster.fetch = async (...args) => { fetchStarted(); await gate; return fetch(...args); };
    return cluster;
  } });
  try {
    await lab.ready;
    await lab.waitForConvergence();
    const request = lab.request();
    await started;
    const before = events.length;
    await lab.setProbeFailed(false);
    await until(() => events.slice(before).some(entry => entry.raw === "response"
      && entry.event.request.url.pathname === "/readyz"));
    const probe = events.slice(before).find(entry => entry.raw === "response" && entry.event.request.url.pathname === "/readyz").event;
    releaseFetch();
    const result = await request;
    await until(() => events.some(entry => entry.raw === "response"
      && entry.event.request.url.href === "http://192.168.1.1:31003/"));
    const userResponse = events.find(entry => entry.raw === "response"
      && entry.event.request.url.href === "http://192.168.1.1:31003/").event;
    const idOf = event => event.request.header["X-Webernetes-Request-Id"]?.[0];
    assert.notEqual(probe.request.url.href, userResponse.request.url.href);
    assert.notEqual(idOf(probe), idOf(userResponse));
    const userPod = userResponse.chain.find(hop => hop.type === "pod")?.resource;
    if (!userPod) assert.equal(result.servedBy, null);
    else {
      assert.deepEqual(result.servedBy, { uid: userPod.metadata.uid, name: userPod.metadata.name });
      assert.ok(lab.snapshot().some(pod => pod.uid === userPod.metadata.uid && pod.name === userPod.metadata.name));
    }
  } finally { releaseFetch(); await lab.close(); }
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

test("routing initializes when the Service informer reports after EndpointSlice", async () => {
  const callbacks = new Map();
  const deliveredKinds = [];
  const endpointSlice = {
    metadata: {
      namespace: "default",
      name: "web-1",
      uid: "slice-uid-1",
      resourceVersion: "11",
      labels: { "kubernetes.io/service-name": "web" },
    },
    endpoints: [{ conditions: { ready: true } }],
  };
  const service = {
    metadata: { namespace: "default", name: "web", resourceVersion: "10" },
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
        // Deliberately deliver the EndpointSlice before the Service. These are
        // adapter callbacks, so the event order is deterministic and independent
        // of controller timing inside the real engine.
        deliveredKinds.push("endpointslices");
        callbacks.get("endpointslices")("add", endpointSlice);
        deliveredKinds.push("services");
        callbacks.get("services")("add", service);
      },
      async close() {},
    }),
  });
  try {
    await lab.ready;
    assert.ok(deliveredKinds.indexOf("endpointslices") < deliveredKinds.indexOf("services"),
      "the adapter received EndpointSlice state before the Service state");
    assert.equal(lab.state().ready, true, "the later Service event recomputes the already-observed route");
    assert.equal((await lab.waitForConvergence(100)).ready, true);
    callbacks.get("services")("delete", service);
    assert.equal(lab.state().ready, false, "deleting the Service invalidates route initialization");
    assert.equal(lab.state().endpointSliceObserved, false,
      "a slice from the deleted Service lifecycle no longer counts as current route evidence");
    const recreatedService = {
      ...service,
      metadata: { ...service.metadata, resourceVersion: "20" },
    };
    callbacks.get("services")("add", recreatedService);
    assert.equal(lab.state().ready, false,
      "re-adding a Service cannot reuse its previous EndpointSlice observation");
    callbacks.get("endpointslices")("update", endpointSlice);
    assert.equal(lab.state().ready, false,
      "a delayed update with the previous EndpointSlice version is not fresh route evidence");
    const staleQueuedEndpointSlice = {
      ...endpointSlice,
      metadata: { ...endpointSlice.metadata, resourceVersion: "19" },
    };
    callbacks.get("endpointslices")("update", staleQueuedEndpointSlice);
    assert.equal(lab.state().ready, false,
      "a changed slice version from before Service recreation is still stale evidence");
    const freshEndpointSlice = {
      ...endpointSlice,
      metadata: { ...endpointSlice.metadata, resourceVersion: "21" },
    };
    callbacks.get("endpointslices")("update", freshEndpointSlice);
    assert.equal(lab.state().ready, true,
      "a new EndpointSlice observation restores routing after the Service returns");
    callbacks.get("services")("delete", recreatedService);
    const laterEndpointSlice = {
      ...freshEndpointSlice,
      metadata: { ...freshEndpointSlice.metadata, resourceVersion: "23" },
    };
    callbacks.get("endpointslices")("update", laterEndpointSlice);
    assert.equal(lab.state().ready, false,
      "a fresh slice event does not initialize routing while the Service is absent");
    const nextService = {
      ...service,
      metadata: { ...service.metadata, resourceVersion: "22" },
    };
    callbacks.get("services")("add", nextService);
    assert.equal(lab.state().ready, true,
      "a fresh Service event can complete initialization after the new slice arrives");
    callbacks.get("endpointslices")("delete", endpointSlice);
    assert.equal(lab.state().ready, false, "deleting the EndpointSlice invalidates route initialization");
  } finally {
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
