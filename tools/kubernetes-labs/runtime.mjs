import { BaseImage, Cluster } from "@ngrok/webernetes";

const convergenceTimeoutMs = 15000;
const startupTimeoutMs = 30000;
const requestTimeoutMs = 15000;
const cleanupTimeoutMs = 5000;
let nextReadinessSeed = 42;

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
  clusterOptions = {},
  clusterFactory = options => new Cluster(options),
  startupTimeout = startupTimeoutMs,
  requestTimeout = requestTimeoutMs,
  cleanupTimeout = cleanupTimeoutMs,
} = {}) {
  if (!Number.isInteger(replicas) || replicas < 0 || replicas > 5) {
    throw new RangeError("Expected 0–5 fixture replicas");
  }
  const cluster = clusterFactory({ seed, ...clusterOptions });
  const pods = new Map();
  const endpointSlices = new Map();
  let service;
  let routingInitialized = false;
  let isBroken = broken;
  let probeFailed = false;
  let probeChanging = false;
  let lastRequest = null;
  let podInformer;
  let serviceInformer;
  let endpointInformer;
  let closed = false;
  let closeTask;
  let startupTask;

  function snapshot() {
    return [...pods.values()].map(pod => Object.freeze({ ...pod }))
      .sort((a, b) => a.name.localeCompare(b.name));
  }
  function notify() {
    if (!closed) onChange(snapshot());
  }
  function updateRoutingState() {
    routingInitialized = Boolean(service) && endpointSlices.size > 0;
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
  async function waitForConvergence(timeoutMs = convergenceTimeoutMs) {
    return waitForRoutingUntil(Date.now() + timeoutMs,
      () => new Error("Timed out waiting for the Service and EndpointSlice informers"));
  }
  function updateEndpointSlice(event, value) {
    if (closed || value.metadata?.labels?.["kubernetes.io/service-name"] !== "web") return;
    const key = value.metadata?.uid ?? `${value.metadata?.namespace ?? "default"}/${value.metadata?.name}`;
    if (event === "delete") endpointSlices.delete(key);
    else endpointSlices.set(key, value);
    updateRoutingState();
    notify();
  }
  async function waitForReadyPods(count, timeoutMs = convergenceTimeoutMs) {
    const deadline = Date.now() + timeoutMs;
    while (snapshot().filter(pod => pod.ready).length !== count) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error(`Timed out waiting for ${count} ready Pods`);
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
  }
  async function waitForEndpointCount(count, timeoutMs = convergenceTimeoutMs) {
    const deadline = Date.now() + timeoutMs;
    while (endpointCount() < count) {
      ensureOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error(`Timed out waiting for ${count} ready Service endpoints`);
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
  }
  async function stopInformer(informer, deadline, errors) {
    if (!informer) return;
    let stopping;
    try { stopping = informer.stop(); }
    catch (error) { errors.push(error); return; }
    const remaining = deadline - Date.now();
    if (remaining <= 0) {
      errors.push(timeoutError("Informer teardown", cleanupTimeout));
      return;
    }
    try { await withTimeout(stopping, remaining, "Informer teardown"); }
    catch (error) { errors.push(error); }
  }
  function close() {
    if (!closed) {
      closed = true;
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
        const errors = [];
        const deadline = Date.now() + cleanupTimeout;
        let clusterClose;
        try { clusterClose = cluster.close(); }
        catch (error) { clusterClose = Promise.reject(error); }
        const remaining = deadline - Date.now();
        if (remaining <= 0) errors.push(timeoutError("Cluster teardown", cleanupTimeout));
        else {
          try { await withTimeout(clusterClose, remaining, "Cluster teardown"); }
          catch (error) { errors.push(error); }
        }
        for (const informer of [podInformer, serviceInformer, endpointInformer]) {
          await stopInformer(informer, deadline, errors);
        }
        if (errors.length === 1) throw errors[0];
        if (errors.length > 1) throw new AggregateError(errors, "Cluster teardown failed");
      })();
      const trackedCleanup = cleanupTask.catch(error => {
        if (closeTask === trackedCleanup) closeTask = undefined;
        throw error;
      });
      closeTask = trackedCleanup;
    }
    return withTimeout(closeTask, cleanupTimeout, "Cluster teardown");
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
    podInformer = cluster.informer("pods", (event, pod) => {
      const name = pod.metadata?.name;
      if (closed || !name || pod.metadata?.labels?.app !== "web") return;
      const key = pod.metadata?.uid ?? `${pod.metadata?.namespace ?? "default"}/${name}`;
      if (event === "delete") pods.delete(key);
      else pods.set(key, {
        uid: key, name, node: pod.spec?.nodeName ?? null, phase: pod.status?.phase ?? "Unknown",
        restartCount: pod.status?.containerStatuses?.find(container => container.name === "web")?.restartCount ?? null,
        ready: pod.status?.conditions?.some(c => c.type === "Ready" && c.status === "True") ?? false,
      });
      notify();
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    serviceInformer = cluster.informer("services", (event, value) => {
      if (closed || value.metadata?.name !== "web") return;
      service = event === "delete" ? undefined : value;
      updateRoutingState();
      notify();
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    endpointInformer = cluster.informer("endpointslices", (event, value) => {
      updateEndpointSlice(event, value);
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    ensureOpen();
    await cluster.apply(fixture({ broken, replicas, readinessProbe }));
    ensureOpen();
    const serviceList = await cluster.api.corev1.listNamespacedService({ namespace: "default" });
    ensureOpen();
    service = serviceList.items.find(item => item.metadata?.name === "web");
    updateRoutingState();
    notify();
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
    state,
    close,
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
        const deadline = Date.now() + convergenceTimeoutMs;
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
          if (remaining <= 0) throw timeoutError("Readiness probe transition", convergenceTimeoutMs);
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
    async replacePod() {
      ensureOpen();
      if (readinessProbe) throw new Error("The readiness fixture has a fixed workload and Service");
      await ready;
      ensureOpen();
      const victim = snapshot().find(pod => pod.ready);
      if (!victim) throw new Error("No ready pod to replace");
      await cluster.api.corev1.deleteNamespacedPod({ namespace: "default", name: victim.name });
      return victim.uid;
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
        ensureOpen();
        await waitForRoutingUntil(deadline,
          () => timeoutError("Simulated request", requestTimeout));
        ensureOpen();
      } catch (error) {
        if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
        throw error;
      }
      try {
        const response = await withDeadline(() => cluster.fetch(target), deadline,
          "Simulated request", requestTimeout);
        return captureRequest({ status: response.status, body: response.body, error: null, code: null });
      } catch (error) {
        if (closed) throw new Error("Cluster is closed", { cause: error });
        if (error.code === "MARKATA_LAB_TIMEOUT") await closeAfterRequestTimeout(error);
        return captureRequest({ status: null, body: "", error: String(error), code: networkCode(error) });
      }
    },
  };
}
