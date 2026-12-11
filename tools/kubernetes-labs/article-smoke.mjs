import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdir, writeFile } from "node:fs/promises";

// Run against the site produced by 'markata-go build', including its actual theme.
export async function checkArticle({ command, evaluate, until, requests, exceptions, origin }) {
  const setTrafficCaptureTheme = async mode => {
    await evaluate(`(()=>{
      const root=document.documentElement;
      const token=${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")};
      const palette=getComputedStyle(root).getPropertyValue(token).replace(/["']/g,"").trim();
      if(!palette) throw new Error("Missing palette token: "+token);
      if(typeof window.markata?.paletteSwitcher?.setColorMode === "function") {
        window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});
      } else {
        root.dataset.theme=${JSON.stringify(mode)};
        root.classList.toggle("dark",${JSON.stringify(mode)} === "dark");
        root.dataset.palette=palette;
      }
    })()`);
    await until(`document.documentElement.dataset.theme === ${JSON.stringify(mode)}`);
    await evaluate("new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))");
    await evaluate("new Promise(resolve=>setTimeout(resolve,200))");
    const palette = await evaluate("document.documentElement.dataset.palette");
    assert.match(palette, new RegExp(mode), `the ${mode} capture must use its matching palette`);
  };
  const focusRingContrast = async elementExpression => evaluate(`(()=>{
    const components=value=>value.match(/[\\d.]+/g).map(Number);
    const rgb=value=>components(value).slice(0,3).map(channel=>{
      channel/=255;
      return channel<=.04045?channel/12.92:((channel+.055)/1.055)**2.4;
    });
    const luminance=value=>{const [r,g,b]=rgb(value);return .2126*r+.7152*g+.0722*b};
    const ratio=(foreground,background)=>{const a=luminance(foreground),b=luminance(background);return (Math.max(a,b)+.05)/(Math.min(a,b)+.05)};
    const alpha=value=>{const values=components(value);return values.length>3?values[3]:1};
    const surface=element=>{
      for(let current=element.parentElement;current;current=current.parentElement){
        if(Number(getComputedStyle(current).opacity)!==1)return {color:getComputedStyle(current).backgroundColor,opaque:false};
        const color=getComputedStyle(current).backgroundColor;
        const opacity=alpha(color);
        if(opacity===1)return {color,opaque:true};
        if(opacity!==0)return {color,opaque:false};
      }
      const color=getComputedStyle(document.documentElement).backgroundColor;
      return {color,opaque:alpha(color)===1&&Number(getComputedStyle(document.documentElement).opacity)===1};
    };
    const element=${elementExpression};
    const outline=getComputedStyle(element).outlineColor;
    const backdrop=surface(element);
    const ancestorsOpaque=Array.from((function*(){for(let current=element;current;current=current.parentElement)yield current})())
      .every(current=>Number(getComputedStyle(current).opacity)===1);
    return {ratio:ratio(outline,backdrop.color),opaque:alpha(outline)===1&&backdrop.opaque&&ancestorsOpaque,outline,background:backdrop.color};
  })()`);
  await command("Page.navigate", { url: origin + "/notes/" });
  await until("location.pathname === '/notes/' && document.readyState === 'complete'");
  assert.ok(!requests.some(url => url.includes("/assets/kubernetes-lab/")));
  // Read the delivered documents without executing their scripts.
  const fallback = await evaluate(`(async () => {
    const parse = async (path, type) => new DOMParser().parseFromString(await (await fetch(path)).text(), type);
    const html = await parse("/selector/", "text/html");
    const topology = await parse("/topology/", "text/html");
    const readiness = await parse("/readiness/", "text/html");
    const rss = await parse("/rss.xml", "application/xml");
    const atom = await parse("/atom.xml", "application/xml");
    const item = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/selector/"));
    const entry = Array.from(atom.querySelectorAll("entry")).find(x => x.querySelector("link").getAttribute("href").endsWith("/selector/"));
    const readinessItem = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/readiness/"));
    const readinessEntry = Array.from(atom.querySelectorAll("entry")).find(x => x.querySelector("link").getAttribute("href").endsWith("/readiness/"));
    return {
      article: html.querySelector(".post-content").textContent,
      topologyArticle: topology.querySelector(".post-content").textContent,
      topologyInteractiveButtons: topology.querySelectorAll('markata-k8s-topology button[data-operation]').length,
      topologyStaticStart: topology.querySelector('markata-k8s-topology [data-control="Start cluster"]')?.textContent,
      topologyStaticReason: topology.querySelector("markata-k8s-topology [data-reason]")?.textContent,
      topologyStaticPhase: topology.querySelector("markata-k8s-topology [data-phase]")?.dataset.state,
      topologyStaticIncidentRoute: Array.from(topology.querySelectorAll("markata-k8s-topology [data-route]"))[1]?.textContent,
      topologyLoadsEngineDirectly: Boolean(topology.querySelector('script[src*="engine.mjs"]')),
      readinessArticle: readiness.querySelector(".post-content").textContent,
      readinessStaticControls: readiness.querySelectorAll("markata-k8s-readiness button").length,
      readinessStaticStart: readiness.querySelector('markata-k8s-readiness [data-control="Start cluster"]')?.textContent,
      readinessStaticTableRows: readiness.querySelectorAll("markata-k8s-readiness [data-fallback] tbody tr").length,
      readinessLoadsEngineDirectly: Boolean(readiness.querySelector('script[src*="engine.mjs"]')),
      readinessRss: readinessItem.querySelector("description").textContent,
      readinessAtom: readinessEntry.querySelector("content").textContent,
      summary: item.querySelector("description").textContent,
      feedArticle: entry.querySelector("content").textContent,
    };
  })()`);
  assert.match(fallback.summary, /selector.*HTTP 200/);
  for (const text of [fallback.article, fallback.feedArticle]) {
    assert.match(text, /ECONNREFUSED/);
    assert.match(text, /repaired Service returns HTTP 200/);
    assert.doesNotMatch(text, /apiVersion:|<script|engine\.mjs/);
  }
  assert.doesNotMatch(fallback.feedArticle, /<button/);
  assert.equal(fallback.topologyInteractiveButtons, 0, "static topology markup must not present nonfunctional buttons");
  assert.equal(fallback.topologyStaticStart, "Start cluster");
  assert.match(fallback.topologyStaticReason, /require JavaScript/);
  assert.equal(fallback.topologyStaticPhase, "idle");
  assert.match(fallback.topologyStaticIncidentRoute, /app: missing matches no web Pods/);
  assert.match(fallback.topologyArticle, /per-Pod routes are not exposed/);
  assert.equal(fallback.topologyLoadsEngineDirectly, false, "the static fallback must not load the engine directly");
  for (const text of [fallback.readinessArticle, fallback.readinessAtom]) {
    assert.match(text, /HTTP 503/);
    assert.match(text, /Running/);
    assert.match(text, /ECONNREFUSED/);
    assert.match(text, /same cluster|within each cluster|within the probe cluster/i);
    assert.doesNotMatch(text, /apiVersion:|<script|engine\.mjs/);
  }
  assert.match(fallback.readinessRss, /readiness probe/i, "the RSS summary remains useful text");
  assert.equal(fallback.readinessStaticControls, 0, "the static readiness fallback must not contain nonfunctional buttons");
  assert.equal(fallback.readinessStaticStart, "Start cluster");
  assert.equal(fallback.readinessStaticTableRows, 3);
  assert.equal(fallback.readinessLoadsEngineDirectly, false, "the readiness fallback must not load the engine directly");
  assert.doesNotMatch(fallback.readinessAtom, /<button/);
  const workspaceFallback = await evaluate(`(async()=>{
    const response=await fetch("/workspace/");
    const page=new DOMParser().parseFromString(await response.text(),"text/html");
    const workspaces=Array.from(page.querySelectorAll("markata-k8s-workspace"));
    return {count:workspaces.length,controls:workspaces.reduce((sum,workspace)=>sum+workspace.querySelectorAll("button").length,0),diagnostics:workspaces.map(workspace=>workspace.querySelector("[data-diagnostic]")?.textContent),topology:page.querySelectorAll("markata-k8s-topology").length,traffic:page.querySelectorAll("markata-k8s-traffic[data-cluster=workspace]").length,starts:page.querySelectorAll('markata-k8s-action[data-operation="start"][data-cluster=workspace]').length,resets:page.querySelectorAll('markata-k8s-action[data-operation="reset"][data-cluster=workspace]').length,prose:workspaces.map(workspace=>workspace.textContent).join(" ")};
  })()`);
  assert.equal(workspaceFallback.count, 3);
  assert.equal(workspaceFallback.topology, 1);
  assert.equal(workspaceFallback.traffic, 1);
  assert.equal(workspaceFallback.starts, 1);
  assert.equal(workspaceFallback.resets, 1);
  assert.equal(workspaceFallback.controls, 0, "workspace static fallback must not show inactive controls");
  assert.deepEqual(workspaceFallback.diagnostics, [
    "JavaScript is required. This static article does not start a cluster.",
    "JavaScript is required. This static article does not start a cluster.",
    "JavaScript is required. This static article does not start a cluster.",
  ], "a page fetched without executing scripts retains its explicit no-JavaScript diagnostic");
  assert.match(workspaceFallback.prose, /JavaScript is required/);
  const trafficFallback = await evaluate(`(async()=>{const response=await fetch("/traffic/"),page=new DOMParser().parseFromString(await response.text(),"text/html"),traffic=page.querySelector("markata-k8s-traffic");return {text:traffic?.textContent||"",buttons:traffic?.querySelectorAll("button").length||0,view:page.querySelectorAll("markata-k8s-view").length}})()`);
  assert.equal(trafficFallback.buttons, 0, "static traffic fallback has no inactive controls");
  assert.match(trafficFallback.text, /Recorded(?: example)?/);
  assert.match(trafficFallback.text, /not live/);
  assert.equal(trafficFallback.view, 2);
  assert.ok(!requests.some(url => new URL(url).origin !== origin), "traffic article makes no off-site requests");
  await command("Page.navigate", { url: origin + "/traffic/" });
  await until(`document.querySelector('markata-k8s-view button')?.disabled === false && document.querySelector('markata-k8s-traffic button[data-traffic="one"]')`);
  const traffic = 'document.querySelector("markata-k8s-traffic")';
  const trafficView = 'document.querySelector("markata-k8s-view")';
  assert.match(await evaluate(`${traffic}.querySelector('[data-traffic-status]').textContent`), /Not sent\.|Recorded examples below are not live values\./);
  assert.equal(await evaluate(`${traffic}.querySelector('[data-traffic="one"]').getAttribute("aria-describedby")`), await evaluate(`${traffic}.querySelector("[data-traffic-reason]").id`));
  assert.match(await evaluate(`${traffic}.querySelector("[data-traffic-reason]").textContent`), /Start the cluster/);
  await evaluate(`${trafficView}.querySelector('button[data-operation="start"]').click()`);
  await until(`${trafficView}.store.lab && ${trafficView}.store.lab.state().endpointCount === 2 && !${trafficView}.store.busy`);
  assert.equal(await evaluate(`${traffic}.querySelector(".k8s-traffic").classList.contains("k8s-traffic")`), true, "hydration preserves the authored component class");
  await evaluate(`(()=>{const store=${traffic}.store;store.__requestCount=0;store.__inFlight=0;store.__maxInFlight=0;const request=store.lab.request.bind(store.lab);store.lab.request=async()=>{store.__requestCount++;store.__inFlight++;store.__maxInFlight=Math.max(store.__maxInFlight,store.__inFlight);try{return await request()}finally{store.__inFlight--}}})()`);
  await evaluate(`(()=>{const s=${traffic}.store;s.busy=true;s.activeOperation="apply";s.notify()})()`);
  assert.deepEqual(await evaluate(`[${traffic}.querySelector('[data-traffic="one"]').getAttribute("aria-disabled"),${traffic}.querySelector('[data-traffic="six"]').getAttribute("aria-disabled"),${traffic}.querySelector('[data-traffic="six"]').getAttribute("aria-describedby"),${traffic}.querySelector("[data-traffic-reason]").id,${traffic}.querySelector("[data-traffic-reason]").textContent]`), ["false", "true", await evaluate(`${traffic}.querySelector("[data-traffic-reason]").id`), await evaluate(`${traffic}.querySelector("[data-traffic-reason]").id`), "A cluster operation is already in progress."], "six-request control is visibly and accessibly unavailable during mutation while one request retains supported overlap");
  for (const scheme of ["light", "dark"]) {
    await setTrafficCaptureTheme(scheme);
    const buttonStyles = await evaluate(`(()=>{
      const active=${traffic}.querySelector('[data-traffic="one"]');
      const unavailable=${traffic}.querySelector('[data-traffic="six"]');
      const activeStyle=getComputedStyle(active), unavailableStyle=getComputedStyle(unavailable);
      const channels=value=>{
        const values=value.match(/[\\d.]+/g).slice(0,3).map(Number);
        return value.startsWith("color(srgb ")?values:values.map(channel=>channel/255);
      };
      const linear=value=>value<=.04045?value/12.92:((value+.055)/1.055)**2.4;
      const luminance=value=>{const c=channels(value).map(linear);return .2126*c[0]+.7152*c[1]+.0722*c[2]};
      const a=luminance(activeStyle.color), b=luminance(activeStyle.backgroundColor);
      return {activeColor:activeStyle.color,activeBorder:activeStyle.borderTopStyle,unavailableBorder:unavailableStyle.borderTopStyle,
        activeBackground:activeStyle.backgroundColor,unavailableBackground:unavailableStyle.backgroundColor,
        activeLabelContrast:(Math.max(a,b)+.05)/(Math.min(a,b)+.05)};
    })()`);
    assert.equal(buttonStyles.activeBorder, "solid", `${scheme} available request has a solid action border`);
    assert.equal(buttonStyles.unavailableBorder, "dashed", `${scheme} unavailable request retains the disabled cue`);
    assert.notEqual(buttonStyles.activeBackground, buttonStyles.unavailableBackground, `${scheme} available and unavailable request surfaces differ`);
    assert.ok(buttonStyles.activeLabelContrast >= 4.5, `${scheme} filled request label contrast was ${JSON.stringify(buttonStyles)}`);
  }
  await evaluate(`${traffic}.querySelector('[data-traffic="six"]').click()`);
  assert.deepEqual(await evaluate(`[${traffic}.store.__requestCount,${traffic}.store.requestHistory.length]`), [0, 0], "clicking the aria-disabled six-request control during a mutation admits no requests");
  await evaluate(`(()=>{const s=${traffic}.store;s.busy=false;s.activeOperation=null;s.notify()})()`);
  await evaluate(`${traffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${traffic}.store.__requestCount === 1 && !${traffic}.store.requestPending`);
  assert.equal(await evaluate(`${traffic}.store.requestHistory.length`), 1);
  assert.equal(await evaluate(`${trafficView}.querySelector('[data-result]').textContent`), await evaluate(`${traffic}.store.lastAttempt.result`), "latest request is shared with the separate view");
  await evaluate(`(()=>{const store=${traffic}.store;store.__savedPerform=store.perform;store.perform=async()=>{}})()`);
  await evaluate(`${traffic}.sendOne()`);
  assert.deepEqual(await evaluate(`[${traffic}.store.requestHistory.length,${traffic}.store.requestSequence,${traffic}.store.requestHistory.at(-1).result]`), [1, 1, "HTTP 200"], "an early return without a new request does not append the previous attempt to history");
  await evaluate(`(()=>{const store=${traffic}.store;store.perform=store.__savedPerform;delete store.__savedPerform})()`);
  await evaluate(`(()=>{const s=${traffic}.store,perform=s.perform.bind(s);s.__armBatchBarrier=()=>{s.__batchHeld=false;s.__batchEntered=new Promise(resolve=>s.__signalBatchEntered=resolve);s.__batchRelease=new Promise(resolve=>s.__releaseBatch=resolve)};s.__armBatchBarrier();s.perform=async operation=>{if(operation==="request"&&s.batchRunning&&!s.__batchHeld){s.__batchHeld=true;s.__signalBatchEntered();await s.__batchRelease}return perform(operation)}})()`);
  await evaluate(`${traffic}.querySelector('[data-traffic="six"]').focus(); ${traffic}.querySelector('[data-traffic="six"]').click()`);
  await evaluate(`${traffic}.store.__batchEntered`);
  assert.equal(await evaluate(`${traffic}.store.batchRunning`), true, "batch-running state remains observable while first request is held");
  assert.equal(await evaluate(`document.activeElement === ${traffic}.querySelector('[data-traffic="six"]')`), true, "batch keeps keyboard focus on its action");
  await evaluate(`${traffic}.store.__releaseBatch()`);
  await until(`${traffic}.store.__requestCount === 7 && !${traffic}.store.batchRunning`);
  assert.deepEqual(await evaluate(`[${traffic}.store.requestHistory.length,${traffic}.store.__maxInFlight,${traffic}.store.requestHistory.every(row=>row.status===200)]`), [6, 1, true], "six requests run sequentially and retain six actual responses");
  assert.equal(await evaluate(`${traffic}.store.requestHistory.some(row=>row.servedBy && !((${traffic}.store.resourceSnapshots.pods||[]).some(p=>p.metadata?.uid===row.servedBy.uid&&p.metadata?.name===row.servedBy.name)))`), false, "any displayed servedBy evidence matches a current Pod snapshot");
  const trafficShots = new URL("./article/screenshots/", import.meta.url);
  await mkdir(trafficShots, { recursive: true });
  await evaluate(`${traffic}.scrollIntoView({block:"start",behavior:"instant"})`);
  const screenshotHashes = new Map();
  for (const viewport of [{ name: "desktop", width: 1280, height: 900, mobile: false }, { name: "mobile", width: 390, height: 844, mobile: true }]) {
    await command("Emulation.setDeviceMetricsOverride", { width: viewport.width, height: viewport.height, deviceScaleFactor: 1, mobile: viewport.mobile });
    for (const scheme of ["light", "dark"]) {
      await setTrafficCaptureTheme(scheme);
      const themeEvidence = await evaluate(`(()=>({theme:document.documentElement.dataset.theme,background:getComputedStyle(document.body).backgroundColor,surface:getComputedStyle(${traffic}.querySelector(".k8s-traffic")).backgroundColor}))()`);
      assert.equal(themeEvidence.theme, scheme);
      const shot = await command("Page.captureScreenshot", { format: "png", fromSurface: true, captureBeyondViewport: false });
      const hash = createHash("sha256").update(Buffer.from(shot.data, "base64")).digest("hex");
      screenshotHashes.set(`${viewport.name}-${scheme}`, hash);
      await writeFile(new URL(`traffic-${viewport.name}-${scheme}.png`, trafficShots), Buffer.from(shot.data, "base64"));
    }
  }
  for (const viewport of ["desktop", "mobile"]) assert.notEqual(screenshotHashes.get(`${viewport}-light`), screenshotHashes.get(`${viewport}-dark`), `${viewport} light/dark screenshot hashes differ`);
  await evaluate(`${traffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${traffic}.store.requestSequence === 8 && !${traffic}.store.requestPending`);
  assert.deepEqual(await evaluate(`${traffic}.store.requestHistory.map(entry=>entry.sequence)`), [3, 4, 5, 6, 7, 8], "history cap retains monotonic sequence numbers");
  await evaluate(`${traffic}.store.__armBatchBarrier()`);
  await evaluate(`${traffic}.querySelector('[data-traffic="six"]').click()`);
  await evaluate(`${traffic}.store.__batchEntered`);
  assert.equal(await evaluate(`${traffic}.querySelector('[data-traffic-status]').textContent`), "Sending request 1 of 6…", "a later batch reports its own progress instead of the monotonic transcript sequence");
  await evaluate(`${traffic}.store.__releaseBatch()`);
  await until(`${traffic}.store.__requestCount === 14 && !${traffic}.store.batchRunning`);
  assert.deepEqual(await evaluate(`${traffic}.store.requestHistory.map(entry=>entry.sequence)`), [9, 10, 11, 12, 13, 14], "a second six-request batch keeps monotonic transcript sequence numbers");
  assert.equal(await evaluate(`${traffic}.sendSix.toString().includes("previousAttempt")`), true, "generated article includes the fresh-attempt guard");
  await evaluate(`(()=>{const store=${traffic}.store;store.__savedPerform=store.perform;store.__earlyCalls=0;store.perform=async()=>{store.__earlyCalls++}})()`);
  await evaluate(`${traffic}.sendSix()`);
  assert.deepEqual(await evaluate(`[${traffic}.store.batchRequestActive,${traffic}.store.batchRunning,${traffic}.store.requestSequence,${traffic}.store.requestHistory.length,${traffic}.store.__earlyCalls]`), [false, false, 14, 0, 1], "an early batch return does not repeat the previous attempt as a new request");
  await evaluate(`(()=>{const store=${traffic}.store;store.perform=store.__savedPerform;delete store.__savedPerform})()`);
  await evaluate(`(()=>{const store=${traffic}.store;store.__savedPerform=store.perform;store.perform=async()=>{throw new Error("injected request failure")}})()`);
  await evaluate(`${traffic}.sendSix()`);
  assert.deepEqual(await evaluate(`[${traffic}.store.batchRequestActive,${traffic}.store.batchRunning,${traffic}.store.batchProgress,${traffic}.store.requestAdmission().allowed,${traffic}.store.requestHistory.length,${traffic}.querySelector('[data-traffic-status]').textContent]`), [false, false, 0, true, 0, "Request batch failed: injected request failure"], "a rejected batch request clears admission state, reports its failure, and cannot record a stale attempt");
  await evaluate(`(()=>{const store=${traffic}.store;store.perform=store.__savedPerform;delete store.__savedPerform})()`);
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }] });
  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await evaluate(`${traffic}.store.perform("reset")`);
  assert.equal(await evaluate(`${traffic}.store.requestHistory.length`), 0, "reset clears transcript history");
  await evaluate(`document.querySelectorAll("markata-k8s-view")[1].querySelector("button").click()`);
  await until(`document.querySelectorAll("markata-k8s-view")[1].store.lab && document.querySelectorAll("markata-k8s-view")[1].store.lab.state().endpointCount===0 && document.querySelectorAll("markata-k8s-view")[1].store.requestAdmission().allowed`);
  await evaluate(`document.querySelectorAll("markata-k8s-traffic")[1].querySelector('[data-traffic="one"]').click()`);
  await until(`document.querySelectorAll("markata-k8s-traffic")[1].store.lastAttempt?.result.includes("ECONNREFUSED")`);
  assert.equal(await evaluate(`document.querySelectorAll("markata-k8s-traffic")[1].store.lastAttempt.result`), "Connection refused (ECONNREFUSED)");
  assert.equal(await evaluate(`document.querySelectorAll("markata-k8s-traffic")[1].querySelector('[data-traffic-status]').textContent`), "Connection refused (ECONNREFUSED)", "the result value does not repeat its field label");
  assert.deepEqual(await evaluate(`Array.from(document.querySelectorAll("markata-k8s-traffic")[1].querySelectorAll('[data-traffic-history] li'),row=>Array.from(row.children,item=>item.textContent))`), [["Request 1", "Connection refused (ECONNREFUSED)", "Answered by Unknown"]], "the mobile transcript exposes sequence, real result, and unknown identity as separate fields");
  const mismatchTraffic = 'document.querySelectorAll("markata-k8s-traffic")[1]';
  await until(`${mismatchTraffic}.querySelector('[data-traffic="one"]').getAttribute("aria-disabled") === "false" && !${mismatchTraffic}.store.requestPending && !${mismatchTraffic}.store.busy`);
  for (const viewport of [{ name: "desktop", width: 1280, height: 900, mobile: false }, { name: "mobile", width: 390, height: 844, mobile: true }]) {
    await command("Emulation.setDeviceMetricsOverride", { width: viewport.width, height: viewport.height, deviceScaleFactor: 1, mobile: viewport.mobile });
    await evaluate(`${mismatchTraffic}.scrollIntoView({block:"start",behavior:"instant"})`);
    for (const scheme of ["light", "dark"]) {
      await setTrafficCaptureTheme(scheme);
      const evidence = await evaluate(`({theme:document.documentElement.dataset.theme,background:getComputedStyle(document.body).backgroundColor})`);
      assert.equal(evidence.theme, scheme);
      const shot = await command("Page.captureScreenshot", { format: "png", fromSurface: true, captureBeyondViewport: false });
      await writeFile(new URL(`traffic-mismatch-${viewport.name}-${scheme}.png`, trafficShots), Buffer.from(shot.data, "base64"));
    }
  }
  await evaluate(`${traffic}.store.perform("reset")`);
  await evaluate(`${mismatchTraffic}.store.perform("reset")`);
  const engineRequestsBeforeSelector = requests.filter(url => url.endsWith("/engine.mjs")).length;
  await command("Page.navigate", { url: origin + "/selector/" });
  await until("document.querySelector('markata-k8s-view button')?.disabled === false");
  const views = 'document.querySelectorAll("markata-k8s-view")';
  const actions = 'document.querySelectorAll("markata-k8s-action button")';
  const counts = `Array.from(${views}, v => v.querySelector("[data-count]").textContent)`;
  const results = `Array.from(${views}, v => v.querySelector("[data-result]").textContent)`;
  const selectors = `Array.from(${views}, v => v.querySelector("[data-selector]").textContent)`;
  await evaluate(`${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(counts), ["—", "—", "—"]);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, engineRequestsBeforeSelector, "ordinary selector page navigation does not fetch another runtime engine asset");

  await evaluate(`${views}[0].querySelector("button").click(); ${views}[1].querySelector("button").click()`);
  try {
    await until(`${views}[0].store.requestAdmission().allowed && !${views}[0].store.busy && ${counts}[1] === "0"`);
  } catch (error) {
    console.error("Selector admission diagnostics:", await evaluate(`Array.from(${views},view=>({cluster:view.dataset.cluster,fixture:view.store.fixture,busy:view.store.busy,podSnapshotObserved:view.store.podSnapshotObserved,pods:view.store.pods.length,state:view.store.lab?.state(),admission:view.store.requestAdmission(),message:view.store.message,request:view.parentElement?.querySelector('markata-k8s-action[data-operation="request"]')?.getAttribute("aria-disabled")}))`));
    throw error;
  }
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced request failure")};
  })()`);
  await evaluate(`${actions}[0].click()`);
  await until(`${results}[0] === "Request failed: forced request failure" && !${views}[0].store.busy`);
  assert.equal(await evaluate(`${views}[0].querySelector("[data-result]").dataset.state`), "error");
  assert.equal(await evaluate(`${views}[0].querySelector("[data-last-success]").textContent`), "Unsent");
  assert.match(await evaluate(`${views}[0].querySelector("output").textContent`), /Request failed: forced request failure/);
  await evaluate(`${actions}[0].click()`);
  await until(`${results}[0] === "Connection refused (ECONNREFUSED)" && !${views}[0].store.busy`);
  assert.deepEqual(await evaluate(results), ["Connection refused (ECONNREFUSED)", "Not sent", "Connection refused (ECONNREFUSED)"]);
  assert.equal(await evaluate(`${views}[0].querySelector("[data-last-success-row]").hidden`), true, "an unsent last-success value is omitted");

  await evaluate(`(async () => {
    for (const view of Array.from(${views}).reverse()) {
      view.scrollIntoView({ behavior: "instant" });
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    }
  })()`);
  assert.deepEqual(await evaluate(counts), ["0", "0", "0"]);
  assert.deepEqual(await evaluate(results), ["Connection refused (ECONNREFUSED)", "Not sent", "Connection refused (ECONNREFUSED)"]);

  // Remove both target views, then repair from the independently mounted action.
  await evaluate(`window.detached = Array.from(${views}).filter(v => v.dataset.cluster === "target").map(view => {
    const marker = document.createComment("view");
    view.replaceWith(marker);
    return [marker, view];
  }); ${actions}[1].click()`);
  await until(`!${actions}[0].disabled && ${actions}[1].disabled`);
  await evaluate("detached.forEach(([marker, view]) => marker.replaceWith(view.cloneNode(true)))");
  await until(`${counts}[0] === "2" && ${counts}[2] === "2"`);
  assert.deepEqual(await evaluate(selectors), ["app: web", "app: missing", "app: web"]);
  assert.deepEqual(await evaluate(results), ["Connection refused (ECONNREFUSED)", "Not sent", "Connection refused (ECONNREFUSED)"], "selector repair preserves the latest request attempt as history");
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-last-success]").textContent,${views}[2].querySelector("[data-last-success]").textContent]`), ["HTTP 200", "HTTP 200"]);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-last-success-row]").hidden,${views}[2].querySelector("[data-last-success-row]").hidden]`), [true, true], "a last-success value matching the latest success is omitted");
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced retry failure")};
  })()`);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "Request failed: forced retry failure"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-result]").dataset.state,${views}[0].querySelector("[data-last-success]").textContent]`), ["error", "HTTP 200"]);
  assert.equal(await evaluate(`${views}[0].querySelector("[data-last-success-row]").hidden`), false, "an earlier success remains visible when the latest request fails");
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  await evaluate(`${views}[0].scrollIntoView(); ${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(results), ["HTTP 200", "Not sent", "HTTP 200"]);
  assert.deepEqual(await evaluate(counts), ["2", "0", "2"]);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, engineRequestsBeforeSelector + 1);

  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  const priorEngineRequests = requests.filter(url => url.endsWith("/engine.mjs")).length;
  await command("Page.navigate", { url: origin + "/topology/" });
  await until("location.pathname === '/topology/' && document.querySelectorAll('markata-k8s-topology').length === 3");
  const topology = 'document.querySelectorAll("markata-k8s-topology")';
  const topologyCounts = `Array.from(${topology}, view => view.querySelector("[data-count]").textContent)`;
  const topologyPhases = `Array.from(${topology}, view => view.querySelector("[data-phase]").textContent)`;
  const topologyResults = `Array.from(${topology}, view => view.querySelector("[data-topology-status]").textContent)`;
  const topologyViews = `Array.from(${topology})`;
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.dataset.cluster)`), ["healthy", "incident", "incident"]);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, priorEngineRequests, "the topology page must wait for reader activation");
  await evaluate(`${topologyViews}[0].querySelector('[data-operation="start"]').focus()`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(`${topologyViews}[0].store.busy && document.activeElement === ${topologyViews}[0].querySelector("[data-topology-status]")`);
  assert.equal(await evaluate(`document.activeElement === ${topologyViews}[0].querySelector("[data-topology-status]")`), true, "startup moves focus to the live status as soon as Start is hidden");
  assert.notEqual(await evaluate(`getComputedStyle(${topologyViews}[0].querySelector("[data-topology-status]")).outlineStyle`), "none", "the focused live status has a visible focus ring");
  const startupFocusRing = await focusRingContrast(`${topologyViews}[0].querySelector("[data-topology-status]")`);
  assert.ok(startupFocusRing.opaque, `the startup focus ring and its backdrop must be opaque: ${JSON.stringify(startupFocusRing)}`);
  assert.ok(startupFocusRing.ratio >= 3, `the startup focus ring has less than 3:1 contrast against its backdrop: ${JSON.stringify(startupFocusRing)}`);
  await until(`${topologyCounts}[0].startsWith("2 ready endpoints") && !${topologyViews}[0].store.busy`);
  assert.equal(await evaluate(`document.activeElement === ${topologyViews}[0].querySelector("[data-topology-status]")`), true, "starting a cluster moves keyboard focus to its live status");
  assert.equal(await evaluate(`${topologyViews}[0].querySelector("[data-topology-status]").getAttribute("aria-live")`), "polite");
  await evaluate(`${topologyViews}[1].querySelector('[data-operation="start"]').click()`);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector('[data-operation="request"]').getAttribute("aria-disabled"))`), ["false", "true", "true"]);
  await until(`${topologyCounts}[0].startsWith("2 ready endpoints") && ${topologyCounts}[1].startsWith("0 ready endpoints")`);
  await until(`${topologyViews}[0].querySelectorAll(".k8s-topology__pod-name").length === 2 && ${topologyViews}[1].querySelectorAll(".k8s-topology__pod-name").length === 2`);
  await until(`${topologyViews}[0].querySelectorAll(".k8s-topology__pod-state--ready").length === 2 && ${topologyViews}[1].querySelectorAll(".k8s-topology__pod-state--ready").length === 2`);
  await evaluate(`{
    const action=document.createElement("markata-k8s-action");
    action.dataset.cluster="healthy";
    action.dataset.fixture="selector-match";
    action.dataset.operation="request";
    action.innerHTML='<span data-control="Send simulated request"></span><span data-reason></span><output></output>';
    document.querySelector(".post-content").append(action);
  }`);
  const standaloneHealthy = 'document.querySelector("markata-k8s-action[data-cluster=healthy][data-operation=request]")';
  await until(`${standaloneHealthy}.store === ${topologyViews}[0].store`);
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-describedby")`), await evaluate(`${standaloneHealthy}.querySelector("[data-reason]").id`), "standalone request reason is connected to its control");
  assert.equal(await evaluate(`${topologyViews}[0].querySelector('[data-operation="request"]').getAttribute("aria-describedby")`), await evaluate(`${topologyViews}[0].querySelector("[data-reason]").id`), "topology request reason is connected to its control");
  await evaluate(`{
    const action=document.createElement("markata-k8s-action");
    action.dataset.cluster="incident";
    action.dataset.fixture="selector-mismatch";
    action.dataset.operation="request";
    action.innerHTML='<span data-control="Send simulated request"></span><span data-reason></span><output></output>';
    document.querySelector(".post-content").append(action);
  }`);
  const standaloneIncident = 'document.querySelector("markata-k8s-action[data-cluster=incident][data-operation=request]")';
  await until(`${standaloneIncident}.store === ${topologyViews}[1].store`);
  assert.deepEqual(await evaluate(`[${topologyViews}[1].querySelector('[data-operation="request"]').getAttribute("aria-disabled"),${standaloneIncident}.querySelector("button").getAttribute("aria-disabled")]`), ["false", "false"], "selector mismatch with an observed zero endpoint count remains sendable in both controls");
  assert.deepEqual(await evaluate(topologyPhases), ["Routing reported", "No ready endpoints", "No ready endpoints"]);
  const matching = `${topologyViews}[0]`;
  await evaluate(`{
    const view=${matching};
    view.__originalLabState=view.store.lab.state;
    view.__realLabRequest=view.store.lab.request;
    view.__requestCalls=0;
    view.store.lab.request=async()=>{view.__requestCalls++};
    view.store.lab.state=()=>({...view.__originalLabState(),endpointCount:0,endpointSliceObserved:false});
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.querySelector("[data-phase]").textContent`), "Waiting for routing");
  assert.equal(await evaluate(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "true", "standalone actions share the zero-of-two endpoint gate");
  await evaluate(`${matching}.store.perform("request")`);
  assert.equal(await evaluate(`${matching}.__requestCalls`), 0, "dispatch rejects an unobserved EndpointSlice");
  await evaluate(`{
    const view=${matching};
    view.store.lab.state=()=>({...view.__originalLabState(),endpointCount:0,endpointSliceObserved:true});
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  await evaluate(`${matching}.store.perform("request")`);
  assert.equal(await evaluate(`${matching}.__requestCalls`), 0, "dispatch rejects a stale zero endpoint count");
  assert.match(await evaluate(`${matching}.querySelector("[data-topology-status]").textContent`), /endpoint count to catch up/);
  await evaluate(`{
    const view=${matching};
    view.store.lab.state=()=>({...view.__originalLabState(),endpointCount:1});
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "true", "standalone actions share the one-of-two endpoint gate");
  await evaluate(`{
    const view=${matching};
    view.store.lab.state=view.__originalLabState;
    view.store.notify();
  }`);
  await until(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled") === "false" && ${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled") === "false"`);
  await evaluate(`{
    const view=${matching};
    view.__completePods=view.store.pods;
    view.store.pods=view.store.pods.slice(0,1);
    view.store.lab.state=()=>({...view.__originalLabState(),endpointCount:1});
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.store.requestAdmission().code`), "pod-snapshot-incomplete", "one Pod plus one endpoint cannot stand in for the full two-Pod fixture snapshot");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "true");
  await evaluate(`${matching}.store.perform("request")`);
  assert.equal(await evaluate(`${matching}.__requestCalls`), 0, "dispatch rejects a matching partial Pod and endpoint snapshot");
  await evaluate(`{
    const view=${matching};
    view.store.pods=view.__completePods;
    view.store.lab.state=view.__originalLabState;
    delete view.__completePods;
    view.store.notify();
  }`);
  await until(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled") === "false"`);
  await evaluate(`(()=>{
    const view=${matching};
    view.__dispatchState=view.store.lab.state;
    view.store.lab.state=()=>({...view.__dispatchState(),endpointCount:1});
    return view.store.perform("request").then(()=>{
      view.store.lab.state=view.__dispatchState;
      view.store.notify();
    });
  })()`);
  assert.equal(await evaluate(`${matching}.__requestCalls`), 0, "dispatch rechecks evidence after controls rendered enabled");
  await evaluate(`{
    const view=${matching};
    view.store.lab.request=view.__realLabRequest;
    delete view.__realLabRequest;
    delete view.__requestCalls;
    delete view.__dispatchState;
    delete view.__originalLabState;
  }`);
  // A readiness-probe failure is also a valid zero-endpoint request when the Pod snapshot is present.
  await evaluate(`{
    const view=${matching};
    view.__probeState=view.store.lab.state;
    view.__selectorFixture=view.store.fixture;
    view.__probePods=view.store.pods;
    view.store.lab.state=()=>({...view.__probeState(),endpointCount:0});
    view.store.fixture="readiness-probe";
    view.store.pods=[{...view.store.pods[0],ready:false}];
    view.store.podSnapshotObserved=true;
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.store.requestAdmission().allowed`), true, "a matching selector with an observed unready Pod and zero endpoints is sendable");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "false");
  await evaluate(`{
    const view=${matching};
    view.store.lab.state=view.__probeState;
    view.store.fixture=view.__selectorFixture;
    view.store.pods=view.__probePods;
    delete view.__probeState;
    delete view.__selectorFixture;
    delete view.__probePods;
    view.store.notify();
  }`);
  // A route event can arrive before the first Pod snapshot. Keep requests disabled until that evidence arrives.
  await evaluate(`{
    const view=${matching};
    view.__noSnapshotRequest=view.store.lab.request;
    view.__requestCalls=0;
    view.store.lab.request=async()=>{view.__requestCalls++};
    view.store.podSnapshotObserved=false;
    view.store.pods=[];
    view.store.notify();
  }`);
  assert.equal(await evaluate(`${matching}.querySelector("[data-phase]").textContent`), "Waiting on Pods");
  assert.equal(await evaluate(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "true", "standalone actions wait for the shared Pod snapshot");
  await evaluate(`${matching}.store.perform("request")`);
  assert.equal(await evaluate(`${matching}.__requestCalls`), 0, "dispatch rejects requests without the Pod snapshot");
  assert.match(await evaluate(`${matching}.querySelector("[data-topology-status]").textContent`), /Waiting for Pod snapshots/);
  await evaluate(`{
    const view=${matching};
    view.store.lab.request=view.__noSnapshotRequest;
    delete view.__noSnapshotRequest;
    delete view.__requestCalls;
  }`);
  await evaluate(`${matching}.store.pods = ${matching}.store.lab.snapshot(); ${matching}.store.podSnapshotObserved = true; ${matching}.store.notify()`);
  await until(`${matching}.querySelector('[data-operation="request"]').getAttribute("aria-disabled") === "false"`);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector("[data-phase]").dataset.state)`), ["routing-reported", "zero-endpoints", "zero-endpoints"]);
  assert.doesNotMatch(await evaluate(`${topologyViews}[0].querySelector("figcaption p").textContent`), /Pod labels/);
  assert.match((await evaluate(`${topologyViews}[0].querySelector("[data-route]").textContent`)), /Fixture expectation: app: web matches the web workload/);
  assert.match((await evaluate(`${topologyViews}[1].querySelector("[data-route]").textContent`)), /Fixture expectation: app: missing matches no web Pods/);
  assert.match((await evaluate(`${topologyViews}[1].querySelector("[data-route]").textContent`)), /Pod labels and per-Pod EndpointSlice targets are not exposed/);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector("[data-topology-status]").getAttribute("aria-live"))`), ["polite", "polite", "polite"]);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector("[data-reason]").hidden)`), [true, false, false], "only zero-endpoint actions keep an explanatory note");
  assert.equal(await evaluate(`${topologyViews}[0].querySelectorAll(".k8s-topology__pod-selection").length`), 0);
  assert.equal(await evaluate(`${topologyViews}[0].querySelectorAll(".k8s-topology__node").length`), 2);
  assert.equal(await evaluate(`${topologyViews}[0].querySelector(".k8s-topology__node-summary").textContent`), "2 of 3 simulated nodes are named in Pod snapshots.");
  const mutedContrast = await evaluate(`(()=>{
    const color = value => value.match(/[\\d.]+/g).map(Number).slice(0, 3).map(channel => {
      channel /= 255;
      return channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4;
    });
    const luminance = value => { const [r,g,b] = color(value); return .2126*r + .7152*g + .0722*b; };
    const ratio = (foreground, background) => { const a=luminance(foreground), b=luminance(background); return (Math.max(a,b)+.05)/(Math.min(a,b)+.05); };
    const background = element => {
      for (let current=element; current; current=current.parentElement) {
        const value=getComputedStyle(current).backgroundColor;
        if (!value.includes("rgba") || Number(value.match(/,\\s*([\\d.]+)\\s*\\)$/)?.[1] ?? 1) === 1) return value;
      }
      return getComputedStyle(document.documentElement).backgroundColor;
    };
    const route=document.querySelector(".k8s-topology__route");
    const selectors=[".k8s-topology__route",".k8s-topology figcaption small",".k8s-topology__service dt",".k8s-topology__node-summary",".k8s-topology__pod-phase",".k8s-topology__phase",".k8s-topology__controls button:not([aria-disabled='true'])"];
    const text=selectors.flatMap(selector=>Array.from(document.querySelectorAll(selector))).map(element=>({selector:element.className||element.localName,ratio:ratio(getComputedStyle(element).color,background(element))}));
    return {text,routeRule:ratio(getComputedStyle(route).borderInlineStartColor,background(route))};
  })()`);
  assert.ok(mutedContrast.text.every(item => item.ratio >= 4.5), `muted text contrast is below 4.5:1: ${JSON.stringify(mutedContrast.text)}`);
  assert.ok(mutedContrast.routeRule >= 3, `route caveat rule contrast ${mutedContrast.routeRule} is below 3:1`);
  assert.equal(await evaluate(`Boolean(${topologyViews}[0].querySelector(".k8s-topology__controls").compareDocumentPosition(${topologyViews}[0].querySelector(".k8s-topology__service")) & Node.DOCUMENT_POSITION_FOLLOWING)`), true);
  assert.equal(await evaluate(`${topologyViews}[0].querySelectorAll(".k8s-topology__note").length`), 0);
  assert.deepEqual(await evaluate(`${topologyViews}[0].querySelectorAll('[data-operation="request"]')[0].getAttribute("aria-disabled") === "false" && ${topologyViews}[1].querySelectorAll('[data-operation="request"]')[0].getAttribute("aria-disabled") === "false"`), true);
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the mobile article must not overflow horizontally");

  await evaluate(`{
    const view=${topologyViews}[0];
    const lab=view.store.lab;
    view.__request=lab.request.bind(lab);
    view.__requestCalls=0;
    lab.request=async(...args)=>{
      view.__requestCalls++;
      await new Promise(resolve=>{view.__releaseRequest=resolve});
      return view.__request(...args);
    };
    view.querySelector('[data-operation="request"]').focus();
  }`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(`${topologyViews}[0].store.busy && ${topologyViews}[0].__releaseRequest`);
  assert.equal(await evaluate(`${topologyViews}[0].querySelector('[data-operation="request"]').disabled`), false, "a running request stays focusable");
  assert.equal(await evaluate(`${topologyViews}[0].querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  assert.deepEqual(await evaluate(`[${standaloneHealthy}.querySelector("button").disabled,${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")]`), [false, "true"], "standalone request actions stay focusable and block repeat activation while busy");
  assert.equal(await evaluate(`document.activeElement === ${topologyViews}[0].querySelector('[data-operation="request"]')`), true, "keyboard focus stays on the running request control");
  await evaluate(`${topologyViews}[0].querySelector('[data-operation="request"]').click()`);
  assert.equal(await evaluate(`${topologyViews}[0].__requestCalls`), 1, "aria-disabled request controls ignore repeat activation");
  await evaluate(`${topologyViews}[0].__releaseRequest()`);
  await until(`${topologyResults}[0].includes("HTTP 200")`, 3000);
  await evaluate(`{
    const view=${topologyViews}[0];
    view.store.lab.request=view.__request;
    delete view.__request;
    delete view.__requestCalls;
    delete view.__releaseRequest;
  }`);
  assert.equal(await evaluate(`${topologyViews}[0].querySelector("[data-topology-status]").dataset.resultState`), "success");
  await evaluate(`${topologyViews}[1].querySelector('[data-operation="request"]').click()`);
  await until(`${topologyResults}[1].includes("ECONNREFUSED")`);
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-topology-status]").dataset.resultState`), "error");
  const incidentMarkers = await evaluate(`(()=>{
    const view=${topologyViews}[1];
    return {phase:getComputedStyle(view.querySelector("[data-phase]"),"::before").backgroundColor,result:getComputedStyle(view.querySelector("[data-topology-status]"),"::before").backgroundColor};
  })()`);
  assert.notEqual(incidentMarkers.phase, incidentMarkers.result, "degraded routing and failed request use distinct state markers");
  assert.deepEqual(await evaluate(`${topologyViews}.slice(0, 2).map(view => view.querySelector("[data-topology-status]").textContent)`), [
    "Last simulated request: HTTP 200.",
    "Last simulated request: Connection refused; the Service has 0 ready endpoints (ECONNREFUSED).",
  ]);
  await evaluate(`{
    const view=${topologyViews}[1];
    view.__request=view.store.lab.request;
    view.store.lab.request=async()=>{throw new Error("simulated request failure")};
    view.querySelector('[data-operation="request"]').click();
  }`);
  await until(`${topologyViews}[1].querySelector("[data-topology-status]").textContent.includes("Request failed: simulated request failure")`);
  await evaluate(`{
    const view=${topologyViews}[1];
    view.store.lab.request=view.__request;
    delete view.__request;
  }`);
  const incidentAction = 'document.querySelector("markata-k8s-action[data-cluster=incident][data-operation=repair-selector]")';
  await evaluate(`{
    const action=${incidentAction};
    action.__setBroken=action.store.lab.setBroken;
    action.__realSetBroken=action.__setBroken.bind(action.store.lab);
    action.store.lab.setBroken=async(...args)=>{
      await action.__realSetBroken(...args);
      throw new Error("simulated endpoint convergence timeout");
    };
    action.querySelector("button").click();
  }`);
  await until(`${incidentAction}.store.operationError?.message.includes("simulated endpoint convergence timeout") && ${incidentAction}.store.lab.state().selectorApp === "web"`);
  assert.equal(await evaluate(`${incidentAction}.querySelector("output").textContent`), "Selector repair failed: simulated endpoint convergence timeout");
  assert.notEqual(await evaluate(`${incidentAction}.querySelector("output").textContent`), "Selector matches", "a failed convergence must not be announced as a successful repair");
  await until(`${topologyViews}[1].querySelector("[data-topology-status]").textContent.includes("Selector repair failed: simulated endpoint convergence timeout")`);
  await evaluate(`(async()=>{
    const action=${incidentAction};
    action.store.lab.setBroken=action.__setBroken;
    delete action.__setBroken;
    await action.__realSetBroken(true);
    delete action.__realSetBroken;
  })()`);
  await until(`${incidentAction}.store.lab.state().selectorApp === "missing" && ${incidentAction}.store.lab.state().endpointCount === 0`);
  await evaluate(`{
    const action=${incidentAction};
    action.__realSetBroken=action.store.lab.setBroken.bind(action.store.lab);
    action.store.lab.setBroken=async(...args)=>{
      const result=await action.__realSetBroken(...args);
      await new Promise(resolve=>{action.__releaseRepair=resolve});
      return result;
    };
    action.querySelector("button").focus();
  }`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(`${incidentAction}.store.busy && ${incidentAction}.store.lab.state().selectorApp === "web" && ${incidentAction}.__releaseRepair`);
  await evaluate(`${incidentAction}.render()`);
  assert.equal(await evaluate(`${incidentAction}.querySelector("button").disabled`), false, "a repairing action stays focusable");
  assert.equal(await evaluate(`${incidentAction}.querySelector("button").getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`document.activeElement === ${incidentAction}.querySelector("button")`), true, "focus stays on the repair control while it runs");
  await evaluate(`${incidentAction}.__releaseRepair()`);
  await until(`!${incidentAction}.store.busy && ${incidentAction}.querySelector("button").disabled && document.activeElement === ${incidentAction}.querySelector("output")`);
  assert.equal(await evaluate(`${incidentAction}.querySelector("output").textContent`), "Selector matches");
  assert.notEqual(await evaluate(`getComputedStyle(${incidentAction}.querySelector("output")).outlineStyle`), "none", "focus remains visible after repair disables its control");
  const repairFocusRing = await focusRingContrast(`${incidentAction}.querySelector("output")`);
  assert.ok(repairFocusRing.opaque, `the repair focus ring and its backdrop must be opaque: ${JSON.stringify(repairFocusRing)}`);
  assert.ok(repairFocusRing.ratio >= 3, `the repair focus ring has less than 3:1 contrast against its backdrop: ${JSON.stringify(repairFocusRing)}`);
  await evaluate(`{
    const action=${incidentAction};
    action.store.lab.setBroken=action.__realSetBroken;
    delete action.__realSetBroken;
    delete action.__releaseRepair;
  }`);
  await until(`${topologyCounts}[1].startsWith("2 ready endpoints") && ${topologyCounts}[2].startsWith("2 ready endpoints")`);
  assert.deepEqual(await evaluate(`${topologyViews}.slice(1).map(view=>view.querySelector("[data-route]").textContent)`), [
    "Fixture expectation: app: web matches the web workload. Pod labels and per-Pod EndpointSlice targets are not exposed.",
    "Fixture expectation: app: web matches the web workload. Pod labels and per-Pod EndpointSlice targets are not exposed.",
  ]);
  await until(`${topologyViews}[1].querySelectorAll(".k8s-topology__pod-state--ready").length === 2`);
  await until(`${topologyViews}[2].querySelector('[data-operation="request"]').disabled === false && ${topologyViews}[2].querySelector('[data-operation="request"]').getAttribute("aria-disabled") === "false"`);
  await evaluate(`{
    const view=${topologyViews}[2];
    const lab=view.store.lab;
    view.__settledState=lab.state;
    lab.state=()=>({...view.__settledState(),endpointCount:1});
    view.render();
  }`);
  assert.equal(await evaluate(`${topologyViews}[2].querySelector('[data-operation="request"]').disabled`), true, "Send stays unavailable while a repaired selector reports only one of two endpoints");
  assert.equal(await evaluate(`${topologyViews}[2].querySelector("[data-reason]").textContent`), "Waiting for the EndpointSlice count to match the Ready Pod snapshot.");
  await evaluate(`{
    const view=${topologyViews}[2];
    view.store.lab.state=view.__settledState;
    delete view.__settledState;
    view.render();
  }`);
  await until(`${topologyViews}[2].querySelector('[data-operation="request"]').disabled === false`);
  await evaluate(`{
    const view=${topologyViews}[2];
    const lab=view.store.lab;
    view.__request=lab.request.bind(lab);
    lab.request=async()=>({code:"ECONNREFUSED"});
    view.querySelector('[data-operation="request"]').click();
  }`);
  await until(`${topologyViews}[2].querySelector("[data-topology-status]").textContent.includes("despite 2 ready endpoints reported")`);
  assert.equal(await evaluate(`${topologyViews}[2].querySelector("[data-topology-status]").textContent`), "Last simulated request: Connection refused (ECONNREFUSED) despite 2 ready endpoints reported.");
  await evaluate(`{
    const view=${topologyViews}[2];
    view.store.lab.request=view.__request;
    delete view.__request;
  }`);
  await evaluate(`${topologyViews}[2].querySelector('[data-operation="request"]').click()`);
  await until(`${topologyResults}[1].includes("HTTP 200") && ${topologyResults}[2].includes("HTTP 200")`);
  assert.deepEqual(await evaluate(topologyCounts), [
    "2 ready endpoints reported (count only)",
    "2 ready endpoints reported (count only)",
    "2 ready endpoints reported (count only)",
  ]);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector("[data-topology-status]").textContent)`), [
    "Last simulated request: HTTP 200.",
    "Last simulated request: HTTP 200.",
    "Last simulated request: HTTP 200.",
  ]);
  assert.deepEqual(await evaluate(`${topologyViews}.map(view => view.querySelector("[data-topology-status]").dataset.resultState)`), ["success", "success", "success"]);
  assert.deepEqual(await evaluate('(()=>{const view=document.querySelector("markata-k8s-view[data-cluster=incident]");return [view.querySelector("[data-count]").textContent,view.querySelector("[data-result]").textContent]})()'), ["2", "HTTP 200"]);
  await evaluate(`${incidentAction}.store.lab.setBroken(true)`);
  await until(`${topologyViews}[1].store.lab.state().selectorApp === "missing" && ${topologyCounts}[1].startsWith("0 ready endpoints")`);
  assert.deepEqual(await evaluate(`[${topologyViews}[1].querySelector('[data-operation="request"]').getAttribute("aria-disabled"),${standaloneIncident}.querySelector("button").getAttribute("aria-disabled")]`), ["false", "false"], "a reversed selector mismatch with a complete Pod snapshot is sendable");
  await evaluate(`${standaloneIncident}.querySelector("button").click()`);
  await until(`${topologyResults}[1].includes("ECONNREFUSED")`);
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success]").textContent`), "HTTP 200", "the earlier success remains historical evidence after the route reverses");
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success-row]").hidden`), false, "the earlier success is visible beside a later refusal");
  await evaluate(`${incidentAction}.store.lab.setBroken(false)`);
  await until(`${topologyCounts}[1].startsWith("2 ready endpoints") && ${topologyViews}[1].store.lab.state().selectorApp === "web"`);
  await evaluate(`${standaloneIncident}.querySelector("button").click()`);
  await until(`${topologyResults}[1].includes("HTTP 200")`);
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success]").textContent`), "HTTP 200");
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success-row]").hidden`), true, "a recovered request does not repeat its latest HTTP 200 result");
  await expireRequest(evaluate, `${topologyViews}[1].store`);
  assert.deepEqual(await evaluate(`(()=>{
    const view=${topologyViews}[1];
    return [view.store.pods.length,view.querySelector("[data-phase]").textContent,
      view.querySelector("[data-nodes] .k8s-topology__pod-name"),view.querySelector("[data-count]").textContent,
      view.querySelector("[data-last-success]").textContent];
  })()`), [0, "Closed", null, "Not observed", "HTTP 200"]);
  assert.match(await evaluate(`${topologyViews}[1].querySelector("output").textContent`), /Request failed: Simulated request timed out/);
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the mobile topology must not overflow horizontally");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "dark reduced-motion layout must remain within the mobile viewport");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await command("Emulation.clearDeviceMetricsOverride");

  await command("Page.navigate", { url: origin + "/readiness/" });
  await until("location.pathname === '/readiness/' && document.querySelector('markata-k8s-readiness')");
  const readiness = 'document.querySelector("markata-k8s-readiness")';
  const baseline = `${readiness}.querySelector('[data-lane="baseline"]')`;
  const probe = `${readiness}.querySelector('[data-lane="probe"]')`;
  const baseStore = `${readiness}.stores.get("healthy")`;
  const probeStore = `${readiness}.stores.get("incident")`;
  const compactViews = 'document.querySelectorAll("markata-k8s-view[data-fixture=readiness-probe]")';
  const engineRequestsBeforeStart = requests.filter(url => url.endsWith("/engine.mjs")).length;
  const screenshotDir = new URL("./article/screenshots/", import.meta.url);
  await mkdir(screenshotDir, { recursive: true });
  assert.equal(await evaluate(`${readiness}.querySelectorAll("[data-fallback]")[0].hidden`), true);
  assert.equal(await evaluate(`${readiness}.querySelectorAll("button[data-operation]").length`), 7);
  assert.deepEqual(await evaluate(`Array.from(${compactViews},view=>view.querySelector("strong").textContent)`), [
    "Healthy reference · read-only mirror",
    "Probe lane · read-only mirror",
  ], "compact repeated views identify themselves as read-only mirrors");
  assert.deepEqual(await evaluate(`Array.from(${compactViews},view=>[view.hasAttribute("data-readonly"),view.querySelectorAll("button").length])`), [[true,0],[true,0]], "read-only mirrors display shared state without a cluster start control");
  const initialGuidance = await evaluate(`(()=>{
    const request=${baseline}.querySelector('[data-operation="request"]');
    const reset=${readiness}.querySelector('[data-operation="reset"]');
    const reason=${baseline}.querySelector('[data-action-reason="request"]');
    const resetReason=${readiness}.querySelector('[data-reset-reason]');
    const probe=${probe};
    const resetTools=${readiness}.querySelector('[data-reset-tools]');
    const fail=probe.querySelector('[data-operation="fail-readiness"]');
    const failReason=probe.querySelector('[data-action-reason="fail-readiness"]');
    const store=${probeStore};
    return {started:Boolean(store.lab),busy:store.busy,closed:store.closed,probeStatus:store.lab?.state().probeResponseStatus??null,requestAdmission:store.requestAdmission(),requestReason:reason.textContent,requestDescribed:request.getAttribute("aria-describedby")===reason.id,resetAvailable:resetTools.dataset.available,resetAriaHidden:resetTools.getAttribute("aria-hidden"),resetInert:resetTools.inert,resetReasonHidden:resetReason.hidden,resetDescribed:reset.hasAttribute("aria-describedby"),failHidden:fail.hidden,failDisabled:fail.getAttribute("aria-disabled"),failReason:failReason.textContent,failDescribed:fail.getAttribute("aria-describedby")===failReason.id,restoreHidden:probe.querySelector('[data-operation="restore-readiness"]').hidden};
  })()`);
  assert.deepEqual(initialGuidance, {started:false,busy:false,closed:false,probeStatus:null,requestAdmission:{allowed:false,code:"not-started",reason:"Start the cluster before sending a request."},requestReason:"Start this cluster first.",requestDescribed:true,resetAvailable:"false",resetAriaHidden:"true",resetInert:true,resetReasonHidden:true,resetDescribed:false,failHidden:false,failDisabled:"true",failReason:"Start this cluster first.",failDescribed:true,restoreHidden:true});
  const initialDisabledStyle = await evaluate(`(()=>{
    const lane=${baseline};
    const disabled=lane.querySelector('button[data-operation="request"]');
    const available=lane.querySelector('button[data-operation="start"]');
    const colors=value=>value.match(/[\\d.]+/g).slice(0,3).map(channel=>Number(channel)/255);
    const luminance=value=>colors(value).map(channel=>channel<=.04045?channel/12.92:((channel+.055)/1.055)**2.4).reduce((sum,channel,index)=>sum+channel*[.2126,.7152,.0722][index],0);
    const background=getComputedStyle(document.body).backgroundColor;
    const foreground=getComputedStyle(disabled).color;
    const a=luminance(foreground),b=luminance(background);
    return {disabled:disabled.getAttribute("aria-disabled"),disabledBorder:getComputedStyle(disabled).borderTopStyle,available:getComputedStyle(available).borderTopStyle,reason:lane.querySelector('[data-action-reason="request"]').textContent,described:disabled.getAttribute("aria-describedby")===lane.querySelector('[data-action-reason="request"]').id,contrast:(Math.max(a,b)+.05)/(Math.min(a,b)+.05)};
  })()`);
  assert.equal(initialDisabledStyle.disabled, "true");
  assert.equal(initialDisabledStyle.disabledBorder, "dashed");
  assert.equal(initialDisabledStyle.available, "solid");
  assert.equal(initialDisabledStyle.reason, "Start this cluster first.");
  assert.equal(initialDisabledStyle.described, true);
  assert.ok(initialDisabledStyle.contrast >= 4.5, `unavailable request text contrast was ${initialDisabledStyle.contrast}`);
  const captureNotStarted = async (width, height, mode, name) => {
    await command("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: width < 600 });
    await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: mode }, { name: "prefers-reduced-motion", value: "no-preference" }] });
    await evaluate(`(()=>{
      const root=document.documentElement;
      const token=${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")};
      const palette=getComputedStyle(root).getPropertyValue(token).replace(/["']/g,"").trim();
      if(typeof window.markata?.paletteSwitcher?.setColorMode === "function") window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});
      else {root.dataset.theme=${JSON.stringify(mode)};root.classList.toggle("dark",${JSON.stringify(mode)} === "dark");root.dataset.palette=palette;}
    })()`);
    await evaluate("new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))");
    await evaluate("new Promise(resolve=>setTimeout(resolve,200))");
    await evaluate(`${readiness}.scrollIntoView({behavior:"instant",block:"start"})`);
    const progressVisibility = await evaluate(`(()=>{const progress=document.querySelector(".article-progress");if(!progress)return null;const previous=progress.style.visibility;progress.style.visibility="hidden";return previous})()`);
    const box = await evaluate(`(()=>{const rect=${readiness}.getBoundingClientRect();return {x:0,y:window.scrollY+rect.top,width:document.documentElement.clientWidth,height:Math.ceil(rect.height)}})()`);
    const capture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...box, scale: 1 } });
    await writeFile(new URL(name, screenshotDir), Buffer.from(capture.data, "base64"));
    if (progressVisibility !== null) await evaluate(`document.querySelector(".article-progress").style.visibility=${JSON.stringify(progressVisibility)}`);
  };
  await captureNotStarted(1280, 900, "light", "readiness-not-started-desktop-light.png");
  await captureNotStarted(1280, 900, "dark", "readiness-not-started-desktop-dark.png");
  await captureNotStarted(390, 844, "light", "readiness-not-started-mobile-light.png");
  await captureNotStarted(390, 844, "dark", "readiness-not-started-mobile-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await evaluate(`window.markata?.paletteSwitcher?.setColorMode?.("light")`);
  const measureLaneAlignment = async () => evaluate(`(()=>{
    const lanes=[${baseline},${probe}];
    const top=(lane,selector,index=0)=>lane.querySelectorAll(selector)[index].getBoundingClientRect().top;
    const delta=(selector,index=0)=>Math.abs(top(lanes[0],selector,index)-top(lanes[1],selector,index));
    return {
      start:delta('[data-operation="start"]'),
      probeAction:delta('.k8s-readiness__probe-slot'),
      request:delta('[data-operation="request"]'),
      status:delta('.k8s-readiness__status'),
      details:delta('.k8s-readiness__details > summary'),
      observations:[0,1,2,3].map(index=>delta('.k8s-readiness__summary > div',index)),
    };
  })()`);
  const assertLaneAlignment = async state => {
    const alignment = await measureLaneAlignment();
    assert.ok(Object.values(alignment).flat().every(delta => delta <= 1), `${state} lane rows align within one pixel: ${JSON.stringify(alignment)}`);
  };
  await assertLaneAlignment("not-started");
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, engineRequestsBeforeStart, "the readiness page does not load the engine before interaction");
  await evaluate(`${baseline}.querySelector('[data-operation="start"]').focus()`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(`${baseStore}.busy && ${baseline}.querySelector('[data-action-reason="start"]').textContent === "Working. Wait for this cluster to finish."`);
  assert.equal(await evaluate(`${baseline}.querySelector('[data-lane-status]').textContent`), "Working", "the lane heading describes startup while it is busy");
  try {
    await until(`${baseStore}.lab`);
  } catch (error) {
    console.error("Readiness startup diagnostics:", await evaluate(`({button:${baseline}.querySelector('[data-operation="start"]')?.outerHTML,store:{busy:${baseStore}.busy,closed:${baseStore}.closed,message:${baseStore}.message,operationError:${baseStore}.operationError,lab:${baseStore}.lab},exceptions:${JSON.stringify(exceptions)}})`));
    throw error;
  }
  await until(`${baseline}.querySelector("[data-probe]").textContent === "HTTP 200" && ${baseline}.querySelector("[data-count]").textContent === "1"`);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, engineRequestsBeforeStart + 1, "the first explicit start loads the bundled engine once");
  assert.equal(await evaluate(`document.activeElement === ${baseline}.querySelector("output")`), true, "Start hands keyboard focus to the baseline status");
  await evaluate(`${probe}.querySelector('[data-operation="start"]').click()`);
  await until(`${probe}.querySelector("[data-probe]").textContent === "HTTP 200" && ${probe}.querySelector("[data-count]").textContent === "1"`);
  assert.equal(await evaluate(`${baseStore}.lab.snapshot()[0].uid !== ${probeStore}.lab.snapshot()[0].uid`), true, "independent clusters receive different Pod UIDs");
  const initialUID = await evaluate(`${probeStore}.lab.snapshot()[0].uid`);
  assert.equal(await evaluate(`${probe}.querySelector('[data-uid-continuity]').textContent`), "UID unchanged within this cluster.");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="fail-readiness"]').hidden`), false, "the healthy probe lane shows the Fail action");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="restore-readiness"]').hidden`), true, "the healthy probe lane hides the inapplicable Restore action");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-operation="reset"]').hasAttribute("aria-describedby")`), false, "available reset has no disabled reason");
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-phase]').textContent,lane.querySelector('[data-ready]').textContent,lane.querySelector('[data-restarts]').textContent])`), [
    ["Running", "true", "0"], ["Running", "true", "0"],
  ]);
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-summary-ready]').textContent,lane.querySelector('[data-summary-count]').textContent,lane.querySelector('[data-summary-result]').textContent,lane.querySelector('[data-summary-restarts]').textContent])`), [
    ["true", "1", "Not sent", "0"], ["true", "1", "Not sent", "0"],
  ], "the compact comparison exposes the current Ready, endpoint, request, and restart facts before details");
  await assertLaneAlignment("healthy");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-comparison-status]').textContent`), "Probe lane Ready: configured readiness response HTTP 200; 1 ready endpoint.");
  assert.equal(await evaluate(`${readiness}.querySelector('.k8s-readiness__comparison').dataset.state`), "ready");
  assert.equal(await evaluate(`getComputedStyle(${readiness}.querySelector('[data-comparison-status]')).fontStyle`), "normal", "the current comparison state is upright and readable");
  assert.equal(await evaluate(`[${baseline},${probe}].every(lane=>!lane.querySelector('.k8s-readiness__details').open)`), true, "full Pod details start collapsed so the mobile comparison stays compact");

  const fail = `${probe}.querySelector('[data-operation="fail-readiness"]')`;
  await evaluate(`${fail}.focus()`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(`${probeStore}.busy`);
  assert.equal(await evaluate(`${fail}.disabled`), false, "the running probe control remains focusable");
  assert.equal(await evaluate(`document.activeElement === ${fail}`), true, "focus remains on the probe control while it runs");
  assert.equal(await evaluate(`${probe}.querySelector('[data-action-reason="fail-readiness"]').textContent`), "Working. Wait for this cluster to finish.");
  await until(`${probe}.querySelector("[data-probe]").textContent === "HTTP 503" && ${probe}.querySelector("[data-count]").textContent === "0" && !${probeStore}.busy`);
  await assertLaneAlignment("probe-failing");
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-phase]').textContent,lane.querySelector('[data-ready]').textContent,lane.querySelector('[data-restarts]').textContent])`), [
    ["Running", "true", "0"], ["Running", "false", "0"],
  ]);
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-summary-ready]').textContent,lane.querySelector('[data-summary-count]').textContent,lane.querySelector('[data-lane-status]').textContent])`), [["true","1","Ready"],["false","0","Not Ready"]], "the compact state comparison reflects the probe failure");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-comparison-status]').textContent`), "Probe lane not Ready: configured readiness response HTTP 503; 0 ready endpoints.");
  assert.equal(await evaluate(`${readiness}.querySelector('.k8s-readiness__comparison').dataset.state`), "probe-failing");
  assert.equal(await evaluate(`${probeStore}.lab.snapshot()[0].uid`), initialUID, "probe failure keeps the same Pod UID");
  assert.equal(await evaluate(`${probe}.querySelector("[data-uid]").textContent`), initialUID, "the full Pod UID is visible for within-cluster comparison");
  assert.equal(await evaluate(`${probe}.querySelector('[data-uid-continuity]').textContent`), "UID unchanged within this cluster.");
  assert.ok(await evaluate(`${probe}.querySelector("h4").textContent.startsWith("Probe lane")`));
  assert.equal(await evaluate(`${probe}.querySelector('[data-lane-status]').textContent`), "Not Ready");
  assert.equal(await evaluate(`${probe}.querySelector("output").textContent`), "Readiness changed.");
  assert.equal(await evaluate(`${fail}.getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${fail}.hidden`), true, "the no-longer-applicable Fail action is hidden after failure");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="restore-readiness"]').hidden`), false, "Restore becomes the visible probe action");
  assert.equal(await evaluate(`document.activeElement === ${probe}.querySelector("output")`), true, "focus moves to the lane status when the completed action is hidden");
  await evaluate(`${fail}.click()`);
  assert.equal(await evaluate(`${probeStore}.lab.state().probeResponseStatus`), 503, "activating an unavailable action does not change the probe");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="restore-readiness"]').getAttribute("aria-disabled")`), "false");

  await evaluate(`Promise.all([${baseline}.querySelector('[data-operation="request"]').click(), ${probe}.querySelector('[data-operation="request"]').click()])`);
  await until(`${baseStore}.lab.state().lastRequest?.status === 200 && ${probeStore}.lab.state().lastRequest?.code === "ECONNREFUSED" && !${baseStore}.busy && !${probeStore}.busy`);
  assert.equal(await evaluate(`${baseline}.querySelector("[data-summary-result]").textContent`), "HTTP 200");
  assert.equal(await evaluate(`${probe}.querySelector('[data-summary-result]').textContent`), "Connection refused", "the summary keeps the request outcome short");
  assert.equal(await evaluate(`${probe}.querySelector('[data-summary-result]').getAttribute('aria-label')`), "Connection refused (ECONNREFUSED)", "assistive technology gets the full refusal code");
  assert.equal(await evaluate(`${probe}.querySelector('[data-result]').textContent`), "(ECONNREFUSED)", "the error code remains visible beneath the plain-language result");
  assert.equal(await evaluate(`${probe}.querySelector('[data-result]').hidden`), false, "the observed refusal code is shown only when it applies");
  assert.equal(await evaluate(`${baseline}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "false", "the healthy request remains available after it settles");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-operation="reset"]').getAttribute("aria-disabled")`), "false", "reset remains available after both clusters settle");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="fail-readiness"]').hidden`), true, "the already-failed probe action is hidden");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="restore-readiness"]').getAttribute("aria-disabled")`), "false", "the recovery action is available");
  assert.equal(await evaluate(`${probe}.querySelector("output").textContent`), "Request complete.");

  const setCaptureTheme = async mode => {
    await evaluate(`(()=>{
      const root=document.documentElement;
      const token=${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")};
      const palette=getComputedStyle(root).getPropertyValue(token).replace(/["']/g,"").trim();
      if(!palette) throw new Error("Missing palette token: "+token);
      if(typeof window.markata?.paletteSwitcher?.setColorMode === "function") {
        window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});
      } else {
        root.dataset.theme=${JSON.stringify(mode)};
        root.classList.toggle("dark",${JSON.stringify(mode)} === "dark");
        root.dataset.palette=palette;
      }
    })()`);
    await until(`document.documentElement.dataset.theme === ${JSON.stringify(mode)}`);
    await evaluate("new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))");
    await evaluate("new Promise(resolve=>setTimeout(resolve,200))");
    const state = await evaluate(`(()=>{
      const background=getComputedStyle(document.body).backgroundColor;
      const rgb=value=>{const values=value.match(/[\\d.]+/g);if(!values)throw new Error("Unparseable contrast color: "+value);return values.slice(0,3).map(channel=>Number(channel)/255)};
      const luminance=value=>{const channels=rgb(value).map(channel=>channel<=.04045?channel/12.92:((channel+.055)/1.055)**2.4);return .2126*channels[0]+.7152*channels[1]+.0722*channels[2]};
      const ratio=(foreground,surface=background)=>{const a=luminance(foreground),b=luminance(surface);return (Math.max(a,b)+.05)/(Math.min(a,b)+.05)};
      const healthy=${baseline},failing=${probe};
      const successColor=getComputedStyle(healthy.querySelector('[data-summary-result]')).color;
      const errorColor=getComputedStyle(failing.querySelector('[data-summary-result]')).color;
      const summarySuccessColor=getComputedStyle(healthy.querySelector('[data-summary-result]')).color;
      const summaryErrorColor=getComputedStyle(failing.querySelector('[data-summary-result]')).color;
      const summaryLabelColor=getComputedStyle(failing.querySelector('.k8s-readiness__summary dt')).color;
      const continuityColor=getComputedStyle(failing.querySelector('.k8s-readiness__summary-uid')).color;
      const eyebrowColor=getComputedStyle(document.querySelector('.k8s-readiness__eyebrow')).color;
      const readyLaneColor=getComputedStyle(healthy.querySelector('[data-lane-status]')).color;
      return {palette:document.documentElement.dataset.palette,theme:document.documentElement.dataset.theme,background,successContrast:ratio(successColor),errorContrast:ratio(errorColor),summarySuccessContrast:ratio(summarySuccessColor),summaryErrorContrast:ratio(summaryErrorColor),summaryLabelContrast:ratio(summaryLabelColor),continuityContrast:ratio(continuityColor),eyebrowContrast:ratio(eyebrowColor),readyLaneContrast:ratio(readyLaneColor)};
    })()`);
    assert.match(state.palette, new RegExp(mode), `the ${mode} capture must use an explicitly selected ${mode} palette`);
    const luminance = state.background.match(/[\d.]+/g).slice(0, 3).map(value => Number(value) / 255).map(channel => channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4);
    const backgroundLuminance = .2126 * luminance[0] + .7152 * luminance[1] + .0722 * luminance[2];
    assert.ok(mode === "light" ? backgroundLuminance > .7 : backgroundLuminance < .2, `${mode} palette luminance was ${backgroundLuminance}: ${JSON.stringify(state)}`);
    assert.ok(state.successContrast >= 4.5, `${mode} success text contrast was ${state.successContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.errorContrast >= 4.5, `${mode} error text contrast was ${state.errorContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.summarySuccessContrast >= 4.5, `${mode} summary success text contrast was ${state.summarySuccessContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.summaryErrorContrast >= 4.5, `${mode} summary error text contrast was ${state.summaryErrorContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.summaryLabelContrast >= 4.5, `${mode} summary label contrast was ${state.summaryLabelContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.continuityContrast >= 4.5, `${mode} UID continuity contrast was ${state.continuityContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.eyebrowContrast >= 4.5, `${mode} eyebrow contrast was ${state.eyebrowContrast}: ${JSON.stringify(state)}`);
    assert.ok(state.readyLaneContrast >= 4.5, `${mode} Ready lane state contrast was ${state.readyLaneContrast}: ${JSON.stringify(state)}`);
    return state;
  };
  const assertDisabledActionStyle = async () => {
    const actions = await evaluate(`(()=>{
      const lane=${probe};
      const fail=lane.querySelector('button[data-operation="fail-readiness"]');
      const restore=lane.querySelector('button[data-operation="restore-readiness"]');
      const unavailable=fail.hidden?fail:restore;
      const available=fail.hidden?restore:fail;
      const styles=element=>{const style=getComputedStyle(element);return {borderTopStyle:style.borderTopStyle,borderTopColor:style.borderTopColor,backgroundColor:style.backgroundColor}};
      return {laneStatus:lane.querySelector('[data-lane-status]').textContent,failHidden:fail.hidden,restoreHidden:restore.hidden,unavailableOperation:unavailable.dataset.operation,unavailable:styles(unavailable),available:styles(available),availableDisabled:available.getAttribute('aria-disabled')};
    })()`);
    const failing = actions.laneStatus === "Not Ready";
    assert.equal(actions.failHidden, failing, "Fail appears only while the configured response is healthy");
    assert.equal(actions.restoreHidden, !failing, "Restore appears only while the configured response is failing");
    assert.equal(actions.unavailable.borderTopStyle, "dashed", "the hidden inapplicable action retains the unavailable visual rule");
    assert.equal(actions.available.borderTopStyle, "solid", "the applicable action has a solid border");
    assert.equal(actions.availableDisabled, "false", "the applicable probe action is enabled");
    const focusExpression = `${probe}.querySelector('button[data-operation="${failing ? "restore-readiness" : "fail-readiness"}"]')`;
    await evaluate(`${focusExpression}.focus()`);
    const focus = await focusRingContrast(focusExpression);
    assert.ok(focus.opaque && focus.ratio >= 3, `the readiness focus ring must contrast with its surface: ${JSON.stringify(focus)}`);
  };
  const captureReadiness = async name => {
    await evaluate("document.activeElement?.blur?.()");
    await evaluate(`${readiness}.scrollIntoView({behavior:"instant",block:"start"})`);
    const progressVisibility = await evaluate(`(()=>{
      const progress=document.querySelector(".article-progress");
      if(!progress) return null;
      const previous=progress.style.visibility;
      progress.style.visibility="hidden";
      return previous;
    })()`);
    const box = await evaluate(`(()=>{const rect=${readiness}.getBoundingClientRect();return {x:0,y:window.scrollY+rect.top,width:document.documentElement.clientWidth,height:Math.ceil(rect.height)}})()`);
    const capture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...box, scale: 1 } });
    await writeFile(new URL(name, screenshotDir), Buffer.from(capture.data, "base64"));
    if (progressVisibility !== null) {
      await evaluate(`document.querySelector(".article-progress").style.visibility=${JSON.stringify(progressVisibility)}`);
    }
  };
  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  const lightFailureBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(lightFailureBorders.healthy, lightFailureBorders.probe, "light-theme lane borders distinguish ready and failing states");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-failure-desktop-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  const darkFailureBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(darkFailureBorders.healthy, darkFailureBorders.probe, "dark-theme lane borders distinguish ready and failing states");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-failure-desktop-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  const mobileLightBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(mobileLightBorders.healthy, mobileLightBorders.probe, "mobile light lane borders distinguish ready and failing states");
  assert.ok(await evaluate(`parseFloat(getComputedStyle(${probe}.querySelector('[data-uid]')).fontSize) >= 13.6`), "mobile Pod UIDs use at least 0.85rem text");
  await captureReadiness("readiness-failure-mobile-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  const mobileDarkBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(mobileDarkBorders.healthy, mobileDarkBorders.probe, "mobile dark lane borders distinguish ready and failing states");
  await captureReadiness("readiness-failure-mobile-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 320, height: 800, deviceScaleFactor: 1, mobile: true });
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the readiness article has no horizontal overflow at 320px");
  await setCaptureTheme("light");
  await captureReadiness("readiness-failure-mobile-320-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await captureReadiness("readiness-failure-mobile-320-dark.png");
  await command("Emulation.clearDeviceMetricsOverride");
  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });

  // The later compact placement is the same cluster store; remounting it does not replay or reset state.
  await evaluate(`${compactViews}[1].scrollIntoView({behavior:"instant",block:"center"})`);
  await until(`${compactViews}.length === 2`);
  assert.deepEqual(await evaluate(`Array.from(${compactViews},view=>[view.querySelector('[data-probe]').textContent,view.querySelector('[data-ready]').textContent,view.querySelector('[data-count]').textContent,view.querySelector('[data-result]').textContent])`), [
    ["HTTP 200", "true", "1", "HTTP 200"], ["HTTP 503", "false", "0", "Connection refused (ECONNREFUSED)"],
  ]);
  await evaluate(`{
    const view=${compactViews}[1];
    const marker=document.createComment("readiness view");
    view.replaceWith(marker);
    const copy=view.cloneNode(true);
    marker.replaceWith(copy);
    window.__remountedReadinessView=copy;
  }`);
  await until(`window.__remountedReadinessView.querySelector("[data-probe]").textContent === "HTTP 503"`);
  assert.equal(await evaluate(`window.__remountedReadinessView.store === ${probeStore}`), true, "remount shares the same article-scoped cluster store");
  assert.equal(await evaluate(`window.__remountedReadinessView.querySelector("[data-uid]").textContent`), initialUID, "the compact placement also shows the full same Pod UID");
  assert.equal(await evaluate(`${probeStore}.lab.state().lastRequest.code`), "ECONNREFUSED", "remount does not send a request");

  await evaluate(`${probe}.querySelector('[data-operation="restore-readiness"]').click()`);
  await until(`${probe}.querySelector("[data-probe]").textContent === "HTTP 200" && ${probe}.querySelector("[data-count]").textContent === "1" && !${probeStore}.busy`);
  await assertLaneAlignment("recovered");
  const restore = `${probe}.querySelector('[data-operation="restore-readiness"]')`;
  assert.equal(await evaluate(`${restore}.getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${restore}.hidden`), true, "Restore is hidden after recovery");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="fail-readiness"]').hidden`), false, "Fail is the visible probe action after recovery");
  await evaluate(`${restore}.click()`);
  assert.equal(await evaluate(`${probeStore}.lab.state().probeResponseStatus`), 200, "activating an unavailable restore action does not change the probe");
  assert.equal(await evaluate(`${probeStore}.lab.snapshot()[0].uid`), initialUID, "probe recovery keeps the same Pod UID");
  assert.equal(await evaluate(`${probe}.querySelector('[data-uid-continuity]').textContent`), "UID unchanged within this cluster.");
  assert.ok(await evaluate(`${probe}.querySelector("h4").textContent.startsWith("Probe lane")`), "the lane name remains correct after recovery");
  assert.equal(await evaluate(`${probe}.querySelector('[data-lane-status]').textContent`), "Ready");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-comparison-status]').textContent`), "Probe lane Ready: configured readiness response HTTP 200; 1 ready endpoint.");
  assert.equal(await evaluate(`${probe}.querySelector("[data-restarts]").textContent`), "0");
  assert.equal(await evaluate(`${probe}.querySelector("[data-summary-result]").textContent`), "Connection refused", "recovery does not rewrite the previous request result");
  assert.equal(await evaluate(`${probe}.querySelector('[data-result]').hidden`), false, "recovery keeps the prior refusal code visible");
  await evaluate(`Promise.all([${baseline}.querySelector('[data-operation="request"]').click(), ${probe}.querySelector('[data-operation="request"]').click()])`);
  await until(`${baseStore}.lab.state().lastRequest?.status === 200 && ${probeStore}.lab.state().lastRequest?.status === 200 && !${baseStore}.busy && !${probeStore}.busy`);
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-summary-result]').textContent,lane.querySelector('[data-count]').textContent,lane.querySelector('[data-restarts]').textContent])`), [
    ["HTTP 200", "1", "0"], ["HTTP 200", "1", "0"],
  ]);
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>lane.querySelector('[data-summary-result]').textContent)`), ["HTTP 200", "HTTP 200"], "the top comparison rows show the latest successful attempt");

  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-recovered-desktop-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-recovered-desktop-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-recovered-mobile-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await assertDisabledActionStyle();
  await captureReadiness("readiness-recovered-mobile-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 320, height: 800, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the recovered readiness view must not overflow at 320px");
  await captureReadiness("readiness-recovered-mobile-320-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await captureReadiness("readiness-recovered-mobile-320-dark.png");
  await command("Emulation.clearDeviceMetricsOverride");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "forced-colors", value: "active" }, { name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  const forcedColorButtons = await evaluate(`(()=>{
    const lane=${probe};
    const fail=lane.querySelector('button[data-operation="fail-readiness"]');
    const restore=lane.querySelector('button[data-operation="restore-readiness"]');
    const unavailable=fail.hidden?fail:restore;
    const available=fail.hidden?restore:fail;
    return {active:matchMedia('(forced-colors: active)').matches,unavailable:getComputedStyle(unavailable).borderTopStyle,available:getComputedStyle(available).borderTopStyle};
  })()`);
  assert.equal(forcedColorButtons.active, true, "the browser is emulating forced colors");
  assert.deepEqual([forcedColorButtons.unavailable,forcedColorButtons.available], ["dashed", "solid"], "forced-colors keeps unavailable and available controls visually distinct");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "forced-colors", value: "none" }, { name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });

  await evaluate(`{
    const lab=${probeStore}.lab;
    ${probeStore}.__originalRequest=lab.request.bind(lab);
    lab.request=async()=>{throw new Error("simulated request transport error")};
    ${probe}.querySelector('[data-operation="request"]').click();
  }`);
  await until(`${probeStore}.lastAttempt?.result === "Request failed: simulated request transport error" && !${probeStore}.busy`);
  assert.equal(await evaluate(`${probe}.querySelector('[data-summary-result]').textContent`), "Request failed: simulated request transport error");
  assert.equal(await evaluate(`${probe}.querySelector('[data-summary-result]').dataset.state`), "error");
  assert.equal(await evaluate(`${probe}.querySelector("output").textContent`), "Request failed.");
  assert.equal(await evaluate(`${probe}.querySelector('[data-lane-status]').textContent`), "Ready", "a failed request does not imply that the observed Pod became unready");
  assert.equal(await evaluate(`${probe}.dataset.state`), "ready", "the lane status remains tied to observed readiness");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-comparison-status]').textContent`), "Probe lane Ready: configured readiness response HTTP 200; 1 ready endpoint.");
  assert.equal(await evaluate(`${compactViews}[1].querySelector('[data-result]').textContent`), "Request failed: simulated request transport error", "compact views share a thrown request result");
  assert.equal(await evaluate(`${compactViews}[1].querySelector('[data-result]').dataset.state`), "error", "compact request errors carry their state");
  assert.equal(await evaluate(`${probeStore}.lastSuccess`), "HTTP 200", "a failed latest attempt does not erase the last success");
  assert.equal(await evaluate(`${probeStore}.lab.state().lastRequest.status`), 200, "the engine's prior success remains distinct from the thrown attempt");
  await evaluate(`${probeStore}.lab.request=${probeStore}.__originalRequest; delete ${probeStore}.__originalRequest`);

  await evaluate(`{
    const labs=window.__readinessLabs=[${baseStore}.lab,${probeStore}.lab];
    const closes=window.__resetCloses=[0,0];
    const [closeBaseline,closeProbe]=labs.map(lab=>lab.close.bind(lab));
    const baselineGate=new Promise(resolve=>{window.__releaseBaseline=resolve});
    labs[0].close=async()=>{
      closes[0]++;
      await baselineGate;
      return closeBaseline();
    };
    labs[1].close=async()=>{
      if(++closes[1] === 1) throw new Error("simulated close failure");
      return closeProbe();
    };
  }`);
  await evaluate(`${readiness}.querySelector('button[data-operation="reset"]').click()`);
  await until(`${probeStore}.operationError?.operation === "reset" && ${baseStore}.busy`);
  await evaluate(`{
    const view=${readiness};
    window.__resetMirror=view.cloneNode(true);
    view.after(window.__resetMirror);
  }`);
  const mirrorReset = `window.__resetMirror.querySelector('button[data-operation="reset"]')`;
  assert.equal(await evaluate(`${mirrorReset}.getAttribute("aria-disabled")`), "true", "every readiness placement shares pending reset");
  await evaluate(`${mirrorReset}.click(); window.__resetMirror.article.reset()`);
  assert.deepEqual(await evaluate("window.__resetCloses"), [1, 1], "a concurrent remount cannot close either adapter twice");
  await evaluate("window.__releaseBaseline()");
  await until(`${readiness}.article.resetPhase === "failed"`);
  assert.equal(await evaluate(`${baseStore}.lab`), null, "the successful lane releases its adapter");
  assert.equal(await evaluate(`${probeStore}.lab === window.__readinessLabs[1]`), true, "failed reset retains ownership of the cluster");
  assert.deepEqual(await evaluate(`[
    ${probeStore}.pods.length,
    ${probe}.querySelector('[data-probe]').textContent,
    ${probe}.querySelector('[data-count]').textContent,
    ${probe}.querySelector('[data-summary-result]').textContent,
    ${compactViews}[1].querySelector('[data-uid]').title
  ]`), [0, "Not observed", "Not observed", "Not sent", ""], "failed cleanup clears stale observations in all placements");
  assert.equal(await evaluate(`${probe}.querySelector("output").textContent`), "Reset failed: simulated close failure");
  assert.equal(await evaluate(`${probe}.querySelector('[data-lane-status]').textContent`), "Cleanup incomplete");
  assert.match(await evaluate(`${readiness}.querySelector('[data-comparison-status]').textContent`), /Retry Reset experiment or reload the page/);
  assert.equal(await evaluate(`${baseline}.querySelector('[data-operation="start"]').getAttribute("aria-disabled")`), "true");
  assert.equal(await evaluate(`${probe}.querySelector('[data-operation="request"]').getAttribute("aria-disabled")`), "true");
  await evaluate(`Promise.all([${baseStore}.perform("start"),${probeStore}.perform("start"),${probeStore}.perform("request")])`);
  assert.equal(await evaluate(`${baseStore}.lab`), null, "the successful lane cannot restart during a partial reset");
  assert.equal(await evaluate(`${probeStore}.lab === window.__readinessLabs[1]`), true, "a start attempt cannot allocate a duplicate after close fails");
  assert.equal(await evaluate(`${probeStore}.lastAttempt`), null, "a direct request cannot use a draining adapter");
  await evaluate(`${mirrorReset}.click()`);
  await until(`${readiness}.article.resetPhase === null`);
  assert.deepEqual(await evaluate("window.__resetCloses"), [1, 2], "retry closes only the still-owned adapter");
  await evaluate("window.__resetMirror.remove()");
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-pod]').textContent,lane.querySelector('[data-count]').textContent,lane.querySelector('[data-summary-result]').textContent])`), [
    ["Not observed", "Not observed", "Not sent"], ["Not observed", "Not observed", "Not sent"],
  ]);
  assert.deepEqual(await evaluate(`[${baseline},${probe}].map(lane=>[lane.querySelector('[data-summary-ready]').textContent,lane.querySelector('[data-summary-count]').textContent,lane.querySelector('[data-summary-result]').textContent])`), [
    ["Not observed", "Not observed", "Not sent"], ["Not observed", "Not observed", "Not sent"],
  ]);
  assert.deepEqual(await evaluate(`(()=>{const tools=${readiness}.querySelector('[data-reset-tools]');return [tools.dataset.available,tools.getAttribute('aria-hidden'),tools.inert]})()`), ["false", "true", true], "Reset experiment is hidden and inert after returning to the unstarted state");
  assert.equal(await evaluate(`${readiness}.querySelector('[data-reset-reason]').hidden`), true);
  assert.equal(await evaluate(`${readiness}.querySelector('button[data-operation="reset"]').hasAttribute("aria-describedby")`), false);
  assert.deepEqual(await evaluate(`window.__remountedReadinessView && [window.__remountedReadinessView.querySelector('[data-pod]').textContent,window.__remountedReadinessView.querySelector('[data-count]').textContent]`), ["Not observed", "Not observed"]);
  assert.deepEqual(await evaluate("window.__readinessLabs.map(lab=>lab.state().closed)"), [true, true]);
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the readiness article must not overflow horizontally");

  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, engineRequestsBeforeStart + 1);
  await checkPreviewCleanup({ command, evaluate, until, origin });
  const externalRequests = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(externalRequests, []);
  assert.deepEqual(exceptions, []);
  console.log("Article passed: selector/topology, shared workspace Apply/get/delete/repair/reset, readiness recovery, preview teardown, offline fallback, mobile layout, and zero off-site requests.");
}

