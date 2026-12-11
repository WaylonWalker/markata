import { BaseImage, Cluster } from "@ngrok/webernetes";

const convergenceTimeoutMs = 15000;
const startupTimeoutMs = 30000;
const requestTimeoutMs = 15000;
const cleanupTimeoutMs = 5000;
let nextReadinessSeed = 42;
const resourceKinds = Object.freeze(["pods", "deployments", "replicasets", "services", "endpointslices"]);

function cloneAndFreeze(value) {
  if (Array.isArray(value)) return Object.freeze(value.map(cloneAndFreeze));
  if (value && typeof value === "object") {
    const copy = {};
    for (const [key, item] of Object.entries(value)) copy[key] = cloneAndFreeze(item);
    return Object.freeze(copy);
  }
  return value;
}

function resourceKey(value) {
  return value.metadata?.uid ?? `${value.metadata?.namespace ?? "default"}/${value.metadata?.name ?? ""}`;
}

function isFixedResource(kind, value) {
  if (value.metadata?.namespace && value.metadata.namespace !== "default") return false;
  switch (kind) {
    case "pods": return value.metadata?.labels?.app === "web";
    case "deployments":
    case "replicasets":
      return value.metadata?.labels?.app === "web"
        || value.spec?.selector?.matchLabels?.app === "web"
        || value.spec?.template?.metadata?.labels?.app === "web";
    case "services": return value.metadata?.name === "web";
    case "endpointslices": return value.metadata?.labels?.["kubernetes.io/service-name"] === "web";
    default: return false;
  }
}

class HttpImage extends BaseImage {
  static imageName = "markata/http";
  static imageVersion = "1.0";
  defaultCommand = ["server"];

  async exec(ctx, argv) {
    if (argv[0] !== "server") return super.exec(ctx, argv);
    ctx.listenHttp(8080, async (_ctx, request) => ({
      status: this.status(request),
      body: "hello from Markata's simulated HTTP server\n",
    }));
    return ctx.waitUntilKilled();
  }

  status() { return 200; }
}

export function fixture({ broken = false, replicas = 2, readinessProbe = false } = {}) {
  const container = { name: "web", image: "markata/http:1.0" };
  if (readinessProbe) {
    container.readinessProbe = {
      httpGet: { path: "/readyz", port: 8080 }, periodSeconds: 1, failureThreshold: 1,
    };
  }
  return [
    {
      apiVersion: "apps/v1", kind: "Deployment", metadata: { name: "web" },
      spec: {
        replicas: readinessProbe ? 1 : replicas, selector: { matchLabels: { app: "web" } },
        template: { metadata: { labels: { app: "web" } },
          spec: { containers: [container] } },
      },
    },
    {
      apiVersion: "v1", kind: "Service", metadata: { name: "web" },
      spec: { type: "NodePort", selector: { app: broken && !readinessProbe ? "missing" : "web" },
        ports: [{ port: 80, targetPort: 8080, nodePort: 31003 }] },
    },
  ];
}

function networkCode(error) {
  for (let current = error; current; current = current.cause) {
    if (current.code) return current.code;
  }
  return null;
}

function timeoutError(operation, timeoutMs) {
  const error = new Error(`${operation} timed out after ${timeoutMs} ms`);
  error.code = "MARKATA_LAB_TIMEOUT";
  return error;
}

function withTimeout(promise, timeoutMs, operation, reportedTimeoutMs = timeoutMs) {
  let timer;
  return Promise.race([
    Promise.resolve(promise),
    new Promise((_, reject) => {
      timer = setTimeout(() => reject(timeoutError(operation, reportedTimeoutMs)), timeoutMs);
    }),
  ]).finally(() => clearTimeout(timer));
}

function withDeadline(promiseFactory, deadline, operation, timeoutMs) {
  const remaining = deadline - Date.now();
  if (remaining <= 0) return Promise.reject(timeoutError(operation, timeoutMs));
  return withTimeout(promiseFactory(), remaining, operation, timeoutMs);
}

function throwWithCleanup(primaryError, cleanupError, message) {
  throw new AggregateError([primaryError, cleanupError], message, { cause: primaryError });
}

