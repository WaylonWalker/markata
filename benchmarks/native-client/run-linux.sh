#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
bin_path="${MARKATA_BIN:-${TMPDIR:-/tmp}/markata-go-native-client-bench}"
result_path="${RESULT_PATH:-$repo_root/benchmarks/native-client/results/linux-x86_64.json}"

cd "$repo_root"
go build -o "$bin_path" ./cmd/markata-go
MARKATA_BIN="$bin_path" RESULT_PATH="$result_path" node benchmarks/native-client/bench-linux.mjs
