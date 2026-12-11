#!/usr/bin/env bash
set -euo pipefail

readonly ROOT="${KUBECTL_2302_ROOT:-/tmp/kubectl-2302}"
readonly SOURCE="$ROOT/unkernel/src"
readonly TOOLS="$ROOT/host-tools"
readonly HARNESS="$ROOT/harness"
readonly PUBLIC="$HARNESS/public"
readonly POC_DIR="$(cd "$(dirname "$0")" && pwd)"
readonly ZIG_DIR="$ROOT/zig-x86_64-linux-0.16.0"
readonly ZIG="$ZIG_DIR/zig"
readonly UNKERNEL_COMMIT="0de96fdaf0eb216e63bee9013f7e59dd2b897eb8"
readonly HARNESS_LOCK_SHA256="94544e9d47c9ec6b48bd8da10ee3ae736d45b7d23f61b326c9f8c19441b3bfea"
readonly CLANG_SHA256="ff89ab5fa1c49c203cd4eb4fd61acab7672fd34cd8d33762542c1e1218b4f298"

fetch_verified() {
  local url="$1" path="$2" expected="$3"
  mkdir -p "$(dirname "$path")"
  if [[ ! -f "$path" ]] || [[ "$(sha256sum "$path" | cut -d' ' -f1)" != "$expected" ]]; then
    curl --fail --location --retry 3 "$url" --output "$path"
  fi
  printf '%s  %s\n' "$expected" "$path" | sha256sum --check --status
}

mkdir -p "$ROOT" "$PUBLIC" "$TOOLS" "$ROOT/host-packages" "$ROOT/webernetes/package"

if [[ ! -d "$SOURCE/.git" ]]; then
  mkdir -p "$(dirname "$SOURCE")"
  git clone --filter=blob:none --no-checkout https://github.com/pithings/unkernel.git "$SOURCE"
fi
if [[ -n "$(git -C "$SOURCE" status --porcelain)" ]]; then
  echo "Refusing to change dirty Unkernel checkout at $SOURCE" >&2
  exit 1
fi
git -C "$SOURCE" checkout --detach "$UNKERNEL_COMMIT"

fetch_verified \
  https://ziglang.org/download/0.16.0/zig-x86_64-linux-0.16.0.tar.xz \
  "$ROOT/zig-x86_64-linux-0.16.0.tar.xz" \
  70e49664a74374b48b51e6f3fdfbf437f6395d42509050588bd49abe52ba3d00
if [[ ! -x "$ZIG" ]]; then
  tar -xJf "$ROOT/zig-x86_64-linux-0.16.0.tar.xz" -C "$ROOT"
fi
[[ "$("$ZIG" version)" == "0.16.0" ]]

fetch_verified \
  https://archive.archlinux.org/packages/l/lld/lld-23.1.5-1-x86_64.pkg.tar.zst \
  "$ROOT/host-packages/lld-23.1.5-1-x86_64.pkg.tar.zst" \
  48f8e5b8c14b30bfb8a22a67303b1fa4204535f0793a386432a57227d3d2ecb2
fetch_verified \
  https://archive.archlinux.org/packages/n/ninja/ninja-1.13.2-1-x86_64.pkg.tar.zst \
  "$ROOT/host-packages/ninja-1.13.2-1-x86_64.pkg.tar.zst" \
  9a729f9bfb39b5b662630bf0a3712d97daee6ee62ce37b0011056a637ce51aba
fetch_verified \
  https://archive.archlinux.org/packages/b/bc/bc-1.08.2-1-x86_64.pkg.tar.zst \
  "$ROOT/host-packages/bc-1.08.2-1-x86_64.pkg.tar.zst" \
  b9e5f0d61a674c9be1a0608f3fcab766d989d9a002c37e55a74ccfc8e87027ab
