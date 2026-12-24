import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

export async function checkCronJobs({ command, evaluate, until, origin, requests, exceptions }) {
  const out = process.env.CRONJOB_CAPTURE_DIR;
  if (out) await mkdir(out, { recursive: true });
  const host = name => `document.querySelector('markata-k8s-cronjob[data-cluster="${name}"]')`;
  async function capture(state, name) {
    if (!out) return;
    for (const [view, width] of [["desktop", 1440], ["mobile", 390]]) {
      await command("Emulation.setDeviceMetricsOverride", { width, height: 1000, deviceScaleFactor: 1, mobile: width === 390 });
      for (const mode of ["light", "dark"]) {
        await command("Emulation.setEmulatedMedia", { features: [
          { name: "prefers-color-scheme", value: mode }, { name: "prefers-reduced-motion", value: "reduce" },
        ] });
        await evaluate(`(()=>{const root=document.documentElement;const mode=${JSON.stringify(mode)};const palette=getComputedStyle(root).getPropertyValue(mode==="light"?"--palette-light":"--palette-dark").replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode(mode);root.dataset.theme=mode;root.classList.toggle("dark",mode==="dark");if(palette)root.dataset.palette=palette})()`);
        assert.ok(await evaluate("document.documentElement.scrollWidth <= innerWidth"), `${state}/${view}: no overflow`);
        assert.ok(await evaluate(`Array.from(${host(name)}.querySelectorAll("p,span,strong,summary,code,button,output")).filter(e=>e.getClientRects().length&&e.textContent.trim()).every(e=>parseFloat(getComputedStyle(e).fontSize)>=12)`), "12 px text floor");
        const clip = await evaluate(`(()=>{const r=${host(name)}.querySelector("figure").getBoundingClientRect();return {x:r.x+scrollX,y:r.y+scrollY,width:r.width,height:r.height,scale:1}})()`);
        const shot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip });
        await writeFile(join(out, `${state}-${view}-${mode}.png`), Buffer.from(shot.data, "base64"));
      }
    }
  }
  async function click(name, operation) {
    assert.equal(await evaluate(`${host(name)}.querySelector('button[data-operation="${operation}"]').disabled`), false, `${name}: ${operation} enabled`);
    await evaluate(`${host(name)}.querySelector('button[data-operation="${operation}"]').click()`);
    await until(`!${host(name)}.store.busy`);
    assert.equal(await evaluate(`${host(name)}.store.message`), operation === "reset" ? "Cluster reset" : "", "no silent operation failure");
  }
  const snapshot = name => evaluate(`${host(name)}.store.lab.snapshot()`);
  async function complete(name) {
    for (let i = 0; i < 12; i++) {
      if (!(await snapshot(name)).cronJobs[0].status.active) return;
      await click(name, "advance-second");
    }
    assert.equal((await snapshot(name)).cronJobs[0].status.active, 0, `${name}: observed completion`);
  }
  await command("Page.navigate", { url: `${origin}/cronjobs/` });
  await until(`${host("schedule")}?.querySelector('button[data-operation=start]')`);
  assert.equal(await evaluate("document.querySelectorAll('markata-k8s-cronjob').length"), 3);
  assert.equal(await evaluate("document.querySelectorAll('[data-markata-k8s-scope]').length"), 1, "all questions use the one emitted article scope");
  assert.ok(await evaluate("(()=>{const views=[...document.querySelectorAll('markata-k8s-cronjob')];return views.every(h=>h.store.article===views[0].store.article)})()"), "three stores share one scope's admission");
  assert.ok(await evaluate("Array.from(document.querySelectorAll('markata-k8s-cronjob')).every(h=>!h.store.lab)"), "mount allocates no engines");
  assert.equal(await evaluate(`${host("schedule")}.querySelectorAll('[data-cron-job]').length`), 0);
  assert.ok(await evaluate(`${host("schedule")}.querySelector('[data-cron-schedule]').hidden`));
  await capture("initial", "schedule");
  await click("schedule", "start");
  const initial = await snapshot("schedule");
  assert.equal(initial.clockMs % 60000, 30000);
  assert.equal(initial.models.length, 0);
  assert.equal(initial.cronJobs[0].nextRunMs - initial.clockMs, 30000);
  await capture("clock-next-run", "schedule");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
  await click("schedule", "advance-minute");
  let value = await snapshot("schedule");
  assert.equal(value.clockMs, initial.cronJobs[0].nextRunMs);
  assert.equal(value.models.length, 1);
  assert.equal(value.cronJobs[0].status.successful, 0, "boundary does not fabricate completion");
  assert.equal(value.cronJobs[0].decisions[0].reason, "Created");
  assert.ok(await evaluate(`${host("schedule")}.querySelector('[data-cron-job]')`));
  await evaluate(`globalThis.firstCronCard=${host("schedule")}.querySelector('[data-cron-job]')`);
  await capture("fired", "schedule");
  await complete("schedule");
  const success = await snapshot("schedule");
  assert.equal(success.models[0].status.phase, "Complete");
  assert.equal(success.native[0].exitCode, 0);
  assert.ok(await evaluate(`firstCronCard===${host("schedule")}.querySelector('[data-cron-job]')`), "stable Job card");
  assert.match(await evaluate(`${host("schedule")}.querySelector('[data-cron-pod]').textContent`), /Succeeded.*exit 0/);
  await capture("completed", "schedule");
  await click("overlap", "start");
  await click("overlap", "advance-minute");
  await click("overlap", "advance-minute");
  const skipped = await snapshot("overlap");
  assert.equal(skipped.models.length, 1);
  assert.equal(skipped.cronJobs[0].status.skipped, 1);
  assert.equal(skipped.cronJobs[0].decisions.at(-1).reason, "SkippedForbid");
  assert.match(await evaluate(`${host("overlap")}.querySelector('[data-cron-schedule]').textContent`), /Skipped · Forbid/);
  assert.notEqual(skipped.native[0].uid, success.native[0].uid, "distinct trusted seeds");
  await capture("forbid-skipped", "overlap");
  await complete("overlap");
  assert.equal(await evaluate(`${host("history")}.querySelector('button[data-operation=start]').disabled`), true, "third live engine is blocked");
  await evaluate(`${host("history")}.store.perform("start")`);
  assert.equal(await evaluate(`${host("history")}.store.lab`), null, "direct Start cannot bypass the two-live-lab cap");
  assert.match(await evaluate(`${host("history")}.querySelector('[data-reason]').textContent`), /two cluster instances/);
  assert.equal(await evaluate("Array.from(document.querySelectorAll('markata-k8s-cronjob')).filter(h=>h.store.lab).length"), 2);
  await capture("capacity-blocked", "history");
  await click("schedule", "reset");
  assert.equal(await evaluate(`${host("schedule")}.querySelectorAll('[data-cron-job]').length`), 0);
  assert.equal(await evaluate(`${host("schedule")}.store.jobHistory.length`), 0);
  await click("history", "start");
  await click("history", "advance-minute");
  await complete("history");
  const old = (await snapshot("history")).models[0].name;
  await capture("history-first", "history");
  await click("history", "advance-minute");
  await complete("history");
  const history = await snapshot("history");
  assert.equal(history.cronJobs[0].status.created, 2);
  assert.equal(history.cronJobs[0].status.trimmed, 1);
  assert.equal(history.models.length, 1);
  assert.notEqual(history.models[0].name, old);
  assert.notEqual(history.native[0].uid, success.native[0].uid);
  assert.notEqual(history.native[0].uid, skipped.native[0].uid);
  assert.equal(await evaluate(`${host("history")}.querySelectorAll('[data-cron-job]').length`), 1);
  const stable = await evaluate(`(()=>{const h=${host("history")};const before=h.querySelector('[data-cron-job]');const n=h.store.jobHistory.length;h.store.recordJob(h.store.lab.snapshot());h.render();return before===h.querySelector('[data-cron-job]')&&n===h.store.jobHistory.length})()`);
  assert.ok(stable, "duplicate snapshots do not recreate cards or append evidence");
  assert.ok(await evaluate(`${host("history")}.querySelector('[data-cron-history]').children.length<=16`));
  await capture("history-trimmed", "history");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "reduce" }] });
  await until("Array.from(document.querySelectorAll('markata-k8s-cronjob')).every(h=>h.getAnimations({subtree:true}).length===0)");
  assert.ok([success, skipped, history].every(value => value.usage.work <= 64 && value.usage.creations <= 6 && value.usage.models <= 6));
  await evaluate(`globalThis.oldCronViews=Array.from(document.querySelectorAll('markata-k8s-cronjob'));markataKubernetesLabs.dispose(document.querySelector('[data-markata-k8s-scope]'))`);
  assert.ok(await evaluate("oldCronViews.every(h=>h.disposed&&!h.store.lab&&h.store.jobHistory.length===0&&h.getAnimations({subtree:true}).length===0)"), "the single scope disposes its two live engines and all three question views");
  await command("Emulation.setScriptExecutionDisabled", { value: true });
  try {
    await command("Page.navigate", { url: `${origin}/cronjobs/` });
    await until(`${host("schedule")}?.querySelector('pre')`);
    assert.equal(await evaluate("document.querySelectorAll('markata-k8s-cronjob button').length"), 0);
    assert.match(await evaluate(`${host("schedule")}.textContent`), /JavaScript is required.*Predicted sequence/);
    assert.ok(await evaluate(`${host("schedule")}.querySelector('[data-cron-schedule]').hidden`));
    await capture("static", "schedule");
  } finally { await command("Emulation.setScriptExecutionDisabled", { value: false }); }
  assert.deepEqual(requests.filter(url => !url.startsWith(`${origin}/`)), []);
  assert.deepEqual(exceptions, []);
  console.log(JSON.stringify({ cronJobs: "passed", success: success.usage, skipped: skipped.usage,
    history: history.usage, captures: out ?? "disabled", reducedMotion: true, staticFallback: true }));
}
