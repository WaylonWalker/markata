import { openLab } from "./runtime.mjs";

const start = document.querySelector("#start");
const send = document.querySelector("#send");
const scale = document.querySelector("#scale");
const reset = document.querySelector("#reset");
const status = document.querySelector("#status");
let labs = [];
let busy = false;
let disposed = false;

function controls() {
  start.disabled = busy || labs.length > 0 || disposed;
  send.disabled = scale.disabled = reset.disabled = busy || labs.length !== 2 || disposed;
}
function output(id, value) {
  document.getElementById(id).textContent = JSON.stringify(value, null, 2);
}
async function closeAll() {
  const closing = labs;
  labs = [];
  const results = await Promise.allSettled(closing.map(lab => lab.close()));
  const failed = results.find(result => result.status === "rejected");
  if (failed) throw failed.reason;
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
      const lab = await openLab({ broken, onChange: pods => output(name + "-pods", pods),
        onError: error => { status.textContent = String(error); } });
      if (disposed) { await lab.close(); break; }
      labs.push(lab);
    }
    if (!disposed) status.textContent = "Started. Wait for ready pods, then send an identical request.";
  } catch (error) {
    await closeAll();
    throw error;
  }
}));
send.addEventListener("click", () => run(async () => {
  const results = await Promise.all(labs.map(lab => lab.request()));
  output("healthy-response", results[0]);
  output("broken-response", results[1]);
}));
scale.addEventListener("click", () => run(async () => {
  await Promise.all(labs.map(lab => lab.scale(3)));
}));
reset.addEventListener("click", () => run(async () => {
  await closeAll();
  for (const name of ["healthy", "broken"]) {
    output(name + "-pods", []);
    output(name + "-response", null);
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