for package in "$ROOT"/host-packages/*.pkg.tar.zst; do
  tar --zstd -xf "$package" -C "$TOOLS"
done

fetch_verified \
  https://dl.k8s.io/release/v1.37.3/bin/linux/arm64/kubectl \
  "$PUBLIC/kubectl" \
  da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f

npm pack @ngrok/webernetes@0.6.1 --pack-destination "$ROOT/webernetes" >/dev/null
readonly WEBER_TGZ="$ROOT/webernetes/ngrok-webernetes-0.6.1.tgz"
readonly WEBER_INTEGRITY="$(openssl dgst -sha512 -binary "$WEBER_TGZ" | base64 -w0)"
[[ "$WEBER_INTEGRITY" == "mcM7zRkKg6uRDNGeDQ5ISigKbiBsWqiKDWbewtwYSKi26C8qQZI2Xa07ApFbN76XVm9JechAY9dlF0FNBHFvmg==" ]]
tar -xzf "$WEBER_TGZ" --strip-components=1 -C "$ROOT/webernetes/package"

fetch_verified \
  https://mirrors.edge.kernel.org/alpine/v3.24/main/aarch64/busybox-static-1.37.0-r31.apk \
  "$SOURCE/vendor/downloads/busybox-static-1.37.0-r31.apk" \
  965777e06b94bf11981d5f4ecdfcd577879f4b0dda544294d1dd3f72b217bc75

export PATH="$TOOLS/usr/bin:$PATH"
export LD_LIBRARY_PATH="$TOOLS/usr/lib:/usr/lib:/lib"
export ZIG
export JOBS="${JOBS:-8}"
export KW_SMP=0

[[ "$(clang --version | head -1)" == "clang version 23.1.5" ]]
printf '%s  %s\n' "$CLANG_SHA256" "$(command -v clang)" | sha256sum --check --status
printf 'Host Clang: %s\n' "$(clang --version | head -1)"
printf 'Host Clang SHA-256: %s\n' "$CLANG_SHA256"
(cd "$SOURCE" && ./setup.sh --check)
SECONDS=0
if [[ ! -f "$SOURCE/vendor/build/kernel/vmlinux32.wasm" ]]; then
  (cd "$SOURCE" && ./kernel/build.sh kernel 2>&1 | tee "$ROOT/kernel-build.log")
  printf '%s\n' "$SECONDS" > "$ROOT/kernel-build.seconds"
fi
if [[ ! -f "$SOURCE/vendor/build/bundle/unkernel.wasm" ]]; then
  SECONDS=0
  (cd "$SOURCE" && env KW_SMP=0 KW_VK=0 KW_VA=0 KW_RELEASE=1 \
    ./kernel/build.sh base 2>&1 | tee "$ROOT/base-build.log")
  printf '%s\n' "$SECONDS" > "$ROOT/base-build.seconds"
fi

cp "$SOURCE/vendor/build/bundle/unkernel.wasm" "$PUBLIC/unkernel.wasm"
printf '%s  %s\n' \
  bb349514daa91fd08ab878e4af8684331ee417fe202514269d04436b43cfae46 \
  "$PUBLIC/unkernel.wasm" | sha256sum --check

cp "$POC_DIR/package.json" "$HARNESS/package.json"
cp "$POC_DIR/package-lock.json" "$HARNESS/package-lock.json"
printf '%s  %s\n' "$HARNESS_LOCK_SHA256" "$POC_DIR/package-lock.json" | sha256sum --check --status
npm ci --prefix "$HARNESS"
npm ls --prefix "$HARNESS" --depth=0
printf 'Harness lockfile SHA-256: '
sha256sum "$POC_DIR/package-lock.json"

printf '\nPrepared inputs:\n'
sha256sum "$PUBLIC/kubectl" "$PUBLIC/unkernel.wasm"
stat -c '%n %s bytes' "$PUBLIC/kubectl" "$PUBLIC/unkernel.wasm"
[[ ! -f "$ROOT/kernel-build.seconds" ]] || printf 'Kernel build wall time: %s seconds\n' "$(cat "$ROOT/kernel-build.seconds")"
[[ ! -f "$ROOT/base-build.seconds" ]] || printf 'Base build wall time: %s seconds\n' "$(cat "$ROOT/base-build.seconds")"
