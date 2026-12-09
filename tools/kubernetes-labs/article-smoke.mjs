import assert from "node:assert/strict";

// Run against the site produced by 'markata-go build', including its actual theme.
export async function checkArticle({ command, evaluate, until, requests, exceptions, origin }) {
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
      article: html.querySelector(".post-content, .e-content").textContent,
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
  assert.deepEqual(exceptions, []);
  assert.equal(requests.filter(url => url.endsWith("/engine.mjs")).length, 1);
  const offsite = requests.filter(url => /^https?:/.test(url) && !url.startsWith(origin + "/"));
  assert.deepEqual(offsite, []);
  console.log("Article passed: refused → HTTP 200, ready endpoints 2 / 0 / 2 after remount, one engine load, zero off-site requests.");
}
