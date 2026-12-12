// Each article owns its clusters. Removing a view only removes its subscription.
const articles = new Map();
const ownedLabs = new Set();
const drainingStores = new Set();
const maxLabsPerPage = 2;
const maxTrafficHistory = 6;
let pageClosing = false;
let nextReasonId = 0;
let nextReadinessDescriptionID = 0;
let nextWorkspaceDiagnosticID = 0;
let nextSceneID = 0;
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
    this.traffic = { running: false, inFlight: false, maxInFlight: 0, sent: 0, batch: 0, nextID: 0, records: [], dropped: 0, stopReason: "", lastDispatchAt: -Infinity, streamStartID: 0 };
    this.probes = [];
    this.nodeNames = [];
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
    if (this.probes.length > probeRecordLimit) this.probes.shift();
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
    const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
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
    if (ownedLabs.size < maxLabsPerPage) return "";
    if ([...drainingStores].some(store => store.cleanupError !== null)) {
      return "Cluster cleanup from a previous preview failed. Reload the page to start again.";
    }
    if (drainingStores.size) {
      return "Waiting for clusters from the previous preview to close. Reload the page if cleanup stalls.";
    }
    return "This page already has two cluster instances. Reset the experiment or reload the page.";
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

  async perform(operation, { pod } = {}) {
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
    const mutationGeneration = ["start", "fail-readiness", "restore-readiness", "repair-selector"].includes(operation)
      ? this.beginMutation() : null;
    this.busy = true;
    this.activeOperation = operation;
    this.operationError = null;
    if (operation === "request") this.requestPending = true;
    const readinessWindow = this.readinessProbe && (operation === "fail-readiness" || operation === "restore-readiness")
      ? { start: performance.now(), end: null, pod: pod ?? null } : null;
    if (readinessWindow) {
      this.readinessWindows.push(readinessWindow);
      if (this.readinessWindows.length > timelineLimit) this.readinessWindows.shift();
    }
    this.notify();
    try {
      if (operation === "start") {
        this.message = "Starting cluster…";
        this.notify();
        const { openLab } = await import("./engine.mjs");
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
            this.message = String(error);
            this.notify();
          },
          onCloseStart: () => {
            this.clearWorkloadObservations();
            this.notify();
          },
        });
        this.lab = lab;
        ownedLabs.add(this);
        this.unsubscribeProbes = lab.subscribeProbeResults(result => {
          if (this.closed || !this.article.connected || this.cleanup || this.cleanupError !== null) return;
          this.recordProbe(result);
          this.notify();
        });
        const resourceKinds = ["deployments", "replicasets", "pods", "services", "endpointslices"];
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
        this.pushTimeline({ type: "input", probeResponseStatus: 503, pod: pod ?? null });
        this.notify();
        await failing;
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.probeChanged = true;
        this.message = "Readiness probe failed";
      } else if (operation === "restore-readiness" && this.lab && this.readinessProbe) {
        this.message = "Restoring readiness probe…";
        const restoring = pod === undefined ? this.lab.setProbeFailed(false) : this.lab.setProbeFailed(false, pod);
        this.pushTimeline({ type: "input", probeResponseStatus: 200, pod: pod ?? null });
        this.notify();
        await restoring;
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.probeChanged = true;
        this.message = "Readiness probe restored";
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
      const failure = primaryError instanceof Error ? primaryError.message : String(primaryError);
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
          const cleanup = closeError instanceof Error ? closeError.message : String(closeError);
          this.operationError = { operation, message: `${failure}; cleanup failed: ${cleanup}` };
          this.message = `Cluster start failed and cleanup failed: ${cleanup}`;
        }
      }
    } finally {
      if (operation === "request") this.requestPending = false;
      if (readinessWindow) readinessWindow.end = performance.now();
      if (ownsBusyState) {
        this.busy = false;
        this.activeOperation = null;
      }
      this.notify();
    }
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
    ownedLabs.delete(this);
    drainingStores.delete(this);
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
  const article = element.closest("article") || document;
  if (!articles.has(article)) articles.set(article, new ArticleStore(article));
  return articles.get(article);
}

function storeForCluster(article, cluster, fixture = "readiness-probe") {
  const { stores } = article;
  if (!stores.has(cluster)) stores.set(cluster, new ClusterStore(article, fixture));
  return stores.get(cluster);
}

