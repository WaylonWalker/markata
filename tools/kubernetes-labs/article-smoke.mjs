import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";

// Run against the site produced by 'markata-go build', including its actual theme.
export async function checkArticle({ command, evaluate, until, requests, exceptions, origin }) {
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
    const selfHealing = await parse("/self-healing/", "text/html");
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
      selfHealingArticle: selfHealing.querySelector(".post-content").textContent,
      selfHealingControls: selfHealing.querySelectorAll("markata-k8s-workspace button, markata-k8s-topology button").length,
      selfHealingFallback: selfHealing.querySelector("markata-k8s-workspace")?.textContent,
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
  assert.match(fallback.selfHealingArticle, /replacement.*different UID/s);
  assert.match(fallback.selfHealingArticle, /reload.*both article clusters/is);
  assert.equal(fallback.selfHealingControls, 0, "static self-healing output must not contain interactive controls");
  assert.match(fallback.selfHealingFallback, /JavaScript is required/);
  assert.match(fallback.selfHealingFallback, /Start cluster/);
  await command("Page.navigate", { url: origin + "/self-healing/" });
  await until("location.pathname === '/self-healing/' && document.readyState === 'complete'");
  const healing = `document.querySelector('markata-k8s-workspace[data-cluster="healing"]')`;
  const reference = `document.querySelector('markata-k8s-topology[data-cluster="reference"]')`;
  const referenceTerminal = `document.querySelector('markata-k8s-workspace[data-cluster="reference"][data-part="terminal"]')`;
  await evaluate(`${healing}.querySelector('[data-op="start"]').click()`);
  await until(`${healing}.store.lab?.state()?.ready`);
  await evaluate(`${reference}.querySelector('button[data-operation="start"]').click()`);
  await until(`${reference}.store.lab?.state()?.ready`);
  const initialHealingUIDs = await evaluate(`${healing}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`);
  const initialReferenceUIDs = await evaluate(`${reference}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`);
  const refPodName = await evaluate(`${reference}.store.lab.resourceSnapshot("pods")[0].metadata.name`);
  await evaluate(`${referenceTerminal}.querySelector('[data-command-input]').value = "kubectl get pods"; ${referenceTerminal}.querySelector('button[data-command-run]').click()`);
  assert.ok(await evaluate(`${referenceTerminal}.querySelector('[data-command-output]').textContent.includes(${JSON.stringify(refPodName)})`));
  await evaluate(`${referenceTerminal}.querySelector('[data-command-input]').value = ${JSON.stringify(`kubectl describe pod ${refPodName}`)}; ${referenceTerminal}.querySelector('button[data-command-run]').click()`);
  assert.ok(await evaluate(`${referenceTerminal}.querySelector('[data-command-output]').textContent.includes(${JSON.stringify(initialReferenceUIDs[0])})`), "reference UID is visible in simulated describe output");
  const victimUID = initialHealingUIDs[0];
  assert.ok(await evaluate(`${healing}.querySelector('[data-resource-inspector]').textContent.includes(${JSON.stringify(victimUID)})`),
    "the selected Pod UID is visible in the observed inspector before deletion");
  await evaluate(`${healing}.querySelector('[data-observed-pods] button[data-op="delete"]').click()`);
  await until(`!${healing}.store.busy && !${healing}.store.lab.resourceSnapshot("pods").some(p=>p.metadata.uid===${JSON.stringify(victimUID)}) && ${healing}.store.lab.resourceSnapshot("pods").some(p=>!${JSON.stringify(initialHealingUIDs)}.includes(p.metadata.uid))`);
  const replacementUID = await evaluate(`${healing}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid).find(uid=>!${JSON.stringify(initialHealingUIDs)}.includes(uid))`);
  const observedHealingUIDs = await evaluate(`${healing}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`);
  assert.ok(!observedHealingUIDs.includes(victimUID), "the deleted Pod UID is absent from the observed snapshot");
  assert.ok(observedHealingUIDs.includes(replacementUID), "the replacement UID is present in the observed snapshot");
  const healingInspector = `${healing}.querySelector('[data-resource-inspector]').textContent`;
  assert.ok(await evaluate(`${healingInspector}.includes(${JSON.stringify(replacementUID)})`), "replacement UID is visible in the workspace inspector");
  assert.ok(!(await evaluate(`${healingInspector}.includes(${JSON.stringify(victimUID)})`)), "the deleted UID is absent from the current inspector");
  assert.ok(await evaluate(`${referenceTerminal}.querySelector('[data-command-output]').textContent.includes(${JSON.stringify(initialReferenceUIDs[0])})`), "reference terminal retains its original UID");
  assert.deepEqual(await evaluate(`${reference}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`), initialReferenceUIDs,
    "deleting the experiment Pod leaves the reference UID unchanged");
  await evaluate(`${healing}.querySelector('[data-op="reset"]').click()`);
  await until(`!${healing}.store.lab`);
  await command("Page.reload", {});
  await until("location.pathname === '/self-healing/' && document.readyState === 'complete'");
  assert.equal(await evaluate(`document.querySelector('markata-k8s-workspace[data-cluster="healing"]').store.lab`), null,
    "reload returns the experiment cluster to the static stopped baseline");
  requests.length = 0;
  const workspaceFallback = await evaluate(`(async()=>{
    const response=await fetch("/workspace/");
    const page=new DOMParser().parseFromString(await response.text(),"text/html");
    const workspaces=Array.from(page.querySelectorAll("markata-k8s-workspace"));
    return {parts:workspaces.map(workspace=>workspace.dataset.part),controls:workspaces.reduce((sum,workspace)=>sum+workspace.querySelectorAll("button").length,0),diagnostics:workspaces.map(workspace=>(workspace.dataset.part==="map"?workspace.querySelector("[data-map-diagnostic]"):workspace.querySelector("[data-diagnostic]"))?.textContent),topology:page.querySelectorAll("markata-k8s-topology").length,actions:page.querySelectorAll('markata-k8s-action[data-operation="request"]').length,prose:workspaces.map(workspace=>workspace.textContent).join(" ")};
  })()`);
  assert.deepEqual(workspaceFallback.parts, ["map", "editor", "terminal"], "static workspace article retains independently placed editor and terminal fences");
  assert.equal(workspaceFallback.topology, 1);
  assert.equal(workspaceFallback.actions, 1);
  assert.equal(workspaceFallback.controls, 0, "workspace static fallback must not show inactive controls");
  assert.deepEqual(workspaceFallback.diagnostics, [
    "JavaScript is required. This static article does not start a cluster.",
    "JavaScript is required. This static article does not start a cluster.",
    "JavaScript is required. This static article does not run simulated commands.",
  ], "a page fetched without executing scripts retains its explicit no-JavaScript diagnostic");
  assert.match(workspaceFallback.prose, /JavaScript is required/);
  const trafficFallback = await evaluate(`(async()=>{
    const response=await fetch("/traffic/");
    const page=new DOMParser().parseFromString(await response.text(),"text/html");
    const components=Array.from(page.querySelectorAll("markata-k8s-traffic"));
    return {
      count:components.length,
      buttons:components.reduce((sum,component)=>sum+component.querySelectorAll("button").length,0),
      examples:components.map(component=>component.querySelector("[data-traffic-fallback]")?.textContent),
      hasLiveHistory:components.every(component=>component.querySelector("[data-traffic-history]").hidden),
      loadsEngineDirectly:Boolean(page.querySelector('script[src*="engine.mjs"]')),
      prose:page.querySelector(".post-content").textContent,
    };
  })()`);
  assert.equal(trafficFallback.count, 2);
  assert.equal(trafficFallback.buttons, 0, "static traffic HTML must not expose inactive controls");
  assert.ok(trafficFallback.examples.every(text => /Recorded examples · not live/.test(text) && /Answering Pod unknown/.test(text)));
  assert.equal(trafficFallback.hasLiveHistory, true);
  assert.equal(trafficFallback.loadsEngineDirectly, false, "the traffic fallback must not load the engine directly");
  assert.match(trafficFallback.prose, /six requests in\s+sequence/);
  assert.match(trafficFallback.prose, /admission gate|not live/i);
  await command("Page.navigate", { url: origin + "/selector/" });
  await until("document.querySelector('markata-k8s-view button')?.disabled === false");
  const views = 'document.querySelectorAll("markata-k8s-view")';
  const actions = 'document.querySelectorAll("markata-k8s-action button")';
  const counts = `Array.from(${views}, v => v.querySelector("[data-count]").textContent)`;
  const results = `Array.from(${views}, v => v.querySelector("[data-result]").textContent)`;
  const selectors = `Array.from(${views}, v => v.querySelector("[data-selector]").textContent)`;
  await evaluate(`${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(counts), ["—", "—", "—"]);
  assert.ok(!requests.some(url => url.endsWith("/engine.mjs")));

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
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced retry failure")};
  })()`);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "Request failed: forced retry failure"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-result]").dataset.state,${views}[0].querySelector("[data-last-success]").textContent]`), ["error", "HTTP 200"]);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  await evaluate(`${views}[0].scrollIntoView(); ${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(results), ["HTTP 200", "Not sent", "HTTP 200"]);
  assert.deepEqual(await evaluate(counts), ["2", "0", "2"]);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 1);

  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  const priorEngineRequests = requests.filter(url => url.endsWith("/engine.mjs")).length;
  await command("Page.navigate", { url: origin + "/topology/" });
  // The parser inserts the elements before the deferred article module defines
  // (and synchronously upgrades) them, so wait for the definition as well.
  await until("location.pathname === '/topology/' && document.querySelectorAll('markata-k8s-topology').length === 3 && Boolean(customElements.get('markata-k8s-topology'))");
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
  // A fabricated readiness state cannot replace the current resource snapshots.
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
  assert.equal(await evaluate(`${matching}.store.requestAdmission().allowed`), false, "an unready Pod value detached from current resource snapshots cannot enable a request");
  assert.equal(await evaluate(`${matching}.store.requestAdmission().code`), "pod-observation-stale");
  assert.equal(await evaluate(`${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")`), "true", "the shared action also rejects the detached unready Pod value");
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
  const mutedContrast = await evaluate(`(async()=>{
    // Enabling a control starts a background-color transition; measure the
    // settled colors, not an interpolated frame.
    await Promise.all(document.getAnimations().filter(animation => animation instanceof CSSTransition).map(animation => animation.finished.catch(() => {})));
    // Computed colors can be color(srgb ...), oklab(...) or rgb(...) depending
    // on color-mix and transitions; resolve them to sRGB bytes via a canvas.
    const context = document.createElement("canvas").getContext("2d", {willReadFrequently: true});
    const color = value => {
      context.clearRect(0, 0, 1, 1);
      context.fillStyle = "#000";
      context.fillStyle = value;
      context.fillRect(0, 0, 1, 1);
      return Array.from(context.getImageData(0, 0, 1, 1).data.slice(0, 3)).map(channel => {
        channel /= 255;
        return channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4;
      });
    };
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
  assert.deepEqual(await evaluate(`[${standaloneHealthy}.querySelector("button").disabled,${standaloneHealthy}.querySelector("button").getAttribute("aria-disabled")]`), [true, "true"], "standalone request actions are disabled while the shared cluster is busy");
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
  await evaluate(`${incidentAction}.store.lab.setBroken(false)`);
  await until(`${topologyCounts}[1].startsWith("2 ready endpoints") && ${topologyViews}[1].store.lab.state().selectorApp === "web"`);
  await evaluate(`${standaloneIncident}.querySelector("button").click()`);
  await until(`${topologyResults}[1].includes("HTTP 200")`);
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success]").textContent`), "HTTP 200");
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
  await until("location.pathname === '/readiness/' && document.querySelector('markata-k8s-readiness') && Boolean(customElements.get('markata-k8s-readiness'))");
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
  await captureNotStarted(1280, 900, "light", "workspace-run-readiness-final8-not-started-desktop-light.png");
  await captureNotStarted(1280, 900, "dark", "workspace-run-readiness-final8-not-started-desktop-dark.png");
  await captureNotStarted(390, 844, "light", "workspace-run-readiness-final8-not-started-mobile-light.png");
  await captureNotStarted(390, 844, "dark", "workspace-run-readiness-final8-not-started-mobile-dark.png");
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
  assert.equal(engineRequestsBeforeStart, 2, "the readiness page does not load the engine before interaction");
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
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 3, "the first explicit start loads the bundled engine once");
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
  await captureReadiness("workspace-run-readiness-final8-failure-desktop-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  const darkFailureBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(darkFailureBorders.healthy, darkFailureBorders.probe, "dark-theme lane borders distinguish ready and failing states");
  await assertDisabledActionStyle();
  await captureReadiness("workspace-run-readiness-final8-failure-desktop-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  const mobileLightBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(mobileLightBorders.healthy, mobileLightBorders.probe, "mobile light lane borders distinguish ready and failing states");
  assert.ok(await evaluate(`parseFloat(getComputedStyle(${probe}.querySelector('[data-uid]')).fontSize) >= 13.6`), "mobile Pod UIDs use at least 0.85rem text");
  await captureReadiness("workspace-run-readiness-final8-failure-mobile-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  const mobileDarkBorders = await evaluate(`(()=>({healthy:getComputedStyle(${baseline}).borderTopColor,probe:getComputedStyle(${probe}).borderTopColor}))()`);
  assert.notEqual(mobileDarkBorders.healthy, mobileDarkBorders.probe, "mobile dark lane borders distinguish ready and failing states");
  await captureReadiness("workspace-run-readiness-final8-failure-mobile-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 320, height: 800, deviceScaleFactor: 1, mobile: true });
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the readiness article has no horizontal overflow at 320px");
  await setCaptureTheme("light");
  await captureReadiness("workspace-run-readiness-final8-failure-mobile-320-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await captureReadiness("workspace-run-readiness-final8-failure-mobile-320-dark.png");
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
  await captureReadiness("workspace-run-readiness-final8-recovered-desktop-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await assertDisabledActionStyle();
  await captureReadiness("workspace-run-readiness-final8-recovered-desktop-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  await assertDisabledActionStyle();
  await captureReadiness("workspace-run-readiness-final8-recovered-mobile-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await assertDisabledActionStyle();
  await captureReadiness("workspace-run-readiness-final8-recovered-mobile-dark.png");
  await command("Emulation.setDeviceMetricsOverride", { width: 320, height: 800, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await setCaptureTheme("light");
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the recovered readiness view must not overflow at 320px");
  await captureReadiness("workspace-run-readiness-final8-recovered-mobile-320-light.png");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await setCaptureTheme("dark");
  await captureReadiness("workspace-run-readiness-final8-recovered-mobile-320-dark.png");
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

  await checkPreviewCleanup({ command, evaluate, until, origin });
  const enginesBeforeTraffic = requests.filter(url => url.endsWith("/engine.mjs")).length;
  await command("Page.navigate", { url: origin + "/traffic/" });
  // Parsed placeholders exist before the module upgrades them into buttons.
  await until("location.pathname === '/traffic/' && document.querySelectorAll('markata-k8s-traffic').length === 2 && Boolean(customElements.get('markata-k8s-traffic'))");
  const traffic = 'document.querySelector("markata-k8s-traffic[data-cluster=traffic]")';
  const trafficView = 'document.querySelector("markata-k8s-view[data-cluster=traffic]")';
  const trafficStore = `${traffic}.store`;
  assert.equal(await evaluate(`${traffic}.querySelectorAll("button[data-traffic]").length`), 3);
  await evaluate(`${trafficView}.querySelector('[data-operation="start"]').click()`);
  await until(`${trafficStore}.requestAdmission().allowed && ${trafficStore}.lab.state().endpointCount === 2`);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, enginesBeforeTraffic + 1,
    "traffic uses the article's bundled engine only after the reader starts the cluster");
  // Round-robin order follows endpoint addresses, not names, so compare the
  // transcript with the identity the adapter actually returned.
  await evaluate(`(()=>{
    const lab=${trafficStore}.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{const result=await request();window.__adapterServedBy=result.servedBy;return result};
  })()`);
  await evaluate(`${traffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${trafficStore}.requestHistory.length === 1 && !${trafficStore}.busy`);
  assert.match(await evaluate(`${traffic}.querySelector(".k8s-traffic__destination").textContent`), /^Answered by /);
  const adapterServedBy = await evaluate("window.__adapterServedBy?.name");
  assert.ok(await evaluate(`${trafficStore}.resourceSnapshots.pods.some(pod=>pod.metadata.name===${JSON.stringify(adapterServedBy)})`),
    "the adapter names an observed Pod");
  assert.equal(await evaluate(`${trafficStore}.requestHistory[0].servedBy.name`), adapterServedBy,
    "the transcript retains the response identity returned by the adapter");

  await evaluate(`(()=>{
    const lab=${trafficStore}.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>({...await request(),servedBy:null});
  })()`);
  await evaluate(`${traffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${trafficStore}.requestHistory.length === 2 && !${trafficStore}.busy`);
  assert.equal(await evaluate(`${traffic}.querySelectorAll(".k8s-traffic__destination")[1].textContent`), "Answering Pod unknown",
    "missing response identity remains unknown instead of being inferred from endpoint membership");

  await evaluate(`(()=>{
    const store=${trafficStore};
    store.batchRunning=true;
    const admission=store.requestAdmission();
    store.batchRunning=false;
    store.notify();
    window.__trafficBatchAdmission=admission;
  })()`);
  assert.equal(await evaluate("window.__trafficBatchAdmission.code"), "batch-running",
    "other request controls cannot use the store while the traffic batch owns it");
  await evaluate(`(()=>{
    const store=${trafficStore};
    const request=store.lab.request.bind(store.lab);
    let active=0, maximumActive=0, calls=0;
    store.lab.request=async()=>{
      calls++;
      active++;
      maximumActive=Math.max(maximumActive,active);
      try {
        await new Promise(resolve=>setTimeout(resolve,25));
        return await request();
      } finally {
        active--;
      }
    };
    window.__trafficBatch={calls:()=>calls,maximumActive:()=>maximumActive};
    ${traffic}.querySelector('[data-traffic="six"]').click();
  })()`);
  await until(`${trafficStore}.batchRunning && ${trafficStore}.requestPending`);
  assert.equal(await evaluate(`${traffic}.querySelector('[data-traffic="reset"]').getAttribute("aria-disabled")`), "true",
    "reset cannot interrupt a request batch");
  await until(`!${trafficStore}.batchRunning && ${trafficStore}.requestHistory.length === 6`);
  assert.equal(await evaluate("window.__trafficBatch.calls()"), 6);
  assert.equal(await evaluate("window.__trafficBatch.maximumActive()"), 1,
    "the six requests are issued sequentially, never concurrently");
  assert.deepEqual(await evaluate(`${trafficStore}.requestHistory.map(entry=>entry.sequence)`), [1,2,3,4,5,6]);
  assert.equal(await evaluate(`${traffic}.querySelectorAll(".k8s-traffic__entry").length`), 6);

  await evaluate(`(()=>{
    const store=${trafficStore};
    const request=store.lab.request.bind(store.lab);
    let fail=true;
    store.lab.request=async()=>{
      if (fail) { fail=false; throw new Error("forced traffic request failure"); }
      return request();
    };
    ${traffic}.querySelector('[data-traffic="one"]').click();
  })()`);
  await until(`${trafficStore}.lastAttempt?.result === "Request failed: forced traffic request failure" && !${trafficStore}.busy`);
  assert.equal(await evaluate(`${traffic}.querySelector(".k8s-traffic__entry:last-child .k8s-traffic__result").textContent`),
    "Request failed: forced traffic request failure");
  assert.equal(await evaluate(`${traffic}.querySelector('[data-traffic="one"]').textContent`), "Retry one request");
  assert.equal(await evaluate(`${traffic}.querySelectorAll(".k8s-traffic__entry").length`), 6,
    "single requests retain only the latest six history rows");
  await evaluate(`${traffic}.querySelector('[data-traffic="one"]').click()`);
  await until(`${trafficStore}.lastAttempt?.state === "success" && !${trafficStore}.busy`);
  assert.equal(await evaluate(`${traffic}.querySelectorAll(".k8s-traffic__entry").length`), 6);
  assert.match(await evaluate(`${traffic}.querySelector(".k8s-traffic__entry:last-child .k8s-traffic__result").textContent`), /^HTTP 2/);

  await evaluate(`${traffic}.querySelector('[data-traffic="reset"]').click()`);
  await until(`!${trafficStore}.lab && !${trafficStore}.busy && ${trafficStore}.requestHistory.length === 0`);
  assert.equal(await evaluate(`${trafficStore}.lastAttempt`), null, "reset clears the latest attempt and transcript");
  assert.equal(await evaluate(`${traffic}.querySelectorAll(".k8s-traffic__entry").length`), 0);
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  assert.equal(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), true,
    "the traffic article fits a 390px mobile viewport");
  assert.ok(await evaluate(`${traffic}.querySelectorAll("button").length === 3 && Array.from(${traffic}.querySelectorAll("button")).every(button=>button.getBoundingClientRect().height>=40)`),
    "mobile traffic controls remain visible and touch-sized");
  await command("Emulation.clearDeviceMetricsOverride");

  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, enginesBeforeTraffic + 1);
  await checkRunningNotReady({ command, evaluate, until, requests, origin });
  await checkNodeLoss({ command, evaluate, until, origin });
  const externalRequests = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(externalRequests, []);
  assert.deepEqual(exceptions, []);
  console.log("Article passed: selector/topology, shared workspace Apply/get/delete/repair/reset, readiness recovery, bounded traffic transcript, motion scenes, preview teardown, offline fallback, mobile layout, and zero off-site requests.");
}

// Motion scenes: every animated state must come from engine evidence.
async function checkNodeLoss({ command, evaluate, until, origin }) {
  await command("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
  await command("Page.navigate", { url: origin + "/node-loss/" });
  const scene = `document.querySelector('markata-k8s-scene[data-moment="node-loss"]')`;
  const store = `${scene}.store`;
  await until(`${scene}?.store && ${scene}.querySelector('button[data-operation="start"]')`);
  assert.equal(await evaluate(`${store}.lab === null`), true, "node-loss scene is lazy");
  await evaluate(`${scene}.scrollIntoView({block:"start"});${scene}.querySelector('[data-operation="start"]').click()`);
  await until(`${store}.startConverged && ${store}.pods.length===2 && ${store}.pods.every(p=>p.ready) && ${store}.lab.state().endpointCount===2`);
  const before = await evaluate(`${store}.lab.snapshot()`);
  const victim = before.find(pod => pod.node === "node-2");
  assert.ok(victim, "fixture has a workload on the target worker");
  const capture = async state => {
    if (!process.env.NODE_LOSS_CAPTURE_DIR) return;
    await mkdir(process.env.NODE_LOSS_CAPTURE_DIR, { recursive: true });
    for (const [width, view] of [[1440, "desktop"], [390, "mobile"]]) {
      await command("Emulation.setDeviceMetricsOverride", { width, height: 1000, deviceScaleFactor: 1, mobile: width === 390 });
      for (const theme of ["light", "dark"]) {
        await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }, { name: "prefers-reduced-motion", value: "reduce" }] });
        const palette = theme === "light" ? "catppuccin-latte" : "catppuccin-mocha";
        await evaluate(`(()=>{const root=document.documentElement;root.dataset.palette=${JSON.stringify(palette)};root.dataset.theme=${JSON.stringify(theme)};root.classList.toggle("dark",${JSON.stringify(theme)}==="dark");root.classList.toggle("light",${JSON.stringify(theme)}==="light");${scene}.querySelector('[data-evidence]').open=true;document.querySelectorAll('.article-progress').forEach(node=>node.style.display="none")})()`);
        await until(`document.documentElement.dataset.palette===${JSON.stringify(palette)} && document.documentElement.dataset.theme===${JSON.stringify(theme)}`);
        await evaluate("new Promise(resolve=>setTimeout(resolve,550))");
        await evaluate(`${scene}.render()`);
        const brightness = await evaluate(`getComputedStyle(${scene}.querySelector('.k8s-scene')).backgroundColor.match(/[\\d.]+/g).slice(0,3).map(Number).reduce((a,b)=>a+b,0)`);
        assert.equal(brightness > 384, theme === "light", `${state} has an actual ${theme} surface`);
        assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), `${state} fits ${width}px ${theme}`);
        const contained = await evaluate(`(()=>{const stage=${scene}.querySelector('[data-stage]').getBoundingClientRect();return [...${scene}.querySelectorAll('[data-node-slot]:not([hidden])')].every(node=>{const b=node.getBoundingClientRect();return b.left>=stage.left-.5 && b.right<=stage.right+.5})})()`);
        assert.ok(contained, `${state} node lanes stay inside the stage at ${width}px`);
        const box = await evaluate(`(()=>{const b=${scene}.getBoundingClientRect();return {x:b.left+scrollX,y:b.top+scrollY,width:b.width,height:b.height,scale:1}})()`);
        const shot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: box });
        await writeFile(`${process.env.NODE_LOSS_CAPTURE_DIR}/${state}-${view}-${theme}.png`, Buffer.from(shot.data, "base64"));
      }
    }
    await command("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false });
    await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "no-preference" }] });
  };
  await capture("before");
  await evaluate(`${store}.startTraffic()`);
  await until(`${store}.traffic.records.filter(r=>r.outcome).length>=2`);
  await evaluate(`${scene}.querySelector('[data-operation="lose-node-2"]').click()`);
  await until(`${store}.busy`);
  await until(`!${store}.busy && ${store}.lab.state().nodeLoss?.phase==="replacements-observed"`);
  assert.equal(await evaluate(`${store}.operationError`), null);
  const after = await evaluate(`${store}.lab.snapshot()`);
  assert.ok(!after.some(pod => pod.uid === victim.uid || pod.node === "node-2"));
  const replacement = after.find(pod => !before.some(old => old.uid === pod.uid));
  assert.ok(replacement?.ready && replacement.node === "node-3");
  assert.equal(await evaluate(`${store}.lab.resourceSnapshot("nodes").length`), 2);
  await until(`${scene}.querySelector('[data-node="node-2"]').dataset.lost==="true" && !${scene}.querySelector('[data-pod-uid="${victim.uid}"]') && ${scene}.querySelector('[data-pod-uid="${replacement.uid}"]')`);
  assert.match(await evaluate(`${scene}.querySelector('[data-node="node-2"]').textContent`), /lost.*Node absent/);
  await until(`${scene}.querySelector('[data-ledger]').textContent.includes(${JSON.stringify(replacement.uid)})`);
  assert.match(await evaluate(`${scene}.querySelector('[data-ledger]').textContent`), /Markata teaching action/);
  const lossAt = await evaluate("performance.now()");
  // Mutations are serialized, so resume the stream if its bounded batch ended.
  await evaluate(`${store}.startTraffic()`);
  await until(`${store}.traffic.records.filter(r=>r.dispatchedAt>${lossAt}&&r.outcome).length>=2`);
  const answers = await evaluate(`${store}.traffic.records.filter(r=>r.dispatchedAt>${lossAt}&&r.outcome).map(r=>r.outcome)`);
  assert.ok(answers.every(answer => answer.status === 200 && after.some(pod => pod.uid === answer.servedBy?.uid)));
  await evaluate(`${store}.stopTraffic("paused")`);
  await capture("lost");
  await evaluate(`${scene}.querySelector('[data-operation="restore-node"]').click()`);
  await until(`!${store}.busy && ${store}.lab.state().nodeLoss===null && ${store}.lab.resourceSnapshot("nodes").length===3`);
  assert.equal(await evaluate(`${store}.operationError`), null);
  assert.deepEqual(await evaluate(`${store}.lab.snapshot()`), after, "restore preserves replacement Pod identities");
  await until(`${scene}.querySelector('[data-node="node-2"]').dataset.lost==="false"`);
  await capture("restored");
  if (process.env.NODE_LOSS_CAPTURE_DIR) {
    await writeFile(`${process.env.NODE_LOSS_CAPTURE_DIR}/evidence.json`, JSON.stringify({
      before, after, answers, timeline: await evaluate(`${store}.timeline`),
    }, null, 2) + "\n");
  }
  await evaluate(`${scene}.querySelector('[data-operation="lose-node-2"]').click()`);
  await until(`!${store}.busy && ${store}.lab.state().nodeLoss?.phase==="replacements-observed"`);
  assert.deepEqual(await evaluate(`${store}.lab.snapshot()`), after, "losing an empty restored worker creates no Pod");
  assert.match(await evaluate(`${scene}.querySelector('[data-status]').textContent`), /no workload Pods.*no replacement/);
  await evaluate(`${scene}.querySelector('[data-operation="restore-node"]').click()`);
  await until(`!${store}.busy && ${store}.lab.state().nodeLoss===null`);
  await evaluate(`${store}.perform("reset")`);
  await until(`!${store}.lab`);
  assert.equal(await evaluate(`${store}.traffic.running`), false);
  const detached = await evaluate(`(()=>{const scene=${scene};const store=scene.store;scene.remove();return {subscribed:store.views.has(scene),frame:scene.frame}})()`);
  assert.deepEqual(detached, { subscribed: false, frame: 0 }, "detached scene releases subscribers and animation loop");
}

