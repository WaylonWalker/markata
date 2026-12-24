import { readFile, writeFile } from "node:fs/promises";
import { build } from "esbuild";
import { fixture } from "./runtime.mjs";

const assets = new URL("../../pkg/plugins/kubernetes_lab_assets/", import.meta.url);
const { outputFiles } = await build({
  entryPoints: ["article-engine.mjs"], bundle: true, platform: "browser", format: "esm",
  minify: true, write: false, legalComments: "inline",
});
await writeFile(new URL("engine.mjs", assets), outputFiles[0].contents);
let licenses = "";
for (const name of ["@ngrok/webernetes", "base64-js", "buffer", "events", "ieee754"]) {
  licenses += name + "\n" + await readFile(`node_modules/${name}/LICENSE`, "utf8") + "\n";
  if (name === "@ngrok/webernetes") licenses += await readFile(`node_modules/${name}/NOTICE`, "utf8") + "\n";
}
await writeFile(new URL("LICENSES.txt", assets), licenses.trimEnd() + "\n");
// The Go renderer compares normalized manifests and scene YAML against the adapter's actual fixtures.
await writeFile(new URL("../kubernetes_lab_fixtures.json", assets), JSON.stringify({
  "selector-match": fixture(), "selector-mismatch": fixture({ broken: true }),
  "readiness-probe": fixture({ readinessProbe: true }),
  "readiness-pair": fixture({ readinessProbe: true, readinessReplicas: 2 }),
}, null, 2) + "\n");
