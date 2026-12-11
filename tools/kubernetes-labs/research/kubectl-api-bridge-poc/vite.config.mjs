import { defineConfig } from "/tmp/kubectl-2302/harness/node_modules/vite/dist/node/index.js";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = fileURLToPath(new URL(".", import.meta.url));
const worktree = resolve(here, "../../../..");

export default defineConfig({
  root: here,
  publicDir: "/tmp/kubectl-2302/harness/public",
  resolve: { alias: { events: "/tmp/kubectl-2302/harness/node_modules/events/events.js", buffer: "/tmp/kubectl-2302/harness/node_modules/buffer/index.js" } },
  server: { host: "127.0.0.1", port: 4174, strictPort: true,
    fs: { allow: [here, resolve(worktree, "tools/kubernetes-labs"), "/tmp/kubectl-2302/unkernel/src", "/tmp/kubectl-2302/webernetes/package", "/tmp/kubectl-2302/harness/node_modules"] } },
});
