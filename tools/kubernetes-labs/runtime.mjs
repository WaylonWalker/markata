import { BaseImage, Cluster } from "@ngrok/webernetes";

const convergenceTimeoutMs = 15000;
const startupTimeoutMs = 30000;
const requestTimeoutMs = 15000;
const cleanupTimeoutMs = 5000;
const routeInvalidatedBeforeDispatch = Symbol("route-invalidated-before-dispatch");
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

function serviceKey(value) {
  return `${value.metadata?.namespace ?? "default"}/${value.metadata?.name ?? ""}`;
}

function sameResourceIdentity(current, incoming) {
  if (!current) return false;
  const currentUID = current.metadata?.uid;
  const incomingUID = incoming.metadata?.uid;
  if (currentUID || incomingUID) return Boolean(currentUID && incomingUID && currentUID === incomingUID);
  const currentVersion = current.metadata?.resourceVersion;
  const incomingVersion = incoming.metadata?.resourceVersion;
  if (currentVersion || incomingVersion) return Boolean(currentVersion && incomingVersion && currentVersion === incomingVersion);
  return current === incoming;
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

function endpointSliceOwnedByService(slice, targetService) {
  const serviceUID = targetService?.metadata?.uid;
  const serviceName = targetService?.metadata?.name;
  return Boolean(serviceUID && serviceName && slice?.metadata?.ownerReferences?.some(owner =>
    owner.kind === "Service" && owner.name === serviceName && owner.uid === serviceUID));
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

export function openLab({
  broken = false,
  replicas = 2,
  readinessProbe = false,
  seed = readinessProbe ? nextReadinessSeed++ : 42,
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
} = {}) {
  if (!Number.isInteger(replicas) || replicas < 0 || replicas > 5) {
    throw new RangeError("Expected 0–5 fixture replicas");
  }
  const cluster = clusterFactory({ seed, ...clusterOptions });
  const resources = Object.fromEntries(resourceKinds.map(kind => [kind, new Map()]));
  const subscribers = new Set();
  const endpointSlices = resources.endpointslices;
  let service;
  let routingGeneration = 0;
  let serviceGeneration = -1;
  let awaitingFreshEndpointSlice = false;
  const endpointSliceGenerations = new Map();
  const endpointSliceObservationVersions = new Map();
  let routingInitialized = false;
  let isBroken = broken;
  let probeFailed = false;
  let probeChanging = false;
  let lastRequest = null;
  const informers = [];
  let closed = false;
  let closeTask;
  let startupTask;
  let resolveClosed;
  const closedSignal = new Promise(resolve => { resolveClosed = resolve; });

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
    const operation = event === "delete" ? "delete" : event;
    if (!["add", "update", "delete"].includes(operation)) return;
    if (kind === "services" && operation === "delete" && !sameResourceIdentity(service, value)) return;
    const key = kind === "services" ? serviceKey(value) : resourceKey(value);
    const map = resources[kind];
    if (operation === "delete") map.delete(key);
    else map.set(key, value);
    if (kind === "services") {
      if (operation === "delete") {
        service = undefined;
        serviceGeneration = -1;
        routingGeneration++;
        awaitingFreshEndpointSlice = true;
      } else {
        const previousService = service;
        const replacedServiceIdentity = previousService && !sameResourceIdentity(previousService, value);
        const returningService = !previousService && awaitingFreshEndpointSlice;
        if (replacedServiceIdentity) {
          routingGeneration++;
          awaitingFreshEndpointSlice = true;
        }
        service = value;
        serviceGeneration = routingGeneration;
        if (replacedServiceIdentity || returningService) rebindEndpointSlicesForService(value);
      }
    }
    if (kind === "endpointslices") {
      if (operation === "delete") {
        endpointSliceGenerations.delete(key);
        endpointSliceObservationVersions.delete(key);
      } else {
        const version = endpointSliceObservationVersion(value);
        const previousVersion = endpointSliceObservationVersions.get(key);
        if (previousVersion !== version || !endpointSliceGenerations.has(key)) {
          endpointSliceGenerations.set(key, routingGeneration);
        }
        endpointSliceObservationVersions.set(key, version);
      }
    }
    if (kind === "services" || kind === "endpointslices") updateRoutingState();
    const change = Object.freeze({ type: operation, kind, resource: cloneAndFreeze(value) });
    for (const listener of subscribers) {
      try { listener(change); }
      catch (error) { onError(error); }
    }
    notify();
  }
  function updateRoutingState() {
    routingInitialized = Boolean(service) && serviceGeneration === routingGeneration
      && currentEndpointSliceEntries().length > 0;
  }
  function currentEndpointSliceEntries() {
    return [...endpointSlices.entries()].filter(([key]) => isCurrentEndpointSliceObservation(key));
  }
  function sliceRevisionIsAfterService(slice, targetService) {
    const floor = numericResourceVersion(targetService?.metadata?.resourceVersion);
    const sliceVersion = numericResourceVersion(slice?.metadata?.resourceVersion);
    if (floor === null || sliceVersion === null) return true;
    return compareNumericResourceVersions(sliceVersion, floor) > 0;
  }
  function rebindEndpointSlicesForService(targetService) {
    for (const [key, slice] of endpointSlices) {
      if (!endpointSliceOwnedByService(slice, targetService)
          || !sliceRevisionIsAfterService(slice, targetService)) continue;
      // A replacement slice can arrive before its Service informer event. Its
      // owner UID plus newer revision lets the Service transition safely bind it
      // to the new routing generation.
      endpointSliceGenerations.set(key, routingGeneration);
    }
  }
  function isCurrentEndpointSliceObservation(key) {
    const slice = endpointSlices.get(key);
    if (!service || !endpointSliceOwnedByService(slice, service)) return false;
    if (endpointSliceGenerations.get(key) !== routingGeneration) return false;
    if (!awaitingFreshEndpointSlice) return true;
    return sliceRevisionIsAfterService(slice, service);
  }
  function endpointSliceObservationVersion(slice) {
    return JSON.stringify({
      uid: slice.metadata?.uid ?? null,
      resourceVersion: slice.metadata?.resourceVersion ?? null,
      labels: slice.metadata?.labels ?? null,
      addressType: slice.addressType ?? null,
      ports: slice.ports ?? null,
      endpoints: slice.endpoints ?? null,
    });
  }
  function numericResourceVersion(value) {
    if (typeof value !== "string" && typeof value !== "number") return null;
    const version = String(value);
    if (!/^\d+$/.test(version)) return null;
    return version.replace(/^0+(?=\d)/, "");
  }
  function compareNumericResourceVersions(left, right) {
    if (left.length !== right.length) return left.length > right.length ? 1 : -1;
    return left === right ? 0 : left > right ? 1 : -1;
  }
  function endpointCount() {
    return currentEndpointSliceEntries().flatMap(([, slice]) => slice.endpoints ?? [])
      .filter(endpoint => endpoint.conditions?.ready !== false).length;
  }
  function state() {
    return Object.freeze({
      closed,
      serviceReady: Boolean(service),
      selectorApp: service?.spec?.selector?.app ?? null,
      endpointCount: endpointCount(),
      endpointSliceObserved: currentEndpointSliceEntries().length > 0,
      routingInitialized: !closed && routingInitialized && Boolean(service),
      // A known Service plus an EndpointSlice informer event is enough
      // to enable a request. Zero matching endpoints is a meaningful result.
      ready: !closed && routingInitialized && Boolean(service),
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
  async function waitForRoutingUntil(deadline, onTimeout) {
    while (!state().ready) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw onTimeout();
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
    return state();
  }
  async function waitForConvergence(timeoutMs = convergenceTimeout) {
    return waitForRoutingUntil(Date.now() + timeoutMs,
      () => new Error("Timed out waiting for the Service and EndpointSlice informers"));
  }
  function updateEndpointSlice(event, value) {
    observe("endpointslices", event, value);
  }
  async function waitForReadyPods(count, timeoutMs = convergenceTimeout) {
    const deadline = Date.now() + timeoutMs;
    while (snapshot().filter(pod => pod.ready).length !== count) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error(`Timed out waiting for ${count} ready Pods`);
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
  }
  async function waitForEndpointCount(count, timeoutMs = convergenceTimeout) {
    const deadline = Date.now() + timeoutMs;
    while (endpointCount() < count) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error(`Timed out waiting for ${count} ready Service endpoints`);
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
  }
  function waitUntilClosedOrDeadline(promiseFactory, deadline, operation) {
    const remaining = deadline - Date.now();
    if (remaining <= 0) return Promise.reject(timeoutError(operation, convergenceTimeout));
    let timer;
    const deadlinePromise = new Promise((_, reject) => {
      timer = setTimeout(() => reject(timeoutError(operation, convergenceTimeout)), remaining);
    });
    const closedPromise = closedSignal.then(() => { throw new Error("Cluster is closed"); });
    return Promise.race([Promise.resolve().then(promiseFactory), closedPromise, deadlinePromise])
      .finally(() => clearTimeout(timer));
  }
  async function deleteObservedPod(name) {
    ensureOpen();
    if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
    await ready;
    ensureOpen();
    if (typeof name !== "string" || !name) throw new TypeError("Expected an observed fixed-workload Pod name");
    const victim = [...resources.pods.values()].find(pod => pod.metadata?.name === name);
    if (!victim) throw new Error("Pod is not part of the currently observed fixed workload");
    const uid = victim.metadata?.uid ?? resourceKey(victim);
    const deadline = Date.now() + convergenceTimeout;
    const operation = `Observed deletion of Pod ${name}`;
    await waitUntilClosedOrDeadline(
      () => cluster.api.corev1.deleteNamespacedPod({ namespace: "default", name }), deadline, operation,
    );
    while ([...resources.pods.values()].some(pod => (pod.metadata?.uid ?? resourceKey(pod)) === uid)) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw timeoutError(operation, convergenceTimeout);
      await Promise.race([
        new Promise(resolve => setTimeout(resolve, Math.min(100, remaining))),
        closedSignal,
      ]);
    }
    return uid;
  }
  function close() {
    const startingClose = !closed;
    if (startingClose) {
      closed = true;
      resolveClosed();
      subscribers.clear();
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
  async function closeAfterRequestTimeout(error) {
    try { await close(); }
    catch (cleanupError) {
      throwWithCleanup(error, cleanupError, "Request timeout and cluster teardown failed");
    }
    throw error;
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
        .filter(resource => kind !== "endpointslices"
          || isCurrentEndpointSliceObservation(resourceKey(resource)))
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
        const deadline = Date.now() + convergenceTimeout;
        const expectedReady = !failed;
        while (true) {
          ensureOpen();
          const [pod] = snapshot();
          if (pod?.phase === "Running" && pod.ready === expectedReady
              && [...endpointSlices.values()].some(slice => slice.endpoints?.some(endpoint =>
                endpoint.targetRef?.uid === pod.uid && endpoint.conditions?.ready === expectedReady))) {
            return state();
          }
          const remaining = deadline - Date.now();
          if (remaining <= 0) throw timeoutError("Readiness probe transition", convergenceTimeout);
          await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
        }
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
    deletePod: deleteObservedPod,
    async replacePod() {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      const victim = snapshot().find(pod => pod.ready);
      if (!victim) throw new Error("No ready pod to replace");
      return deleteObservedPod(victim.name);
    },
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
      } catch (error) {
        if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
        throw error;
      }
      while (true) {
        try {
          await waitForRoutingUntil(deadline,
            () => timeoutError("Simulated request", requestTimeout));
          ensureOpen();
        } catch (error) {
          if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
          throw error;
        }
        let response;
        try {
          response = await withDeadline(() => {
            ensureOpen();
            // Informer callbacks run on the same JavaScript thread. Check route
            // evidence and dispatch synchronously so a Service change cannot
            // slip between the guard and the engine request.
            if (!state().ready) return routeInvalidatedBeforeDispatch;
            return cluster.fetch(target);
          }, deadline, "Simulated request", requestTimeout);
        } catch (error) {
          if (closed) throw new Error("Cluster is closed", { cause: error });
          if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
          return captureRequest({ status: null, body: "", error: String(error), code: networkCode(error) });
        }
        if (response === routeInvalidatedBeforeDispatch) continue;
        return captureRequest({ status: response.status, body: response.body, error: null, code: null });
      }
    },
  };
}
