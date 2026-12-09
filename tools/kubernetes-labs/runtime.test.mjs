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
  const healthy = await openLab({ onError: error => errors.push(error), onChange: () => updates.healthy++ });
  const broken = await openLab({ broken: true, onError: error => errors.push(error), onChange: () => updates.broken++ });
  try {
    await Promise.all([healthy.ready, broken.ready]);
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
    await until(() => broken.state().endpointCount === 2);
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
