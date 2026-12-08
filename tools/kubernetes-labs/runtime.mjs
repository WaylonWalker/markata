import { BaseImage, Cluster } from "@ngrok/webernetes";

const convergenceTimeoutMs = 15000;

class HttpImage extends BaseImage {
  static imageName = "markata/http";
  static imageVersion = "1.0";
  defaultCommand = ["server"];

  async exec(ctx, argv) {
    if (argv[0] !== "server") return super.exec(ctx, argv);
    ctx.listenHttp(8080, async () => ({
      status: 200,
      body: "hello from Markata's simulated HTTP server\n",
    }));
    return ctx.waitUntilKilled();
  }
}

export function fixture({ broken = false, replicas = 2 } = {}) {
  return [
    {
      apiVersion: "apps/v1", kind: "Deployment", metadata: { name: "web" },
      spec: {
        replicas, selector: { matchLabels: { app: "web" } },
        template: { metadata: { labels: { app: "web" } },
          spec: { containers: [{ name: "web", image: "markata/http:1.0" }] } },
      },
    },
    {
      apiVersion: "v1", kind: "Service", metadata: { name: "web" },
      spec: { type: "NodePort", selector: { app: broken ? "missing" : "web" },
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

export async function openLab({ seed = 42, broken = false, onChange = () => {}, onEvent = () => {},
  onError = () => {} } = {}) {
  const cluster = new Cluster({ seed });
  const pods = new Map();
  const endpointSlices = new Map();
  let service;
  let isBroken = broken;
  let podInformer;
  let serviceInformer;
  let endpointInformer;
  let closed = false;
  let closePromise;

  function notify() {
    onChange(snapshot());
  }
  function snapshot() {
    return [...pods.values()].map(pod => Object.freeze({ ...pod }))
      .sort((a, b) => a.name.localeCompare(b.name));
  }
  function endpointCount() {
    return [...endpointSlices.values()].flatMap(slice => slice.endpoints ?? [])
      .filter(endpoint => endpoint.conditions?.ready !== false).length;
  }
  function state() {
    return Object.freeze({
      serviceReady: Boolean(service),
      endpointCount: endpointCount(),
      endpointSliceObserved: endpointSlices.size > 0,
      ready: Boolean(service) && endpointSlices.size > 0 && (isBroken ? endpointCount() === 0 : endpointCount() > 0),
      nodeCount: cluster.servers.length,
    });
  }
  function failIfNotOpen() {
    if (closed) throw new Error("Cluster is closed");
  }
  async function waitForConvergence(timeoutMs = convergenceTimeoutMs) {
    const deadline = Date.now() + timeoutMs;
    while (!state().ready) {
      failIfNotOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) {
        throw new Error(`Timed out waiting for ${isBroken ? "empty" : "ready"} Service endpoints`);
      }
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
    return state();
  }
  async function waitForReadyPods(count, timeoutMs = convergenceTimeoutMs) {
    const deadline = Date.now() + timeoutMs;
    while (snapshot().filter(pod => pod.ready).length !== count) {
      failIfNotOpen();
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error(`Timed out waiting for ${count} ready Pods`);
      await new Promise(resolve => setTimeout(resolve, Math.min(100, remaining)));
    }
  }
  async function stopInformer(informer) {
    if (informer) await informer.stop();
  }
  function close() {
    if (!closePromise) {
      closed = true;
      closePromise = (async () => {
        const errors = [];
        try { await cluster.close(); } catch (error) { errors.push(error); }
        for (const informer of [podInformer, serviceInformer, endpointInformer]) {
          try { await stopInformer(informer); } catch (error) { errors.push(error); }
        }
        if (errors.length === 1) throw errors[0];
        if (errors.length > 1) throw new AggregateError(errors, "Cluster teardown failed");
      })();
    }
    return closePromise;
  }

  try {
    cluster.registerImage(HttpImage);
    cluster.on("request", event => onEvent(Object.freeze({ type: "request", code: networkCode(event.error), latencyMs: event.latencyMs })));
    cluster.on("response", event => onEvent(Object.freeze({ type: "response", status: event.response?.status ?? null,
      code: networkCode(event.error), latencyMs: event.latencyMs })));
    await cluster.init();
    podInformer = cluster.informer("pods", (event, pod) => {
      const name = pod.metadata?.name;
      if (closed || !name || pod.metadata?.labels?.app !== "web") return;
      const key = pod.metadata?.uid ?? `${pod.metadata?.namespace ?? "default"}/${name}`;
      if (event === "delete") pods.delete(key);
      else pods.set(key, {
        uid: key, name, node: pod.spec?.nodeName ?? null, phase: pod.status?.phase ?? "Unknown",
        ready: pod.status?.conditions?.some(c => c.type === "Ready" && c.status === "True") ?? false,
      });
      notify();
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    serviceInformer = cluster.informer("services", (event, value) => {
      if (closed || value.metadata?.name !== "web") return;
      service = event === "delete" ? undefined : value;
      notify();
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    endpointInformer = cluster.informer("endpointslices", (event, value) => {
      if (closed || value.metadata?.labels?.["kubernetes.io/service-name"] !== "web") return;
      const key = value.metadata?.uid ?? `${value.metadata?.namespace ?? "default"}/${value.metadata?.name}`;
      if (key) {
        if (event === "delete") endpointSlices.delete(key);
        else endpointSlices.set(key, value);
        notify();
      }
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    await cluster.apply(fixture({ broken }));
    return {
      snapshot,
      state,
      waitForConvergence,
      async scale(replicas) {
        failIfNotOpen();
        if (!Number.isInteger(replicas) || replicas < 1 || replicas > 5) throw new RangeError("Expected 1–5 replicas");
        await cluster.apply([fixture({ broken: isBroken, replicas })[0]]);
        await waitForReadyPods(replicas);
      },
      async replacePod() {
        failIfNotOpen();
        const victim = snapshot().find(pod => pod.ready);
        if (!victim) throw new Error("No ready pod to replace");
        await cluster.api.corev1.deleteNamespacedPod({ namespace: "default", name: victim.name });
        return victim.uid;
      },
      async setBroken(nextBroken) {
        failIfNotOpen();
        isBroken = Boolean(nextBroken);
        await cluster.apply([fixture({ broken: isBroken })[1]]);
        return waitForConvergence();
      },
      async request(target = "http://node-1:31003/") {
        failIfNotOpen();
        if (target !== "http://node-1:31003/") {
          throw new Error("External and caller-supplied network targets are disabled");
        }
        await waitForConvergence();
        try {
          const response = await cluster.fetch("http://node-1:31003/");
          return { status: response.status, body: response.body, error: null, code: null };
        } catch (error) {
          return { status: null, body: "", error: String(error), code: networkCode(error) };
        }
      },
      close,
    };
  } catch (error) {
    try { await close(); } catch (closeError) {
      throw new AggregateError([error, closeError], "Cluster startup and teardown failed");
    }
    throw error;
  }
}
