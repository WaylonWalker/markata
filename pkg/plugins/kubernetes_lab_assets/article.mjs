// Each article owns its clusters. Removing a view only removes its subscription.
const articles = new Map();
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
  }

  notify() {
    for (const view of this.views) view.render();
  }

  async perform(operation) {
    if (this.busy || this.closed) return;
    this.busy = true;
    try {
      if (operation === "start") {
        if (this.lab) return;
        this.message = "Starting cluster…";
        this.notify();
        const { openLab } = await import("./engine.mjs");
        if (this.closed) return;
        const lab = openLab({
          broken: this.fixture === "selector-mismatch",
          onChange: () => this.notify(),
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
    const placeholder = this.querySelector("span[data-control]");
    if (placeholder) {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = placeholder.dataset.control;
      placeholder.replaceWith(button);
    }
    this.button = this.querySelector("button");
    this.output = this.querySelector("output");
    this.button.addEventListener("click", this);
    this.store.views.add(this);
    this.render();
  }

  disconnectedCallback() {
    this.button?.removeEventListener("click", this);
    this.store?.views.delete(this);
  }

  handleEvent() {
    void this.store.perform(this.dataset.operation || "start").catch(console.error);
  }

  render() {
    const { lab, message, busy } = this.store;
    const operation = this.dataset.operation;
    const state = lab?.state();
    if (operation) {
      this.button.disabled = busy || !state?.ready ||
        (operation === "repair-selector" && state.selectorApp !== "missing");
    } else {
      this.button.disabled = busy || Boolean(lab);
      this.button.hidden = Boolean(lab);
      const initial = this.store.fixture === "selector-match" ? "web" : "missing";
      this.querySelector("[data-selector]").textContent = "app: " + (state?.selectorApp ?? initial);
      this.querySelector("[data-count]").textContent = state?.endpointSliceObserved ? state.endpointCount : "—";
      this.querySelector("[data-result]").textContent = this.store.result;
      this.querySelector("[data-result]").dataset.state = this.store.resultState;
      this.querySelector("[data-last-success]").textContent = this.store.lastSuccess;
    }
    let status = message;
    if (operation && !lab && message === "Initial configuration") status = "Start the cluster to use this action";
    if (operation === "request" && message === "Request complete") status = this.store.result;
    if (operation === "repair-selector" && state?.selectorApp === "web" && !busy) status = "Selector matches";
    if (!operation && message === "Request complete") status = "";
    if (this.output.textContent !== status) this.output.textContent = status;
  }
}
customElements.define("markata-k8s-view", class extends LabComponent {});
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