class LabComponent extends HTMLElement {
  connectedCallback() {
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

class WorkspaceComponent extends HTMLElement {
  connectedCallback() {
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
      store.operationError = { operation, message: error.message };
      this.localDiagnostic = `Not confirmed: ${error.message}`;
    } finally {
      store.busy = false;
      store.activeOperation = null;
      store.notify();
      this.render();
    }
  }

  async waitForObserved(desired, previousUIDs) {
    const deadline = Date.now() + 15000;
    while (Date.now() < deadline) {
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
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    throw new Error("Apply was sent, but the expected Pod, Service, and EndpointSlice state did not converge before the deadline.");
  }

  async waitForReplacement(previousUIDs, deletedUID) {
    const deadline = Date.now() + 15000;
    while (Date.now() < deadline) {
      const pods = this.store.lab?.resourceSnapshot("pods") || [];
      const uids = pods.map(pod => pod.metadata?.uid);
      if (uids.length === previousUIDs.length && !uids.includes(deletedUID) && uids.some(uid => !previousUIDs.includes(uid))) return;
      await new Promise(resolve => setTimeout(resolve, 100));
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
    if (!this.store) return;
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
    if (!this.isConnected || !this.store) return;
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
// Only changes a reader can see consume a lifecycle hold.
const visibleKey = sample => JSON.stringify([sample.endpoints, sample.pods.map(pod => [pod.uid, pod.node, pod.phase, pod.ready])]);
// Route scenes show observations this long after they arrive, so a probe
// pulse can land before the Ready change it caused.
const sceneLagMs = 300;
const tapeWindowMs = 20000;
const motion = Object.freeze({ gather: 200, toService: 520, toPod: 420, react: 110, back: 760, fall: 760, ring: 720, pulse: 260, wire: 520, twang: 620 });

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

const shortName = name => name ? `…${name.slice(name.lastIndexOf("-") + 1)}` : "";
const seconds = ms => `+${(ms / 1000).toFixed(2)} s`;
const phaseLabel = pod => !pod ? "Not observed" : pod.phase === "Unknown" ? "No phase yet" : pod.phase;

function outcomeKind(record, podUIDs) {
  const outcome = record.outcome;
  if (!outcome) return "pending";
  if (outcome.status >= 200 && outcome.status < 300) return outcome.servedBy?.uid && podUIDs.has(outcome.servedBy.uid) ? "answered" : "unattributed";
  if (outcome.status) return "error-response";
  return "refused";
}

function describeOutcome(record) {
  const outcome = record?.outcome;
  if (!record) return "Not sent";
  if (!outcome) return "In flight";
  if (outcome.status) return `HTTP ${outcome.status} · ${outcome.servedBy ? shortName(outcome.servedBy.name) : "Pod unknown"}`;
  return outcome.code === "ECONNREFUSED" ? "Refused (ECONNREFUSED)" : `Failed (${outcome.code})`;
}

// Describe what changed between two observed samples, in reading order.
function observedChanges(previous, sample) {
  const changes = [];
  const before = new Map((previous?.pods ?? []).map(pod => [pod.uid, pod]));
  for (const pod of sample.pods) {
    const old = before.get(pod.uid);
    const name = shortName(pod.name);
    if (!old) changes.push({ pod: pod.uid, text: `Pod ${pod.name} observed${pod.phase === "Unknown" ? ", no phase yet" : ""}` });
    if (pod.node && pod.node !== old?.node) changes.push({ pod: pod.uid, kind: "node", text: `${name} scheduled to ${pod.node}` });
    if (pod.phase !== "Unknown" && pod.phase !== old?.phase) changes.push({ pod: pod.uid, kind: "phase", text: `${name} phase ${pod.phase}` });
    if (old && pod.ready !== old.ready) changes.push({ pod: pod.uid, kind: "ready", text: `${name} Ready ${pod.ready ? "True" : "False"}` });
    if (!old && pod.ready) changes.push({ pod: pod.uid, kind: "ready", text: `${name} Ready True` });
    if (old?.restartCount != null && pod.restartCount !== old.restartCount) changes.push({ pod: pod.uid, text: `${name} restartCount ${pod.restartCount}` });
  }
  const now = new Set(sample.pods.map(pod => pod.uid));
  for (const old of before.values()) if (!now.has(old.uid)) changes.push({ pod: old.uid, text: `${shortName(old.name)} no longer observed` });
  if (sample.endpoints !== null && sample.endpoints !== (previous?.endpoints ?? null)) {
    changes.push({ kind: previous?.endpoints == null ? "initial-endpoints" : "endpoints", text: `EndpointSlice: ${sample.endpoints} ready endpoint${sample.endpoints === 1 ? "" : "s"}` });
  }
  return changes;
}

// One cluster's stage: node lanes, Pods, wires, packets, probe pulses, tape.
class SceneStage {
  constructor(host, root, store, options) {
    this.host = host;
    this.root = root;
    this.store = store;
    this.route = options.route;
    this.probeControls = options.probeControls;
    this.stage = root.querySelector("[data-stage]");
    for (const node of this.stage.querySelectorAll("[data-static]")) node.remove();
    this.dock = this.stage.querySelector("[data-dock] [data-lane-pods]");
    this.lanes = [...this.stage.querySelectorAll("[data-node-slot]")];
    this.readout = Object.fromEntries([...root.querySelectorAll("[data-readout]")].map(node => [node.dataset.readout, node]));
    this.endpointLabel = root.querySelector("[data-endpoint-label]");
    this.tally = root.querySelector("[data-tally]");
    this.pods = new Map();
    this.canvas = document.createElement("canvas");
    this.canvas.className = "k8s-scene__canvas";
    this.canvas.setAttribute("aria-hidden", "true");
    this.stage.append(this.canvas);
    const track = root.querySelector("[data-tape-track]");
    if (track) {
      track.replaceChildren();
      this.tape = document.createElement("canvas");
      this.tape.setAttribute("role", "img");
      track.append(this.tape);
    }
    if (this.route) this.actors = Object.fromEntries([...this.stage.querySelectorAll("[data-actor]")].map(node => [node.dataset.actor, node]));
    this.displayed = -1;
    this.displayedAt = -Infinity;
    this.generation = undefined;
  }

  get motion() { return this.host.motion; }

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
      if (index < samples.length - 1 && !this.host.view.paused) this.host.wake(samples[index + 1].time + sceneLagMs - now);
      this.displayed = index;
      return samples[index] ?? null;
    }
    if (!this.motion || !this.host.visible) {
      this.displayed = samples.length - 1;
      return samples.at(-1) ?? null;
    }
    if (this.displayed > samples.length - 1) this.displayed = samples.length - 1;
    if (this.displayed < samples.length - 1 && now - this.displayedAt >= sceneDwellMs) {
      const shown = this.displayed >= 0 ? visibleKey(samples[this.displayed]) : null;
      this.displayed++;
      while (this.displayed < samples.length - 1 && visibleKey(samples[this.displayed]) === shown) this.displayed++;
      this.displayedAt = now;
    }
    if (this.displayed < samples.length - 1) this.host.wake(sceneDwellMs - (now - this.displayedAt));
    return samples[this.displayed] ?? null;
  }

  render(now) {
    const store = this.store;
    const started = Boolean(store.lab) && !store.cleanupReason;
    const sample = started ? this.currentSample(now) : null;
    this.sample = sample;
    const nodeNames = started ? store.nodeNames : [];
    this.lanes.forEach((lane, index) => {
      const name = nodeNames[index];
      lane.dataset.node = name ?? "";
      lane.hidden = Boolean(nodeNames.length) && !name;
      this.host.setText(lane.querySelector(".k8s-scene__node-name"), name ?? "node");
    });
    const pods = sample?.pods ?? [];
    const seen = new Set();
    let moved = false;
    for (const pod of pods) {
      seen.add(pod.uid);
      const card = this.podCard(pod);
      const listed = Boolean(sample.endpointUIDs?.includes(pod.uid));
      card.dataset.phase = pod.phase;
      card.dataset.ready = String(pod.ready);
      card.dataset.endpoint = String(listed);
      const failing = (store.observedState?.failingProbePods ?? []).includes(pod.name);
      card.dataset.probeInput = failing ? "503" : "200";
      this.host.setText(card.querySelector(".k8s-pod__phase"), phaseLabel(pod));
      this.host.setText(card.querySelector(".k8s-pod__lamp"), pod.phase === "Running" && !pod.ready ? "Not Ready" : "Ready");
      this.host.setText(card.querySelector(".k8s-pod__meta"), `${pod.node ?? "Not scheduled"} · restarts ${pod.restartCount ?? 0}`);
      const button = card.querySelector("button");
      if (button) {
        const busy = store.busy || Boolean(this.host.article.resetPhase);
        const settled = pod.phase === "Running" && pod.ready === listed && pod.ready === !failing;
        this.host.setText(button, failing ? "Restore probe" : "Fail probe");
        button.dataset.operation = failing ? "restore-readiness" : "fail-readiness";
        button.setAttribute("aria-label", `${failing ? "Restore" : "Fail"} the readiness probe of Pod ${pod.name}`);
        button.setAttribute("aria-disabled", String(busy || !settled || !store.startConverged));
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
    const ready = pods.filter(pod => pod.ready).length;
    if (this.readout.ready) {
      this.host.setText(this.readout.ready, sample && pods.length ? `${ready} of ${pods.length}` : "Not observed");
      this.readout.ready.dataset.tone = !pods.length ? "neutral" : ready === pods.length ? "ok" : "wait";
    }
    if (this.readout.endpoints) {
      const count = sample?.endpoints;
      this.host.setText(this.readout.endpoints, count ?? "Not observed");
      this.readout.endpoints.dataset.tone = count == null ? "neutral" : count === pods.length && count ? "ok" : "wait";
    }
    if (this.endpointLabel) {
      this.host.setText(this.endpointLabel, sample?.endpoints == null ? "Endpoints not observed" : `${sample.endpoints} ready endpoint${sample.endpoints === 1 ? "" : "s"}`);
    }
    const last = store.traffic.records.findLast(record => record.outcome && record.resolvedAt <= now) ?? null;
    if (this.readout.request) {
      this.host.setText(this.readout.request, describeOutcome(last));
      this.readout.request.dataset.tone = !last ? "neutral" : last.outcome.status >= 200 && last.outcome.status < 300 ? "ok" : "fail";
    }
    if (this.tally) this.host.setText(this.tally, this.tallyText());
    if (moved) this.layout();
  }

  tallyText() {
    const traffic = this.store.traffic;
    const view = this.host.viewNow();
    const records = traffic.records.filter(record => record.id > traffic.streamStartID && record.outcome && record.resolvedAt <= view);
    if (!records.length) return "No traffic yet.";
    const counts = new Map();
    let refused = 0;
    for (const record of records) {
      if (record.outcome.status >= 200 && record.outcome.status < 300) {
        const name = record.outcome.servedBy ? shortName(record.outcome.servedBy.name) : "Pod unknown";
        counts.set(name, (counts.get(name) ?? 0) + 1);
      } else refused++;
    }
    const names = [...new Set([...(this.sample?.pods ?? []).map(pod => shortName(pod.name)), ...counts.keys()])].sort();
    return `${records.length} sent · ${names.map(name => `${name} answered ${counts.get(name) ?? 0}`).join(" · ")} · refused ${refused}`;
  }

  podCard(pod) {
    let card = this.pods.get(pod.uid);
    if (card) return card;
    card = document.createElement("article");
    card.className = `k8s-pod ${this.route ? "k8s-pod--compact" : "k8s-pod--large"}`;
    card.dataset.podUid = pod.uid;
    const cut = pod.name.lastIndexOf("-") + 1;
    card.innerHTML = `<p class="k8s-pod__head"><span class="k8s-pod__kind">Pod</span> <span class="k8s-pod__name"><span class="k8s-pod__prefix"></span><span class="k8s-pod__suffix"></span></span></p>`
      + (this.route ? `<p class="k8s-pod__state"><span class="k8s-pod__phase"></span> <span class="k8s-pod__lamp"></span></p>`
        : `<ol class="k8s-pod__rail" aria-label="Pod phase and Ready condition"><li data-step="Pending">Pending</li><li data-step="Running">Running</li><li data-step="Ready" class="k8s-pod__lamp"></li></ol><span class="k8s-pod__phase" hidden></span>`)
      + `<p class="k8s-pod__meta"></p>`;
    card.querySelector(".k8s-pod__prefix").textContent = pod.name.slice(0, cut);
    card.querySelector(".k8s-pod__suffix").textContent = pod.name.slice(cut);
    card.querySelector(".k8s-pod__name").title = pod.name;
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
      { transform: `translate(${first.left - last.left}px, ${first.top - last.top}px) scale(1.02)` },
      { transform: "translate(0, 0) scale(1)" },
    ], { duration: 680, easing: "cubic-bezier(.22, 1, .36, 1)" });
    this.settleUntil = performance.now() + 700;
    return true;
  }

  get lag() { return this.motion && this.host.visible ? sceneLagMs : 0; }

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

  landingTime(record) {
    const atService = motion.gather + motion.toService;
    const resolved = record.resolvedAt === null ? Infinity : record.resolvedAt - record.dispatchedAt;
    return record.dispatchedAt + Math.max(atService, resolved) + motion.toPod;
  }

  layout() {
    const box = this.stage.getBoundingClientRect();
    if (!box.width) return;
    const ratio = window.devicePixelRatio || 1;
    this.canvas.width = Math.round(box.width * ratio);
    this.canvas.height = Math.round(box.height * ratio);
    const rect = node => {
      const r = node.getBoundingClientRect();
      return { radius: parseFloat(getComputedStyle(node).borderTopLeftRadius) || 6, left: r.left - box.left, right: r.right - box.left, top: r.top - box.top, bottom: r.bottom - box.top, cx: (r.left + r.right) / 2 - box.left, cy: (r.top + r.bottom) / 2 - box.top };
    };
    const g = { ratio, width: box.width, height: box.height, pods: new Map() };
    if (this.route) {
      g.client = rect(this.actors.client);
      g.service = rect(this.actors.service);
      g.vertical = g.service.top >= g.client.bottom - 4 || this.lanes[0].getBoundingClientRect().top - box.top >= g.service.bottom - 4;
      g.clientOut = g.vertical && g.service.top >= g.client.bottom - 4 ? { x: g.client.cx, y: g.client.bottom } : { x: g.client.right, y: g.client.cy };
      g.serviceIn = g.vertical && g.service.top >= g.client.bottom - 4 ? { x: g.service.cx, y: g.service.top } : { x: g.service.left, y: g.service.cy };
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
      g.pods.set(uid, { rect: r, lamp, kubelet, socket, path });
    }
    this.geometry = g;
    if (this.tape) {
      const tapeBox = this.tape.parentElement.getBoundingClientRect();
      this.tape.width = Math.round(tapeBox.width * ratio);
      this.tape.height = Math.round(tapeBox.height * ratio);
    }
  }

  // The endpoint wire bows briefly when a packet lands: an underdamped spring.
  wirePoints(uid, now) {
    const pod = this.geometry.pods.get(uid);
    if (!pod?.path) return null;
    const { a, c1, c2, b } = pod.path;
    let hit = -Infinity;
    for (const record of this.store.traffic.records) {
      if (record.outcome?.servedBy?.uid !== uid || !(record.outcome.status >= 200 && record.outcome.status < 300)) continue;
      const landed = this.landingTime(record);
      if (landed <= now && landed > hit) hit = landed;
    }
    const age = (now - hit) / 1000;
    let bow = 0;
    if (age < motion.twang / 1000) bow = 5 * Math.exp(-age / .16) * Math.sin(age * 2 * Math.PI * 5.5);
    const dx = b.x - a.x, dy = b.y - a.y, length = Math.hypot(dx, dy) || 1;
    const n = { x: -dy / length * bow, y: dx / length * bow };
    return bezier(a, { x: c1.x + n.x, y: c1.y + n.y }, { x: c2.x + n.x, y: c2.y + n.y }, b);
  }

  // One request's position at a given age. A pure function of its record.
  packet(record, age, now) {
    const g = this.geometry;
    const kind = outcomeKind(record, new Set(g.pods.keys()));
    const atService = motion.gather + motion.toService;
    const resolved = record.resolvedAt === null ? Infinity : record.resolvedAt - record.dispatchedAt;
    const decision = Math.max(atService, resolved);
    const toService = [g.clientOut, g.serviceIn];
    if (age < motion.gather) return { phase: "gather", point: g.clientOut, g: cubicOut(age / motion.gather), kind };
    if (age < atService) return { phase: "travel", path: toService, t: smootherstep((age - motion.gather) / motion.toService), start: motion.gather, duration: motion.toService, kind, tone: "request" };
    if (age < decision) return { phase: "hold", point: g.serviceIn, kind };
    const since = age - decision;
    if (kind === "answered") {
      const uid = record.outcome.servedBy.uid;
      const toPod = this.wirePoints(uid, now) ?? [g.serviceOut, g.pods.get(uid).socket];
      const landAt = decision + motion.toPod;
      if (since < motion.toPod) return { phase: "travel", path: toPod, t: smootherstep(since / motion.toPod), start: decision, duration: motion.toPod, kind, tone: "request", uid };
      const back = [...toPod].reverse().concat([g.serviceIn, g.clientOut]);
      const returning = since - motion.toPod - motion.react;
      if (returning < 0) return { phase: "land", point: toPod.at(-1), landed: { at: landAt, point: toPod.at(-1), uid }, kind };
      if (returning < motion.back) return { phase: "travel", path: back, t: smootherstep(returning / motion.back), start: landAt + motion.react, duration: motion.back, kind, tone: "response", landed: { at: landAt, point: toPod.at(-1), uid } };
      return { phase: "done", landed: { at: landAt + motion.react + motion.back, point: g.clientOut }, kind, end: landAt + motion.react + motion.back + motion.ring };
    }
    if (kind === "unattributed" || kind === "error-response") {
      const back = [g.serviceIn, g.clientOut];
      const landed = { at: decision, point: g.serviceIn, dashed: kind === "unattributed" };
      const returning = since - motion.react;
      const duration = motion.back * .6;
      if (returning < 0) return { phase: "land", point: g.serviceIn, landed, kind };
      if (returning < duration) return { phase: "travel", path: back, t: smootherstep(returning / duration), start: decision + motion.react, duration, kind, tone: kind === "unattributed" ? "response" : "fail", landed };
      return { phase: "done", landed: { at: decision + motion.react + duration, point: g.clientOut }, kind, end: decision + motion.react + duration + motion.ring };
    }
    // Refused: the request drops below the Service it could not pass.
    const landed = { at: decision, point: g.serviceIn, hit: true };
    if (since < motion.fall) {
      const s = since / 1000;
      return { phase: "fall", point: { x: g.serviceIn.x - (g.vertical ? -18 : 30) * s, y: g.serviceIn.y + 460 * s * s }, fade: 1 - since / motion.fall, landed, kind };
    }
    return { phase: "done", landed, kind, end: decision + motion.ring };
  }

  draw(now) {
    if (!this.geometry || this.layoutStale) { this.layout(); this.layoutStale = false; }
    const g = this.geometry;
    if (!g) return false;
    const ctx = this.canvas.getContext("2d");
    const c = this.host.colors();
    const store = this.store;
    ctx.setTransform(g.ratio, 0, 0, g.ratio, 0, 0);
    ctx.clearRect(0, 0, g.width, g.height);
    const started = Boolean(store.lab) && !store.cleanupReason;
    let active = this.settleUntil > now;
    const stroke = (points, color, width, dash = []) => {
      if (points.length < 2) return;
      ctx.beginPath(); ctx.setLineDash(dash); ctx.strokeStyle = color; ctx.lineWidth = width; ctx.lineCap = "round";
      ctx.moveTo(points[0].x, points[0].y);
      for (const point of points.slice(1)) ctx.lineTo(point.x, point.y);
      ctx.stroke(); ctx.setLineDash([]);
    };
    const ring = (point, age, color, dashed) => {
      const q = age / motion.ring;
      if (q < 0 || q >= 1) return;
      const opening = smootherstep(q / .24);
      ctx.beginPath(); ctx.setLineDash(dashed ? [2, 3] : []);
      ctx.strokeStyle = color; ctx.globalAlpha = (1 - .734 * opening) * (1 - q) ** 2.52;
      ctx.lineWidth = 4 - 2.5 * opening;
      ctx.arc(point.x, point.y, 2 + 2 * opening + 9.1 * (1 - (1 - q) ** 2), 0, Math.PI * 2); ctx.stroke();
      ctx.globalAlpha = 1; ctx.setLineDash([]);
    };
    const glows = [];
    const flash = (point, amount) => glows.push({ point, amount });

    if (this.route) {
      // NodePort path from client to Service draws on once the Service is observed.
      const front = this.frontWireValue(now);
      if (front > 0 && front < 1) active = true;
      stroke([g.clientOut, g.serviceIn], c.line, 1.25, started ? [] : [3, 5]);
      if (front > 0) stroke(slice([g.clientOut, g.serviceIn], front), c.muted, 1.5);
      const labels = new Map((store.resourceSnapshots.pods ?? []).map(pod => [pod.metadata?.uid, pod.metadata?.labels]));
      const selector = store.resourceSnapshots.services?.find(item => item.metadata?.name === "web")?.spec?.selector;
      for (const [uid, pod] of g.pods) {
        const points = this.wirePoints(uid, now);
        const podLabels = labels.get(uid);
        if (selector && podLabels && Object.entries(selector).every(([key, value]) => podLabels[key] === value)) stroke(points, c.muted, 1, [2, 5]);
        const { value, moving } = this.wireState(uid, now);
        if (moving) active = true;
        if (value > .001) {
          const drawn = slice(points, value);
          stroke(drawn, c.ok, 2.25);
          const end = drawn.at(-1);
          ctx.beginPath(); ctx.fillStyle = c.ok; ctx.arc(end.x, end.y, 2.6, 0, Math.PI * 2); ctx.fill();
        }
      }
    }

    // Kubelet probe pulses: each observed result travels from the node's
    // kubelet to the Pod's lamp, landing sceneLagMs after it was observed.
    if (started && this.motion) {
      for (const probe of store.probes) {
        const pod = g.pods.get(probe.pod.uid);
        if (!pod?.kubelet) continue;
        const landAt = probe.time + sceneLagMs;
        const age = now - (landAt - motion.pulse);
        if (probe.time > now) continue;
        if (age < 0) { active = true; continue; }
        if (age > motion.pulse + motion.ring) continue;
        active = true;
        const tone = probe.status === 200 ? c.ok : c.fail;
        const from = { x: pod.kubelet.cx, y: pod.kubelet.bottom };
        const to = { x: pod.lamp.left + 6, y: pod.lamp.cy };
        const path = [from, { x: from.x, y: to.y }, to];
        if (age < motion.pulse) {
          const t = smootherstep(age / motion.pulse);
          for (let i = 5; i >= 1; i--) {
            ctx.globalAlpha = .6 * (1 - i / 6) ** 1.6;
            stroke([at(path, Math.max(0, t - i * .05)), at(path, Math.max(0, t - (i - 1) * .05))], tone, 1.4);
          }
          ctx.globalAlpha = 1;
          const point = at(path, t);
          ctx.beginPath(); ctx.fillStyle = tone; ctx.arc(point.x, point.y, 2.4, 0, Math.PI * 2); ctx.fill();
        } else ring(to, age - motion.pulse, tone);
      }
    }

    if (this.route && started && this.motion) {
      for (const record of store.traffic.records) {
        const age = now - record.dispatchedAt;
        if (age < 0 || (age > 4200 && record.outcome)) continue;
        const frame = this.packet(record, age, now);
        if (frame.landed) {
          const since = age - frame.landed.at;
          ring(frame.landed.point, since, frame.landed.hit ? c.fail : frame.kind === "answered" ? c.ok : c.muted, frame.landed.dashed);
          if (since >= 0 && since < 500) flash(frame.landed.point, (1 - since / 500) ** 2);
          if (frame.landed.dashed && since < 900) {
            ctx.font = c.font; ctx.fillStyle = c.muted; ctx.textAlign = "center";
            ctx.fillText("Pod unknown", g.service.cx, g.service.top - 6);
          }
        }
        if (frame.phase === "done") { if (age < frame.end) active = true; continue; }
        active = true;
        const tone = frame.tone === "fail" || frame.kind === "refused" ? c.fail : frame.tone === "response" ? c.ok : c.accent;
        let point = frame.point;
        if (frame.path) {
          point = at(frame.path, frame.t);
          // The trail cools behind the packet: its own recent positions.
          for (let i = 7; i >= 1; i--) {
            const t0 = smootherstep((age - frame.start - i * 24) / frame.duration);
            const t1 = smootherstep((age - frame.start - (i - 1) * 24) / frame.duration);
            if (t1 <= 0) continue;
            ctx.globalAlpha = .7 * (1 - i / 8) ** 1.7;
            stroke([at(frame.path, t0), at(frame.path, t1)], tone, 1.8);
          }
          ctx.globalAlpha = 1;
        }
        if (frame.phase === "gather") {
          ctx.beginPath(); ctx.globalAlpha = .5 * Math.sin(Math.PI * frame.g); ctx.fillStyle = c.accent;
          ctx.arc(point.x, point.y, 4 + 12 * (1 - frame.g), 0, Math.PI * 2); ctx.fill(); ctx.globalAlpha = 1;
        }
        if (frame.phase === "hold") {
          ctx.beginPath(); ctx.strokeStyle = c.accent; ctx.lineWidth = 1;
          ctx.arc(point.x, point.y, 6 + 2 * Math.sin(age / 160), 0, Math.PI * 2); ctx.stroke();
        }
        ctx.globalAlpha = frame.phase === "gather" ? frame.g ** 1.5 : frame.fade ?? 1;
        ctx.beginPath(); ctx.fillStyle = frame.kind === "refused" && frame.phase === "fall" ? c.fail : c.signal;
        ctx.arc(point.x, point.y, frame.phase === "gather" ? 4.2 * frame.g : 4.2, 0, Math.PI * 2); ctx.fill();
        ctx.globalAlpha = 1;
        flash(point, frame.phase === "fall" ? .35 : .85);
      }
    } else if (this.route && started) {
      // Reduced motion: mark the latest outcome on its path without travel.
      const record = store.traffic.records.findLast(item => item.outcome && item.resolvedAt <= now);
      if (record) {
        const kind = outcomeKind(record, new Set(g.pods.keys()));
        if (kind === "answered") {
          stroke([g.clientOut, g.serviceIn], c.ok, 2.25);
          const points = this.wirePoints(record.outcome.servedBy.uid, now);
          if (points) stroke(points, c.ok, 3);
        } else if (kind === "refused") {
          stroke([g.clientOut, g.serviceIn], c.fail, 2.25);
          ctx.font = c.font; ctx.fillStyle = c.fail; ctx.textAlign = "center";
          ctx.fillText("refused", g.service.cx, g.service.bottom + 14);
        } else stroke([g.clientOut, g.serviceIn], c.ok, 2.25);
      }
    }

    // Light is local: a packet lights only the borders nearest to it.
    const boxes = this.route ? [g.client, g.service, ...[...g.pods.values()].map(pod => pod.rect)] : [];
    for (const { point, amount } of glows) {
      for (const r of boxes) {
        const dx = Math.max(r.left - point.x, 0, point.x - r.right), dy = Math.max(r.top - point.y, 0, point.y - r.bottom);
        if (Math.hypot(dx, dy) > 56) continue;
        const light = ctx.createRadialGradient(point.x, point.y, 0, point.x, point.y, 56);
        light.addColorStop(0, c.accent); light.addColorStop(.3, c.accent); light.addColorStop(1, "transparent");
        ctx.globalAlpha = .6 * amount; ctx.strokeStyle = light; ctx.lineWidth = 1.5;
        ctx.beginPath(); ctx.roundRect(r.left + .5, r.top + .5, r.right - r.left - 1, r.bottom - r.top - 1, r.radius); ctx.stroke();
        ctx.globalAlpha = 1;
      }
    }
    if (this.tape && this.drawTape(now)) active = true;
    return active;
  }

  // Requests over time, one row per answering Pod. Ticks sit at dispatch time;
  // markers are observed changes or probe inputs on the same axis.
  drawTape(now) {
    const store = this.store;
    const ratio = this.geometry.ratio;
    const width = this.tape.width / ratio, height = this.tape.height / ratio;
    if (!width) return false;
    const ctx = this.tape.getContext("2d");
    const c = this.host.colors();
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.clearRect(0, 0, width, height);
    const records = store.traffic.records;
    const lastEvent = Math.max(records.at(-1)?.resolvedAt ?? 0, records.at(-1)?.dispatchedAt ?? 0, store.timeline.at(-1)?.time ?? 0);
    const windowMs = width < 420 ? tapeWindowMs * .6 : tapeWindowMs;
    // Paired lanes share one clock so their ticks line up.
    const head = this.motion || this.host.view.paused ? now : this.host.tapeHead?.() ?? (lastEvent || now);
    const gutter = 52;
    const x = time => width - 8 - (head - time) / windowMs * (width - gutter - 8);
    const pods = [...(this.sample?.pods ?? [])].sort((a, b) => a.name.localeCompare(b.name));
    const rows = [...pods.map(pod => ({ key: pod.uid, label: shortName(pod.name) })), { key: "refused", label: "refused" }];
    const top = 40, rowHeight = Math.max(12, Math.min(18, (height - top - 14) / rows.length));
    ctx.font = c.font; ctx.textBaseline = "middle";
    rows.forEach((row, index) => {
      const y = top + index * rowHeight + rowHeight / 2;
      ctx.fillStyle = row.key === "refused" ? c.fail : c.muted; ctx.textAlign = "left";
      ctx.fillText(row.label, 4, y);
      ctx.strokeStyle = c.line; ctx.lineWidth = 1;
      ctx.beginPath(); ctx.moveTo(gutter, Math.round(y) + .5); ctx.lineTo(width, Math.round(y) + .5); ctx.stroke();
      row.y = y;
    });
    const rowFor = new Map(rows.map(row => [row.key, row]));
    // Markers: merge changes observed within one burst; skip initial state.
    const markers = [];
    let previous = null;
    for (const entry of store.timeline) {
      if (entry.time > now || (entry.type === "observed" && entry.time > now - this.lag)) continue;
      let text = "";
      if (entry.type === "input") text = `${entry.pod ? shortName(entry.pod) : "all"} probe → ${entry.probeResponseStatus}`;
      else {
        const initial = previous === null;
        const changes = observedChanges(previous, entry).filter(change => change.kind === "ready" || change.kind === "endpoints");
        previous = entry;
        if (initial || !changes.length) continue;
        text = changes.map(change => change.text.replace("EndpointSlice: ", "").replace(" ready endpoint", " endpoint")).join(" · ");
      }
      const input = entry.type === "input";
      const last = markers.at(-1);
      if (last && !input && !last.input && entry.time - last.time < 120) last.text += ` · ${text}`;
      else markers.push({ time: entry.time, text, input });
    }
    ctx.textBaseline = "alphabetic";
    const labelRows = [-Infinity, -Infinity, -Infinity];
    for (const marker of markers) {
      const mx = x(marker.time);
      if (mx < gutter - 200) continue;
      if (mx >= gutter) {
        ctx.strokeStyle = marker.input ? c.wait : c.muted;
        ctx.setLineDash(marker.input ? [3, 3] : []);
        ctx.beginPath(); ctx.moveTo(Math.round(mx) + .5, 2); ctx.lineTo(Math.round(mx) + .5, height - 12); ctx.stroke();
        ctx.setLineDash([]);
      }
      const w = ctx.measureText(marker.text).width;
      const left = mx + 4 + w < width - 2 ? mx + 4 : mx - 4 - w;
      if (left < gutter) continue;
      const row = labelRows.findIndex(end => left > end + 6);
      if (row < 0) continue;
      labelRows[row] = left + w;
      ctx.fillStyle = marker.input ? c.wait : c.ink; ctx.textAlign = "left";
      ctx.fillText(marker.text, left, 10 + row * 12);
    }
    for (const record of records) {
      const rx = x(record.dispatchedAt);
      if (rx < gutter || record.dispatchedAt > now) continue;
      const kind = record.resolvedAt !== null && record.resolvedAt <= now ? outcomeKind(record, new Set(rowFor.keys())) : "pending";
      if (kind === "pending") { ctx.fillStyle = c.muted; ctx.fillRect(rx - 1, rows[0].y - 2, 2, 4); continue; }
      const row = kind === "answered" ? rowFor.get(record.outcome.servedBy.uid) : rowFor.get("refused");
      ctx.fillStyle = kind === "answered" ? c.ok : kind === "unattributed" ? c.muted : c.fail;
      ctx.fillRect(rx - 1.5, row.y - rowHeight * .36, 3, rowHeight * .72);
    }
    ctx.fillStyle = c.muted; ctx.textAlign = "right";
    ctx.fillText("now", width - 4, height - 2);
    ctx.textAlign = "left";
    ctx.fillText(`−${Math.round(windowMs / 1000)} s`, gutter, height - 2);
    const answered = records.filter(record => record.outcome?.status >= 200 && record.outcome.status < 300).length;
    const refused = records.filter(record => record.outcome && !record.outcome.status).length;
    const label = records.length ? `Recent requests: ${answered} answered, ${refused} refused. ${this.tally ? "" : this.tallyText()}` : "No requests sent yet.";
    if (this.tape.getAttribute("aria-label") !== label) this.tape.setAttribute("aria-label", label);
    return !this.host.view.paused && (store.traffic.running || (lastEvent && now - lastEvent < windowMs));
  }
}

class SceneComponent extends HTMLElement {
  connectedCallback() {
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
    this.querySelector(".k8s-scene__sim").append(" · each step comes from the engine");
    const route = this.moment !== "lifecycle";
    this.stages = this.compare
      ? [this.querySelector('[data-lane="baseline"]'), this.querySelector('[data-lane="probe"]')].map((lane, index) =>
        new SceneStage(this, lane, this.stores[index], { route, probeControls: false }))
      : [new SceneStage(this, this.figure, this.store, { route, probeControls: this.moment === "probe" })];
    this.statusText = "";
    this.ledgerKey = "";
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
    this.resize = new ResizeObserver(() => { for (const stage of this.stages) stage.layout(); this.render(); });
    for (const stage of this.stages) this.resize.observe(stage.stage);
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

  // Pause and scrub replay only recorded evidence. The engine and any traffic
  // keep running; the view time just stops following the clock.
  createScrubber(id) {
    const group = document.createElement("div");
    group.className = "k8s-scene__scrub";
    group.setAttribute("role", "group");
    group.setAttribute("aria-label", "Replay recorded evidence");
    group.innerHTML = `<button type="button" data-view="pause">Pause view</button><label><span>View time</span><input type="range" min="0" max="0" step="20" value="0" disabled></label><output></output><button type="button" data-view="live" hidden>Back to live</button>`;
    this.querySelector("[data-tape]").after(group);
    this.scrub = { group, pause: group.querySelector('[data-view="pause"]'), live: group.querySelector('[data-view="live"]'), range: group.querySelector("input"), output: group.querySelector("output") };
    this.scrub.range.id = `${id}-scrub`;
    for (const button of [this.scrub.pause, this.scrub.live]) button.addEventListener("click", this);
    this.scrub.range.addEventListener("input", this);
  }

  viewNow() { return this.view.paused ? this.view.time : performance.now(); }

  evidenceStart(store) {
    const times = [store.timeline[0]?.time, store.traffic.records[0]?.dispatchedAt, store.probes[0]?.time].filter(time => time !== undefined);
    return times.length ? Math.min(...times) : store.startedAt ?? 0;
  }

  setView(paused, time) {
    const store = this.store;
    this.view.paused = paused && store.startedAt !== null;
    this.view.generation = store.startedAt;
    if (this.view.paused) {
      const start = this.evidenceStart(store);
      this.view.time = Math.min(Math.max(time, start), this.view.max ?? time);
    }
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
    scrub.range.disabled = !view.paused;
    if (!started) return;
    const origin = store.startedAt;
    const max = view.paused ? view.max : performance.now();
    const min = this.evidenceStart(store);
    if (view.paused && view.time < min) view.time = min;
    scrub.range.min = String(Math.round(min - origin));
    scrub.range.max = String(Math.round(max - origin));
    scrub.range.value = String(Math.round((view.paused ? view.time : max) - origin));
    const label = view.paused ? `Viewing ${seconds(view.time - origin)} · recorded` : "Live";
    this.setText(scrub.output, label);
    scrub.range.setAttribute("aria-valuetext", view.paused ? `${((view.time - origin) / 1000).toFixed(2)} seconds after Start, recorded evidence` : "Live");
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
    }
  }

  // The compare scene fails the second observed Pod by name in the right lane.
  comparePod() {
    const pods = [...(this.stages[1]?.sample?.pods ?? [])].sort((a, b) => a.name.localeCompare(b.name));
    const failing = this.store.observedState?.failingProbePods ?? [];
    return pods.find(pod => failing.includes(pod.name)) ?? pods[1] ?? null;
  }

  async restart() {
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

  tapeHead() {
    let head = 0;
    for (const store of this.stores) {
      head = Math.max(head, store.traffic.records.at(-1)?.resolvedAt ?? 0, store.traffic.records.at(-1)?.dispatchedAt ?? 0, store.timeline.at(-1)?.time ?? 0);
    }
    return head || performance.now();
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
      ok: get("--scene-ok"), wait: get("--scene-wait"), fail: get("--scene-fail"), ink: get("--scene-ink"),
      font: `500 11px ${style.getPropertyValue("--scene-mono").trim() || "ui-monospace, monospace"}`,
    };
    return this.palette;
  }

  render() {
    if (!this.isConnected) return;
    this.renderScrubber();
    const now = this.viewNow();
    const store = this.store;
    this.figure.dataset.state = this.stores.some(item => item.cleanupReason) ? "closed"
      : this.stores.every(item => !item.lab) ? "idle" : this.stores.some(item => !item.startConverged) ? "starting" : "live";
    this.figure.dataset.traffic = this.stores.some(item => item.traffic.running) ? "running" : "stopped";
    for (const stage of this.stages) stage.render(now);
    this.renderControls(store);
    this.renderStatus(store);
    this.renderLedger();
    this.requestFrame();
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
    if (this.compare) {
      const pod = this.comparePod();
      const failing = pod && (store.observedState?.failingProbePods ?? []).includes(pod.name);
      const lane = this.stages[1];
      const listed = pod && lane.sample?.endpointUIDs?.includes(pod.uid);
      const settled = Boolean(pod && pod.phase === "Running" && pod.ready === listed && pod.ready === !failing && store.startConverged);
      const probeOperation = store.busy && ["fail-readiness", "restore-readiness"].includes(store.activeOperation) ? store.activeOperation : null;
      const reason = !store.lab ? "" : busy ? "Waiting for the readiness change to be observed." : !settled ? "Waiting for both Pods to be Running with a matching EndpointSlice." : "";
      const name = pod ? shortName(pod.name) : "one Pod";
      set("fail-readiness", { hidden: !allStarted || (probeOperation ? probeOperation !== "fail-readiness" : failing), disabled: busy || !settled, label: `Fail ${name}'s probe (right)`, reason });
      set("restore-readiness", { hidden: !allStarted || (probeOperation ? probeOperation !== "restore-readiness" : !failing), disabled: busy || !settled, label: `Restore ${name}'s probe (right)`, reason });
    }
    this.setText(this.reason, [...new Set(reasons)].join(" "));
    this.reason.hidden = !reasons.length;
    if (this.focusAfter) {
      this.focusAfter = false;
      const next = [...this.querySelectorAll("button")].find(button => !button.hidden && button.getAttribute("aria-disabled") !== "true");
      (next || this.status).focus();
    }
  }

  renderStatus(store) {
    let text;
    const pods = this.stages.at(-1).sample?.pods ?? [];
    const sample = this.stages.at(-1).sample;
    const failing = store.observedState?.failingProbePods ?? [];
    const cleanup = this.stores.map(item => item.cleanupReason).find(Boolean);
    const error = this.stores.map(item => item.operationError).find(Boolean);
    if (cleanup) text = cleanup;
    else if (error) text = `${error.operation === "start" ? "Cluster start failed" : "Lab action failed"}: ${error.message}`;
    else if (this.stores.every(item => !item.lab)) {
      text = this.compare ? "Start both clusters, then send the same traffic to both." : this.moment === "lifecycle" ? "Start the cluster to watch both Pods come up." : "Start the cluster, then send traffic.";
    } else if (!pods.length) text = "Starting the simulated cluster…";
    else {
      const ready = pods.filter(pod => pod.ready);
      const running = pods.filter(pod => pod.phase === "Running");
      if (running.length < pods.length) text = `${running.length} of ${pods.length} Pods Running.`;
      else if (!ready.length) text = "Both Pods are Running but not Ready yet.";
      else if (ready.length < pods.length) {
        const notReady = pods.find(pod => !pod.ready);
        text = failing.includes(notReady.name)
          ? `${shortName(notReady.name)}'s readiness probe returns HTTP 503. It is Running but not Ready; ${sample.endpoints} ready endpoint${sample.endpoints === 1 ? "" : "s"}.`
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
    if (this.view?.paused) text = `View paused at ${seconds(this.view.time - store.startedAt)}: showing recorded evidence. The cluster keeps running.`;
    if (text !== this.statusText) {
      this.statusText = text;
      this.status.textContent = text;
    }
  }

  renderLedger() {
    const parts = this.stores.map(store => `${store.startedAt}:${store.timeline.length}:${store.timelineDropped}:${store.traffic.records.length}:${store.traffic.records.findLast(record => record.outcome)?.id}:${store.probes.filter(probe => probe.status !== 200).length}`);
    const key = `${parts.join("|")}:${this.stages.map(stage => stage.displayed).join(",")}`;
    if (key === this.ledgerKey) return;
    this.ledgerKey = key;
    if (this.stores.every(store => store.startedAt === null)) {
      this.ledgerNote.textContent = "Nothing observed yet. Start the cluster to record evidence.";
      this.ledger.replaceChildren();
      return;
    }
    const items = [];
    let omitted = 0;
    this.stages.forEach((stage, index) => {
      const store = stage.store;
      const prefix = this.compare ? (index === 0 ? "Left: " : "Right: ") : "";
      let previous = null;
      const samples = stage.samples();
      for (const entry of store.timeline) {
        if (entry.type === "input") {
          items.push({ time: entry.time, at: entry.at, kind: "input", text: `${prefix}Readiness input for ${entry.pod ? shortName(entry.pod) : "all Pods"} set to HTTP ${entry.probeResponseStatus}` });
          continue;
        }
        if (samples.indexOf(entry) > stage.displayed) continue;
        for (const change of observedChanges(previous, entry)) items.push({ time: entry.time, at: entry.at, kind: "observed", text: prefix + change.text });
        previous = entry;
      }
      // Passing probes repeat every second; record the first and every failure.
      const firstPass = new Set();
      for (const probe of store.probes) {
        if (probe.status === 200 && firstPass.has(probe.pod.uid)) continue;
        firstPass.add(probe.pod.uid);
        items.push({ time: probe.time, at: probe.at, kind: probe.status === 200 ? "probe" : "refused", text: `${prefix}kubelet probe ${shortName(probe.pod.name)} → HTTP ${probe.status ?? probe.code}` });
      }
      if (stage.route) {
        for (const record of store.traffic.records.filter(item => item.outcome)) {
          items.push({ time: record.dispatchedAt, at: record.at, kind: record.outcome.status ? "request" : "refused",
            text: `${prefix}Request ${record.id}: ${describeOutcome(record)} (sent with ${record.context.endpoints} ready endpoint${record.context.endpoints === 1 ? "" : "s"}${record.exception ? ", during a readiness change" : ""})` });
        }
      }
      omitted += store.timelineDropped + (stage.route ? store.traffic.dropped : 0);
    });
    items.sort((a, b) => a.time - b.time);
    const shown = items.slice(-24);
    this.ledger.replaceChildren(...shown.map(item => {
      const li = document.createElement("li");
      li.dataset.kind = item.kind;
      const time = document.createElement("span");
      time.className = "k8s-scene__time";
      time.textContent = seconds(item.at);
      li.append(time, ` ${item.text}`);
      return li;
    }));
    this.ledger.scrollTop = this.ledger.scrollHeight;
    omitted += items.length - shown.length;
    this.ledgerNote.textContent = `Times are from Start. Engine informer, kubelet probe, and request results only${omitted ? `; ${omitted} older entries omitted` : ""}.`;
  }

  // Animation frames run only while something moves and the scene is visible.
  requestFrame() {
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      if (!this.isConnected) return;
      const now = this.viewNow();
      let active = false;
      for (const stage of this.stages) active = stage.draw(now) || active;
      if (active && this.visible && this.motion && !this.view.paused) this.requestFrame();
    });
  }
}

customElements.define("markata-k8s-view", class extends LabComponent {});
customElements.define("markata-k8s-topology", class extends LabComponent {});
customElements.define("markata-k8s-action", class extends LabComponent {});
customElements.define("markata-k8s-traffic", TrafficComponent);
customElements.define("markata-k8s-readiness", ReadinessComponent);
customElements.define("markata-k8s-workspace", WorkspaceComponent);
customElements.define("markata-k8s-scene", SceneComponent);

function closeArticle(article) {
  article.closed = true;
  articles.delete(article.element);
  for (const store of article.stores.values()) {
    store.closed = true;
    store.views.clear();
    if (!store.lab) continue;
    drainingStores.add(store);
    void store.closeLab().catch(error => console.error("Kubernetes lab cleanup failed", error));
  }
}
// Also release an article replaced by same-document navigation.
const observer = new MutationObserver(() => {
  let changed = false;
  for (const article of articles.values()) {
    if (article.connected) continue;
    closeArticle(article);
    changed = true;
  }
  if (changed) notifyArticles();
});
observer.observe(document.documentElement, { childList: true, subtree: true });
window.addEventListener("pagehide", event => {
  if (event.persisted) return;
  pageClosing = true;
  observer.disconnect();
  for (const article of articles.values()) closeArticle(article);
});
