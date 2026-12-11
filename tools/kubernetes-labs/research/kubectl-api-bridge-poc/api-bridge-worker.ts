import { Buffer } from "buffer";

(globalThis as any).Buffer = Buffer;

import { createKernel, MemoryFs } from "/tmp/kubectl-2302/unkernel/src/js/web.ts";
import { BaseImage, Cluster } from "/tmp/kubectl-2302/webernetes/package/dist/index.js";
import { NetStack } from "/tmp/kubectl-2302/unkernel/src/js/core/net.ts";
import { fetchRoutes } from "/tmp/kubectl-2302/unkernel/src/js/core/net-fetch.ts";

const encoder = new TextEncoder();
const memoryMiB = 1024;
const log: any = {
  requests: [], commands: [], podSnapshots: [], watchEvents: [], watchUpdates: [],
};

class HttpImage extends BaseImage {
  static imageName = "markata/http";
  static imageVersion = "1.0";
  defaultCommand = ["server"];

  async exec(ctx: any, argv: string[]) {
    if (argv[0] !== "server") return super.exec(ctx, argv);
    ctx.listenHttp(8080, async () => ({ status: 200, body: "ok" }));
    return ctx.waitUntilKilled();
  }
}

const fixture: any[] = [
  {
    apiVersion: "apps/v1",
    kind: "Deployment",
    metadata: { name: "web" },
    spec: {
      replicas: 2,
      selector: { matchLabels: { app: "web" } },
      template: {
        metadata: { labels: { app: "web" } },
        spec: { containers: [{ name: "web", image: "markata/http:1.0" }] },
      },
    },
  },
  {
    apiVersion: "v1",
    kind: "Service",
    metadata: { name: "web" },
    spec: {
      type: "NodePort",
      selector: { app: "web" },
      ports: [{ port: 80, targetPort: 8080, nodePort: 31003 }],
    },
  },
];

const apiResources = {
  kind: "APIResourceList",
  apiVersion: "v1",
  groupVersion: "v1",
  resources: [
    { name: "pods", singularName: "pod", namespaced: true, kind: "Pod", verbs: ["get", "list", "watch"] },
    { name: "namespaces", singularName: "namespace", namespaced: false, kind: "Namespace", verbs: ["get", "list"] },
    { name: "services", singularName: "service", namespaced: true, kind: "Service", verbs: ["get", "list"] },
    { name: "events", singularName: "event", namespaced: true, kind: "Event", verbs: ["get", "list", "watch"] },
  ],
};

let cluster: Cluster | undefined;
let informer: any;
let vm: any;
let network: NetStack | undefined;
let watchCancelPromise: Promise<void> | undefined;
let watchCancelObserved = false;
let watchMutationApplied: any;

function stopWatch(reason: string): Promise<void> {
  if (watchCancelPromise) return watchCancelPromise;
  watchCancelObserved = true;
  const startedAt = performance.now();
  const activeInformer = informer;
  informer = undefined;
  watchCancelPromise = (async () => {
    if (activeInformer) await activeInformer.stop();
    log.watchCancelMs = performance.now() - startedAt;
    log.watchCancelReason = reason;
  })();
  return watchCancelPromise;
}