async function checkRunningNotReady({ command, evaluate, until, requests, origin }) {
  await command("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  const before = requests.filter(url => url.endsWith("/engine.mjs")).length;
  await command("Page.navigate", { url: origin + "/running-not-ready/" });
  const scene = moment => `document.querySelector('markata-k8s-scene[data-moment=${moment}]')`;
  const store = `${scene("lifecycle")}.store`;
  const steady = `${scene("compare")}.baseline`;
  const settled = target => `${target}.lab && ${target}.pods.length===2 && ${target}.pods.every(p=>p.ready) && ${target}.lab.state().endpointCount===2 && !${target}.busy`;
  await until(`${scene("compare")}?.querySelector('[data-controls] button[data-operation="fail-readiness"]')`);
  assert.equal(await evaluate(`document.querySelectorAll('markata-k8s-scene').length`), 4);
  assert.equal(await evaluate(`new Set(['lifecycle','traffic','probe'].map(m=>document.querySelector('markata-k8s-scene[data-moment='+m+']').store)).size`), 1, "the first three scenes share one cluster store");
  assert.equal(await evaluate(`${scene("compare")}.store === ${store} && ${steady} !== ${store}`), true, "compare pairs the shared cluster with an independent baseline");
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, before, "mounting scenes must not load the engine");
  assert.equal(await evaluate(`${scene("traffic")}.querySelector('button[data-operation="traffic"]').hidden`), true, "traffic control waits for Start");

  // Keyboard activation starts the cluster; focus stays in the scene.
  await evaluate(`${scene("lifecycle")}.querySelector('button[data-operation=start]').focus()`);
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
  await until(settled(store));
  assert.ok(await evaluate(`${scene("lifecycle")}.contains(document.activeElement)`), "focus stays inside the scene after Start hides");

  // Lifecycle: per-Pod order, real node placement, and probe-before-Ready.
  const evidence = await evaluate(`(()=>{const s=${store};return {nodes:s.lab.nodeNames(),pods:s.pods.map(p=>({uid:p.uid,node:p.node})),
    samples:s.timeline.filter(e=>e.type==="observed").map(e=>({time:e.time,pods:e.pods,listed:e.endpointUIDs})),
    probes:s.probes.map(p=>({uid:p.pod.uid,status:p.status,time:p.time}))}})()`);
  assert.equal(evidence.pods.length, 2);
  await until(`${scene("lifecycle")}.querySelectorAll('.k8s-pod[data-ready="true"]').length===2`);
  for (const pod of evidence.pods) {
    const steps = evidence.samples.map(sample => ({ time: sample.time, pod: sample.pods.find(item => item.uid === pod.uid), listed: sample.listed?.includes(pod.uid) })).filter(step => step.pod);
    const pending = steps.findIndex(step => step.pod.phase === "Pending");
    const running = steps.findIndex(step => step.pod.phase === "Running");
    const ready = steps.findIndex(step => step.pod.ready);
    assert.ok(pending >= 0 && running > pending && ready > running, `Pending, Running, then Ready are observed for ${pod.uid}`);
    assert.equal(steps[running].pod.ready, false, "a Pod is Running before it is Ready");
    assert.ok(steps.findIndex(step => step.listed) >= ready, "the endpoint is listed only after Ready");
    const firstPass = evidence.probes.find(probe => probe.uid === pod.uid && probe.status === 200);
    assert.ok(firstPass && firstPass.time <= steps[ready].time + 50, "a passing kubelet probe is observed before Ready");
    assert.ok(evidence.nodes.includes(pod.node), "the Pod runs on a reported node");
    assert.equal(await evaluate(`${scene("lifecycle")}.querySelector('[data-pod-uid="${pod.uid}"]').closest('[data-node-slot]').dataset.node`), pod.node, "the Pod card sits in its scheduled node lane");
  }
  assert.deepEqual(await evaluate(`[...${scene("lifecycle")}.querySelectorAll('[data-node-slot]')].filter(l=>!l.hidden).map(l=>l.dataset.node)`), evidence.nodes, "lanes are the reported nodes");
  assert.equal(await evaluate(`[...${scene("lifecycle")}.querySelectorAll('[data-node-slot][data-empty]')].length`), evidence.nodes.length - new Set(evidence.pods.map(p => p.node)).size, "nodes without Pods collapse");
  await new Promise(resolve => setTimeout(resolve, 900));
  const anchors = await evaluate(`(()=>{const stage=${scene("lifecycle")}.stages[0];const box=stage.stage.getBoundingClientRect();
    return [...stage.pods].map(([uid,card])=>{const r=card.querySelector('.k8s-pod__lamp').getBoundingClientRect();const g=stage.geometry.pods.get(uid).lamp;return Math.hypot(g.cx-((r.left+r.right)/2-box.left),g.cy-((r.top+r.bottom)/2-box.top))})})()`);
  assert.ok(anchors.every(distance => distance < 1.5), `probe pulses target the measured lamp (${anchors})`);
  assert.deepEqual(await evaluate(`[...${scene("lifecycle")}.querySelectorAll('.k8s-pod')].map(c=>c.dataset.podLabel).sort()`), ["A", "B"], "Pods have stable reader-facing identities");

  // Traffic: answers name observed Pods, and both Pods answer.
  await evaluate(`${scene("traffic")}.querySelector('button[data-operation="traffic"]').click()`);
  await until(`${store}.traffic.records.filter(r=>r.outcome).length>=6`);
  const podUIDs = evidence.pods.map(pod => pod.uid).sort();
  const answered = await evaluate(`${store}.traffic.records.filter(r=>r.outcome).map(r=>({status:r.outcome.status,uid:r.outcome.servedBy?.uid}))`);
  assert.ok(answered.every(record => record.status === 200 && podUIDs.includes(record.uid)), "answered requests come from observed Pods");
  assert.deepEqual([...new Set(answered.map(record => record.uid))].sort(), podUIDs, "both Ready Pods answer");
  assert.equal(await evaluate(`${store}.requestAdmission().code`), "traffic-running", "single requests stay blocked while scene traffic owns correlation");

  // Probe: fail one Pod; traffic shifts to the other, nothing is refused.
  const victim = await evaluate(`[...${store}.pods].sort((a,b)=>a.name.localeCompare(b.name))[1]`);
  const healthy = evidence.pods.find(pod => pod.uid !== victim.uid).uid;
  const probeButton = `${scene("probe")}.querySelector('.k8s-pod__probe[data-pod="${victim.name}"]')`;
  await until(`${probeButton}?.getAttribute('aria-disabled')==='false'`);
  let exceptions = 0;
  for (let attempt = 0; attempt < 5 && exceptions === 0; attempt++) {
    await until(`${probeButton}.getAttribute('aria-disabled')==='false'`);
    const duringChange = await evaluate(`(()=>{${probeButton}.click();return {busy:${store}.busy,strict:${store}.requestAdmission().allowed,code:${store}.requestAdmission().code}})()`);
    assert.equal(duringChange.busy, true);
    assert.equal(duringChange.strict, false, "non-scene requests stay blocked during a readiness change");
    await until(`!${store}.busy && ${store}.pods.find(p=>p.uid===${JSON.stringify(victim.uid)})?.ready===(${store}.lab.state().failingProbePods.length===0)`);
    exceptions = await evaluate(`${store}.traffic.records.filter(r=>r.exception).length`);
    if (exceptions === 0) await new Promise(resolve => setTimeout(resolve, 400));
  }
  assert.ok(exceptions > 0, "scene traffic sent at least one request during a readiness change");
  if (await evaluate(`${store}.lab.state().failingProbePods.length===0`)) {
    await until(`${probeButton}.getAttribute('aria-disabled')==='false'`);
    await evaluate(`${probeButton}.click()`);
    await until(`!${store}.busy`);
  }
  const shiftedAt = await evaluate("performance.now()");
  await until(`${store}.traffic.records.filter(r=>r.dispatchedAt>${shiftedAt}&&r.outcome).length>=4`);
  const shifted = await evaluate(`${store}.traffic.records.filter(r=>r.dispatchedAt>${shiftedAt}&&r.outcome).map(r=>({status:r.outcome.status,uid:r.outcome.servedBy?.uid}))`);
  assert.ok(shifted.every(record => record.status === 200 && record.uid === healthy), "only the Ready Pod answers while the other probe fails");
  assert.equal(await evaluate(`${scene("probe")}.querySelector('[data-pod-uid="${victim.uid}"]').dataset.endpoint`), "false");
  const lampsDesktop = await evaluate(`(()=>{const out=[];const within=(a,b)=>a.left>=b.left-.5&&a.right<=b.right+.5&&a.top>=b.top-.5&&a.bottom<=b.bottom+.5;for(const c of document.querySelectorAll('markata-k8s-scene .k8s-pod')){const l=c.querySelector('.k8s-pod__lamp');const t=c.querySelector('.k8s-pod__timer');if(!t||t.hidden)continue;const lr=l.getBoundingClientRect(),cr=c.getBoundingClientRect();const parts=[...l.children].filter(e=>!e.hidden).every(e=>within(e.getBoundingClientRect(),lr));out.push({inside:within(lr,cr),unclipped:parts&&l.scrollWidth<=l.clientWidth+1,lamp:Math.round(lr.width),card:Math.round(cr.width)})}return out})()`);
  assert.ok(lampsDesktop.length && lampsDesktop.every(lamp => lamp.inside && lamp.unclipped), `the Not Ready timer stays inside its card, unclipped (${JSON.stringify(lampsDesktop)})`);
  const pillsApart = await evaluate(`[...document.querySelectorAll('markata-k8s-scene')].every(e=>(e.tapePills??[]).every(row=>row.every(([a,b],i)=>row.every(([c,d],j)=>i===j||b+6<=c||d+6<=a))))`);
  assert.ok(pillsApart, "chart marker pills do not overlap");
  const detour = await evaluate(`(()=>{const st=${scene("probe")}.stages[0];const s=st.geometry.service;return st.serviceDetour().slice(1,-1).every(p=>p.x<s.left||p.x>s.right||p.y<s.top||p.y>s.bottom)})()`);
  assert.ok(detour, "returning packets travel outside the Service card, not across its caption");
  assert.ok(await evaluate(`${store}.probes.some(p=>p.pod.uid===${JSON.stringify(victim.uid)}&&p.status===503)`), "the failing kubelet probe result is observed");
  // Admission bounds: one in flight, at least 350 ms apart, exceptions only inside readiness changes.
  const bounds = await evaluate(`(()=>{const s=${store};const r=s.traffic.records;const gaps=r.slice(1).map((x,i)=>x.dispatchedAt-r[i].dispatchedAt);
    const inWindow=x=>s.readinessWindows.some(w=>x.dispatchedAt>=w.start&&x.dispatchedAt<=(w.end??Infinity));
    return {minGap:Math.min(...gaps),maxInFlight:s.traffic.maxInFlight,outside:r.filter(x=>x.exception&&!inWindow(x)).length}})()`);
  assert.ok(bounds.minGap >= 349.5, `scene requests stay at least 350 ms apart (${bounds.minGap})`);
  assert.equal(bounds.maxInFlight, 1, "at most one scene request is in flight");
  assert.equal(bounds.outside, 0, "exception requests occur only during a readiness change");
  // Pause and scrub: the view replays recorded evidence while the engine keeps running.
  await evaluate(`${scene("probe")}.querySelector('[data-view="pause"]').click()`);
  assert.equal(await evaluate("document.activeElement.type"), "range", "pausing moves focus to the scrubber");
  const sentWhilePaused = await evaluate(`${store}.traffic.sent`);
  const failStart = await evaluate(`${store}.readinessWindows.find(w=>w.pod===${JSON.stringify(victim.name)}).start - ${store}.startedAt`);
  await evaluate(`(()=>{const r=${scene("probe")}.querySelector('.k8s-scene__scrub input');r.value=String(Math.round(${failStart}-200));r.dispatchEvent(new Event('input'))})()`);
  assert.deepEqual(await evaluate(`(()=>{const c=${scene("probe")}.querySelector('[data-pod-uid="${victim.uid}"]');return [c.dataset.ready,c.dataset.endpoint]})()`), ["true", "true"], "scrubbing back shows the Pod as it was observed before the failure");
  assert.match(await evaluate(`${scene("probe")}.querySelector('[data-status]').textContent`), /Scrubbing the recording at .* The cluster keeps running/);
  // Results are revealed when their packet lands: scrub between dispatch and landing.
  const reveal = await evaluate(`(()=>{const s=${store};const r=s.traffic.records.find(x=>x.outcome?.status===200&&x.outcome.servedBy&&x.id>s.traffic.streamStartID);
    return {id:r.id,before:r.dispatchedAt+200-s.startedAt,landed:r.dispatchedAt+Math.max(520,r.resolvedAt-r.dispatchedAt)+300+20-s.startedAt,stream:s.traffic.streamStartID,label:s.podLabels.get(r.outcome.servedBy.uid)}})()`);
  const tallyAt = async time => evaluate(`(()=>{const r=${scene("probe")}.querySelector('.k8s-scene__scrub input');r.value=String(Math.round(${time}));r.dispatchEvent(new Event('input'));
    const s=${store};const t=s.startedAt+Number(r.value);return {shown:[...${scene("probe")}.querySelectorAll('[data-tally] [data-pod-label]')].reduce((n,e)=>n+Number(e.textContent.split(" ").pop()),0),
    resolved:s.traffic.records.filter(x=>x.id>s.traffic.streamStartID&&x.outcome?.status===200&&x.resolvedAt<=t).length}})()`);
  const early = await tallyAt(reveal.before);
  const late = await tallyAt(reveal.landed);
  assert.ok(early.shown < early.resolved, `a resolved result is not counted before its packet lands (${JSON.stringify({ early, late })})`);
  assert.ok(late.shown >= early.shown + 1, "the result is counted once its packet lands");
  await until(`${store}.traffic.sent > ${sentWhilePaused} || !${store}.traffic.running`);
  await evaluate(`${scene("probe")}.querySelector('[data-view="live"]').click()`);
  await until(`${scene("probe")}.querySelector('[data-pod-uid="${victim.uid}"]').dataset.ready==='false'`);
  const blockedDuringOther = await evaluate(`(()=>{const s=${store};s.busy=true;s.activeOperation="repair-selector";const result=s.sceneRequestAdmission(performance.now()+1000);s.busy=false;s.activeOperation=null;return result})()`);
  assert.equal(blockedDuringOther.allowed, false, "the exception never covers other cluster operations");
  await until(`${probeButton}.getAttribute('aria-disabled')==='false' && ${probeButton}.dataset.operation==='restore-readiness'`);
  await evaluate(`${probeButton}.click()`);
  await until(settled(store));
  // After failure and restore, scrubbing reads only the recording: Pod state,
  // probe input, endpoints, and the evidence ledger all match the chosen time.
  await new Promise(resolve => setTimeout(resolve, 1200));
  await evaluate(`${scene("probe")}.querySelector('[data-view="pause"]').click()`);
  const failWindow = await evaluate(`(()=>{const s=${store};const mine=s.readinessWindows.filter(x=>x.pod===${JSON.stringify(victim.name)});const fail=mine.findLast(x=>x.operation==="fail-readiness");const restore=mine.find(x=>x.start>fail.start);return {start:mine[0].start-s.startedAt,end:fail.end-s.startedAt,restore:restore.start-s.startedAt}})()`);
  assert.ok(failWindow.restore - failWindow.end > 900, "the recorded failure lasted long enough to scrub into");
  const scrubTo = async offset => evaluate(`(()=>{const e=${scene("probe")};const r=e.querySelector('.k8s-scene__scrub input');r.value=String(Math.round(${offset}));r.dispatchEvent(new Event('input'));
    const view=e.view.time;const c=e.querySelector('[data-pod-uid="${victim.uid}"]');
    const late=[...e.querySelectorAll('[data-ledger] li')].filter(li=>Number(li.dataset.observedAt)>view||Number(li.dataset.revealedAt)>view).map(li=>li.textContent);
    return {probeInput:c.dataset.probeInput,ready:c.dataset.ready,endpoint:c.dataset.endpoint,button:c.querySelector('.k8s-pod__probe').textContent,late,ledger:e.querySelectorAll('[data-ledger] li').length}})()`);
  const beforeFailure = await scrubTo(failWindow.start - 300);
  assert.deepEqual([beforeFailure.probeInput, beforeFailure.ready, beforeFailure.endpoint], ["200", "true", "true"], `scrubbing before the failure shows the pre-failure Pod (${JSON.stringify(beforeFailure)})`);
  assert.equal(beforeFailure.button, "Fail probe", "the recorded probe input, not the live one, drives the Pod controls");
  assert.deepEqual(beforeFailure.late, [], "the ledger lists nothing observed or revealed after the scrubbed time");
  assert.ok(beforeFailure.ledger > 0, "the ledger still lists earlier evidence");
  const duringFailure = await scrubTo(failWindow.end + 900);
  assert.deepEqual([duringFailure.probeInput, duringFailure.ready, duringFailure.endpoint], ["503", "false", "false"], `scrubbing into the failure shows the failing Pod (${JSON.stringify(duringFailure)})`);
  assert.deepEqual(duringFailure.late, [], "the ledger at a later scrubbed time still stops at that time");
  await evaluate(`${scene("probe")}.querySelector('[data-view="live"]').click()`);
  await until(`${scene("probe")}.querySelector('[data-pod-uid="${victim.uid}"]').dataset.probeInput==='200' && ${scene("probe")}.querySelector('[data-pod-uid="${victim.uid}"]').dataset.ready==='true'`);
  // Bounded history: after more start/stop cycles than the stream history
  // keeps, the scrub range starts at the oldest stream start still recorded,
  // so a scrubbed tally never borrows a later stream's provenance.
  const cycles = await evaluate(`(()=>{const s=${store};const before=s.traffic.streams.length;for(let i=0;i<70;i++){s.startTraffic();s.stopTraffic("paused")}return {before,after:s.traffic.streams.length,dropped:s.traffic.streamsDropped,records:s.traffic.records.length}})()`);
  assert.ok(cycles.dropped > 0 && cycles.after <= 64, `the stream history is bounded (${JSON.stringify(cycles)})`);
  await evaluate(`${scene("probe")}.querySelector('[data-view="pause"]').click()`);
  const floor = await evaluate(`(()=>{const e=${scene("probe")};const s=${store};const r=e.querySelector('.k8s-scene__scrub input');r.value=r.min;r.dispatchEvent(new Event('input'));r.value="0";r.dispatchEvent(new Event('input'));
    const view=e.view.time;return {min:Number(r.min),oldestStream:s.traffic.streams[0].time-s.startedAt,view:view-s.startedAt,covered:s.traffic.streams.some(st=>st.time<=view),
      tally:[...e.querySelectorAll('[data-tally] [data-pod-label]')].reduce((n,x)=>n+Number(x.textContent.split(" ").pop()),0),
      expected:(()=>{const id=s.traffic.streams.findLast(st=>st.time<=view).startID;return s.traffic.records.filter(x=>x.id>id&&x.outcome?.status===200&&x.resolvedAt+1000<=view).length})()}})()`);
  assert.ok(floor.min >= Math.floor(floor.oldestStream) && floor.view >= floor.oldestStream - 1, `the scrub range starts at the oldest recorded stream (${JSON.stringify(floor)})`);
  assert.ok(floor.covered, "every scrubbable time has a recorded stream start");
  assert.ok(floor.tally >= floor.expected, `the scrubbed tally counts the recorded stream, not a later one (${JSON.stringify(floor)})`);
  await evaluate(`${scene("probe")}.querySelector('[data-view="live"]').click()`);
  assert.deepEqual(await evaluate(`${store}.pods.map(p=>({uid:p.uid,restartCount:p.restartCount})).sort((a,b)=>a.uid.localeCompare(b.uid))`),
    podUIDs.map(uid => ({ uid, restartCount: 0 })), "the same Pods rejoin with zero restarts");
  await evaluate(`${store}.stopTraffic("paused")`);

  // Compare: the same traffic schedule in two clusters, one probe failing.
  await evaluate(`${scene("compare")}.querySelector('[data-controls] button[data-operation="start"]').click()`);
  await until(`${settled(steady)} && ${settled(store)}`);
  await evaluate(`${scene("compare")}.querySelector('[data-controls] button[data-operation="traffic"]').click()`);
  await until(`${steady}.traffic.records.length>=2 && ${store}.traffic.running`);
  const offset = await evaluate(`Math.abs(${steady}.traffic.records.find(r=>r.id>${steady}.traffic.streamStartID).dispatchedAt-${store}.traffic.records.find(r=>r.id>${store}.traffic.streamStartID).dispatchedAt)`);
  assert.ok(offset < 60, `paired streams share a schedule (${offset} ms apart)`);
  await until(`${scene("compare")}.querySelector('[data-controls] button[data-operation="fail-readiness"]').getAttribute('aria-disabled')==='false'`);
  await evaluate(`${scene("compare")}.querySelector('[data-controls] button[data-operation="fail-readiness"]').click()`);
  await until(`!${store}.busy && ${store}.pods.filter(p=>p.ready).length===1`);
  const compareAt = await evaluate("performance.now()");
  await until(`${store}.traffic.records.filter(r=>r.dispatchedAt>${compareAt}&&r.outcome).length>=4 && ${steady}.traffic.records.filter(r=>r.dispatchedAt>${compareAt}&&r.outcome).length>=4`);
  const sides = await evaluate(`[${steady},${store}].map(s=>s.traffic.records.filter(r=>r.dispatchedAt>${compareAt}&&r.outcome).map(r=>r.outcome.servedBy?.uid??r.outcome.code))`);
  assert.equal(new Set(sides[0]).size, 2, "the baseline keeps both Pods answering");
  assert.equal(new Set(sides[1]).size, 1, "the failing side sends everything to one Pod");
  assert.ok(![...sides[0], ...sides[1]].includes("ECONNREFUSED"), "neither side refuses requests");
  assert.match(await evaluate(`${scene("compare")}.querySelector('[data-tally]').textContent`), /Left: .*Refused 0.*Right: .*Pod A answered \d+.*Refused 0/);
  assert.equal(await evaluate(`${scene("compare")}.querySelectorAll('[data-tape-track]').length`), 1, "compare draws one shared tape");
  await evaluate(`${scene("compare")}.querySelector('[data-controls] button[data-operation="traffic"]').click()`);
  await until(`!${steady}.traffic.running && !${store}.traffic.running`);

  // Mobile and reduced motion keep the layout inside the viewport.
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await new Promise(resolve => setTimeout(resolve, 300));
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "scenes fit a 390px viewport");
  assert.ok(await evaluate(`${scene("probe")}.querySelector('.k8s-scene__yaml').getBoundingClientRect().top > ${scene("probe")}.querySelector('[data-stage]').getBoundingClientRect().bottom`), "YAML stacks below the stage on mobile");
  assert.ok(await evaluate(`[...document.querySelectorAll('.k8s-pod__probe')].every(b=>b.getBoundingClientRect().height>=36)`), "per-Pod probe controls stay touch-sized");
  await evaluate(`${store}.perform("fail-readiness", { pod: ${JSON.stringify(victim.name)} })`);
  await until(`!${store}.busy && ${store}.pods.find(p=>p.uid===${JSON.stringify(victim.uid)})?.ready===false`);
  await until(`[...document.querySelectorAll('.k8s-pod__timer')].some(t=>!t.hidden)`);
  const lampsMobile = await evaluate(`(()=>{const out=[];const within=(a,b)=>a.left>=b.left-.5&&a.right<=b.right+.5&&a.top>=b.top-.5&&a.bottom<=b.bottom+.5;for(const c of document.querySelectorAll('markata-k8s-scene .k8s-pod')){const l=c.querySelector('.k8s-pod__lamp');const t=c.querySelector('.k8s-pod__timer');if(!t||t.hidden)continue;const lr=l.getBoundingClientRect(),cr=c.getBoundingClientRect();const parts=[...l.children].filter(e=>!e.hidden).every(e=>within(e.getBoundingClientRect(),lr));out.push({inside:within(lr,cr),unclipped:parts&&l.scrollWidth<=l.clientWidth+1,lamp:Math.round(lr.width),card:Math.round(cr.width)})}return out})()`);
  assert.ok(lampsMobile.length && lampsMobile.every(lamp => lamp.inside && lamp.unclipped), `at 390px the Not Ready timer stays inside its card, unclipped (${JSON.stringify(lampsMobile)})`);
  // CI fonts can be wider: force a wide test-only font and check again.
  await evaluate(`(()=>{const style=document.createElement('style');style.id='wide-font-check';style.textContent='.k8s-scene{--scene-sans:"DejaVu Sans",Verdana,sans-serif;letter-spacing:.02em}';document.head.append(style)})()`);
  await evaluate("new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))");
  const lampsWide = await evaluate(`(()=>{const out=[];const within=(a,b)=>a.left>=b.left-.5&&a.right<=b.right+.5&&a.top>=b.top-.5&&a.bottom<=b.bottom+.5;for(const c of document.querySelectorAll('markata-k8s-scene .k8s-pod')){const l=c.querySelector('.k8s-pod__lamp');const t=c.querySelector('.k8s-pod__timer');if(!t||t.hidden)continue;const lr=l.getBoundingClientRect(),cr=c.getBoundingClientRect();const parts=[...l.children].filter(e=>!e.hidden).every(e=>within(e.getBoundingClientRect(),lr));out.push({inside:within(lr,cr),unclipped:parts&&l.scrollWidth<=l.clientWidth+1,lamp:Math.round(lr.width),card:Math.round(cr.width)})}return out})()`);
  assert.ok(lampsWide.length && lampsWide.every(lamp => lamp.inside && lamp.unclipped), `with a wide font the Not Ready timer stays inside its card, unclipped (${JSON.stringify(lampsWide)})`);
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "a wide font does not overflow the 390px viewport");
  await evaluate("document.getElementById('wide-font-check').remove()");
  // The compare step left one probe failing; restoring without a name clears every Pod.
  await evaluate(`${store}.perform("restore-readiness")`);
  await until(settled(store));
  await evaluate(`${store}.startTraffic()`);
  await until(`${store}.traffic.records.filter(r=>r.outcome).length>=2`);
  await until(`(()=>{const r=${store}.traffic.records.findLast(x=>x.outcome);const c=${scene("traffic")}.querySelector('.k8s-pod[data-served="true"]');return r&&c&&c.dataset.podUid===r.outcome.servedBy?.uid})()`);
  await evaluate(`${store}.stopTraffic("paused")`);

  // Start over closes only this view's clusters and starts fresh generations.
  const generation = await evaluate(`${store}.startedAt`);
  const steadyGeneration = await evaluate(`${steady}.startedAt`);
  const duringReset = await evaluate(`(()=>{${scene("probe")}.querySelector('[data-controls] button[data-operation="restart"]').click();return ${store}.sceneRequestAdmission(performance.now()+1000).allowed})()`);
  assert.equal(duringReset, false, "scene traffic cannot send during reset");
  await until(`${store}.startedAt!==${generation} && ${store}.startConverged && !${store}.traffic.running && ${store}.traffic.records.length===0`);
  assert.equal(await evaluate(`${steady}.startedAt`), steadyGeneration, "Start over leaves an unrelated cluster running");
  await evaluate(`Promise.all([${store}.perform("reset"), ${steady}.perform("reset")])`);
  await until(`!${store}.lab && !${steady}.lab`);
}

