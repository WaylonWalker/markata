#!/usr/bin/env bash
set -euo pipefail

readonly ROOT="${KUBECTL_2302_ROOT:-/tmp/kubectl-2302}"
readonly WORKTREE="$(cd "$(dirname "$0")/../../../.." && pwd)"
readonly VITE="$ROOT/harness/node_modules/vite/bin/vite.js"
readonly CONFIG="$WORKTREE/tools/kubernetes-labs/research/kubectl-api-bridge-poc/vite.config.mjs"
readonly TEST="$WORKTREE/tools/kubernetes-labs/research/kubectl-api-bridge-poc/browser.test.mjs"
readonly LOG="$ROOT/vite.log"

node "$VITE" --config "$CONFIG" >"$LOG" 2>&1 &
readonly VITE_PID=$!
cleanup() {
  kill "$VITE_PID" 2>/dev/null || true
  wait "$VITE_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

for attempt in $(seq 1 100); do
  if curl --silent --fail http://127.0.0.1:4174/api-bridge.html >/dev/null; then
    break
  fi
  if ! kill -0 "$VITE_PID" 2>/dev/null; then
    cat "$LOG" >&2
    exit 1
  fi
  sleep 0.1
done

if ! curl --silent --fail http://127.0.0.1:4174/api-bridge.html >/dev/null; then
  cat "$LOG" >&2
  echo "Vite did not become ready on 127.0.0.1:4174" >&2
  exit 1
fi

node "$TEST"
