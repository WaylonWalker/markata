const existingRegistry = globalThis.markataKubernetesLabs;
if (existingRegistry !== undefined && (existingRegistry?.version !== 1 || typeof existingRegistry.dispose !== "function")) {
  const diagnostic = document.createElement("p");
  diagnostic.setAttribute("role", "alert");
  diagnostic.textContent = "Unable to initialize Kubernetes labs. Reload with a compatible runtime.";
  (document.body || document.documentElement).append(diagnostic);
  throw new Error("Incompatible Kubernetes labs runtime.");
}
if (existingRegistry === undefined) {
// Each explicit scope owns its clusters. Removing a view only removes its subscription.
const articles = new Map();
const scopeOwnership = new WeakMap();
const maxLabsPerScope = 2;
let engineImport;
async function resolveEngine() {
  try {
    const globalEngine = globalThis.markataKubernetesEngine;
    if (globalEngine !== undefined) {
      if (globalEngine?.version !== 1 || typeof globalEngine.openLab !== "function") throw new Error();
      return globalEngine;
    }
    engineImport ||= import(new URL("./engine.mjs", import.meta.url));
    const engine = await engineImport;
    if (typeof engine.openLab !== "function") throw new Error();
    return engine;
  } catch {
    throw new Error("Unable to initialize Kubernetes labs. Reload with the supplied lab assets.");
  }
}
const maxTrafficHistory = 6;
let pageClosing = false;
let nextReasonId = 0;
let nextReadinessDescriptionID = 0;
let nextWorkspaceDiagnosticID = 0;
let nextSceneID = 0;
let nextJobSeed = 1042;
const probeRecordLimit = 48;
// Scene evidence is bounded per cluster generation.
const timelineLimit = 64;
const trafficRecordLimit = 64;
const trafficBatchSize = 40;
const trafficGenerationLimit = 240;
const trafficIntervalMs = 350;
const trafficBlockedLimitMs = 15000;

function notifyArticles() {
  const views = new Set();
  for (const article of articles.values()) {
    if (!article.connected) continue;
    for (const store of article.stores.values()) {
      for (const view of store.views) views.add(view);
    }
  }
  for (const view of views) view.render();
}

class ArticleStore {
  constructor(element) {
    this.element = element;
    this.stores = new Map();
    this.resetPhase = null;
    this.closed = false;
    if (!scopeOwnership.has(element)) {
      scopeOwnership.set(element, { ownedLabs: new Set(), drainingStores: new Set(), retired: new Set(), disposal: null });
    }
    this.ownership = scopeOwnership.get(element);
  }

  get connected() {
    return !this.closed && this.element.isConnected && !pageClosing;
  }

  get resetReason() {
    if (this.resetPhase === "working") return "Resetting clusters. Reload the page if cleanup stalls.";
    if (this.resetPhase === "failed") return "Reset incomplete. Retry Reset experiment or reload the page.";
    return "";
  }

  async reset() {
    const stores = [...this.stores.values()];
    if (!this.connected || this.resetPhase === "working" || stores.some(store => store.busy || store.batchRunning)) return;
    this.resetPhase = "working";
    notifyArticles();
    try {
      await Promise.all(stores.map(store => store.perform("reset")));
    } finally {
      this.resetPhase = stores.some(store => store.lab) ? "failed" : null;
      if (this.connected) notifyArticles();
    }
  }
}

class ClusterStore {
  constructor(article, fixture) {
    this.article = article;
    this.fixture = fixture;
    this.readinessProbe = fixture === "readiness-probe" || fixture === "readiness-pair";
    this.views = new Set();
    this.lab = null;
    this.busy = false;
    this.activeOperation = null;
    this.closed = false;
    this.cleanup = null;
    this.cleanupError = null;
    this.waits = new Map();
    this.result = "Unsent";
    this.resultState = "unsent";
    this.lastSuccess = "Unsent";
    this.requestPending = false;
    this.lastAttempt = null;
    this.requestHistory = [];
    this.requestSequence = 0;
    this.batchRunning = false;
    this.batchRequestActive = false;
    this.batchProgress = 0;
    this.message = "Initial configuration";
    this.operationError = null;
    this.pods = [];
    this.podSnapshotObserved = false;
    this.initialPodUID = null;
    this.probeChanged = false;
    this.appliedReplicas = fixture === "selector-match" || fixture === "selector-mismatch" || fixture === "readiness-pair" ? 2 : 1;
    this.resourceSnapshots = Object.create(null);
    this.unsubscribeResources = null;
    this.mutationGeneration = 0;
    this.convergedMutationGeneration = 0;
    this.resetSceneEvidence();
  }

  resetSceneEvidence() {
    this.startedAt = null;
    this.startConverged = false;
    this.timeline = [];
    this.timelineDropped = 0;
    this.lastObservationKey = "";
    this.traffic = { running: false, inFlight: false, maxInFlight: 0, sent: 0, batch: 0, nextID: 0, records: [], dropped: 0, stopReason: "", lastDispatchAt: -Infinity, streamStartID: 0, streams: [], streamsDropped: 0 };
    // The readiness input in force: every Pod (all) or the named Pods.
    this.probeInput = Object.freeze({ all: false, pods: Object.freeze([]) });
    this.probes = [];
    this.probesDropped = 0;
    this.nodeNames = [];
    // Stable reader-facing identities: Pod A, Pod B in order of first observation.
    this.podLabels = new Map();
    // Each readiness change's in-progress interval, for the scene admission exception.
    this.readinessWindows = [];
    this.unsubscribeProbes?.();
    this.unsubscribeProbes = null;
  }

  // Kubelet readiness results for observed Pods, bounded per generation.
  recordProbe(result) {
    if (this.startedAt === null) return;
    const time = performance.now();
    this.probes.push(Object.freeze({ ...result, time, at: time - this.startedAt }));
    if (this.probes.length > probeRecordLimit) { this.probes.shift(); this.probesDropped++; }
  }

  // Each input keeps the state before and after it, so a scrubbed view can
  // read the input in force at any recorded time.
  recordProbeInput(status, pod) {
    const before = this.probeInput;
    const failed = status === 503;
    const pods = new Set(before.pods);
    if (pod === undefined) pods.clear();
    else if (failed) pods.add(pod);
    else pods.delete(pod);
    const after = Object.freeze({ all: pod === undefined ? failed : before.all, pods: Object.freeze([...pods].sort()) });
    this.probeInput = after;
    this.pushTimeline({ type: "input", probeResponseStatus: status, pod: pod ?? null, before, after });
  }

  pushTimeline(entry) {
    const time = performance.now();
    this.timeline.push(Object.freeze({ ...entry, time, at: time - this.startedAt }));
    if (this.timeline.length > timelineLimit) {
      this.timeline.shift();
      this.timelineDropped++;
    }
  }

  // Record each distinct observed Pod/EndpointSlice tuple. Scenes animate only
  // from these entries, never from expected timings.
  recordObservation(pods) {
    if (this.startedAt === null) return;
    const state = this.lab?.state();
    if (!this.nodeNames.length && this.lab) this.nodeNames = [...this.lab.nodeNames()];
    for (const pod of [...pods].sort((a, b) => a.name.localeCompare(b.name))) {
      if (!this.podLabels.has(pod.uid)) this.podLabels.set(pod.uid, String.fromCharCode(65 + this.podLabels.size));
    }
    const endpointUIDs = state?.endpointSliceObserved
      ? (this.resourceSnapshots.endpointslices || []).flatMap(slice => slice.endpoints || [])
        .filter(endpoint => endpoint.conditions?.ready !== false && endpoint.targetRef?.uid)
        .map(endpoint => endpoint.targetRef.uid).sort()
      : null;
    const sample = {
      pods: pods.map(pod => ({ name: pod.name, uid: pod.uid, phase: pod.phase, ready: pod.ready, node: pod.node, restartCount: pod.restartCount })),
      endpoints: state?.endpointSliceObserved ? state.endpointCount : null,
      endpointUIDs,
      nodeCount: state?.nodeCount ?? null,
      nodes: this.lab?.resourceSnapshot("nodes").map(node => ({ name: node.metadata.name, uid: node.metadata.uid })) ?? [],
      nodeLoss: state?.nodeLoss ?? null,
    };
    const key = JSON.stringify(sample);
    if (key === this.lastObservationKey) return;
    this.lastObservationKey = key;
    this.pushTimeline({ type: "observed", ...sample });
  }

  // Scene traffic uses strict request admission, with one bounded exception:
  // while a readiness change is in progress it may still send, one request at
  // a time and at least trafficIntervalMs apart. That shows the real window in
  // which a failing Pod has not yet left the EndpointSlice. The adapter still
  // checks current Service and EndpointSlice evidence before each dispatch.
  // Non-scene components never use this path.
  sceneRequestAdmission(now = performance.now()) {
    if (this.traffic.inFlight || this.requestPending) {
      return { allowed: false, code: "request-pending", reason: "A simulated request is in progress." };
    }
    if (this.traffic.sent >= trafficGenerationLimit) {
      return { allowed: false, code: "limit-exceeded", reason: `This cluster sent its ${trafficGenerationLimit}-request limit. Start over to send more.` };
    }
    if (now - this.traffic.lastDispatchAt < trafficIntervalMs) {
      return { allowed: false, code: "spacing", reason: "Waiting for the next traffic interval." };
    }
    const strict = this.requestAdmission({ sceneTraffic: true });
    if (strict.allowed) return { ...strict, exception: false };
    const readinessChange = this.busy && ["fail-readiness", "restore-readiness"].includes(this.activeOperation);
    if (!readinessChange || !this.lab || !this.startConverged || this.closed || this.cleanupReason || this.article.resetReason) return strict;
    if (!this.lab.state()?.ready) return { allowed: false, code: "routing-not-ready", reason: "Waiting for Service routing state." };
    return { allowed: true, code: "readiness-transition", reason: "", exception: true };
  }

  // Codes that clear on their own while traffic waits for the next tick.
  static transientTrafficCodes = new Set(["spacing", "busy", "request-pending", "mutation-not-converged", "routing-not-ready",
    "endpoint-snapshot-missing", "pod-snapshot-missing", "pod-snapshot-incomplete", "pod-observation-stale",
    "resource-observation-stale", "deployment-convergence", "service-convergence", "endpoint-convergence", "endpoint-count-invalid"]);

  get trafficStartReason() {
    if (this.closed) return "This cluster has closed.";
    if (this.article.resetReason || this.cleanupReason) return this.article.resetReason || this.cleanupReason;
    if (!this.lab) return "Start the cluster before sending traffic.";
    if (!this.startConverged) return "Waiting for the cluster to start.";
    if (this.traffic.sent >= trafficGenerationLimit) return `This cluster sent its ${trafficGenerationLimit}-request limit. Start over to send more.`;
    return "";
  }

  startTraffic() {
    if (this.traffic.running || this.trafficStartReason) return false;
    Object.assign(this.traffic, { running: true, batch: 0, stopReason: "", streamStartID: this.traffic.nextID });
    this.traffic.streams.push(Object.freeze({ time: performance.now(), startID: this.traffic.nextID }));
    if (this.traffic.streams.length > trafficRecordLimit) { this.traffic.streams.shift(); this.traffic.streamsDropped++; }
    void this.runTraffic(this.lab).catch(console.error);
    this.notify();
    return true;
  }

  stopTraffic(reason = "paused") {
    if (!this.traffic.running) return;
    this.traffic.running = false;
    this.traffic.stopReason = reason;
    this.notify();
  }

  async runTraffic(lab) {
    const traffic = this.traffic;
    const current = () => this.traffic === traffic && this.lab === lab && !this.closed && this.article.connected;
    const wait = ms => this.wait(ms);
    let blockedSince = null;
    while (traffic.running && current()) {
      if (traffic.batch >= trafficBatchSize) { this.stopTraffic("batch"); break; }
      const now = performance.now();
      const admission = this.sceneRequestAdmission(now);
      if (!admission.allowed) {
        if (!ClusterStore.transientTrafficCodes.has(admission.code)) { this.stopTraffic(admission.code); break; }
        blockedSince ??= now;
        if (now - blockedSince > trafficBlockedLimitMs) { this.stopTraffic("blocked"); break; }
        await wait(admission.code === "spacing" ? Math.max(4, trafficIntervalMs - (now - traffic.lastDispatchAt)) : 60);
        continue;
      }
      blockedSince = null;
      const state = lab.state();
      const record = {
        id: ++traffic.nextID,
        dispatchedAt: now,
        at: now - this.startedAt,
        exception: admission.exception,
        context: Object.freeze({
          endpoints: state.endpointCount,
          readyPods: Object.freeze(this.pods.filter(pod => pod.ready).map(pod => pod.uid)),
          failingProbePods: state.failingProbePods ?? Object.freeze([]),
        }),
        outcome: null,
        resolvedAt: null,
      };
      traffic.records.push(record);
      if (traffic.records.length > trafficRecordLimit) { traffic.records.shift(); traffic.dropped++; }
      traffic.sent++;
      traffic.batch++;
      traffic.lastDispatchAt = now;
      traffic.inFlight = true;
      traffic.maxInFlight = Math.max(traffic.maxInFlight, 1);
      this.notify();
      try {
        const response = await lab.request();
        if (!current()) return;
        record.outcome = Object.freeze({ status: response.status, code: response.code, servedBy: response.servedBy });
      } catch (error) {
        if (!current()) return;
        record.outcome = Object.freeze({ status: null, code: "request-failed", servedBy: null, error: error instanceof Error ? error.message : String(error) });
      } finally {
        if (this.traffic === traffic) traffic.inFlight = false;
      }
      record.resolvedAt = performance.now();
      Object.freeze(record);
      const { status, code } = record.outcome;
      this.resultState = status >= 200 && status < 300 ? "success" : "error";
      this.result = status ? `HTTP ${status}` : code;
      this.lastAttempt = { result: status ? `HTTP ${status}` : code === "ECONNREFUSED" ? `Connection refused (${code})` : record.outcome.error || code, state: this.resultState };
      if (this.resultState === "success") this.lastSuccess = this.result;
      this.notify();
      await wait(Math.max(0, trafficIntervalMs - (performance.now() - record.dispatchedAt)));
    }
  }

  get cleanupReason() {
    if (this.cleanup) return "Closing the cluster. Reload the page if cleanup stalls.";
    if (this.cleanupError !== null) {
      return this.readinessProbe
        ? "Cluster cleanup is incomplete. Retry Reset experiment or reload the page."
        : "Cluster cleanup is incomplete. Reload the page to start again.";
    }
    if (this.lab?.state()?.closed) {
      return this.readinessProbe
        ? "Cluster closed. Select Reset experiment to start again."
        : "Cluster closed. Reload the page to start again.";
    }
    return "";
  }

  get observedState() {
    if (this.cleanupReason) return null;
    return this.lab?.state();
  }

  startBlockReason() {
    if (this.closed || !this.article.connected) return "This article has closed.";
    if (this.article.resetReason) return this.article.resetReason;
    const { ownedLabs, drainingStores, disposal } = this.article.ownership;
    if (disposal) return "Waiting for clusters from the previous preview to close.";
    if ([...drainingStores].some(store => store.cleanupError !== null)) {
      return "Cluster cleanup from a previous preview failed. Retry disposal or reload the page.";
    }
    if (ownedLabs.size - Number(ownedLabs.has(this)) < maxLabsPerScope) return "";
    if (drainingStores.size) {
      return "Waiting for clusters from the previous preview to close. Reload the page if cleanup stalls.";
    }
    return "This scope already has two cluster instances. Reset the experiment or reload the page.";
  }

  beginMutation() {
    this.mutationGeneration++;
    return this.mutationGeneration;
  }

  confirmMutation(generation) {
    if (generation === this.mutationGeneration) this.convergedMutationGeneration = generation;
  }

  requestAdmission({ sceneTraffic = false } = {}) {
    if (this.closed) return { allowed: false, code: "closed", reason: "This cluster has closed." };
    const cleanupReason = this.article.resetReason || this.cleanupReason;
    if (cleanupReason) return { allowed: false, code: "cleanup", reason: cleanupReason };
    if (this.batchRunning && !this.batchRequestActive) {
      return { allowed: false, code: "batch-running", reason: "A six-request transcript is in progress." };
    }
    if (this.busy) return { allowed: false, code: "busy", reason: "A cluster operation is already in progress." };
    if (this.requestPending) return { allowed: false, code: "request-pending", reason: "A simulated request is already in progress." };
    if (!sceneTraffic && (this.traffic.running || this.traffic.inFlight)) return { allowed: false, code: "traffic-running", reason: "Traffic is running. Pause it to send a single request." };
    if (!this.lab) return { allowed: false, code: "not-started", reason: "Start the cluster before sending a request." };
    if (this.mutationGeneration !== this.convergedMutationGeneration) {
      return { allowed: false, code: "mutation-not-converged", reason: "Waiting for the current cluster mutation to be observed before sending a request." };
    }

    const state = this.lab.state();
    if (!state?.ready) return { allowed: false, code: "routing-not-ready", reason: "Waiting for Service routing state." };
    if (!state.endpointSliceObserved) return { allowed: false, code: "endpoint-snapshot-missing", reason: "Waiting for the EndpointSlice snapshot before sending a request." };
    if (!this.podSnapshotObserved) return { allowed: false, code: "pod-snapshot-missing", reason: "Waiting for the Pod snapshot before sending a request." };
    const expectedPodCount = this.fixture === "readiness-probe" ? 1 : this.fixture === "readiness-pair" ? 2
      : this.fixture === "selector-match" || this.fixture === "selector-mismatch" ? this.appliedReplicas
        : null;
    if (expectedPodCount === null) {
      return { allowed: false, code: "fixture-unsupported", reason: "Requests are unavailable for this unsupported workload fixture." };
    }
    if (this.pods.length !== expectedPodCount) {
      return {
        allowed: false,
        code: "pod-snapshot-incomplete",
        reason: `Waiting for all ${expectedPodCount} fixture Pods; ${this.pods.length} reported so far.`,
      };
    }
    const currentPods = this.lab.resourceSnapshot("pods");
    const observedPods = this.resourceSnapshots.pods || [];
    const podIdentity = pods => pods.map(pod => ({
      name: pod.metadata?.name,
      uid: pod.metadata?.uid,
      ready: pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True") ?? false,
    })).sort((a, b) => (a.name || "").localeCompare(b.name || ""));
    if (currentPods.length !== expectedPodCount || observedPods.length !== expectedPodCount
        || JSON.stringify(podIdentity(observedPods)) !== JSON.stringify(podIdentity(currentPods))
        || JSON.stringify(this.pods.map(({ name, uid, ready }) => ({ name, uid, ready })).sort((a, b) => (a.name || "").localeCompare(b.name || "")))
          !== JSON.stringify(podIdentity(currentPods))) {
      return { allowed: false, code: "pod-observation-stale", reason: "Waiting for the current complete Pod snapshot before sending a request." };
    }
    for (const kind of ["deployments", "replicasets", "services", "endpointslices"]) {
      if (JSON.stringify(this.resourceSnapshots[kind] || []) !== JSON.stringify(this.lab.resourceSnapshot(kind))) {
        return { allowed: false, code: "resource-observation-stale", reason: `Waiting for the current ${kind} snapshot before sending a request.` };
      }
    }
    const deployment = (this.resourceSnapshots.deployments || []).find(resource => resource.metadata?.name === "web");
    const service = (this.resourceSnapshots.services || []).find(resource => resource.metadata?.name === "web");
    const slices = this.resourceSnapshots.endpointslices || [];
    if (this.fixture !== "readiness-probe" && (!deployment || deployment.spec?.replicas !== expectedPodCount
        || deployment.status?.readyReplicas !== this.pods.filter(pod => pod.ready).length)) {
      return { allowed: false, code: "deployment-convergence", reason: "Waiting for the Deployment observation to match the current Ready Pod snapshot." };
    }
    if (!service || service.spec?.selector?.app !== state.selectorApp) {
      return { allowed: false, code: "service-convergence", reason: "Waiting for the observed Service selector to match current routing." };
    }
    if (this.workspaceEnabled && this.workspaceApplied && (this.workspaceApplied.replicas !== expectedPodCount
        || this.workspaceApplied.selector !== service.spec?.selector?.app)) {
      return { allowed: false, code: "applied-config-convergence", reason: "Waiting for the observed workload and Service to match the last applied configuration." };
    }
    if (!slices.length) {
      return { allowed: false, code: "endpoint-snapshot-missing", reason: "Waiting for the EndpointSlice snapshot before sending a request." };
    }
    if (!Number.isSafeInteger(state.endpointCount) || state.endpointCount < 0) {
      return { allowed: false, code: "endpoint-count-invalid", reason: "The reported EndpointSlice count is not valid yet." };
    }

    const readyPods = this.pods.filter(pod => pod.ready).length;
    const observedEndpointCount = slices.flatMap(slice => slice.endpoints || [])
      .filter(endpoint => endpoint.conditions?.ready !== false).length;
    if (observedEndpointCount !== state.endpointCount
        || (state.selectorApp === "web" && state.endpointCount !== readyPods)) {
      return {
        allowed: false,
        code: "endpoint-convergence",
        reason: "Waiting for the EndpointSlice count to match the Ready Pod snapshot.",
      };
    }
    if (state.selectorApp === "missing" && state.endpointCount !== 0) {
      return {
        allowed: false,
        code: "endpoint-convergence",
        reason: "The fixed app: missing selector should report zero endpoints before a request can be sent.",
      };
    }
    if (state.selectorApp !== "web" && state.selectorApp !== "missing") {
      return { allowed: false, code: "selector-unsupported", reason: "Requests are unavailable for this unsupported Service selector." };
    }

    return {
      allowed: true,
      code: "ready",
      reason: state.endpointCount === 0 ? "Zero ready endpoints are reported; send is available to show the request result." : "",
    };
  }

  notify() {
    if (this.closed || !this.article.connected) return;
    for (const view of this.views) view.render();
  }

  async perform(operation, { pod, node } = {}) {
    if (this.busy || this.closed || !this.article.connected) return;
    if (this.batchRunning && (!this.batchRequestActive || operation !== "request")) return;
    if (operation !== "reset" && (this.article.resetPhase || this.cleanupReason)) return;
    if (operation === "start" && (this.lab || this.startBlockReason())) return;
    if (operation === "request") {
      const admission = this.requestAdmission();
      if (!admission.allowed) {
        this.operationError = null;
        this.message = admission.reason;
        this.notify();
        return;
      }
    }
    const ownsBusyState = true;
    const mutationGeneration = ["start", "fail-readiness", "restore-readiness", "repair-selector", "lose-node", "restore-node"].includes(operation)
      ? this.beginMutation() : null;
    this.busy = true;
    this.activeOperation = operation;
    this.operationError = null;
    if (operation === "request") this.requestPending = true;
    const readinessWindow = this.readinessProbe && (operation === "fail-readiness" || operation === "restore-readiness")
      ? { start: performance.now(), end: null, pod: pod ?? null, operation } : null;
    if (readinessWindow) {
      this.readinessWindows.push(readinessWindow);
      if (this.readinessWindows.length > timelineLimit) this.readinessWindows.shift();
    }
    if (operation === "start") this.article.ownership.ownedLabs.add(this);
    this.notify();
    try {
      if (operation === "start") {
        if (this.closed) return;
        this.message = "Starting cluster…";
        this.notify();
        this.initialization = resolveEngine();
        const { openLab } = await this.initialization;
        if (this.closed) return;
        if (this.startBlockReason()) {
          this.message = "Initial configuration";
          return;
        }
        this.startedAt = performance.now();
        const lab = openLab({
          broken: this.fixture === "selector-mismatch",
          readinessProbe: this.readinessProbe,
          ...(this.fixture === "readiness-pair" && { readinessReplicas: 2 }),
          onChange: pods => {
            if (this.closed || !this.article.connected || this.cleanup || this.cleanupError !== null) return;
            this.pods = pods;
            this.podSnapshotObserved = true;
            if (this.readinessProbe && !this.initialPodUID && pods.length) this.initialPodUID = pods[0].uid;
            this.recordObservation(pods);
            this.notify();
          },
          onError: error => {
            if (this.closed || !this.article.connected || this.cleanup || this.cleanupError !== null) return;
            this.message = "The simulated cluster reported an error. Reset the cluster or reload the page.";
            this.notify();
          },
          onCloseStart: () => {
            if (this.closed) return;
            this.clearWorkloadObservations();
            this.notify();
          },
        });
        this.lab = lab;
        this.unsubscribeProbes = lab.subscribeProbeResults(result => {
          if (this.closed || !this.article.connected || this.cleanup || this.cleanupError !== null) return;
          this.recordProbe(result);
          this.notify();
        });
        const resourceKinds = ["deployments", "replicasets", "pods", "services", "endpointslices", "nodes"];
        for (const kind of resourceKinds) this.resourceSnapshots[kind] = lab.resourceSnapshot(kind);
        this.unsubscribeResources = lab.subscribeResourceChanges(change => {
          if (this.closed || !this.article.connected || this.cleanup || this.cleanupError !== null) return;
          this.resourceSnapshots[change.kind] = lab.resourceSnapshot(change.kind);
          if (change.kind === "services") {
            // A Service UID transition can make a previously observed
            // replacement-owned EndpointSlice current without a new slice
            // callback. Refresh both sides of the route from the adapter.
            this.resourceSnapshots.endpointslices = lab.resourceSnapshot("endpointslices");
          }
          this.notify();
        });
        notifyArticles();
        await lab.ready;
        if (this.closed) return;
        await lab.waitForConvergence();
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.startConverged = true;
        this.message = "Cluster started";
      } else if (operation === "request" && this.lab) {
        if (ownsBusyState) this.message = "Sending request…";
        this.notify();
        const response = await this.lab.request();
        if (this.closed) return;
        this.result = response.status ? `HTTP ${response.status}` : response.code || response.error;
        this.resultState = response.status >= 200 && response.status < 300 ? "success" : "error";
        this.lastAttempt = {
          result: response.status ? `HTTP ${response.status}` : response.code === "ECONNREFUSED" ? `Connection refused (${response.code})` : response.code || response.error || "Request failed",
          state: this.resultState,
          status: response.status ?? null,
          servedBy: response.servedBy ?? null,
        };
        this.requestPending = false;
        if (this.resultState === "success") this.lastSuccess = this.result;
        if (ownsBusyState) this.message = "Request complete";
      } else if (operation === "fail-readiness" && this.lab && this.readinessProbe) {
        this.message = "Failing readiness probe…";
        const failing = pod === undefined ? this.lab.setProbeFailed(true) : this.lab.setProbeFailed(true, pod);
        this.recordProbeInput(503, pod);
        this.notify();
        await failing;
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.probeChanged = true;
        this.message = "Readiness probe failed";
      } else if (operation === "restore-readiness" && this.lab && this.readinessProbe) {
        this.message = "Restoring readiness probe…";
        const restoring = pod === undefined ? this.lab.setProbeFailed(false) : this.lab.setProbeFailed(false, pod);
        this.recordProbeInput(200, pod);
        this.notify();
        await restoring;
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.probeChanged = true;
        this.message = "Readiness probe restored";
      } else if ((operation === "lose-node" || operation === "restore-node") && this.lab) {
        this.message = operation === "lose-node" ? "Applying Markata node-loss teaching action…" : "Restoring the simulated node…";
        this.notify();
        let loss;
        if (operation === "lose-node") loss = await this.lab.loseNode(node);
        else await this.lab.restoreNode(node);
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.message = operation === "lose-node"
          ? loss.removedUIDs.length ? "New Pod UIDs observed on remaining Nodes after Markata teaching eviction" : "Empty worker lost; no workload Pods evicted or replaced"
          : "Node restored; existing Pods stay where they are";
      } else if (operation === "repair-selector" && this.lab) {
        if (this.lab.state().selectorApp !== "missing") return;
        this.message = "Updating Service…";
        this.notify();
        await this.lab.setBroken(false);
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.message = "Selector repaired";
      } else if (operation === "reset") {
        await this.closeLab();
        if (this.closed) return;
        this.resetWorkspaceState();
        this.message = "Cluster reset";
      }
    } catch (error) {
      if (this.closed) return;
      if (operation === "reset" && !this.lab) {
        this.message = "Cluster reset";
        return;
      }
      let primaryError = error;
      if (operation === "request" && this.lab?.state()?.closed) {
        this.clearWorkloadObservations();
        if (error instanceof AggregateError && error.cause?.code === "MARKATA_LAB_TIMEOUT") {
          primaryError = error.cause;
          const closeError = error.errors[1];
          this.cleanupError = closeError instanceof Error ? closeError.message : String(closeError);
          this.observeLateCleanup(this.lab, closeError, () => { this.cleanupError = null; });
        }
      }
      const failure = operation === "start"
        ? "Unable to initialize Kubernetes labs. Reload with the supplied lab assets."
        : primaryError instanceof Error ? primaryError.message : String(primaryError);
      if (ownsBusyState || operation !== "request") this.message = operation === "request" ? `Request failed: ${failure}` : failure;
      this.operationError = { operation, message: failure };
      if (operation === "request") {
        this.requestPending = false;
        this.lastAttempt = { result: `Request failed: ${failure}`, state: "error", status: null, servedBy: null };
        this.result = "Request failed";
        this.resultState = "error";
      }
      if (operation === "start") {
        try {
          await this.closeLab();
        } catch (closeError) {
          if (this.closed) return;
          this.operationError = { operation, message: failure };
          this.message = `${failure} Cluster cleanup is incomplete; reload the page.`;
        }
      }
    } finally {
      if (operation === "request") this.requestPending = false;
      if (readinessWindow) readinessWindow.end = performance.now();
      if (ownsBusyState) {
        this.busy = false;
        this.activeOperation = null;
      }
      if (operation === "start" && !this.lab) this.article.ownership.ownedLabs.delete(this);
      if (operation === "start") this.initialization = null;
      this.notify();
      if (operation === "start") notifyArticles();
    }
  }

  wait(ms) {
    if (this.closed) return Promise.resolve();
    return new Promise(resolve => {
      const timer = setTimeout(() => { this.waits.delete(timer); resolve(); }, ms);
      this.waits.set(timer, resolve);
    });
  }

  cancelWaits() {
    for (const [timer, resolve] of this.waits) { clearTimeout(timer); resolve(); }
    this.waits.clear();
  }

  clearWorkloadObservations() {
    this.pods = [];
    this.podSnapshotObserved = false;
    this.initialPodUID = null;
    this.probeChanged = false;
  }

  clearObservations() {
    this.clearWorkloadObservations();
    this.resourceSnapshots = Object.create(null);
    this.result = "Unsent";
    this.resultState = "unsent";
    this.lastSuccess = "Unsent";
    this.requestPending = false;
    this.lastAttempt = null;
    this.requestHistory = [];
    this.requestSequence = 0;
    this.batchRunning = false;
    this.batchRequestActive = false;
    this.batchProgress = 0;
    this.mutationGeneration = 0;
    this.convergedMutationGeneration = 0;
    this.resetSceneEvidence();
  }

  resetWorkspaceState() {
    this.workspaceApplied = Object.freeze({ replicas: 2, selector: "web" });
    this.workspaceDraft = this.workspaceApplied;
    this.workspaceSubmitted = null;
    for (const view of this.views) {
      if (!view.dataset?.part) continue;
      view.localDiagnostic = "";
      view.draft = this.workspaceDraft;
      if (view.editor) view.editor.value = view.workspaceYAML(this.workspaceDraft);
      const commandInput = view.querySelector("[data-command-input]");
      if (commandInput) commandInput.value = "";
      if (view.commandOutput) {
        view.commandOutput.textContent = "Run a supported simulated command to inspect observed resources.";
        view.commandOutput.hidden = true;
      }
      const commandLabel = view.querySelector("[data-command-label]");
      if (commandLabel) commandLabel.hidden = true;
    }
  }

  releaseLab(lab) {
    if (this.lab !== lab) return;
    this.lab = null;
    this.cleanupError = null;
    this.article.ownership.ownedLabs.delete(this);
    this.article.ownership.drainingStores.delete(this);
    if (this.operationError?.operation === "reset") {
      this.operationError = null;
      this.message = "Cluster reset";
    }
    if (this.article.resetPhase === "failed" && [...this.article.stores.values()].every(store => !store.lab)) {
      this.article.resetPhase = null;
    }
  }

  observeLateCleanup(lab, error, onSuccess) {
    // A caller's deadline does not end the adapter's cleanup task.
    const completion = error?.code === "MARKATA_LAB_TIMEOUT" ? lab.cleanupCompletion() : null;
    if (!completion) return false;
    void completion.then(() => {
      if (this.lab !== lab) return;
      onSuccess();
      if (!pageClosing) notifyArticles();
    }, failure => {
      if (this.lab !== lab) return;
      this.cleanupError = failure instanceof Error ? failure.message : String(failure);
      if (!pageClosing) notifyArticles();
    }).catch(console.error);
    return true;
  }

  closeLab() {
    if (this.cleanup) return this.cleanup;
    this.clearObservations();
    if (!this.lab) return Promise.resolve();
    const lab = this.lab;
    this.unsubscribeResources?.();
    this.unsubscribeResources = null;
    this.cleanupError = null;
    this.cleanup = Promise.resolve().then(() => lab.close()).then(() => this.releaseLab(lab), error => {
      if (!this.observeLateCleanup(lab, error, () => this.releaseLab(lab))) {
        this.cleanupError = error instanceof Error ? error.message : String(error);
      }
      throw error;
    }).finally(() => {
      this.cleanup = null;
      if (!pageClosing) notifyArticles();
    });
    this.notify();
    return this.cleanup;
  }
}

function storeFor(element) {
  const { cluster, fixture } = element.dataset;
  return storeForCluster(articleStoreFor(element), cluster, fixture);
}

function articleStoreFor(element) {
  const article = element.closest("[data-markata-k8s-scope]");
  if (!article) throw new TypeError("Kubernetes labs require an explicit scope root.");
  if (!articles.has(article) || articles.get(article).closed) articles.set(article, new ArticleStore(article));
  observeScopes();
  return articles.get(article);
}

function storeForCluster(article, cluster, fixture = "readiness-probe") {
  const { stores } = article;
  if (!stores.has(cluster)) stores.set(cluster, fixture === "cronjob-v1" ? new CronJobStore(article, fixture)
    : fixture === "volume-v1" ? new VolumeStore(article, fixture)
    : fixture === "job-v1" ? new JobStore(article, fixture) : new ClusterStore(article, fixture));
  return stores.get(cluster);
}

class JobStore extends ClusterStore {
  constructor(article, fixture) {
    super(article, fixture);
    this.resetJobEvidence();
    this.message = "";
  }

  get cleanupReason() {
    if (this.cleanup) return "Waiting for Job teaching engine cleanup.";
    if (this.cleanupError !== null) return "Job cleanup is incomplete. Retry Reset or reload the page.";
    return "";
  }

  clearObservations() {
    super.clearObservations();
    this.resetJobEvidence();
  }

  resetJobEvidence() {
    this.jobSnapshot = null;
    this.jobHistory = [];
    this.jobAttempts = new Map();
    this.jobLastChange = null;
    this.jobTime = 0;
  }

  recordJob(value) {
    this.jobSnapshot = value;
    for (const pod of value.native) {
      if (!["Unknown", "Pending", "Running", "Succeeded", "Failed"].includes(pod.phase)) {
        throw new Error("Unsupported native Job Pod phase");
      }
      let record = this.jobAttempts.get(pod.uid);
      if (!record) {
        if (this.jobAttempts.size >= 6) throw new RangeError("Job scene attempt budget exceeded");
        record = { uid: pod.uid, name: pod.name, attempt: this.jobAttempts.size + 1,
          changes: [], firstAt: this.jobTime, runningAt: null, terminalAt: null };
        this.jobAttempts.set(pod.uid, record);
      }
      if (record.phase === pod.phase && record.exitCode === pod.exitCode) continue;
      Object.assign(record, { phase: pod.phase, exitCode: pod.exitCode });
      if (pod.phase === "Running" && record.runningAt === null) record.runningAt = this.jobTime;
      if (["Succeeded", "Failed"].includes(pod.phase) && record.terminalAt === null) record.terminalAt = this.jobTime;
      const change = { attempt: record.attempt, at: this.jobTime, phase: pod.phase, exitCode: pod.exitCode };
      record.changes.push(change);
      if (record.changes.length > 4) record.changes.shift();
      this.jobLastChange = change;
      this.jobHistory.push(`${(change.at / 1000).toFixed(2)} s · Attempt ${record.attempt} ${pod.phase}`
        + `${pod.exitCode === null ? "" : ` · exit ${pod.exitCode}`} · Pod ${pod.name} · UID ${pod.uid}`);
      if (this.jobHistory.length > 16) this.jobHistory.shift();
    }
  }

  createInput(lab, view) {
    lab.createJobs([{ name: view.dataset.cluster, outcome: view.dataset.outcome,
      completions: Number(view.dataset.completions), parallelism: Number(view.dataset.parallelism),
      backoffLimit: Number(view.dataset.backoffLimit) }]);
  }

  stepSize() { return 250; }

  operations() {
    return this.fixture === "cronjob-v1"
      ? ["start", "advance-minute", "advance-second", "suspend"] : ["start", "advance"];
  }

  canOperate() { return true; }

  async operate(operation) {
    if (operation === "suspend") {
      const cron = this.jobSnapshot.cronJobs[0];
      this.recordJob(this.lab.setSuspended(cron.name, !cron.suspend));
    } else {
      const ms = this.stepSize(operation);
      this.jobTime += ms;
      this.recordJob(await this.lab.step(ms));
    }
  }

  async perform(operation) {
    if (operation === "reset") return super.perform(operation);
    if (!this.operations().includes(operation) || !this.canOperate(operation) || this.closed || this.busy
        || !this.article.connected || this.cleanupReason || this.article.resetReason) return;
    if (operation === "start" && (this.lab || this.startBlockReason())) return;
    if (operation !== "start" && !this.lab) return;
    this.busy = true;
    if (operation === "start") this.article.ownership.ownedLabs.add(this);
    try {
      this.notify();
      if (operation === "start") {
        const engine = await resolveEngine();
        if (this.closed || !this.article.connected) return;
        const reason = this.startBlockReason();
        if (reason) { this.message = reason; return; }
        if (typeof engine.openTeachingLab !== "function") throw new Error("Job teaching runtime is unavailable.");
        const lab = engine.openTeachingLab({ experimental: true, profile: this.fixture, version: 1, seed: nextJobSeed++ });
        this.lab = lab;
        await lab.ready;
        if (this.closed || this.lab !== lab) return;
        this.resetJobEvidence();
        this.unsubscribeResources = lab.subscribe(value => {
          if (this.closed || !this.article.connected || this.cleanup) return;
          this.recordJob(value);
          this.notify();
        });
        const view = [...this.views][0];
        this.createInput(lab, view);
        this.recordJob(await lab.step(0));
        this.startConverged = true;
      } else {
        await this.operate(operation);
      }
      this.message = "";
    } catch (error) {
      this.message = error instanceof Error ? error.message : String(error);
      try { await this.closeLab(); }
      catch (cleanupError) { this.message += ` Cleanup incomplete: ${cleanupError.message}`; }
    } finally {
      this.busy = false;
      if (!this.lab) this.article.ownership.ownedLabs.delete(this);
      this.notify();
      notifyArticles();
    }
  }
}

class CronJobStore extends JobStore {
  resetJobEvidence() {
    super.resetJobEvidence();
    this.cronLastKey = "";
  }

  createInput(lab, view) {
    lab.createCronJobs([{ name: view.dataset.cluster, schedule: view.dataset.schedule,
      suspend: view.dataset.suspend === "true", concurrencyPolicy: "Forbid",
      startingDeadlineSeconds: Number(view.dataset.deadline), maxMissedRuns: Number(view.dataset.missed),
      maxRuns: Number(view.dataset.runs), successfulJobsHistoryLimit: Number(view.dataset.successHistory),
      failedJobsHistoryLimit: Number(view.dataset.failureHistory),
      job: { completions: 1, parallelism: 1, backoffLimit: 0, outcome: view.dataset.outcome } }]);
  }

  stepSize(operation) {
    return operation === "advance-second" ? 1000
      : this.jobSnapshot.cronJobs[0].nextRunMs - this.jobSnapshot.clockMs;
  }

  recordJob(value) {
    this.jobSnapshot = value;
    const cron = value.cronJobs[0];
    if (!cron) return;
    const key = JSON.stringify([cron.status, cron.suspend, cron.decisions, value.models, value.native]);
    if (key === this.cronLastKey) return;
    this.cronLastKey = key;
    const decision = cron.decisions.at(-1);
    const time = new Date(value.clockMs).toISOString().slice(11, 19);
    this.jobHistory.push(`${time} UTC · Markata model: ${cron.status.created} created, ${cron.status.active} active, `
      + `${cron.status.trimmed} trimmed, ${cron.status.missed} missed, ${cron.status.expired} expired`
      + `${decision ? ` · ${decision.identity}: ${decision.reason}` : ""}`
      + value.native.map(pod => ` · native Pod ${pod.name} UID ${pod.uid}: ${pod.phase}`
        + `${pod.exitCode === null ? "" : ` exit ${pod.exitCode}`}`).join(""));
    if (this.jobHistory.length > 16) this.jobHistory.shift();
  }
}

class VolumeStore extends JobStore {
  resetJobEvidence() {
    super.resetJobEvidence();
    this.volumeLastKey = "";
  }

  operations() { return ["start", "provision", "write", "advance", "replace", "second-writer"]; }

  canOperate(operation) {
    if (["start", "reset"].includes(operation)) return true;
    const value = this.jobSnapshot;
    if (!value) return false;
    const attached = value.volumes[0]?.attachment;
    const written = value.evidence.find(item => item.operation === "write");
    const read = value.evidence.find(item => item.operation === "read");
    if (operation === "provision") return value.classes.length === 0;
    if (operation === "write") return value.claims[0]?.status.phase === "Bound" && !attached && !written;
    if (operation === "replace") return !!written && !read;
    if (operation === "second-writer") return !!attached && !value.refusal;
    return !!attached && !value.evidence.some(item => item.uid === attached.uid);
  }

  createInput(lab, view) {
    lab.createClaim({ name: "data", className: "local", capacity: 64, accessMode: "ReadWriteOnce" });
    if (view.dataset.moment !== "binding") this.provision();
  }

  provision() {
    this.lab.createStorageClass({ name: "local", capacity: 128, accessMode: "ReadWriteOnce", reclaimPolicy: "Retain" });
  }

  async operate(operation) {
    const snapshot = this.lab.snapshot();
    if (operation === "provision") this.provision();
    else if (operation === "write" || operation === "second-writer") {
      await this.lab.run({ claimName: "data", operation: "write" });
    } else if (operation === "replace") {
      const written = snapshot.evidence.find(item => item.operation === "write");
      if (!written || snapshot.evidence.some(item => item.operation === "read")) return;
      await this.lab.deletePod(written.uid);
      await this.lab.run({ claimName: "data", operation: "read" });
    } else await this.lab.step(1000);
    this.recordJob(this.lab.snapshot());
  }

  recordJob(value) {
    this.jobSnapshot = value;
    const key = JSON.stringify([value.claims, value.volumes, value.native, value.evidence, value.refusal]);
    if (key === this.volumeLastKey) return;
    this.volumeLastKey = key;
    const claim = value.claims[0];
    this.jobHistory.push(`${claim ? `Markata claim ${claim.identity}: ${claim.status.phase} (${claim.status.reason})` : "No claim"}`
      + value.native.map(pod => ` · native Pod ${pod.uid}: ${pod.phase}`).join("")
      + value.evidence.map(item => ` · run #${item.sequence} ${item.operation} ${item.bytes} bytes SHA-256 ${item.hash}`).join("")
      + (value.refusal ? " · Markata refusal: ReadWriteOnce already attached" : ""));
    if (this.jobHistory.length > 16) this.jobHistory.shift();
  }
}

class LabComponent extends HTMLElement {
  connectedCallback() {
    this.disposed = false;
    this.store = storeFor(this);
    this.readOnly = this.hasAttribute("data-readonly");
    for (const placeholder of this.querySelectorAll("span[data-control]")) {
      const button = document.createElement("button");
      button.type = "button";
      button.dataset.operation = placeholder.dataset.operation || this.dataset.operation || "start";
      for (const attribute of placeholder.attributes) {
        if (attribute.name.startsWith("aria-")) button.setAttribute(attribute.name, attribute.value);
      }

      button.textContent = placeholder.dataset.label || placeholder.dataset.control;
      placeholder.replaceWith(button);
    }
    this.buttons = [...this.querySelectorAll("button[data-operation]")];
    this.button = this.querySelector("button");
    this.output = this.querySelector("output");
    this.reason = this.querySelector("[data-reason]");
    if (this.reason) {
      if (!this.reason.id) this.reason.id = `markata-k8s-reason-${++nextReasonId}`;
      for (const button of this.buttons) {
        if (button.dataset.operation === "request") button.setAttribute("aria-describedby", this.reason.id);
      }
    }
    if (this.output) {
      this.output.setAttribute("role", "status");
      this.output.setAttribute("aria-live", "polite");
      this.output.tabIndex = -1;
    }
    for (const button of this.buttons) button.addEventListener("click", this);
    this.store.views.add(this);
    this.render();
  }

  disconnectedCallback() {
    for (const button of this.buttons || []) button.removeEventListener("click", this);
    this.store?.views.delete(this);
  }

  handleEvent(event) {
    if (event.currentTarget.getAttribute("aria-disabled") === "true") return;
    const control = event.currentTarget;
    const operation = control.dataset.operation || this.dataset.operation || "start";
    void this.store.perform(operation).catch(console.error);
  }

  render() {
    if (this.disposed) return;
    const { lab, message } = this.store;
    const busy = this.store.busy || this.store.batchRunning;
    const operation = this.dataset.operation;
    const cleanupReason = this.store.cleanupReason;
    const state = this.store.observedState;
    const startReason = lab ? "" : this.store.startBlockReason();
    const requestAdmission = operation === "request" ? this.store.requestAdmission() : null;
    let focusOutputAfterRender = false;
    if (this.localName === "markata-k8s-topology") {
      this.renderTopology(state, message, busy, startReason, cleanupReason);
      return;
    }
    if (operation) {
      const unavailable = operation === "request"
        ? !requestAdmission.allowed
        : this.store.batchRunning || !state?.ready || (operation === "repair-selector" && state.selectorApp !== "missing");
      const buttonHadFocus = document.activeElement === this.button;
      this.button.disabled = operation === "request" ? busy || unavailable : unavailable && !busy;
      this.button.setAttribute("aria-disabled", String(busy || unavailable || this.store.requestPending));
      focusOutputAfterRender = unavailable && !busy && buttonHadFocus;
      if (this.reason) {
        const reasonText = operation === "request"
          ? requestAdmission.reason
          : cleanupReason || (!lab ? "Start the cluster before using this action."
            : this.store.batchRunning ? "A six-request transcript is in progress."
              : operation === "repair-selector" && state?.selectorApp !== "missing" ? "The Service selector already matches the web workload."
              : busy ? message : "");
        this.reason.textContent = reasonText;
        this.reason.hidden = !reasonText;
      }
    } else {
      if (this.button) {
        if (lab && !this.button.hidden && document.activeElement === this.button) this.startFocusLost = true;
        this.button.disabled = false;
        this.button.hidden = Boolean(lab);
        this.button.setAttribute("aria-disabled", String(busy || Boolean(lab) || Boolean(startReason)));
        this.describeStart(this.button, startReason);
      }
      if (this.store.readinessProbe) {
        const pod = cleanupReason ? null : this.store.pods[0];
        this.querySelector("[data-pod]").textContent = pod?.name ?? "Not observed";
        this.querySelector("[data-phase]").textContent = pod?.phase ?? "Not observed";
        const uid = this.querySelector("[data-uid]");
        uid.textContent = pod?.uid ?? "Not observed";
        uid.title = pod?.uid ? `Pod UID within this cluster: ${pod.uid}` : "";
        this.querySelector("[data-restarts]").textContent = pod?.restartCount ?? "Not observed";
        this.querySelector("[data-probe]").textContent = state?.probeResponseStatus ? `HTTP ${state.probeResponseStatus}` : "Not observed";
        this.querySelector("[data-ready]").textContent = pod ? String(pod.ready) : "Not observed";
        this.querySelector("[data-count]").textContent = state?.endpointSliceObserved ? state.endpointCount : "Not observed";
        const request = this.store.requestPending
          ? { result: "Sending request…", state: "pending" }
          : this.store.lastAttempt || { result: "Not sent", state: "unsent" };
        const result = this.querySelector("[data-result]");
        result.textContent = request.result;
        result.dataset.state = request.state;
        this.querySelector("[data-last-success]").textContent = this.store.lastSuccess;
      } else {
        const initial = this.store.fixture === "selector-match" ? "web" : "missing";
        this.querySelector("[data-selector]").textContent = "app: " + (state?.selectorApp ?? initial);
        this.querySelector("[data-count]").textContent = state?.endpointSliceObserved ? state.endpointCount : "—";
        const result = this.querySelector("[data-result]");
        result.textContent = this.store.requestPending ? "Sending request…" : this.store.lastAttempt?.result || "Not sent";
        result.dataset.state = this.store.requestPending ? "pending" : this.store.lastAttempt?.state || "unsent";
        this.querySelector("[data-last-success]").textContent = this.store.lastSuccess;
      }
    }
    let status = message;
    if (this.readOnly) status = "Read-only mirror. Start or change this cluster in the readiness comparison above.";
    else if (operation && !lab && message === "Initial configuration") status = "Start the cluster to use this action";
    if (operation === "request" && requestAdmission && !requestAdmission.allowed && !busy) {
      status = requestAdmission.reason;
    }
    if (operation === "request" && message === "Request complete") status = this.store.lastAttempt?.result || this.store.result;
    if (this.store.operationError && this.store.operationError.operation === operation) {
      const labels = {
        start: "Cluster start failed",
        request: "Request failed",
        "repair-selector": "Selector repair failed",
      };
      status = `${labels[operation] || "Lab operation failed"}: ${this.store.operationError.message}`;
    } else if (operation === "repair-selector" && state?.selectorApp === "web" && !busy) {
      status = "Selector matches";
    }
    if (!this.readOnly && !operation && message === "Request complete") status = "";
    if (cleanupReason && (!operation || this.store.operationError?.operation !== operation)) status = cleanupReason;
    if (!this.readOnly && !operation && startReason) status = startReason;
    if (this.output.textContent !== status) this.output.textContent = status;
    if (this.startFocusLost && this.button?.hidden) {
      this.output.focus();
      this.startFocusLost = false;
    }
    if (focusOutputAfterRender) this.output.focus();
  }

  describeStart(start, reason) {
    if (reason) {
      if (!this.output.id) this.output.id = `markata-k8s-reason-${++nextReasonId}`;
      start.setAttribute("aria-describedby", this.output.id);
    } else if (this.output.id && start.getAttribute("aria-describedby") === this.output.id) {
      start.removeAttribute("aria-describedby");
    }
  }

  renderTopology(state, message, busy, startReason, cleanupReason) {
    const start = this.querySelector('button[data-operation="start"]');
    const request = this.querySelector('button[data-operation="request"]');
    const reason = this.querySelector("[data-reason]");
    const phase = this.querySelector("[data-phase]");
    const initialSelector = this.store.fixture === "selector-match" ? "web" : "missing";
    const selectorApp = state?.selectorApp ?? initialSelector;
    const readyPods = this.store.pods.filter(pod => pod.ready).length;
    const admission = this.store.requestAdmission();
    const waitingForEndpointSnapshot = admission.code === "endpoint-snapshot-missing";
    const waitingForPodSnapshot = admission.code === "pod-snapshot-missing" || admission.code === "pod-snapshot-incomplete";
    const waitingForPods = admission.code === "endpoint-convergence" && selectorApp === "web" && readyPods < (state?.endpointCount ?? 0);
    const waitingForEndpointConvergence = admission.code === "endpoint-convergence" && !waitingForPods;
    const phaseText = cleanupReason ? "Closed"
      : !this.store.lab && busy && this.store.activeOperation === "reset" ? "Resetting"
        : !this.store.lab && busy ? "Starting"
          : !this.store.lab && message === "Cluster reset" ? "Idle"
        : !this.store.lab && message !== "Initial configuration" ? "Error"
          : !this.store.lab ? "Idle"
            : !state?.ready || waitingForEndpointSnapshot ? "Waiting for routing"
              : waitingForPodSnapshot || waitingForPods ? "Waiting on Pods"
                : waitingForEndpointConvergence ? "Waiting for routing"
              : !state.endpointCount ? "No ready endpoints" : "Routing reported";
    phase.textContent = phaseText;
    phase.dataset.state = state?.ready && state.endpointSliceObserved && this.store.podSnapshotObserved && state.endpointCount === 0 && !waitingForPods
      ? "zero-endpoints"
      : phaseText.toLowerCase().replaceAll(" ", "-");
    this.querySelector("[data-selector]").textContent = `app: ${selectorApp}`;
    this.querySelector("[data-route]").textContent = selectorApp === "web"
      ? "Fixture expectation: app: web matches the web workload. Pod labels and per-Pod EndpointSlice targets are not exposed."
      : "Fixture expectation: app: missing matches no web Pods. Pod labels and per-Pod EndpointSlice targets are not exposed.";
    const count = this.querySelector("[data-count]");
    const endpointText = state?.endpointSliceObserved
      ? `${state.endpointCount} ready endpoints reported (count only)`
      : "Not observed";
    count.textContent = endpointText;
    this.querySelector("[data-last-success]").textContent = this.store.lastSuccess;

    const nodeRoot = this.querySelector("[data-nodes]");
    nodeRoot.replaceChildren();
    if (cleanupReason) {
      const empty = document.createElement("p");
      empty.textContent = "Pod placement is unavailable after the cluster closes.";
      nodeRoot.append(empty);
    } else if (!this.store.lab) {
      const empty = document.createElement("p");
      empty.textContent = "Start the cluster to inspect Pod placement.";
      nodeRoot.append(empty);
    } else if (!this.store.pods.length) {
      const pending = document.createElement("p");
      pending.textContent = "Waiting for the Pod snapshot.";
      nodeRoot.append(pending);
    } else {
      const byNode = new Map();
      const unscheduled = [];
      for (const pod of this.store.pods) {
        if (!pod.node) {
          unscheduled.push(pod);
          continue;
        }
        if (!byNode.has(pod.node)) byNode.set(pod.node, []);
        byNode.get(pod.node).push(pod);
      }
      for (const [nodeName, pods] of byNode) nodeRoot.append(this.nodeSection(nodeName, pods));
      const nodeCount = state?.nodeCount || 0;
      if (nodeCount > 0) {
        const summary = document.createElement("p");
        summary.className = "k8s-topology__node-summary";
        summary.textContent = `${byNode.size} of ${nodeCount} simulated nodes are named in Pod snapshots.`;
        nodeRoot.append(summary);
      }
      if (unscheduled.length) nodeRoot.append(this.nodeSection("Not scheduled", unscheduled));
      if (!byNode.size && !nodeCount && !unscheduled.length) {
        const empty = document.createElement("p");
        empty.textContent = "No Pods in the adapter snapshot.";
        nodeRoot.append(empty);
      }
    }

    const canRequest = admission.allowed && (!busy || ["apply", "delete"].includes(this.store.activeOperation)) && !this.store.requestPending;
    if (this.store.lab && !start.hidden && document.activeElement === start) this.startFocusLost = true;
    start.hidden = Boolean(this.store.lab);
    start.disabled = false;
    start.setAttribute("aria-disabled", String(busy || Boolean(startReason)));
    this.describeStart(start, startReason);
    const requestUnavailable = !canRequest;
    const focusRequestStatus = requestUnavailable && !this.store.requestPending && document.activeElement === request;
    request.disabled = this.store.requestPending ? false : requestUnavailable;
    request.setAttribute("aria-disabled", String(!canRequest));
    const reasonText = this.store.requestPending ? "Simulated request in progress." : busy && !["apply", "delete"].includes(this.store.activeOperation) ? message : admission.reason;
    reason.textContent = reasonText;
    reason.hidden = !reasonText;
    request.setAttribute("aria-describedby", reason.id);

    let status;
    if (this.store.operationError) {
      const labels = {
        start: "Cluster start failed",
        request: "Request failed",
        "repair-selector": "Selector repair failed",
      };
      status = `${labels[this.store.operationError.operation] || "Lab operation failed"}: ${this.store.operationError.message}`;
    } else if (busy && !this.store.lab) status = "Starting cluster.";
    else if (busy && this.store.message.startsWith("Sending request")) status = "Sending simulated request.";
    else if (busy && this.store.message.startsWith("Updating Service")) status = "Updating the Service selector.";
    else if (!this.store.lab && message === "Cluster reset") status = "Cluster reset. Start this cluster again to begin.";
    else if (!this.store.lab && message !== "Initial configuration") status = `Cluster error: ${message}`;
    else if (!this.store.lab) status = "Initial configuration. No cluster has been started.";
    else if (!state?.ready || waitingForEndpointSnapshot) status = "Waiting for Service and EndpointSlice observations.";
    else if (waitingForPodSnapshot) status = "Waiting for Pod snapshots before reporting endpoint readiness.";
    else if (waitingForPods) status = "Service routing is reported; waiting for Pod snapshots to catch up.";
    else if (waitingForEndpointConvergence) status = "Waiting for the Service endpoint count to catch up with Ready Pod snapshots.";
    else if (this.store.requestPending) status = "Sending simulated request using current observed routing.";
    else if (!this.store.lastAttempt) status = state.endpointCount === 0
      ? "No ready endpoints reported. No simulated request sent yet."
      : "Routing reported. No simulated request sent yet.";
    else if (this.store.lastAttempt.result === "Connection refused (ECONNREFUSED)") {
      const endpointCount = state?.endpointSliceObserved ? state.endpointCount : null;
      status = endpointCount === 0
        ? "Last simulated request: Connection refused; the Service has 0 ready endpoints (ECONNREFUSED)."
        : endpointCount === null
          ? "Last simulated request: Connection refused (ECONNREFUSED); the endpoint count was not reported."
          : `Last simulated request: Connection refused (ECONNREFUSED) despite ${endpointCount} ready endpoints reported.`;
    }
    else status = `Last simulated request: ${this.store.lastAttempt.result}.`;
    this.output.dataset.resultState = this.store.operationError
      ? "error"
      : this.store.requestPending ? "pending"
        : !this.store.lastAttempt
        ? "unsent"
        : this.store.lastAttempt.state;
    if (startReason) status = startReason;
    else if (cleanupReason && !this.store.operationError) status = cleanupReason;
    if (this.output.textContent !== status) this.output.textContent = status;
    if (this.startFocusLost && start.hidden) {
      this.output.focus();
      this.startFocusLost = false;
    }
    if (focusRequestStatus) this.output.focus();
  }

  nodeSection(name, pods) {
    const section = document.createElement("section");
    section.className = "k8s-topology__node";
    const heading = document.createElement("h4");
    heading.textContent = name;
    section.append(heading);
    if (!pods.length) {
      const empty = document.createElement("p");
      empty.className = "k8s-topology__empty";
      empty.textContent = "No Pod placement is reported.";
      section.append(empty);
      return section;
    }
    const list = document.createElement("ul");
    for (const pod of pods) {
      const item = document.createElement("li");
      const name = document.createElement("code");
      name.className = "k8s-topology__pod-name";
      name.textContent = pod.name;
      name.title = pod.name;
      const status = document.createElement("span");
      const statusText = pod.phase === "Pending" ? "Pending" : pod.phase === "Unknown" ? "Unknown" : pod.ready ? "Ready" : "Not ready";
      status.className = `k8s-topology__pod-state k8s-topology__pod-state--${statusText.toLowerCase().replaceAll(" ", "-")}`;
      status.textContent = statusText;
      const phase = document.createElement("span");
      phase.className = "k8s-topology__pod-phase";
      phase.textContent = pod.phase;
      const metadata = document.createElement("span");
      metadata.className = "k8s-topology__pod-meta";
      metadata.append(status, phase);
      item.append(name, metadata);
      list.append(item);
    }
    section.append(list);
    return section;
  }
}

function parseWorkspaceYAML(source) {
  const input = String(source ?? "");
  if (input.includes("\t")) throw new Error("Unsupported YAML indentation: use spaces, not tabs.");
  const lines = input.split(/\r?\n/)
    .map((sourceLine, index) => {
      const withoutComment = sourceLine.trimStart().startsWith("#") ? "" : sourceLine.replace(/\s+#.*$/, "");
      return { line: index + 1, text: withoutComment.trimEnd() };
    })
    .filter(({ text }) => text.trim().length > 0);
  const genericError = () => new Error("Unsupported YAML: edit only the fixed Deployment replicas or Service selector in the two-document workspace manifest.");
  const flow = lines.map(({ text }) => text.trim());
  const flowReplicas = flow[3]?.match(/^spec: \{replicas: ([^{}]+)\}$/)?.[1];
  const flowSelector = flow[8]?.match(/^spec: \{selector: \{app: ([^{}]+)\}\}$/)?.[1];
  const flowShape = flow.length === 9
    && flow[0] === "apiVersion: apps/v1"
    && flow[1] === "kind: Deployment"
    && flow[2] === "metadata: {name: web}"
    && flowReplicas !== undefined
    && flow[4] === "---"
    && flow[5] === "apiVersion: v1"
    && flow[6] === "kind: Service"
    && flow[7] === "metadata: {name: web}"
    && flowSelector !== undefined;

  const block = lines.map(({ text }) => text);
  const blockReplicas = block[5]?.match(/^  replicas: ([^\s]+)$/)?.[1];
  const blockSelector = block[13]?.match(/^    app: ([^\s]+)$/)?.[1];
  const blockShape = block.length === 14
    && block[0] === "apiVersion: apps/v1"
    && block[1] === "kind: Deployment"
    && block[2] === "metadata:"
    && block[3] === "  name: web"
    && block[4] === "spec:"
    && blockReplicas !== undefined
    && block[6] === "---"
    && block[7] === "apiVersion: v1"
    && block[8] === "kind: Service"
    && block[9] === "metadata:"
    && block[10] === "  name: web"
    && block[11] === "spec:"
    && block[12] === "  selector:"
    && blockSelector !== undefined;

  if (!flowShape && !blockShape) throw genericError();
  const replicaScalar = flowShape ? flowReplicas : blockReplicas;
  if (!/^(?:0|[1-9]\d*)$/.test(replicaScalar)) {
    throw new Error("Unsupported Deployment replicas: use unsigned base-10 digits from 1 through 5.");
  }
  const replicas = Number(replicaScalar);
  const selector = flowShape ? flowSelector : blockSelector;
  if (!Number.isInteger(replicas) || replicas < 1 || replicas > 5) throw new Error("Unsupported Deployment replicas: use an integer from 1 through 5.");
  if (selector !== "web" && selector !== "missing") throw new Error("Unsupported Service selector app: use web or missing.");
  return Object.freeze({ replicas, selector });
}

function sameWorkspaceConfig(left, right) {
  return Boolean(left && right && left.replicas === right.replicas && left.selector === right.selector);
}

function compareWorkspaceNames(left, right) {
  return left.localeCompare(right, "en", { numeric: true, sensitivity: "base" });
}

function workspaceEndpointName(endpoint) {
  return endpoint.targetRef?.name || endpoint.addresses?.[0] || "Endpoint observed";
}

function workspaceConfigText(config) {
  return `${config.replicas} replicas, selector app ${config.selector}`;
}

const workspaceCommandResources = Object.freeze({
  pods: { label: "Pods", apiVersion: "v1", listKind: "PodList" },
  deployments: { label: "Deployments", apiVersion: "apps/v1", listKind: "DeploymentList" },
  replicasets: { label: "ReplicaSets", apiVersion: "apps/v1", listKind: "ReplicaSetList" },
  services: { label: "Services", apiVersion: "v1", listKind: "ServiceList" },
  endpointslices: { label: "EndpointSlices", apiVersion: "discovery.k8s.io/v1", listKind: "EndpointSliceList" },
});

function commandReadyCondition(resource) {
  const ready = resource.status?.conditions?.find(condition => condition.type === "Ready")?.status;
  return ready === "True" ? "True" : ready === "False" ? "False" : "Not reported";
}

function commandResourceRow(resourceKind, resource) {
  if (resourceKind === "pods") {
    return `${resource.metadata?.name ?? "Not reported"}\t${commandReadyCondition(resource)}\t${resource.status?.phase ?? "Not reported"}`;
  }
  if (resourceKind === "deployments" || resourceKind === "replicasets") {
    const ready = resource.status?.readyReplicas ?? "Not reported";
    const desired = resource.spec?.replicas ?? "Not reported";
    return `${resource.metadata?.name ?? "Not reported"}\t${ready}/${desired}`;
  }
  if (resourceKind === "services") {
    const selector = Object.entries(resource.spec?.selector || {}).map(([key, value]) => `${key}=${value}`).join(",") || "Not reported";
    const type = resource.spec?.type ?? "Not reported";
    return `${resource.metadata?.name ?? "Not reported"}\t${type}\t${selector}`;
  }
  const endpoints = (resource.endpoints || []).map(endpoint => {
    const target = endpoint.targetRef?.name || endpoint.addresses?.join(",") || "target not reported";
    const readiness = endpoint.conditions?.ready === true ? "ready" : endpoint.conditions?.ready === false ? "not ready" : "readiness not reported";
    return `${target} (${readiness})`;
  });
  return `${resource.metadata?.name ?? "Not reported"}\t${endpoints.length}\t${endpoints.join(", ") || "No endpoints reported"}`;
}

function commandTable(resourceKind, resources) {
  const headers = {
    pods: "NAME\tREADY\tSTATUS",
    deployments: "NAME\tREADY / DESIRED",
    replicasets: "NAME\tREADY / DESIRED",
    services: "NAME\tTYPE\tSELECTOR",
    endpointslices: "NAME\tENDPOINT COUNT\tOBSERVED TARGETS",
  };
  const rows = resources.map(resource => commandResourceRow(resourceKind, resource));
  return [`$ kubectl get ${resourceKind}`, headers[resourceKind], ...(rows.length ? rows : ["No resources reported in this snapshot."])].join("\n");
}

function yamlScalar(value) {
  if (typeof value === "string") return JSON.stringify(value);
  if (value === null || typeof value === "number" || typeof value === "boolean") return String(value);
  return "null";
}

function yamlIsBlock(value) {
  return Array.isArray(value) ? value.length > 0 : Boolean(value && typeof value === "object" && Object.keys(value).length > 0);
}

function yamlPair(key, value, indent, sequenceItem = false) {
  const pad = " ".repeat(indent);
  const prefix = `${pad}${sequenceItem ? "- " : ""}${JSON.stringify(key)}:`;
  if (!yamlIsBlock(value)) return `${prefix} ${Array.isArray(value) ? "[]" : value && typeof value === "object" ? "{}" : yamlScalar(value)}`;
  return `${prefix}\n${yamlLines(value, indent + (sequenceItem ? 4 : 2))}`;
}

function yamlLines(value, indent = 0) {
  const pad = " ".repeat(indent);
  if (Array.isArray(value)) {
    if (!value.length) return `${pad}[]`;
    return value.map(item => {
      if (item && typeof item === "object" && !Array.isArray(item)) {
        const entries = Object.entries(item).filter(([, child]) => child !== undefined);
        if (!entries.length) return `${pad}- {}`;
        return [yamlPair(entries[0][0], entries[0][1], indent, true), ...entries.slice(1).map(([key, child]) => yamlPair(key, child, indent + 2))].join("\n");
      }
      if (Array.isArray(item) && item.length) return `${pad}- ${JSON.stringify(item)}`;
      return `${pad}- ${item && typeof item === "object" ? "{}" : Array.isArray(item) ? "[]" : yamlScalar(item)}`;
    }).join("\n");
  }
  if (value && typeof value === "object") {
    const entries = Object.entries(value).filter(([, child]) => child !== undefined);
    return entries.length ? entries.map(([key, child]) => yamlPair(key, child, indent)).join("\n") : `${pad}{}`;
  }
  return `${pad}${yamlScalar(value)}`;
}

function describeObservedPod(pod) {
  const lines = [
    `Name: ${pod.metadata?.name ?? "Not reported"}`,
    `UID: ${pod.metadata?.uid ?? "Not reported"}`,
    `Node: ${pod.spec?.nodeName ?? "Not reported"}`,
    `Phase: ${pod.status?.phase ?? "Not reported"}`,
    `Ready: ${commandReadyCondition(pod)}`,
  ];
  if (pod.metadata?.namespace !== undefined) lines.splice(1, 0, `Namespace: ${pod.metadata.namespace}`);
  for (const container of pod.status?.containerStatuses || []) {
    lines.push(`Container ${container.name ?? "name not reported"} restart count: ${container.restartCount ?? "Not reported"}`);
  }
  return lines.join("\n");
}

class JobComponent extends LabComponent {
  setText(node, text) {
    if (node.textContent !== text) node.textContent = text;
  }

  connectedCallback() {
    super.connectedCallback();
    this.onMotionChange = () => { this.render(); };
    reducedMotion.addEventListener("change", this.onMotionChange);
  }

  disconnectedCallback() {
    reducedMotion.removeEventListener("change", this.onMotionChange);
    for (const animation of this.getAnimations({ subtree: true })) animation.cancel();
    super.disconnectedCallback();
  }

  react(element, kind) {
    if (reducedMotion.matches) return;
    const frames = kind === "enter"
      ? [{ opacity: 0, transform: "translateY(8px)" }, { opacity: 1, transform: "translateY(0)" }]
      : [{ opacity: .45, transform: "translateY(3px)" }, { opacity: 1, transform: "translateY(0)" }];
    element.animate(frames, { duration: kind === "enter" ? 320 : 260, easing: "cubic-bezier(.2,.8,.2,1)" });
  }

  cardFor(record) {
    const container = this.querySelector("[data-job-pods]");
    let card = [...container.children].find(child => child.dataset.uid === record.uid);
    if (card) return card;
    if (!container.querySelector("[data-uid]")) container.textContent = "";
    card = document.createElement("article");
    card.className = "k8s-pod k8s-job__pod";
    card.dataset.uid = record.uid;
    card.dataset.attempt = String(record.attempt);
    card.style.setProperty("--pod-hue", `var(--job-attempt-${record.attempt})`);
    const head = document.createElement("p");
    head.className = "k8s-pod__head";
    const badge = document.createElement("span");
    badge.className = "k8s-pod__badge";
    badge.setAttribute("aria-hidden", "true");
    badge.textContent = String(record.attempt);
    const name = document.createElement("strong");
    name.className = "k8s-pod__name";
    name.textContent = `Attempt ${record.attempt}`;
    head.append(badge, name);
    const chip = document.createElement("span");
    chip.className = "k8s-pod__lamp k8s-job__chip";
    chip.dataset.jobChip = "";
    const detail = document.createElement("span");
    detail.className = "k8s-scene__detail";
    detail.dataset.jobDetail = "";
    card.append(head, chip, detail);
    container.append(card);
    this.react(card, "enter");
    return card;
  }

  renderTimeline(records) {
    const store = this.store;
    const timeline = this.querySelector("[data-job-timeline]");
    timeline.hidden = !records.length;
    const rows = this.querySelector("[data-job-rows]");
    const range = Math.max(store.jobTime, 250);
    const position = at => `${at / range * 100}%`;
    rows.replaceChildren(...records.map(record => {
      const row = document.createElement("div");
      row.className = "k8s-job__row";
      row.dataset.attempt = String(record.attempt);
      row.style.setProperty("--pod-hue", `var(--job-attempt-${record.attempt})`);
      const label = document.createElement("span");
      label.className = "k8s-job__row-label";
      label.textContent = `Attempt ${record.attempt}`;
      const track = document.createElement("div");
      track.className = "k8s-job__track";
      track.setAttribute("role", "img");
      track.setAttribute("aria-label", record.changes.map(change =>
        `${change.phase} at ${(change.at / 1000).toFixed(2)} s`).join("; "));
      if (record.runningAt !== null) {
        const bar = document.createElement("span");
        bar.className = "k8s-job__run";
        bar.style.left = position(record.runningAt);
        bar.style.width = position((record.terminalAt ?? store.jobTime) - record.runningAt);
        track.append(bar);
      }
      for (const change of record.changes) {
        const mark = document.createElement("span");
        mark.className = "k8s-job__mark";
        mark.dataset.phase = change.phase;
        mark.dataset.observedAt = String(change.at);
        mark.title = `${change.phase} · ${(change.at / 1000).toFixed(2)} s`;
        mark.style.left = position(change.at);
        track.append(mark);
      }
      row.append(label, track);
      return row;
    }));
    const markers = this.querySelector("[data-job-markers]");
    markers.replaceChildren(...records.filter(record => record.terminalAt !== null).map(record => {
      const pill = document.createElement("span");
      pill.className = "k8s-job__marker";
      pill.dataset.attempt = String(record.attempt);
      pill.dataset.phase = record.phase;
      pill.dataset.observedAt = String(record.terminalAt);
      pill.style.setProperty("--pod-hue", `var(--job-attempt-${record.attempt})`);
      pill.textContent = `${(record.terminalAt / 1000).toFixed(2)} s · Attempt ${record.attempt} exit ${record.exitCode}`;
      return pill;
    }));
    this.querySelector("[data-job-time]").textContent = `${(store.jobTime / 1000).toFixed(2)} s · observed at clock steps`;
  }

  render() {
    if (this.disposed) return;
    const store = this.store;
    const snapshot = store.jobSnapshot;
    const model = snapshot?.models[0];
    if (!model || reducedMotion.matches) {
      for (const animation of this.getAnimations({ subtree: true })) animation.cancel();
    }
    const finished = ["Complete", "Failed"].includes(model?.status.phase);
    const records = [...(store.jobAttempts?.values() ?? [])];
    const failure = this.dataset.outcome === "failure";
    for (const button of this.buttons) {
      button.disabled = store.busy || !!store.cleanupReason || !store.article.connected
        || (button.dataset.operation === "start" && (!!store.lab || !!store.startBlockReason()))
        || (button.dataset.operation === "advance" && (!store.lab || finished));
      button.setAttribute("aria-disabled", String(button.disabled));
    }
    this.reason.textContent = store.cleanupReason || (store.lab ? "" : store.startBlockReason()) || store.message;
    this.reason.hidden = !this.reason.textContent;
    const last = store.jobLastChange;
    let caption = model ? "Waiting for the first Pod observation." : "Start the Job, then advance the clock.";
    if (last) caption = last.exitCode === null
      ? `Attempt ${last.attempt} is ${last.phase === "Unknown" ? "awaiting its phase" : last.phase}.`
      : `Attempt ${last.attempt} exited ${last.exitCode}; ${failure ? `${model.status.failed} failed` : `${model.status.succeeded}/${model.completions} succeeded`}.`;
    if (finished) caption += model.status.phase === "Complete" ? " Job complete." : " Retry limit reached.";
    if (this.output.textContent !== caption) this.output.textContent = caption;
    this.output.setAttribute("aria-label", "Markata Job model status");
    const count = this.querySelector("[data-job-count]");
    const value = model ? failure ? model.status.failed : model.status.succeeded : null;
    if (value !== this.countValue) {
      count.textContent = value === null ? "—" : String(value);
      if (this.countValue !== null && this.countValue !== undefined && value > this.countValue) this.react(count, "exit");
      this.countValue = value;
    }
    count.dataset.tone = failure ? "fail" : "ok";
    this.querySelector("[data-job-count-label]").textContent = failure
      ? `failed · backoffLimit ${this.dataset.backoffLimit}`
      : `of ${this.dataset.completions} succeeded`;
    const condition = this.querySelector("[data-job-condition]");
    condition.textContent = model?.status.phase ?? "Not started";
    condition.dataset.condition = model?.status.phase ?? "";
    const container = this.querySelector("[data-job-pods]");
    const uids = new Set(snapshot?.native.map(pod => pod.uid) ?? []);
    for (const card of container.querySelectorAll("[data-uid]")) if (!uids.has(card.dataset.uid)) card.remove();
    if (!uids.size) container.textContent = store.lab ? "Waiting for a Pod observation." : "Start to observe the first attempt.";
    for (const record of records.filter(record => uids.has(record.uid))) {
      const card = this.cardFor(record);
      const changed = card.dataset.phase !== record.phase;
      card.dataset.phase = record.phase;
      const chip = card.querySelector("[data-job-chip]");
      const text = record.exitCode === null ? record.phase === "Unknown" ? "Awaiting phase" : record.phase
        : `${record.phase} · exit ${record.exitCode}`;
      if (chip.textContent !== text) chip.textContent = text;
      card.querySelector("[data-job-detail]").textContent = record.phase === "Running"
        ? `${((store.jobTime - record.runningAt) / 1000).toFixed(2)} s observed running`
        : `${((record.terminalAt ?? record.firstAt) / 1000).toFixed(2)} s observed`;
      if (changed && record.exitCode !== null) this.react(chip, "exit");
    }
    this.renderTimeline(records);
    const history = this.querySelector("[data-job-history]");
    history.replaceChildren(...(store.jobHistory ?? []).map(text => {
      const item = document.createElement("li");
      item.textContent = text;
      return item;
    }));
  }
}

class VolumeComponent extends JobComponent {
  render() {
    if (this.disposed) return;
    const store = this.store, value = store.jobSnapshot, moment = this.dataset.moment;
    const claim = value?.claims[0], volume = value?.volumes[0];
    const hidden = moment === "binding" ? ["write", "advance", "replace", "second-writer"]
      : moment === "persistence" ? ["provision", "second-writer"] : ["provision", "replace"];
    for (const button of this.buttons) {
      const operation = button.dataset.operation;
      button.hidden = hidden.includes(operation);
      button.disabled = store.busy || !!store.cleanupReason || !!store.article.resetReason
        || (operation === "start" ? !!store.lab || !!store.startBlockReason()
          : operation === "reset" ? !store.lab : !store.lab || !store.canOperate(operation));
      button.setAttribute("aria-disabled", String(button.disabled));
      button.setAttribute("aria-describedby", this.reason.id);
    }
    this.reason.textContent = store.cleanupReason || (!store.lab ? store.startBlockReason() : "") || store.message
      || (!value ? "Start to observe the teaching model."
        : claim?.status.phase === "Pending" ? "Provision the class to bind this Pending claim."
          : !volume?.attachment ? "Write with Pod A to begin the actual image run."
            : !value.evidence.length ? "Advance 1 second until the Pod's exit and run evidence are observed."
              : moment === "persistence" && !value.evidence.some(item => item.operation === "read")
                ? "Replace Pod A; Pod B has a new UID and reads the same teaching volume." : "");
    this.reason.hidden = !this.reason.textContent;
    const read = value?.evidence.find(item => item.operation === "read");
    this.setText(this.output, value?.refusal ? "Second writer refused · ReadWriteOnce is already attached."
      : read ? "Pod B read the retained bytes · new UID, same volume and hash."
        : value?.evidence.length ? "Pod A wrote the teaching volume · actual run and exit observed."
          : claim ? `Markata claim ${claim.status.phase} · ${claim.status.reason}` : "Not started.");
    const cards = this.querySelector("[data-volume-cards]");
    const records = [
      ...(claim ? [{ key: `claim-${claim.identity}`, title: "Claim · Markata model", phase: claim.status.phase,
        detail: `${claim.capacity} bytes requested · ${claim.status.reason}` }] : []),
      ...(volume ? [{ key: volume.name, title: "Volume · Markata model", phase: volume.status.phase,
        detail: `${volume.bytes === null ? "Awaiting run evidence" : `${volume.bytes} / ${volume.capacity} bytes`} · Retain · ${volume.attachment ? "Attached" : "Detached"}` }] : []),
      ...(value?.native ?? []).map(pod => ({ key: pod.uid, title: `Pod ${read?.uid === pod.uid ? "B" : "A"} · native engine`,
        phase: pod.phase, detail: `${pod.uid}${pod.exitCode === null ? "" : ` · exit ${pod.exitCode}`}` })),
    ];
    for (const card of cards.querySelectorAll("[data-volume-key]")) if (!records.some(item => item.key === card.dataset.volumeKey)) card.remove();
    if (!records.length) cards.textContent = "Start to observe the teaching binder.";
    for (const record of records) {
      let card = [...cards.children].find(child => child.dataset.volumeKey === record.key);
      if (!card) {
        if (!cards.querySelector("[data-volume-key]")) cards.replaceChildren();
        card = document.createElement("div");
        card.className = "k8s-pod k8s-volume__card";
        card.dataset.volumeKey = record.key;
        const title = document.createElement("strong"), phase = document.createElement("span"), detail = document.createElement("span");
        phase.className = "k8s-pod__lamp";
        detail.className = "k8s-scene__detail";
        card.append(title, phase, detail);
        cards.append(card);
        this.react(card, "enter");
      }
      this.setText(card.children[0], record.title);
      const changed = card.dataset.phase !== record.phase;
      this.setText(card.children[1], record.phase);
      this.setText(card.children[2], record.detail);
      card.dataset.phase = record.phase;
      if (changed && ["Bound", "Succeeded"].includes(record.phase)) this.react(card, "exit");
    }
    const evidence = this.querySelector("[data-volume-evidence]");
    evidence.hidden = !value?.evidence.length;
    evidence.replaceChildren(...(value?.evidence ?? []).map(item => {
      const row = document.createElement("p");
      row.dataset.volumeSequence = String(item.sequence);
      const label = document.createElement("strong"), hash = document.createElement("code"), content = document.createElement("span");
      label.textContent = `Run #${item.sequence} · ${item.operation} · ${item.bytes} bytes`;
      hash.textContent = `SHA-256 ${item.hash}`;
      content.textContent = `${item.content} · Pod UID ${item.uid}`;
      row.append(label, hash, content);
      return row;
    }));
    this.querySelector("[data-volume-history]").replaceChildren(...store.jobHistory.map(text => {
      const entry = document.createElement("li"); entry.textContent = text; return entry;
    }));
  }
}

class CronJobComponent extends JobComponent {
  render() {
    if (this.disposed) return;
    const store = this.store;
    const value = store.jobSnapshot;
    const cron = value?.cronJobs[0];
    if (!cron || reducedMotion.matches) {
      for (const animation of this.getAnimations({ subtree: true })) animation.cancel();
    }
    const remaining = 120000 - (value?.elapsedMs ?? 0);
    for (const button of this.buttons) {
      const operation = button.dataset.operation;
      const step = operation === "advance-minute" ? (cron ? cron.nextRunMs - value.clockMs : Infinity) : 1000;
      button.disabled = store.busy || !!store.cleanupReason || !store.article.connected
        || (operation === "start" && (!!store.lab || !!store.startBlockReason()))
        || (operation !== "start" && operation !== "reset" && !store.lab)
        || (operation.startsWith("advance-") && step > remaining);
      button.setAttribute("aria-disabled", String(button.disabled));
      if (operation === "suspend") button.textContent = cron?.suspend ? "Resume" : "Suspend";
    }
    this.reason.textContent = store.cleanupReason || (store.lab ? "" : store.startBlockReason()) || store.message
      || (cron && remaining < 1000 ? "The 120-second simulated lifetime is used. Reset to begin again." : "");
    this.reason.hidden = !this.reason.textContent;
    const time = ms => new Date(ms).toISOString().slice(11, 19) + " UTC";
    this.setText(this.querySelector("[data-cron-clock]"), cron ? time(value.clockMs) : "Start to see the clock");
    this.setText(this.querySelector("[data-cron-next]"), cron ? time(cron.nextRunMs) : "Not started");
    const decision = cron?.decisions.at(-1);
    const caption = !cron ? "Start, then advance the engine clock."
      : cron.suspend ? "Markata model suspended. Due boundaries will not create Jobs."
      : decision ? `${time(decision.scheduledAtMs)} · ${decision.reason === "Created" ? "Markata Job created"
        : decision.reason === "SkippedForbid" ? "Skipped: a Markata Job is still active"
          : decision.reason === "RunLimit" ? "Skipped: generation run limit reached" : "Skipped while suspended"}.`
        : "Waiting for the first UTC minute boundary.";
    this.setText(this.output, caption);
    this.output.setAttribute("aria-label", "Markata CronJob model status");
    const count = this.querySelector("[data-cron-count]");
    const score = cron ? `${cron.status.created} created · ${cron.status.active} active · ${cron.status.successful} successful retained · `
      + `${cron.status.failed} failed retained · ${cron.status.skipped} skipped · ${cron.status.trimmed} trimmed`
      : "Start to observe registry Jobs.";
    if (count.textContent !== score) {
      this.setText(count, score);
      if (cron) this.react(count, "exit");
    }
    const tape = this.querySelector("[data-cron-schedule]");
    tape.hidden = !cron;
    tape.replaceChildren(...(cron?.decisions ?? []).map(item => {
      const mark = document.createElement("span");
      mark.dataset.reason = item.reason;
      mark.textContent = `${time(item.scheduledAtMs)} · ${item.reason === "SkippedForbid" ? "Skipped · Forbid" : item.reason}`;
      return mark;
    }));
    const container = this.querySelector("[data-cron-jobs]");
    const jobs = value?.models ?? [];
    const names = new Set(jobs.map(job => job.name));
    for (const card of container.querySelectorAll("[data-cron-job]")) if (!names.has(card.dataset.cronJob)) card.remove();
    if (!jobs.length) container.textContent = cron ? "No retained Markata Jobs." : "No live Jobs before Start.";
    for (const job of jobs) {
      let card = [...container.children].find(child => child.dataset.cronJob === job.name);
      if (!card) {
        if (!container.querySelector("[data-cron-job]")) container.replaceChildren();
        card = document.createElement("div");
        card.className = "k8s-pod k8s-job__pod k8s-cronjob__job";
        card.dataset.cronJob = job.name;
        const title = document.createElement("strong");
        title.textContent = `Job · ${time(job.scheduledAtMs)}`;
        const chip = document.createElement("span");
        chip.className = "k8s-pod__lamp k8s-job__chip";
        chip.dataset.cronPhase = "";
        const detail = document.createElement("span");
        detail.dataset.cronPod = "";
        card.append(title, chip, detail);
        container.append(card);
        this.react(card, "enter");
      }
      const phase = job.status.phase === "Complete" ? "Succeeded" : job.status.phase;
      const changed = card.dataset.phase !== phase;
      card.dataset.phase = phase;
      this.setText(card.querySelector("[data-cron-phase]"), `Markata Job · ${job.status.phase}`);
      const pods = value.native.filter(pod => pod.name.startsWith(`teaching-${job.name}-`));
      this.setText(card.querySelector("[data-cron-pod]"), pods.length
        ? pods.map(pod => `Native Pod · ${pod.phase}${pod.exitCode === null ? "" : ` · exit ${pod.exitCode}`}`).join("; ")
        : "Native Pod not observed yet.");
      if (changed && ["Complete", "Failed"].includes(job.status.phase)) this.react(card, "exit");
    }
    this.querySelector("[data-cron-history]").replaceChildren(...store.jobHistory.map(text => {
      const row = document.createElement("li");
      row.textContent = text;
      return row;
    }));
  }
}

class WorkspaceComponent extends HTMLElement {
  connectedCallback() {
    this.disposed = false;
    this.store = storeFor(this);
    this.store.views.add(this);
    for (const placeholder of this.querySelectorAll("span[data-control],span[data-command-run]")) {
      const button = document.createElement("button");
      button.type = "button";
      if (placeholder.dataset.op) button.dataset.op = placeholder.dataset.op;
      if (placeholder.hasAttribute("data-command-run")) button.dataset.commandRun = "";
      button.textContent = placeholder.textContent;
      placeholder.replaceWith(button);
    }
    this.editor = this.querySelector("[data-editor]");
    this.diagnostic = this.dataset.part === "map"
      ? this.querySelector("[data-map-diagnostic]")
      : this.querySelector("[data-diagnostic]");
    this.commandOutput = this.querySelector("[data-command-output]");
    this.terminalHint = this.querySelector("[data-terminal-hint]");
    this.terminalResizeObserver = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(() => this.updateTerminalHint());
    if (this.commandOutput) this.terminalResizeObserver?.observe(this.commandOutput);
    const staticNote = this.querySelector(".k8s-workspace__static-note");
    if (staticNote) staticNote.textContent = "Fixed input envelope: Deployment replicas 1–5; Service selector app web or missing.";
    if (this.diagnostic) this.diagnostic.id = `k8s-workspace-diagnostic-${++nextWorkspaceDiagnosticID}`;
    this.localDiagnostic = "";
    if (this.editor && this.diagnostic) this.editor.setAttribute("aria-describedby", this.diagnostic.id);
    this.store.workspaceApplied ||= Object.freeze({ replicas: 2, selector: "web" });
    this.store.workspaceEnabled = true;
    this.store.workspaceDraft ||= this.store.workspaceApplied;
    this.store.workspaceSubmitted ||= null;
    if (this.editor) {
      this.editor.disabled = false;
      this.editor.addEventListener("input", this);
    }
    this.querySelectorAll("button[data-op],button[data-command-run]").forEach(button => button.addEventListener("click", this));
    const commandInput = this.querySelector("[data-command-input]");
    if (commandInput) commandInput.disabled = false;
    const commandRun = this.querySelector("[data-command-run]");
    if (commandRun) commandRun.disabled = false;
    this.render();
  }

  disconnectedCallback() {
    this.terminalResizeObserver?.disconnect();
    this.editor?.removeEventListener("input", this);
    this.querySelectorAll("button[data-op],button[data-command-run]").forEach(button => button.removeEventListener("click", this));
    this.store?.views.delete(this);
  }

  handleEvent(event) {
    if (event.type === "input") {
      try {
        this.draft = parseWorkspaceYAML(this.editor.value);
        this.localDiagnostic = this.changedFieldCount() > 1
          ? "Apply one admitted field at a time. Restore one value before Apply."
          : "Draft accepted for the fixed fixture. Apply is still required.";
      } catch (error) {
        this.draft = null;
        this.localDiagnostic = error.message;
      }
      this.store.workspaceDraft = this.draft;
      this.store.notify();
      this.render();
      return;
    }
    if (event.currentTarget.matches("[data-command-run]")) {
      this.runCommand();
      return;
    }
    void this.runOperation(event.currentTarget.dataset.op, event.currentTarget.dataset.podName);
  }

  async runOperation(operation, podName) {
    const store = this.store;
    if (operation === "request") {
      if (!store.requestAdmission().allowed) return;
      return store.perform("request").then(() => this.render());
    }
    if (this.store.busy || this.store.batchRunning) return;
    if (operation === "start") return store.perform("start").then(() => this.render());
    if (operation === "reset") return store.perform("reset");
    if (operation === "apply" && !this.draft) return;
    if (operation === "apply" && this.changedFieldCount() !== 1) {
      this.localDiagnostic = "Apply one admitted field at a time.";
      this.render();
      return;
    }
    const deleteHadFocus = operation === "delete"
      && document.activeElement instanceof HTMLElement
      && this.contains(document.activeElement)
      && document.activeElement.matches('button[data-op="delete"]');
    this.localDiagnostic = "";
    store.busy = true;
    store.activeOperation = operation;
    const mutationGeneration = store.beginMutation();
    store.notify();
    if (deleteHadFocus) this.diagnostic?.focus();
    try {
      if (operation === "apply") {
        if (!store.lab) throw new Error("Start the cluster before Apply.");
        const draft = this.draft;
        const before = store.lab.resourceSnapshot("pods").map(pod => pod.metadata?.uid);
        const operationPromise = draft.replicas !== this.applied.replicas
          ? store.lab.scale(draft.replicas)
          : store.lab.setBroken(draft.selector === "missing");
        store.workspaceSubmitted = draft;
        store.notify();
        await operationPromise;
        await this.waitForObserved(draft, before);
        if (store.closed) return;
        store.workspaceApplied = draft;
        store.workspaceDraft = draft;
        store.appliedReplicas = draft.replicas;
        store.confirmMutation(mutationGeneration);
        store.message = "Applied configuration observed";
      } else if (operation === "delete") {
        if (!store.lab) throw new Error("Start the cluster before deleting a Pod.");
        const observed = store.lab.resourceSnapshot("pods");
        const victim = observed.find(pod => pod.metadata?.name === podName && pod.metadata?.uid);
        if (!victim) throw new Error("The selected Pod is no longer in the current observed snapshot.");
        const prior = observed.map(pod => pod.metadata.uid);
        await store.lab.deletePod(victim.metadata.name);
        await this.waitForReplacement(prior, victim.metadata.uid);
        await this.waitForObserved(store.workspaceApplied, prior);
        store.confirmMutation(mutationGeneration);
      }
    } catch (error) {
      if (store.closed) return;
      store.operationError = { operation, message: error.message };
      this.localDiagnostic = `Not confirmed: ${error.message}`;
    } finally {
      store.busy = false;
      store.activeOperation = null;
      store.notify();
      if (!store.closed) this.render();
    }
  }

  async waitForObserved(desired, previousUIDs) {
    const deadline = Date.now() + 15000;
    while (!this.store.closed && Date.now() < deadline) {
      const lab = this.store.lab;
      const state = lab?.state();
      const pods = lab?.resourceSnapshot("pods") || [];
      const readyCount = pods.filter(pod => pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True")).length;
      const deployment = (lab?.resourceSnapshot("deployments") || []).find(resource => resource.metadata?.name === "web");
      const service = (lab?.resourceSnapshot("services") || []).find(resource => resource.metadata?.name === "web");
      const endpointCount = (lab?.resourceSnapshot("endpointslices") || []).flatMap(slice => slice.endpoints || []).filter(endpoint => endpoint.conditions?.ready !== false).length;
      const podsSettled = pods.length === desired.replicas && pods.every(pod => pod.status?.phase === "Running");
      const podsReady = readyCount === desired.replicas;
      const deploymentReady = deployment?.spec?.replicas === desired.replicas && deployment?.status?.readyReplicas === desired.replicas;
      const endpointsSettled = desired.selector === "missing" ? endpointCount === 0 : endpointCount === readyCount;
      if (podsSettled && podsReady && deploymentReady && endpointsSettled
          && state?.ready && state.endpointSliceObserved
          && service?.spec?.selector?.app === desired.selector && state.selectorApp === desired.selector) return;
      await this.store.wait(100);
    }
    throw new Error("Apply was sent, but the expected Pod, Service, and EndpointSlice state did not converge before the deadline.");
  }

  async waitForReplacement(previousUIDs, deletedUID) {
    const deadline = Date.now() + 15000;
    while (!this.store.closed && Date.now() < deadline) {
      const pods = this.store.lab?.resourceSnapshot("pods") || [];
      const uids = pods.map(pod => pod.metadata?.uid);
      if (uids.length === previousUIDs.length && !uids.includes(deletedUID) && uids.some(uid => !previousUIDs.includes(uid))) return;
      await this.store.wait(100);
    }
    throw new Error("The engine has not reported a replacement Pod with a new UID.");
  }

  runCommand() {
    const input = this.querySelector("[data-command-input]").value.trim();
    const output = this.commandOutput;
    output.hidden = false;
    this.querySelector("[data-command-label]").hidden = false;
    const label = this.querySelector("[data-command-label]");
    const get = input.match(/^kubectl get (pods|deployments|replicasets|services|endpointslices)(?: -o (yaml|json))?$/);
    const describe = input.match(/^kubectl describe pod ([a-z0-9](?:[-a-z0-9.]*[a-z0-9])?)$/);
    if (!get && !describe) {
      label.textContent = "Unsupported simulated command";
      output.textContent = `Unsupported simulated kubectl command: ${input || "(empty)"}. Supported resources: pods, deployments, replicasets, services, endpointslices. Examples: kubectl get pods -o yaml; kubectl describe pod NAME.`;
      this.updateTerminalHint();
      return;
    }
    label.textContent = get?.[2]
      ? `Simulated ${get[2]} list envelope · observed ${get[1]}`
      : `Simulated output · ${input} · observed snapshots`;
    if (!this.store.lab) {
      output.textContent = `Cluster is not started; no observed resources are available for ${input}.`;
      this.updateTerminalHint();
      return;
    }
    if (get) {
      const [, resourceKind, format] = get;
      const resources = this.store.lab.resourceSnapshot(resourceKind);
      if (!Array.isArray(resources)) {
        output.textContent = `No ${workspaceCommandResources[resourceKind].label} snapshot is available.`;
        this.updateTerminalHint();
        return;
      }
      if (!format) output.textContent = commandTable(resourceKind, resources);
      else {
        const descriptor = workspaceCommandResources[resourceKind];
        const list = { apiVersion: descriptor.apiVersion, kind: descriptor.listKind, items: resources };
        output.textContent = format === "json"
          ? JSON.stringify(list, null, 2)
          : `# Formatting envelope only; items are observed snapshots.\n${yamlLines(list)}`;
      }
    } else {
      const pods = this.store.lab.resourceSnapshot("pods") || [];
      const pod = pods.find(resource => resource.metadata?.name === describe[1]);
      output.textContent = pod
        ? [`$ ${input}`, describeObservedPod(pod)].join("\n")
        : `Pod ${describe[1]} is not present in the current observed Pod snapshot.`;
    }
    this.updateTerminalHint();
  }

  updateTerminalHint() {
    if (!this.commandOutput || !this.terminalHint) return;
    this.terminalHint.hidden = this.commandOutput.hidden || this.commandOutput.scrollWidth <= this.commandOutput.clientWidth + 1;
  }

  get applied() { return this.store?.workspaceApplied; }
  set applied(value) { if (this.store) this.store.workspaceApplied = value; }
  get draft() { return this.store?.workspaceDraft; }
  set draft(value) { if (this.store) this.store.workspaceDraft = value; }

  workspaceYAML(config) {
    return `apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: ${config.replicas}\n---\napiVersion: v1\nkind: Service\nmetadata:\n  name: web\nspec:\n  selector:\n    app: ${config.selector}`;
  }

  changedFieldCount() {
    if (!this.draft || !this.applied) return 0;
    return Number(this.draft.replicas !== this.applied.replicas) + Number(this.draft.selector !== this.applied.selector);
  }

  render() {
    if (this.disposed || !this.store) return;
    if (this.dataset.part !== "all") {
      this.renderSplitPart();
      return;
    }
    const lab = this.store.lab;
    const busy = this.store.busy || this.store.batchRunning;
    const started = Boolean(lab);
    const cleanupBlocked = Boolean(this.store.cleanupReason || this.store.article.resetReason);
    const canApply = started && !busy && !cleanupBlocked && this.draft && this.changedFieldCount() === 1;
    if (this.editor && document.activeElement !== this.editor && this.draft) {
      let editorDraft;
      try { editorDraft = parseWorkspaceYAML(this.editor.value); } catch { /* Preserve invalid drafts until the author fixes or resets them. */ }
      if (!sameWorkspaceConfig(editorDraft, this.draft)) this.editor.value = this.workspaceYAML(this.draft);
    }
    this.querySelector('[data-op="start"]').hidden = started;
    this.querySelector('[data-op="start"]').disabled = started || busy;
    this.querySelector('[data-op="apply"]').disabled = !canApply;
    this.querySelector('[data-op="reset"]').disabled = !started || busy || Boolean(this.store.article.resetReason);
    const admission = this.store.requestAdmission();
    const request = this.querySelector('[data-op="request"]');
    request.disabled = !admission.allowed;

    const applied = this.applied;
    const draft = this.draft;
    const submitted = this.store.workspaceSubmitted;
    const configState = this.querySelector("[data-config-state]");
    if (!draft) {
      configState.textContent = `Draft rejected · applied: ${workspaceConfigText(applied)}.`;
      configState.dataset.state = "invalid";
    } else if (submitted && !sameWorkspaceConfig(submitted, applied)) {
      configState.textContent = `Apply pending · draft: ${workspaceConfigText(submitted)} · applied: ${workspaceConfigText(applied)}.`;
      configState.dataset.state = "submitted";
    } else if (sameWorkspaceConfig(draft, applied)) {
      configState.textContent = `Applied · ${workspaceConfigText(applied)}.`;
      configState.dataset.state = "applied";
    } else {
      configState.textContent = `Draft: ${workspaceConfigText(draft)}. Applied: ${workspaceConfigText(applied)}.`;
      configState.dataset.state = "draft";
    }

    const pods = (lab?.resourceSnapshot("pods") || []).slice()
      .sort((left, right) => compareWorkspaceNames(left.metadata?.name || "", right.metadata?.name || ""));
    const deployments = lab?.resourceSnapshot("deployments") || [];
    const replicaSets = lab?.resourceSnapshot("replicasets") || [];
    const services = lab?.resourceSnapshot("services") || [];
    const slices = lab?.resourceSnapshot("endpointslices") || [];
    const deployment = deployments.find(resource => resource.metadata?.name === "web");
    const replicaSet = replicaSets.find(resource => resource.metadata?.name?.startsWith("web-")) || replicaSets[0];
    const service = services.find(resource => resource.metadata?.name === "web");
    const readyCount = pods.filter(pod => pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True")).length;
    const endpoints = slices.flatMap(slice => (slice.endpoints || []).map(endpoint => ({ slice, endpoint })))
      .filter(({ endpoint }) => endpoint.conditions?.ready !== false)
      .sort((left, right) => compareWorkspaceNames(workspaceEndpointName(left.endpoint), workspaceEndpointName(right.endpoint)));
    let sharedDiagnostic;
    if (!lab) {
      sharedDiagnostic = "Cluster stopped. No live observations.";
    } else {
      if (busy) {
        const operation = this.store.activeOperation === "apply" ? "Applying the submitted YAML"
          : this.store.activeOperation === "delete" ? "Replacing a deleted Pod"
            : `Running ${this.store.activeOperation || "a cluster operation"}`;
        sharedDiagnostic = `${operation}. Waiting for observed state.`;
      } else {
        sharedDiagnostic = "Observed state is current.";
      }
    }
    const statusText = this.localDiagnostic ? `${sharedDiagnostic} ${this.localDiagnostic}` : sharedDiagnostic;
    for (const diagnostic of this.querySelectorAll("[data-diagnostic], [data-map-diagnostic]")) {
      diagnostic.textContent = diagnostic === this.diagnostic ? statusText : sharedDiagnostic;
    }
    this.querySelector("[data-deployment-state]").textContent = deployment
      ? `${deployment.status?.readyReplicas ?? 0} ready / ${deployment.spec?.replicas ?? "?"} desired`
      : started ? "Deployment not observed" : "Not observed";
    this.querySelector("[data-replicaset-name]").textContent = replicaSet?.metadata?.name || (started ? "ReplicaSet not observed" : "Not observed");
    this.querySelector("[data-replicaset-state]").textContent = replicaSet
      ? `${replicaSet.status?.readyReplicas ?? 0} ready / ${replicaSet.spec?.replicas ?? "?"} desired`
      : "Awaiting controller snapshot";
    this.querySelector("[data-pod-count]").textContent = `${pods.length} observed, ${readyCount} ready`;
    this.querySelector("[data-service-selector]").textContent = service?.spec?.selector?.app ?? (started ? "Service not observed" : "Not observed");
    const endpointCount = this.querySelector("[data-endpoint-count]");
    endpointCount.textContent = slices.length
      ? `${endpoints.length} ready endpoint${endpoints.length === 1 ? "" : "s"}`
      : started ? "EndpointSlice not observed" : "Not observed";
    const list = this.querySelector("[data-observed-pods]");
    list.replaceChildren();
    if (!pods.length) {
      const empty = document.createElement("p");
      empty.className = "k8s-workspace__empty";
      empty.textContent = started ? "Waiting for Pod snapshots." : "No Pod snapshots yet.";
      list.append(empty);
    }
    for (const pod of pods) {
      const item = document.createElement("article");
      item.className = "k8s-workspace__pod";
      const name = document.createElement("code");
      name.className = "k8s-workspace__pod-name";
      name.textContent = pod.metadata?.name || "Pod name not reported";
      const state = document.createElement("span");
      const ready = pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True") ?? false;
      state.className = "k8s-workspace__pod-state";
      state.dataset.ready = String(ready);
      state.textContent = `${pod.status?.phase ?? "Unknown"}, ${ready ? "Ready" : "Not ready"}`;
      const remove = document.createElement("button");
      remove.type = "button";
      remove.dataset.op = "delete";
      remove.dataset.podName = pod.metadata?.name || "";
      remove.disabled = busy || cleanupBlocked || !pod.metadata?.uid;
      remove.setAttribute("aria-label", `Delete observed Pod ${pod.metadata?.name || "with unreported name"}`);
      remove.textContent = "Delete";
      remove.addEventListener("click", this);
      item.append(name, state, remove);
      list.append(item);
    }
    const endpointTargets = this.querySelector("[data-endpoint-targets]");
    endpointTargets.replaceChildren();
    if (!slices.length) {
      const empty = document.createElement("p");
      empty.className = "k8s-workspace__empty";
      empty.textContent = started ? "Waiting for EndpointSlice snapshots." : "No EndpointSlice snapshots yet.";
      endpointTargets.append(empty);
    } else if (!endpoints.length) {
      const empty = document.createElement("p");
      empty.className = "k8s-workspace__empty";
      empty.textContent = "No ready endpoints observed.";
      endpointTargets.append(empty);
    } else {
      for (const { endpoint } of endpoints) {
        const target = document.createElement("span");
        target.className = "k8s-workspace__endpoint";
        target.textContent = workspaceEndpointName(endpoint);
        endpointTargets.append(target);
      }
    }
    const requestResult = this.querySelector("[data-request-result]");
    requestResult.textContent = this.store.requestPending
      ? "Sending request; using current observed routing…"
      : this.store.lastAttempt?.result || "No request sent";
    requestResult.dataset.state = this.store.requestPending ? "pending" : this.store.lastAttempt?.state || "unsent";
    this.querySelector("[data-observed-summary]").textContent = lab
      ? "Observed by the shared simulated cluster."
      : "The map updates after Start.";
    const inspector = this.querySelector("[data-resource-inspector]");
    if (inspector) inspector.textContent = lab ? JSON.stringify(Object.fromEntries(["deployments", "replicasets", "pods", "services", "endpointslices"].map(kind => [kind, lab.resourceSnapshot(kind)])), null, 2) : "No observed resources.";
    this.querySelector("[data-command-run]").disabled = !started;
    if (this.draft) this.editor.setAttribute("aria-invalid", "false");
    else this.editor.setAttribute("aria-invalid", "true");
  }

  renderSplitPart() {
    const lab = this.store.lab;
    const busy = this.store.busy || this.store.batchRunning;
    const started = Boolean(lab);
    const cleanupBlocked = Boolean(this.store.cleanupReason || this.store.article.resetReason);
    const sharedDiagnostic = !lab
      ? "Cluster stopped. No live observations."
      : busy
        ? `${this.store.activeOperation === "apply" ? "Applying the submitted YAML" : this.store.activeOperation === "delete" ? "Replacing a deleted Pod" : `Running ${this.store.activeOperation || "a cluster operation"}`}. Waiting for observed state.`
        : "Observed state is current.";
    if (this.diagnostic) {
      const componentStatus = this.dataset.part === "editor"
        ? !lab ? "Cluster stopped. Start the cluster before Apply."
          : busy ? "Apply is waiting for observed reconciliation."
            : "Cluster running. Draft and Apply state are shown above."
        : this.dataset.part === "terminal" && lab
          ? "Commands read the shared observed resource snapshots."
          : sharedDiagnostic;
      this.diagnostic.textContent = this.localDiagnostic
        ? `${componentStatus} ${this.localDiagnostic}`
        : componentStatus;
    }

    if (this.dataset.part === "editor") {
      const canApply = started && !busy && !cleanupBlocked && this.draft && this.changedFieldCount() === 1;
      if (this.editor && document.activeElement !== this.editor && this.draft) {
        let editorDraft;
        try { editorDraft = parseWorkspaceYAML(this.editor.value); } catch { /* Preserve invalid drafts until the author fixes or resets them. */ }
        if (!sameWorkspaceConfig(editorDraft, this.draft)) this.editor.value = this.workspaceYAML(this.draft);
      }
      const configState = this.querySelector("[data-config-state]");
      if (configState) {
        const applied = this.applied;
        const draft = this.draft;
        const submitted = this.store.workspaceSubmitted;
        if (!draft) {
          configState.textContent = `Draft rejected · applied: ${workspaceConfigText(applied)}.`;
          configState.dataset.state = "invalid";
        } else if (submitted && !sameWorkspaceConfig(submitted, applied)) {
          configState.textContent = `Apply pending · draft: ${workspaceConfigText(submitted)} · applied: ${workspaceConfigText(applied)}.`;
          configState.dataset.state = "submitted";
        } else if (sameWorkspaceConfig(draft, applied)) {
          configState.textContent = `Applied · ${workspaceConfigText(applied)}.`;
          configState.dataset.state = "applied";
        } else {
          configState.textContent = `Draft: ${workspaceConfigText(draft)}. Applied: ${workspaceConfigText(applied)}.`;
          configState.dataset.state = "draft";
        }
      }
      const apply = this.querySelector('[data-op="apply"]');
      if (apply) apply.disabled = !canApply;
      if (this.editor) this.editor.setAttribute("aria-invalid", this.draft ? "false" : "true");
      return;
    }

    if (this.dataset.part === "terminal") {
      const commandRun = this.querySelector("[data-command-run]");
      if (commandRun) commandRun.disabled = !started;
      this.updateTerminalHint();
      return;
    }

    if (this.dataset.part !== "map") return;
    const q = selector => this.querySelector(selector);
    const text = (selector, value) => { const element = q(selector); if (element) element.textContent = value; };
    const start = q('[data-op="start"]');
    const reset = q('[data-op="reset"]');
    if (start) {
      start.hidden = started;
      start.disabled = started || busy;
    }
    if (reset) reset.disabled = !started || busy || Boolean(this.store.article.resetReason);
    const admission = this.store.requestAdmission();
    const request = q('[data-op="request"]');
    if (request) request.disabled = !admission.allowed;

    const pods = (lab?.resourceSnapshot("pods") || []).slice()
      .sort((left, right) => compareWorkspaceNames(left.metadata?.name || "", right.metadata?.name || ""));
    const deployments = lab?.resourceSnapshot("deployments") || [];
    const replicaSets = lab?.resourceSnapshot("replicasets") || [];
    const services = lab?.resourceSnapshot("services") || [];
    const slices = lab?.resourceSnapshot("endpointslices") || [];
    const deployment = deployments.find(resource => resource.metadata?.name === "web");
    const replicaSet = replicaSets.find(resource => resource.metadata?.name?.startsWith("web-")) || replicaSets[0];
    const service = services.find(resource => resource.metadata?.name === "web");
    const readyCount = pods.filter(pod => pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True")).length;
    const endpoints = slices.flatMap(slice => (slice.endpoints || []).map(endpoint => ({ slice, endpoint })))
      .filter(({ endpoint }) => endpoint.conditions?.ready !== false)
      .sort((left, right) => compareWorkspaceNames(workspaceEndpointName(left.endpoint), workspaceEndpointName(right.endpoint)));
    text("[data-deployment-state]", deployment
      ? `${deployment.status?.readyReplicas ?? 0} ready / ${deployment.spec?.replicas ?? "?"} desired`
      : started ? "Deployment not observed" : "Not observed");
    text("[data-replicaset-name]", replicaSet?.metadata?.name || (started ? "ReplicaSet not observed" : "Not observed"));
    text("[data-replicaset-state]", replicaSet
      ? `${replicaSet.status?.readyReplicas ?? 0} ready / ${replicaSet.spec?.replicas ?? "?"} desired`
      : "Awaiting controller snapshot");
    text("[data-pod-count]", `${pods.length} observed, ${readyCount} ready`);
    text("[data-service-selector]", service?.spec?.selector?.app ?? (started ? "Service not observed" : "Not observed"));
    text("[data-endpoint-count]", slices.length
      ? `${endpoints.length} ready endpoint${endpoints.length === 1 ? "" : "s"}`
      : started ? "EndpointSlice not observed" : "Not observed");

    const list = q("[data-observed-pods]");
    if (list) {
      list.replaceChildren();
      if (!pods.length) {
        const empty = document.createElement("p");
        empty.className = "k8s-workspace__empty";
        empty.textContent = started ? "Waiting for Pod snapshots." : "No Pod snapshots yet.";
        list.append(empty);
      }
      for (const pod of pods) {
        const item = document.createElement("article");
        item.className = "k8s-workspace__pod";
        const name = document.createElement("code");
        name.className = "k8s-workspace__pod-name";
        name.textContent = pod.metadata?.name || "Pod name not reported";
        const state = document.createElement("span");
        const ready = pod.status?.conditions?.some(condition => condition.type === "Ready" && condition.status === "True") ?? false;
        state.className = "k8s-workspace__pod-state";
        state.dataset.ready = String(ready);
        state.textContent = `${pod.status?.phase ?? "Unknown"}, ${ready ? "Ready" : "Not ready"}`;
        const remove = document.createElement("button");
        remove.type = "button";
        remove.dataset.op = "delete";
        remove.dataset.podName = pod.metadata?.name || "";
        remove.disabled = busy || cleanupBlocked || !pod.metadata?.uid;
        remove.setAttribute("aria-label", `Delete observed Pod ${pod.metadata?.name || "with unreported name"}`);
        remove.textContent = "Delete";
        remove.addEventListener("click", this);
        item.append(name, state, remove);
        list.append(item);
      }
    }

    const endpointTargets = q("[data-endpoint-targets]");
    if (endpointTargets) {
      endpointTargets.replaceChildren();
      if (!slices.length) {
        const empty = document.createElement("p");
        empty.className = "k8s-workspace__empty";
        empty.textContent = started ? "Waiting for EndpointSlice snapshots." : "No EndpointSlice snapshots yet.";
        endpointTargets.append(empty);
      } else if (!endpoints.length) {
        const empty = document.createElement("p");
        empty.className = "k8s-workspace__empty";
        empty.textContent = "No ready endpoints observed.";
        endpointTargets.append(empty);
      } else {
        for (const { endpoint } of endpoints) {
          const target = document.createElement("span");
          target.className = "k8s-workspace__endpoint";
          target.textContent = workspaceEndpointName(endpoint);
          endpointTargets.append(target);
        }
      }
    }
    const requestResult = q("[data-request-result]");
    if (requestResult) {
      requestResult.textContent = this.store.requestPending
        ? "Sending request; using current observed routing…"
        : this.store.lastAttempt?.result || "No request sent";
      requestResult.dataset.state = this.store.requestPending ? "pending" : this.store.lastAttempt?.state || "unsent";
    }
    text("[data-observed-summary]", lab ? "Observed by the shared simulated cluster." : "The map updates after Start.");
    const inspector = q("[data-resource-inspector]");
    if (inspector) inspector.textContent = lab
      ? JSON.stringify(Object.fromEntries(["deployments", "replicasets", "pods", "services", "endpointslices"].map(kind => [kind, lab.resourceSnapshot(kind)])), null, 2)
      : "No observed resources.";
  }
}
class TrafficComponent extends LabComponent {
  connectedCallback() {
    this.disposed = false;
    this.store = storeFor(this);
    this.article = articleStoreFor(this);
    this.store.views.add(this);
    for (const placeholder of this.querySelectorAll("span[data-traffic]")) {
      const button = document.createElement("button");
      button.type = "button";
      button.dataset.traffic = placeholder.dataset.traffic;
      button.textContent = placeholder.textContent;
      for (const attribute of placeholder.attributes) {
        if (attribute.name.startsWith("aria-")) button.setAttribute(attribute.name, attribute.value);
      }
      placeholder.replaceWith(button);
    }
    this.oneButton = this.querySelector('[data-traffic="one"]');
    this.sixButton = this.querySelector('[data-traffic="six"]');
    this.resetButton = this.querySelector('[data-traffic="reset"]');
    this.reason = this.querySelector("[data-traffic-reason]");
    this.status = this.querySelector("[data-traffic-status]");
    this.history = this.querySelector("[data-traffic-history]");
    this.querySelector("[data-traffic-fallback]").hidden = true;
    if (!this.reason.id) this.reason.id = `markata-k8s-traffic-reason-${++nextReasonId}`;
    for (const button of [this.oneButton, this.sixButton, this.resetButton]) {
      button.setAttribute("aria-describedby", this.reason.id);
      button.addEventListener("click", this);
    }
    this.status.tabIndex = -1;
    this.render();
  }

  disconnectedCallback() {
    for (const button of [this.oneButton, this.sixButton, this.resetButton]) {
      button?.removeEventListener("click", this);
    }
    this.store?.views.delete(this);
  }

  handleEvent(event) {
    const button = event.currentTarget;
    if (button.disabled || button.getAttribute("aria-disabled") === "true") return;
    if (button === this.oneButton) void this.sendOne();
    else if (button === this.sixButton) void this.sendSix();
    else void this.article.reset().catch(error => {
      const message = error instanceof Error ? error.message : String(error);
      this.store.operationError = { operation: "reset", message };
      this.store.notify();
    });
  }

  async sendOne() {
    const store = this.store;
    if (!store.requestAdmission().allowed) return;
    const previousAttempt = store.lastAttempt;
    await store.perform("request");
    this.recordAttempt(previousAttempt);
    store.notify();
  }

  async sendSix() {
    const store = this.store;
    if (store.batchRunning || !store.requestAdmission().allowed) return;
    store.requestHistory = [];
    store.requestSequence = 0;
    store.batchProgress = 0;
    store.batchRunning = true;
    store.operationError = null;
    store.notify();
    try {
      for (let index = 0; index < maxTrafficHistory; index++) {
        if (store.closed || !store.article.connected || store.article.resetPhase || store.cleanup || store.cleanupError !== null || !store.lab) break;
        store.batchProgress = index + 1;
        const previousAttempt = store.lastAttempt;
        store.batchRequestActive = true;
        try {
          await store.perform("request");
        } finally {
          store.batchRequestActive = false;
        }
        if (store.closed || !store.article.connected || store.article.resetPhase || store.cleanup || store.cleanupError !== null) break;
        if (!store.lastAttempt || store.lastAttempt === previousAttempt) break;
        this.recordAttempt(previousAttempt);
        store.notify();
        if (store.lastAttempt.state === "error") break;
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      store.operationError = { operation: "request-batch", message };
      store.message = `Request batch failed: ${message}`;
    } finally {
      store.batchRequestActive = false;
      store.batchRunning = false;
      store.batchProgress = 0;
      store.notify();
    }
  }

  recordAttempt(previousAttempt) {
    const store = this.store;
    if (!store.lastAttempt || store.lastAttempt === previousAttempt || store.closed) return;
    store.requestHistory = [
      ...store.requestHistory.slice(-(maxTrafficHistory - 1)),
      { ...store.lastAttempt, sequence: ++store.requestSequence },
    ];
  }

  render() {
    if (this.disposed || !this.isConnected || !this.store) return;
    const store = this.store;
    const admission = store.requestAdmission();
    const unavailable = !admission.allowed || store.batchRunning;
    this.oneButton.disabled = unavailable;
    this.sixButton.disabled = unavailable;
    this.oneButton.setAttribute("aria-disabled", String(unavailable));
    this.sixButton.setAttribute("aria-disabled", String(unavailable));
    this.oneButton.textContent = store.lastAttempt?.state === "error" ? "Retry one request" : "Send one request";
    const stores = [...this.article.stores.values()];
    const resetBlocked = store.batchRunning || this.article.resetPhase !== null || stores.some(item => item.busy || item.batchRunning);
    const hasCluster = stores.some(item => item.lab);
    const resetUnavailable = resetBlocked || !hasCluster;
    this.resetButton.disabled = resetUnavailable;
    this.resetButton.setAttribute("aria-disabled", String(resetUnavailable));
    this.reason.textContent = store.batchRunning ? "Six requests are running one at a time."
      : resetBlocked ? this.article.resetReason || "Wait for cluster activity to finish before resetting."
        : !admission.allowed ? admission.reason
          : !hasCluster ? "Start the cluster before resetting."
            : "The cluster is ready for one request or a sequential batch.";
    this.status.textContent = store.batchRunning
      ? `Sending request ${store.batchProgress} of ${maxTrafficHistory}…`
      : store.operationError?.operation === "request-batch" ? `Request batch failed: ${store.operationError.message}`
        : store.lastAttempt ? `Latest result: ${store.lastAttempt.result}`
          : "No live requests sent.";
    this.history.hidden = store.requestHistory.length === 0;
    this.history.replaceChildren(...store.requestHistory.map(entry => {
      const row = document.createElement("li");
      row.className = "k8s-traffic__entry";
      row.dataset.state = entry.state;
      const sequence = document.createElement("span");
      sequence.className = "k8s-traffic__sequence";
      sequence.textContent = `Request ${entry.sequence}`;
      const result = document.createElement("span");
      result.className = "k8s-traffic__result";
      result.textContent = entry.result;
      const snapshot = store.resourceSnapshots.pods || [];
      const identity = entry.servedBy && snapshot.find(pod =>
        pod.metadata?.uid === entry.servedBy.uid && pod.metadata?.name === entry.servedBy.name);
      const destination = document.createElement("span");
      destination.className = "k8s-traffic__destination";
      destination.textContent = identity ? `Answered by ${identity.metadata.name}` : "Answering Pod unknown";
      row.replaceChildren(sequence, result, destination);
      return row;
    }));
  }
}

class ReadinessComponent extends HTMLElement {
  connectedCallback() {
    this.disposed = false;
    this.article = articleStoreFor(this);
    this.stores = new Map([
      [this.dataset.baseline, storeForCluster(this.article, this.dataset.baseline)],
      [this.dataset.probe, storeForCluster(this.article, this.dataset.probe)],
    ]);
    this.lanes = new Map([...this.querySelectorAll("[data-lane]")].map(lane => [lane.dataset.lane, lane]));
    this.descriptionPrefix = `k8s-readiness-${++nextReadinessDescriptionID}`;
    for (const placeholder of this.querySelectorAll("span[data-control]")) {
      const button = document.createElement("button");
      button.type = "button";
      button.dataset.operation = placeholder.dataset.operation;
      const lane = placeholder.closest("[data-lane]");
      if (lane) button.dataset.cluster = lane.dataset.cluster;
      for (const attribute of placeholder.attributes) {
        if (attribute.name.startsWith("aria-")) button.setAttribute(attribute.name, attribute.value);
      }
      button.textContent = placeholder.dataset.control;
      placeholder.replaceWith(button);
    }
    this.buttons = [...this.querySelectorAll("button[data-operation]")];
    for (const lane of this.lanes.values()) {
      for (const reason of lane.querySelectorAll("[data-action-reason]")) {
        reason.id = `${this.descriptionPrefix}-${lane.dataset.lane}-${reason.dataset.actionReason}-reason`;
      }
      const output = lane.querySelector("output");
      output.setAttribute("role", "status");
      output.setAttribute("aria-live", "polite");
      output.tabIndex = -1;
    }
    this.querySelector("[data-reset-reason]").id = `${this.descriptionPrefix}-reset-reason`;
    this.querySelector("[data-fallback]").hidden = true;
    for (const button of this.buttons) button.addEventListener("click", this);
    for (const store of this.stores.values()) store.views.add(this);
    this.render();
  }

  disconnectedCallback() {
    for (const button of this.buttons || []) button.removeEventListener("click", this);
    for (const store of this.stores?.values() || []) store.views.delete(this);
  }

  handleEvent(event) {
    const button = event.currentTarget;
    if (button.getAttribute("aria-disabled") === "true") {
      event.preventDefault();
      return;
    }
    const operation = button.dataset.operation;
    if (operation === "reset") {
      void this.article.reset().catch(console.error);
      return;
    }
    const store = this.stores.get(button.dataset.cluster);
    if (store) void store.perform(operation).catch(console.error);
  }

  render() {
    if (this.disposed) return;
    const resetGuidance = this.article.resetReason;
    let anyStarted = false;
    for (const lane of this.lanes.values()) {
      const store = this.stores.get(lane.dataset.cluster);
      const cleanupReason = store.cleanupReason;
      const state = store.observedState;
      const pod = cleanupReason ? null : store.pods[0];
      const started = Boolean(store.lab);
      anyStarted ||= started;
      const settled = Boolean(state?.ready && state.endpointSliceObserved && pod &&
        state.endpointCount === (pod.ready ? 1 : 0));
      const requestAdmission = store.requestAdmission();
      lane.dataset.state = store.busy || store.batchRunning ? "working"
        : cleanupReason || (!started && store.operationError?.operation === "start") ? "error"
          : !started ? "idle"
            : !settled ? "working"
              : state?.probeResponseStatus === 503 ? "probe-failing" : "ready";
      const laneStatus = lane.querySelector("[data-lane-status]");
      const laneStatusText = store.busy || store.batchRunning ? "Working"
        : cleanupReason ? store.cleanupError !== null ? "Cleanup incomplete" : "Closed"
          : !started ? store.operationError?.operation === "start" ? "Error" : "Not started"
            : !settled ? "Waiting"
              : state?.probeResponseStatus === 503 ? "Not Ready" : "Ready";
      laneStatus.textContent = laneStatusText;
      laneStatus.dataset.state = laneStatusText.toLowerCase().replaceAll(" ", "-");
      lane.querySelector("[data-pod]").textContent = pod?.name ?? "Not observed";
      lane.querySelector("[data-phase]").textContent = pod?.phase ?? "Not observed";
      const uid = lane.querySelector("[data-uid]");
      uid.textContent = pod?.uid ?? "Not observed";
      const uidContinuity = lane.querySelector("[data-uid-continuity]");
      if (pod?.uid) {
        const unchanged = store.initialPodUID === pod.uid;
        uid.dataset.unchanged = String(unchanged);
        uidContinuity.hidden = !unchanged;
        uidContinuity.textContent = unchanged ? "UID unchanged within this cluster." : "";
      } else {
        delete uid.dataset.unchanged;
        uidContinuity.hidden = true;
        uidContinuity.textContent = "";
      }
      lane.querySelector("[data-restarts]").textContent = pod?.restartCount ?? "Not observed";
      lane.querySelector("[data-probe]").textContent = cleanupReason ? "Not observed" : `HTTP ${state?.probeResponseStatus ?? 200}`;
      lane.querySelector("[data-ready]").textContent = pod ? String(pod.ready) : "Not observed";
      lane.querySelector("[data-count]").textContent = state?.endpointSliceObserved ? String(state.endpointCount) : "Not observed";
      lane.querySelector("[data-summary-ready]").textContent = pod ? String(pod.ready) : "Not observed";
      lane.querySelector("[data-summary-count]").textContent = state?.endpointSliceObserved ? String(state.endpointCount) : "Not observed";
      lane.querySelector("[data-summary-restarts]").textContent = pod?.restartCount ?? "Not observed";
      const summaryContinuity = lane.querySelector("[data-summary-continuity]");
      summaryContinuity.hidden = !pod?.uid || store.initialPodUID !== pod.uid;
      summaryContinuity.textContent = summaryContinuity.hidden ? "" : "Pod UID unchanged within this cluster.";
      const attempt = store.requestPending
        ? { result: "Sending request…", state: "pending" }
        : store.lastAttempt || { result: "Not sent", state: "unsent" };
      const result = attempt.result;
      const summaryResult = lane.querySelector("[data-summary-result]");
      summaryResult.textContent = result.includes("ECONNREFUSED") ? "Connection refused" : result;
      summaryResult.title = result;
      summaryResult.setAttribute("aria-label", result);
      summaryResult.dataset.state = attempt.state;
      const resultCell = lane.querySelector(".k8s-readiness__summary [data-result]");
      resultCell.hidden = !result.includes("ECONNREFUSED");
      resultCell.textContent = result.includes("ECONNREFUSED") ? "(ECONNREFUSED)" : "";
      resultCell.dataset.state = attempt.state;

      const start = lane.querySelector('button[data-operation="start"]');
      const startHadFocus = document.activeElement === start;
      start.hidden = started;
      start.disabled = false;
      const startReason = started ? "" : store.startBlockReason();
      start.setAttribute("aria-disabled", String(store.busy || store.batchRunning || store.closed || started || Boolean(startReason)));
      const requestButton = lane.querySelector('button[data-operation="request"]');
      requestButton.disabled = false;
      requestButton.setAttribute("aria-disabled", String(!requestAdmission.allowed));
      const fail = lane.querySelector('button[data-operation="fail-readiness"]');
      const restore = lane.querySelector('button[data-operation="restore-readiness"]');
      const focusedProbeAction = [fail, restore].find(button => button && document.activeElement === button);
      if (fail && restore) {
        const responseStatus = state?.probeResponseStatus ?? 200;
        const actionInProgress = store.busy && store.activeOperation === "fail-readiness" ? "fail-readiness"
          : store.busy && store.activeOperation === "restore-readiness" ? "restore-readiness"
            : null;
        fail.hidden = actionInProgress === "fail-readiness" ? false
          : actionInProgress === "restore-readiness" ? true
            : responseStatus !== 200;
        restore.hidden = actionInProgress === "restore-readiness" ? false
          : actionInProgress === "fail-readiness" ? true
            : responseStatus !== 503;
        fail.closest("[data-control-group]").hidden = fail.hidden;
        restore.closest("[data-control-group]").hidden = restore.hidden;
        const probeActionBlocked = store.busy || store.batchRunning || store.closed || !started || !settled || Boolean(resetGuidance);
        fail.setAttribute("aria-disabled", String(probeActionBlocked || responseStatus === 503));
        restore.setAttribute("aria-disabled", String(probeActionBlocked || responseStatus === 200));
      }
      for (const button of lane.querySelectorAll("button[data-operation]")) {
        const operation = button.dataset.operation;
        const reason = [...lane.querySelectorAll("[data-action-reason]")].find(node => node.dataset.actionReason === operation);
        if (!reason) continue;
        const unavailable = !button.hidden && button.getAttribute("aria-disabled") === "true";
        const reasonText = unavailable ? this.actionReason(operation, store, state, started, settled, requestAdmission) : "";
        reason.textContent = reasonText;
        reason.hidden = !reasonText;
        if (reasonText) button.setAttribute("aria-describedby", reason.id);
        else button.removeAttribute("aria-describedby");
      }
      if ((startHadFocus && started) || (focusedProbeAction && focusedProbeAction.hidden)) lane.querySelector("output").focus();

      // Keep the polite status stable during convergence. Announce the captured
      // state only after the action settles, so intermediate informer updates
      // do not sound like extra events.
      {
        const output = lane.querySelector("output");
        let status;
        if (store.activeOperation === "reset") status = resetGuidance || cleanupReason;
        else if (store.busy || store.batchRunning) status = "Working…";
        else if (store.operationError) {
          const label = store.operationError.operation === "start" ? "Cluster start failed"
            : store.operationError.operation === "request" ? "Request failed"
              : store.operationError.operation === "reset" ? "Reset failed"
                : "Lab action failed";
          status = store.operationError.operation === "request"
            ? "Request failed."
            : `${label}: ${store.operationError.message}`;
        }
        else if (cleanupReason) status = cleanupReason;
        else if (startReason) status = startReason;
        else if (!started) status = store.message === "Cluster reset" ? "Cluster reset. Start this cluster again to begin." : "Cluster has not been started.";
        else if (!settled) status = "Waiting for Pod and EndpointSlice state to settle.";
        else if (store.message === "Request complete") status = "Request complete.";
        else if (store.message === "Readiness probe failed" || store.message === "Readiness probe restored") status = "Readiness changed.";
        else status = "Cluster started. Pod and EndpointSlice observations are available above.";
        if (output.textContent !== status) output.textContent = status;
        output.dataset.resultState = "neutral";
      }
    }
    const baseline = this.stores.get(this.dataset.baseline);
    const probe = this.stores.get(this.dataset.probe);
    const probeState = probe.observedState;
    const probePod = probe.pods[0];
    const comparisonStatus = this.querySelector("[data-comparison-status]");
    let comparisonText;
    const cleanupGuidance = resetGuidance || baseline.cleanupReason || probe.cleanupReason;
    if (cleanupGuidance) {
      comparisonText = cleanupGuidance;
    } else if (!baseline.lab || !probe.lab) {
      comparisonText = !baseline.lab && !probe.lab
        ? "Start each cluster to compare readiness."
        : "Start the other cluster to compare both lanes.";
    } else if (!probeState?.ready || !probeState.endpointSliceObserved || !probePod) {
      comparisonText = "Waiting for the Probe lane Pod and EndpointSlice observations.";
    } else if (probeState.probeResponseStatus === 503 && !probePod.ready && probeState.endpointCount === 0) {
      comparisonText = "Probe lane not Ready: configured readiness response HTTP 503; 0 ready endpoints.";
    } else if (probeState.probeResponseStatus === 200 && probePod.ready && probeState.endpointCount === 1) {
      comparisonText = "Probe lane Ready: configured readiness response HTTP 200; 1 ready endpoint.";
    } else {
      comparisonText = "Probe lane observations are still converging.";
    }
    comparisonStatus.textContent = comparisonText;
    const comparison = comparisonStatus.closest(".k8s-readiness__comparison");
    comparison.dataset.state = cleanupGuidance ? "waiting"
      : !baseline.lab && !probe.lab ? "idle"
      : !baseline.lab || !probe.lab ? "waiting"
        : !probeState?.ready || !probeState.endpointSliceObserved || !probePod ? "waiting"
        : probeState.probeResponseStatus === 503 && !probePod.ready && probeState.endpointCount === 0 ? "probe-failing"
          : probeState.probeResponseStatus === 200 && probePod.ready && probeState.endpointCount === 1 ? "ready"
            : "waiting";
    const reset = this.querySelector('button[data-operation="reset"]');
    reset.disabled = false;
    const resetTools = this.querySelector("[data-reset-tools]");
    const resetHadFocus = document.activeElement === reset;
    const resetting = this.article.resetPhase === "working";
    const showReset = anyStarted || resetting;
    resetTools.dataset.available = String(showReset);
    resetTools.setAttribute("aria-hidden", String(!showReset));
    resetTools.inert = !showReset;
    const resetUnavailable = resetting || [...this.article.stores.values()].some(store => store.busy || store.batchRunning || store.closed);
    reset.setAttribute("aria-disabled", String(resetUnavailable));
    const resetReason = this.querySelector("[data-reset-reason]");
    resetReason.textContent = resetting ? resetGuidance : resetUnavailable ? "Wait for both clusters to finish before resetting." : "";
    resetReason.hidden = !resetUnavailable || !showReset;
    if (resetUnavailable) reset.setAttribute("aria-describedby", resetReason.id);
    else reset.removeAttribute("aria-describedby");
    if (resetHadFocus && !showReset) comparisonStatus.focus();
  }

  actionReason(operation, store, state, started, settled, requestAdmission) {
    if (store.closed) return "This cluster is closed. Reset both clusters to begin again.";
    if (this.article.resetReason) return this.article.resetReason;
    if (store.cleanupReason) return store.cleanupReason;
    if (store.batchRunning) return "A six-request transcript is in progress.";
    if (store.busy) return "Working. Wait for this cluster to finish.";
    if (operation === "start") return started ? "This cluster has already started." : store.startBlockReason();
    if (!started) return "Start this cluster first.";
    if (operation === "request") return requestAdmission.allowed ? "" : requestAdmission.reason;
    if (!settled) return "Waiting for Pod and EndpointSlice state to settle.";
    if (operation === "fail-readiness" && state?.probeResponseStatus === 503) return "The readiness response already returns HTTP 503.";
    if (operation === "restore-readiness" && state?.probeResponseStatus === 200) return "The readiness response already returns HTTP 200.";
    return "This action is not available in the current state.";
  }
}

// Scenes animate observed engine evidence. Every Pod step, wire, probe pulse,
// and packet starts from a timeline entry, probe result, or request record;
// motion only paces what already happened, and never runs ahead of it.
const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
const sceneDwellMs = 480;
// Only changes a reader can see consume a lifecycle hold, and each Pod (and
// the endpoint count) holds separately, so two Pods can change together.
function visibleChanges(previous, sample) {
  const keys = [];
  const before = new Map((previous?.pods ?? []).map(pod => [pod.uid, pod]));
  for (const pod of sample.pods) {
    const old = before.get(pod.uid);
    if (!old || old.node !== pod.node || old.phase !== pod.phase || old.ready !== pod.ready) keys.push(pod.uid);
  }
  if ((previous?.endpoints ?? null) !== sample.endpoints) keys.push("endpoints");
  return keys;
}
// Route scenes show observations this long after they arrive, so a probe
// pulse can land before the Ready change it caused.
const sceneLagMs = 300;
const tapeWindowMs = 20000;
const motion = Object.freeze({ gather: 140, toService: 380, toPod: 300, react: 80, back: 560, fall: 700, ring: 720, pulse: 280, wire: 520, twang: 620 });
const packetRadius = 5;
// Room above the chart rows for three rows of marker pills.
const tapeBand = 68;

const clamp01 = t => Math.min(1, Math.max(0, t));
const smootherstep = t => { t = clamp01(t); return t * t * t * (t * (t * 6 - 15) + 10); };
const cubicOut = t => 1 - (1 - clamp01(t)) ** 3;
// cubic-bezier(.45, 0, .2, 1) for wire draw-on, solved by bisection on x.
function drawOn(t) {
  t = clamp01(t);
  const bez = (u, a, b) => 3 * a * u * (1 - u) ** 2 + 3 * b * u * u * (1 - u) + u ** 3;
  let lo = 0, hi = 1;
  for (let i = 0; i < 18; i++) { const mid = (lo + hi) / 2; if (bez(mid, .45, .2) < t) lo = mid; else hi = mid; }
  return bez((lo + hi) / 2, 0, 1);
}
const lerp = (a, b, t) => ({ x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t });
function pathLength(points) {
  let length = 0;
  for (let i = 1; i < points.length; i++) length += Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
  return length;
}
// Position at a fraction of arc length. Callers choose the easing.
function at(points, t) {
  let distance = clamp01(t) * pathLength(points);
  for (let i = 1; i < points.length; i++) {
    const length = Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
    if (distance <= length || i === points.length - 1) return lerp(points[i - 1], points[i], length ? Math.min(1, distance / length) : 1);
    distance -= length;
  }
  return points.at(-1);
}
function slice(points, t) {
  const total = pathLength(points) * clamp01(t);
  const out = [points[0]];
  let walked = 0;
  for (let i = 1; i < points.length; i++) {
    const length = Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
    if (walked + length >= total) { out.push(lerp(points[i - 1], points[i], length ? (total - walked) / length : 1)); break; }
    out.push(points[i]);
    walked += length;
  }
  return out;
}
function bezier(a, c1, c2, b, steps = 22) {
  const out = [];
  for (let i = 0; i <= steps; i++) {
    const t = i / steps, u = 1 - t;
    out.push({ x: u ** 3 * a.x + 3 * u * u * t * c1.x + 3 * u * t * t * c2.x + t ** 3 * b.x, y: u ** 3 * a.y + 3 * u * u * t * c1.y + 3 * u * t * t * c2.y + t ** 3 * b.y });
  }
  return out;
}

const seconds = ms => `+${(ms / 1000).toFixed(2)} s`;
const plural = (count, word) => `${count} ${word}${count === 1 ? "" : "s"}`;
const isAnswer = record => record.outcome?.status >= 200 && record.outcome.status < 300;

// The time a result becomes visible: when its packet lands. Text, tape ticks,
// and tallies wait for it, so nothing names a Pod before the packet arrives.
function revealTime(record, animated) {
  if (record.resolvedAt === null) return Infinity;
  if (!animated) return record.resolvedAt;
  const decision = record.dispatchedAt + Math.max(motion.gather + motion.toService, record.resolvedAt - record.dispatchedAt);
  return isAnswer(record) && record.outcome.servedBy ? decision + motion.toPod : decision;
}

// Describe what changed between two observed samples, in reading order.
function observedChanges(previous, sample, name) {
  const changes = [];
  const before = new Map((previous?.pods ?? []).map(pod => [pod.uid, pod]));
  for (const pod of sample.pods) {
    const old = before.get(pod.uid);
    const label = name(pod);
    if (!old) changes.push({ pod: pod.uid, text: `${label} observed${pod.phase === "Unknown" ? ", no phase yet" : ""}` });
    if (pod.node && pod.node !== old?.node) changes.push({ pod: pod.uid, kind: "node", text: `${label} scheduled to ${pod.node}` });
    if (pod.phase !== "Unknown" && pod.phase !== old?.phase) changes.push({ pod: pod.uid, kind: "phase", text: `${label} phase ${pod.phase}` });
    if (old && pod.ready !== old.ready) changes.push({ pod: pod.uid, kind: "ready", ready: pod.ready, text: `${label} Ready ${pod.ready ? "True" : "False"}` });
    if (!old && pod.ready) changes.push({ pod: pod.uid, kind: "ready", ready: true, text: `${label} Ready True` });
    if (old?.restartCount != null && pod.restartCount !== old.restartCount) changes.push({ pod: pod.uid, text: `${label} restartCount ${pod.restartCount}` });
  }
  const now = new Set(sample.pods.map(pod => pod.uid));
  for (const old of before.values()) if (!now.has(old.uid)) changes.push({ pod: old.uid, text: `${name(old)} no longer observed` });
  if (sample.endpoints !== null && sample.endpoints !== (previous?.endpoints ?? null)) {
    changes.push({ kind: previous?.endpoints == null ? "initial-endpoints" : "endpoints", count: sample.endpoints, text: `EndpointSlice: ${plural(sample.endpoints, "ready endpoint")}` });
  }
  return changes;
}

// One cluster's stage: node lanes, Pods, wires, packets, probe pulses.
class SceneStage {
  constructor(host, root, store, options) {
    this.host = host;
    this.root = root;
    this.store = store;
    this.route = options.route;
    this.probeControls = options.probeControls;
    this.side = options.side ?? "";
    this.stage = root.querySelector("[data-stage]");
    for (const node of this.stage.querySelectorAll("[data-static]")) node.remove();
    this.dockLane = this.stage.querySelector("[data-dock]");
    this.dock = this.dockLane?.querySelector("[data-lane-pods]");
    this.lanes = [...this.stage.querySelectorAll("[data-node-slot]")];
    this.endpointCount = this.stage.querySelector("[data-endpoint-count]");
    this.endpointLabel = this.stage.querySelector("[data-endpoint-label]");
    this.pods = new Map();
    this.canvas = document.createElement("canvas");
    this.canvas.className = "k8s-scene__canvas";
    this.canvas.setAttribute("aria-hidden", "true");
    this.stage.append(this.canvas);
    if (this.route) this.actors = Object.fromEntries([...this.stage.querySelectorAll("[data-actor]")].map(node => [node.dataset.actor, node]));
    this.displayed = -1;
    this.displayedAt = -Infinity;
    this.generation = undefined;
    this.settleUntil = 0;
  }

  get motion() { return this.host.motion; }
  get lag() { return this.motion && this.host.visible ? sceneLagMs : 0; }

  label(uid) { return this.store.podLabels.get(uid) ?? "?"; }
  podName(pod) { return `Pod ${this.label(pod.uid)}`; }

  samples() { return this.store.timeline.filter(entry => entry.type === "observed"); }

  // Lifecycle steps hold so fast informer bursts stay readable; route scenes
  // trail observations by a fixed lag. Neither shows a step before it happened.
  currentSample(now) {
    const samples = this.samples();
    if (this.generation !== this.store.startedAt) {
      this.generation = this.store.startedAt;
      this.displayed = -1;
      this.displayedAt = -Infinity;
    }
    if (this.route) {
      let index = samples.length - 1;
      while (index >= 0 && samples[index].time > now - this.lag) index--;
      if (index < samples.length - 1 && !this.host.view.paused) this.host.wake(samples[index + 1].time + this.lag - now);
      this.displayed = index;
      return samples[index] ?? null;
    }
    if (!this.motion || !this.host.visible) {
      this.displayed = samples.length - 1;
      return samples.at(-1) ?? null;
    }
    if (this.displayed > samples.length - 1) this.displayed = samples.length - 1;
    this.heldAt ??= new Map();
    if (this.displayed < 0) this.heldAt.clear();
    let wait = Infinity;
    while (this.displayed < samples.length - 1) {
      const keys = visibleChanges(samples[this.displayed] ?? null, samples[this.displayed + 1]);
      const ready = Math.max(0, ...keys.map(key => sceneDwellMs - (now - (this.heldAt.get(key) ?? -Infinity))));
      if (ready > 0) { wait = ready; break; }
      this.displayed++;
      for (const key of keys) this.heldAt.set(key, now);
    }
    if (wait !== Infinity) this.host.wake(wait);
    return samples[this.displayed] ?? null;
  }

  // How long a Pod has been Running without Ready, from engine observation times.
  notReadyFor(uid, now) {
    const samples = this.samples().slice(0, this.displayed + 1);
    let since = null;
    for (const sample of samples) {
      const pod = sample.pods.find(item => item.uid === uid);
      if (pod?.phase === "Running" && !pod.ready) since ??= sample.time;
      else since = null;
    }
    return since === null ? null : Math.max(0, now - since);
  }

  // The answer the reader can see last: revealed when its packet landed.
  lastServed(now) {
    for (let i = this.store.traffic.records.length - 1; i >= 0; i--) {
      const record = this.store.traffic.records[i];
      if (revealTime(record, this.motion) <= now) return record;
    }
    return null;
  }

  render(now) {
    const store = this.store;
    const started = Boolean(store.lab) && !store.cleanupReason;
    const sample = started ? this.currentSample(now) : null;
    this.sample = sample;
    const pods = sample?.pods ?? [];
    const nodeNames = started ? store.nodeNames : [];
    const occupied = new Set(pods.map(pod => pod.node).filter(Boolean));
    this.lanes.forEach((lane, index) => {
      const name = nodeNames[index];
      const lost = Boolean(name && sample?.nodeLoss?.node === name && !sample.nodes?.some(node => node.name === name));
      lane.dataset.node = name ?? "";
      lane.dataset.lost = String(Boolean(lost));
      lane.hidden = Boolean(nodeNames.length) && !name;
      if (started) {
        if (occupied.has(name)) delete lane.dataset.empty;
        else lane.dataset.empty = "";
      }
      this.host.setText(lane.querySelector(".k8s-scene__node-name"), name ? (lost ? `${name} · lost · Node absent` : started && !occupied.has(name) ? `${name} · no Pods` : name) : "node");
    });
    if (this.dockLane && started) {
      if (pods.some(pod => !pod.node)) delete this.dockLane.dataset.empty;
      else this.dockLane.dataset.empty = "";
    }
    const input = this.host.probeInputAt(store, now);
    const failing = pods.filter(pod => input.all || input.pods.includes(pod.name)).map(pod => pod.name);
    const served = !this.motion ? this.lastServed(now) : null;
    const seen = new Set();
    let moved = false;
    for (const pod of pods) {
      seen.add(pod.uid);
      const card = this.podCard(pod);
      const listed = Boolean(sample.endpointUIDs?.includes(pod.uid));
      const probeFailing = failing.includes(pod.name);
      card.dataset.phase = pod.phase;
      card.dataset.ready = String(pod.ready);
      card.dataset.endpoint = String(listed);
      card.dataset.probeInput = probeFailing ? "503" : "200";
      card.dataset.served = String(Boolean(served && isAnswer(served) && served.outcome.servedBy?.uid === pod.uid));
      const phase = card.querySelector(".k8s-pod__phase");
      this.host.setText(phase, pod.phase === "Unknown" ? "No phase yet" : pod.phase);
      if (this.route) phase.hidden = pod.phase === "Running";
      const waited = pod.phase === "Running" && !pod.ready ? this.notReadyFor(pod.uid, now) : null;
      this.host.setText(card.querySelector(".k8s-pod__lamp-text"), pod.ready ? "Ready" : "Not Ready");
      const timer = card.querySelector(".k8s-pod__timer");
      timer.hidden = waited === null;
      this.host.setText(timer, waited === null ? "" : `${(waited / 1000).toFixed(1)} s`);
      if (waited !== null && !this.host.view.paused) this.host.wake(200);
      const button = card.querySelector("button");
      if (button) {
        const busy = store.busy || Boolean(this.host.article.resetPhase);
        const settled = pod.phase === "Running" && pod.ready === listed && pod.ready === !probeFailing;
        this.host.setText(button, probeFailing ? "Restore probe" : "Fail probe");
        button.dataset.operation = probeFailing ? "restore-readiness" : "fail-readiness";
        button.setAttribute("aria-label", `${probeFailing ? "Restore" : "Fail"} the readiness probe of ${this.podName(pod)}`);
        button.setAttribute("aria-disabled", String(busy || !settled || !store.startConverged || this.host.view.paused));
      }
      const target = pod.node ? this.lanes.find(lane => lane.dataset.node === pod.node)?.querySelector("[data-lane-pods]") : this.dock;
      if (target && card.parentElement !== target) moved = this.place(card, target) || moved;
      else if (!target && card.parentElement) { card.remove(); moved = true; }
    }
    for (const [uid, card] of this.pods) {
      if (seen.has(uid)) continue;
      card.remove();
      this.pods.delete(uid);
      moved = true;
    }
    const count = sample?.endpoints;
    if (this.endpointCount) {
      this.host.setText(this.endpointCount, count ?? "–");
      this.endpointCount.dataset.tone = count == null ? "neutral" : count === pods.length && count ? "ok" : "wait";
      this.host.setText(this.endpointLabel, count == null ? "endpoints not observed" : count === 1 ? "ready endpoint" : "ready endpoints");
    }
    if (moved) this.layoutStale = true;
  }

  podCard(pod) {
    let card = this.pods.get(pod.uid);
    if (card) return card;
    const label = this.label(pod.uid);
    const lampParts = `<span class="k8s-pod__lamp-text"></span><span class="k8s-pod__timer" hidden></span>`;
    card = document.createElement("article");
    card.className = `k8s-pod ${this.route ? "k8s-pod--compact" : "k8s-pod--large"}`;
    card.dataset.podUid = pod.uid;
    card.dataset.podLabel = label;
    card.title = pod.name;
    card.innerHTML = `<p class="k8s-pod__head"><span class="k8s-pod__badge" aria-hidden="true"></span> <span class="k8s-pod__name"></span>`
      + (this.route ? ` <span class="k8s-pod__phase"></span> <span class="k8s-pod__lamp">${lampParts}</span></p>`
        : `</p><ol class="k8s-pod__rail" aria-label="Phase and Ready condition"><li data-step="Pending">Pending</li><li data-step="Running">Running</li><li data-step="Ready" class="k8s-pod__lamp">${lampParts}</li></ol><span class="k8s-pod__phase" hidden></span>`);
    card.querySelector(".k8s-pod__badge").textContent = label;
    card.querySelector(".k8s-pod__name").textContent = `Pod ${label}`;
    if (this.probeControls) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "k8s-pod__probe";
      button.dataset.pod = pod.name;
      button.addEventListener("click", this.host);
      card.append(button);
    }
    this.pods.set(pod.uid, card);
    return card;
  }

  // Pods move to the node the scheduler chose; the move tweens from the old box.
  place(card, target) {
    const first = card.isConnected ? card.getBoundingClientRect() : null;
    target.append(card);
    if (!first || !this.motion || !this.host.visible) return true;
    const last = card.getBoundingClientRect();
    card.animate([
      { transform: `translate(${first.left - last.left}px, ${first.top - last.top}px)` },
      { transform: "translate(0, 0)" },
    ], { duration: 640, easing: "cubic-bezier(.22, 1, .36, 1)" });
    this.settleUntil = performance.now() + 680;
    return true;
  }

  layout() {
    const box = this.stage.getBoundingClientRect();
    if (!box.width) return;
    const ratio = window.devicePixelRatio || 1;
    const width = Math.round(box.width * ratio), height = Math.round(box.height * ratio);
    if (this.canvas.width !== width) this.canvas.width = width;
    if (this.canvas.height !== height) this.canvas.height = height;
    const rect = node => {
      const r = node.getBoundingClientRect();
      return { radius: parseFloat(getComputedStyle(node).borderTopLeftRadius) || 6, left: r.left - box.left, right: r.right - box.left, top: r.top - box.top, bottom: r.bottom - box.top, cx: (r.left + r.right) / 2 - box.left, cy: (r.top + r.bottom) / 2 - box.top };
    };
    const g = { ratio, width: box.width, height: box.height, pods: new Map() };
    if (this.route) {
      g.client = rect(this.actors.client);
      g.service = rect(this.actors.service);
      const nodesTop = this.stage.querySelector("[data-nodes]").getBoundingClientRect().top - box.top;
      g.vertical = nodesTop >= g.service.bottom - 4;
      const stacked = g.service.top >= g.client.bottom - 4;
      g.clientOut = stacked ? { x: g.client.cx, y: g.client.bottom } : { x: g.client.right, y: g.client.cy };
      g.serviceIn = stacked ? { x: g.service.cx, y: g.service.top } : { x: g.service.left, y: g.service.cy };
      g.serviceOut = g.vertical ? { x: g.service.cx, y: g.service.bottom } : { x: g.service.right, y: g.service.cy };
    }
    for (const [uid, card] of this.pods) {
      if (!card.isConnected) continue;
      const lane = card.closest("[data-node-slot]");
      const r = rect(card);
      const lamp = rect(card.querySelector(".k8s-pod__lamp"));
      const kubelet = lane ? rect(lane.querySelector("[data-kubelet]")) : null;
      const socket = g.vertical ? { x: r.cx, y: r.top } : { x: r.left, y: r.cy };
      let path = null;
      if (this.route) {
        const s = g.serviceOut;
        const c1 = g.vertical ? { x: s.x, y: s.y + (socket.y - s.y) * .55 } : { x: s.x + (socket.x - s.x) * .55, y: s.y };
        const c2 = g.vertical ? { x: socket.x, y: socket.y - (socket.y - s.y) * .55 } : { x: socket.x - (socket.x - s.x) * .55, y: socket.y };
        path = { a: s, c1, c2, b: socket };
      }
      g.pods.set(uid, { rect: r, lamp, kubelet, socket, path, label: card.dataset.podLabel });
    }
    this.geometry = g;
  }

  // Endpoint wires are a pure function of view time: the last listing change
  // shown by then, and how long ago it was shown. Scrubbing reuses this.
  wireState(uid, now) {
    let listed = false, changed = -Infinity;
    for (const sample of this.samples()) {
      if (sample.time > now - this.lag) break;
      const next = Boolean(sample.endpointUIDs?.includes(uid));
      if (next !== listed) { listed = next; changed = sample.time + this.lag; }
    }
    const t = this.motion ? drawOn((now - changed) / motion.wire) : 1;
    return { value: listed ? t : 1 - t, moving: this.motion && now - changed < motion.wire };
  }

  frontWireValue(now) {
    const first = this.samples().find(sample => sample.endpoints !== null);
    if (!first || first.time > now - this.lag) return 0;
    return this.motion ? drawOn((now - first.time - this.lag) / motion.wire) : 1;
  }

  // The endpoint wire bows briefly when a packet lands: an underdamped spring.
  wirePoints(uid, now) {
    const pod = this.geometry.pods.get(uid);
    if (!pod?.path) return null;
    const { a, c1, c2, b } = pod.path;
    let hit = -Infinity;
    if (this.motion) {
      for (const record of this.store.traffic.records) {
        if (record.outcome?.servedBy?.uid !== uid || !isAnswer(record)) continue;
        const landed = revealTime(record, true);
        if (landed <= now && landed > hit) hit = landed;
      }
    }
    const age = (now - hit) / 1000;
    const bow = age < motion.twang / 1000 ? 5 * Math.exp(-age / .16) * Math.sin(age * 2 * Math.PI * 5.5) : 0;
    const dx = b.x - a.x, dy = b.y - a.y, length = Math.hypot(dx, dy) || 1;
    const n = { x: -dy / length * bow, y: dx / length * bow };
    return bezier(a, { x: c1.x + n.x, y: c1.y + n.y }, { x: c2.x + n.x, y: c2.y + n.y }, b);
  }

  // From the Service's out port back to its in port along the outside of the
  // capsule, so a returning packet never crosses the endpoint count.
  serviceDetour() {
    const g = this.geometry, s = g.service, gap = 7;
    const points = [];
    if (g.serviceOut.y >= s.bottom - 1) points.push({ x: g.serviceOut.x, y: s.bottom + gap });
    else points.push({ x: s.right + gap, y: g.serviceOut.y }, { x: s.right + gap, y: s.bottom + gap });
    points.push({ x: s.left - gap, y: s.bottom + gap });
    if (g.serviceIn.x <= s.left + 1) points.push({ x: s.left - gap, y: g.serviceIn.y });
    else points.push({ x: s.left - gap, y: s.top - gap }, { x: g.serviceIn.x, y: s.top - gap });
    points.push(g.serviceIn);
    return points;
  }

  // One request's position at a given age. A pure function of its record.
  packet(record, age, now) {
    const g = this.geometry;
    const uid = record.outcome?.servedBy?.uid;
    const kind = !record.outcome ? "pending" : isAnswer(record) ? (uid && g.pods.has(uid) ? "answered" : "unattributed") : record.outcome.status ? "error-response" : "refused";
    const atService = motion.gather + motion.toService;
    const resolved = record.resolvedAt === null ? Infinity : record.resolvedAt - record.dispatchedAt;
    const decision = Math.max(atService, resolved);
    const toService = [g.clientOut, g.serviceIn];
    if (age < motion.gather) return { phase: "gather", point: g.clientOut, g: cubicOut(age / motion.gather), kind };
    if (age < atService) return { phase: "travel", path: toService, t: smootherstep((age - motion.gather) / motion.toService), start: motion.gather, duration: motion.toService, kind, tone: "request" };
    if (age < decision) return { phase: "hold", point: g.serviceIn, kind };
    const since = age - decision;
    if (kind === "answered") {
      const toPod = this.wirePoints(uid, now) ?? [g.serviceOut, g.pods.get(uid).socket];
      const landAt = decision + motion.toPod;
      const hue = g.pods.get(uid).label;
      if (since < motion.toPod) return { phase: "travel", path: toPod, t: smootherstep(since / motion.toPod), start: decision, duration: motion.toPod, kind, tone: hue };
      const back = [...toPod].reverse().concat(this.serviceDetour(), [g.clientOut]);
      const returning = since - motion.toPod - motion.react;
      const landed = { at: landAt, point: toPod.at(-1), tone: hue };
      if (returning < 0) return { phase: "land", point: toPod.at(-1), landed, kind };
      if (returning < motion.back) return { phase: "travel", path: back, t: smootherstep(returning / motion.back), start: landAt + motion.react, duration: motion.back, kind, tone: hue, landed };
      return { phase: "done", landed: { at: landAt + motion.react + motion.back, point: g.clientOut, tone: hue }, kind, end: landAt + motion.react + motion.back + motion.ring };
    }
    if (kind === "unattributed" || kind === "error-response") {
      const back = [g.serviceIn, g.clientOut];
      const landed = { at: decision, point: g.serviceIn, dashed: kind === "unattributed", tone: kind === "unattributed" ? "muted" : "fail" };
      const returning = since - motion.react;
      const duration = motion.back * .6;
      if (returning < 0) return { phase: "land", point: g.serviceIn, landed, kind };
      if (returning < duration) return { phase: "travel", path: back, t: smootherstep(returning / duration), start: decision + motion.react, duration, kind, tone: landed.tone, landed };
      return { phase: "done", landed: { ...landed, at: decision + motion.react + duration, point: g.clientOut }, kind, end: decision + motion.react + duration + motion.ring };
    }
    // Refused: the request drops below the Service it could not pass.
    const landed = { at: decision, point: g.serviceIn, tone: "fail" };
    if (since < motion.fall) {
      const s = since / 1000;
      return { phase: "fall", point: { x: g.serviceIn.x - (g.vertical ? -18 : 30) * s, y: g.serviceIn.y + 460 * s * s }, fade: 1 - since / motion.fall, landed, kind };
    }
    return { phase: "done", landed, kind, end: decision + motion.ring };
  }

  draw(now) {
    // Measure anchors on every drawn frame: cards glide, and lamp text changes
    // width, so a cached position would point beside the element it names.
    this.layout();
    this.layoutStale = false;
    const g = this.geometry;
    if (!g) return false;
    const ctx = this.canvas.getContext("2d");
    const c = this.host.colors();
    const tone = name => c[name] ?? c.accent;
    const store = this.store;
    ctx.setTransform(g.ratio, 0, 0, g.ratio, 0, 0);
    ctx.clearRect(0, 0, g.width, g.height);
    const started = Boolean(store.lab) && !store.cleanupReason;
    let active = performance.now() < this.settleUntil + 60;
    const stroke = (points, color, width, dash = []) => {
      if (!points || points.length < 2) return;
      ctx.beginPath(); ctx.setLineDash(dash); ctx.strokeStyle = color; ctx.lineWidth = width; ctx.lineCap = "round";
      ctx.moveTo(points[0].x, points[0].y);
      for (const point of points.slice(1)) ctx.lineTo(point.x, point.y);
      ctx.stroke(); ctx.setLineDash([]);
    };
    const ring = (point, age, color, dashed, scale = 1) => {
      const q = age / motion.ring;
      if (q < 0 || q >= 1) return;
      const opening = smootherstep(q / .24);
      ctx.beginPath(); ctx.setLineDash(dashed ? [3, 3] : []);
      ctx.strokeStyle = color; ctx.globalAlpha = (1 - .734 * opening) * (1 - q) ** 2.52;
      ctx.lineWidth = (5 - 3 * opening) * scale;
      ctx.arc(point.x, point.y, (4 + 3 * opening + 13 * (1 - (1 - q) ** 2)) * scale, 0, Math.PI * 2); ctx.stroke();
      ctx.globalAlpha = 1; ctx.setLineDash([]);
    };
    const glows = [];
    const served = this.route && started && !this.motion ? this.lastServed(now) : null;

    if (this.route) {
      // NodePort path from client to Service draws on once the Service is observed.
      const front = this.frontWireValue(now);
      if (front > 0 && front < 1) active = true;
      stroke([g.clientOut, g.serviceIn], c.line, 1.5, started ? [] : [4, 5]);
      if (front > 0) stroke(slice([g.clientOut, g.serviceIn], front), c.muted, 3);
      const labels = new Map((store.resourceSnapshots.pods ?? []).map(pod => [pod.metadata?.uid, pod.metadata?.labels]));
      const selector = store.resourceSnapshots.services?.find(item => item.metadata?.name === "web")?.spec?.selector;
      for (const [uid, pod] of g.pods) {
        const points = this.wirePoints(uid, now);
        const podLabels = labels.get(uid);
        if (started && selector && podLabels && Object.entries(selector).every(([key, value]) => podLabels[key] === value)) stroke(points, c.muted, 1.5, [3, 6]);
        const { value, moving } = this.wireState(uid, now);
        if (moving) active = true;
        if (value > .001) {
          const drawn = slice(points, value);
          const isServed = served && isAnswer(served) && served.outcome.servedBy?.uid === uid;
          stroke(drawn, tone(pod.label), isServed ? 5 : 3);
          const end = drawn.at(-1);
          ctx.beginPath(); ctx.fillStyle = tone(pod.label); ctx.arc(end.x, end.y, 4, 0, Math.PI * 2); ctx.fill();
        }
      }
      if (served) {
        // Reduced motion: the last answer stays marked on its path.
        const ok = isAnswer(served);
        stroke([g.clientOut, g.serviceIn], ok ? tone(g.pods.get(served.outcome.servedBy?.uid)?.label ?? "muted") : c.fail, 5);
        if (!ok) {
          ctx.font = c.font; ctx.fillStyle = c.failText; ctx.textAlign = "center";
          ctx.fillText("Refused", g.service.cx, g.service.bottom + 16);
        }
      }
    }

    // Kubelet probe pulses: each observed result travels from the node's
    // kubelet to the Pod's lamp, landing one display lag after it was observed.
    if (started && this.motion) {
      const shownRunning = new Set((this.sample?.pods ?? []).filter(pod => pod.phase === "Running").map(pod => pod.uid));
      for (const probe of store.probes) {
        const pod = g.pods.get(probe.pod.uid);
        // A probe can only reach a Pod the stage already shows as Running.
        if (!pod?.kubelet || probe.time > now || !shownRunning.has(probe.pod.uid)) continue;
        const landAt = probe.time + sceneLagMs;
        const age = now - (landAt - motion.pulse);
        if (age < 0) { active = true; continue; }
        if (age > motion.pulse + motion.ring) continue;
        active = true;
        const color = probe.status === 200 ? c.ok : c.fail;
        const from = { x: pod.kubelet.cx, y: pod.kubelet.cy };
        // Land on the lamp's status dot.
        const to = { x: Math.min(pod.lamp.left + 14, pod.lamp.cx), y: pod.lamp.cy };
        const path = [from, to];
        if (age < motion.pulse) {
          const t = smootherstep(age / motion.pulse);
          for (let i = 5; i >= 1; i--) {
            ctx.globalAlpha = .55 * (1 - i / 6) ** 1.6;
            stroke([at(path, Math.max(0, t - i * .06)), at(path, Math.max(0, t - (i - 1) * .06))], color, 3);
          }
          ctx.globalAlpha = 1;
          const point = at(path, t);
          ctx.beginPath(); ctx.fillStyle = color; ctx.arc(point.x, point.y, 3.5, 0, Math.PI * 2); ctx.fill();
        } else ring(to, age - motion.pulse, color, false, .8);
      }
    }

    if (this.route && started && this.motion) {
      for (const record of store.traffic.records) {
        const age = now - record.dispatchedAt;
        if (age < 0 || (age > 3600 && record.outcome)) continue;
        const frame = this.packet(record, age, now);
        if (frame.landed) {
          const since = age - frame.landed.at;
          ring(frame.landed.point, since, tone(frame.landed.tone), frame.landed.dashed);
          if (since >= 0 && since < 500) glows.push({ point: frame.landed.point, amount: (1 - since / 500) ** 2 });
          if (frame.landed.dashed && since >= 0 && since < 900) {
            ctx.font = c.font; ctx.fillStyle = c.muted; ctx.textAlign = "center";
            ctx.fillText("Pod unknown", g.service.cx, g.service.top - 8);
          }
        }
        if (frame.phase === "done") { if (age < frame.end) active = true; continue; }
        active = true;
        const color = frame.kind === "refused" || frame.tone === "fail" ? c.fail : frame.tone === "request" ? c.accent : tone(frame.tone);
        let point = frame.point;
        if (frame.path) {
          point = at(frame.path, frame.t);
          // The trail cools behind the packet: its own recent positions.
          for (let i = 7; i >= 1; i--) {
            const t0 = smootherstep((age - frame.start - i * 22) / frame.duration);
            const t1 = smootherstep((age - frame.start - (i - 1) * 22) / frame.duration);
            if (t1 <= 0) continue;
            ctx.globalAlpha = .75 * (1 - i / 8) ** 1.6;
            stroke([at(frame.path, t0), at(frame.path, t1)], color, 4);
          }
          ctx.globalAlpha = 1;
        }
        if (frame.phase === "gather") {
          ctx.beginPath(); ctx.globalAlpha = .45 * Math.sin(Math.PI * frame.g); ctx.fillStyle = c.accent;
          ctx.arc(point.x, point.y, packetRadius + 14 * (1 - frame.g), 0, Math.PI * 2); ctx.fill(); ctx.globalAlpha = 1;
        }
        if (frame.phase === "hold") {
          ctx.beginPath(); ctx.strokeStyle = c.accent; ctx.lineWidth = 2;
          ctx.arc(point.x, point.y, packetRadius + 5 + 2 * Math.sin(age / 160), 0, Math.PI * 2); ctx.stroke();
        }
        const alpha = frame.phase === "gather" ? frame.g ** 1.5 : frame.fade ?? 1;
        const radius = frame.phase === "gather" ? packetRadius * frame.g : packetRadius;
        // A halo in the packet's tone, then a solid near-ink core.
        ctx.globalAlpha = alpha * .35;
        ctx.beginPath(); ctx.fillStyle = color; ctx.arc(point.x, point.y, radius + 3, 0, Math.PI * 2); ctx.fill();
        ctx.globalAlpha = alpha;
        ctx.beginPath(); ctx.fillStyle = frame.phase === "fall" ? c.fail : c.signal;
        ctx.arc(point.x, point.y, radius, 0, Math.PI * 2); ctx.fill();
        ctx.globalAlpha = 1;
        glows.push({ point, amount: frame.phase === "fall" ? .35 : .85 });
      }
    }

    // Light is local: a packet lights only the borders nearest to it.
    const boxes = this.route ? [g.client, g.service, ...[...g.pods.values()].map(pod => pod.rect)] : [];
    for (const { point, amount } of glows) {
      for (const r of boxes) {
        const dx = Math.max(r.left - point.x, 0, point.x - r.right), dy = Math.max(r.top - point.y, 0, point.y - r.bottom);
        if (Math.hypot(dx, dy) > 60) continue;
        const light = ctx.createRadialGradient(point.x, point.y, 0, point.x, point.y, 60);
        light.addColorStop(0, c.accent); light.addColorStop(.3, c.accent); light.addColorStop(1, "transparent");
        ctx.globalAlpha = .65 * amount; ctx.strokeStyle = light; ctx.lineWidth = 2;
        ctx.beginPath(); ctx.roundRect(r.left + 1, r.top + 1, r.right - r.left - 2, r.bottom - r.top - 2, r.radius); ctx.stroke();
        ctx.globalAlpha = 1;
      }
    }
    return active;
  }
}

class SceneComponent extends HTMLElement {
  connectedCallback() {
    this.disposed = false;
    this.article = articleStoreFor(this);
    this.moment = this.dataset.moment;
    this.compare = this.moment === "compare";
    this.store = storeForCluster(this.article, this.dataset.cluster, this.dataset.fixture);
    this.baseline = this.compare ? storeForCluster(this.article, this.dataset.baseline, this.dataset.fixture) : null;
    this.stores = this.compare ? [this.baseline, this.store] : [this.store];
    this.figure = this.querySelector(".k8s-scene");
    const id = `k8s-scene-${++nextSceneID}`;
    for (const placeholder of this.querySelectorAll("[data-controls] span[data-control]")) {
      const button = document.createElement("button");
      button.type = "button";
      button.dataset.operation = placeholder.dataset.operation;
      button.textContent = placeholder.dataset.control;
      button.hidden = placeholder.hidden;
      placeholder.replaceWith(button);
    }
    this.buttons = new Map([...this.querySelectorAll("[data-controls] button[data-operation]")].map(button => [button.dataset.operation, button]));
    this.reason = document.createElement("p");
    this.reason.className = "k8s-scene__reason";
    this.reason.id = `${id}-reason`;
    this.querySelector("[data-controls]").after(this.reason);
    this.status = this.querySelector("[data-status]");
    this.status.tabIndex = -1;
    this.ledger = this.querySelector("[data-ledger]");
    this.ledgerNote = this.querySelector("[data-ledger-note]");
    this.querySelector("[data-evidence]").open = false;
    this.figure.dataset.state = "idle";
    const route = this.moment !== "lifecycle";
    this.stages = this.compare
      ? [this.querySelector('[data-lane="baseline"]'), this.querySelector('[data-lane="probe"]')].map((lane, index) =>
        new SceneStage(this, lane, this.stores[index], { route, probeControls: false, side: index === 0 ? "Left" : "Right" }))
      : [new SceneStage(this, this.figure, this.store, { route, probeControls: this.moment === "probe" })];
    const track = this.querySelector("[data-tape-track]");
    if (track) {
      track.replaceChildren();
      this.tape = document.createElement("canvas");
      this.tape.setAttribute("role", "img");
      track.append(this.tape);
      this.tally = this.querySelector("[data-tally]");
    }
    this.statusText = "";
    this.ledgerKey = "";
    this.tallyKey = "";
    this.visible = true;
    this.view = { paused: false, time: 0, generation: null };
    if (this.moment === "probe") this.createScrubber(id);
    for (const button of this.buttons.values()) button.addEventListener("click", this);
    this.onMotionChange = () => { this.render(); };
    reducedMotion.addEventListener("change", this.onMotionChange);
    this.intersection = new IntersectionObserver(([entry]) => {
      this.visible = entry.isIntersecting;
      if (this.visible) this.render();
    });
    this.intersection.observe(this);
    this.resize = new ResizeObserver(() => { for (const stage of this.stages) stage.layoutStale = true; this.layoutTape(); this.render(); });
    for (const stage of this.stages) this.resize.observe(stage.stage);
    if (track) this.resize.observe(track);
    for (const store of this.stores) store.views.add(this);
    this.render();
  }

  disconnectedCallback() {
    for (const button of this.buttons?.values() || []) button.removeEventListener("click", this);
    if (this.scrub) {
      for (const button of [this.scrub.pause, this.scrub.live]) button.removeEventListener("click", this);
      this.scrub.range.removeEventListener("input", this);
    }
    reducedMotion.removeEventListener("change", this.onMotionChange);
    this.intersection?.disconnect();
    this.resize?.disconnect();
    cancelAnimationFrame(this.frame);
    clearTimeout(this.wakeTimer);
    this.frame = 0;
    for (const store of this.stores || []) store.views.delete(this);
  }

  // Scrubbing replays only recorded evidence. The engine and any traffic keep
  // running; the view time just stops following the clock.
  createScrubber(id) {
    const group = document.createElement("div");
    group.className = "k8s-scene__scrub";
    group.setAttribute("role", "group");
    group.setAttribute("aria-label", "Scrub the recording");
    group.innerHTML = `<button type="button" data-view="pause">Scrub recording</button><label><span>Recording time</span><input type="range" min="0" max="0" step="20" value="0" disabled></label><output></output><button type="button" data-view="live">Back to live</button>`;
    this.buttons.get("restart").before(group);
    this.scrub = { group, pause: group.querySelector('[data-view="pause"]'), live: group.querySelector('[data-view="live"]'), range: group.querySelector("input"), output: group.querySelector("output") };
    this.scrub.range.id = `${id}-scrub`;
    for (const button of [this.scrub.pause, this.scrub.live]) button.addEventListener("click", this);
    this.scrub.range.addEventListener("input", this);
  }

  viewNow() { return this.view.paused ? this.view.time : performance.now(); }

  // The readiness input in force at a view time, read from recorded inputs.
  probeInputAt(store, now) {
    const inputs = store.timeline.filter(entry => entry.type === "input");
    const last = inputs.findLast(entry => entry.time <= now);
    return last?.after ?? inputs[0]?.before ?? store.probeInput;
  }

  // The oldest view time every bounded history can still represent. Once a
  // history has evicted entries, nothing before its oldest kept entry can be
  // shown faithfully, so the scrub range starts there.
  evidenceStart(store) {
    const traffic = store.traffic;
    const floors = [
      store.timelineDropped && store.timeline[0]?.time,
      traffic.dropped && traffic.records[0]?.dispatchedAt,
      store.probesDropped && store.probes[0]?.time,
      traffic.streamsDropped && traffic.streams[0]?.time,
    ].filter(time => typeof time === "number");
    return Math.max(store.startedAt ?? 0, ...floors);
  }

  setView(paused, time) {
    const store = this.store;
    this.view.paused = paused && store.startedAt !== null;
    this.view.generation = store.startedAt;
    if (this.view.paused) this.view.time = Math.min(Math.max(time, this.evidenceStart(store)), this.view.max ?? time);
    this.render();
  }

  renderScrubber() {
    const { scrub, view, store } = this;
    if (!scrub) return;
    if (view.paused && view.generation !== store.startedAt) { view.paused = false; view.max = undefined; }
    const started = Boolean(store.lab) && store.startedAt !== null;
    scrub.group.hidden = !started;
    scrub.pause.hidden = view.paused;
    scrub.live.hidden = !view.paused;
    scrub.range.hidden = !view.paused;
    scrub.output.hidden = !view.paused;
    scrub.range.disabled = !view.paused;
    if (!started || !view.paused) return;
    const origin = store.startedAt;
    const min = this.evidenceStart(store);
    if (view.time < min) view.time = min;
    scrub.range.min = String(Math.round(min - origin));
    scrub.range.max = String(Math.round(view.max - origin));
    scrub.range.value = String(Math.round(view.time - origin));
    this.setText(scrub.output, seconds(view.time - origin));
    scrub.range.setAttribute("aria-valuetext", `${((view.time - origin) / 1000).toFixed(2)} seconds after Start, recorded evidence`);
  }

  handleEvent(event) {
    if (event.type === "input" && this.scrub && event.currentTarget === this.scrub.range) {
      this.setView(true, this.store.startedAt + Number(this.scrub.range.value));
      return;
    }
    const button = event.currentTarget;
    if (button.dataset.view === "pause") {
      this.view.max = performance.now();
      this.setView(true, this.view.max);
      this.scrub.range.focus();
      return;
    }
    if (button.dataset.view === "live") {
      this.view.max = undefined;
      this.setView(false, 0);
      this.scrub.pause.focus();
      return;
    }
    if (button.getAttribute("aria-disabled") === "true") return;
    const operation = button.dataset.operation;
    const probeStore = this.store;
    if (operation === "start") {
      for (const store of this.stores) if (!store.lab) void store.perform("start").catch(console.error);
    } else if (operation === "restart") void this.restart().catch(console.error);
    else if (operation === "traffic") {
      const running = this.stores.some(store => store.traffic.running);
      // Paired streams start in the same tick so both lanes share a schedule.
      for (const store of this.stores) running ? store.stopTraffic("paused") : store.startTraffic();
    } else if (operation === "fail-readiness" || operation === "restore-readiness") {
      // The change is the point of this scene, so traffic runs through it.
      if (!this.stores.some(store => store.traffic.running)) {
        let started = false;
        for (const store of this.stores) started = store.startTraffic() || started;
        this.trafficAutoStarted = started;
      }
      const pod = button.dataset.pod ?? this.comparePod()?.name;
      void probeStore.perform(operation, pod ? { pod } : {}).catch(console.error);
    } else if (operation === "lose-node-2" || operation === "lose-node-3") {
      void probeStore.perform("lose-node", { node: operation.slice("lose-".length) }).catch(console.error);
    } else if (operation === "restore-node") {
      void probeStore.perform("restore-node", { node: probeStore.lab?.state().nodeLoss?.node }).catch(console.error);
    }
  }

  // The compare scene changes Pod B in the right lane.
  comparePod() {
    const lane = this.stages[1];
    return (lane?.sample?.pods ?? []).find(pod => lane.label(pod.uid) === "B") ?? null;
  }

  async restart() {
    this.view.paused = false;
    await Promise.all(this.stores.map(store => store.perform("reset")));
    await Promise.all(this.stores.map(store => !store.lab && !store.cleanupReason ? store.perform("start") : null));
  }

  get motion() { return !reducedMotion.matches; }

  wake(ms) {
    const at = performance.now() + Math.max(16, ms);
    if (this.wakeAt && this.wakeAt <= at && this.wakeAt > performance.now()) return;
    clearTimeout(this.wakeTimer);
    this.wakeAt = at;
    this.wakeTimer = setTimeout(() => { this.wakeAt = 0; this.render(); }, Math.max(16, ms));
  }

  setText(node, text) {
    text = String(text);
    if (node && node.textContent !== text) node.textContent = text;
  }

  colors() {
    const now = performance.now();
    if (this.palette && now - this.palette.at < 500) return this.palette;
    const style = getComputedStyle(this.figure);
    const get = name => style.getPropertyValue(name).trim() || "currentColor";
    this.palette = {
      at: now, line: get("--scene-line"), muted: get("--scene-muted"), signal: get("--scene-signal"), accent: get("--scene-accent"),
      ok: get("--scene-ok"), wait: get("--scene-wait"), fail: get("--scene-fail"), ink: get("--scene-ink"), surface: get("--scene-surface"),
      okText: get("--scene-ok-text"), waitText: get("--scene-wait-text"), failText: get("--scene-fail-text"),
      A: get("--scene-pod-a"), B: get("--scene-pod-b"),
      font: `600 12px ${style.getPropertyValue("--scene-sans").trim() || "system-ui, sans-serif"}`,
    };
    return this.palette;
  }

  render() {
    if (this.disposed || !this.isConnected) return;
    this.renderScrubber();
    const now = this.viewNow();
    const store = this.store;
    this.figure.dataset.state = this.stores.some(item => item.cleanupReason) ? "closed"
      : this.stores.every(item => !item.lab) ? "idle" : this.stores.some(item => !item.startConverged) ? "starting" : "live";
    this.figure.dataset.traffic = this.stores.some(item => item.traffic.running) ? "running" : "stopped";
    this.figure.dataset.view = this.view.paused ? "recording" : "live";
    for (const stage of this.stages) stage.render(now);
    this.renderTally(now);
    this.renderControls(store);
    this.renderStatus(store, now);
    this.renderLedger(now);
    this.requestFrame();
  }

  tapeRows() {
    const rows = [];
    for (const stage of this.stages) {
      const pods = [...(stage.sample?.pods ?? [])].sort((a, b) => stage.label(a.uid).localeCompare(stage.label(b.uid)));
      for (const pod of pods) rows.push({ key: pod.uid, stage, label: `${stage.side ? `${stage.side} · ` : ""}Pod ${stage.label(pod.uid)}`, hue: stage.label(pod.uid) });
    }
    rows.push({ key: "refused", label: "Refused", hue: "fail" });
    return rows;
  }

  renderTally(now) {
    if (!this.tally) return;
    const lines = this.stages.map(stage => {
      const traffic = stage.store.traffic;
      // Within the scrub range a recorded stream start always exists once any
      // were evicted; before the first stream nothing had been sent.
      const startID = traffic.streams.findLast(stream => stream.time <= now)?.startID ?? 0;
      const records = traffic.records.filter(record => record.id > startID && revealTime(record, stage.motion) <= now);
      const counts = new Map();
      let refused = 0;
      for (const record of records) {
        if (isAnswer(record)) {
          const key = record.outcome.servedBy ? stage.label(record.outcome.servedBy.uid) : "?";
          counts.set(key, (counts.get(key) ?? 0) + 1);
        } else refused++;
      }
      const labels = [...new Set([...(stage.sample?.pods ?? []).map(pod => stage.label(pod.uid)), ...counts.keys()])].sort();
      return { side: stage.side, sent: records.length, parts: labels.map(label => ({ label, count: counts.get(label) ?? 0 })), refused };
    });
    const key = JSON.stringify(lines);
    if (key === this.tallyKey) return;
    this.tallyKey = key;
    if (lines.every(line => !line.sent)) { this.tally.replaceChildren(); this.tally.hidden = true; return; }
    this.tally.hidden = false;
    this.tally.replaceChildren(...lines.map(line => {
      const row = document.createElement("span");
      row.className = "k8s-scene__tally-line";
      if (line.side) row.append(Object.assign(document.createElement("strong"), { textContent: `${line.side}: ` }));
      for (const part of line.parts) {
        const item = document.createElement("span");
        item.className = "k8s-scene__tally-item";
        item.dataset.podLabel = part.label;
        item.textContent = `Pod ${part.label} answered ${part.count}`;
        row.append(item);
      }
      const refused = document.createElement("span");
      refused.className = "k8s-scene__tally-item";
      refused.dataset.refused = String(line.refused > 0);
      refused.textContent = `Refused ${line.refused}`;
      row.append(refused);
      return row;
    }));
  }

  renderControls(store) {
    const stores = this.stores;
    const busy = stores.some(item => item.busy) || Boolean(this.article.resetPhase);
    const startReason = stores.map(item => item.lab ? "" : item.startBlockReason()).find(Boolean) ?? "";
    const reasons = [];
    const set = (operation, { hidden = false, disabled = false, label, reason = "" } = {}) => {
      const button = this.buttons.get(operation);
      if (!button) return;
      const hadFocus = document.activeElement === button;
      button.hidden = hidden;
      button.setAttribute("aria-disabled", String(disabled));
      if (label) this.setText(button, label);
      if (!hidden && disabled && reason) {
        reasons.push(reason);
        button.setAttribute("aria-describedby", this.reason.id);
      } else button.removeAttribute("aria-describedby");
      if (hadFocus && hidden) this.focusAfter = true;
    };
    const allStarted = stores.every(item => item.lab);
    const anyStarted = stores.some(item => item.lab || item.cleanupReason);
    set("start", { hidden: allStarted, disabled: busy || Boolean(startReason), reason: startReason || (busy ? "Working…" : "") });
    set("restart", { hidden: !anyStarted, disabled: busy, reason: busy ? "Wait for the current change to finish." : "" });
    const running = stores.some(item => item.traffic.running);
    const trafficReason = stores.map(item => item.trafficStartReason).find(Boolean) ?? "";
    const sent = stores.some(item => item.traffic.sent);
    set("traffic", {
      hidden: !allStarted,
      disabled: !running && Boolean(trafficReason),
      label: running ? (this.compare ? "Pause traffic to both" : "Pause traffic") : this.compare ? (sent ? "Send more traffic to both" : "Send the same traffic to both") : sent ? "Send more traffic" : "Send traffic",
      reason: trafficReason,
    });
    if (this.moment === "node-loss") {
      const loss = store.lab?.state().nodeLoss;
      const nodes = store.lab?.resourceSnapshot("nodes") ?? [];
      for (const name of ["node-2", "node-3"]) {
        set(`lose-${name}`, { hidden: !allStarted || Boolean(loss && !busy),
          disabled: busy || !store.startConverged || Boolean(loss) || !nodes.some(node => node.metadata.name === name),
          reason: busy ? "Waiting for the teaching action and observed replacements." : "" });
      }
      set("restore-node", { hidden: !allStarted || !loss,
        disabled: busy, label: loss ? `Restore ${loss.node}` : "Restore lost node",
        reason: busy ? "Wait for the current teaching action to finish." : "" });
    }
    if (this.compare) {
      const pod = this.comparePod();
      const failing = pod && (store.observedState?.failingProbePods ?? []).includes(pod.name);
      const lane = this.stages[1];
      const listed = pod && lane.sample?.endpointUIDs?.includes(pod.uid);
      const settled = Boolean(pod && pod.phase === "Running" && pod.ready === listed && pod.ready === !failing && store.startConverged);
      const probeOperation = store.busy && ["fail-readiness", "restore-readiness"].includes(store.activeOperation) ? store.activeOperation : null;
      const reason = !store.lab ? "" : busy ? "Waiting for the readiness change to be observed." : !settled ? "Waiting for both Pods to be Running with a matching EndpointSlice." : "";
      set("fail-readiness", { hidden: !allStarted || (probeOperation ? probeOperation !== "fail-readiness" : failing), disabled: busy || !settled, reason });
      set("restore-readiness", { hidden: !allStarted || (probeOperation ? probeOperation !== "restore-readiness" : !failing), disabled: busy || !settled, reason });
    }
    this.setText(this.reason, [...new Set(reasons)].join(" "));
    this.reason.hidden = !reasons.length;
    if (this.focusAfter) {
      this.focusAfter = false;
      const next = [...this.querySelectorAll("button")].find(button => !button.hidden && button.getAttribute("aria-disabled") !== "true");
      (next || this.status).focus();
    }
  }

  // The caption under the heading says what the reader is watching.
  renderStatus(store, now) {
    let text;
    const stage = this.stages.at(-1);
    const pods = stage.sample?.pods ?? [];
    const sample = stage.sample;
    const input = this.probeInputAt(store, now);
    const failing = pods.filter(pod => input.all || input.pods.includes(pod.name)).map(pod => pod.name);
    const cleanup = this.stores.map(item => item.cleanupReason).find(Boolean);
    const error = this.stores.map(item => item.operationError).find(Boolean);
    if (cleanup) text = cleanup;
    else if (error) text = `${error.operation === "start" ? "Cluster start failed" : "Lab action failed"}: ${error.message}`;
    else if (this.stores.every(item => !item.lab)) {
      text = this.compare ? "Start both clusters, then send the same traffic to both." : this.moment === "lifecycle" ? "Start the cluster to watch both Pods come up." : "Start the cluster, then send traffic.";
    } else if (this.moment === "node-loss" && store.lab?.state().nodeLoss) {
      const loss = store.lab.state().nodeLoss;
      text = loss.phase === "replacements-observed"
        ? loss.removedUIDs.length
          ? `${loss.node} is lost. Markata teaching eviction removed ${loss.removedUIDs.length} old Pod UID(s); new Ready Pods are observed on remaining Nodes. Restore does not move them back.`
          : `${loss.node} is lost. It had no workload Pods: Markata evicted none and no replacement was requested.`
        : `${loss.node}: ${loss.phase}. Markata teaching action, not native node-controller eviction.`;
    } else if (!pods.length) text = "Starting the simulated cluster…";
    else {
      const ready = pods.filter(pod => pod.ready);
      const running = pods.filter(pod => pod.phase === "Running");
      if (running.length < pods.length) text = `${running.length} of ${pods.length} Pods Running.`;
      else if (!ready.length) text = "Both Pods are Running, but neither is Ready. The first readiness probe has not passed yet.";
      else if (ready.length < pods.length) {
        const notReady = pods.find(pod => !pod.ready);
        const name = stage.podName(notReady);
        text = failing.includes(notReady.name)
          ? `${name}'s readiness probe returns HTTP 503. It is Running but not Ready, so the Service has ${plural(sample.endpoints, "ready endpoint")}.`
          : `${ready.length} of ${pods.length} Pods Ready.`;
      } else text = sample.endpoints === pods.length ? "Both Pods are Ready and listed as Service endpoints." : "Both Pods are Ready. Waiting for the EndpointSlice.";
      if (this.compare) text = `Right cluster: ${text}`;
    }
    if (this.moment !== "lifecycle" && this.stores.every(item => item.lab) && !cleanup) {
      const traffic = store.traffic;
      if (traffic.running) text += this.trafficAutoStarted ? " Traffic started so you can watch the change." : " Traffic is running.";
      else if (traffic.stopReason === "batch") text += ` Traffic paused after ${trafficBatchSize} requests.`;
      else if (traffic.stopReason === "limit-exceeded") text += " Traffic limit reached. Start over to send more.";
      else if (traffic.stopReason === "paused") text += " Traffic paused; the cluster keeps running.";
      else if (traffic.stopReason === "blocked") text += " Traffic paused while the cluster could not take requests.";
    }
    if (!this.stores.some(item => item.traffic.running)) this.trafficAutoStarted = false;
    if (this.view.paused) text = `Scrubbing the recording at ${seconds(this.view.time - store.startedAt)}. The cluster keeps running.`;
    if (text !== this.statusText) {
      this.statusText = text;
      this.status.textContent = text;
    }
  }

  // The ledger lists only what the stage has shown by the view time. Each entry
  // keeps its engine time; request outcomes appear when their packet lands and
  // carry the time the engine returned them.
  renderLedger(now) {
    if (this.stores.every(store => store.startedAt === null)) {
      if (this.ledgerKey !== "empty") {
        this.ledgerKey = "empty";
        this.ledgerNote.textContent = "Nothing observed yet. Start the cluster to record evidence.";
        this.ledger.replaceChildren();
      }
      return;
    }
    const items = [];
    let omitted = 0;
    for (const stage of this.stages) {
      const store = stage.store;
      const origin = store.startedAt ?? 0;
      const prefix = stage.side ? `${stage.side}: ` : "";
      const lag = stage.route ? stage.lag : 0;
      const names = new Map();
      for (const entry of store.timeline) for (const pod of entry.pods ?? []) names.set(pod.name, pod.uid);
      const name = pod => `Pod ${stage.label(pod.uid)} (${pod.name}${this.moment === "node-loss" ? `; UID ${pod.uid}` : ""})`;
      let previous = null;
      const samples = stage.samples();
      for (const entry of store.timeline) {
        if (entry.type === "input") {
          if (entry.time > now) continue;
          const target = entry.pod ? name({ uid: names.get(entry.pod), name: entry.pod }) : "all Pods";
          items.push({ time: entry.time, revealed: entry.time, at: entry.at, kind: "input", text: `${prefix}Readiness input for ${target} set to HTTP ${entry.probeResponseStatus}` });
          continue;
        }
        if (samples.indexOf(entry) > stage.displayed) continue;
        if (this.moment === "node-loss" && entry.nodeLoss?.phase !== previous?.nodeLoss?.phase) {
          items.push({ time: entry.time, revealed: entry.time + lag, at: entry.at, kind: "input",
            text: entry.nodeLoss ? `Markata teaching action: ${entry.nodeLoss.node} · ${entry.nodeLoss.phase}`
              : "Restore complete: Node observed again; existing Pods do not migrate back" });
        }
        if (this.moment === "node-loss" && previous) {
          for (const node of previous.nodes ?? []) if (!entry.nodes.some(current => current.uid === node.uid)) {
            items.push({ time: entry.time, revealed: entry.time + lag, at: entry.at, kind: "observed", text: `Node ${node.name} UID ${node.uid} absent from Node informer` });
          }
        }
        for (const change of observedChanges(previous, entry, name)) {
          items.push({ time: entry.time, revealed: entry.time + lag, at: entry.at, kind: "observed", text: prefix + change.text });
        }
        previous = entry;
      }
      // Passing probes repeat every second; record the first and every failure.
      const firstPass = new Set();
      for (const probe of store.probes) {
        if (probe.time + lag > now) continue;
        if (probe.status === 200 && firstPass.has(probe.pod.uid)) continue;
        firstPass.add(probe.pod.uid);
        items.push({ time: probe.time, revealed: probe.time + lag, at: probe.at, kind: probe.status === 200 ? "probe" : "refused", text: `${prefix}kubelet probe of ${name(probe.pod)} → HTTP ${probe.status ?? probe.code}` });
      }
      if (stage.route) {
        for (const record of store.traffic.records) {
          const revealed = revealTime(record, stage.motion);
          if (!record.outcome || revealed > now) continue;
          const outcome = record.outcome;
          const result = outcome.status ? `HTTP ${outcome.status} from ${outcome.servedBy ? name(outcome.servedBy) : "Pod unknown"}` : outcome.code === "ECONNREFUSED" ? "Refused (ECONNREFUSED)" : `Failed (${outcome.code})`;
          items.push({ time: record.resolvedAt, revealed, at: record.resolvedAt - origin, kind: outcome.status ? "request" : "refused",
            text: `${prefix}Request ${record.id} (sent ${seconds(record.at)}): ${result}; ${plural(record.context.endpoints, "ready endpoint")} at dispatch${record.exception ? ", during a readiness change" : ""}` });
        }
      }
      omitted += store.timelineDropped + (stage.route ? store.traffic.dropped : 0);
    }
    items.sort((a, b) => a.time - b.time);
    const shown = items.slice(-24);
    const key = `${this.stores.map(store => store.startedAt).join("|")}:${items.length}:${shown.at(-1)?.time}:${shown[0]?.time}:${omitted}`;
    if (key === this.ledgerKey) return;
    this.ledgerKey = key;
    this.ledger.replaceChildren(...shown.map(item => {
      const li = document.createElement("li");
      li.dataset.kind = item.kind;
      li.dataset.observedAt = String(item.time);
      li.dataset.revealedAt = String(item.revealed);
      const time = document.createElement("span");
      time.className = "k8s-scene__time";
      time.textContent = seconds(item.at);
      li.append(time, ` ${item.text}`);
      return li;
    }));
    this.ledger.scrollTop = this.ledger.scrollHeight;
    omitted += items.length - shown.length;
    this.ledgerNote.textContent = `Engine times from Start, listed once the stage has shown them. The stage is paced for reading and can trail these by a moment${omitted ? `; ${omitted} older entries omitted` : ""}.`;
  }

  layoutTape() {
    if (!this.tape) return;
    const rows = this.tapeRows().length;
    const height = tapeBand + rows * 24 + 20;
    const track = this.tape.parentElement;
    if (track.style.height !== `${height}px`) track.style.height = `${height}px`;
    const box = track.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    this.tape.width = Math.round(box.width * ratio);
    this.tape.height = Math.round(height * ratio);
    this.tapeRatio = ratio;
    this.tapeRowCount = rows;
  }

  // Requests over time, one 24 px row per answering Pod. Ticks sit at dispatch
  // time and fill in when their packet lands; labelled markers are observed
  // changes or probe inputs on the same axis.
  drawTape(now) {
    const rows = this.tapeRows();
    if (this.tapeRowCount !== rows.length || !this.tape.width) this.layoutTape();
    const ratio = this.tapeRatio;
    const width = this.tape.width / ratio, height = this.tape.height / ratio;
    if (!width) return false;
    const ctx = this.tape.getContext("2d");
    const c = this.colors();
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.clearRect(0, 0, width, height);
    ctx.font = c.font;
    const gutter = Math.ceil(Math.max(...rows.map(row => ctx.measureText(row.label).width))) + 18;
    const windowMs = width < 420 ? tapeWindowMs * .6 : tapeWindowMs;
    const records = this.stages.flatMap(stage => stage.store.traffic.records.map(record => ({ record, stage })));
    const lastEvent = Math.max(0, ...records.map(({ record }) => Math.max(record.resolvedAt ?? 0, record.dispatchedAt)),
      ...this.stores.map(store => store.timeline.at(-1)?.time ?? 0));
    const head = this.motion || this.view.paused ? now : lastEvent || now;
    const x = time => width - 10 - (head - time) / windowMs * (width - gutter - 10);
    const band = tapeBand, rowHeight = 24;
    ctx.textBaseline = "middle";
    rows.forEach((row, index) => {
      const y = band + index * rowHeight + rowHeight / 2;
      row.y = y;
      ctx.fillStyle = row.hue === "fail" ? c.failText : c[row.hue] ?? c.muted;
      ctx.beginPath(); ctx.arc(7, y, 4, 0, Math.PI * 2); ctx.fill();
      ctx.fillStyle = c.ink; ctx.textAlign = "left";
      ctx.fillText(row.label, 15, y);
      ctx.strokeStyle = c.line; ctx.lineWidth = 1;
      ctx.beginPath(); ctx.moveTo(gutter, Math.round(y) + .5); ctx.lineTo(width, Math.round(y) + .5); ctx.stroke();
    });
    const rowFor = new Map(rows.map(row => [row.key, row]));
    // Markers come from the changing cluster, only once its traffic began, so
    // startup does not leave an unexplained line across the chart.
    const source = this.stages.at(-1);
    const firstRecord = source.store.traffic.records[0]?.dispatchedAt ?? Infinity;
    const name = pod => source.podName(pod);
    const uidByName = new Map(source.samples().flatMap(sample => sample.pods.map(pod => [pod.name, pod.uid])));
    const markers = [];
    let previous = null;
    for (const entry of source.store.timeline) {
      if (entry.time > now || (entry.type === "observed" && entry.time > now - source.lag)) continue;
      if (entry.type === "observed") {
        const changes = observedChanges(previous, entry, name).filter(change => change.kind === "ready" || change.kind === "endpoints");
        previous = entry;
        if (entry.time < firstRecord || !changes.length) continue;
        const text = changes.map(change => change.kind === "endpoints" ? plural(change.count, "endpoint")
          : `${name({ uid: change.pod })} ${change.ready ? "Ready" : "Not Ready"}`).join(" · ");
        const last = markers.at(-1);
        if (last && !last.input && entry.time - last.time < 150) last.text += ` · ${text}`;
        else markers.push({ time: entry.time + source.lag, text, input: false });
      } else if (entry.time >= firstRecord - 1000) {
        const target = entry.pod ? name({ uid: uidByName.get(entry.pod) }) : "All Pods";
        markers.push({ time: entry.time, text: `${target} probe → ${entry.probeResponseStatus}`, input: true });
      }
    }
    // Each pill takes the first row and side where it overlaps no placed
    // pill; a marker whose label cannot fit keeps its line without a label.
    const placed = [[], [], []];
    const overlaps = (row, left, right) => placed[row].some(([a, b]) => left < b + 6 && right > a - 6);
    for (const marker of markers) {
      const mx = x(marker.time);
      if (mx < gutter - 400) continue;
      if (mx >= gutter) {
        ctx.strokeStyle = marker.input ? c.wait : c.muted; ctx.lineWidth = marker.input ? 2 : 1.5;
        ctx.setLineDash(marker.input ? [4, 4] : []);
        ctx.beginPath(); ctx.moveTo(Math.round(mx) + .5, band - 4); ctx.lineTo(Math.round(mx) + .5, height - 18); ctx.stroke();
        ctx.setLineDash([]);
      }
      const w = ctx.measureText(marker.text).width + 14;
      const sides = [mx - 7, mx - w + 7].filter(left => left >= gutter && left + w <= width - 2);
      let spot = null;
      for (let row = 0; row < placed.length && !spot; row++) {
        const left = sides.find(candidate => !overlaps(row, candidate, candidate + w));
        if (left !== undefined) spot = { row, left };
      }
      if (!spot) continue;
      placed[spot.row].push([spot.left, spot.left + w]);
      const top = 3 + spot.row * 21;
      ctx.fillStyle = c.surface; ctx.strokeStyle = marker.input ? c.wait : c.line; ctx.lineWidth = 1;
      ctx.beginPath(); ctx.roundRect(spot.left + .5, top + .5, w, 18, 9); ctx.fill(); ctx.stroke();
      ctx.fillStyle = marker.input ? c.waitText : c.ink; ctx.textAlign = "left";
      ctx.fillText(marker.text, spot.left + 7, top + 10);
    }
    this.tapePills = placed;
    let active = false;
    for (const { record, stage } of records) {
      const rx = x(record.dispatchedAt);
      if (rx < gutter || record.dispatchedAt > now) continue;
      const revealed = revealTime(record, this.motion) <= now;
      if (!revealed) {
        active = true;
        const first = rows.find(row => row.stage === stage) ?? rows[0];
        ctx.strokeStyle = c.muted; ctx.lineWidth = 1.5;
        ctx.strokeRect(rx - 3, first.y - 3, 6, 6);
        continue;
      }
      const uid = record.outcome?.servedBy?.uid;
      const row = isAnswer(record) ? rowFor.get(uid) : rowFor.get("refused");
      if (!row) continue;
      ctx.fillStyle = isAnswer(record) ? c[row.hue] : c.fail;
      ctx.beginPath(); ctx.roundRect(rx - 3, row.y - 8, 6, 16, 2); ctx.fill();
    }
    ctx.fillStyle = c.muted; ctx.textAlign = "right"; ctx.textBaseline = "alphabetic";
    ctx.fillText("now", width - 6, height - 4);
    ctx.textAlign = "left";
    ctx.fillText(`−${Math.round(windowMs / 1000)} s`, gutter, height - 4);
    const answered = records.filter(({ record }) => isAnswer(record) && revealTime(record, this.motion) <= now).length;
    const refused = records.filter(({ record }) => record.outcome && !record.outcome.status && revealTime(record, this.motion) <= now).length;
    const label = records.length ? `Requests over the last ${Math.round(windowMs / 1000)} seconds: ${answered} answered, ${refused} refused. ${this.tally?.textContent ?? ""}` : "No requests sent yet.";
    if (this.tape.getAttribute("aria-label") !== label) this.tape.setAttribute("aria-label", label);
    return active || (!this.view.paused && (this.stores.some(store => store.traffic.running) || (lastEvent && now - lastEvent < windowMs)));
  }

  // Animation frames run only while something moves and the scene is visible.
  requestFrame() {
    if (this.disposed) return;
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      if (this.disposed || !this.isConnected) return;
      const now = this.viewNow();
      let active = false;
      for (const stage of this.stages) active = stage.draw(now) || active;
      if (this.tape) active = this.drawTape(now) || active;
      if (this.moment !== "lifecycle" || active) this.renderTally(now);
      if (active) this.renderLedger(now);
      if (active && this.visible && this.motion && !this.view.paused) this.requestFrame();
    });
  }
}

function closeArticle(article) {
  if (article.closed) return;
  article.closed = true;
  articles.delete(article.element);
  const views = new Set([...article.stores.values()].flatMap(store => [...store.views]));
  for (const store of article.stores.values()) {
    store.closed = true;
    store.mutationGeneration++;
    store.traffic.running = false;
    store.cancelWaits();
    store.unsubscribeResources?.();
    store.unsubscribeResources = null;
    store.unsubscribeProbes?.();
    store.unsubscribeProbes = null;
    article.ownership.retired.add(store);
    if (store.lab || store.initialization) article.ownership.drainingStores.add(store);
  }
  for (const view of views) {
    view.disposed = true;
    view.disconnectedCallback();
    for (const button of view.querySelectorAll("button")) {
      button.removeEventListener("click", view);
      button.disabled = true;
    }
  }
  for (const store of article.stores.values()) {
    store.views.clear();
  }
  if (!articles.size) observer.disconnect();
}

function dispose(root) {
  if (!(root instanceof Element) || !root.hasAttribute("data-markata-k8s-scope")) {
    return Promise.reject(new TypeError("Expected an explicit Kubernetes lab scope root."));
  }
  const article = articles.get(root);
  if (article) closeArticle(article);
  const ownership = scopeOwnership.get(root);
  if (!ownership) return Promise.resolve();
  if (ownership.disposal) return ownership.disposal;
  ownership.disposal = Promise.all([...ownership.retired].map(async store => {
    await store.initialization?.catch(() => {});
    await store.closeLab();
    if (store.lab) {
      await store.lab.cleanupCompletion();
      if (store.lab) throw new Error("Cleanup is not confirmed.");
    }
    ownership.ownedLabs.delete(store);
    ownership.drainingStores.delete(store);
    ownership.retired.delete(store);
  })).then(() => {}, () => {
    const message = "Unable to close Kubernetes labs. Retry disposal or reload the page.";
    for (const store of ownership.retired) store.message = message;
    const diagnostic = document.createElement("p");
    diagnostic.setAttribute("role", "alert");
    diagnostic.textContent = message;
    root.append(diagnostic);
    throw new Error(message);
  }).finally(() => {
    ownership.disposal = null;
    notifyArticles();
  });
  return ownership.disposal;
}

// Detachment and browser exit are backups to the host's explicit disposal.
const observer = new MutationObserver(() => {
  for (const article of [...articles.values()]) {
    if (article.connected) continue;
    void dispose(article.element).catch(error => console.error(error.message));
  }
});
function observeScopes() {
  observer.observe(document.documentElement, { childList: true, subtree: true });
}
window.addEventListener("pagehide", event => {
  if (event.persisted) return;
  pageClosing = true;
  observer.disconnect();
  for (const article of [...articles.values()]) void dispose(article.element).catch(error => console.error(error.message));
});
globalThis.markataKubernetesLabs = Object.freeze({ version: 1, dispose });
for (const [name, component] of [
  ["markata-k8s-view", class extends LabComponent {}],
  ["markata-k8s-topology", class extends LabComponent {}],
  ["markata-k8s-action", class extends LabComponent {}],
  ["markata-k8s-traffic", TrafficComponent],
  ["markata-k8s-readiness", ReadinessComponent],
  ["markata-k8s-workspace", WorkspaceComponent],
  ["markata-k8s-scene", SceneComponent],
  ["markata-k8s-job", JobComponent],
  ["markata-k8s-cronjob", CronJobComponent],
  ["markata-k8s-volume", VolumeComponent],
]) {
  if (!customElements.get(name)) customElements.define(name, component);
}
}
