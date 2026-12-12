import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

export async function checkJobs({ command, evaluate, until, origin, requests, exceptions }) {
  const out = process.env.JOB_CAPTURE_DIR;
  if (out) await mkdir(out, { recursive: true });
  const host = name => `document.querySelector('markata-k8s-job[data-cluster="${name}"]')`;
  async function capture(state) {
    if (!out) return;
    for (const [view, width] of [["desktop", 1440], ["mobile", 390]]) {
      await command("Emulation.setDeviceMetricsOverride", { width, height: 1000, deviceScaleFactor: 1, mobile: width === 390 });
      for (const mode of ["light", "dark"]) {
        await command("Emulation.setEmulatedMedia", { features: [
          { name: "prefers-color-scheme", value: mode },
          { name: "prefers-reduced-motion", value: "reduce" },
        ] });
        await evaluate(`(()=>{const root=document.documentElement;const palette=getComputedStyle(root).getPropertyValue(${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")}).replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});else{root.dataset.theme=${JSON.stringify(mode)};root.classList.toggle("dark",${JSON.stringify(mode)}==="dark");root.dataset.palette=palette}})()`);
        assert.ok(await evaluate("document.documentElement.scrollWidth <= innerWidth"), `${state} ${view}: no horizontal page overflow`);
        const shot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true });
        await writeFile(join(out, `${state}-${view}-${mode}.png`), Buffer.from(shot.data, "base64"));
      }
    }
  }
  await command("Page.navigate", { url: `${origin}/jobs/` });
  await until(`${host("finish")}?.querySelector('button[data-operation=start]')`);
  assert.equal(await evaluate(`${host("finish")}.store.lab`), null, "mount does not allocate an engine");
  await capture("initial");
  await evaluate(`${host("finish")}.querySelector('button[data-operation=start]').click()`);
  await until(`!${host("finish")}.store.busy && ${host("finish")}.store.lab`);
  await capture("pending");
  const phases = new Set();
  for (let i = 0; i < 40; i++) {
    const snapshot = await evaluate(`${host("finish")}.store.lab.snapshot()`);
    for (const pod of snapshot.native) phases.add(pod.phase);
    if (snapshot.native.some(pod => pod.phase === "Running") && !phases.has("captured-running")) {
      await capture("running");
      phases.add("captured-running");
    }
    if (snapshot.models[0].status.phase === "Complete") break;
    await evaluate(`${host("finish")}.querySelector('button[data-operation=advance]').click()`);
    await until(`!${host("finish")}.store.busy`);
  }
  const success = await evaluate(`${host("finish")}.store.lab.snapshot()`);
  assert.equal(success.models[0].status.phase, "Complete");
  assert.equal(success.models[0].status.succeeded, 1);
  assert.equal(success.native[0].exitCode, 0);
  assert.ok(phases.has("Pending") && phases.has("Running") && phases.has("Succeeded"));
  await capture("complete");
  await evaluate(`${host("retry")}.querySelector('button[data-operation=start]').click()`);
  await until(`!${host("retry")}.store.busy && ${host("retry")}.store.lab`);
  for (let i = 0; i < 50; i++) {
    const snapshot = await evaluate(`${host("retry")}.store.lab.snapshot()`);
    if (snapshot.models[0].status.phase === "Failed") break;
    await evaluate(`${host("retry")}.querySelector('button[data-operation=advance]').click()`);
    await until(`!${host("retry")}.store.busy`);
  }
  const failure = await evaluate(`${host("retry")}.store.lab.snapshot()`);
  assert.equal(failure.models[0].status.phase, "Failed");
  assert.equal(failure.models[0].status.failed, 3);
  assert.equal(new Set(failure.native.map(pod => pod.uid)).size, 3);
  assert.ok(failure.native.every(pod => pod.phase === "Failed" && pod.exitCode === 1));
  assert.ok(failure.usage.work <= 64);
  assert.ok(await evaluate(`${host("retry")}.querySelector('[data-job-history]').children.length <= 16`));
  await capture("failed");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "reduce" }] });
  assert.equal(await evaluate(`getComputedStyle(${host("retry")}.querySelector('[data-uid]')).transitionDuration`), "0s");
  await evaluate(`globalThis.oldJob=${host("retry")}.store.lab;${host("retry")}.querySelector('button[data-operation=reset]').click()`);
  await until(`!${host("retry")}.store.busy && !${host("retry")}.store.lab`);
  assert.equal(await evaluate(`${host("retry")}.querySelectorAll('[data-uid]').length`), 0);
  assert.ok(await evaluate("(()=>{try{oldJob.snapshot();return false}catch{return true}})()"));
  await evaluate(`markataKubernetesLabs.dispose(document.querySelector('[data-markata-k8s-scope]'))`);
  await command("Emulation.setScriptExecutionDisabled", { value: true });
  try {
    await command("Page.navigate", { url: `${origin}/jobs/` });
    await until(`document.querySelector('markata-k8s-job pre')`);
    assert.equal(await evaluate("document.querySelectorAll('markata-k8s-job button').length"), 0);
    assert.match(await evaluate("document.querySelector('markata-k8s-job').textContent"), /JavaScript is required/);
    await capture("static");
  } finally {
    await command("Emulation.setScriptExecutionDisabled", { value: false });
  }
  assert.deepEqual(requests.filter(url => !url.startsWith(`${origin}/`)), []);
  assert.deepEqual(exceptions, []);
  console.log(JSON.stringify({ jobs: "passed", success: success.usage, failure: failure.usage,
    phases: [...phases], captures: out ?? "disabled", staticFallback: true, reducedMotion: true }));
}
