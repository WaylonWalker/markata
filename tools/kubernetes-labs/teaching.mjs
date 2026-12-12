import { Cluster } from "@ngrok/webernetes";
import { openLab } from "./runtime.mjs";
import { createTeachingController } from "./teaching-controller.mjs";

export function openTeachingLab({
  experimental = false, profile, version, seed = 42, ...unsupported
} = {}) {
  if (experimental !== true) throw new TypeError("Teaching profiles require experimental: true");
  if (profile !== "marker-v1" || version !== 1 || Object.keys(unsupported).length) {
    throw new TypeError("Unsupported teaching profile, version or fields");
  }
  if (!Number.isSafeInteger(seed)) throw new TypeError("Teaching seed must be a safe integer");
  let cluster;
  let controller;
  let closed = false;
  const lab = openLab({ replicas: 0, seed,
    clusterFactory(options) {
      cluster = new Cluster(options);
      return cluster;
    },
  });
  const ready = lab.ready.then(() => {
    if (closed) throw new Error("Teaching generation is closed");
    cluster.clock.pause();
    controller = createTeachingController(cluster, () => lab.close());
  }).catch(async error => {
    try { await lab.close(); }
    catch (cleanupError) { throw new AggregateError([error, cleanupError], "Teaching startup and teardown failed"); }
    throw error;
  });
  function current() {
    if (closed) throw new Error("Teaching generation is closed");
    if (!controller) throw new Error("Await teaching lab ready before operations");
    return controller;
  }
  return Object.freeze({
    ready,
    createMarkers: inputs => current().createMarkers(inputs),
    step: ms => current().step(ms),
    snapshot: () => current().snapshot(),
    subscribe: listener => current().subscribe(listener),
    async close() {
      closed = true;
      const closing = controller ? controller.close() : lab.close();
      await closing;
      await ready.catch(error => {
        if (error.message !== "Teaching generation is closed" && error.message !== "Cluster is closed") throw error;
      });
    },
  });
}
