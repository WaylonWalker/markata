import assert from "node:assert/strict";

export async function checkEmbedding({ command, evaluate, until, requests, origin }) {
  const navigate = async () => {
    await command("Page.navigate", { url: origin + "/notes/" });
    await until("location.pathname === '/notes/' && document.readyState === 'complete'");
  };
  const mount = `(()=>{
    const component=(name)=>'<markata-k8s-view data-cluster="'+name+'" data-fixture="selector-match" data-engine-url="https://invalid.example/engine.mjs"><span data-control="Start cluster"></span><span data-reason></span><span data-selector></span><span data-count></span><span data-result></span><span data-last-success></span><output></output></markata-k8s-view>';
    window.labMarkup=component("a")+component("b")+component("c");
    const host=document.createElement("section");
    host.id="embedding-host";
    host.innerHTML='<div data-markata-k8s-scope id="scope-a">'+labMarkup+'</div><div data-markata-k8s-scope id="scope-b">'+labMarkup+'</div>';
    document.body.append(host);
    window.scopes=[document.querySelector("#scope-a"),document.querySelector("#scope-b")];
  })()`;
  const fakeEngine = `(()=>{
    window.opened=0; window.subscribers=0; window.closedCount=0;
    globalThis.markataKubernetesEngine={version:1,openLab(){
      opened++;
      const subscribe=()=>{subscribers++;let active=true;return ()=>{if(active){active=false;subscribers--}}};
      return {ready:Promise.resolve(),close:async()=>{closedCount++},
        state:()=>({ready:true,endpointSliceObserved:true,endpointCount:0,selectorApp:"web"}),
        nodeNames:()=>[],resourceSnapshot:()=>[],subscribeProbeResults:subscribe,
        subscribeResourceChanges:subscribe,waitForConvergence:async()=>{}};
    }};
  })()`;

  await navigate();
  const firstRequest = requests.length;
  await evaluate(fakeEngine);
  await evaluate(`import("/assets/kubernetes-lab/article.mjs?embedding-global")`);
  await evaluate(mount);
  assert.equal(await evaluate("scopes[0].firstElementChild.store === scopes[1].firstElementChild.store"), false);
  await evaluate(`Promise.all(scopes.flatMap(root=>[...root.children].map(view=>view.store.perform("start"))))`);
  assert.equal(await evaluate("opened"), 4, "two scopes each own two adapters, not two per document");
  assert.ok(!requests.slice(firstRequest).some(url => url.includes("engine.mjs")), "compatible global avoids every engine fetch");
  await evaluate(`window.registry=markataKubernetesLabs;window.constructorBefore=customElements.get("markata-k8s-view");import("/assets/kubernetes-lab/article.mjs?embedding-again")`);
  assert.equal(await evaluate("registry === markataKubernetesLabs && constructorBefore === customElements.get('markata-k8s-view')"), true);
  await assert.rejects(evaluate("markataKubernetesLabs.dispose(document.querySelector('#embedding-host'))"), /TypeError/);
  assert.equal(await evaluate("closedCount"), 0, "non-root disposal never recurses");

  for (let replacement = 0; replacement < 4; replacement++) {
    await evaluate(`(async()=>{
      window.retired=[...scopes[0].children];
      window.timerWait=retired[0].store.wait(60000);
      const first=markataKubernetesLabs.dispose(scopes[0]);
      if(first!==markataKubernetesLabs.dispose(scopes[0]))throw Error("disposal promise changed");
      if(retired.some(view=>!view.store.closed||view.store.views.size||view.store.waits.size))throw Error("not synchronously retired");
      await first;await timerWait;
      scopes[0].innerHTML=labMarkup;
      await Promise.all([...scopes[0].children].map(view=>view.store.perform("start")));
    })()`);
    assert.equal(await evaluate("scopes[0].firstElementChild.store.timeline.length"), 0, "replacement has no old history");
    const listeners = await command("Runtime.evaluate", {
      expression: "retired.map(view=>getEventListeners(view.querySelector('button')).click?.length||0)",
      includeCommandLineAPI: true, returnByValue: true,
    });
    assert.deepEqual(listeners.result.value, [0, 0, 0], "attached retired controls have no click listeners");
    assert.equal(await evaluate("subscribers"), 8, "replacement does not accumulate subscriptions");
  }
  await evaluate(`scopes[0].remove();Promise.all(scopes.map(root=>markataKubernetesLabs.dispose(root)))`);
  assert.equal(await evaluate("subscribers"), 0, "detached and attached roots both detach subscribers");
  await evaluate("Promise.all(scopes.map(root=>markataKubernetesLabs.dispose(root)))");

  await navigate();
  await evaluate(`globalThis.markataKubernetesEngine={version:2,openLab(){throw Error("private detail")}};import("/assets/kubernetes-lab/article.mjs?embedding-invalid")`);
  await evaluate(mount);
  const invalidStart = requests.length;
  await evaluate("scopes[0].firstElementChild.store.perform('start')");
  assert.match(await evaluate("scopes[0].firstElementChild.textContent"), /Unable to initialize/);
  assert.ok(!requests.slice(invalidStart).some(url => url.includes("engine.mjs")), "invalid global never falls through to import");

  await navigate();
  await command("Network.setCacheDisabled", { cacheDisabled: true });
  await command("Network.setBlockedURLs", { urls: ["*/engine.mjs"] });
  await evaluate(`import("/assets/kubernetes-lab/article.mjs?embedding-failed-import")`);
  await evaluate(mount);
  await evaluate("scopes[0].firstElementChild.store.perform('start')");
  assert.match(await evaluate("scopes[0].firstElementChild.textContent"), /Unable to initialize/);
  await command("Network.setBlockedURLs", { urls: [] });

  await navigate();
  await evaluate(`import("/assets/kubernetes-lab/article.mjs?embedding-relative")`);
  await evaluate(mount);
  const relativeStart = requests.length;
  await evaluate("scopes[0].firstElementChild.store.perform('start')");
  assert.equal(await evaluate("scopes[0].firstElementChild.store.startConverged"), true);
  assert.deepEqual(requests.slice(relativeStart).filter(url => url.includes("engine.mjs")), [origin + "/assets/kubernetes-lab/engine.mjs"]);
  await evaluate("Promise.all(scopes.map(root=>markataKubernetesLabs.dispose(root)))");
  assert.ok(!requests.some(url => url.includes("invalid.example")), "authored engine URLs are ignored");
}
