import assert from "node:assert/strict";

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
    const rss = await parse("/rss.xml", "application/xml");
    const atom = await parse("/atom.xml", "application/xml");
    const item = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/selector/"));
    const entry = Array.from(atom.querySelectorAll("entry")).find(x => x.querySelector("link").getAttribute("href").endsWith("/selector/"));
    return {
      article: html.querySelector(".post-content").textContent,
      topologyArticle: topology.querySelector(".post-content").textContent,
      topologyInteractiveButtons: topology.querySelectorAll('markata-k8s-topology button[data-operation]').length,
      topologyStaticStart: topology.querySelector('markata-k8s-topology [data-control="Start cluster"]')?.textContent,
      topologyStaticReason: topology.querySelector("markata-k8s-topology [data-reason]")?.textContent,
      topologyStaticPhase: topology.querySelector("markata-k8s-topology [data-phase]")?.dataset.state,
      topologyStaticIncidentRoute: Array.from(topology.querySelectorAll("markata-k8s-topology [data-route]"))[1]?.textContent,
      topologyLoadsEngineDirectly: Boolean(topology.querySelector('script[src*="engine.mjs"]')),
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
  await until(`!${actions}[0].disabled && ${counts}[1] === "0"`);
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced request failure")};
  })()`);
  await evaluate(`${actions}[0].click()`);
  await until(`${results}[0] === "Request failed"`);
  assert.equal(await evaluate(`${views}[0].querySelector("[data-result]").dataset.state`), "error");
  assert.equal(await evaluate(`${views}[0].querySelector("[data-last-success]").textContent`), "Unsent");
  assert.match(await evaluate(`${views}[0].querySelector("output").textContent`), /Request failed: forced request failure/);
  await evaluate(`${actions}[0].click()`);
  await until(`${results}[0] === "ECONNREFUSED"`);
  assert.deepEqual(await evaluate(results), ["ECONNREFUSED", "Unsent", "ECONNREFUSED"]);

  await evaluate(`(async () => {
    for (const view of Array.from(${views}).reverse()) {
      view.scrollIntoView({ behavior: "instant" });
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    }
  })()`);
  assert.deepEqual(await evaluate(counts), ["0", "0", "0"]);
  assert.deepEqual(await evaluate(results), ["ECONNREFUSED", "Unsent", "ECONNREFUSED"]);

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
  assert.deepEqual(await evaluate(results), ["Unsent", "Unsent", "Unsent"]);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-last-success]").textContent,${views}[2].querySelector("[data-last-success]").textContent]`), ["HTTP 200", "HTTP 200"]);
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced retry failure")};
  })()`);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "Request failed"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-result]").dataset.state,${views}[0].querySelector("[data-last-success]").textContent]`), ["error", "HTTP 200"]);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  await evaluate(`${views}[0].scrollIntoView(); ${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(results), ["HTTP 200", "Unsent", "HTTP 200"]);
  assert.deepEqual(await evaluate(counts), ["2", "0", "2"]);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 1);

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
  await evaluate(`${incidentAction}.store.lab.setBroken(false)`);
  await until(`${topologyCounts}[1].startsWith("2 ready endpoints") && ${topologyViews}[1].store.lab.state().selectorApp === "web"`);
  await evaluate(`${standaloneIncident}.querySelector("button").click()`);
  await until(`${topologyResults}[1].includes("HTTP 200")`);
  assert.equal(await evaluate(`${topologyViews}[1].querySelector("[data-last-success]").textContent`), "HTTP 200");
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "the mobile topology must not overflow horizontally");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }, { name: "prefers-reduced-motion", value: "reduce" }] });
  assert.ok(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), "dark reduced-motion layout must remain within the mobile viewport");
  await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "light" }, { name: "prefers-reduced-motion", value: "no-preference" }] });
  await command("Emulation.clearDeviceMetricsOverride");

  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 2);
  const externalRequests = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(externalRequests, []);
  assert.deepEqual(exceptions, []);
  const offsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(offsite, []);
  console.log("Article passed: selector views remount with shared state; topology compares independent clusters, repairs to 2 endpoints, shares HTTP 200 with k8s-view, fits mobile, and makes zero off-site requests.");
}