// The adapter accepts only the fixed fixture definitions (#2279), so an
// unknown or conflicting option is an error rather than silently ignored.
function validateDefinition({ broken, replicas, readinessProbe, seed }, unsupported) {
  const [option] = Object.keys(unsupported);
  if (option !== undefined) throw new TypeError(`Unsupported Kubernetes lab option: ${option}`);
  if (typeof readinessProbe !== "boolean") throw new TypeError("readinessProbe must be a boolean");
  if (typeof broken !== "boolean") throw new TypeError("broken must be a boolean");
  if (seed !== undefined && !Number.isSafeInteger(seed)) throw new TypeError("seed must be a safe integer");
  if (readinessProbe) {
    if (broken) throw new TypeError("The readiness-probe fixture does not support broken");
    if (replicas !== undefined) throw new TypeError("The readiness-probe fixture does not support replicas");
  } else if (replicas !== undefined && (!Number.isInteger(replicas) || replicas < 0 || replicas > 5)) {
    throw new RangeError("Expected 0–5 fixture replicas");
  }
}

export function openLab({
  broken = false,
  replicas,
  readinessProbe = false,
  seed,
  onChange = () => {},
  onEvent = () => {},
  onError = () => {},
  onCloseStart = () => {},
  clusterOptions = {},
  clusterFactory = options => new Cluster(options),
  convergenceTimeout = convergenceTimeoutMs,
  startupTimeout = startupTimeoutMs,
  requestTimeout = requestTimeoutMs,
  cleanupTimeout = cleanupTimeoutMs,
  ...unsupported
} = {}) {
  validateDefinition({ broken, replicas, readinessProbe, seed }, unsupported);
  if (!readinessProbe) replicas ??= 2;
  seed ??= readinessProbe ? nextReadinessSeed++ : 42;
  const cluster = clusterFactory({ seed, ...clusterOptions });
  const resources = Object.fromEntries(resourceKinds.map(kind => [kind, new Map()]));
  const subscribers = new Set();
  const pendingWaits = new Set();
  const endpointSlices = resources.endpointslices;
  let service;
  let isBroken = broken;
  let probeFailed = false;
  let probeChanging = false;
  let lastRequest = null;
  const informers = [];
  let closed = false;
  let closeTask;
  let startupTask;

  function snapshot() {
    return [...resources.pods.values()].map(pod => Object.freeze({
      uid: pod.metadata?.uid ?? resourceKey(pod),
      name: pod.metadata?.name,
      node: pod.spec?.nodeName ?? null,
      phase: pod.status?.phase ?? "Unknown",
      restartCount: pod.status?.containerStatuses?.find(container => container.name === "web")?.restartCount ?? null,
      ready: pod.status?.conditions?.some(c => c.type === "Ready" && c.status === "True") ?? false,
    }))
      .sort((a, b) => a.name.localeCompare(b.name));
  }
  function notify() {
    if (!closed) {
      const podSnapshot = snapshot();
      onChange(podSnapshot);
    }
  }
  function observe(kind, event, value) {
    if (closed || !value || !isFixedResource(kind, value)) return;
    const key = resourceKey(value);
    const operation = event === "delete" ? "delete" : event;
    if (!["add", "update", "delete"].includes(operation)) return;
    const map = resources[kind];
    if (operation === "delete") map.delete(key);
    else map.set(key, value);
    if (kind === "services") service = operation === "delete" ? undefined : value;
    const change = Object.freeze({ type: operation, kind, resource: cloneAndFreeze(value) });
    for (const listener of subscribers) {
      try { listener(change); }
      catch (error) { onError(error); }
    }
    notify();
    for (const wait of [...pendingWaits]) wait.check();
  }
  // Routing is derived from observed state, so the Service and EndpointSlice
  // informers may deliver their initial adds in either order.
  function routingInitialized() {
    return !closed && Boolean(service) && endpointSlices.size > 0;
  }
  function endpointCount() {
    return [...endpointSlices.values()].flatMap(slice => slice.endpoints ?? [])
      .filter(endpoint => endpoint.conditions?.ready !== false).length;
  }
  function state() {
    return Object.freeze({
      closed,
      serviceReady: Boolean(service),
      selectorApp: service?.spec?.selector?.app ?? null,
      endpointCount: endpointCount(),
      endpointSliceObserved: endpointSlices.size > 0,
      routingInitialized: routingInitialized(),
      // A known Service plus an EndpointSlice informer event is enough
      // to enable a request. Zero matching endpoints is a meaningful result.
      ready: routingInitialized(),
      nodeCount: cluster.servers.length,
      ...(readinessProbe && {
        probeResponseStatus: probeFailed ? 503 : 200,
        lastRequest,
      }),
    });
  }
  function captureRequest(result) {
    if (readinessProbe) lastRequest = Object.freeze({ ...result });
    return result;
  }
  function ensureOpen() {
    if (closed) throw new Error("Cluster is closed");
  }
  // Each wait owns one timer and one entry in pendingWaits. Informer events
  // re-check it, and close rejects it, so waits neither poll nor register
  // reactions on a promise that lives as long as the lab.
  function boundedWait(deadline, onTimeout, start) {
    return new Promise((resolve, reject) => {
      if (closed) { reject(new Error("Cluster is closed")); return; }
      const remaining = deadline - Date.now();
      if (remaining <= 0) { reject(onTimeout()); return; }
      let settled = false;
      const finish = (settle, value) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        pendingWaits.delete(wait);
        settle(value);
      };
      const wait = { check() {}, close: () => finish(reject, new Error("Cluster is closed")) };
      const timer = setTimeout(() => finish(reject, onTimeout()), remaining);
      pendingWaits.add(wait);
      wait.check = start(value => finish(resolve, value), error => finish(reject, error)) ?? wait.check;
    });
  }
  function waitForObserved(predicate, deadline, onTimeout) {
    // State already observed satisfies the wait even at its deadline.
    if (!closed && predicate()) return Promise.resolve();
    return boundedWait(deadline, onTimeout, resolve => {
      const check = () => { if (predicate()) resolve(); };
      check();
      return check;
    });
  }
  // Webernetes 0.6.1 API calls take no AbortSignal. The wait stops at the
  // deadline or close; callers close the lab on timeout to cancel the call.
  function raceBounded(promiseFactory, deadline, onTimeout) {
    return boundedWait(deadline, onTimeout, (resolve, reject) => {
      Promise.resolve().then(promiseFactory).then(resolve, reject);
    });
  }
  async function waitForRoutingUntil(deadline, onTimeout) {
    await waitForObserved(() => state().ready, deadline, onTimeout);
    return state();
  }
  async function waitForConvergence(timeoutMs = convergenceTimeout) {
    return waitForRoutingUntil(Date.now() + timeoutMs,
      () => new Error("Timed out waiting for the Service and EndpointSlice informers"));
  }
  function updateEndpointSlice(event, value) {
    observe("endpointslices", event, value);
  }
  function waitForReadyPods(count, timeoutMs = convergenceTimeout) {
    return waitForObserved(() => snapshot().filter(pod => pod.ready).length === count,
      Date.now() + timeoutMs, () => new Error(`Timed out waiting for ${count} ready Pods`));
  }
  function waitForEndpointCount(count, timeoutMs = convergenceTimeout) {
    return waitForObserved(() => endpointCount() >= count,
      Date.now() + timeoutMs, () => new Error(`Timed out waiting for ${count} ready Service endpoints`));
  }
  function observedPodUIDs() {
    return new Set([...resources.pods.values()].map(pod => pod.metadata?.uid ?? resourceKey(pod)));
  }
  async function deleteObservedPod(name, deadline) {
    ensureOpen();
    if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
    await ready;
    ensureOpen();
    if (typeof name !== "string" || !name) throw new TypeError("Expected an observed fixed-workload Pod name");
    const victim = [...resources.pods.values()].find(pod => pod.metadata?.name === name);
    if (!victim) throw new Error("Pod is not part of the currently observed fixed workload");
    const uid = victim.metadata?.uid ?? resourceKey(victim);
    deadline ??= Date.now() + convergenceTimeout;
    const onTimeout = () => timeoutError(`Observed deletion of Pod ${name}`, convergenceTimeout);
    await raceBounded(
      () => cluster.api.corev1.deleteNamespacedPod({ namespace: "default", name }), deadline, onTimeout,
    );
    await waitForObserved(() => !observedPodUIDs().has(uid), deadline, onTimeout);
    return uid;
  }
  function close() {
    const startingClose = !closed;
    if (startingClose) {
      closed = true;
      subscribers.clear();
      for (const wait of [...pendingWaits]) wait.close();
      // In 0.6.1 Cluster.close() cancels its context, then closes servers and
      // clears the clock. It does not await init(), so public teardown must wait
      // for init to settle; otherwise a delayed server.boot() can add clock work
      // after close has cleared the clock. Keep the cleanup task separately from
      // each caller's timeout so a later close can await cleanup that continues
      // after an earlier bounded call times out.
      const cancelContext = cluster.cancelContext;
      if (typeof cancelContext === "function") cancelContext.call(cluster);
    }
    if (!closeTask) {
      const settleStartup = startupTask
        ? startupTask.then(() => undefined, () => undefined)
        : Promise.resolve();
      const cleanupTask = (async () => {
        await settleStartup;
        const stops = [
          Promise.resolve().then(() => cluster.close()),
          ...informers.map(informer => Promise.resolve().then(() => informer.stop())),
        ];
        const results = await Promise.allSettled(stops);
        const errors = results.filter(result => result.status === "rejected").map(result => result.reason);
        if (errors.length === 1) throw errors[0];
        if (errors.length > 1) throw new AggregateError(errors, "Cluster teardown failed");
      })();
      const trackedCleanup = cleanupTask.catch(error => {
        if (closeTask === trackedCleanup) closeTask = undefined;
        throw error;
      });
      closeTask = trackedCleanup;
    }
    const closing = withTimeout(closeTask, cleanupTimeout, "Cluster teardown");
    if (startingClose) {
      try { onCloseStart(); }
      catch (error) { console.error("Kubernetes lab close notification failed", error); }
    }
    return closing;
  }
  async function closeAfterTimeout(error, operation) {
    try { await close(); }
    catch (cleanupError) {
      throwWithCleanup(error, cleanupError, `${operation} timeout and cluster teardown failed`);
    }
    throw error;
  }
  // Webernetes 0.6.1 Pod deletes take no AbortSignal and ignore context
  // cancellation, so a timed-out Pod operation closes the lab: cancelling the
  // cluster context and stopping its nodes is the only way to stop the delete.
  async function closingOnTimeout(operation, run) {
    try { return await run(); }
    catch (error) {
      if (error?.code === "MARKATA_LAB_TIMEOUT" && !closed) await closeAfterTimeout(error, operation);
      throw error;
    }
  }
  function guardInitContinuations() {
    for (const server of cluster.servers) {
      const kubelet = server.kubelet;
      let bootstrapping = false;
      // In 0.6.1 Kubelet.run() starts its runtime/status loops immediately after
      // updateRuntimeUp() returns. Stop a canceled init at that await boundary,
      // before those loops can register timers on a closing cluster clock.
      const updateRuntimeUp = kubelet.updateRuntimeUp.bind(kubelet);
      kubelet.updateRuntimeUp = async (...args) => {
        if (bootstrapping) ensureOpen();
        const result = await updateRuntimeUp(...args);
        if (bootstrapping) ensureOpen();
        return result;
      };
      const startPleg = kubelet.pleg.start.bind(kubelet.pleg);
      kubelet.pleg.start = async (...args) => {
        if (bootstrapping) ensureOpen();
        const result = await startPleg(...args);
        if (bootstrapping) ensureOpen();
        return result;
      };
      const runKubelet = kubelet.run.bind(kubelet);
      kubelet.run = async (...args) => {
        ensureOpen();
        bootstrapping = true;
        try {
          const result = await runKubelet(...args);
          ensureOpen();
          return result;
        } finally {
          bootstrapping = false;
        }
      };
      const startGarbageCollection = kubelet.startGarbageCollection.bind(kubelet);
      kubelet.startGarbageCollection = (...args) => {
        ensureOpen();
        return startGarbageCollection(...args);
      };
      const boot = server.boot.bind(server);
      server.boot = async (...args) => {
        ensureOpen();
        await boot(...args);
        ensureOpen();
      };
    }
    const createControlPlanePod = cluster.createControlPlanePod;
    if (typeof createControlPlanePod === "function") {
      cluster.createControlPlanePod = async (...args) => {
        ensureOpen();
        return createControlPlanePod.apply(cluster, args);
      };
    }
  }
  async function start() {
    if (readinessProbe) {
      cluster.registerImage(class extends HttpImage {
        status(request) {
          return request.url.pathname === "/readyz" && probeFailed ? 503 : 200;
        }
      });
    } else {
      cluster.registerImage(HttpImage);
    }
    cluster.on("request", event => {
      if (!closed) onEvent(Object.freeze({ type: "request", code: networkCode(event.error), latencyMs: event.latencyMs }));
    });
    cluster.on("response", event => {
      if (!closed) onEvent(Object.freeze({ type: "response", status: event.response?.status ?? null,
        code: networkCode(event.error), latencyMs: event.latencyMs }));
    });
    await cluster.init();
    ensureOpen();
    for (const kind of resourceKinds) {
      const informer = cluster.informer(kind, (event, value) => {
        if (kind === "endpointslices") updateEndpointSlice(event, value);
        else observe(kind, event, value);
      }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
      informers.push(informer);
    }
    ensureOpen();
    await cluster.apply(fixture({ broken, replicas, readinessProbe }));
    ensureOpen();
  }

  guardInitContinuations();
  startupTask = start();
  const ready = withTimeout(startupTask, startupTimeout, "Cluster startup")
    .catch(async primaryError => {
      try { await close(); }
      catch (cleanupError) { throwWithCleanup(primaryError, cleanupError, "Cluster startup and teardown failed"); }
      throw primaryError;
    });

  return {
    ready,
    snapshot,
    resourceSnapshot(kind) {
      if (!resourceKinds.includes(kind)) {
        throw new TypeError(`Unsupported Kubernetes lab resource kind: ${String(kind)}`);
      }
      return Object.freeze([...resources[kind].values()]
        .map(cloneAndFreeze)
        .sort((a, b) => (a.metadata?.name ?? "").localeCompare(b.metadata?.name ?? "")));
    },
    subscribeResourceChanges(listener) {
      if (typeof listener !== "function") throw new TypeError("Expected a resource change listener");
      if (closed) return () => {};
      subscribers.add(listener);
      return () => subscribers.delete(listener);
    },
    state,
    close,
    cleanupCompletion: () => closeTask,
    waitForConvergence,
    async setProbeFailed(failed) {
      ensureOpen();
      if (!readinessProbe || typeof failed !== "boolean") {
        throw new Error("Expected a boolean probe state in the readiness fixture");
      }
      if (probeChanging) throw new Error("A readiness probe transition is in progress");
      probeChanging = true;
      try {
        await ready;
        ensureOpen();
        probeFailed = failed;
        const expectedReady = !failed;
        await waitForObserved(() => {
          const [pod] = snapshot();
          return pod?.phase === "Running" && pod.ready === expectedReady
            && [...endpointSlices.values()].some(slice => slice.endpoints?.some(endpoint =>
              endpoint.targetRef?.uid === pod.uid && endpoint.conditions?.ready === expectedReady));
        }, Date.now() + convergenceTimeout, () => timeoutError("Readiness probe transition", convergenceTimeout));
        return state();
      } finally {
        probeChanging = false;
      }
    },
    async scale(replicas) {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      if (!Number.isInteger(replicas) || replicas < 1 || replicas > 5) throw new RangeError("Expected 1–5 replicas");
      await cluster.apply([fixture({ broken: isBroken, replicas })[0]]);
      await waitForReadyPods(replicas);
    },
    deletePod: name => closingOnTimeout("Pod deletion", () => deleteObservedPod(name)),
    replacePod: () => closingOnTimeout("Pod replacement", async () => {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      const victim = snapshot().find(pod => pod.ready);
      if (!victim) throw new Error("No ready pod to replace");
      const before = observedPodUIDs();
      const deadline = Date.now() + convergenceTimeout;
      const removedUID = await deleteObservedPod(victim.name, deadline);
      // The replacement may be observed before or after the old Pod's delete.
      const replacement = () => [...observedPodUIDs()].find(uid => !before.has(uid));
      await waitForObserved(() => replacement() !== undefined, deadline,
        () => timeoutError(`Observed replacement of Pod ${victim.name}`, convergenceTimeout));
      return Object.freeze({ removedUID, replacementUID: replacement() });
    }),
    async setBroken(nextBroken) {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      isBroken = Boolean(nextBroken);
      await cluster.apply([fixture({ broken: isBroken })[1]]);
      if (isBroken) await waitForConvergence();
      else await waitForEndpointCount(1);
      return state();
    },
    async request(target = "http://192.168.1.1:31003/") {
      ensureOpen();
      if (target !== "http://192.168.1.1:31003/") {
        throw new Error("External and caller-supplied network targets are disabled");
      }
      const deadline = Date.now() + requestTimeout;
      try {
        await withDeadline(() => ready, deadline, "Simulated request", requestTimeout);
        ensureOpen();
        await waitForRoutingUntil(deadline,
          () => timeoutError("Simulated request", requestTimeout));
        ensureOpen();
      } catch (error) {
        if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterTimeout(error, "Request");
        throw error;
      }
      try {
        const response = await withDeadline(() => cluster.fetch(target), deadline,
          "Simulated request", requestTimeout);
        return captureRequest({ status: response.status, body: response.body, error: null, code: null });
      } catch (error) {
        if (closed) throw new Error("Cluster is closed", { cause: error });
        if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterTimeout(error, "Request");
        return captureRequest({ status: null, body: "", error: String(error), code: networkCode(error) });
      }
    },
  };
}
