set -eu

mode="$1"
legacy_subpath="$2"
repository="$3"
branch="$4"
depth="$5"
volume="${6:-/data/editor-volume}"
legacy_volume="${7:-/data/legacy-source}"
checkout="$volume/checkout"
legacy_backup="$volume/legacy-checkout"

legacy_git() {
  git -c "safe.directory=$legacy_backup" -C "$legacy_backup" "$@"
}

if [ -d "$checkout/.git" ] && [ ! -L "$checkout" ]; then
  exit 0
fi
if [ -e "$checkout" ] || [ -L "$checkout" ]; then
  echo "editor checkout path exists without a local Git checkout; refusing to overwrite it" >&2
  exit 1
fi

bootstrap=
backup_bootstrap=
trap 'if [ -n "$bootstrap" ]; then rm -rf -- "$bootstrap"; fi; if [ -n "$backup_bootstrap" ]; then rm -rf -- "$backup_bootstrap"; fi' EXIT
if [ "$mode" = copy-legacy ]; then
  if [ ! -d "$legacy_backup/.git" ]; then
    if [ -e "$legacy_backup" ] || [ -L "$legacy_backup" ]; then
      echo "legacy backup path exists without a local Git checkout" >&2
      exit 1
    fi
    legacy="$legacy_volume"
    if [ -n "$legacy_subpath" ]; then
      legacy="$legacy/$legacy_subpath"
    fi
    if [ ! -d "$legacy/.git" ] || [ -L "$legacy" ]; then
      echo "legacy editor source has no local Git checkout; refusing to migrate" >&2
      exit 1
    fi
    backup_bootstrap=$(mktemp -d "$volume/.legacy-bootstrap.XXXXXX")
    mkdir "$backup_bootstrap/checkout"
    cp -a "$legacy"/. "$backup_bootstrap/checkout/"
    mv "$backup_bootstrap/checkout" "$legacy_backup"
  fi
elif [ "$mode" != clone ]; then
  echo "unknown editor workspace bootstrap mode" >&2
  exit 1
fi

bootstrap=$(mktemp -d "$volume/.editor-bootstrap.XXXXXX")
if [ "$depth" -eq 0 ]; then
  git clone --branch="$branch" -- "$repository" "$bootstrap/checkout"
else
  git clone --depth="$depth" --branch="$branch" -- "$repository" "$bootstrap/checkout"
fi
if [ "$mode" = copy-legacy ]; then
  if [ "$(legacy_git branch --show-current)" != "$branch" ]; then
    echo "legacy editor branch differs from the configured publication branch" >&2
    exit 1
  fi
  old_ref="refs/markata/legacy/$branch"
  git -c "safe.directory=$legacy_backup" \
    -C "$bootstrap/checkout" fetch --no-tags "$legacy_backup" "refs/heads/$branch:$old_ref"
  base=$(git -C "$bootstrap/checkout" merge-base HEAD "$old_ref")
  paths="$bootstrap/local-paths"
  git -C "$bootstrap/checkout" diff --name-only "$base" "$old_ref" > "$paths"
  legacy_git ls-files --modified --deleted --others --exclude-standard >> "$paths"
  legacy_git diff --cached --name-only >> "$paths"
  sort -u "$paths" > "$bootstrap/unique-paths"
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    case "$path" in
      /*|..|../*|*/../*|*/..) echo "unsafe legacy path" >&2; exit 1 ;;
    esac
    source="$legacy_backup/$path"
    target="$bootstrap/checkout/$path"
    if [ ! -e "$source" ] && [ ! -L "$source" ]; then
      echo "legacy checkout has a deleted path; review it before migration: $path" >&2
      exit 1
    fi
    if [ -L "$target" ]; then
      echo "origin has a symlink at a local draft path; review before migration: $path" >&2
      exit 1
    fi
    if [ -f "$source" ] && [ -f "$target" ] && cmp -s "$source" "$target"; then
      continue
    fi
    mkdir -p "$(dirname "$target")"
    cp -a "$source" "$target"
  done < "$bootstrap/unique-paths"
fi
chown -R 1000:1000 "$bootstrap/checkout"
if [ ! -d "$bootstrap/checkout/.git" ]; then
  echo "editor checkout bootstrap did not create a local Git directory" >&2
  exit 1
fi
mv "$bootstrap/checkout" "$checkout"
