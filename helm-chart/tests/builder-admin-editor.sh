#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
chart="$repo_root/helm-chart"
tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

run_initializer() {
  if [ "$(id -u)" -eq 0 ]; then
    sh "$chart/files/initialize-editor-checkout.sh" "$@"
  else
    local test_bin="$tmp_dir/test-bin"
    mkdir -p "$test_bin"
    printf '%s\n' '#!/bin/sh' 'exit 0' >"$test_bin/chown"
    chmod +x "$test_bin/chown"
    PATH="$test_bin:$PATH" sh "$chart/files/initialize-editor-checkout.sh" "$@"
  fi
}

common=(
  --set-string project_identifier=editor-test
  --set builderAdmin.enabled=true
  --set builderAdmin.ingress.enabled=true
  --set builderAdmin.ingress.auth.enabled=true
  --set-string builderAdmin.ingress.auth.internalUrl=http://hlab-auth.default.svc.cluster.local:8000
  --set-string builderAdmin.ingress.host=build.example.com
  --set-string builderAdmin.ingress.ingressClassName=traefik
  --set builderAdmin.ingress.tls.enabled=true
  --set-string builderAdmin.ingress.tls.secretName=build-tls
  --set builderAdmin.networkPolicy.enabled=true
  --set-string 'builderAdmin.auth.trustedProxyCIDRs[0]=10.42.0.0/24'
  --set builderAdmin.editor.enabled=true
  --set-string builderAdmin.editor.requiredScope=markata-editor:admin
  --set-string builderAdmin.editor.gitAuth.existingSecretName=editor-key
  --set-string builderAdmin.editor.gitAuth.repository=https://github.com/example/site
  --set-string builderAdmin.editor.gitAuth.branch=main
  --set-string 'builderAdmin.editor.gitAuth.knownHosts=github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl'
  --set-string builderAdmin.editor.ingress.host=edit.example.com
  --set-string builderAdmin.editor.ingress.ingressClassName=traefik
  --set-string builderAdmin.editor.ingress.tls.secretName=editor-tls
)

helm template editor-test "$chart" "${common[@]}" >"$tmp_dir/all.yaml"
grep -A20 'name: "editor-test-notes-editor"' "$tmp_dir/all.yaml" | grep -q 'port: 8766' || fail "editor service port missing"
grep -A20 'name: "editor-test-notes-editor"' "$tmp_dir/all.yaml" | grep -q 'targetPort: editor-http' || fail "editor service target port missing"
grep -q -- '--public-origin' "$tmp_dir/all.yaml" || fail "editor public origin missing"
grep -q -- 'https://edit.example.com' "$tmp_dir/all.yaml" || fail "editor origin does not match ingress host"
grep -q -- '--required-scope' "$tmp_dir/all.yaml" || fail "editor scope argument missing"
grep -q -- 'markata-editor:admin' "$tmp_dir/all.yaml" || fail "editor writer scope missing"
publisher_container="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor-git-publisher"$/,/readinessProbe:/p' "$tmp_dir/all.yaml")"
editor_container="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor"$/,/readinessProbe:/p' "$tmp_dir/all.yaml")"
key_initializer="$(sed -n '/^[[:space:]]*- name: prepare-editor-git-key$/,/^[[:space:]]*- name: editor-git-publish-key$/p' "$tmp_dir/all.yaml")"
checkout_initializer="$(sed -n '/^[[:space:]]*- name: prepare-editor-git-checkout$/,/^[[:space:]]*- name: prepare-editor-git-key$/p' "$tmp_dir/all.yaml")"
grep -Fq 'git -c "safe.directory=$legacy_backup" -C "$legacy_backup"' \
  "$chart/files/initialize-editor-checkout.sh" ||
  fail "legacy Git operations must allow the preserved checkout owner"
grep -q 'core.sharedRepository group' <<<"$checkout_initializer" || fail "checkout init must share new Git objects"
grep -Fq 'find "$objects" "$sync_refs" -xdev -type d -exec chmod g+rwxs {} +' <<<"$checkout_initializer" || fail "checkout init must repair existing Git directories"
grep -q 'mountPath: /data/source' <<<"$checkout_initializer" || fail "checkout init does not mount the shared source"
if grep -Eq 'editor-git-publish(-key)?$|/run/markata-git' <<<"$checkout_initializer"; then
  fail "checkout init has access to the Git deploy key"