async function checkPreviewCleanup({ command, evaluate, until, origin }) {
  await evaluate(`(async()=>{
    const {openLab} = await import("/assets/kubernetes-lab/engine.mjs");
    const original = document.querySelector("markata-k8s-readiness").closest("article");
    const preview = window.__preview = {
      original,
      current: original,
      template: original.cloneNode(true),
      handles: new Set(),
      detachedRenders: 0,
      rejections: [],
      view() { return this.current.querySelector("markata-k8s-readiness"); },
      stores() { return [...this.view().stores.values()]; },
      starts() { return [...this.view().querySelectorAll('[data-operation="start"]')]; },
      swap(next = this.template.cloneNode(true)) {
        this.current.replaceWith(next);
        this.current = next;
      },
      deferClose(lab, waitForClose) {
        // Keep the adapter's own deadline and completion tracking around a gated cluster close.
        const close = lab.close.bind(lab);
        const deferred = openLab({
          cleanupTimeout:100,
          clusterFactory:()=>({
            servers:[],registerImage(){},on(){},init(){},apply(){},
            informer:()=>({stop(){}}),
            api:{corev1:{listNamespacedService:()=>({items:[]})}},
            async close() {
              await waitForClose();
              return close();
            },
          }),
        });
        void deferred.ready.catch(()=>{});
        lab.close = deferred.close;
        lab.cleanupCompletion = deferred.cleanupCompletion;
      },
      observe() {
        const view = this.view();
        const render = view.render;
        view.render = () => {
          if (!view.isConnected) this.detachedRenders++;
          for (const {lab} of view.stores.values()) {
            if (lab) this.handles.add(lab);
          }
          render.call(view);
        };
      },
    };
    window.addEventListener("unhandledrejection", event => preview.rejections.push(String(event.reason)));
    preview.observe();
    preview.starts().forEach(button => button.click());
  })()`);
  const preview = "window.__preview";
  await until(`${preview}.stores().every(store=>store.requestAdmission().allowed)`);
  assert.equal(await evaluate(`${preview}.stores().every(store=>!window.__readinessLabs.includes(store.lab))`), true, "Start after a successful reset opens fresh adapters");
  await evaluate(`{
    const preview = ${preview};
    preview.originalStores = preview.stores();
    const [delayed, rejected] = preview.originalStores.map(store => store.lab);
    preview.deferClose(delayed, () => new Promise(resolve => { preview.release = resolve }));
    const close = delayed.close;
    delayed.close = () => close().catch(error => {
      preview.closeError = error.code;
      throw error;
    });
    rejected.close = () => new Promise((resolve, reject) => { preview.reject = reject });
    delayed.request = () => new Promise((resolve, reject) => { preview.rejectRequest = reject });
    void preview.originalStores[0].perform("request");
    preview.swap();
  }`);
  await until(`${preview}.reject && ${preview}.originalStores.every(store=>store.closed)`);
  const startReasons = `${preview}.starts().map(button => document.getElementById(button.getAttribute("aria-describedby"))?.textContent)`;
  await until(`${preview}.closeError === "MARKATA_LAB_TIMEOUT" && ${preview}.release && !${preview}.originalStores[0].cleanup`);
  assert.equal(await evaluate(`${preview}.originalStores[0].lab !== null`), true, "a timed-out close keeps its slot while deferred cleanup runs");
  assert.equal(await evaluate(`${preview}.starts().every(button=>button.getAttribute("aria-disabled") === "true")`), true);
  assert.equal(await evaluate(`${startReasons}.every(reason=>reason?.includes("Waiting for clusters from the previous preview to close"))`), true);

  // Remount the same article node, then replace it again while its old stores drain.
  await evaluate(`${preview}.swap(${preview}.original)`);
  assert.equal(await evaluate(`${preview}.stores().every(store=>!${preview}.originalStores.includes(store))`), true);
  await evaluate(`${preview}.swap(); ${preview}.reject(new Error("preview close failed")); ${preview}.rejectRequest(new Error("disposed during request"))`);
  await until(`${preview}.originalStores[1].cleanupError === "preview close failed"`);
  for (let swap = 0; swap < 3; swap++) {
    await evaluate(`${preview}.swap(); ${preview}.observe(); ${preview}.starts().forEach(button=>button.click())`);
    await evaluate(`Promise.all(${preview}.stores().map(store=>store.perform("start")))`);
    assert.equal(await evaluate(`${preview}.stores().every(store=>store.lab === null)`), true, "waiting and rejected cleanup still occupy their slots");
    assert.equal(await evaluate(`${startReasons}.every(reason=>reason?.includes("Reload the page to start again"))`), true);
    assert.equal(await evaluate(`${preview}.handles.size`), 2);
  }

  await evaluate(`${preview}.release()`);
  await until(`${preview}.originalStores[0].lab === null && ${preview}.starts().every(button=>button.getAttribute("aria-disabled") === "false")`);
  await evaluate(`{
    const preview = ${preview};
    const view = preview.view();
    const render = view.render;
    view.render = () => {
      const [store] = preview.stores();
      if (store.lab && !preview.stalledStore) {
        preview.stalledStore = store;
        const startup = store.lab.ready;
        store.lab.ready = startup.then(() => new Promise(() => {}));
        preview.deferClose(store.lab, () => new Promise(() => { preview.stalledCloseEntered = true; }));
        const close = store.lab.close;
        store.lab.close = () => {
          preview.stalledCloseCalls = (preview.stalledCloseCalls || 0) + 1;
          return close();
        };
      }
      render.call(view);
    };
    preview.starts().forEach(button=>button.click());
  }`);
  await until(`${preview}.stalledStore?.busy && !${preview}.stores()[1].busy`);
  assert.equal(await evaluate(`${preview}.stores()[1].lab`), null, "simultaneous starts compete for the single free slot");
  await evaluate(`${preview}.swap()`);
  await until(`${preview}.stalledCloseCalls === 1 && ${preview}.stalledCloseEntered && !${preview}.stalledStore.cleanup`);
  for (let swap = 0; swap < 3; swap++) {
    await evaluate(`${preview}.swap(); ${preview}.observe(); ${preview}.starts().forEach(button=>button.click())`);
    await evaluate(`Promise.all(${preview}.stores().map(store=>store.perform("start")))`);
    assert.equal(await evaluate(`${preview}.stores().every(store=>store.lab === null)`), true, "a never-settling close cannot free capacity");
    assert.equal(await evaluate(`${preview}.handles.size`), 3);
    assert.equal(await evaluate(`[...${preview}.handles].filter(lab=>!lab.state().closed).length`), 2);
  }
  assert.equal(await evaluate(`${preview}.originalStores[1].lab !== null && ${preview}.stalledStore.lab !== null`), true, "the page retains both unresolved adapters");
  assert.equal(await evaluate(`${preview}.stalledCloseCalls`), 1, "later preview swaps do not restart a pending close");
  assert.equal(await evaluate(`${preview}.originalStores.every(store=>store.views.size === 0) && ${preview}.stalledStore.views.size === 0`), true);
  assert.equal(await evaluate(`${preview}.detachedRenders`), 0, "disposal and late request settlement never render detached subscribers");
  assert.deepEqual(await evaluate(`${preview}.rejections`), []);

  await command("Page.reload");
  await until(`!window.__preview && document.querySelector('markata-k8s-readiness button[data-operation="start"]')?.getAttribute("aria-disabled") === "false"`);
  await evaluate(`document.querySelectorAll('markata-k8s-readiness button[data-operation="start"]').forEach(button=>button.click())`);
  await until(`[...document.querySelector("markata-k8s-readiness").stores.values()].every(store=>store.requestAdmission().allowed)`);
  const probeStore = `document.querySelector("markata-k8s-readiness").stores.get("incident")`;
  await until(`${probeStore}.pods[0]?.ready && ${probeStore}.lab.state().endpointCount === 1`);
  await evaluate(`${probeStore}.perform("request")`);
  assert.equal(await evaluate(`${probeStore}.lastSuccess`), "HTTP 200");
  const closedViews = `(()=>{
    const lane=document.querySelector('markata-k8s-readiness [data-lane="probe"]');
    const mirror=document.querySelector('markata-k8s-view[data-fixture="readiness-probe"][data-cluster="incident"]');
    return [${probeStore}.pods.length,${probeStore}.initialPodUID,
      lane.querySelector("[data-lane-status]").textContent,
      ...[lane,mirror].flatMap(view=>["uid","ready","count"].map(field=>view.querySelector("[data-"+field+"]").textContent)),
      mirror.querySelector("[data-uid]").title,mirror.querySelector("[data-last-success]").textContent];
  })()`;
  const unobserved = ["Not observed", "Not observed", "Not observed"];
  await expireRequest(evaluate, probeStore, {
    async pending() {
      await until("Boolean(window.__releaseRequestCleanup && window.__expireRequestCleanup)");
      assert.equal(await evaluate(`${probeStore}.requestPending && !${probeStore}.operationError`), true, "the request must still be waiting for cleanup");
      assert.deepEqual(await evaluate(closedViews), [0, null, "Working", ...unobserved, ...unobserved, "", "HTTP 200"],
        "the adapter clears workload observations before request teardown completes");
    },
    async incomplete() {
      assert.deepEqual(await evaluate(closedViews), [0, null, "Cleanup incomplete", ...unobserved, ...unobserved, "", "HTTP 200"]);
      assert.match(await evaluate(`${probeStore}.cleanupError`), /Cluster teardown timed out/);
    },
  });
  await until(`${probeStore}.cleanupError === null`);
  assert.deepEqual(await evaluate(closedViews), [0, null, "Closed", ...unobserved, ...unobserved, "", "HTTP 200"]);
  assert.match(await evaluate(`document.querySelector('[data-lane="probe"] [data-summary-result]').textContent`), /Request failed: Simulated request timed out/);
  assert.match(await evaluate(`document.querySelector('markata-k8s-view[data-fixture="readiness-probe"][data-cluster="incident"] [data-result]').textContent`), /Request failed: Simulated request timed out/);
  await evaluate(`document.querySelector('markata-k8s-readiness button[data-operation="reset"]').click()`);
  await until(`document.querySelector("markata-k8s-readiness").article.resetPhase === null`);
  await checkResetAfterFailedStart({ evaluate, until });

  await command("Page.navigate", { url: origin + "/workspace/" });
  await until('document.querySelector("markata-k8s-workspace button[data-op=start]")?.disabled === false');
  const workspace = 'document.querySelector("markata-k8s-workspace")';
  const workspacePeer = 'document.querySelectorAll("markata-k8s-workspace")[1]';
  const workspaceEditor = 'document.querySelectorAll("markata-k8s-workspace")[2]';
  const workspaceTopology = 'document.querySelector("markata-k8s-topology")';
  const workspaceTraffic = 'document.querySelector("markata-k8s-traffic[data-cluster=workspace]")';
  const workspaceStartAction = 'document.querySelector("markata-k8s-action[data-cluster=workspace][data-operation=start]")';
  const workspaceResetAction = 'document.querySelector("markata-k8s-action[data-cluster=workspace][data-operation=reset]")';
  const applyReadyGate = await evaluate(`new Promise(resolve=>{
    const prototype=Object.getPrototypeOf(${workspace});
    let ready=false, settled=false, elapsed=null;
    const observedPods=()=>Array.from({length:2},(_,index)=>({metadata:{name:"web-"+index},status:{phase:"Running",conditions:[{type:"Ready",status:ready?"True":"False"}]}}));
    const deployment={metadata:{name:"web"},spec:{replicas:2},status:{readyReplicas:ready?2:0}};
    const lab={
      state:()=>({selectorApp:"web"}),
      resourceSnapshot:type=>type==="pods"?observedPods():type==="deployments"?[{...deployment,status:{readyReplicas:ready?2:0}}]:type==="services"?[{metadata:{name:"web"},spec:{selector:{app:"web"}}}]:type==="endpointslices"?[{endpoints:Array.from({length:2},()=>({conditions:{ready}}))}]:[],
    };
    const started=performance.now();
    const waiting=prototype.waitForObserved.call({store:{lab}},{replicas:2,selector:"web"},[]).then(()=>{settled=true;elapsed=performance.now()-started});
    setTimeout(()=>{const settledBeforeReady=settled;ready=true;waiting.then(()=>resolve({settledBeforeReady,elapsed}))},250);
  })`);
  assert.equal(applyReadyGate.settledBeforeReady, false, "Apply waits while Running Pods and the Deployment still report zero Ready replicas");
  assert.ok(applyReadyGate.elapsed >= 200, `Apply settles only after Ready Pod and Deployment observations arrive: ${applyReadyGate.elapsed}ms`);
  const setWorkspace = async (replicas, selector) => {
    const yaml = `apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\nspec: {replicas: ${replicas}}\n---\napiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {selector: {app: ${selector}}}`;
    await evaluate(`${workspace}.editor.value=${JSON.stringify(yaml)}; ${workspace}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  };
  const setLaterEditor = async (replicas, selector) => {
    const yaml = `apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\nspec: {replicas: ${replicas}}\n---\napiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {selector: {app: ${selector}}}`;
    await evaluate(`${workspaceEditor}.editor.value=${JSON.stringify(yaml)}; ${workspaceEditor}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  };
  await evaluate(`${workspaceStartAction}.querySelector("button").click()`);
  await until(`${workspace}.store.requestAdmission().allowed && ${workspace}.store.pods.length === 2`);
  const hydratedWorkspaceDiagnostics = `Array.from(document.querySelectorAll("markata-k8s-workspace"))
    .filter(view => view instanceof customElements.get("markata-k8s-workspace"))
    .map(view => view.querySelector("[data-diagnostic]").textContent)`;
  const hydratedWorkspaceText = `Array.from(document.querySelectorAll("markata-k8s-workspace"))
    .filter(view => view instanceof customElements.get("markata-k8s-workspace"))
    .map(view => view.textContent)`;
  const liveDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.equal(liveDiagnostics.length, 3, "all combined and independently placed workspace views are hydrated");
  assert.ok(liveDiagnostics.every(text => text === "Observed state is current."), `each hydrated placement reports a concise shared-state status without repeating map values: ${JSON.stringify(liveDiagnostics)}`);
  assert.ok((await evaluate(hydratedWorkspaceText)).every(text => !/JavaScript is required/i.test(text)), "no upgraded workspace retains JavaScript-required fallback copy");
  await setWorkspace(6, "web");
  assert.match(await evaluate(`${workspace}.querySelector('[data-diagnostic]').textContent`), /Unsupported Deployment replicas/);
  assert.equal(await evaluate(`${workspace}.querySelector('[data-op="apply"]').disabled`), true, "unsupported YAML cannot be applied");
  await setWorkspace(3, "missing");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-op="apply"]').disabled`), true, "Apply admits one field per operation");
  assert.match(await evaluate(`${workspace}.querySelector('[data-diagnostic]').textContent`), /one admitted field at a time/);
  assert.equal(await evaluate(`${workspacePeer}.store === ${workspace}.store`), true, "placements share one article-scoped store");
  assert.equal(await evaluate(`${workspaceEditor}.store === ${workspace}.store`), true, "second editor placement shares the same article store");
  assert.deepEqual(await evaluate(`(()=>{const display=element=>getComputedStyle(element).display;return[${workspace}.dataset.view,display(${workspace}.querySelector(".k8s-workspace__map")),display(${workspace}.querySelector(".k8s-workspace__editor")),display(${workspace}.querySelector(".k8s-workspace__tools")),${workspacePeer}.dataset.view,display(${workspacePeer}.querySelector(".k8s-workspace__map")),display(${workspacePeer}.querySelector(".k8s-workspace__editor")),display(${workspacePeer}.querySelector(".k8s-workspace__tools")),${workspaceEditor}.dataset.view,display(${workspaceEditor}.querySelector(".k8s-workspace__map")),display(${workspaceEditor}.querySelector(".k8s-workspace__editor")),display(${workspaceEditor}.querySelector(".k8s-workspace__tools"))]})()`), ["editor", "none", "block", "none", "commands", "none", "none", "block", "editor", "none", "block", "none"], "computed visibility keeps editor and command panels while hiding maps and unrelated panels in every split view");
  assert.deepEqual(await evaluate(`(()=>{const result={};for(const operation of ["start","reset"]){const article=document.createElement("article"),view=${workspace}.cloneNode(true);view.dataset.cluster="lifecycle-"+operation;view.dataset.view="combined";view.querySelector(".k8s-workspace__lifecycle").hidden=false;for(const control of view.querySelectorAll(".k8s-workspace__lifecycle [data-op]"))control.hidden=false;const action=document.createElement("markata-k8s-action");action.dataset.cluster=view.dataset.cluster;action.dataset.fixture="selector-match";action.dataset.operation=operation;action.innerHTML='<span data-control data-operation="'+operation+'">'+operation+'</span><span data-reason>Static reason</span><output></output>';article.append(action,view);document.body.append(article);result[operation]={start:view.querySelector('.k8s-workspace__lifecycle [data-op="start"]').hidden,reset:view.querySelector('.k8s-workspace__lifecycle [data-op="reset"]').hidden};article.remove()}return result})()`), { start: { start: true, reset: false }, reset: { start: false, reset: true } }, "a standalone lifecycle action hides only its duplicate control");
  assert.equal(await evaluate(`${workspaceTopology}.store === ${workspace}.store && ${workspaceTraffic}.store === ${workspace}.store`), true, "topology and traffic transcript use the same article store");
  await setWorkspace(3, "web");
  await evaluate(`(()=>{
    const lab=${workspace}.store.lab,store=${workspace}.store;
    window.__transitionEvidence=null;
    window.__transitionRequest=new Promise(resolve=>{
      const timeout=setTimeout(()=>resolve({timeout:true,evidence:window.__transitionEvidence}),5000);
      const unsubscribe=lab.subscribeResourceChanges(change=>{
        if(change.kind!=="pods"||change.type!=="add"||!store.busy||store.activeOperation!=="apply")return;
        const pods=lab.resourceSnapshot("pods");
        if(pods.length!==3||pods.every(pod=>pod.status?.conditions?.some(condition=>condition.type==="Ready"&&condition.status==="True")))return;
        window.__transitionEvidence={busy:store.busy,operation:store.activeOperation,podCount:pods.length,readyPods:pods.filter(pod=>pod.status?.conditions?.some(condition=>condition.type==="Ready"&&condition.status==="True")).length,endpoints:lab.state().endpointCount};
        unsubscribe();
        const request=${workspaceTraffic}.querySelector('button[data-traffic="one"]');
        if(request.getAttribute("aria-disabled")==="true") { clearTimeout(timeout); resolve({evidence:window.__transitionEvidence,rejected:request.title||request.getAttribute("aria-describedby")}); return; }
        request.click();
        const timer=setInterval(()=>{if(!store.requestPending&&store.lastAttempt){clearInterval(timer);clearTimeout(timeout);resolve({evidence:window.__transitionEvidence,result:store.lastAttempt.result})}},20);
      });
    });
  })()`);
  await evaluate(`${workspace}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.replicas === 3 && !${workspace}.store.busy`);
  const transitionRequest = await evaluate("window.__transitionRequest");
  assert.equal(transitionRequest.timeout, undefined, "the intermediate request observer fired during real reconciliation");
  assert.equal(transitionRequest.rejected, undefined, "the traffic control admitted the intermediate request from the shared store");
  assert.equal(transitionRequest.evidence.busy, true, "the actual request starts while Apply is reconciling");
  assert.equal(transitionRequest.evidence.operation, "apply");
  assert.ok(transitionRequest.evidence.readyPods < 3 || transitionRequest.evidence.endpoints !== 3, "the request was dispatched from a real intermediate Pod or EndpointSlice observation");
  assert.match(transitionRequest.result, /HTTP 200|ECONNREFUSED/);
  const reconciledDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.ok(reconciledDiagnostics.every(text => !/JavaScript is required/i.test(text)), "live workspace diagnostics remain hydrated after Apply");
  assert.ok(reconciledDiagnostics.every(text => text === "Observed state is current."), "both placements report concise completion without repeating map values");
  assert.ok((await evaluate(hydratedWorkspaceText)).every(text => !/JavaScript is required/i.test(text)), "hydrated workspace copy remains free of the static fallback diagnostic after reconciliation");
  assert.equal(await evaluate(`${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name').length`), 3, "separately placed topology observes the scaled Pods");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-config-state]').textContent`), "Applied · 3 replicas, selector app web.", "matching config values appear once with explicit draft/applied status");
  assert.deepEqual(await evaluate(`[[...${workspace}.querySelectorAll('.k8s-workspace__steps li')].map(step=>step.textContent.trim()),[...${workspacePeer}.querySelectorAll('.k8s-workspace__steps li')].map(step=>step.textContent.trim())]`), [["Edit", "Apply"], ["kubectl"]], "split editor and command placements show only their own workflow stages");
  assert.equal(await evaluate(`${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name').length`), 3, "dedicated topology renders actual observed Pods");
  assert.match(await evaluate(`${workspaceTopology}.querySelector('[data-count]').textContent`), /3 ready endpoints reported/, "topology reports the observed EndpointSlice count without exposing endpoint members");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-original]').closest('details').open`), false, "original fixture YAML is collapsed by default");
  await evaluate(`${workspacePeer}.querySelector('[data-command-run]').closest("details").open=true; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  const listed = await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`);
  assert.equal(listed.split("\n").length, 5, `the command prompt, header, and three observed Pods appear in the transcript: ${JSON.stringify(listed)}`);
  assert.match(listed, /^\$ kubectl get pods\nNAME/, "the visible transcript identifies the simulated command that produced it");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-command-output]').hidden`), false, "kubectl output is visible at its independently placed command view after a command runs");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-command-label]').hidden`), false);
  const commandResources = ["deployments", "replicasets", "services", "endpointslices"];
  for (const resourceKind of commandResources) {
    await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value=${JSON.stringify(`kubectl get ${resourceKind}`)}; ${workspacePeer}.querySelector('[data-command-run]').click()`);
    const transcript = await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`);
    const snapshot = await evaluate(`${workspace}.store.lab.resourceSnapshot(${JSON.stringify(resourceKind)})`);
    assert.match(transcript, new RegExp(`^\\$ kubectl get ${resourceKind}\\n`), `${resourceKind} transcript identifies its simulated command`);
    for (const resource of snapshot) assert.ok(transcript.includes(resource.metadata.name), `${resourceKind} output contains observed resource ${resource.metadata.name}`);
  }
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value="kubectl get pods -o json"; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  const podJSON = JSON.parse(await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`));
  const podSnapshot = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods")`);
  assert.equal(podJSON.kind, "PodList", "JSON formatting labels its list wrapper explicitly");
  assert.deepEqual(podJSON.items.map(pod => pod.metadata.uid), podSnapshot.map(pod => pod.metadata.uid), "JSON output contains the same observed Pod UIDs as the shared cluster snapshot");
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value="kubectl get pods -o yaml"; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  const podYAML = await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`);
  assert.match(podYAML, /^# Formatting envelope only; items are observed snapshots\.\n"apiVersion": "v1"\n"kind": "PodList"\n"items":\n  - "apiVersion":/);
  assert.ok(podSnapshot.every(pod => podYAML.includes(pod.metadata.uid)), "YAML output serializes the observed Pods");
  const podName = podSnapshot[0].metadata.name;
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value=${JSON.stringify(`kubectl describe pod ${podName}`)}; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  const described = await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`);
  assert.match(described, new RegExp(`^\\$ kubectl describe pod ${podName}\\nName: ${podName}`));
  assert.ok(described.includes(podSnapshot[0].metadata.uid), "describe reports the selected observed Pod UID");
  assert.doesNotMatch(described, /Events:|Age:/, "describe does not invent event history or resource age");
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value="kubectl get pods -A"; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`), /Unsupported simulated kubectl command/);
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value="kubectl get pods -o wide"; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`), /Unsupported simulated kubectl command/);
  await evaluate(`${workspacePeer}.querySelector('[data-command-input]').value="kubectl get pods"; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  await evaluate(`${workspacePeer}.querySelector('[data-command-run]').closest("details").open=true; ${workspacePeer}.querySelector('[data-command-run]').click()`);
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-command-output]').textContent`), listed, "get pods serializes the same observed resources at each placement");
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-resource-inspector]').textContent`), /\"kind\": \"Deployment\"/);
  await evaluate(`${workspaceTraffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result === "HTTP 200"`);
  assert.equal(await evaluate(`${workspaceTraffic}.querySelector('[data-traffic-status]').textContent`), "HTTP 200", "the separate traffic view reports its shared observed request result without repeating the label");
  await setWorkspace(4, "web");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-op="apply"]').disabled`), false, "the enabled Apply action is visually available for a changed draft");
  assert.match(await evaluate(`${workspace}.querySelector('[data-config-state]').textContent`), /Draft:/);
  const workspaceScreenshotDir = new URL("./article/screenshots/", import.meta.url);
  await mkdir(workspaceScreenshotDir, { recursive: true });
  for (const [width, height, mode, label] of [
    [1000, 900, "light", "desktop-light"], [1000, 900, "dark", "desktop-dark"],
    [390, 844, "light", "mobile-light"], [390, 844, "dark", "mobile-dark"],
  ]) {
    await command("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: width < 600 });
    await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: mode }, { name: "prefers-reduced-motion", value: mode === "dark" ? "reduce" : "no-preference" }] });
    await evaluate(`(()=>{const root=document.documentElement;const token=${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")};const palette=getComputedStyle(root).getPropertyValue(token).replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});else{root.dataset.theme=${JSON.stringify(mode)};root.classList.toggle("dark",${JSON.stringify(mode)}==="dark");root.dataset.palette=palette}})()`);
    await until(`document.documentElement.dataset.theme === ${JSON.stringify(mode)}`);
    await evaluate(`window.scrollTo({top:0,behavior:"instant"});new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
    const topOfPage = await evaluate(`({x:0,y:0,width:document.documentElement.clientWidth,height:document.documentElement.scrollHeight})`);
    const fullArticle = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...topOfPage, scale: 1 } });
    await writeFile(new URL(`workspace-article-${label}.png`, workspaceScreenshotDir), Buffer.from(fullArticle.data, "base64"));
    await evaluate(`${workspace}.scrollIntoView({behavior:"instant",block:"start"});new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
    assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), `workspace must not overflow at ${width}px`);
    const terminalLayout = await evaluate(`(()=>{const terminal=${workspacePeer}.querySelector('[data-command-output]'),style=getComputedStyle(terminal);return{whiteSpace:style.whiteSpace,overflowX:style.overflowX,scrollWidth:terminal.scrollWidth,clientWidth:terminal.clientWidth}})()`);
    assert.equal(terminalLayout.whiteSpace, "pre", `terminal rows stay aligned without wrapping at ${width}px`);
    assert.equal(terminalLayout.overflowX, "auto", `long terminal rows can be read by horizontal scrolling at ${width}px`);
    assert.ok(terminalLayout.scrollWidth >= terminalLayout.clientWidth, `terminal output remains inside its responsive scroll viewport at ${width}px`);
    const hintHidden = await evaluate(`${workspacePeer}.querySelector('[data-terminal-hint]').hidden`);
    assert.equal(hintHidden, terminalLayout.scrollWidth <= terminalLayout.clientWidth + 1, `horizontal-scroll guidance appears only when output overflows at ${width}px`);
    const background = await evaluate("getComputedStyle(document.body).backgroundColor");
    const channel = background.match(/[\d.]+/g).slice(0, 3).map(value => Number(value) / 255).map(value => value <= .04045 ? value / 12.92 : ((value + .055) / 1.055) ** 2.4);
    const luminance = .2126 * channel[0] + .7152 * channel[1] + .0722 * channel[2];
    assert.ok(mode === "light" ? luminance > .7 : luminance < .2, `${mode} workspace capture background luminance was ${luminance}`);
    const clip = await evaluate(`(()=>{const rect=${workspace}.getBoundingClientRect();return{x:0,y:window.scrollY+rect.top,width:document.documentElement.clientWidth,height:Math.ceil(rect.height)}})()`);
    const screenshot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...clip, scale: 1 } });
    await writeFile(new URL(`workspace-scale-${label}.png`, workspaceScreenshotDir), Buffer.from(screenshot.data, "base64"));
  }
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await evaluate(`(()=>{const root=document.documentElement;const palette=getComputedStyle(root).getPropertyValue("--palette-light").replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode("light");else{root.dataset.theme="light";root.classList.remove("dark");root.dataset.palette=palette}})()`);
  await until('document.documentElement.dataset.theme === "light"');
  assert.deepEqual(await evaluate("({width:innerWidth,height:innerHeight,deviceScaleFactor:devicePixelRatio})"), { width: 390, height: 844, deviceScaleFactor: 1 }, "focused mobile captures use a native 390×844 viewport at 1× scale");
  await evaluate(`(()=>{const topology=${workspaceTopology}.querySelector(".k8s-topology"),first=topology.getBoundingClientRect();window.scrollTo({top:window.scrollY+first.top,behavior:"instant"});return new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})()`);
  const mapEvidence = await evaluate(`(()=>{const topology=${workspaceTopology}.querySelector(".k8s-topology"),service=topology.querySelector(".k8s-topology__service"),nodes=topology.querySelector("[data-nodes]"),rect=element=>{const box=element.getBoundingClientRect();return{top:box.top,bottom:box.bottom,left:box.left,right:box.right,width:box.width}},podNames=[...topology.querySelectorAll(".k8s-topology__pod-name")].map(element=>element.textContent.trim());return{topology:rect(topology),service:rect(service),nodes:rect(nodes),podNames,endpoints:topology.querySelector("[data-count]").textContent,request:${workspaceTraffic}.querySelector("[data-traffic-status]").textContent}})()`);
  assert.ok(mapEvidence.topology.top >= -1 && mapEvidence.topology.left >= 0 && mapEvidence.topology.right <= 390, `the dedicated topology view stays within the mobile viewport width and scrolls vertically: ${JSON.stringify(mapEvidence.topology)}`);
  assert.ok(mapEvidence.service.top >= 0 && mapEvidence.service.bottom <= 844, `Service observation remains visible in the dedicated topology view: ${JSON.stringify(mapEvidence.service)}`);
  assert.ok(mapEvidence.nodes.top >= 0, `observed Pod placement follows the visible Service evidence in the dedicated topology: ${JSON.stringify(mapEvidence.nodes)}`);
  assert.equal(mapEvidence.podNames.length, 3, "the topology renders the three observed Pod identities");
  assert.match(mapEvidence.endpoints, /3 ready endpoints reported/);
  assert.equal(mapEvidence.request, "HTTP 200", "request evidence remains in its separate traffic placement");
  const mapCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const mapPNG = Buffer.from(mapCapture.data, "base64");
  assert.deepEqual([mapPNG.readUInt32BE(16), mapPNG.readUInt32BE(20)], [390, 844], "the live-map screenshot is exactly 390×844 pixels");
  await writeFile(new URL("workspace-mobile-map-390x844.png", workspaceScreenshotDir), mapPNG);
  await evaluate(`(()=>{const last=${workspaceTopology}.querySelector('.k8s-topology__pod-name:last-of-type');last.scrollIntoView({block:"center",behavior:"instant"});return new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})()`);
  const lowerTopologyBounds = await evaluate(`(()=>{const rows=[...${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name')].map(item=>{const rect=item.getBoundingClientRect();return{top:rect.top,bottom:rect.bottom}});return rows})()`);
  assert.ok(lowerTopologyBounds.every(row=>row.top >= 0 && row.bottom <= 844), `the remaining observed Pods are reachable in the lower mobile topology view: ${JSON.stringify(lowerTopologyBounds)}`);
  const lowerMapCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  await writeFile(new URL("workspace-mobile-map-lower-390x844.png", workspaceScreenshotDir), Buffer.from(lowerMapCapture.data, "base64"));
  await evaluate(`(()=>{const heading=${workspace}.querySelector(".k8s-workspace__editor > summary").getBoundingClientRect(),field=${workspace}.querySelector("[data-editor]").closest("label").getBoundingClientRect();window.scrollTo({top:window.scrollY+heading.top-8,behavior:"instant"});return new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})()`);
  const editorView = await evaluate(`(()=>{const heading=${workspace}.querySelector(".k8s-workspace__editor > summary").getBoundingClientRect(),field=${workspace}.querySelector("[data-editor]").closest("label").getBoundingClientRect(),deleteButton=${workspace}.querySelector('.k8s-workspace__editor-actions button[data-op="delete"]');return{headingTop:heading.top,headingBottom:heading.bottom,fieldTop:field.top,fieldBottom:field.bottom,mapDisplay:getComputedStyle(${workspace}.querySelector(".k8s-workspace__map")).display,deleteHidden:deleteButton.hidden,deleteDisabled:deleteButton.disabled}})()`);
  assert.ok(editorView.headingTop >= -1 && editorView.headingBottom <= 844, `the editor heading remains visible in its independent mobile placement: ${JSON.stringify(editorView)}`);
  assert.ok(editorView.fieldTop >= 0 && editorView.fieldBottom <= 844, `the entire YAML field label and editor are visible at native mobile resolution: ${JSON.stringify(editorView)}`);
  assert.equal(editorView.mapDisplay, "none", "the editor mobile view does not render its hidden resource map");
  assert.equal(editorView.deleteHidden, false, "the editor placement exposes the observed Pod delete action");
  assert.equal(editorView.deleteDisabled, false, "the observed Pod delete action is available after convergence");
  const editorCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const editorPNG = Buffer.from(editorCapture.data, "base64");
  assert.deepEqual([editorPNG.readUInt32BE(16), editorPNG.readUInt32BE(20)], [390, 844], "the editor screenshot is exactly 390×844 pixels");
  await writeFile(new URL("workspace-mobile-editor-390x844.png", workspaceScreenshotDir), editorPNG);
  await evaluate(`(()=>{const output=${workspacePeer}.querySelector("[data-command-output]"),rect=output.getBoundingClientRect();window.scrollTo({top:window.scrollY+rect.top-8,behavior:"instant"});return new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})()`);
  const commandView = await evaluate(`(()=>{const output=${workspacePeer}.querySelector("[data-command-output]"),rect=output.getBoundingClientRect(),hint=${workspacePeer}.querySelector("[data-terminal-hint]").getBoundingClientRect();return{top:rect.top,bottom:rect.bottom,hidden:output.hidden,tabIndex:output.tabIndex,hintTop:hint.top,hintBottom:hint.bottom,hintHidden:${workspacePeer}.querySelector("[data-terminal-hint]").hidden,text:output.textContent}})()`);
  assert.equal(commandView.hidden, false, "the independently placed command view contains visible simulated kubectl output");
  assert.equal(commandView.tabIndex, 0, "the horizontally scrollable terminal output is keyboard focusable");
  assert.equal(commandView.hintHidden, false, "the overflowing mobile transcript explains horizontal scrolling");
  assert.match(commandView.text, /^\$ kubectl get pods\nNAME/);
  assert.ok(commandView.top >= 0 && commandView.bottom <= 844, `simulated kubectl output fits in its native mobile viewport: ${JSON.stringify(commandView)}`);
  assert.ok(commandView.hintTop >= 0 && commandView.hintBottom <= 844, `the command scrolling hint remains visible: ${JSON.stringify(commandView)}`);
  const commandCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const commandPNG = Buffer.from(commandCapture.data, "base64");
  assert.deepEqual([commandPNG.readUInt32BE(16), commandPNG.readUInt32BE(20)], [390, 844], "the command screenshot is exactly 390×844 pixels");
  await writeFile(new URL("workspace-mobile-command-390x844.png", workspaceScreenshotDir), commandPNG);
  const terminalScroll = await evaluate(`(()=>{const terminal=${workspacePeer}.querySelector("[data-command-output]");terminal.scrollLeft=terminal.scrollWidth;return{left:terminal.scrollLeft,max:terminal.scrollWidth-terminal.clientWidth,uidColumn:terminal.textContent.includes("UID")}})()`);
  assert.ok(terminalScroll.left > 0 && terminalScroll.max > 0 && terminalScroll.uidColumn, `the real Pod Node and UID columns remain reachable by horizontal scrolling: ${JSON.stringify(terminalScroll)}`);
  await evaluate(`${workspacePeer}.querySelector("[data-command-output]").scrollLeft=0`);
  await command("Emulation.clearDeviceMetricsOverride");
  await setWorkspace(3, "web");
  const beforeDelete = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`);
  await evaluate(`(()=>{const button=${workspace}.querySelector('.k8s-workspace__editor-actions button[data-op="delete"]');button.focus();button.click()})()`);
  assert.equal(await evaluate(`document.activeElement === ${workspace}.querySelector("[data-diagnostic]")`), true, "deleting a focused Pod hands keyboard focus to the shared live status before replacing the Pod card");
  await until(`${workspace}.store.lab.resourceSnapshot("pods").length === 3 && ${workspace}.store.lab.resourceSnapshot("pods").some(p=>!${JSON.stringify(beforeDelete)}.includes(p.metadata.uid)) && !${workspace}.store.busy`);
  assert.equal(await evaluate(`document.activeElement === ${workspace}.querySelector("[data-diagnostic]")`), true, "the live status keeps focus after the replacement Pod is observed");
  assert.equal(await evaluate(`${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name').length`), 3, "topology continues to render the shared Pod set after deletion");
  await setLaterEditor(3, "missing");
  await evaluate(`${workspaceEditor}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "missing" && !${workspace}.store.busy`);
  assert.equal(await evaluate(`${workspace}.store.workspaceApplied.selector`), "missing", "selector applied from the later editor is shared with the first editor's store");
  assert.equal(await evaluate(`${workspace}.store.lab.resourceSnapshot("endpointslices").flatMap(s=>s.endpoints||[]).filter(e=>e.conditions?.ready!==false).length`), 0);
  await evaluate(`${workspaceTraffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result.includes("ECONNREFUSED")`);
  assert.match(await evaluate(`${workspaceTraffic}.querySelector("[data-traffic-status]").textContent`), /ECONNREFUSED/);
  await setLaterEditor(3, "web");
  await evaluate(`${workspaceEditor}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "web" && !${workspace}.store.busy`);
  await evaluate(`${workspaceTraffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result === "HTTP 200"`);
  await evaluate(`${workspaceResetAction}.querySelector("button").click()`);
  await until(`!${workspace}.store.lab && !${workspace}.store.busy`);
  assert.equal(await evaluate(`${workspace}.store.resourceSnapshots.pods`), undefined, "reset clears current resource observations");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-config-state]').textContent`), "Applied · 2 replicas, selector app web.", "reset updates the shared last-applied fixture at every placement");
  assert.equal(await evaluate(`${workspaceTraffic}.store.requestHistory.length`), 0, "standalone reset action clears shared traffic history");
  assert.equal(await evaluate(`${workspaceEditor}.querySelector('[data-config-state]').textContent`), "Applied · 2 replicas, selector app web.", "standalone reset restores the later editor placement baseline");
  assert.deepEqual(await evaluate(`(${workspaceEditor}.store.workspaceDraft) && [${workspaceEditor}.store.workspaceDraft.replicas,${workspaceEditor}.store.workspaceDraft.selector,${workspaceEditor}.store.workspaceApplied.replicas,${workspaceEditor}.store.workspaceApplied.selector]`), [2, "web", 2, "web"], "standalone reset restores equal draft and applied values");
  const resetDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.ok(resetDiagnostics.every(text => /Cluster stopped/.test(text)), "both placements report that the shared cluster has reset");
  assert.ok(resetDiagnostics.every(text => !/JavaScript is required/i.test(text)), "no upgraded workspace reverts to the static JavaScript fallback diagnostic after reset");
  assert.ok((await evaluate(hydratedWorkspaceText)).every(text => !/JavaScript is required/i.test(text)), "no hydrated placement restores static JavaScript-required copy after reset");
}

