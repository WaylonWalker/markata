import { openLab } from "./runtime.mjs";
import { allSettledOrThrow } from "./pair.mjs";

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
  busy = true;
  controls();
  try { await action(); }
  catch (error) { status.textContent = String(error); }
  finally { busy = false; controls(); }
}
start.addEventListener("click", () => run(async () => {
  status.textContent = "Starting isolated simulated clusters…";
  try {
    for (const [name, broken] of [["healthy", false], ["broken", true]]) {
      let lab;
      lab = await openLab({ broken,
        onChange: pods => { output(name + "-pods", pods); if (lab) output(name + "-state", lab.state()); controls(); },
        onEvent: event => output(name + "-events", event),
        onError: error => { status.textContent = String(error); } });
      if (disposed) { await lab.close(); break; }
      labs.push(lab);
      output(name + "-state", lab.state());
      controls();
    }
    if (!disposed) {
      await allSettledOrThrow(labs.map(lab => lab.waitForConvergence()));
      status.textContent = "Both Services converged. Send the same simulated request to each cluster.";
    }
  } catch (error) {
    await closeAll();
    throw error;
  }
}));
send.addEventListener("click", () => run(async () => {
  const results = await allSettledOrThrow(labs.map(lab => lab.request()));
  output("healthy-response", results[0]);
  output("broken-response", results[1]);
}));
scale.addEventListener("click", () => run(async () => {
  await allSettledOrThrow(labs.map(lab => lab.scale(3)));
}));
repair.addEventListener("click", () => run(async () => {
  await labs[1].setBroken(false);
  status.textContent = "Broken Service selector repaired. Both clusters now have ready endpoints.";
}));
reset.addEventListener("click", () => run(async () => {
  await closeAll();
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