fi
grep -q 'editor-git-publish-key' <<<"$publisher_container" || fail "publisher does not mount the private-key copy"
grep -q 'editor-ssh-known-hosts' <<<"$publisher_container" || fail "publisher does not mount verified known_hosts"
grep -q -- 'https://github.com/example/site' <<<"$publisher_container" || fail "publisher origin allowlist is missing"
grep -q 'refs/heads/main' <<<"$publisher_container" || fail "publisher branch allowlist is missing"
grep -q 'editor-git-publisher-socket' <<<"$editor_container" || fail "editor does not mount the publisher socket"
if grep -Eq 'name: editor-git-publish(-key)?$|editor-ssh-known-hosts|GIT_SSH_COMMAND' <<<"$editor_container"; then
  fail "editor container has direct Git credential access"
fi
grep -q 'name: editor-git-publish$' <<<"$key_initializer" || fail "init container does not mount the source Secret"
if grep -q 'ports:' <<<"$publisher_container"; then
  fail "Git publisher must not expose a network port"
fi
grep -q 'name: prepare-editor-git-key' "$tmp_dir/all.yaml" || fail "private key copy init container is missing"
grep -q 'install -m 0400 /run/markata-git-secret/id_ed25519 /run/markata-git/id_ed25519 && chown 65534:1000 /run/markata-git/id_ed25519' "$tmp_dir/all.yaml" || fail "private key copy must set OpenSSH-safe permissions and publisher ownership"
grep -q 'runAsUser: 65534' <<<"$publisher_container" || fail "publisher must use the passwd-resolvable nobody user"
grep -q 'runAsGroup: 1000' <<<"$publisher_container" || fail "publisher must share the editor group for the local socket"
grep -A1 'name: HOME' <<<"$publisher_container" | grep -q 'value: /tmp' || fail "publisher HOME must use its writable temporary volume"
grep -A8 'startupProbe:' <<<"$editor_container" | grep -q 'failureThreshold: 120' || fail "editor startup probe must allow ten minutes for workspace discovery"
grep -q 'secretName: "editor-key"' "$tmp_dir/all.yaml" || fail "publisher Git deploy key secret is not mounted"
grep -A8 'name: editor-git-publish$' "$tmp_dir/all.yaml" | grep -Eq 'defaultMode: (256|0400)' || fail "source deploy key is not owner-readable only"
if grep -q 'GIT_SSH_COMMAND' "$tmp_dir/all.yaml"; then
  fail "SSH private-key command is exposed in the pod environment"
fi
grep -q 'github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl' "$tmp_dir/all.yaml" || fail "editor known_hosts entry is missing"
grep -q 'X-Hlab-User-Id: ""' "$tmp_dir/all.yaml" || fail "editor middleware does not strip spoofed user ID"
grep -q 'X-Hlab-Scopes: ""' "$tmp_dir/all.yaml" || fail "editor middleware does not strip spoofed scopes"
grep -q 'addAuthCookiesToResponse:' "$tmp_dir/all.yaml" || fail "editor middleware does not forward the Hlab app session cookie"
grep -q -- '- "__Host-hlab-app-session"' "$tmp_dir/all.yaml" || fail "editor middleware omits the browser session handoff cookie"
grep -q 'router.middlewares:' "$tmp_dir/all.yaml" || fail "editor ingress does not attach ForwardAuth"
grep -q 'port: 8766' "$tmp_dir/all.yaml" || fail "editor network policy does not allow Traefik to the editor port"

helm template editor-test "$chart" "${common[@]}" \
  --set builderAdmin.editor.dropperUploader.enabled=true \
  --set-string builderAdmin.editor.dropperUploader.existingSecretName=editor-dropper \
  --set-string builderAdmin.editor.dropperUploader.tokenKey=token \
  >"$tmp_dir/with-dropper.yaml"
grep -q 'install -m 0400 /run/markata-git-secret/id_ed25519 /run/markata-git/id_ed25519 && chown 65534:1000 /run/markata-git/id_ed25519 && chmod 0770 /run/markata-dropper && chown 65534:1000 /run/markata-dropper' "$tmp_dir/with-dropper.yaml" || fail "uploader socket permissions must be set before its ownership changes"
dropper_uploader="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor-dropper-uploader"$/,/readinessProbe:/p' "$tmp_dir/with-dropper.yaml")"
dropper_editor="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor"$/,/readinessProbe:/p' "$tmp_dir/with-dropper.yaml")"
grep -q 'name: DROPPER_TOKEN' <<<"$dropper_uploader" || fail "Dropper uploader does not receive the token"
grep -q 'secretKeyRef:' <<<"$dropper_uploader" || fail "Dropper uploader token is not read from a Secret"
grep -q 'editor-dropper' <<<"$dropper_uploader" || fail "Dropper uploader Secret reference is missing"
grep -q -- 'https://dropper.waylonwalker.com/api/upload?format=json' <<<"$dropper_uploader" || fail "Dropper endpoint is not fixed in uploader config"
grep -q 'editor-dropper-uploader-socket' <<<"$dropper_uploader" || fail "Dropper uploader socket volume is missing"
if grep -q 'ports:' <<<"$dropper_uploader"; then
  fail "Dropper uploader must not expose a network port"
