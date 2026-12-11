const result = document.querySelector<HTMLPreElement>("#result")!;
const external: string[] = [];
const originalFetch = window.fetch.bind(window);

window.fetch = ((input: RequestInfo | URL, init?: RequestInit) => {
  const url = String(input instanceof Request ? input.url : input);
  if (!/^https?:\/\/(127\.0\.0\.1|localhost)(:\d+)?\//i.test(url)) {
    external.push(url);
  }
  return originalFetch(input, init);
}) as typeof fetch;

const worker = new Worker(new URL("./api-bridge-worker.ts", import.meta.url), { type: "module" });
worker.onmessage = event => {
  result.textContent = JSON.stringify({
    kind: event.data.kind,
    data: event.data.data,
    externalBrowserRequests: external,
  }, null, 2);
  worker.terminate();
};
worker.onerror = event => {
  result.textContent = JSON.stringify({
    kind: "error",
    error: event.message,
    externalBrowserRequests: external,
  }, null, 2);
  worker.terminate();
};
