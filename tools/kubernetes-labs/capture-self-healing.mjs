import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdir, readFile, stat, writeFile } from "node:fs/promises";
import { extname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("./article/output/", import.meta.url));
const out = fileURLToPath(new URL("./article/screenshots/", import.meta.url));
await mkdir(out, { recursive: true });
const mime = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".woff2": "font/woff2", ".png": "image/png", ".svg": "image/svg+xml" };
const server = createServer(async (request, response) => {
  try {
    const path = resolve(root, `.${new URL(request.url, "http://localhost").pathname}`);
    const file = (await stat(path)).isDirectory() ? join(path, "index.html") : path;
    if (!file.startsWith(`${resolve(root)}/`)) throw new Error("invalid path");
    response.writeHead(200, { "content-type": mime[extname(file)] || "application/octet-stream" });
    response.end(await readFile(file));
  } catch { response.writeHead(404); response.end("Not found"); }
});
await new Promise(resolveListen => server.listen(0, "127.0.0.1", resolveListen));
const profile = await import("node:fs/promises").then(fs => fs.mkdtemp(join("/tmp", "self-healing-")));
const browser = spawn(process.env.CHROMIUM_BIN || "chromium", ["--headless=new", "--no-sandbox", "--disable-gpu", "--no-proxy-server", "--window-size=1440,1100", `--user-data-dir=${profile}`, "--remote-debugging-port=0", "about:blank"], { stdio: "ignore" });
let socket;
const sleep = ms => new Promise(resolveSleep => setTimeout(resolveSleep, ms));
const frames = [];
try {
  const endpoint = join(profile, "DevToolsActivePort"); let port;
  for (let i=0; i<100 && !port; i++) { try { [port] = (await readFile(endpoint,"utf8")).trim().split("\n"); } catch { await sleep(100); } }
  const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, {method:"PUT"})).json();
  socket = new WebSocket(target.webSocketDebuggerUrl); await new Promise((ok,fail)=>{socket.onopen=ok;socket.onerror=fail;});
  let id=0; const pending=new Map(); socket.onmessage=e=>{const m=JSON.parse(e.data);if(m.id&&pending.has(m.id)){pending.get(m.id)(m);pending.delete(m.id);}};
  const cmd=(method,params={})=>new Promise((ok,fail)=>{const n=++id;pending.set(n,m=>m.error?fail(new Error(JSON.stringify(m.error))):ok(m.result));socket.send(JSON.stringify({id:n,method,params}));});
  const evaluate=async expression=>{const r=await cmd("Runtime.evaluate",{expression,awaitPromise:true,returnByValue:true});if(r.exceptionDetails)throw new Error(r.exceptionDetails.text);return r.result.value;};
  const until=async expression=>{for(let i=0;i<300;i++){if(await evaluate(expression))return;await sleep(100);}throw new Error(`timeout: ${expression}`);};
  await cmd("Page.enable"); await cmd("Runtime.enable");
  const setTheme=async mode=>{await cmd("Emulation.setEmulatedMedia",{features:[{name:"prefers-color-scheme",value:mode},{name:"prefers-reduced-motion",value:"reduce"}]});await evaluate(`(()=>{const r=document.documentElement;const token=${JSON.stringify(mode==="light"?"--palette-light":"--palette-dark")};const p=getComputedStyle(r).getPropertyValue(token).replace(/["']/g,'').trim();if(window.markata?.paletteSwitcher?.setColorMode)window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});else{r.dataset.theme=${JSON.stringify(mode)};r.classList.toggle('dark',${JSON.stringify(mode)}==='dark');r.dataset.palette=p}})()`);await until(`document.documentElement.dataset.theme===${JSON.stringify(mode)}`)};
  const capture=async (view,mode,state)=>{await setTheme(mode);await evaluate(`${h}.querySelector('details.k8s-workspace__inspector').open=${JSON.stringify(state!=="initial")};document.querySelectorAll('.article-progress').forEach(e=>e.style.display='none')`);await sleep(250);const size=await evaluate("({width:innerWidth,height:document.documentElement.scrollHeight})");const shot=await cmd("Page.captureScreenshot",{format:"png",captureBeyondViewport:true,clip:{x:0,y:0,width:size.width,height:size.height,scale:1}});await writeFile(join(out,`self-healing-${state}-${view}-${mode}.png`),Buffer.from(shot.data,"base64"));};
  const captureUID = async (view, mode, state, uid) => {
    await cmd("Emulation.setDeviceMetricsOverride", {
      width: view === "desktop" ? 1440 : 390, height: 900, deviceScaleFactor: 1, mobile: view === "mobile",
    });
    await setTheme(mode);
    await evaluate(`${h}.querySelector('details.k8s-workspace__inspector').open=true;document.querySelectorAll('.article-progress').forEach(e=>e.style.display='none');document.querySelectorAll('[data-resource-inspector] pre,[data-resource-inspector] code').forEach(e=>{e.style.whiteSpace='pre-wrap';e.style.overflowWrap='anywhere';e.style.maxWidth='calc(100vw - 32px)'})`);
    const located = await evaluate(`(()=>{const root=${h}.querySelector('[data-resource-inspector]');const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);let node;while(node=walker.nextNode()){const index=node.textContent.indexOf(${JSON.stringify(uid)});if(index>=0){const range=document.createRange();range.setStart(node,index);range.setEnd(node,index+${uid.length});window.scrollTo(0,range.getBoundingClientRect().top+window.scrollY-330);return true}}return false})()`);
    if (!located) throw new Error(`UID not found in observed inspector: ${uid}`);
    const observed = await evaluate(`(()=>{const uids=${h}.store.lab.resourceSnapshot('pods').map(p=>p.metadata.uid);return {captured:uids.includes(${JSON.stringify(uid)}),deleted:uids.includes(${JSON.stringify(victim)})}})()`);
    if (!observed.captured) throw new Error(`UID is not present in the current observed Pod snapshot: ${uid}`);
    if (state === "after") {
      if (observed.deleted) throw new Error(`Deleted Pod UID is still observed: ${victim}`);
    }
    const caption = state === "before"
      ? `Observed before deletion\nPod UID: ${uid}`
      : `Observed after replacement\nDeleted Pod UID (absent): ${victim}\nReplacement Pod UID (present): ${uid}`;
    await evaluate(`(()=>{let badge=document.querySelector('[data-capture-caption]');if(!badge){badge=document.createElement('div');badge.dataset.captureCaption='';badge.style='position:fixed;z-index:99999;top:12px;left:12px;max-width:calc(100vw - 40px);white-space:pre-wrap;overflow-wrap:anywhere;padding:10px 12px;border-radius:6px;background:#111;color:#fff;font:500 12px/1.45 ui-monospace,monospace';document.body.append(badge)}badge.textContent=${JSON.stringify(caption)}})()`);
    await sleep(250);
    const shot = await cmd("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
    await writeFile(join(out, `self-healing-uid-${state}-${view}-${mode}.png`), Buffer.from(shot.data, "base64"));
  };
  await cmd("Page.navigate",{url:`http://localhost:${server.address().port}/self-healing/`});
  await until("document.querySelector('markata-k8s-workspace[data-cluster=healing] button[data-op=start]')");
  const h='document.querySelector("markata-k8s-workspace[data-cluster=healing]")';
  await evaluate(`${h}.scrollIntoView({behavior:'instant',block:'start'})`);
  for(const [width,view] of [[1440,"desktop"],[390,"mobile"]]){
    await cmd("Emulation.setDeviceMetricsOverride",{width,height:900,deviceScaleFactor:1,mobile:width===390});
    await capture(view,"light","initial"); await capture(view,"dark","initial");
  }
  await evaluate(`${h}.querySelector('[data-op=start]').click()`); await until(`${h}.store.lab?.state()?.ready`);
  const r='document.querySelector("markata-k8s-topology[data-cluster=reference]")';
  await evaluate(`${r}.querySelector('button[data-operation=start]').click()`); await until(`${r}.store.lab?.state()?.ready`);
  await evaluate(`${h}.querySelector('details.k8s-workspace__inspector').open=true`);
  for(const [width,view] of [[1440,"desktop"],[390,"mobile"]]){
    await cmd("Emulation.setDeviceMetricsOverride",{width,height:900,deviceScaleFactor:1,mobile:width===390});
    await capture(view,"light","before-delete"); await capture(view,"dark","before-delete");
  }
  const uids=await evaluate(`${h}.store.lab.resourceSnapshot('pods').map(p=>p.metadata.uid)`); const victim=uids[0];
  for(const [width,view] of [[1440,"desktop"],[390,"mobile"]])for(const mode of ["light","dark"])await captureUID(view,mode,"before",victim);
  await evaluate(`${h}.querySelector('details.k8s-workspace__inspector').open=true`);
  await cmd("Emulation.setDeviceMetricsOverride",{width:1440,height:900,deviceScaleFactor:1,mobile:false});
  await evaluate(`(()=>{const e=${h}.querySelector('.k8s-workspace__map');window.scrollTo(0,window.scrollY+e.getBoundingClientRect().top-100)})()`);
  await sleep(500);
  await evaluate(`document.querySelectorAll('.article-progress').forEach(e=>e.style.display='none')`);
  const progressHidden=await evaluate(`Array.from(document.querySelectorAll('.article-progress')).every(e=>getComputedStyle(e).display==='none')`);
  if(!progressHidden) throw new Error("Article progress UI must be hidden for the self-healing recording");
  const frameDir=join(profile,"frames");await mkdir(frameDir);let recording=true;let i=0;
  await evaluate(`(()=>{let badge=document.querySelector('[data-capture-caption]');if(!badge){badge=document.createElement('div');badge.dataset.captureCaption='';badge.style='position:fixed;z-index:99999;bottom:12px;left:12px;padding:8px 12px;border-radius:6px;background:#111;color:#fff;font:600 16px system-ui';document.body.append(badge)}badge.textContent='Pod deletion experiment · observed state changes'})()`);
  const record=(async()=>{while(recording){const s=await cmd("Page.captureScreenshot",{format:"jpeg",quality:82,captureBeyondViewport:false});await writeFile(join(frameDir,`f${String(i++).padStart(5,'0')}.jpg`),Buffer.from(s.data,"base64"));await sleep(100);}})();
  await sleep(3000);
  await evaluate(`${h}.querySelector('[data-observed-pods] button[data-op=delete]').click()`);
  await evaluate(`(()=>{const e=${h}.querySelector('.k8s-workspace__map');window.scrollTo(0,window.scrollY+e.getBoundingClientRect().top-100)})()`);
  await until(`!${h}.store.busy && !${h}.store.lab.resourceSnapshot('pods').some(p=>p.metadata.uid===${JSON.stringify(victim)}) && ${h}.store.lab.resourceSnapshot('pods').some(p=>!${JSON.stringify(uids)}.includes(p.metadata.uid))`);
  await evaluate(`(()=>{const e=${h}.querySelector('.k8s-workspace__map');window.scrollTo(0,window.scrollY+e.getBoundingClientRect().top-100)})()`);
  await sleep(2400);
  const replacementUID=await evaluate(`${h}.store.lab.resourceSnapshot('pods').map(p=>p.metadata.uid).find(uid=>!${JSON.stringify(uids)}.includes(uid))`);
  await evaluate(`document.querySelector('[data-capture-caption]').textContent=${JSON.stringify(`Observed replacement Pod UID: ${replacementUID}\nDeleted Pod UID absent: ${victim}`)}`);
  await evaluate(`(()=>{const root=${h}.querySelector('[data-resource-inspector]');const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);let node;while(node=walker.nextNode()){const index=node.textContent.indexOf(${JSON.stringify(replacementUID)});if(index>=0){const range=document.createRange();range.setStart(node,index);range.setEnd(node,index+${replacementUID.length});const y=range.getBoundingClientRect().top+window.scrollY;window.scrollTo(0,y-250);break}}})()`);
  await sleep(3600);
  recording=false;await record;
  for(const [width,view] of [[1440,"desktop"],[390,"mobile"]])for(const mode of ["light","dark"])await captureUID(view,mode,"after",replacementUID);
  for(const [width,view] of [[1440,"desktop"],[390,"mobile"]]){
    await cmd("Emulation.setDeviceMetricsOverride",{width,height:900,deviceScaleFactor:1,mobile:width===390});
    await capture(view,"light","replacement"); await capture(view,"dark","replacement");
  }
  const ff=spawn("ffmpeg",["-y","-framerate","10","-i",join(frameDir,"f%05d.jpg"),"-pix_fmt","yuv420p",join(out,"self-healing-delete-replacement.mp4")],{stdio:"inherit"});
  await new Promise((ok,fail)=>ff.on("exit",code=>code===0?ok():fail(new Error(`ffmpeg exited ${code}`))));
  console.log(`Captured self-healing evidence in ${out}`);
} finally { socket?.close(); browser.kill("SIGTERM"); server.close(); }