async function expireRequest(evaluate, storeExpression, cleanupChecks) {
  await evaluate(`(()=>{
    const store=${storeExpression};
    const schedule=window.setTimeout;
    const allSettled=Promise.allSettled;
    if (${Boolean(cleanupChecks)}) {
      Promise.allSettled=function(tasks) {
        Promise.allSettled=allSettled;
        const gate=new Promise(resolve=>{window.__releaseRequestCleanup=resolve});
        return Promise.all([allSettled.call(this,tasks),gate]).then(([results])=>results);
      };
    }
    window.setTimeout=(callback,delay,...args)=>{
      // Expire the adapter's real request deadline without waiting 15 seconds.
      if(delay>=14900 && delay<=15000){
        callback(...args);
        return 0;
      }
      const timer=schedule(callback,delay,...args);
      if (${Boolean(cleanupChecks)} && delay===5000 && !window.__expireRequestCleanup) {
        window.__expireRequestCleanup=()=>{
          clearTimeout(timer);
          callback(...args);
        };
      }
      return timer;
    };
    window.__expiringRequest=(async()=>{
      try {
        await store.perform("request");
        return {closed:store.lab.state().closed, result:store.lastAttempt?.result};
      } finally {
        window.setTimeout=schedule;
        Promise.allSettled=allSettled;
      }
    })().catch(error=>({error:String(error)}));
  })()`);
  if (cleanupChecks) {
    try {
      await cleanupChecks.pending();
      await evaluate("window.__expireRequestCleanup()");
      await evaluate("window.__expiringRequest");
      await cleanupChecks.incomplete();
    }
    finally { await evaluate("window.__releaseRequestCleanup?.()"); }
  }
  const outcome = await evaluate("window.__expiringRequest");
  assert.deepEqual(outcome, { closed: true, result: "Request failed: Simulated request timed out after 15000 ms" });
}

