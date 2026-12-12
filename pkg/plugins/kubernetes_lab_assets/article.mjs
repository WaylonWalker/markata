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
// Scene evidence is bounded per cluster generation.
const timelineLimit = 64;
const trafficRecordLimit = 64;
const trafficBatchSize = 40;
const trafficGenerationLimit = 240;
const trafficIntervalMs = 350;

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
    this.readinessProbe = fixture === "readiness-probe";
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
    this.appliedReplicas = fixture === "selector-match" || fixture === "selector-mismatch" ? 2 : 1;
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
    this.traffic = { running: false, inFlight: false, sent: 0, batch: 0, nextID: 0, records: [], dropped: 0, stopReason: "" };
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
    const pod = pods[0] ?? null;
    const endpointUIDs = state?.endpointSliceObserved
      ? (this.resourceSnapshots.endpointslices || []).flatMap(slice => slice.endpoints || [])
        .filter(endpoint => endpoint.conditions?.ready !== false && endpoint.targetRef?.uid)
        .map(endpoint => endpoint.targetRef.uid).sort()
      : null;
    const sample = {
      pod: pod && { name: pod.name, uid: pod.uid, phase: pod.phase, ready: pod.ready, node: pod.node, restartCount: pod.restartCount },
      endpoints: state?.endpointSliceObserved ? state.endpointCount : null,
      endpointUIDs,
      nodeCount: state?.nodeCount ?? null,
    };
    const key = JSON.stringify(sample);
    if (key === this.lastObservationKey) return;
    this.lastObservationKey = key;
    this.pushTimeline({ type: "observed", ...sample });
  }

  // Bounded traffic keeps sending through probe transitions so readers see
  // requests while routing changes. The adapter still guards each dispatch
  // with current Service and EndpointSlice evidence.
  trafficAdmission() {
    if (this.closed) return { allowed: false, code: "closed", reason: "This cluster has closed." };
    const cleanupReason = this.article.resetReason || this.cleanupReason;
    if (cleanupReason) return { allowed: false, code: "cleanup", reason: cleanupReason };
    if (!this.lab) return { allowed: false, code: "not-started", reason: "Start the cluster before sending traffic." };
    if (!this.startConverged) return { allowed: false, code: "starting", reason: "Waiting for the cluster to start." };
    if (this.requestPending) return { allowed: false, code: "request-pending", reason: "A single simulated request is in progress." };
    if (this.traffic.sent >= trafficGenerationLimit) {
      return { allowed: false, code: "limit-exceeded", reason: `This cluster sent its ${trafficGenerationLimit}-request limit. Start over to send more.` };
    }
    if (!this.lab.state()?.ready) return { allowed: false, code: "routing-not-ready", reason: "Waiting for Service routing state." };
    return { allowed: true, code: "ready", reason: "" };
  }

  startTraffic() {
    if (this.traffic.running || !this.trafficAdmission().allowed) return false;
    Object.assign(this.traffic, { running: true, batch: 0, stopReason: "" });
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
    while (traffic.running && current()) {
      if (traffic.batch >= trafficBatchSize) { this.stopTraffic("batch"); break; }
      const admission = this.trafficAdmission();
      if (!admission.allowed) { this.stopTraffic(admission.code); break; }
      const state = lab.state();
      const record = {
        id: ++traffic.nextID,
        dispatchedAt: performance.now(),
        at: performance.now() - this.startedAt,
        context: Object.freeze({ endpoints: state.endpointCount, podReady: this.pods[0]?.ready ?? null, probeResponseStatus: state.probeResponseStatus ?? null }),
        outcome: null,
        resolvedAt: null,
      };
      traffic.records.push(record);
      if (traffic.records.length > trafficRecordLimit) { traffic.records.shift(); traffic.dropped++; }
      traffic.sent++;
      traffic.batch++;
      traffic.inFlight = true;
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
      await new Promise(resolve => setTimeout(resolve, Math.max(0, trafficIntervalMs - (performance.now() - record.dispatchedAt))));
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

  requestAdmission() {
    if (this.closed) return { allowed: false, code: "closed", reason: "This cluster has closed." };
    const cleanupReason = this.article.resetReason || this.cleanupReason;
    if (cleanupReason) return { allowed: false, code: "cleanup", reason: cleanupReason };
    if (this.batchRunning && !this.batchRequestActive) {
      return { allowed: false, code: "batch-running", reason: "A six-request transcript is in progress." };
    }
    if (this.busy) return { allowed: false, code: "busy", reason: "A cluster operation is already in progress." };
    if (this.requestPending) return { allowed: false, code: "request-pending", reason: "A simulated request is already in progress." };
    if (this.traffic.running || this.traffic.inFlight) return { allowed: false, code: "traffic-running", reason: "Traffic is running. Pause it to send a single request." };
    if (!this.lab) return { allowed: false, code: "not-started", reason: "Start the cluster before sending a request." };
    if (this.mutationGeneration !== this.convergedMutationGeneration) {
      return { allowed: false, code: "mutation-not-converged", reason: "Waiting for the current cluster mutation to be observed before sending a request." };
    }

    const state = this.lab.state();
    if (!state?.ready) return { allowed: false, code: "routing-not-ready", reason: "Waiting for Service routing state." };
    if (!state.endpointSliceObserved) return { allowed: false, code: "endpoint-snapshot-missing", reason: "Waiting for the EndpointSlice snapshot before sending a request." };
    if (!this.podSnapshotObserved) return { allowed: false, code: "pod-snapshot-missing", reason: "Waiting for the Pod snapshot before sending a request." };
    const expectedPodCount = this.fixture === "readiness-probe" ? 1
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

  async perform(operation) {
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
        const failing = this.lab.setProbeFailed(true);
        this.pushTimeline({ type: "input", probeResponseStatus: 503 });
        this.notify();
        await failing;
        if (this.closed) return;
        this.confirmMutation(mutationGeneration);
        this.probeChanged = true;
        this.message = "Readiness probe failed";
      } else if (operation === "restore-readiness" && this.lab && this.readinessProbe) {
        this.message = "Restoring readiness probe…";
        const restoring = this.lab.setProbeFailed(false);
        this.pushTimeline({ type: "input", probeResponseStatus: 200 });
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

// Scenes animate observed engine evidence. Each step, wire, and dot starts from
// a timeline entry or request record; motion only paces what already happened.
const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
const sceneDwellMs = 560;
const tapeWindowMs = 20000;
const dot = Object.freeze({ gather: 180, toService: 560, toPod: 380, react: 120, back: 820, fall: 700, ring: 720 });

const smootherstep = t => { t = Math.min(1, Math.max(0, t)); return t * t * t * (t * (t * 6 - 15) + 10); };
const cubicOut = t => 1 - (1 - Math.min(1, Math.max(0, t))) ** 3;
// cubic-bezier(.45, 0, .2, 1) for wire draw-on, solved by bisection on x.
function drawOn(t) {
  t = Math.min(1, Math.max(0, t));
  const bez = (u, a, b) => 3 * a * u * (1 - u) ** 2 + 3 * b * u * u * (1 - u) + u ** 3;
  let lo = 0, hi = 1;
  for (let i = 0; i < 18; i++) { const mid = (lo + hi) / 2; if (bez(mid, .45, .2) < t) lo = mid; else hi = mid; }
  return bez((lo + hi) / 2, 0, 1);
}
const lerp = (a, b, t) => ({ x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t });
function along(points, t) {
  const lengths = points.slice(1).map((p, i) => Math.hypot(p.x - points[i].x, p.y - points[i].y));
  let distance = smootherstep(t) * lengths.reduce((sum, length) => sum + length, 0);
  for (let i = 0; i < lengths.length; i++) {
    if (distance <= lengths[i] || i === lengths.length - 1) return lerp(points[i], points[i + 1], lengths[i] ? Math.min(1, distance / lengths[i]) : 1);
    distance -= lengths[i];
  }
  return points.at(-1);
}

function outcomeKind(record, podUID) {
  const outcome = record.outcome;
  if (!outcome) return "pending";
  if (outcome.status >= 200 && outcome.status < 300) return outcome.servedBy?.uid && outcome.servedBy.uid === podUID ? "answered" : "unattributed";
  if (outcome.status) return "error-response";
  return "refused";
}

function describeOutcome(record) {
  const outcome = record?.outcome;
  if (!record) return "Not sent";
  if (!outcome) return "In flight";
  if (outcome.status) return `HTTP ${outcome.status} · ${outcome.servedBy ? outcome.servedBy.name : "Pod unknown"}`;
  return outcome.code === "ECONNREFUSED" ? "Refused (ECONNREFUSED)" : `Failed (${outcome.code})`;
}

function phaseLabel(pod) {
  if (!pod) return "Not observed";
  return pod.phase === "Unknown" ? "No phase yet" : pod.phase;
}

function seconds(ms) { return `+${(ms / 1000).toFixed(2)} s`; }

// Describe what changed between two observed samples, in reading order.
function observedChanges(previous, sample) {
  const changes = [];
  const before = previous?.pod, pod = sample.pod;
  if (pod && (!before || before.uid !== pod.uid)) changes.push(`Pod ${pod.name} observed${pod.phase === "Unknown" ? ", no phase yet" : ""}`);
  if (!pod && before) changes.push("Pod no longer observed");
  if (pod?.node && pod.node !== before?.node) changes.push(`Assigned to ${pod.node}`);
  if (pod && pod.phase !== "Unknown" && pod.phase !== before?.phase) changes.push(`Phase ${pod.phase}`);
  if (pod && before && pod.uid === before.uid && pod.ready !== before.ready) changes.push(`Ready ${pod.ready ? "True" : "False"}`);
  if (pod && (!before || before.uid !== pod.uid) && pod.ready) changes.push("Ready True");
  if (pod && before?.restartCount != null && pod.restartCount !== before.restartCount && before.uid === pod.uid) changes.push(`restartCount ${pod.restartCount}`);
  if (sample.endpoints !== null && sample.endpoints !== (previous?.endpoints ?? null)) {
    changes.push(`EndpointSlice: ${sample.endpoints} ready endpoint${sample.endpoints === 1 ? "" : "s"}`);
  }
  return changes;
}

class SceneComponent extends HTMLElement {
  connectedCallback() {
    this.article = articleStoreFor(this);
    this.store = storeForCluster(this.article, this.dataset.cluster, this.dataset.fixture);
    this.moment = this.dataset.moment;
    this.route = this.moment !== "lifecycle";
    this.figure = this.querySelector(".k8s-scene");
    const id = `k8s-scene-${++nextSceneID}`;
    for (const placeholder of this.querySelectorAll("span[data-control]")) {
      const button = document.createElement("button");
      button.type = "button";
      button.dataset.operation = placeholder.dataset.operation;
      button.textContent = placeholder.dataset.control;
      button.hidden = placeholder.hidden;
      placeholder.replaceWith(button);
    }
    this.buttons = new Map([...this.querySelectorAll("button[data-operation]")].map(button => [button.dataset.operation, button]));
    this.reason = document.createElement("p");
    this.reason.className = "k8s-scene__reason";
    this.reason.id = `${id}-reason`;
    this.querySelector("[data-controls]").after(this.reason);
    this.status = this.querySelector("[data-status]");
    this.status.tabIndex = -1;
    this.ledger = this.querySelector("[data-ledger]");
    this.ledgerNote = this.querySelector("[data-ledger-note]");
    this.pod = this.querySelector("[data-pod]");
    this.stage = this.querySelector("[data-stage]");
    this.readout = Object.fromEntries([...this.querySelectorAll("[data-readout]")].map(node => [node.dataset.readout, node]));
    this.figure.dataset.state = "idle";
    this.querySelector("[data-evidence]").open = false;
    this.querySelector(".k8s-scene__sim").append(" · each step comes from the engine");
    if (this.route) {
      this.canvas = document.createElement("canvas");
      this.canvas.className = "k8s-scene__canvas";
      this.canvas.setAttribute("aria-hidden", "true");
      this.stage.append(this.canvas);
      this.actors = Object.fromEntries([...this.stage.querySelectorAll("[data-actor]")].map(node => [node.dataset.actor, node]));
      this.endpointLabel = this.querySelector("[data-endpoint-label]");
      const track = this.querySelector("[data-tape-track]");
      track.replaceChildren();
      this.tape = document.createElement("canvas");
      this.tape.setAttribute("role", "img");
      track.append(this.tape);
      this.wire = { value: 0, from: 0, to: 0, start: -Infinity };
    } else {
      this.dock = this.querySelector("[data-dock]");
      this.slots = [...this.querySelectorAll("[data-node-slot]")];
    }
    this.displayed = -1;
    this.displayedAt = -Infinity;
    this.generation = null;
    this.ledgerKey = "";
    this.statusText = "";
    this.visible = true;
    for (const button of this.buttons.values()) button.addEventListener("click", this);
    this.onMotionChange = () => { this.render(); };
    reducedMotion.addEventListener("change", this.onMotionChange);
    this.intersection = new IntersectionObserver(([entry]) => {
      this.visible = entry.isIntersecting;
      if (this.visible) this.render();
    });
    this.intersection.observe(this);
    this.resize = new ResizeObserver(() => { this.layout(); this.render(); });
    this.resize.observe(this.stage);
    this.store.views.add(this);
    this.render();
  }

  disconnectedCallback() {
    for (const button of this.buttons?.values() || []) button.removeEventListener("click", this);
    reducedMotion.removeEventListener("change", this.onMotionChange);
    this.intersection?.disconnect();
    this.resize?.disconnect();
    cancelAnimationFrame(this.frame);
    clearTimeout(this.dwellTimer);
    this.frame = 0;
    this.store?.views.delete(this);
  }

  handleEvent(event) {
    const button = event.currentTarget;
    if (button.getAttribute("aria-disabled") === "true") return;
    const store = this.store;
    const operation = button.dataset.operation;
    if (operation === "start") void store.perform("start").catch(console.error);
    else if (operation === "restart") void this.restart().catch(console.error);
    else if (operation === "traffic") {
      if (store.traffic.running) store.stopTraffic("paused");
      else store.startTraffic();
    } else if (operation === "fail-readiness" || operation === "restore-readiness") {
      // The change is the point of this scene, so traffic runs through it.
      if (!store.traffic.running && store.startTraffic()) this.trafficAutoStarted = true;
      void store.perform(operation).catch(console.error);
    }
  }

  async restart() {
    await this.article.reset();
    if (!this.store.lab && !this.store.cleanupReason) await this.store.perform("start");
  }

  get motion() { return !reducedMotion.matches; }

  observedSamples() {
    return this.store.timeline.filter(entry => entry.type === "observed");
  }

  // Lifecycle steps hold briefly so fast informer updates stay readable.
  // The queue never runs ahead of an observation.
  currentSample(now) {
    const samples = this.observedSamples();
    if (this.generation !== this.store.startedAt) {
      this.generation = this.store.startedAt;
      this.displayed = -1;
      this.displayedAt = -Infinity;
    }
    if (this.route || !this.motion || !this.visible) {
      this.displayed = samples.length - 1;
      return samples.at(-1) ?? null;
    }
    if (this.displayed > samples.length - 1) this.displayed = samples.length - 1;
    if (this.displayed < samples.length - 1 && now - this.displayedAt >= sceneDwellMs) {
      this.displayed++;
      this.displayedAt = now;
    }
    clearTimeout(this.dwellTimer);
    if (this.displayed < samples.length - 1) {
      this.dwellTimer = setTimeout(() => this.render(), Math.max(16, sceneDwellMs - (now - this.displayedAt)));
    }
    return samples[this.displayed] ?? null;
  }

  render() {
    if (!this.isConnected) return;
    const now = performance.now();
    const store = this.store;
    const started = Boolean(store.lab) && !store.cleanupReason;
    const state = started ? store.observedState : null;
    const sample = started ? this.currentSample(now) : null;
    const pod = sample?.pod ?? null;
    const endpointListed = Boolean(pod && sample.endpointUIDs?.includes(pod.uid));
    this.figure.dataset.state = store.cleanupReason ? "closed" : !store.lab ? "idle" : !store.startConverged ? "starting" : "live";
    this.figure.dataset.probe = String(state?.probeResponseStatus ?? 200);
    this.figure.dataset.traffic = store.traffic.running ? "running" : "stopped";

    this.pod.dataset.phase = pod?.phase ?? "none";
    this.pod.dataset.ready = String(Boolean(pod?.ready));
    this.pod.dataset.endpoint = String(endpointListed);
    this.setText(this.pod.querySelector("[data-pod-name]"), pod?.name ?? "web");
    this.setText(this.pod.querySelector(".k8s-pod__lamp"), pod?.phase === "Running" && !pod.ready ? "Not Ready" : "Ready");
    this.setText(this.pod.querySelector("[data-pod-meta]"), !pod ? (store.lab ? "Waiting for the Pod" : "Not started")
      : `${pod.node ?? "Not scheduled"} · restarts ${pod.restartCount ?? 0}`);
    this.setText(this.readout.phase, phaseLabel(pod));
    this.setText(this.readout.ready, pod ? (pod.ready ? "True" : "False") : "Not observed");
    this.setText(this.readout.endpoints, sample?.endpoints ?? "Not observed");
    const lastRecord = store.traffic.records.findLast(record => record.outcome) ?? null;
    if (this.readout.request) this.setText(this.readout.request, describeOutcome(lastRecord));
    for (const [key, node] of Object.entries(this.readout)) {
      node.dataset.tone = key === "ready" && pod ? (pod.ready ? "ok" : "wait")
        : key === "endpoints" && sample?.endpoints !== null && sample ? (sample.endpoints ? "ok" : "wait")
          : key === "request" && lastRecord ? (outcomeKind(lastRecord, pod?.uid) === "refused" || lastRecord.outcome?.status >= 400 ? "fail" : "ok")
            : "neutral";
    }
    if (this.route) {
      this.setText(this.endpointLabel, sample?.endpoints === null || !sample ? "Ready endpoints: not observed"
        : `${sample.endpoints} ready endpoint${sample.endpoints === 1 ? "" : "s"}`);
      if (this.wire.to !== Number(endpointListed)) {
        this.wire.from = this.wireValue(now);
        this.wire.to = Number(endpointListed);
        this.wire.start = this.motion ? now : -Infinity;
      }
    } else {
      this.placePod(pod);
    }
    this.renderControls(store, state, started, pod);
    this.renderStatus(store, state, pod, sample);
    this.renderLedger(store);
    this.requestFrame();
  }

  setText(node, text) {
    text = String(text);
    if (node && node.textContent !== text) node.textContent = text;
  }

  placePod(pod) {
    const slotIndex = pod?.node ? 0 : -1;
    const target = slotIndex >= 0 ? this.slots[slotIndex] : this.dock;
    const nodeCount = this.store.observedState?.nodeCount ?? 3;
    this.slots.forEach((slot, index) => {
      slot.hidden = index >= nodeCount;
      this.setText(slot.querySelector("span"), index === slotIndex ? pod.node : "node");
      slot.dataset.occupied = String(index === slotIndex);
    });
    if (this.pod.parentElement === target) return;
    const first = this.pod.getBoundingClientRect();
    target.append(this.pod);
    if (!this.motion || !this.visible || !first.width) return;
    const last = this.pod.getBoundingClientRect();
    this.pod.animate([
      { transform: `translate(${first.left - last.left}px, ${first.top - last.top}px)` },
      { transform: "translate(0, 0)" },
    ], { duration: 620, easing: "cubic-bezier(.22, 1, .36, 1)" });
  }

  renderControls(store, state, started, pod) {
    const busy = store.busy || Boolean(this.article.resetPhase);
    const startReason = store.lab ? "" : store.startBlockReason();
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
    set("start", { hidden: Boolean(store.lab), disabled: busy || Boolean(startReason), reason: startReason || (busy ? "Working…" : "") });
    set("restart", { hidden: !store.lab && !store.cleanupReason, disabled: busy || Boolean(store.cleanupReason && !store.lab), reason: busy ? "Wait for the current change to finish." : "" });
    const traffic = store.traffic;
    const admission = store.trafficAdmission();
    set("traffic", {
      hidden: !store.lab,
      disabled: !traffic.running && !admission.allowed,
      label: traffic.running ? "Pause traffic" : traffic.sent ? "Send more traffic" : "Send traffic",
      reason: admission.reason,
    });
    const settled = Boolean(pod && state?.ready && pod.phase === "Running" && state.endpointCount === (pod.ready ? 1 : 0));
    const failing = (state?.probeResponseStatus ?? 200) === 503;
    const probeOperation = store.busy && ["fail-readiness", "restore-readiness"].includes(store.activeOperation) ? store.activeOperation : null;
    const probeReason = !store.lab ? "" : busy ? "Waiting for the readiness change to be observed." : !settled ? "Waiting for the Pod to be Running with a matching EndpointSlice." : "";
    set("fail-readiness", { hidden: !store.lab || (probeOperation ? probeOperation !== "fail-readiness" : failing), disabled: busy || !settled, reason: probeReason });
    set("restore-readiness", { hidden: !store.lab || (probeOperation ? probeOperation !== "restore-readiness" : !failing), disabled: busy || !settled, reason: probeReason });
    this.setText(this.reason, [...new Set(reasons)].join(" "));
    this.reason.hidden = !reasons.length;
    if (this.focusAfter) {
      this.focusAfter = false;
      const next = [...this.buttons.values()].find(button => !button.hidden && button.getAttribute("aria-disabled") !== "true");
      (next || this.status).focus();
    }
  }

  renderStatus(store, state, pod, sample) {
    let text;
    const traffic = store.traffic;
    const failing = (state?.probeResponseStatus ?? 200) === 503;
    if (store.cleanupReason) text = store.cleanupReason;
    else if (this.article.resetPhase) text = this.article.resetReason;
    else if (store.operationError) text = `${store.operationError.operation === "start" ? "Cluster start failed" : "Lab action failed"}: ${store.operationError.message}`;
    else if (!store.lab) text = this.route ? "Start the cluster, then send traffic." : "Start the cluster to watch the Pod come up.";
    else if (!pod) text = "Starting the simulated cluster…";
    else if (pod.phase !== "Running") text = `Pod ${phaseLabel(pod).toLowerCase()}.`;
    else if (!pod.ready) text = failing ? "Readiness input is HTTP 503. The Pod is Running but not Ready." : "The Pod is Running but not Ready yet.";
    else text = sample.endpoints ? "The Pod is Ready and listed as a Service endpoint." : "The Pod is Ready. Waiting for the EndpointSlice.";
    if (this.route && store.lab && !store.cleanupReason) {
      if (traffic.running) text += this.trafficAutoStarted ? " Traffic started so you can watch the change." : " Traffic is running.";
      else if (traffic.stopReason === "batch") text += ` Traffic paused after ${trafficBatchSize} requests.`;
      else if (traffic.stopReason === "limit-exceeded") text += " Traffic limit reached. Start over to send more.";
      else if (traffic.stopReason === "paused") text += " Traffic paused; the cluster keeps running.";
    }
    if (!traffic.running) this.trafficAutoStarted = false;
    if (text !== this.statusText) {
      this.statusText = text;
      this.status.textContent = text;
    }
  }

  renderLedger(store) {
    const records = this.route ? store.traffic.records.filter(record => record.outcome) : [];
    const key = `${store.startedAt}:${store.timeline.length}:${store.timelineDropped}:${records.length}:${records.at(-1)?.id}:${this.displayed}`;
    if (key === this.ledgerKey) return;
    this.ledgerKey = key;
    if (!store.lab && store.startedAt === null) {
      this.ledgerNote.textContent = "Nothing observed yet. Start the cluster to record evidence.";
      this.ledger.replaceChildren();
      return;
    }
    const items = [];
    let previous = null;
    store.timeline.forEach(entry => {
      if (entry.type === "input") {
        items.push({ at: entry.at, kind: "input", text: `Readiness input set to HTTP ${entry.probeResponseStatus}` });
        return;
      }
      const index = this.observedSamples().indexOf(entry);
      if (!this.route && index > this.displayed) return;
      for (const text of observedChanges(previous, entry)) items.push({ at: entry.at, kind: "observed", text });
      previous = entry;
    });
    for (const record of records) {
      const context = record.context;
      items.push({ at: record.at, kind: outcomeKind(record, record.outcome.servedBy?.uid) === "refused" ? "refused" : "request",
        text: `Request ${record.id}: ${describeOutcome(record)} (sent with ${context.endpoints} ready endpoint${context.endpoints === 1 ? "" : "s"})` });
    }
    items.sort((a, b) => a.at - b.at);
    const shown = items.slice(-16);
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
    const omitted = items.length - shown.length + store.timelineDropped + (this.route ? store.traffic.dropped : 0);
    this.ledgerNote.textContent = `Times are from Start. Engine informer and request results only${omitted ? `; ${omitted} older entries omitted` : ""}.`;
  }

  // Animation frames run only while something moves and the scene is visible.
  requestFrame() {
    if (!this.route || this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      if (!this.isConnected) return;
      const active = this.draw(performance.now());
      if (active && this.visible && this.motion) this.requestFrame();
    });
  }

  layout() {
    if (!this.route) return;
    const box = this.stage.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    this.canvas.width = Math.round(box.width * ratio);
    this.canvas.height = Math.round(box.height * ratio);
    const rect = name => {
      const node = name === "pod" ? this.pod : this.actors[name];
      const r = node.getBoundingClientRect();
      return { radius: parseFloat(getComputedStyle(node).borderTopLeftRadius) || 6, left: r.left - box.left, right: r.right - box.left, top: r.top - box.top, bottom: r.bottom - box.top, cx: (r.left + r.right) / 2 - box.left, cy: (r.top + r.bottom) / 2 - box.top };
    };
    const client = rect("client"), service = rect("service"), pod = rect("pod");
    const vertical = Math.abs(client.cy - service.cy) > 12;
    this.geometry = {
      ratio, width: box.width, height: box.height, vertical, client, service, pod,
      clientOut: vertical ? { x: client.cx, y: client.bottom } : { x: client.right, y: client.cy },
      serviceIn: vertical ? { x: service.cx, y: service.top } : { x: service.left, y: service.cy },
      serviceOut: vertical ? { x: service.cx, y: service.bottom } : { x: service.right, y: service.cy },
      podIn: vertical ? { x: pod.cx, y: pod.top } : { x: pod.left, y: pod.cy },
    };
    const tapeBox = this.tape.parentElement.getBoundingClientRect();
    this.tape.width = Math.round(tapeBox.width * ratio);
    this.tape.height = Math.round(tapeBox.height * ratio);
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

  wireValue(now) {
    const wire = this.wire;
    return wire.from + (wire.to - wire.from) * drawOn((now - wire.start) / 480);
  }

  // Position of one request at a given age. Pure function of its record and time.
  dotFrame(record, age, podUID) {
    const g = this.geometry;
    const kind = outcomeKind(record, podUID);
    const atService = dot.gather + dot.toService;
    const resolved = record.resolvedAt === null ? Infinity : record.resolvedAt - record.dispatchedAt;
    const decision = Math.max(atService, resolved);
    const toService = [g.clientOut, g.serviceIn];
    if (age < dot.gather) return { phase: "gather", point: g.clientOut, g: cubicOut(age / dot.gather), kind };
    if (age < atService) return { phase: "out", point: along(toService, (age - dot.gather) / dot.toService), progress: (age - dot.gather) / dot.toService, path: toService, start: dot.gather, duration: dot.toService, kind };
    if (age < decision) return { phase: "hold", point: g.serviceIn, kind };
    const since = age - decision;
    if (kind === "answered") {
      const toPod = [g.serviceOut, g.podIn];
      if (since < dot.toPod) return { phase: "out", point: along(toPod, since / dot.toPod), path: toPod, start: decision, duration: dot.toPod, kind };
      const back = [g.podIn, g.serviceOut, g.serviceIn, g.clientOut];
      const returning = since - dot.toPod - dot.react;
      const landedPod = { at: decision + dot.toPod, point: g.podIn };
      if (returning < 0) return { phase: "land", point: g.podIn, landed: landedPod, kind };
      if (returning < dot.back) return { phase: "back", point: along(back, returning / dot.back), path: back, start: decision + dot.toPod + dot.react, duration: dot.back, landed: landedPod, kind };
      return { phase: "done", landed: { at: decision + dot.toPod + dot.react + dot.back, point: g.clientOut }, kind, end: decision + dot.toPod + dot.react + dot.back + dot.ring };
    }
    if (kind === "unattributed" || kind === "error-response") {
      const back = [g.serviceIn, g.clientOut];
      const landed = { at: decision, point: g.serviceIn, dashed: kind === "unattributed" };
      const returning = since - dot.react;
      if (returning < 0) return { phase: "land", point: g.serviceIn, landed, kind };
      if (returning < dot.back * .6) return { phase: "back", point: along(back, returning / (dot.back * .6)), path: back, start: decision + dot.react, duration: dot.back * .6, landed, kind };
      return { phase: "done", landed: { at: decision + dot.react + dot.back * .6, point: g.clientOut }, kind, end: decision + dot.react + dot.back * .6 + dot.ring };
    }
    // Refused: the request drops below the Service it could not pass.
    const landed = { at: decision, point: g.serviceIn, hit: true };
    if (since < dot.fall) {
      const s = since / 1000;
      const drift = g.vertical ? { x: 24 * s, y: -10 * s } : { x: -36 * s, y: 0 };
      return { phase: "fall", point: { x: g.serviceIn.x + drift.x, y: g.serviceIn.y + drift.y + 420 * s * s }, fade: 1 - since / dot.fall, landed, kind };
    }
    return { phase: "done", landed, kind, end: decision + dot.ring };
  }

  draw(now) {
    if (!this.geometry) this.layout();
    const g = this.geometry;
    const ctx = this.canvas.getContext("2d");
    const c = this.colors();
    const store = this.store;
    ctx.setTransform(g.ratio, 0, 0, g.ratio, 0, 0);
    ctx.clearRect(0, 0, g.width, g.height);
    const started = Boolean(store.lab) && !store.cleanupReason;
    const sample = started ? this.observedSamples().at(-1) : null;
    const pod = sample?.pod;
    let active = false;

    const line = (a, b, color, width, dash = []) => {
      ctx.beginPath(); ctx.setLineDash(dash); ctx.strokeStyle = color; ctx.lineWidth = width;
      ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke(); ctx.setLineDash([]);
    };
    // NodePort path from the client to the Service.
    line(g.clientOut, g.serviceIn, c.line, 1.25, started ? [] : [3, 5]);
    // A dashed line means the selector matches; the solid wire is the published endpoint.
    const labels = store.resourceSnapshots.pods?.find(item => item.metadata?.uid === pod?.uid)?.metadata?.labels;
    const selector = store.resourceSnapshots.services?.find(item => item.metadata?.name === "web")?.spec?.selector;
    if (pod && labels && selector && Object.entries(selector).every(([key, value]) => labels[key] === value)) {
      line(g.serviceOut, g.podIn, c.muted, 1, [2, 5]);
    }
    const wire = this.wireValue(now);
    if (now - this.wire.start < 480) active = true;
    if (wire > 0.001) {
      const end = lerp(g.serviceOut, g.podIn, wire);
      line(g.serviceOut, end, c.ok, 2.25);
      ctx.beginPath(); ctx.fillStyle = c.ok; ctx.arc(end.x, end.y, 2.6, 0, Math.PI * 2); ctx.fill();
    }

    // Light is local: a dot lights only the border nearest to it.
    const glows = [];
    const warm = (point, amount) => glows.push({ point, amount });
    const drawGlows = () => {
      for (const { point, amount } of glows) {
        for (const name of ["client", "service", "pod"]) {
          const r = g[name];
          const dx = Math.max(r.left - point.x, 0, point.x - r.right), dy = Math.max(r.top - point.y, 0, point.y - r.bottom);
          if (Math.hypot(dx, dy) > 56) continue;
          const light = ctx.createRadialGradient(point.x, point.y, 0, point.x, point.y, 56);
          light.addColorStop(0, c.accent); light.addColorStop(.3, c.accent); light.addColorStop(1, "transparent");
          ctx.globalAlpha = .6 * amount; ctx.strokeStyle = light; ctx.lineWidth = 1.5;
          ctx.beginPath(); ctx.roundRect(r.left + .5, r.top + .5, r.right - r.left - 1, r.bottom - r.top - 1, r.radius); ctx.stroke();
          ctx.globalAlpha = 1;
        }
      }
    };
    const ring = (point, age, color, dashed) => {
      const q = age / dot.ring;
      if (q < 0 || q >= 1) return;
      const opening = smootherstep(q / .24);
      ctx.beginPath(); ctx.setLineDash(dashed ? [2, 3] : []);
      ctx.strokeStyle = color; ctx.globalAlpha = (1 - .734 * opening) * (1 - q) ** 2.52;
      ctx.lineWidth = 4 - 2.5 * opening;
      ctx.arc(point.x, point.y, 2 + 2 * opening + 9.1 * (1 - (1 - q) ** 2), 0, Math.PI * 2); ctx.stroke();
      ctx.globalAlpha = 1; ctx.setLineDash([]);
    };

    if (this.motion && started) {
      for (const record of store.traffic.records) {
        const age = now - record.dispatchedAt;
        if (age > 4000 && record.outcome) continue;
        const frame = this.dotFrame(record, age, pod?.uid);
        const tone = frame.kind === "refused" || frame.kind === "error-response" ? c.fail : frame.phase === "back" || frame.phase === "done" ? c.ok : c.accent;
        if (frame.landed) {
          ring(frame.landed.point, age - frame.landed.at, frame.landed.hit ? c.fail : tone, frame.landed.dashed);
          if (frame.landed.dashed && age - frame.landed.at < 900) {
            ctx.font = c.font; ctx.fillStyle = c.muted; ctx.textAlign = "center";
            ctx.fillText("Pod unknown", g.service.cx, g.service.top - 6);
          }
        }
        if (frame.phase === "done") {
          if (age < frame.end) active = true;
          continue;
        }
        active = true;
        if (frame.path) {
          // The trail cools behind the dot: sample its own past positions.
          ctx.lineCap = "round";
          for (let i = 8; i >= 1; i--) {
            const a = (age - frame.start - i * 22) / frame.duration, b = (age - frame.start - (i - 1) * 22) / frame.duration;
            if (b <= 0) continue;
            const p0 = along(frame.path, Math.max(0, a)), p1 = along(frame.path, Math.min(1, b));
            ctx.globalAlpha = .7 * (1 - i / 9) ** 1.7;
            line(p0, p1, tone, 1.8);
          }
          ctx.globalAlpha = 1;
        }
        const radius = frame.phase === "gather" ? 4 * frame.g : 4;
        ctx.globalAlpha = frame.phase === "gather" ? frame.g ** 1.5 : frame.fade ?? 1;
        if (frame.phase === "hold") {
          ctx.beginPath(); ctx.strokeStyle = c.accent; ctx.lineWidth = 1;
          ctx.arc(frame.point.x, frame.point.y, 6 + 2 * Math.sin(age / 160), 0, Math.PI * 2); ctx.stroke();
        }
        ctx.beginPath(); ctx.fillStyle = frame.kind === "refused" && frame.phase === "fall" ? c.fail : c.signal;
        ctx.arc(frame.point.x, frame.point.y, radius, 0, Math.PI * 2); ctx.fill();
        ctx.globalAlpha = 1;
        warm(frame.point, frame.phase === "fall" ? .4 : .9);
      }
    } else if (started) {
      // Reduced motion: mark the latest outcome on the path without travel.
      const record = store.traffic.records.findLast(item => item.outcome);
      if (record) {
        const kind = outcomeKind(record, pod?.uid);
        if (kind === "answered") { line(g.clientOut, g.serviceIn, c.ok, 2.25); line(g.serviceOut, g.podIn, c.ok, 2.25); }
        else if (kind === "refused") {
          line(g.clientOut, g.serviceIn, c.fail, 2.25);
          ctx.font = c.font; ctx.fillStyle = c.fail; ctx.textAlign = "center";
          ctx.fillText("refused", g.serviceIn.x, g.vertical ? g.serviceIn.y - 6 : g.service.bottom + 14);
        } else line(g.clientOut, g.serviceIn, c.ok, 2.25);
      }
    }
    drawGlows();
    if (this.drawTape(now)) active = true;
    return active;
  }

  // Requests over time. Ticks sit at dispatch time; markers are observed
  // changes or probe inputs, so causes and effects share one axis.
  drawTape(now) {
    const store = this.store;
    const ratio = this.geometry.ratio;
    const width = this.tape.width / ratio, height = this.tape.height / ratio;
    if (!width) return false;
    const ctx = this.tape.getContext("2d");
    const c = this.colors();
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.clearRect(0, 0, width, height);
    const records = store.traffic.records;
    const lastEvent = Math.max(records.at(-1)?.resolvedAt ?? 0, records.at(-1)?.dispatchedAt ?? 0, store.timeline.at(-1)?.time ?? 0);
    const windowMs = width < 420 ? tapeWindowMs * .6 : tapeWindowMs;
    const head = this.motion ? now : lastEvent || now;
    const x = time => width - 8 - (head - time) / windowMs * (width - 16);
    // Fixed bands: three label rows, answered ticks, baseline, refused ticks, axis.
    const base = Math.round(height - 32) + .5;
    const tick = Math.min(20, height - 62);
    ctx.strokeStyle = c.line; ctx.lineWidth = 1;
    ctx.beginPath(); ctx.moveTo(0, base); ctx.lineTo(width, base); ctx.stroke();
    // Merge changes observed within one burst, and skip the initial observation.
    const markers = [];
    let previous = null;
    for (const entry of store.timeline) {
      let text = "";
      if (entry.type === "input") text = `probe → ${entry.probeResponseStatus}`;
      else {
        const initial = previous === null;
        const changes = observedChanges(previous, entry).filter(change => change.startsWith("Ready")
          || (change.startsWith("EndpointSlice") && previous?.endpoints !== null));
        previous = entry;
        if (initial || !changes.length) continue;
        text = changes.map(change => change.replace("EndpointSlice: ", "").replace(" ready endpoint", " endpoint")).join(" · ");
      }
      const input = entry.type === "input";
      const last = markers.at(-1);
      if (last && !input && !last.input && entry.time - last.time < 120) last.text += ` · ${text}`;
      else markers.push({ time: entry.time, text, input });
    }
    ctx.font = c.font; ctx.textAlign = "left";
    const rows = [-Infinity, -Infinity, -Infinity];
    for (const marker of markers) {
      const at = x(marker.time);
      if (at < -200) continue;
      ctx.strokeStyle = marker.input ? c.wait : c.muted;
      ctx.setLineDash(marker.input ? [3, 3] : []);
      ctx.beginPath(); ctx.moveTo(Math.round(at) + .5, 2); ctx.lineTo(Math.round(at) + .5, base + tick); ctx.stroke();
      ctx.setLineDash([]);
      // Labels sit right of their marker, or left of it near the "now" edge.
      const w = ctx.measureText(marker.text).width;
      const left = at + 4 + w < width - 2 ? at + 4 : at - 4 - w;
      if (left < 2) continue;
      const row = rows.findIndex(end => left > end + 6);
      if (row < 0) continue;
      rows[row] = left + w;
      ctx.fillStyle = marker.input ? c.wait : c.ink;
      ctx.fillText(marker.text, left, 10 + row * 12);
    }
    ctx.fillStyle = c.muted; ctx.textAlign = "right";
    ctx.fillText("now", width - 4, height - 3);
    ctx.textAlign = "left";
    ctx.fillText(`−${Math.round(windowMs / 1000)} s`, 4, height - 3);
    for (const record of records) {
      const at = x(record.dispatchedAt);
      if (at < -4) continue;
      const kind = outcomeKind(record, record.outcome?.servedBy?.uid);
      if (kind === "pending") {
        ctx.fillStyle = c.muted; ctx.fillRect(at - 1, base - 4, 2, 3);
      } else if (kind === "refused" || kind === "error-response") {
        ctx.fillStyle = c.fail; ctx.fillRect(at - 1.5, base + 2, 3, tick * .8);
      } else {
        ctx.fillStyle = kind === "answered" ? c.ok : c.muted; ctx.fillRect(at - 1.5, base - 1 - tick, 3, tick);
      }
    }
    const answered = records.filter(record => record.outcome?.status >= 200 && record.outcome.status < 300).length;
    const refused = records.filter(record => record.outcome && !record.outcome.status).length;
    const label = records.length ? `Recent requests: ${answered} answered, ${refused} refused.` : "No requests sent yet.";
    if (this.tape.getAttribute("aria-label") !== label) this.tape.setAttribute("aria-label", label);
    return store.traffic.running || (lastEvent && now - lastEvent < windowMs);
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
