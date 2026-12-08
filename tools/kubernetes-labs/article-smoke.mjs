import assert from "node:assert/strict";

// Run against the site produced by 'markata-go build', including its actual theme.
export async function checkArticle({ command, evaluate, until, requests, exceptions, origin, captureScreenshot }) {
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
  const selectors = `Array.from(${views}, v => v.querySelector("[data-selector]").textContent)`;
  await evaluate(`${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(counts), ["—", "—", "—"]);
  assert.ok(!requests.some(url => url.endsWith("/engine.mjs")));

  await evaluate(`${views}[0].querySelector("button").click(); ${views}[1].querySelector("button").click()`);
  await until(`!${actions}[0].disabled && ${counts}[1] === "0"`);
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

  // Remove both rollout views, then repair from the independently mounted action.
  await evaluate(`window.detached = Array.from(${views}).filter(v => v.dataset.cluster === "rollout").map(view => {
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
  await evaluate(`${views}[0].scrollIntoView(); ${views}[2].scrollIntoView()`);
  assert.deepEqual(await evaluate(results), ["HTTP 200", "Unsent", "HTTP 200"]);
  assert.deepEqual(await evaluate(counts), ["2", "0", "2"]);
  assert.deepEqual(exceptions, []);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 1);
  const offsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(offsite, []);
  console.log("Article passed: refused → HTTP 200, ready endpoints 2 / 0 / 2 after remount, one engine load, zero off-site requests.");

  await command("Page.navigate", { url: origin + "/postmortem/" });
  await until("location.pathname === '/postmortem/' && document.readyState === 'complete'");
  const postmortemFallback = await evaluate(`(async () => {
    const parse = async (path, type) => new DOMParser().parseFromString(await (await fetch(path)).text(), type);
    const html = await parse("/postmortem/", "text/html");
    const rss = await parse("/rss.xml", "application/xml");
    const item = Array.from(rss.querySelectorAll("item")).find(x => x.querySelector("link").textContent.endsWith("/postmortem/"));
    return { article: html.querySelector(".post-content").textContent, feed: item.querySelector("description").textContent };
  })()`);
  assert.match(postmortemFallback.article, /Training exercise, not a historical incident/);
  assert.match(postmortemFallback.article, /does not show a real Deployment rollout, readiness probe/);
  assert.match(postmortemFallback.feed, /constructed SRE exercise/);
  assert.doesNotMatch(postmortemFallback.feed, /<button|<script|engine\.mjs/);

  await command("Page.navigate", { url: origin + "/postmortem/" });
  await until("document.querySelector('markata-k8s-view button')?.disabled === false");
  const postmortemViews = 'document.querySelectorAll("markata-k8s-view")';
  const postmortemActions = 'document.querySelectorAll("markata-k8s-action button")';
  const postmortemCounts = `Array.from(${postmortemViews}, v => v.querySelector("[data-count]").textContent)`;
  const postmortemResults = `Array.from(${postmortemViews}, v => v.querySelector("[data-result]").textContent)`;
  const postmortemSelectors = `Array.from(${postmortemViews}, v => v.querySelector("[data-selector]").textContent)`;
  const captureLabState = async name => {
    if (!captureScreenshot) return;
    await evaluate(`${postmortemViews}[0].scrollIntoView({ block: "center" })`);
    await captureScreenshot(`postmortem-${name}-desktop.png`, { width: 1440, height: 1000, mobile: false });
    await evaluate(`${postmortemViews}[0].scrollIntoView({ block: "center" })`);
    await captureScreenshot(`postmortem-${name}-mobile.png`, { width: 390, height: 844, mobile: true });
  };
  assert.deepEqual(await evaluate(`${postmortemViews}.length`), 3);
  assert.deepEqual(await evaluate(`${postmortemActions}.length`), 4);
  await evaluate(`${postmortemViews}[0].querySelector("button").click(); ${postmortemViews}[1].querySelector("button").click()`);
  await until(`!${postmortemActions}[0].disabled && !${postmortemActions}[1].disabled && ${postmortemCounts}[0] === "0" && ${postmortemCounts}[1] === "2"`);
  await evaluate(`${postmortemActions}[0].click(); ${postmortemActions}[1].click()`);
  await until(`${postmortemResults}[0] === "ECONNREFUSED" && ${postmortemResults}[1] === "HTTP 200"`);
  assert.deepEqual(await evaluate(postmortemCounts), ["0", "2", "0"]);
  assert.deepEqual(await evaluate(postmortemResults), ["ECONNREFUSED", "HTTP 200", "ECONNREFUSED"]);
  await captureLabState("failure");

  await evaluate(`${postmortemActions}[2].click()`);
  await until(`${postmortemCounts}[0] === "2" && ${postmortemCounts}[2] === "2"`);
  assert.deepEqual(await evaluate(postmortemSelectors), ["app: web", "app: web", "app: web"]);
  assert.deepEqual(await evaluate(postmortemResults), ["Unsent", "HTTP 200", "Unsent"]);
  await until(`!${postmortemActions}[3].disabled`);
  await evaluate(`${postmortemActions}[3].click()`);
  await until(`${postmortemResults}[0] === "HTTP 200"`);
  assert.deepEqual(await evaluate(postmortemCounts), ["2", "2", "2"]);
  assert.deepEqual(await evaluate(postmortemResults), ["HTTP 200", "HTTP 200", "HTTP 200"]);
  await captureLabState("recovered");
  await command("Page.reload", { ignoreCache: true });
  await until(`document.readyState === "complete" && ${postmortemViews}.length === 3 && ${postmortemViews}[0].querySelector("button")?.disabled === false`);
  assert.deepEqual(await evaluate(postmortemCounts), ["—", "—", "—"]);
  assert.deepEqual(await evaluate(postmortemResults), ["Unsent", "Unsent", "Unsent"]);
  assert.deepEqual(await evaluate(postmortemSelectors), ["app: missing", "app: web", "app: missing"]);
  assert.deepEqual(exceptions, []);
  const allOffsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(allOffsite, []);
  console.log("Postmortem passed: same request returned ECONNREFUSED / HTTP 200, repair converged at 2 / 2 / 2 endpoints, reload reset both fixtures, zero off-site requests.");
}