async function route(request: Request): Promise<Response> {
  const url = new URL(request.url);
  const path = url.pathname;
  log.requests.push({ method: request.method, path: `${path}${url.search}` });
  const json = (value: any, status = 200) => new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });

  if (path === "/api") {
    return json({ kind: "APIVersions", versions: ["v1"], serverAddressByClientCIDRs: [] });
  }
  if (path === "/api/v1") return json(apiResources);
  if (path === "/apis") return json({ kind: "APIGroupList", groups: [] });
  if (path === "/version") {
    return json({
      major: "1", minor: "30", gitVersion: "v1.30.0", gitCommit: "local-webernetes",
      gitTreeState: "clean", buildDate: "2026-12-09T00:00:00Z", goVersion: "go1.26.0",
      compiler: "gc", platform: "linux/arm64",
    });
  }
  if (path === "/openapi/v2") {
    return json({ swagger: "2.0", info: { title: "webernetes-local", version: "v1" }, paths: {} });
  }

  const match = path.match(/^\/api\/v1\/namespaces\/([^/]+)\/pods(?:\/([^/]+))?$/);
  if (match && cluster) {
    const namespace = decodeURIComponent(match[1]);
    const name = match[2];
    if (url.searchParams.get("watch") === "true") {
      request.signal.addEventListener("abort", () => {
        void stopWatch("request-abort");
      }, { once: true });
      const stream = new ReadableStream<Uint8Array>({
        start(controller) {
          const watchStartedAt = performance.now();
          informer = cluster!.informer("pods", (type, pod: any) => {
            if (pod.metadata?.namespace !== namespace) return;
            const event = {
              type: type === "add" ? "ADDED" : type === "delete" ? "DELETED" : "MODIFIED",
              object: pod,
            };
            const eventRecord = {
              type: event.type,
              apiVersion: pod.apiVersion ?? "v1",
              kind: pod.kind ?? "Pod",
              namespace: pod.metadata?.namespace,
              name: pod.metadata?.name,
              uid: pod.metadata?.uid,
              observedAtMs: performance.now(),
            };
            log.watchEvents.push(eventRecord);
            controller.enqueue(encoder.encode(`${JSON.stringify(event)}\n`));

            if (!watchMutationApplied && log.watchEvents.length >= 2) {
              const addedPod = {
                apiVersion: "v1",
                kind: "Pod",
                metadata: { name: "watch-proof", namespace, labels: { app: "watch-proof" } },
                spec: { containers: [{ name: "watch-proof", image: "markata/http:1.0" }] },
              };
              watchMutationApplied = new Promise<void>((resolve, reject) => {
                self.setTimeout(() => {
                  const applyRequestedAtMs = performance.now();
                  void cluster!.apply([addedPod]).then((result: any) => {
                    const resource = Array.isArray(result) ? result[0] : result;
                    log.watchUpdates.push({
                      action: "cluster.apply Pod add",
                      startedAtMs: watchStartedAt,
                      applyRequestedAtMs,
                      appliedAtMs: performance.now(),
                      identity: {
                        apiVersion: resource.apiVersion ?? "v1",
                        kind: resource.kind ?? "Pod",
                        namespace: resource.metadata?.namespace,
                        name: resource.metadata?.name,
                        uid: resource.metadata?.uid,
                      },
                    });
                    resolve();
                  }).catch(reject);
                }, 250);
              });
              void watchMutationApplied.catch((error: any) => {
                log.watchUpdates.push({ error: String(error) });
              });
            }
          }, { namespace });
        },
        cancel() { return stopWatch("response-cancel"); },
      });
      return new Response(stream, { headers: { "Content-Type": "application/json;stream=watch" } });
    }

    try {
      const value = name
        ? await cluster.api.corev1.readNamespacedPod({ namespace, name })
        : await cluster.api.corev1.listNamespacedPod({ namespace });
      if (!name) {
        (value as any).kind = "PodList";
        (value as any).apiVersion = "v1";
        log.podSnapshots.push((value as any).items?.map((pod: any) => ({
          apiVersion: pod.apiVersion ?? "v1",
          kind: pod.kind ?? "Pod",
          namespace: pod.metadata?.namespace,
          name: pod.metadata?.name,
          uid: pod.metadata?.uid,
        })) ?? []);
      }
      return json(value);
    } catch (error: any) {
      return json({
        kind: "Status", apiVersion: "v1", status: "Failure", message: error.message,
        reason: "NotFound", code: 404,
      }, 404);
    }
  }

  return json({
    kind: "Status", apiVersion: "v1", status: "Failure",
    message: `unsupported local API path ${path}`, reason: "NotFound", code: 404,
  }, 404);
}

async function cleanup() {
  const teardown: { [key: string]: any } = { errors: [] };
  const bounded = async (name: string, operation: () => Promise<unknown>) => {
    const started = performance.now();
    let timer: number | undefined;
    try {
      await Promise.race([
        operation(),
        new Promise((_, reject) => {
          timer = self.setTimeout(() => reject(new Error(`${name} exceeded 2s cleanup budget`)), 2_000);
        }),
      ]);
      teardown[`${name}Ms`] = performance.now() - started;
    } catch (error: any) {
      teardown.errors.push(`${name}: ${String(error)}`);
    } finally {
      if (timer !== undefined) self.clearTimeout(timer);
    }
  };

  if (network) {
    const activeNetwork = network;
    network = undefined;
    await bounded("bridgeClose", async () => activeNetwork.close());
  }
  if (watchCancelPromise) {
    await bounded("watchCancel", () => watchCancelPromise!);
  }
  if (informer) {
    const activeInformer = informer;
    informer = undefined;
    await bounded("informerStop", () => activeInformer.stop());
  }
  if (vm) {
    const activeVm = vm;
    vm = undefined;
    await bounded("vmStop", () => activeVm.stop({ reason: "kubectl bridge proof cleanup" }));
  }
  if (cluster) {
    const activeCluster = cluster;
    cluster = undefined;
    await bounded("clusterClose", () => activeCluster.close());
  }
  return teardown;
}

