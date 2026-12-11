#!/usr/bin/env bash
# Build-time only. No Node or dependency downloads in the resulting executable.
set -euo pipefail
cd "$(dirname "$0")"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
npm pack --ignore-scripts --pack-destination "$tmp" @dskripchenko/drawio@0.1.0 >/dev/null
tar -xOf "$tmp/dskripchenko-drawio-0.1.0.tgz" package/dist/index.cjs > "$tmp/index.cjs"
printf '%s  %s\n' 13d33c42c64a0cb7188702438f2fe3d14eaaf6a52aadfd8474c39297adeb31a4 "$tmp/index.cjs" | sha256sum -c -
cp "$tmp/index.cjs" index.cjs
go mod tidy
