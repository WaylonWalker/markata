import { openLab } from "./runtime.mjs";
import { allSettledOrThrow } from "./pair.mjs";
import { withBusyState } from "./busy.mjs";

const start = document.querySelector("#start");
const send = document.querySelector("#send");
const scale = document.querySelector("#scale");
const repair = document.querySelector("#repair");
const reset = document.querySelector("#reset");
const status = document.querySelector("#status");
let labs = [];
let busy = false;
let disposed = false;

function controls() {
  const converged = labs.length === 2 && labs.every(lab => lab.state().ready);
  start.disabled = busy || labs.length > 0 || disposed;
  send.disabled = scale.disabled = busy || !converged || disposed;
  repair.disabled = busy || labs.length !== 2 || labs[1].state().endpointCount > 0 || disposed;
  reset.disabled = busy || labs.length !== 2 || disposed;
}
function output(id, value) {
  document.getElementById(id).textContent = JSON.stringify(value, null, 2);
}
async function closeAll() {
  const closing = labs;
  labs = [];
  const results = await Promise.allSettled(closing.map(lab => lab.close()));
  const failures = results.filter(result => result.status === "rejected").map(result => result.reason);
  if (failures.length === 1) throw failures[0];
  if (failures.length > 1) throw new AggregateError(failures, "Cluster teardown failed");
}
async function run(action) {
  if (busy || disposed) return;
  await withBusyState(async () => {
    try { await action(); }
    catch (error) { if (!disposed) status.textContent = String(error); }
  }, nextBusy => { busy = nextBusy; controls(); });
}
start.addEventListener("click", () => run(async () => {
  status.textContent = "Starting isolated simulated clusters…";
  try {
    for (const [name, broken] of [["healthy", false], ["broken", true]]) {
      let lab;
      lab = openLab({ broken,
        onChange: pods => { output(name + "-pods", pods); if (lab) output(name + "-state", lab.state()); controls(); },
        onEvent: event => output(name + "-events", event),
        onError: error => { status.textContent = String(error); } });
      labs.push(lab);
      output(name + "-state", lab.state());
      controls();
      await lab.ready;
      if (disposed) { await closeAll(); break; }
    }
    if (!disposed) {
      await allSettledOrThrow(labs.map(lab => lab.waitForConvergence()));
      if (disposed) return;
      status.textContent = "Both Service routes are initialized. Requests show the current simulated result, including no-endpoint failures.";
    }
  } catch (error) {
    try { await closeAll(); }
    catch (cleanupError) { throw new AggregateError([error, cleanupError], "Startup and teardown failed", { cause: error }); }
    throw error;
  }
}));
send.addEventListener("click", () => run(async () => {
  const results = await allSettledOrThrow(labs.map(lab => lab.request()));
  if (disposed) return;
  output("healthy-response", results[0]);
  output("broken-response", results[1]);
}));
scale.addEventListener("click", () => run(async () => {
  await allSettledOrThrow(labs.map(lab => lab.scale(3)));
}));
repair.addEventListener("click", () => run(async () => {
  await labs[1].setBroken(false);
  if (disposed) return;
  status.textContent = "Broken Service selector repaired. Both clusters now have ready endpoints.";
}));
reset.addEventListener("click", () => run(async () => {
  await closeAll();
  if (disposed) return;
  for (const name of ["healthy", "broken"]) {
    output(name + "-pods", []);
    output(name + "-state", null);
    output(name + "-response", null);
    output(name + "-events", []);
  }
  status.textContent = "Closed both clusters. Start to recreate.";
}));
window.addEventListener("pagehide", event => {
  if (event.persisted) return;
  disposed = true;
  controls();
  void closeAll().catch(console.error);
});
controls();
