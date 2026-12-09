// Each article owns its clusters. Removing a view only removes its subscription.
const articles = new Map();
let nextReasonId = 0;
class ClusterStore {
  constructor(fixture) {
    this.fixture = fixture;
    this.views = new Set();
    this.lab = null;
    this.busy = false;
    this.closed = false;
    this.result = "Unsent";
    this.resultState = "unsent";
    this.lastSuccess = "Unsent";
    this.message = "Initial configuration";
    this.operationError = null;
    this.pods = [];
    this.podSnapshotObserved = false;
  }

  requestAdmission() {
    if (this.closed) return { allowed: false, code: "closed", reason: "This cluster has closed." };
    if (this.busy) return { allowed: false, code: "busy", reason: "A cluster operation is already in progress." };
    if (!this.lab) return { allowed: false, code: "not-started", reason: "Start the cluster before sending a request." };

    const state = this.lab.state();
    if (!state?.ready) return { allowed: false, code: "routing-not-ready", reason: "Waiting for Service routing state." };
    if (!state.endpointSliceObserved) return { allowed: false, code: "endpoint-snapshot-missing", reason: "Waiting for the EndpointSlice snapshot before sending a request." };
    if (!this.podSnapshotObserved) return { allowed: false, code: "pod-snapshot-missing", reason: "Waiting for the Pod snapshot before sending a request." };
    const expectedPodCount = this.fixture === "readiness-probe" ? 1
      : this.fixture === "selector-match" || this.fixture === "selector-mismatch" ? 2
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
    if (!Number.isSafeInteger(state.endpointCount) || state.endpointCount < 0) {
      return { allowed: false, code: "endpoint-count-invalid", reason: "The reported EndpointSlice count is not valid yet." };
    }

    const readyPods = this.pods.filter(pod => pod.ready).length;
    if (state.selectorApp === "web" && state.endpointCount !== readyPods) {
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
    for (const view of this.views) view.render();
  }

  async perform(operation) {
    if (this.busy || this.closed) return;
    if (operation === "request") {
      const admission = this.requestAdmission();
      if (!admission.allowed) {
        this.operationError = null;
        this.message = admission.reason;
        this.notify();
        return;
      }
    }
    this.busy = true;
    this.operationError = null;
    try {
      if (operation === "start") {
        if (this.lab) return;
        this.message = "Starting cluster…";
        this.notify();
        const { openLab } = await import("./engine.mjs");
        if (this.closed) return;
        const lab = openLab({
          broken: this.fixture === "selector-mismatch",
          onChange: pods => { this.pods = pods; this.podSnapshotObserved = true; this.notify(); },
          onError: error => { this.message = String(error); this.notify(); },
        });
        this.lab = lab;
        await lab.ready;
        if (this.closed) return;
        await lab.waitForConvergence();
        this.message = "Cluster started";
      } else if (operation === "request" && this.lab) {
        this.message = "Sending request…";
        this.result = "Pending";
        this.resultState = "pending";
        this.notify();
        const response = await this.lab.request();
        this.result = response.status ? `HTTP ${response.status}` : response.code || response.error;
        this.resultState = response.status >= 200 && response.status < 300 ? "success" : "error";
        if (this.resultState === "success") this.lastSuccess = this.result;
        this.message = "Request complete";
      } else if (operation === "repair-selector" && this.lab) {
        if (this.lab.state().selectorApp !== "missing") return;
        this.result = "Unsent";
        this.resultState = "unsent";
        this.lastSuccess = "Unsent";
        this.message = "Updating Service…";
        this.notify();
        await this.lab.setBroken(false);
        this.message = "Selector repaired";
      }
    } catch (error) {
      const failure = error instanceof Error ? error.message : String(error);
      this.message = operation === "request" ? `Request failed: ${failure}` : failure;
      this.operationError = { operation, message: failure };
      if (operation === "request") {
        this.result = "Request failed";
        this.resultState = "error";
      }
      if (operation === "start" || this.lab?.state().closed) {
        const lab = this.lab;
        this.lab = null;
        this.result = "Unsent";
        this.resultState = "unsent";
        this.lastSuccess = "Unsent";
        this.pods = [];
        this.podSnapshotObserved = false;
        await lab?.close();
      }
    } finally {
      this.busy = false;
      this.notify();
    }
  }

  close() {
    this.closed = true;
    this.views.clear();
    this.lab?.close().catch(console.error);
  }
}

function storeFor(element) {
  const article = element.closest("article") || document;
  if (!articles.has(article)) articles.set(article, new Map());
  const stores = articles.get(article);
  const { cluster, fixture } = element.dataset;
  if (!stores.has(cluster)) stores.set(cluster, new ClusterStore(fixture));
  return stores.get(cluster);
}

class LabComponent extends HTMLElement {
  connectedCallback() {
    this.store = storeFor(this);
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
    const { lab, message, busy } = this.store;
    const operation = this.dataset.operation;
    const state = lab?.state();
    const requestAdmission = operation === "request" ? this.store.requestAdmission() : null;
    let focusOutputAfterRender = false;
    if (this.localName === "markata-k8s-topology") {
      this.renderTopology(state, message, busy);
      return;
    }
    if (operation) {
      const unavailable = operation === "request"
        ? !requestAdmission.allowed
        : !state?.ready || (operation === "repair-selector" && state.selectorApp !== "missing");
      const buttonHadFocus = document.activeElement === this.button;
      this.button.disabled = unavailable && !busy;
      this.button.setAttribute("aria-disabled", String(busy || unavailable));
      focusOutputAfterRender = unavailable && !busy && buttonHadFocus;
      if (this.reason) {
        const reasonText = operation === "request"
          ? requestAdmission.reason
          : !lab ? "Start the cluster before using this action."
            : operation === "repair-selector" && state?.selectorApp !== "missing" ? "The Service selector already matches the web workload."
              : busy ? message : "";
        this.reason.textContent = reasonText;
        this.reason.hidden = !reasonText;
      }
    } else {
      if (lab && !this.button.hidden && document.activeElement === this.button) this.startFocusLost = true;
      this.button.disabled = false;
      this.button.hidden = Boolean(lab);
      this.button.setAttribute("aria-disabled", String(busy || Boolean(lab)));
      const initial = this.store.fixture === "selector-match" ? "web" : "missing";
      this.querySelector("[data-selector]").textContent = "app: " + (state?.selectorApp ?? initial);
      this.querySelector("[data-count]").textContent = state?.endpointSliceObserved ? state.endpointCount : "—";
      this.querySelector("[data-result]").textContent = this.store.result;
      this.querySelector("[data-result]").dataset.state = this.store.resultState;
      this.querySelector("[data-last-success]").textContent = this.store.lastSuccess;
    }
    let status = message;
    if (operation && !lab && message === "Initial configuration") status = "Start the cluster to use this action";
    if (operation === "request" && requestAdmission && !requestAdmission.allowed && !busy) {
      status = requestAdmission.reason;
    }
    if (operation === "request" && message === "Request complete") status = this.store.result;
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
    if (!operation && message === "Request complete") status = "";
    if (this.output.textContent !== status) this.output.textContent = status;
    if (this.startFocusLost && this.button.hidden) {
      this.output.focus();
      this.startFocusLost = false;
    }
    if (focusOutputAfterRender) this.output.focus();
  }

