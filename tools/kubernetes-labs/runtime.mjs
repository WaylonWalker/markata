import { BaseImage, Cluster } from "@ngrok/webernetes";

const convergenceTimeoutMs = 15000;
const startupTimeoutMs = 30000;
const requestTimeoutMs = 15000;
const cleanupTimeoutMs = 5000;
const routeInvalidatedBeforeDispatch = Symbol("route-invalidated-before-dispatch");
let nextReadinessSeed = 42;
const resourceKinds = Object.freeze(["pods", "deployments", "replicasets", "services", "endpointslices", "nodes"]);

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
  if (kind === "nodes") return ["node-1", "node-2", "node-3"].includes(value.metadata?.name);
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
    // The sandbox names the Pod that owns this container, so a per-Pod
    // readiness response never depends on guessing from addresses.
    const podName = ctx.pod?.config?.metadata?.name ?? null;
    ctx.listenHttp(8080, async (_ctx, request) => ({
      status: this.status(request, podName),
      body: "hello from Markata's simulated HTTP server\n",
    }));
    return ctx.waitUntilKilled();
  }

  status() { return 200; }
}

export function fixture({ broken = false, replicas = 2, readinessProbe = false, readinessReplicas = 1 } = {}) {
  const container = { name: "web", image: "markata/http:1.0" };
  if (readinessProbe) {
    container.readinessProbe = {
      httpGet: { path: "/readyz", port: 8080 },
      // The two-Pod story waits before its first probe, so the Running but
      // not Ready interval is long enough to watch.
      ...(readinessReplicas === 2 && { initialDelaySeconds: 3 }),
      periodSeconds: 1, failureThreshold: 1,
    };
  }
  return [
    {
      apiVersion: "apps/v1", kind: "Deployment", metadata: { name: "web" },
      spec: {
        replicas: readinessProbe ? readinessReplicas : replicas, selector: { matchLabels: { app: "web" } },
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

function requestID(request) {
  const ids = Object.entries(request?.header ?? {})
    .filter(([name]) => name.toLowerCase() === "x-webernetes-request-id")
    .flatMap(([, value]) => Array.isArray(value) ? value : [value]);
  return ids.length === 1 && typeof ids[0] === "string" && ids[0].length > 0 ? ids[0] : null;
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

function validateDefinition({ broken, replicas, readinessProbe, readinessReplicas, seed }, unsupported) {
  const [option] = Object.keys(unsupported);
  if (option !== undefined) throw new TypeError(`Unsupported Kubernetes lab option: ${option}`);
  if (typeof readinessProbe !== "boolean") throw new TypeError("readinessProbe must be a boolean");
  if (typeof broken !== "boolean") throw new TypeError("broken must be a boolean");
  if (seed !== undefined && !Number.isSafeInteger(seed)) throw new TypeError("seed must be a safe integer");
  if (readinessReplicas !== undefined && (!readinessProbe || (readinessReplicas !== 1 && readinessReplicas !== 2))) {
    throw new TypeError("readinessReplicas must be 1 or 2 with readinessProbe");
  }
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
  readinessReplicas,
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
  validateDefinition({ broken, replicas, readinessProbe, readinessReplicas, seed }, unsupported);
  if (!readinessProbe) replicas ??= 2;
  readinessReplicas ??= 1;
  seed ??= readinessProbe ? nextReadinessSeed++ : 42;
  const cluster = clusterFactory({ seed, ...clusterOptions });
  const resources = Object.fromEntries(resourceKinds.map(kind => [kind, new Map()]));
  const subscribers = new Set();
  const pendingWaits = new Set();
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
  const failingProbePods = new Set();
  const probeSubscribers = new Set();
  let probeChanging = false;
  let lastRequest = null;
  let requestInFlight = false;
  let requestDispatched = false;
  let activeRequestID = null;
  let responseEvidence = null;
  let responseEvidenceAmbiguous = false;
  let matchingRequests = 0;
  let matchingResponses = 0;
  const informers = [];
  const networkListeners = [];
  let closed = false;
  let closeTask;
  let startupTask;
  let nodeLoss = null;
  let nodeChanging = false;
  let nodeActions = 0;
  let nodeTask;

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
    for (const wait of [...pendingWaits]) wait.check();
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
      nodeCount: resources.nodes.size,
      nodeLoss,
      ...(readinessProbe && {
        probeResponseStatus: probeFailed || failingProbePods.size ? 503 : 200,
        failingProbePods: Object.freeze([...failingProbePods].sort()),
        lastRequest,
      }),
    });
  }
  function captureRequest(result) {
    const captured = cloneAndFreeze(result);
    if (readinessProbe) lastRequest = captured;
    return captured;
  }
  function ensureOpen() {
    if (closed) throw new Error("Cluster is closed");
  }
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
    if (!closed && predicate()) return Promise.resolve();
    return boundedWait(deadline, onTimeout, resolve => {
      const check = () => { if (predicate()) resolve(); };
      check();
      return check;
    });
  }
  function raceBounded(promiseFactory, deadline, onTimeout) {
    return boundedWait(deadline, onTimeout, (resolve, reject) => {
      Promise.resolve().then(() => { ensureOpen(); return promiseFactory(); }).then(resolve, reject);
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
  // A kubelet readiness probe result for an observed fixed-workload Pod.
  // The Pod comes from the response chain and must match the Pod informer.
  function notifyProbeResult(event) {
    const hops = event.chain?.filter(hop => hop.type === "pod") ?? [];
    const metadata = hops[hops.length - 1]?.resource?.metadata;
    const pod = metadata?.uid && snapshot().find(item => item.uid === metadata.uid && item.name === metadata.name);
    if (!pod) return;
    const result = Object.freeze({ pod: Object.freeze({ uid: pod.uid, name: pod.name }), status: event.response?.status ?? null,
      code: networkCode(event.error) });
    for (const listener of probeSubscribers) {
      try { listener(result); }
      catch (error) { onError(error); }
    }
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
    const operation = `Observed deletion of Pod ${name}`;
    const onTimeout = () => timeoutError(operation, convergenceTimeout);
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
      probeSubscribers.clear();
      for (const [event, listener] of networkListeners) cluster.off?.(event, listener);
      networkListeners.length = 0;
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
        await nodeTask?.catch(() => {});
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
  async function closingOnTimeout(operation, run) {
    try { return await run(); }
    catch (error) {
      if (error?.code === "MARKATA_LAB_TIMEOUT" && !closed) {
        try { await close(); }
        catch (cleanupError) {
          throwWithCleanup(error, cleanupError, `${operation} timeout and cluster teardown failed`);
        }
      }
      throw error;
    }
  }
  function guardInitContinuations(servers = cluster.servers) {
    for (const server of servers) {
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
        status(request, podName) {
          return request.url.pathname === "/readyz" && (probeFailed || failingProbePods.has(podName)) ? 503 : 200;
        }
      });
    } else {
      cluster.registerImage(HttpImage);
    }
    const onRequest = event => {
      if (!closed && requestDispatched && event.request?.url?.href === "http://192.168.1.1:31003/") {
        matchingRequests++;
        activeRequestID = requestID(event.request);
        if (matchingRequests !== 1 || activeRequestID === null) responseEvidenceAmbiguous = true;
      }
      if (!closed) onEvent(Object.freeze({ type: "request", code: networkCode(event.error), latencyMs: event.latencyMs }));
    };
    const onResponse = event => {
      if (!closed && requestDispatched && event.request?.url?.href === "http://192.168.1.1:31003/"
        && activeRequestID !== null && requestID(event.request) === activeRequestID) {
        matchingResponses++;
        const pods = event.chain?.filter(hop => hop.type === "pod") ?? [];
        if (matchingResponses !== 1 || pods.length !== 1) responseEvidenceAmbiguous = true;
        responseEvidence = cloneAndFreeze(pods[0]?.resource?.metadata ?? null);
      }
      if (!closed && readinessProbe && event.request?.url?.pathname === "/readyz") notifyProbeResult(event);
      if (!closed) onEvent(Object.freeze({ type: "response", status: event.response?.status ?? null,
        code: networkCode(event.error), latencyMs: event.latencyMs }));
    };
    for (const [event, listener] of [["request", onRequest], ["response", onResponse]]) {
      cluster.on(event, listener);
      networkListeners.push([event, listener]);
    }
    await cluster.init();
    ensureOpen();
    for (const kind of resourceKinds) {
      const informer = cluster.informer(kind, (event, value) => {
        if (kind === "endpointslices") updateEndpointSlice(event, value);
        else observe(kind, event, value);
      }, { ...(kind !== "nodes" && { namespace: "default" }), onError: error => { if (!closed) onError(error); } });
      informers.push(informer);
    }
    ensureOpen();
    await cluster.apply(fixture({ broken, replicas, readinessProbe, readinessReplicas }));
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

  async function changeNode(name, restoring) {
    ensureOpen();
    if (!["node-2", "node-3"].includes(name)) throw new TypeError("Expected non-control-plane node-2 or node-3");
    if (nodeChanging) throw new Error("A node teaching action is in progress");
    if (restoring ? nodeLoss?.node !== name : nodeLoss !== null) {
      throw new Error(restoring ? "Node is not the lost teaching node" : "Restore the lost node before another loss");
    }
    if (nodeActions >= 64) throw new RangeError("Node teaching action budget exceeded");
    nodeChanging = true;
    try {
      await ready;
      ensureOpen();
      const index = cluster.servers.findIndex(server => server.name === name);
      if (index < 1 || (!restoring && ![...resources.nodes.values()].some(node => node.metadata.name === name))) {
        throw new Error("Node is not currently observed in the fixed cluster");
      }
      nodeActions++;
      const deadline = Date.now() + convergenceTimeout;
      const onTimeout = () => timeoutError("Node teaching action", convergenceTimeout);
      const call = run => raceBounded(run, deadline, onTimeout);
      const observed = predicate => waitForObserved(predicate, deadline, onTimeout);
      const setPhase = phase => {
        ensureOpen();
        nodeLoss = cloneAndFreeze({ ...nodeLoss, node: name, phase, provenance: "markata-model",
          label: "Markata teaching action" });
        notify();
      };
      nodeTask = (async () => {
        const server = cluster.servers[index];
        if (restoring) {
          setPhase("restoring");
          // Server.close() is irreversible in 0.6.1. Rebuild the same fixed
          // server using that version's kubelet defaults, never a fourth node.
          const replacement = new server.constructor(cluster, {
            name, podCIDR: server.podCIDR, ipAddresses: server.ipAddresses, dnsConfig: server.dnsConfig,
            kubeletConfiguration: {
              syncFrequencyMs: 60000, clusterDNS: [cluster.dnsServiceIp], registryPullQPS: 5,
              registryBurst: 10, serializeImagePulls: true, minimumGCAgeMs: 0,
              maxPerPodContainerCount: 1, maxContainerCount: -1, nodeStatusMaxImages: 50,
              clusterDomain: "cluster.local", crashLoopBackOff: clusterOptions.kubeletConfiguration?.crashLoopBackOff ?? {},
              syncOnAnnotationOnlyChanges: clusterOptions.kubeletConfiguration?.syncOnAnnotationOnlyChanges ?? true,
              manuallyTriggerReadinessProbeOnPodReconcile: clusterOptions.kubeletConfiguration?.manuallyTriggerReadinessProbeOnPodReconcile ?? true,
              probeInitialDelayOnKubeletRestartMs: clusterOptions.kubeletConfiguration?.probeInitialDelayOnKubeletRestartMs,
            },
          });
          cluster.servers[index] = replacement;
          guardInitContinuations([replacement]);
          await call(() => replacement.boot(cluster.ctx));
          ensureOpen();
          await call(() => cluster.api.corev1.createNode({ body: replacement.node }));
          await observed(() => [...resources.nodes.values()].some(node => node.metadata.name === name));
          ensureOpen();
          nodeLoss = null;
          notify();
          return cloneAndFreeze({ node: name, restored: true });
        }
        const before = snapshot();
        const victims = before.filter(pod => pod.node === name);
        nodeLoss = cloneAndFreeze({ node: name, removedUIDs: victims.map(pod => pod.uid) });
        setPhase("stopping-server");
        await call(() => server.close());
        setPhase("server-stopped");
        await call(() => cluster.api.corev1.deleteNode({ name }));
        await observed(() => ![...resources.nodes.values()].some(node => node.metadata.name === name));
        setPhase("teaching-eviction");
        for (const victim of victims) {
          await call(() => cluster.api.corev1.deleteNamespacedPod({
            namespace: "default", name: victim.name,
            body: { gracePeriodSeconds: 0, preconditions: { uid: victim.uid } },
          }));
        }
        const old = new Set(before.map(pod => pod.uid));
        await observed(() => {
          const pods = snapshot();
          const replacements = pods.filter(pod => !old.has(pod.uid));
          const nodes = new Set([...resources.nodes.values()].map(node => node.metadata.name));
          const endpoints = currentEndpointSliceEntries().flatMap(([, slice]) => slice.endpoints ?? []);
          return victims.every(victim => !pods.some(pod => pod.uid === victim.uid))
            && replacements.length >= victims.length
            && pods.length === before.length && pods.every(pod => pod.node !== name && nodes.has(pod.node) && pod.ready
              && endpoints.some(endpoint => endpoint.targetRef?.uid === pod.uid && endpoint.conditions?.ready !== false));
        });
        setPhase("replacements-observed");
        return cloneAndFreeze({ node: name, removedUIDs: victims.map(pod => pod.uid),
          replacementUIDs: snapshot().filter(pod => !old.has(pod.uid)).map(pod => pod.uid) });
      })();
      try { return await nodeTask; }
      catch (error) {
        // Release the task before awaiting close, which itself owns this task.
        nodeTask = undefined;
        try { await close(); }
        catch (cleanupError) { throwWithCleanup(error, cleanupError, "Node action and teardown failed"); }
        throw error;
      }
    } finally { nodeChanging = false; }
  }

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
    // Without a Pod name, every Pod's readiness response changes. With one,
    // only that observed Pod's response changes.
    async setProbeFailed(failed, podName) {
      ensureOpen();
      if (!readinessProbe || typeof failed !== "boolean") {
        throw new Error("Expected a boolean probe state in the readiness fixture");
      }
      if (podName !== undefined && (typeof podName !== "string" || !podName)) {
        throw new TypeError("Expected an observed fixed-workload Pod name");
      }
      if (probeChanging) throw new Error("A readiness probe transition is in progress");
      probeChanging = true;
      try {
        await ready;
        ensureOpen();
        if (podName !== undefined && !snapshot().some(pod => pod.name === podName)) {
          throw new Error("Pod is not part of the currently observed fixed workload");
        }
        if (podName === undefined) {
          probeFailed = failed;
          failingProbePods.clear();
        } else if (failed) failingProbePods.add(podName);
        else failingProbePods.delete(podName);
        const deadline = Date.now() + convergenceTimeout;
        await waitForObserved(() => {
          const pods = snapshot();
          const targets = podName === undefined ? pods : pods.filter(pod => pod.name === podName);
          return targets.length > 0 && (podName !== undefined || targets.length === readinessReplicas)
            && targets.every(pod => {
              const expectedReady = !(probeFailed || failingProbePods.has(pod.name));
              return pod.phase === "Running" && pod.ready === expectedReady
                && [...endpointSlices.values()].some(slice => slice.endpoints?.some(endpoint =>
                  endpoint.targetRef?.uid === pod.uid && endpoint.conditions?.ready === expectedReady));
            });
        }, deadline, () => timeoutError("Readiness probe transition", convergenceTimeout));
        return state();
      } finally {
        probeChanging = false;
      }
    },
    subscribeProbeResults(listener) {
      if (typeof listener !== "function") throw new TypeError("Expected a probe result listener");
      if (closed || !readinessProbe) return () => {};
      probeSubscribers.add(listener);
      return () => probeSubscribers.delete(listener);
    },
    nodeNames() {
      return Object.freeze(cluster.servers.map(server => server.name).filter(Boolean).sort());
    },
    loseNode: name => changeNode(name, false),
    restoreNode: name => changeNode(name, true),
    async scale(replicas) {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      if (!Number.isInteger(replicas) || replicas < 1 || replicas > 5) throw new RangeError("Expected 1–5 replicas");
      return closingOnTimeout("Scale", async () => {
        const deadline = Date.now() + convergenceTimeout;
        const onTimeout = () => timeoutError("Scale", convergenceTimeout);
        await raceBounded(() => cluster.apply([fixture({ broken: isBroken, replicas })[0]]), deadline, onTimeout);
        await waitForObserved(() => snapshot().filter(pod => pod.ready).length === replicas, deadline, onTimeout);
      });
    },
    deletePod: name => closingOnTimeout("Pod delete", () => deleteObservedPod(name)),
    async replacePod() {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      const victim = snapshot().find(pod => pod.ready);
      if (!victim) throw new Error("No ready pod to replace");
      return closingOnTimeout("Pod replacement", async () => {
        const deadline = Date.now() + convergenceTimeout;
        const before = observedPodUIDs();
        const removedUID = await deleteObservedPod(victim.name, deadline);
        let replacementUID;
        await waitForObserved(() => {
          replacementUID = [...observedPodUIDs()].find(uid => !before.has(uid));
          return replacementUID !== undefined;
        }, deadline, () => timeoutError("Observed Pod replacement", convergenceTimeout));
        return { removedUID, replacementUID };
      });
    },
    async setBroken(nextBroken) {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      isBroken = Boolean(nextBroken);
      return closingOnTimeout("Service selector change", async () => {
        const deadline = Date.now() + convergenceTimeout;
        const onTimeout = () => timeoutError("Service selector change", convergenceTimeout);
        await raceBounded(() => cluster.apply([fixture({ broken: isBroken })[1]]), deadline, onTimeout);
        await waitForObserved(() => isBroken ? state().ready : endpointCount() >= 1, deadline, onTimeout);
        return state();
      });
    },
    async request(target = "http://192.168.1.1:31003/") {
      ensureOpen();
      if (requestInFlight) throw new Error("A simulated request is already in flight");
      if (target !== "http://192.168.1.1:31003/") {
        throw new Error("External and caller-supplied network targets are disabled");
      }
      requestInFlight = true;
      const deadline = Date.now() + requestTimeout;
      try {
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
              requestDispatched = true;
              return cluster.fetch(target);
            }, deadline, "Simulated request", requestTimeout);
          } catch (error) {
            if (closed) throw new Error("Cluster is closed", { cause: error });
            if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
            return captureRequest({ status: null, body: "", error: String(error), code: networkCode(error), servedBy: null });
          }
          if (response === routeInvalidatedBeforeDispatch) continue;
          const evidence = responseEvidenceAmbiguous ? null : responseEvidence;
          const servedBy = evidence?.uid && evidence?.name
            ? snapshot().find(pod => pod.uid === evidence.uid && pod.name === evidence.name)
            : null;
          return captureRequest({ status: response.status, body: response.body, error: null, code: null,
            servedBy: servedBy ? { uid: servedBy.uid, name: servedBy.name } : null });
        }
      } finally {
        requestInFlight = false;
        requestDispatched = false;
        activeRequestID = null;
        responseEvidence = null;
        responseEvidenceAmbiguous = false;
        matchingRequests = 0;
        matchingResponses = 0;
      }
    },
  };
}