async function checkResetAfterFailedStart({ evaluate, until }) {
  const readiness = `document.querySelector("markata-k8s-readiness")`;
  const baseline = `${readiness}.querySelector('[data-lane="baseline"]')`;
  const baseStore = `${readiness}.stores.get("healthy")`;
  const probeStore = `${readiness}.stores.get("incident")`;
  await evaluate(`{
    const view=${readiness};
    const store=${baseStore};
    const render=view.render;
    view.render=()=>{
      if (store.lab) {
        store.lab.waitForConvergence=async()=>{throw new Error("simulated startup failure")};
        view.render=render;
      }
      render.call(view);
    };
    ${baseline}.querySelector('[data-operation="start"]').click();
  }`);
  await until(`${baseStore}.operationError?.operation === "start" && !${baseStore}.busy && !${baseStore}.lab`);
  assert.equal(await evaluate(`${baseline}.querySelector("[data-lane-status]").textContent`), "Error");
  await evaluate(`${readiness}.querySelector('[data-lane="probe"] [data-operation="start"]').click()`);
  await until(`${probeStore}.requestAdmission().allowed`);
  await evaluate(`${readiness}.querySelector('[data-operation="reset"]').click()`);
  await until(`${readiness}.article.resetPhase === null && !${probeStore}.lab`);
  assert.equal(await evaluate(`${baseStore}.operationError`), null, "reset clears a failed start even after its adapter is gone");
  assert.equal(await evaluate(`${baseline}.querySelector("[data-lane-status]").textContent`), "Not started");
}
