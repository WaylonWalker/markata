import assert from "node:assert/strict";

// Run against the site produced by 'markata-go build', including its actual theme.
export async function checkArticle({ command, evaluate, until, requests, exceptions, origin, captureScreenshot, clickByKeyboard, clickByTouch }) {
  await command("Page.navigate", { url: origin + "/notes/" });
  await until("location.pathname === '/notes/' && document.readyState === 'complete'");
  assert.ok(!requests.some(url => url.includes("/assets/kubernetes-lab/")));
  // Read the delivered documents without executing their scripts.
  const fallback = await evaluate(`(async () => {
    const parse = async (path, type) => new DOMParser().parseFromString(await (await fetch(path)).text(), type);
    const html = await parse("/selector/", "text/html");
    const rss = await parse("/rss.xml", "application/xml");
    const atom = await parse("/atom.xml", "application/xml");
    const item = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/selector/"));
    const entry = Array.from(atom.querySelectorAll("entry")).find(x => x.querySelector("link").getAttribute("href").endsWith("/selector/"));
    return {
      article: html.querySelector(".post-content").textContent,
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
  await command("Page.navigate", { url: origin + "/selector/" });
  await until("document.querySelector('markata-k8s-view button')?.disabled === false");
  const views = 'document.querySelectorAll("markata-k8s-view")';
  const actions = 'document.querySelectorAll("markata-k8s-action button")';
  const counts = `Array.from(${views}, v => v.querySelector("[data-count]").textContent)`;
  const results = `Array.from(${views}, v => v.querySelector("[data-result]").textContent)`;
  const normalizeUnsent = values => values.map(value => value === "Not sent" ? "Unsent" : value);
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
  await until(`${results}[0].startsWith("Request failed")`);
  assert.equal(await evaluate(`${views}[0].querySelector("[data-result]").dataset.state`), "error");
  assert.equal(await evaluate(`${views}[0].querySelector("[data-last-success]").textContent`), "Unsent");
  assert.match(await evaluate(`${views}[0].querySelector("output").textContent`), /Request failed: forced request failure/);
  await evaluate(`${actions}[0].click()`);
  await until(`${results}[0].includes("ECONNREFUSED")`);
  const selectorResults = await evaluate(results);
  assert.ok(selectorResults[0].includes("ECONNREFUSED") && selectorResults[2].includes("ECONNREFUSED"));
  assert.ok(["Unsent", "Not sent"].includes(selectorResults[1]));

  await evaluate(`(async () => {
    for (const view of Array.from(${views}).reverse()) {
      view.scrollIntoView({ behavior: "instant" });
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    }
  })()`);
  assert.deepEqual(await evaluate(counts), ["0", "0", "0"]);
  const remountedSelectorResults = await evaluate(results);
  assert.ok(remountedSelectorResults[0].includes("ECONNREFUSED") && remountedSelectorResults[2].includes("ECONNREFUSED"));
  assert.ok(["Unsent", "Not sent"].includes(remountedSelectorResults[1]));

  // Remove both target views, then repair from the independently mounted action.
  await evaluate(`window.detached = Array.from(${views}).filter(v => v.dataset.cluster === "target").map(view => {
    const marker = document.createComment("view");
    view.replaceWith(marker);
    return [marker, view];
  }); ${actions}[1].click()`);
  await until(`!${actions}[0].disabled && ${actions}[1].disabled`);
  await evaluate("detached.forEach(([marker, view]) => marker.replaceWith(view.cloneNode(true)))");
  await until(`${counts}[0] === "2" && ${counts}[2] === "2"`);
  await until(`${actions}[1].closest("markata-k8s-action").store.busy === false`);
  assert.deepEqual(await evaluate(selectors), ["app: web", "app: missing", "app: web"]);
  const repairedSelectorState = await evaluate(`({results:${results}, stores:Array.from(${views}, view => ({busy:view.store.busy, selectorApp:view.store.lab?.state().selectorApp}))})`);
  const repairedSelectorResults = normalizeUnsent(repairedSelectorState.results);
  assert.ok(repairedSelectorResults[0].includes("ECONNREFUSED") && repairedSelectorResults[2].includes("ECONNREFUSED"), JSON.stringify(repairedSelectorState));
  assert.equal(repairedSelectorResults[1], "Unsent");
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-last-success]").textContent,${views}[2].querySelector("[data-last-success]").textContent]`), ["HTTP 200", "HTTP 200"]);
  await evaluate(`(()=>{
    const lab=${views}[0].store.lab;
    const request=lab.request.bind(lab);
    lab.request=async()=>{lab.request=request;throw new Error("forced retry failure")};
  })()`);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0].startsWith("Request failed")`);
  assert.deepEqual(await evaluate(`[${views}[0].querySelector("[data-result]").dataset.state,${views}[0].querySelector("[data-last-success]").textContent]`), ["error", "HTTP 200"]);
  await evaluate(`${actions}[2].click()`);
  await until(`${results}[0] === "HTTP 200"`);
  await evaluate(`${views}[0].scrollIntoView(); ${views}[2].scrollIntoView()`);
  assert.deepEqual(normalizeUnsent(await evaluate(results)), ["HTTP 200", "Unsent", "HTTP 200"]);
  assert.deepEqual(await evaluate(counts), ["2", "0", "2"]);
  assert.deepEqual(exceptions, []);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 1);
  const offsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(offsite, []);
  console.log("Article passed: refused → HTTP 200, ready endpoints 2 / 0 / 2 after remount, one engine load, zero off-site requests.");

  await command("Page.navigate", { url: origin + "/postmortem/" });
  await until("location.pathname === '/postmortem/' && document.readyState === 'complete'");
  const postmortemFallback = await evaluate('(async () => { const parse = async (path, type) => new DOMParser().parseFromString(await (await fetch(path)).text(), type); const html = await parse("/postmortem/", "text/html"); const rss = await parse("/rss.xml", "application/xml"); const atom = await parse("/atom.xml", "application/xml"); const item = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/postmortem/")); const entry = Array.from(atom.querySelectorAll("entry")).find(x => x.querySelector("link").getAttribute("href").endsWith("/postmortem/")); return { article: html.querySelector(".post-content").textContent, rss: item.querySelector("description").textContent, atom: entry.querySelector("content").textContent }; })()');
  assert.match(postmortemFallback.article, /Training exercise, not a historical incident/);
  assert.match(postmortemFallback.article, /does not show a real Deployment rollout, readiness probe/);
  assert.match(postmortemFallback.rss, /constructed SRE exercise/);
  assert.doesNotMatch(postmortemFallback.rss, /<button|<script|engine\.mjs|apiVersion:/);
  assert.match(postmortemFallback.atom, /Training exercise, not a historical incident/);
  assert.match(postmortemFallback.atom, /ECONNREFUSED/);
  assert.match(postmortemFallback.atom, /Repair Service selector/);
  assert.doesNotMatch(postmortemFallback.atom, /<button|<script|engine\.mjs|apiVersion:/);
  assert.doesNotMatch(postmortemFallback.article, /<button|<script|engine\.mjs/);
  await command("Page.navigate", { url: origin + "/postmortem/" });
  await until("document.querySelector('markata-k8s-view button')?.disabled === false");
  const postmortemViews = 'document.querySelectorAll("markata-k8s-view")';
  const postmortemActions = 'document.querySelectorAll("markata-k8s-action button")';
  const postmortemCounts = 'Array.from(' + postmortemViews + ', v => v.querySelector("[data-count]").textContent)';
  const postmortemResults = 'Array.from(' + postmortemViews + ', v => v.querySelector("[data-result]").textContent)';
  const postmortemSelectors = 'Array.from(' + postmortemViews + ', v => v.querySelector("[data-selector]").textContent)';
  assert.equal(await evaluate(postmortemViews + ".length"), 3);
  assert.equal(await evaluate(postmortemActions + ".length"), 4);
  await clickByKeyboard('markata-k8s-view[data-cluster="incident"] button');
  await until(postmortemCounts + '[0] === "0"', 5000);
  await clickByKeyboard('markata-k8s-view[data-cluster="control"] button');
  await until(postmortemCounts + '[1] === "2"');
  await until('!' + postmortemActions + '[0].disabled && !' + postmortemActions + '[1].disabled && ' + postmortemCounts + '[0] === "0" && ' + postmortemCounts + '[1] === "2"');
  await clickByTouch('markata-k8s-action[data-cluster="incident"][data-operation="request"] button');
  await clickByKeyboard('markata-k8s-action[data-cluster="control"][data-operation="request"] button');
  await until(postmortemResults + '[0].includes("ECONNREFUSED") && ' + postmortemResults + '[1] === "HTTP 200"');
  assert.deepEqual(await evaluate(postmortemCounts), ["0", "2", "0"]);
  const initialPostmortemResults = await evaluate(postmortemResults);
  assert.ok(initialPostmortemResults[0].includes("ECONNREFUSED") && initialPostmortemResults[2].includes("ECONNREFUSED"));
  assert.equal(initialPostmortemResults[1], "HTTP 200");
  if (captureScreenshot) {
    for (const colorScheme of ["light", "dark"]) {
      for (const [device, width, height, mobile] of [["desktop", 1440, 1000, false], ["mobile", 390, 844, true]]) {
        await evaluate(postmortemViews + '[0].scrollIntoView({ block: "center", behavior: "instant" })');
        await captureScreenshot("postmortem-" + device + "-" + colorScheme + ".png", { width, height, mobile, colorScheme });
      }
    }
  }
  await clickByTouch('markata-k8s-action[data-cluster="incident"][data-operation="repair-selector"] button');
  await until(postmortemCounts + '[0] === "2" && ' + postmortemCounts + '[2] === "2"');
  await until('document.querySelector("markata-k8s-view[data-cluster=incident]").store.busy === false');
  assert.deepEqual(await evaluate(postmortemSelectors), ["app: web", "app: web", "app: web"]);
  const repairedPostmortemResults = normalizeUnsent(await evaluate(postmortemResults));
  assert.ok(repairedPostmortemResults[0].includes("ECONNREFUSED") && repairedPostmortemResults[2].includes("ECONNREFUSED"));
  assert.equal(repairedPostmortemResults[1], "HTTP 200");
  await until('!' + postmortemActions + '[3].disabled');
  await clickByKeyboard('markata-k8s-action[data-cluster="incident"][data-operation="request"]:last-of-type button');
  await until(postmortemResults + '[0] === "HTTP 200"', 3000);
  assert.deepEqual(await evaluate(postmortemCounts), ["2", "2", "2"]);
  assert.deepEqual(normalizeUnsent(await evaluate(postmortemResults)), ["HTTP 200", "HTTP 200", "HTTP 200"]);
  await command("Page.reload", { ignoreCache: true });
  await until('document.readyState === "complete" && ' + postmortemViews + '.length === 3 && document.querySelector("markata-k8s-view button")?.disabled === false');
  assert.deepEqual(await evaluate(postmortemCounts), ["—", "—", "—"]);
  assert.deepEqual(normalizeUnsent(await evaluate(postmortemResults)), ["Unsent", "Unsent", "Unsent"]);
  assert.deepEqual(await evaluate(postmortemSelectors), ["app: missing", "app: web", "app: missing"]);
  assert.deepEqual(exceptions, []);
  const postmortemOffsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(postmortemOffsite, []);
  console.log("Postmortem passed: keyboard and touch actions, RSS/Atom fallback, same request recovery, 2/2/2 endpoints, reload reset, and zero off-site requests.");
}
