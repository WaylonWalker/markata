import { BaseImage, Cluster } from "@ngrok/webernetes";
import { openLab } from "./runtime.mjs";
import { createTeachingController } from "./teaching-controller.mjs";
import { createVolumeController } from "./teaching-volumes.mjs";

class FiniteSuccessImage extends BaseImage {
  static imageName = "markata/finite-success";
  static imageVersion = "1.0";
  defaultCommand = ["task"];
  async exec(ctx) {
    await ctx.sleep(1000);
    return 0;
  }
}

class FiniteFailureImage extends FiniteSuccessImage {
  static imageName = "markata/finite-failure";
  async exec(ctx) {
    await ctx.sleep(1000);
    return 1;
  }
}

export function openTeachingLab({
  experimental = false, profile, version, seed = 42, ...unsupported
} = {}) {
  if (experimental !== true) throw new TypeError("Teaching profiles require experimental: true");
  if (!["marker-v1", "job-v1", "cronjob-v1", "volume-v1"].includes(profile) || version !== 1 || Object.keys(unsupported).length) {
    throw new TypeError("Unsupported teaching profile, version or fields");
  }
  if (!Number.isSafeInteger(seed)) throw new TypeError("Teaching seed must be a safe integer");
  let cluster;
  let controller;
  let closed = false;
  const lab = openLab({ replicas: 0, seed,
    clusterFactory(options) {
      cluster = new Cluster(options);
      if (profile === "job-v1" || profile === "cronjob-v1") {
        cluster.registerImage(FiniteSuccessImage);
        cluster.registerImage(FiniteFailureImage);
      }
      return cluster;
    },
  });
  const ready = lab.ready.then(() => {
    if (closed) throw new Error("Teaching generation is closed");
    cluster.clock.pause();
    if (profile === "cronjob-v1") {
      // A trusted :30 UTC anchor leaves time to observe two minute runs within 120 seconds.
      cluster.clock.step((90000 - cluster.clock.nowMs() % 60000) % 60000);
    }
    controller = profile === "volume-v1" ? createVolumeController(cluster, () => lab.close())
      : createTeachingController(cluster, () => lab.close(), profile);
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
    createJobs: inputs => current().createJobs(inputs),
    createCronJobs: inputs => current().createCronJobs(inputs),
    setSuspended: (name, suspend) => current().setSuspended(name, suspend),
    createStorageClass: input => current().createStorageClass(input),
    createClaim: input => current().createClaim(input),
    deleteClaim: name => current().deleteClaim(name),
    rebind: (claimName, volumeName) => current().rebind(claimName, volumeName),
    run: input => current().run(input),
    deletePod: uid => current().deletePod(uid),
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