const started = performance.now();
try {
  cluster = new Cluster({ seed: 42, nodes: 1 });
  cluster.registerImage(HttpImage);
  await cluster.init();
  await cluster.apply(fixture);

  const netStack = new NetStack({
    backend: fetchRoutes(undefined, { "kube.local": route }),
    hostLoopback: false,
  });
  network = netStack;
  const files = new MemoryFs();
  files.writeFile("/kubectl", new Uint8Array(await (await fetch("/kubectl")).arrayBuffer()), { mode: 0o755 });
  files.writeFile("/kubeconfig", encoder.encode([
    "apiVersion: v1", "kind: Config", "clusters:", "- name: local", "  cluster:",
    "    server: http://kube.local", "contexts:", "- name: webernetes-local", "  context:",
    "    cluster: local", "    namespace: default", "    user: local", "current-context: webernetes-local",
    "users:", "- name: local", "  user: {}", "",
  ].join("\n")));

  vm = await createKernel({
    kernel: new URL("/unkernel.wasm", location.href),
    memoryMiB,
    memoryFallbackMiB: [],
    mounts: { "/mnt/host": files },
    net: netStack,
  });

  const run = async (args: string[]) => {
    const result = await vm.exec("/mnt/host/kubectl", [
      "--kubeconfig=/mnt/host/kubeconfig",
      "--context=webernetes-local",
      "--request-timeout=5s",
      ...args,
    ], { user: "root" });
    log.commands.push({
      args,
      exitCode: result.exitCode,
      stdout: result.stdout,
      stderr: result.stderr.length > 500 ? `${result.stderr.slice(0, 500)}…` : result.stderr,
    });
    return result;
  };

  const runCancellableWatch = async () => {
    const watchArgs = [
      "--kubeconfig=/mnt/host/kubeconfig",
      "--context=webernetes-local",
      "--request-timeout=5s",
      "get", "pods", "--watch",
    ];
    const command = ["/mnt/host/kubectl", ...watchArgs].join(" ");
    const script = `${command} & watch_pid=$!; sleep 1; kill -TERM "$watch_pid"; wait "$watch_pid" || :`;
    const result = await vm.exec("sh", ["-c", script], { user: "root" });
    log.commands.push({
      args: ["get", "pods", "--watch", "(SIGTERM after 1s)"],
      exitCode: result.exitCode,
      stdout: result.stdout,
      stderr: result.stderr.length > 500 ? `${result.stderr.slice(0, 500)}…` : result.stderr,
    });
    return result;
  };

  await run(["get", "--raw=/api"]);
  await run(["get", "pods"]);
  await runCancellableWatch();
  await watchMutationApplied;
  await run(["get", "pods"]);

  const devices = await vm.exec("cat", ["/proc/net/dev"], { user: "root" });
  const stats = vm.stats();
  const clusterId = cluster.id;
  const teardown = await cleanup();
  postMessage({
    kind: "result",
    data: {
      ok: log.commands.every((command: any) => command.exitCode === 0) && teardown.errors.length === 0,
      clusterId,
      memoryMiB,
      commands: log.commands,
      requests: log.requests,
      podSnapshots: log.podSnapshots,
      watchEvents: log.watchEvents,
      watchUpdates: log.watchUpdates,
      watchCancelObserved,
      watchCancelReason: log.watchCancelReason,
      networkDevices: devices.stdout,
      netStats: stats.net,
      uptimeMs: stats.uptimeMs,
      elapsedMs: performance.now() - started,
      teardown,
    },
  });
} catch (error: any) {
  let teardown = {};
  try {
    teardown = await cleanup();
  } catch (cleanupError: any) {
    teardown = { cleanupError: String(cleanupError) };
  }
  postMessage({
    kind: "error",
    data: { error: String(error), stack: error?.stack, log, elapsedMs: performance.now() - started, teardown },
  });
}
