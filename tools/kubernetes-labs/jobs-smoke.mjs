import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

export async function checkJobs({ command, evaluate, until, origin, requests, exceptions }) {
  const out = process.env.JOB_CAPTURE_DIR;
  if (out) await mkdir(out, { recursive: true });
  const host = name => `document.querySelector('markata-k8s-job[data-cluster="${name}"]')`;
  async function shot(state, name) {
    if (!out) return;
    const clip = await evaluate(`(()=>{const r=${host(name)}.querySelector("figure").getBoundingClientRect();return {x:r.x+scrollX,y:r.y+scrollY,width:r.width,height:r.height,scale:1}})()`);
    const image = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip });
    await writeFile(join(out, `${state}.png`), Buffer.from(image.data, "base64"));
  }
  async function motionStudy(state, selector) {
    if (!out) return;
    const count = await evaluate(`(()=>{globalThis.jobStudyAnimations=${host("retry")}.getAnimations({subtree:true}).filter(a=>a.effect.target.matches(${JSON.stringify(selector)}));jobStudyAnimations.forEach(a=>a.pause());return jobStudyAnimations.length})()`);
    assert.ok(count, `${state}: observed event starts a reaction`);
    for (let age = 0; age <= 320; age += 40) {
      await evaluate(`jobStudyAnimations.forEach(a=>a.currentTime=${age})`);
      await shot(`${state}-${age}ms`, "retry");
    }
    await evaluate("jobStudyAnimations.forEach(a=>a.finish());jobStudyAnimations=[]");
  }
  async function capture(state, name = "finish") {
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
        assert.ok(await evaluate(`Array.from(${host(name)}.querySelectorAll("p,span,strong,summary,code,button,output")).filter(e=>e.getClientRects().length&&e.textContent.trim()).every(e=>parseFloat(getComputedStyle(e).fontSize)>=12)`), "scene text has a 12 px floor");
        await shot(`${state}-${view}-${mode}`, name);
      }
    }
  }
  await command("Page.navigate", { url: `${origin}/jobs/` });
  await until(`${host("finish")}?.querySelector('button[data-operation=start]')`);
  assert.equal(await evaluate(`${host("finish")}.store.lab`), null, "mount does not allocate an engine");
  assert.equal(await evaluate(`${host("finish")}.querySelector('[data-job-count]').textContent`), "—");
  assert.equal(await evaluate(`${host("finish")}.querySelectorAll('[data-uid]').length`), 0);
  await capture("initial");
  await evaluate(`${host("finish")}.querySelector('button[data-operation=start]').click()`);
  await until(`!${host("finish")}.store.busy && ${host("finish")}.store.lab`);
  await evaluate(`globalThis.firstAttemptCard=${host("finish")}.querySelector('[data-uid]')`);
  await capture("pending");
  const phases = new Set();
  for (let i = 0; i < 40; i++) {
    const snapshot = await evaluate(`${host("finish")}.store.lab.snapshot()`);
    if (snapshot.native.length) await evaluate(`globalThis.firstAttemptCard ||= ${host("finish")}.querySelector('[data-uid]')`);
    for (const pod of snapshot.native) phases.add(pod.phase);
    assert.equal(await evaluate(`${host("finish")}.querySelector('[data-job-count]').textContent`), String(snapshot.models[0].status.succeeded));
    if (!snapshot.models[0].status.succeeded) assert.equal(await evaluate(`${host("finish")}.querySelectorAll('[data-job-markers] span').length`), 0, "no exit marker before terminal evidence");
    if (snapshot.native.some(pod => pod.phase === "Running")
        && await evaluate(`${host("finish")}.store.jobTime > [...${host("finish")}.store.jobAttempts.values()][0].runningAt`)
        && !phases.has("captured-running")) {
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
  assert.ok(await evaluate(`firstAttemptCard===${host("finish")}.querySelector('[data-uid]')`), "one UID keeps the same DOM card across phases");
  assert.match(await evaluate(`${host("finish")}.querySelector('[data-job-chip]').textContent`), /Succeeded.*exit 0/);
  assert.equal(await evaluate(`${host("finish")}.querySelectorAll('[data-job-rows] > div').length`), 1);
  assert.equal(await evaluate(`${host("finish")}.querySelectorAll('[data-job-markers] span').length`), 1);
  assert.ok(await evaluate(`${host("finish")}.querySelector('[data-job-history]').textContent.includes(${JSON.stringify(success.native[0].uid)})`));
  assert.ok(await evaluate(`!${host("finish")}.querySelector('[data-job-pods]').textContent.includes(${JSON.stringify(success.native[0].uid)})&&!${host("finish")}.querySelector('[data-job-pods]').textContent.includes(${JSON.stringify(success.native[0].name)})`), "full names and UIDs are evidence-only");
  const stable = await evaluate(`(()=>{const h=${host("finish")};const before=h.querySelector('[data-uid]');const n=h.store.jobHistory.length;h.store.recordJob(h.store.lab.snapshot());h.render();return before===h.querySelector('[data-uid]')&&n===h.store.jobHistory.length})()`);
  assert.ok(stable, "duplicate snapshots neither replace cards nor recount evidence");
  await capture("complete");
  await evaluate(`${host("retry")}.querySelector('button[data-operation=start]').click()`);
  await until(`!${host("retry")}.store.busy && ${host("retry")}.store.lab`);
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
  let exitCaptured = false;
  let retryCaptured = false;
  for (let i = 0; i < 50; i++) {
    const snapshot = await evaluate(`${host("retry")}.store.lab.snapshot()`);
    assert.equal(await evaluate(`${host("retry")}.querySelector('[data-job-count]').textContent`), String(snapshot.models[0].status.failed), "counter and observed exits agree");
    if (snapshot.models[0].status.failed === 1 && !exitCaptured) {
      exitCaptured = true;
      await motionStudy("first-exit-motion", "[data-job-count],[data-job-chip]");
      await shot("first-exit", "retry");
    }
    if (snapshot.models[0].status.failed === 1 && snapshot.native.length === 2 && !retryCaptured) {
      retryCaptured = true;
      const cards = await evaluate(`Array.from(${host("retry")}.querySelectorAll('[data-uid]')).map(e=>({uid:e.dataset.uid,label:e.querySelector("strong").textContent,hue:getComputedStyle(e).borderInlineStartColor,phase:e.dataset.phase}))`);
      assert.deepEqual(cards.map(card => card.label), ["Attempt 1", "Attempt 2"]);
      assert.notEqual(cards[0].uid, cards[1].uid);
      assert.notEqual(cards[0].hue, cards[1].hue);
      assert.equal(cards[0].phase, "Failed");
      assert.notEqual(cards[1].phase, "Failed");
      await motionStudy("new-attempt-motion", "[data-uid]");
      await capture("retry-appeared", "retry");
      await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
    }
    if (snapshot.models[0].status.phase === "Failed") break;
    await evaluate(`${host("retry")}.querySelector('button[data-operation=advance]').click()`);
    await until(`!${host("retry")}.store.busy`);
  }
  const failure = await evaluate(`${host("retry")}.store.lab.snapshot()`);
  assert.notEqual(failure.native[0].uid, success.native[0].uid, "independent demos use distinct seeds/UIDs");
  assert.equal(failure.models[0].status.phase, "Failed");
  assert.equal(failure.models[0].status.failed, 3);
  assert.ok(retryCaptured, "captured observed exit and the appearance of a new retry card");
  assert.ok(exitCaptured, "captured the counter reaction at the first observed failure");
  assert.equal(new Set(failure.native.map(pod => pod.uid)).size, 3);
  assert.ok(failure.native.every(pod => pod.phase === "Failed" && pod.exitCode === 1));
  assert.ok(failure.usage.work <= 64);
  assert.ok(await evaluate(`${host("retry")}.querySelector('[data-job-history]').children.length <= 16`));
  assert.equal(await evaluate(`${host("retry")}.querySelectorAll('[data-job-rows] > div').length`), 3);
  assert.equal(await evaluate(`${host("retry")}.querySelectorAll('[data-job-markers] span').length`), 3);
  assert.ok(await evaluate(`Array.from(${host("retry")}.querySelectorAll('[data-observed-at]')).every(e=>Number(e.dataset.observedAt)<=${host("retry")}.store.jobTime)`));
  await capture("failed", "retry");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "reduce" }] });
  await until(`${host("retry")}.getAnimations({subtree:true}).length === 0`);
  assert.equal(await evaluate(`getComputedStyle(${host("retry")}.querySelector('[data-uid]')).transitionDuration`), "0s");
  await evaluate(`globalThis.oldJob=${host("retry")}.store.lab;${host("retry")}.querySelector('button[data-operation=reset]').click()`);
  await until(`!${host("retry")}.store.busy && !${host("retry")}.store.lab`);
  assert.equal(await evaluate(`${host("retry")}.querySelectorAll('[data-uid]').length`), 0);
  assert.equal(await evaluate(`${host("retry")}.store.jobAttempts.size`), 0);
  assert.equal(await evaluate(`${host("retry")}.querySelectorAll('[data-job-rows] > div,[data-job-markers] span').length`), 0);
  assert.ok(await evaluate("(()=>{try{oldJob.snapshot();return false}catch{return true}})()"));
  await evaluate(`globalThis.oldJobViews=Array.from(document.querySelectorAll('markata-k8s-job'));markataKubernetesLabs.dispose(document.querySelector('[data-markata-k8s-scope]'))`);
  assert.ok(await evaluate("oldJobViews.every(h=>h.disposed&&!h.store.lab&&h.store.jobAttempts.size===0&&h.getAnimations({subtree:true}).length===0)"), "scope teardown clears evidence and all motion");
  await command("Emulation.setScriptExecutionDisabled", { value: true });
  try {
    await command("Page.navigate", { url: `${origin}/jobs/` });
    await until(`document.querySelector('markata-k8s-job pre')`);
    assert.equal(await evaluate("document.querySelectorAll('markata-k8s-job button').length"), 0);
    assert.ok(await evaluate("document.querySelector('markata-k8s-job [data-job-timeline]').hidden"), "static fallback does not show a live-looking empty chart");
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