fi
if grep -Eq 'name: DROPPER_TOKEN|secretKeyRef:' <<<"$dropper_editor"; then
  fail "editor container has direct Dropper credential access"
fi
if grep -Eq 'mountPath: /data/source|editor-git-publish|editor-ssh-known-hosts' <<<"$dropper_uploader"; then
  fail "Dropper uploader has source or Git credential access"
fi
grep -q -- '--dropper-uploader-socket' <<<"$dropper_editor" || fail "editor does not use the credential-isolated uploader"
grep -q 'runAsUser: 65534' <<<"$dropper_uploader" || fail "Dropper uploader must run as nobody"
grep -q 'readOnlyRootFilesystem: true' <<<"$dropper_uploader" || fail "Dropper uploader root filesystem must be read-only"

if helm template editor-test "$chart" "${common[@]}" \
  --set builderAdmin.editor.dropperUploader.enabled=true \
  >/dev/null 2>&1; then
  fail "Dropper uploader rendered without a Secret reference"
fi

if helm template editor-test "$chart" "${common[@]}" \
  --set-string 'builderAdmin.editor.extraEnv[0].name=DROPPER_TOKEN' \
  --set-string 'builderAdmin.editor.extraEnv[0].value=must-not-leak' \
  >/dev/null 2>&1; then
  fail "editor accepted a direct Dropper token environment variable"
fi

if helm template editor-test "$chart" "${common[@]}" \
  --set-string builderAdmin.editor.requiredScope=markata-editor:read \
  >/dev/null 2>&1; then
  fail "viewer scope was accepted for hosted editor writes"
fi

if helm template editor-test "$chart" "${common[@]}" \
  --set-string builderAdmin.editor.ingress.host=build.example.com \
  >/dev/null 2>&1; then
  fail "editor ingress accepted the Builder Admin host"
fi

if helm template editor-test "$chart" \
  --set builderAdmin.editor.enabled=true \
  >/dev/null 2>&1; then
  fail "hosted editor rendered without protected Builder Admin infrastructure"
fi

if helm template editor-test "$chart" "${common[@]}" \
  --set-string builderAdmin.editor.gitAuth.repository= \
  --set-string builderAdmin.sourceGit.repository= \
  >/dev/null 2>&1; then
  fail "hosted publisher rendered without an explicit GitHub repository allowlist"
fi

helm template editor-test "$chart" "${common[@]}" \
  --set builderAdmin.sourceGit.enabled=true \
  --set-string builderAdmin.sourceGit.repository=https://github.com/example/source \
  --set-string builderAdmin.editor.gitAuth.repository= \
  --set-string builderAdmin.editor.gitAuth.branch= \
  >"$tmp_dir/source-git-defaults.yaml"
grep -q -- 'https://github.com/example/source' "$tmp_dir/source-git-defaults.yaml" || fail "publisher did not default to sourceGit.repository"
grep -q 'refs/heads/main' "$tmp_dir/source-git-defaults.yaml" || fail "publisher did not default to sourceGit.branch"
source_git_initializer="$(sed -n '/^[[:space:]]*- name: prepare-editor-git-checkout$/,/^[[:space:]]*- name: prepare-editor-git-key$/p' "$tmp_dir/source-git-defaults.yaml")"
grep -q 'subPath: checkout' <<<"$source_git_initializer" || fail "checkout init must mount the sourceGit checkout subpath"

helm template editor-test "$chart" "${common[@]}" \
  --set builderAdmin.sourceGit.enabled=true \
  --set-string builderAdmin.sourceGit.repository=https://github.com/example/site \
  --set-string builderAdmin.editor.workspace.mode=separate \
  --set-string builderAdmin.editor.workspace.bootstrap=copy-legacy \
  >"$tmp_dir/separate.yaml"