async function checkPreviewCleanup({ command, evaluate, until, origin }) {
  await evaluate(`(async()=>{
    const {openLab} = await import("/assets/kubernetes-lab/engine.mjs");
    const original = document.querySelector("markata-k8s-readiness").closest("[data-markata-k8s-scope]");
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
        this.disposal ||= markataKubernetesLabs.dispose(this.current).catch(error=>{this.disposalError=error.message});
        this.current.replaceChildren(...next.childNodes);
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
  try {
    await until(`${preview}.stores().every(store=>store.requestAdmission().allowed)`);
  } catch (error) {
    console.error("Preview request admission diagnostics:", await evaluate(`${preview}.stores().map(store=>({fixture:store.fixture,busy:store.busy,generation:store.mutationGeneration,converged:store.convergedMutationGeneration,pods:store.pods,resources:store.resourceSnapshots,state:store.lab?.state(),admission:store.requestAdmission()}))`));
    throw error;
  }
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
    preview.rejectedClose = rejected.close.bind(rejected);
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

  // Replacing children of the same explicit root cannot evade draining slots.
  await evaluate(`${preview}.swap()`);
  assert.equal(await evaluate(`${preview}.stores().every(store=>!${preview}.originalStores.includes(store))`), true);
  await evaluate(`${preview}.swap(); ${preview}.reject(new Error("preview close failed")); ${preview}.rejectRequest(new Error("disposed during request"))`);
  await until(`${preview}.originalStores[1].cleanupError === "preview close failed"`);
  for (let swap = 0; swap < 3; swap++) {
    await evaluate(`${preview}.swap(); ${preview}.observe(); ${preview}.starts().forEach(button=>button.click())`);
    await evaluate(`Promise.all(${preview}.stores().map(store=>store.perform("start")))`);
    assert.equal(await evaluate(`${preview}.stores().every(store=>store.lab === null)`), true, "waiting and rejected cleanup still occupy their slots");
    assert.equal(await evaluate(`${startReasons}.every(reason=>/Waiting for clusters|cleanup.*failed/.test(reason))`), true);
    assert.equal(await evaluate(`${preview}.handles.size`), 2);
  }

  await evaluate(`${preview}.release()`);
  await until(`${preview}.originalStores[0].lab === null && ${preview}.disposalError`);
  await evaluate(`(async()=>{
    const preview=${preview};
    preview.originalStores[1].lab.close=preview.rejectedClose;
    await markataKubernetesLabs.dispose(preview.current);
    preview.disposal=null;
    preview.swap();
    await preview.disposal;
    preview.disposal=null;
  })()`);
  await until(`${preview}.starts().every(button=>button.getAttribute("aria-disabled") === "false")`);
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
  assert.ok(await evaluate(`${preview}.stores()[1].lab !== null`), "the successfully disposed scope has two free slots");
  await evaluate(`{
    const preview=${preview};
    preview.stores().forEach(store=>preview.handles.add(store.lab));
    preview.stalledOther=preview.stores()[1];
    preview.stalledOther.lab.close=()=>new Promise(()=>{});
  }`);
  await evaluate(`${preview}.swap()`);
  await until(`${preview}.stalledCloseCalls === 1 && ${preview}.stalledCloseEntered && !${preview}.stalledStore.cleanup`);
  for (let swap = 0; swap < 3; swap++) {
    await evaluate(`${preview}.swap(); ${preview}.observe(); ${preview}.starts().forEach(button=>button.click())`);
    await evaluate(`Promise.all(${preview}.stores().map(store=>store.perform("start")))`);
    assert.equal(await evaluate(`${preview}.stores().every(store=>store.lab === null)`), true, "a never-settling close cannot free capacity");
    assert.equal(await evaluate(`${preview}.handles.size`), 4);
    assert.equal(await evaluate(`[...${preview}.handles].filter(lab=>!lab.state().closed).length`), 2);
  }
  assert.equal(await evaluate(`${preview}.originalStores[1].lab === null && ${preview}.stalledStore.lab !== null && ${preview}.stalledOther.lab !== null`), true, "only unconfirmed adapters retain ownership");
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
  const workspace = 'document.querySelector("markata-k8s-workspace[data-part=map]")';
  const workspacePeer = 'document.querySelector("markata-k8s-workspace[data-part=editor]")';
  const workspaceTerminal = 'document.querySelector("markata-k8s-workspace[data-part=terminal]")';
  const workspaceTopology = 'document.querySelector("markata-k8s-topology")';
  const workspaceAction = 'document.querySelector("markata-k8s-action[data-operation=request]")';
  const applyReadyGate = await evaluate(`new Promise(resolve=>{
    const prototype=Object.getPrototypeOf(${workspace});
    let ready=false, settled=false, elapsed=null;
    const observedPods=()=>Array.from({length:2},(_,index)=>({metadata:{name:"web-"+index},status:{phase:"Running",conditions:[{type:"Ready",status:ready?"True":"False"}]}}));
    const deployment={metadata:{name:"web"},spec:{replicas:2},status:{readyReplicas:ready?2:0}};
    const lab={
      state:()=>({selectorApp:"web",ready,endpointSliceObserved:ready}),
      resourceSnapshot:type=>type==="pods"?observedPods():type==="deployments"?[{...deployment,status:{readyReplicas:ready?2:0}}]:type==="services"?[{metadata:{name:"web"},spec:{selector:{app:"web"}}}]:type==="endpointslices"?[{endpoints:Array.from({length:2},()=>({conditions:{ready}}))}]:[],
    };
    const started=performance.now();
    const waiting=prototype.waitForObserved.call({store:{lab,wait:${workspace}.store.wait.bind(${workspace}.store)}},{replicas:2,selector:"web"},[]).then(()=>{settled=true;elapsed=performance.now()-started});
    setTimeout(()=>{const settledBeforeReady=settled;ready=true;waiting.then(()=>resolve({settledBeforeReady,elapsed}))},250);
  })`);
  assert.equal(applyReadyGate.settledBeforeReady, false, "Apply waits while Running Pods and the Deployment still report zero Ready replicas");
  assert.ok(applyReadyGate.elapsed >= 200, `Apply settles only after Ready Pod and Deployment observations arrive: ${applyReadyGate.elapsed}ms`);
  const setWorkspaceAt = async (target, replicas, selector) => {
    const yaml = `apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: ${replicas}\n---\napiVersion: v1\nkind: Service\nmetadata:\n  name: web\nspec:\n  selector:\n    app: ${selector}`;
    await evaluate(`${target}.editor.value=${JSON.stringify(yaml)}; ${target}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  };
  const setWorkspace = (replicas, selector) => setWorkspaceAt(workspacePeer, replicas, selector);
  const initialWorkspaceYAML = await evaluate(`${workspacePeer}.editor.value`);
  assert.match(initialWorkspaceYAML, /metadata:\n  name: web\nspec:\n  replicas: 2/, "the editor starts with ordinary block-style Kubernetes YAML");
  await evaluate(`${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /Draft accepted for the fixed fixture\. Apply is still required\./, "the default block-style manifest passes the fixed admission parser");
  const commentedYAML = `# Fixed Deployment and Service documents\n${initialWorkspaceYAML.replace("  replicas: 2", "  replicas: 2 # desired workload size")}`;
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(commentedYAML)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.deepEqual(await evaluate(`[${workspacePeer}.draft.replicas,${workspacePeer}.draft.selector]`), [2, "web"], "full-line and inline YAML comments do not change the admitted config");
  assert.match(await evaluate(`${workspacePeer}.editor.value`), /replicas: 2 # desired workload size/, "rendering preserves comments in an admitted draft");
  const badIndentation = initialWorkspaceYAML.replace("  replicas: 2", "    replicas: 2");
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(badIndentation)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /Unsupported YAML/, "block-style input with invalid Kubernetes nesting is rejected");
  for (const scalar of ["2.0", "2e0", "+2", "02", "0x2"]) {
    const nonIntegerBlock = initialWorkspaceYAML.replace("  replicas: 2", `  replicas: ${scalar}`);
    await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(nonIntegerBlock)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
    assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /unsigned base-10 digits/, `block YAML rejects non-decimal integer scalar ${scalar}`);
  }
  const tabIndentation = initialWorkspaceYAML.replace("  replicas: 2", "\treplicas: 2");
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(tabIndentation)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /spaces, not tabs/, "tab indentation is rejected with an explicit fix");
  const previousFlowYAML = `apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\nspec: {replicas: 2}\n---\napiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {selector: {app: web}}`;
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(previousFlowYAML)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.deepEqual(await evaluate(`[${workspacePeer}.draft.replicas,${workspacePeer}.draft.selector]`), [2, "web"], "the previous fixed flow-map representation remains accepted");
  for (const scalar of ["2.0", "2e0", "+2", "02", "0x2"]) {
    const nonIntegerFlow = previousFlowYAML.replace("replicas: 2", `replicas: ${scalar}`);
    await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(nonIntegerFlow)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
    assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /unsigned base-10 digits/, `compact flow YAML rejects non-decimal integer scalar ${scalar}`);
  }
  const extraFieldYAML = initialWorkspaceYAML.replace("  replicas: 2", "  replicas: 2\n  template: {} ");
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(extraFieldYAML)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /Unsupported YAML/, "fields outside the admitted manifest envelope remain rejected");
  const extraDocumentYAML = `${initialWorkspaceYAML}\n---\napiVersion: v1\nkind: ConfigMap`;
  await evaluate(`${workspacePeer}.editor.value=${JSON.stringify(extraDocumentYAML)}; ${workspacePeer}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /Unsupported YAML/, "additional YAML documents remain rejected");
  await setWorkspace(2, "web");
  await evaluate(`${workspacePeer}.localDiagnostic=""; ${workspacePeer}.render()`);
  await evaluate(`${workspace}.querySelector('[data-op="start"]').click()`);
  await until(`${workspace}.store.requestAdmission().allowed && ${workspace}.store.pods.length === 2`);
  await evaluate(`(()=>{const store=${workspace}.store,generation=store.beginMutation();store.notify();return generation})()`);
  assert.equal(await evaluate(`${workspace}.store.requestAdmission().code`), "mutation-not-converged", "an unconfirmed current mutation generation keeps stale snapshots from enabling requests");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-op="request"]').disabled`), true, "request controls stay disabled until the current generation is confirmed");
  await evaluate(`(()=>{const store=${workspace}.store;store.confirmMutation(store.mutationGeneration);store.notify()})()`);
  await until(`${workspace}.store.requestAdmission().allowed`);
  await evaluate(`(()=>{const store=${workspace}.store;store.__confirmedWorkspaceConfig=store.workspaceApplied;store.workspaceApplied=Object.freeze({...store.workspaceApplied,selector:"missing"});store.notify()})()`);
  assert.equal(await evaluate(`${workspace}.store.requestAdmission().code`), "applied-config-convergence", "observed routing cannot authorize a request for a selector different from the applied workspace config");
  await evaluate(`(()=>{const store=${workspace}.store;store.workspaceApplied=store.__confirmedWorkspaceConfig;delete store.__confirmedWorkspaceConfig;store.notify()})()`);
  await until(`${workspace}.store.requestAdmission().allowed`);
  const hydratedWorkspaceDiagnostics = `Array.from(document.querySelectorAll("markata-k8s-workspace"))
    .filter(view => view instanceof customElements.get("markata-k8s-workspace"))
    .map(view => (view.dataset.part === "map" ? view.querySelector("[data-map-diagnostic]") : view.querySelector("[data-diagnostic]")).textContent)`;
  const hydratedWorkspaceText = `Array.from(document.querySelectorAll("markata-k8s-workspace"))
    .filter(view => view instanceof customElements.get("markata-k8s-workspace"))
    .map(view => view.textContent)`;
  const liveDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.equal(liveDiagnostics.length, 3, "the combined workspace and both independent fences are hydrated");
  assert.deepEqual(liveDiagnostics, [
    "Observed state is current.",
    "Cluster running. Draft and Apply state are shown above.",
    "Commands read the shared observed resource snapshots.",
  ], "map, editor, and terminal statuses describe their own shared-state role");
  assert.ok((await evaluate(hydratedWorkspaceText)).every(text => !/JavaScript is required/i.test(text)), "no upgraded workspace retains JavaScript-required fallback copy");
  await setWorkspace(6, "web");
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /Unsupported Deployment replicas/);
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').disabled`), true, "unsupported YAML cannot be applied");
  await setWorkspace(3, "missing");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').disabled`), true, "Apply admits one field per operation");
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-diagnostic]').textContent`), /one admitted field at a time/);
  assert.equal(await evaluate(`${workspacePeer}.dataset.part`), "editor", "the independently fenced YAML editor is its own visible component");
  assert.equal(await evaluate(`${workspaceTerminal}.dataset.part`), "terminal", "the independently fenced simulated kubectl panel is its own visible component");
  assert.equal(await evaluate(`${workspacePeer}.store === ${workspace}.store && ${workspaceTerminal}.store === ${workspace}.store`), true, "split workspace placements share one article-scoped store");
  assert.equal(await evaluate(`Boolean(${workspacePeer}.querySelector("[data-editor]") && ${workspacePeer}.querySelector(".k8s-workspace__map")===null && ${workspacePeer}.querySelector("[data-command-input]")===null)`), true, "the YAML fence contains its editor and no bundled map or terminal controls");
  assert.equal(await evaluate(`Boolean(${workspaceTerminal}.querySelector("[data-command-input]") && ${workspaceTerminal}.querySelector(".k8s-workspace__map")===null && ${workspaceTerminal}.querySelector("[data-editor]")===null)`), true, "the kubectl fence contains its terminal and no bundled map or editor controls");
  assert.equal(await evaluate(`Boolean(${workspace}.querySelector(".k8s-workspace__map") && ${workspace}.querySelector(".k8s-workspace__editor")===null && ${workspace}.querySelector("[data-command-input]")===null)`), true, "the map-only workspace placement has no editor or terminal controls in its markup");
  assert.equal(await evaluate(`Boolean(${workspace}.querySelector(".k8s-workspace__steps")===null && ${workspace}.querySelector(".k8s-workspace__static-note")===null)`), true, "map-only placement omits the all-in-one workflow rail and editor-only fixture caption");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-op="request"]').textContent.trim()`), "Send simulated request", "the map labels its request as simulated");
  assert.equal(await evaluate(`${workspaceTopology}.store === ${workspace}.store && ${workspaceAction}.store === ${workspace}.store`), true, "topology and separate action use the same article store");
  await setWorkspaceAt(workspacePeer, 3, "web");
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
        const request=${workspaceAction}.querySelector("button[data-operation=request]");
        window.__transitionEvidence.admission=store.requestAdmission();
        window.__transitionEvidence.disabled=request.disabled;
        window.__transitionEvidence.ariaDisabled=request.getAttribute("aria-disabled");
        request.click();
        clearTimeout(timeout);
        resolve({evidence:window.__transitionEvidence,requestPending:store.requestPending,lastAttempt:store.lastAttempt?.result||null});
      });
    });
  })()`);
  await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.replicas === 3 && !${workspace}.store.busy`);
  const transitionRequest = await evaluate("window.__transitionRequest");
  assert.equal(transitionRequest.timeout, undefined, "the intermediate request observer fired during real reconciliation");
  assert.equal(transitionRequest.evidence.busy, true, "the real scale mutation is still reconciling when the guard is checked");
  assert.equal(transitionRequest.evidence.operation, "apply");
  assert.ok(transitionRequest.evidence.readyPods < 3 || transitionRequest.evidence.endpoints !== 3, "the test captured a real intermediate Pod or EndpointSlice observation");
  assert.equal(transitionRequest.evidence.admission.allowed, false, "stale or incomplete snapshots cannot admit a request during Apply");
  assert.equal(transitionRequest.evidence.admission.code, "busy");
  assert.equal(transitionRequest.evidence.disabled, true, "the independent request button is disabled during Apply");
  assert.equal(transitionRequest.evidence.ariaDisabled, "true");
  assert.equal(transitionRequest.requestPending, false, "clicking the disabled action did not dispatch a request");
  assert.equal(transitionRequest.lastAttempt, null, "no request result is manufactured from intermediate snapshots");
  await until(`${workspace}.store.requestAdmission().allowed && !${workspace}.store.busy`);
  await evaluate(`${workspaceAction}.querySelector("button[data-operation=request]").click()`);
  await until(`${workspace}.store.lastAttempt?.result?.includes("HTTP 200")`);
  assert.match(await evaluate(`${workspace}.store.lastAttempt.result`), /HTTP 200/, "a request is admitted after current mutation evidence converges");
  const reconciledDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.ok(reconciledDiagnostics.every(text => !/JavaScript is required/i.test(text)), "live workspace diagnostics remain hydrated after Apply");
  assert.deepEqual(reconciledDiagnostics, [
    "Observed state is current.",
    "Cluster running. Draft and Apply state are shown above.",
    "Commands read the shared observed resource snapshots.",
  ], "split placements report observations and draft state without contradictory readiness wording");
  assert.ok((await evaluate(hydratedWorkspaceText)).every(text => !/JavaScript is required/i.test(text)), "hydrated workspace copy remains free of the static fallback diagnostic after reconciliation");
  assert.equal(await evaluate(`${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name').length`), 3, "separately placed topology observes the scaled Pods");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-config-state]').textContent`), "Applied · 3 replicas, selector app web.", "matching config values appear once with explicit draft/applied status");
  assert.equal(await evaluate(`${workspace}.querySelectorAll('.k8s-workspace__steps li').length`), 0, "map-only placement does not imply it contains editor and terminal stages");
  assert.equal(await evaluate(`${workspace}.querySelectorAll('[data-observed-pods] .k8s-workspace__pod-name').length`), 3, "workspace renders actual Pods as compact cards");
  assert.equal(await evaluate(`${workspace}.querySelector('[data-endpoint-count]').textContent`), "3 ready endpoints", "Service route displays actual EndpointSlice endpoint count");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-original]').closest('details').open`), false, "original fixture YAML stays collapsed beside the separately placed editor");
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-run]').closest("details").open=true; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  const listed = await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`);
  assert.equal(listed.split("\n").length, 5, `the command prompt, header, and three observed Pods appear in the transcript: ${JSON.stringify(listed)}`);
  assert.match(listed, /^\$ kubectl get pods\nNAME/, "the visible transcript identifies the simulated command that produced it");
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').hidden`), false, "kubectl output is visible at the independently placed terminal fence after a command runs");
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-label]').hidden`), false);
  const commandResources = ["deployments", "replicasets", "services", "endpointslices"];
  for (const resourceKind of commandResources) {
    await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value=${JSON.stringify(`kubectl get ${resourceKind}`)}; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
    const transcript = await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`);
    const snapshot = await evaluate(`${workspace}.store.lab.resourceSnapshot(${JSON.stringify(resourceKind)})`);
    assert.match(transcript, new RegExp(`^\\$ kubectl get ${resourceKind}\\n`), `${resourceKind} transcript identifies its simulated command`);
    for (const resource of snapshot) assert.ok(transcript.includes(resource.metadata.name), `${resourceKind} output contains observed resource ${resource.metadata.name}`);
  }
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value="kubectl get pods -o json"; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  const podJSON = JSON.parse(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`));
  const podSnapshot = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods")`);
  assert.equal(podJSON.kind, "PodList", "JSON formatting labels its list wrapper explicitly");
  assert.deepEqual(podJSON.items.map(pod => pod.metadata.uid), podSnapshot.map(pod => pod.metadata.uid), "JSON output contains the same observed Pod UIDs as the shared cluster snapshot");
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value="kubectl get pods -o yaml"; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  const podYAML = await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`);
  assert.match(podYAML, /^# Formatting envelope only; items are observed snapshots\.\n"apiVersion": "v1"\n"kind": "PodList"\n"items":\n  - "apiVersion":/);
  assert.ok(podSnapshot.every(pod => podYAML.includes(pod.metadata.uid)), "YAML output serializes the observed Pods");
  const podName = podSnapshot[0].metadata.name;
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value=${JSON.stringify(`kubectl describe pod ${podName}`)}; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  const described = await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`);
  assert.match(described, new RegExp(`^\\$ kubectl describe pod ${podName}\\nName: ${podName}`));
  assert.ok(described.includes(podSnapshot[0].metadata.uid), "describe reports the selected observed Pod UID");
  assert.ok(described.includes(`Node: ${podSnapshot[0].spec.nodeName}`), "describe reports the selected observed Pod node");
  assert.doesNotMatch(described, /Events:|Age:/, "describe does not invent event history or resource age");
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value="kubectl get pods -A"; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  assert.match(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`), /Unsupported simulated kubectl command/);
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value="kubectl get pods -o wide"; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  assert.match(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`), /Unsupported simulated kubectl command/);
  await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value="kubectl get pods"; ${workspaceTerminal}.querySelector('[data-command-run]').click()`);
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').textContent`), listed, "the independent kubectl fence reads the same observed Pod snapshots");
  assert.match(await evaluate(`${workspace}.querySelector('[data-resource-inspector]').textContent`), /\"kind\": \"Deployment\"/);
  await evaluate(`${workspace}.querySelector('[data-op="request"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result === "HTTP 200"`);
  assert.equal(await evaluate(`${workspace}.querySelector('[data-request-result]').textContent`), "HTTP 200", "the Service-local action reports its shared observed request result");
  await setWorkspace(4, "web");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').disabled`), false, "the enabled Apply action is visually available for a changed draft");
  assert.match(await evaluate(`${workspacePeer}.querySelector('[data-config-state]').textContent`), /Draft:/);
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
    await writeFile(new URL(`workspace-article-split-final8-${label}.png`, workspaceScreenshotDir), Buffer.from(fullArticle.data, "base64"));
    await evaluate(`${workspace}.scrollIntoView({behavior:"instant",block:"start"});new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
    assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), `workspace must not overflow at ${width}px`);
    const terminalLayout = await evaluate(`(()=>{const terminal=${workspaceTerminal}.querySelector('[data-command-output]'),style=getComputedStyle(terminal);return{whiteSpace:style.whiteSpace,overflowX:style.overflowX,scrollWidth:terminal.scrollWidth,clientWidth:terminal.clientWidth}})()`);
    assert.equal(terminalLayout.whiteSpace, width < 600 ? "pre-wrap" : "pre", `compact Pod output uses the expected wrapping mode at ${width}px`);
    assert.equal(terminalLayout.overflowX, "auto", `long terminal rows can be read by horizontal scrolling at ${width}px`);
    assert.ok(terminalLayout.scrollWidth <= terminalLayout.clientWidth + 1, `compact Pod output fits its responsive viewport at ${width}px`);
    const endpointLayout = await evaluate(`(()=>{const map=${workspace}.querySelector('.k8s-workspace__map'),container=map.querySelector('[data-endpoint-targets]'),style=getComputedStyle(container),pods=[...map.querySelectorAll('[data-observed-pods] .k8s-workspace__pod-name')].map(node=>node.textContent.trim()),targets=[...container.querySelectorAll('.k8s-workspace__endpoint')],names=targets.map(node=>node.textContent.trim());return{overflowX:style.overflowX,scrollWidth:container.scrollWidth,clientWidth:container.clientWidth,pods,names,pills:targets.map(node=>{const pill=getComputedStyle(node),box=node.getBoundingClientRect();return{whiteSpace:pill.whiteSpace,overflowWrap:pill.overflowWrap,scrollWidth:node.scrollWidth,clientWidth:node.clientWidth,width:box.width,text:node.textContent}})}})()`);
    assert.equal(endpointLayout.overflowX, "auto", `EndpointSlice targets remain accessible in a horizontal scroller at ${width}px`);
    assert.deepEqual(endpointLayout.names, endpointLayout.pods, `EndpointSlice targets use the same stable Pod order at ${width}px`);
    assert.ok(endpointLayout.pills.every(pill => pill.whiteSpace === "nowrap" && pill.overflowWrap === "normal" && pill.scrollWidth <= pill.clientWidth + 1), `endpoint identities stay intact on one line at ${width}px: ${JSON.stringify(endpointLayout.pills)}`);
    if (width < 600) {
      assert.ok(endpointLayout.scrollWidth > endpointLayout.clientWidth, `narrow EndpointSlice target list can be horizontally scrolled at ${width}px`);
      await evaluate(`${workspace}.querySelector('[data-endpoint-targets]').scrollLeft=9999`);
      const lastEndpointVisible = await evaluate(`(()=>{const container=${workspace}.querySelector('[data-endpoint-targets]'),last=container.lastElementChild,box=last.getBoundingClientRect(),parent=container.getBoundingClientRect();return container.scrollLeft>0&&box.right<=parent.right+1})()`);
      assert.equal(lastEndpointVisible, true, "horizontal scrolling exposes the complete endpoint identity at 390px");
      await evaluate(`${workspace}.querySelector('[data-endpoint-targets]').scrollLeft=0`);
    }
    const hintHidden = await evaluate(`${workspaceTerminal}.querySelector('[data-terminal-hint]').hidden`);
    assert.equal(hintHidden, terminalLayout.scrollWidth <= terminalLayout.clientWidth + 1, `horizontal-scroll guidance appears only when output overflows at ${width}px`);
    const background = await evaluate("getComputedStyle(document.body).backgroundColor");
    const channel = background.match(/[\d.]+/g).slice(0, 3).map(value => Number(value) / 255).map(value => value <= .04045 ? value / 12.92 : ((value + .055) / 1.055) ** 2.4);
    const luminance = .2126 * channel[0] + .7152 * channel[1] + .0722 * channel[2];
    assert.ok(mode === "light" ? luminance > .7 : luminance < .2, `${mode} workspace capture background luminance was ${luminance}`);
    const clip = await evaluate(`(()=>{const rect=${workspace}.getBoundingClientRect();return{x:0,y:window.scrollY+rect.top,width:document.documentElement.clientWidth,height:Math.ceil(rect.height)}})()`);
    const screenshot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...clip, scale: 1 } });
    await writeFile(new URL(`workspace-scale-split-final8-${label}.png`, workspaceScreenshotDir), Buffer.from(screenshot.data, "base64"));
  }
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  await evaluate(`(()=>{const root=document.documentElement;const palette=getComputedStyle(root).getPropertyValue("--palette-light").replace(/["']/g,"").trim();if(typeof window.markata?.paletteSwitcher?.setColorMode==="function")window.markata.paletteSwitcher.setColorMode("light");else{root.dataset.theme="light";root.classList.remove("dark");root.dataset.palette=palette}})()`);
  await until('document.documentElement.dataset.theme === "light"');
  assert.deepEqual(await evaluate("({width:innerWidth,height:innerHeight,deviceScaleFactor:devicePixelRatio})"), { width: 390, height: 844, deviceScaleFactor: 1 }, "focused mobile captures use a native 390×844 viewport at 1× scale");
  const mobileFenceLayout = await evaluate(`(()=>{
    const components=[...document.querySelectorAll("markata-k8s-workspace, markata-k8s-topology, markata-k8s-action")];
    return {
      codeChrome:document.querySelectorAll('.code-block[data-lang^="k8s-"]').length,
      components:components.map(component=>{
        const labels=[...component.querySelectorAll("h3, h4, summary, label > span, button")].map(element=>({element,box:element.getBoundingClientRect()})).filter(({element,box})=>element.textContent.trim()&&box.width>0&&box.height>0&&getComputedStyle(element).visibility!=="hidden");
        const overlaps=[];
        for(let i=0;i<labels.length;i++)for(let j=i+1;j<labels.length;j++){
          const a=labels[i],b=labels[j];
          if(a.element.contains(b.element)||b.element.contains(a.element))continue;
          if(Math.min(a.box.right,b.box.right)-Math.max(a.box.left,b.box.left)>1&&Math.min(a.box.bottom,b.box.bottom)-Math.max(a.box.top,b.box.top)>1)overlaps.push([a.element.textContent.trim(),b.element.textContent.trim()]);
        }
        return {kind:component.localName,part:component.dataset.part||null,hasCodeChrome:Boolean(component.closest(".code-block")||component.querySelector(".code-block__header")),labels:labels.length,overlaps};
      })
    };
  })()`);
  assert.equal(mobileFenceLayout.codeChrome, 0, "normalized Kubernetes fences have no code-block headers or traffic-light chrome");
  assert.deepEqual(mobileFenceLayout.components.map(({kind,part})=>[kind,part]), [
    ["markata-k8s-workspace", "map"], ["markata-k8s-topology", null],
    ["markata-k8s-workspace", "editor"], ["markata-k8s-workspace", "terminal"],
    ["markata-k8s-action", null],
  ], "all five Kubernetes fences render directly as their expected components");
  assert.ok(mobileFenceLayout.components.every(item=>!item.hasCodeChrome&&item.labels>0&&item.overlaps.length===0), `mobile Kubernetes labels and controls do not overlap or acquire code chrome: ${JSON.stringify(mobileFenceLayout.components)}`);
  await evaluate(`(()=>{const map=${workspace}.querySelector(".k8s-workspace__map"),first=map.getBoundingClientRect();window.scrollTo({top:window.scrollY+first.top,behavior:"instant"});return new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})()`);
  const mapEvidence = await evaluate(`(()=>{const map=${workspace}.querySelector(".k8s-workspace__map"),summary=${workspace}.querySelector("[data-observed-summary]"),container=map.querySelector("[data-endpoint-targets]"),rect=element=>{const box=element.getBoundingClientRect();return{top:box.top,bottom:box.bottom,left:box.left,right:box.right,width:box.width}},cards=["[data-deployment]","[data-replicaset]","[data-observed-pods]","[data-service]","[data-endpoints]"].map(selector=>{const element=map.querySelector(selector);return{selector,...rect(element),text:element.innerText}}),targets=[...container.querySelectorAll(".k8s-workspace__endpoint")].map(element=>({text:element.textContent.trim(),whiteSpace:getComputedStyle(element).whiteSpace,overflowWrap:getComputedStyle(element).overflowWrap,scrollWidth:element.scrollWidth,clientWidth:element.clientWidth,...rect(element)})),podNames=[...map.querySelectorAll("[data-observed-pods] .k8s-workspace__pod-name")].map(element=>element.textContent.trim());return{map:rect(map),summary:rect(summary),cards,targets,targetOverflowX:getComputedStyle(container).overflowX,targetScrollWidth:container.scrollWidth,targetClientWidth:container.clientWidth,podNames,podCount:${workspace}.querySelector("[data-pod-count]").textContent,request:${workspace}.querySelector("[data-request-result]").textContent,endpoints:${workspace}.querySelector("[data-endpoint-count]").textContent}})()`);
  assert.ok(mapEvidence.map.top >= -1 && mapEvidence.map.bottom <= 844, `the complete mobile resource map fits inside the native viewport within the browser's one-pixel scroll rounding: ${JSON.stringify(mapEvidence.map)}`);
  assert.ok(mapEvidence.summary.top >= 0 && mapEvidence.summary.bottom <= 844, `the observed-state caption fits below the mobile resource map: ${JSON.stringify(mapEvidence.summary)}`);
  assert.ok(mapEvidence.cards.every(card => card.top >= -1 && card.bottom <= 844), `each workload and routing card is visible in the map capture within the browser's one-pixel scroll rounding: ${JSON.stringify(mapEvidence.cards)}`);
  assert.equal(mapEvidence.cards.length, 5);
  assert.equal(mapEvidence.targets.length, 3, "all three observed EndpointSlice targets appear in the mobile map");
  assert.ok(mapEvidence.targets.every(target => target.top >= 0 && target.bottom <= 844), `each EndpointSlice target is inside the viewport: ${JSON.stringify(mapEvidence.targets)}`);
  assert.deepEqual(mapEvidence.targets.map(target => target.text), mapEvidence.podNames, "EndpointSlice targets follow the exact same stable order as the observed Pods");
  assert.equal(mapEvidence.targetOverflowX, "auto", "the mobile endpoint target list supports horizontal scrolling");
  assert.ok(mapEvidence.targetScrollWidth > mapEvidence.targetClientWidth, "the complete endpoint identities remain accessible in the narrow horizontal list");
  assert.ok(mapEvidence.targets.every(target => target.whiteSpace === "nowrap" && target.overflowWrap === "normal" && target.scrollWidth <= target.clientWidth + 1), `mobile EndpointSlice identities stay intact on one line: ${JSON.stringify(mapEvidence.targets)}`);
  assert.match(mapEvidence.podCount, /3 observed/);
  assert.equal(mapEvidence.request, "HTTP 200");
  assert.equal(mapEvidence.endpoints, "3 ready endpoints");
  assert.match(await evaluate(`${workspace}.querySelector('[data-observed-pods] button[data-op="delete"]').getAttribute("aria-label")`), /^Delete observed Pod /, "the destructive action is scoped to its observed Pod card");
  const mapCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const mapPNG = Buffer.from(mapCapture.data, "base64");
  assert.deepEqual([mapPNG.readUInt32BE(16), mapPNG.readUInt32BE(20)], [390, 844], "the live-map screenshot is exactly 390×844 pixels");
  await writeFile(new URL("workspace-mobile-map-split-final8-390x844.png", workspaceScreenshotDir), mapPNG);
  await evaluate(`${workspacePeer}.querySelector("[data-editor]").scrollIntoView({behavior:"instant",block:"center"});new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
  const splitEditorEvidence = await evaluate(`(()=>{const editor=${workspacePeer}.querySelector("[data-editor]"),apply=${workspacePeer}.querySelector('[data-op="apply"]');const field=editor.closest("label").getBoundingClientRect(),button=apply.getBoundingClientRect();return{fieldTop:field.top,fieldBottom:field.bottom,buttonTop:button.top,buttonBottom:button.bottom,editorVisible:getComputedStyle(editor).display!=="none",mapHidden:${workspacePeer}.querySelector(".k8s-workspace__map")===null,width:document.documentElement.scrollWidth,viewport:document.documentElement.clientWidth}})()`);
  assert.ok(splitEditorEvidence.fieldTop >= 0 && splitEditorEvidence.fieldBottom <= 844 && splitEditorEvidence.buttonTop >= 0 && splitEditorEvidence.buttonBottom <= 844, `the independently placed YAML editor and Apply control fit the mobile viewport: ${JSON.stringify(splitEditorEvidence)}`);
  assert.equal(splitEditorEvidence.editorVisible, true);
  assert.equal(splitEditorEvidence.mapHidden, true, "the editor fence does not render its bundled resource map");
  assert.ok(splitEditorEvidence.width <= splitEditorEvidence.viewport, "the independent editor fence has no mobile page overflow");
  const splitEditorCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const splitEditorPNG = Buffer.from(splitEditorCapture.data, "base64");
  assert.deepEqual([splitEditorPNG.readUInt32BE(16), splitEditorPNG.readUInt32BE(20)], [390, 844]);
  await writeFile(new URL("workspace-mobile-editor-split-final8-390x844.png", workspaceScreenshotDir), splitEditorPNG);
  await evaluate(`${workspaceTerminal}.querySelector("[data-command-input]").scrollIntoView({behavior:"instant",block:"center"});new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
  const splitTerminalEvidence = await evaluate(`(()=>{const input=${workspaceTerminal}.querySelector("[data-command-input]"),output=${workspaceTerminal}.querySelector("[data-command-output]");const inputRect=input.getBoundingClientRect(),outputRect=output.getBoundingClientRect();return{inputTop:inputRect.top,inputBottom:inputRect.bottom,outputTop:outputRect.top,outputBottom:outputRect.bottom,outputVisible:!output.hidden,terminalVisible:getComputedStyle(input).display!=="none",mapHidden:${workspaceTerminal}.querySelector(".k8s-workspace__map")===null,width:document.documentElement.scrollWidth,viewport:document.documentElement.clientWidth}})()`);
  assert.ok(splitTerminalEvidence.inputTop >= 0 && splitTerminalEvidence.inputBottom <= 844 && splitTerminalEvidence.outputTop >= 0 && splitTerminalEvidence.outputBottom <= 844, `the independent simulated terminal fits the mobile viewport: ${JSON.stringify(splitTerminalEvidence)}`);
  assert.equal(splitTerminalEvidence.outputVisible, true);
  assert.equal(splitTerminalEvidence.terminalVisible, true);
  assert.equal(splitTerminalEvidence.mapHidden, true, "the terminal fence does not render its bundled resource map");
  assert.ok(splitTerminalEvidence.width <= splitTerminalEvidence.viewport, "the independent terminal fence has no mobile page overflow");
  const splitTerminalCapture = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
  const splitTerminalPNG = Buffer.from(splitTerminalCapture.data, "base64");
  assert.deepEqual([splitTerminalPNG.readUInt32BE(16), splitTerminalPNG.readUInt32BE(20)], [390, 844]);
  await writeFile(new URL("workspace-mobile-terminal-split-final8-390x844.png", workspaceScreenshotDir), splitTerminalPNG);
  const terminalOutputFit = await evaluate(`(()=>{const terminal=${workspaceTerminal}.querySelector("[data-command-output]");return{scrollWidth:terminal.scrollWidth,clientWidth:terminal.clientWidth,hasName:terminal.textContent.includes("NAME"),hasReady:terminal.textContent.includes("READY"),hasStatus:terminal.textContent.includes("STATUS")}})()`);
  assert.ok(terminalOutputFit.scrollWidth <= terminalOutputFit.clientWidth + 1, `short Pod columns fit the narrow terminal while describe retains full UID and node details: ${JSON.stringify(terminalOutputFit)}`);
  assert.deepEqual([terminalOutputFit.hasName, terminalOutputFit.hasReady, terminalOutputFit.hasStatus], [true, true, true]);
  await command("Emulation.clearDeviceMetricsOverride");
  await setWorkspace(3, "web");
  const beforeDelete = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods").map(p=>p.metadata.uid)`);
  await evaluate(`(()=>{const button=${workspace}.querySelector('[data-observed-pods] button[data-op="delete"]');button.focus();button.click()})()`);
  assert.equal(await evaluate(`document.activeElement === ${workspace}.querySelector("[data-map-diagnostic]")`), true, "deleting a focused Pod hands keyboard focus to the shared live status before replacing the Pod card");
  await until(`${workspace}.store.lab.resourceSnapshot("pods").length === 3 && ${workspace}.store.lab.resourceSnapshot("pods").some(p=>!${JSON.stringify(beforeDelete)}.includes(p.metadata.uid)) && !${workspace}.store.busy`);
  assert.equal(await evaluate(`document.activeElement === ${workspace}.querySelector("[data-map-diagnostic]")`), true, "the live status keeps focus after the replacement Pod is observed");
  assert.equal(await evaluate(`${workspaceTopology}.querySelectorAll('.k8s-topology__pod-name').length`), 3, "topology continues to render the shared Pod set after deletion");
  await setWorkspace(3, "missing");
  await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "missing" && !${workspace}.store.busy`);
  assert.equal(await evaluate(`${workspace}.store.lab.resourceSnapshot("endpointslices").flatMap(s=>s.endpoints||[]).filter(e=>e.conditions?.ready!==false).length`), 0);
  await evaluate(`${workspaceAction}.querySelector('button[data-operation="request"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result.includes("ECONNREFUSED")`);
  assert.match(await evaluate(`${workspaceAction}.querySelector("output").textContent`), /ECONNREFUSED/);
  await setWorkspace(3, "web");
  await evaluate(`${workspacePeer}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "web" && !${workspace}.store.busy`);
  await evaluate(`${workspaceAction}.querySelector('button[data-operation="request"]').click()`);
  await until(`${workspace}.store.lastAttempt?.result === "HTTP 200"`);
  await evaluate(`${workspace}.querySelector('[data-op="reset"]').click()`);
  await until(`!${workspace}.store.lab && !${workspace}.store.busy`);
  assert.equal(await evaluate(`${workspace}.store.resourceSnapshots.pods`), undefined, "reset clears current resource observations");
  assert.equal(await evaluate(`${workspacePeer}.querySelector('[data-config-state]').textContent`), "Applied · 2 replicas, selector app web.", "reset updates the shared last-applied fixture at every placement");
  assert.equal(await evaluate(`${workspacePeer}.editor.value === ${workspacePeer}.workspaceYAML({replicas:2,selector:"web"})`), true, "reset restores the editor draft to the baseline YAML");
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-input]').value`), "", "reset clears the prior command input");
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-output]').hidden`), true, "reset hides output tied to the stopped cluster");
  assert.equal(await evaluate(`${workspaceTerminal}.querySelector('[data-command-label]').hidden`), true, "reset clears the stale observed-output label");
  assert.equal(await evaluate(`${workspace}.store.lastAttempt`), null, "reset clears the prior HTTP result");
  assert.equal(await evaluate(`${workspaceTopology}.querySelector('[data-topology-status]').textContent`), "Cluster reset. Start this cluster again to begin.", "the topology mirror reports a stopped baseline without a stale cluster error");
  assert.doesNotMatch(await evaluate(`${workspaceTopology}.querySelector('[data-topology-status]').textContent`), /Cluster error/);
  assert.deepEqual(await evaluate(`[${workspaceTopology}.querySelector('[data-phase]').textContent,${workspaceTopology}.querySelector('[data-phase]').dataset.state]`), ["Idle", "idle"], "the topology badge returns to its idle state instead of showing Error after reset");
  const resetDiagnostics = await evaluate(hydratedWorkspaceDiagnostics);
  assert.deepEqual(resetDiagnostics, [
    "Cluster stopped. No live observations.",
    "Cluster stopped. Start the cluster before Apply.",
    "Cluster stopped. No live observations.",
  ], "every split placement returns to its appropriate stopped baseline");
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