  renderTopology(state, message, busy) {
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
    const phaseText = state?.closed ? "Closed"
      : !this.store.lab && busy ? "Starting"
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
    if (!this.store.lab) {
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

    const canRequest = admission.allowed && !busy;
    if (this.store.lab && !start.hidden && document.activeElement === start) this.startFocusLost = true;
    start.hidden = Boolean(this.store.lab);
    start.disabled = false;
    start.setAttribute("aria-disabled", String(busy));
    const requestUnavailable = !admission.allowed && !busy;
    const focusRequestStatus = requestUnavailable && document.activeElement === request;
    request.disabled = requestUnavailable;
    request.setAttribute("aria-disabled", String(!canRequest || busy));
    const reasonText = busy ? message : admission.reason;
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
    else if (!this.store.lab && message !== "Initial configuration") status = `Cluster error: ${message}`;
    else if (!this.store.lab) status = "Initial configuration. No cluster has been started.";
    else if (!state?.ready || waitingForEndpointSnapshot) status = "Waiting for Service and EndpointSlice observations.";
    else if (waitingForPodSnapshot) status = "Waiting for Pod snapshots before reporting endpoint readiness.";
    else if (waitingForPods) status = "Service routing is reported; waiting for Pod snapshots to catch up.";
    else if (waitingForEndpointConvergence) status = "Waiting for the Service endpoint count to catch up with Ready Pod snapshots.";
    else if (this.store.result === "Unsent") status = state.endpointCount === 0
      ? "No ready endpoints reported. No simulated request sent yet."
      : "Routing reported. No simulated request sent yet.";
    else if (this.store.result === "ECONNREFUSED") {
      const endpointCount = state?.endpointSliceObserved ? state.endpointCount : null;
      status = endpointCount === 0
        ? "Last simulated request: Connection refused; the Service has 0 ready endpoints (ECONNREFUSED)."
        : endpointCount === null
          ? "Last simulated request: Connection refused (ECONNREFUSED); the endpoint count was not reported."
          : `Last simulated request: Connection refused (ECONNREFUSED) despite ${endpointCount} ready endpoints reported.`;
    }
    else status = `Last simulated request: ${this.store.result}.`;
    this.output.dataset.resultState = this.store.operationError
      ? "error"
      : this.store.result === "Unsent"
        ? "unsent"
        : this.store.result.startsWith("HTTP 2") ? "success" : "error";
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
customElements.define("markata-k8s-view", class extends LabComponent {});
customElements.define("markata-k8s-topology", class extends LabComponent {});
customElements.define("markata-k8s-action", class extends LabComponent {});

function closeArticle(article, stores) {
  for (const store of stores.values()) store.close();
  articles.delete(article);
}
// Also release an article replaced by same-document navigation.
const observer = new MutationObserver(() => {
  for (const [article, stores] of articles) {
    if (!article.isConnected) closeArticle(article, stores);
  }
});
observer.observe(document.documentElement, { childList: true, subtree: true });
window.addEventListener("pagehide", event => {
  if (event.persisted) return;
  observer.disconnect();
  for (const [article, stores] of articles) closeArticle(article, stores);
});