grep -q 'name: "editor-test-notes-editor-pvc"' "$tmp_dir/separate.yaml" || fail "separate editor PVC missing"
builder_container="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-builder-admin"$/,/startupProbe:/p' "$tmp_dir/separate.yaml")"
publisher_container="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor-git-publisher"$/,/readinessProbe:/p' "$tmp_dir/separate.yaml")"
editor_container="$(sed -n '/^[[:space:]]*- name: "editor-test-notes-editor"$/,/readinessProbe:/p' "$tmp_dir/separate.yaml")"
checkout_initializer="$(sed -n '/^[[:space:]]*- name: prepare-editor-git-checkout$/,/^[[:space:]]*- name: prepare-editor-git-key$/p' "$tmp_dir/separate.yaml")"
grep -q 'name: source$' <<<"$builder_container" || fail "builder source mount changed"
for container in "$publisher_container" "$editor_container" "$checkout_initializer"; do
  grep -q 'name: editor-source$' <<<"$container" || fail "authoring container does not use its own volume"
  grep -q 'subPath: checkout' <<<"$container" || fail "authoring checkout subpath missing"
done
if grep -q 'name: editor-source$' <<<"$builder_container"; then
  fail "builder can see the authoring volume"
fi
grep -q 'name: initialize-editor-checkout' "$tmp_dir/separate.yaml" || fail "authoring bootstrap is missing"
grep -q 'git -C "$checkout" merge --ff-only' "$tmp_dir/separate.yaml" || fail "builder init must fast-forward"
if grep -q 'git -C "$checkout" reset --hard' "$tmp_dir/separate.yaml"; then
  fail "builder init would overwrite local source"
fi

legacy="$tmp_dir/legacy"
editor_volume="$tmp_dir/editor-volume"
mkdir -p "$legacy" "$editor_volume"
git -C "$legacy" init -q
git -C "$legacy" config user.name "Editor Test"
git -C "$legacy" config user.email "editor@example.com"
printf 'published\n' >"$legacy/published.md"
git -C "$legacy" add published.md
git -C "$legacy" commit -qm 'remote baseline'
branch="$(git -C "$legacy" branch --show-current)"
remote="$tmp_dir/remote.git"
git clone --bare -q "$legacy" "$remote"
printf 'local only post\n' >"$legacy/local.md"
git -C "$legacy" add local.md
git -C "$legacy" commit -qm 'local editor publication'
printf 'unpublished draft\n' >"$legacy/draft.md"
updater="$tmp_dir/updater"
git clone -q --branch "$branch" "$remote" "$updater"
git -C "$updater" config user.name "Remote Test"
git -C "$updater" config user.email "remote@example.com"
printf 'new remote version\n' >"$updater/published.md"
git -C "$updater" commit -qam 'remote update'
git -C "$updater" push -q
printf 'new remote version\n' >"$legacy/published.md"
run_initializer copy-legacy '' "$remote" "$branch" 0 "$editor_volume" "$legacy"
cmp "$legacy/draft.md" "$editor_volume/checkout/draft.md" || fail "draft was not migrated"
cmp "$legacy/local.md" "$editor_volume/checkout/local.md" || fail "local-only post was not migrated"
test "$(git -C "$legacy" rev-parse HEAD)" = "$(git -C "$editor_volume/legacy-checkout" rev-parse HEAD)" || fail "local commits were not backed up"
test "$(git --git-dir="$remote" rev-parse "refs/heads/$branch")" = "$(git -C "$editor_volume/checkout" rev-parse HEAD)" || fail "active editor checkout is not on origin"
if git -C "$editor_volume/checkout" status --short | grep -q 'published.md'; then
  fail "a workspace file already on origin was incorrectly retained as a draft"
fi
printf 'new source draft\n' >"$legacy/draft.md"
run_initializer copy-legacy '' "$remote" "$branch" 0 "$editor_volume" "$legacy"
grep -q '^unpublished draft$' "$editor_volume/checkout/draft.md" || fail "later bootstrap overwrote the editor draft"
clone_volume="$tmp_dir/clone-volume"
mkdir "$clone_volume"
run_initializer clone '' "$remote" "$branch" 0 "$clone_volume" "$legacy"
test -d "$clone_volume/checkout/.git" || fail "fresh editor clone is not a Git checkout"
cmp "$legacy/published.md" "$clone_volume/checkout/published.md" || fail "fresh editor clone has the wrong source"
if test -e "$clone_volume/checkout/draft.md"; then
  fail "fresh editor clone copied an unpublished local draft"
fi

if helm template editor-test "$chart" "${common[@]}" \
  --set-string builderAdmin.editor.workspace.mode=separate >/dev/null 2>&1; then
  fail "separate editor workspace rendered without a clean builder source"
fi

printf 'Builder Admin hosted editor Helm tests passed.\n'
