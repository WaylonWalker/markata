import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

export async function checkVolumes({ command, evaluate, until, origin, requests, exceptions }) {
  const out = process.env.VOLUME_CAPTURE_DIR;
  if (out) await mkdir(out, { recursive: true });
  const host = name => `document.querySelector('markata-k8s-volume[data-cluster="${name}"]')`;
  const snapshot = name => evaluate(`${host(name)}.store.lab.snapshot()`);
  async function click(name, operation) {
    const button = `${host(name)}.querySelector('button[data-operation="${operation}"]')`;
    assert.equal(await evaluate(`${button}.disabled`), false, `${name}/${operation}: observation gate`);
    await evaluate(`${button}.click()`);
    await until(`!${host(name)}.store.busy`);
    assert.equal(await evaluate(`${host(name)}.store.message`), operation === "reset" ? "Cluster reset" : "");
  }
  async function capture(state, name) {
    for (const [view, width] of [["desktop", 1440], ["mobile", 390]]) {
      await command("Emulation.setDeviceMetricsOverride", { width, height: 1000, deviceScaleFactor: 1, mobile: width === 390 });
      for (const mode of ["light", "dark"]) {
        await command("Emulation.setEmulatedMedia", { features: [
          { name: "prefers-color-scheme", value: mode }, { name: "prefers-reduced-motion", value: "reduce" },
        ] });
        await evaluate(`(()=>{const root=document.documentElement;const mode=${JSON.stringify(mode)};const palette=getComputedStyle(root).getPropertyValue(mode==="light"?"--palette-light":"--palette-dark").replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode(mode);root.dataset.theme=mode;root.classList.toggle("dark",mode==="dark");if(palette)root.dataset.palette=palette})()`);
        assert.ok(await evaluate("document.documentElement.scrollWidth <= innerWidth"), `${state}/${view}/${mode}: no overflow`);
        if (width === 390) assert.ok(await evaluate(`(()=>{const h=${host(name)};const main=h.querySelector('.k8s-scene__main').getBoundingClientRect();const yaml=h.querySelector('.k8s-scene__yaml').getBoundingClientRect();return main.width>=h.getBoundingClientRect().width*.9&&yaml.top>=main.bottom-1})()`), `${state}/${mode}: mobile scene stacks above YAML at full width`);
        assert.ok(await evaluate(`Array.from(${host(name)}.querySelectorAll("p,span,strong,summary,code,button,output")).filter(e=>e.getClientRects().length&&e.textContent.trim()).every(e=>parseFloat(getComputedStyle(e).fontSize)>=12)`), "12 px text floor");
        if (!out) continue;
        const clip = await evaluate(`(()=>{const r=${host(name)}.querySelector("figure").getBoundingClientRect();return {x:r.x+scrollX,y:r.y+scrollY,width:r.width,height:r.height,scale:1}})()`);
        const image = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip });
        await writeFile(join(out, `${state}-${view}-${mode}.png`), Buffer.from(image.data, "base64"));
      }
    }
  }
  let runningWriterObservations = 0;
  async function finish(name, operation) {
    for (let i = 0; i < 15; i++) {
      const value = await snapshot(name);
      if (value.evidence.some(item => item.operation === operation)) return;
      if (operation === "write") {
        assert.equal(value.volumes[0].bytes, null, "no byte-count evidence before the writer UID's terminal observation");
        assert.equal(Object.hasOwn(value.volumes[0], "content"), false);
        assert.equal(Object.hasOwn(value.volumes[0], "hash"), false);
        const detail = await evaluate(`${host(name)}.querySelector('[data-volume-key="${value.volumes[0].name}"] .k8s-scene__detail').textContent`);
        assert.match(detail, /Awaiting run evidence/);
        assert.doesNotMatch(detail, /\d+ \/ \d+ bytes/);
        if (value.native.some(pod => pod.phase === "Running")) runningWriterObservations++;
      }
      await click(name, "advance");
    }
    assert.fail(`${name}: actual ${operation} evidence missing`);
  }
  await command("Page.navigate", { url: `${origin}/volumes/` });
  await until(`${host("binding")}?.querySelector('button[data-operation=start]')`);
  assert.equal(await evaluate("document.querySelectorAll('markata-k8s-volume').length"), 3);
  assert.equal(await evaluate("document.querySelectorAll('[data-markata-k8s-scope]').length"), 1);
  assert.ok(await evaluate("(()=>{const views=[...document.querySelectorAll('markata-k8s-volume')];return views.every(h=>!h.store.lab&&h.store.article===views[0].store.article)})()"));
  await capture("initial", "binding");
  await click("binding", "start");
  assert.equal((await snapshot("binding")).claims[0].status.phase, "Pending");
  await capture("pending", "binding");
  await click("binding", "provision");
  assert.equal((await snapshot("binding")).claims[0].status.phase, "Bound");
  await capture("bound", "binding");
  await click("persistence", "start");
  assert.equal(await evaluate(`${host("persistence")}.querySelector('button[data-operation=replace]').disabled`), true);
  await click("persistence", "write");
  assert.equal((await snapshot("persistence")).evidence.length, 0, "create acknowledgement is not evidence");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
  await finish("persistence", "write");
  assert.ok(runningWriterObservations > 0, "browser verifies the actual Running writer interval");
  const written = (await snapshot("persistence")).evidence[0];
  await evaluate(`globalThis.retainedVolumeCard=${host("persistence")}.querySelector('[data-volume-key="${written.volume}"]')`);
  await capture("written", "persistence");
  await click("persistence", "replace");
  assert.equal((await snapshot("persistence")).evidence.filter(item => item.operation === "read").length, 0);
  await finish("persistence", "read");
  const persisted = await snapshot("persistence");
  const read = persisted.evidence.find(item => item.operation === "read");
  assert.notEqual(read.uid, written.uid);
  assert.equal(read.sequence, written.sequence + 1);
  assert.equal(read.hash, written.hash);
  assert.equal(read.content, written.content);
  assert.equal(read.volume, written.volume);
  assert.equal(persisted.native.length, 1, "Pod A deletion was observed");
  assert.ok(await evaluate(`retainedVolumeCard===${host("persistence")}.querySelector('[data-volume-key="${written.volume}"]')`));
  assert.match(await evaluate(`${host("persistence")}.querySelector('[data-volume-evidence]').textContent`), /Run #2.*read.*SHA-256/);
  await capture("read-new-uid", "persistence");
  assert.equal(await evaluate(`${host("fencing")}.querySelector('button[data-operation=start]').disabled`), true);
  await evaluate(`${host("fencing")}.store.perform("start")`);
  assert.equal(await evaluate(`${host("fencing")}.store.lab`), null);
  assert.match(await evaluate(`${host("fencing")}.querySelector('[data-reason]').textContent`), /two cluster instances/);
  await capture("capacity-blocked", "fencing");
  await click("binding", "reset");
  await click("fencing", "start");
  await click("fencing", "write");
  await click("fencing", "second-writer");
  const refused = await snapshot("fencing");
  assert.equal(refused.usage.creations, 1);
  assert.equal(refused.refusal.reason, "ReadWriteOnceAttached");
  assert.notEqual(refused.refusal.uid, written.uid, "distinct trusted seeds");
  assert.match(await evaluate(`${host("fencing")}.querySelector('output').textContent`), /Second writer refused/);
  await capture("writer-refused", "fencing");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "reduce" }] });
  await until("Array.from(document.querySelectorAll('markata-k8s-volume')).every(h=>h.getAnimations({subtree:true}).length===0)");
  assert.ok([persisted, refused].every(item => item.usage.models <= 6 && item.usage.creations <= 6
    && item.usage.provisions <= 2 && item.usage.retainedBytes <= 32768 && item.usage.work <= 64));
  await evaluate("globalThis.oldVolumeViews=[...document.querySelectorAll('markata-k8s-volume')];globalThis.volumeRoot=document.querySelector('[data-markata-k8s-scope]')");
  await assert.rejects(evaluate("markataKubernetesLabs.dispose(oldVolumeViews[0])"), /scope/);
  await evaluate("markataKubernetesLabs.dispose(volumeRoot)");
  assert.ok(await evaluate("oldVolumeViews.every(h=>h.disposed&&!h.store.lab&&!h.store.jobSnapshot&&h.getAnimations({subtree:true}).length===0)"));
  await command("Emulation.setScriptExecutionDisabled", { value: true });
  try {
    await command("Page.navigate", { url: `${origin}/volumes/` });
    await until(`${host("binding")}?.querySelector('pre')`);
    assert.equal(await evaluate("document.querySelectorAll('markata-k8s-volume button').length"), 0);
    assert.match(await evaluate(`${host("binding")}.textContent`), /JavaScript is required.*Predicted sequence/);
    assert.ok(await evaluate(`${host("binding")}.querySelector('[data-volume-evidence]').hidden`));
    await capture("static", "binding");
  } finally { await command("Emulation.setScriptExecutionDisabled", { value: false }); }
  assert.deepEqual(requests.filter(url => !url.startsWith(`${origin}/`)), []);
  assert.deepEqual(exceptions, []);
  console.log(JSON.stringify({ volumes: "passed", written, read, persistence: persisted.usage,
    refusal: refused.usage, flatScope: true, staticFallback: true, reducedMotion: true, captures: out ?? "disabled" }));
}
