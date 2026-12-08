import { BaseImage, Cluster } from "@ngrok/webernetes";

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

// A single instance owns the engine and informer. The consumer only gets
// serializable snapshots, never a mutable engine or Kubernetes client.
export async function openLab({ seed = 42, broken = false, onChange = () => {},
  onError = () => {} } = {}) {
  const cluster = new Cluster({ seed });
  const pods = new Map();
  let informer;
  let closed = false;
  let closePromise;
  function snapshot() {
    return [...pods.values()].sort((a, b) => a.name.localeCompare(b.name));
  }
  function close() {
    if (!closePromise) {
      closed = true;
      closePromise = (async () => {
        try { await informer?.stop(); }
        finally { await cluster.close(); }
      })();
    }
    return closePromise;
  }
  function assertOpen() {
    if (closed) throw new Error("Cluster is closed");
  }
  try {
    cluster.registerImage(HttpImage);
    await cluster.init();
    informer = cluster.informer("pods", (event, pod) => {
      if (closed || pod.metadata?.labels?.app !== "web") return;
      const name = pod.metadata?.name;
      if (!name) return;
      if (event === "delete") pods.delete(name);
      else pods.set(name, {
        name, node: pod.spec?.nodeName ?? null, phase: pod.status?.phase ?? "Unknown",
        ready: pod.status?.conditions?.some(c => c.type === "Ready" && c.status === "True") ?? false,
      });
      onChange(snapshot());
    }, { namespace: "default", onError: error => { if (!closed) onError(error); } });
    await cluster.apply(fixture({ broken }));
    return {
      snapshot,
      async scale(replicas) {
        assertOpen();
        if (!Number.isInteger(replicas) || replicas < 1 || replicas > 5) throw new RangeError("Expected 1–5 replicas");
        await cluster.apply([fixture({ broken, replicas })[0]]);
      },
      async request() {
        assertOpen();
        try {
          const response = await cluster.fetch("http://node-1:31003/");
          return { status: response.status, body: response.body, error: null };
        } catch (error) {
          return { status: null, body: "", error: String(error) };
        }
      },
      close,
    };
  } catch (error) {
    await close();
    throw error;
  }
}
