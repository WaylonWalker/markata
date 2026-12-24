git_dir="$1/.git"
objects="$git_dir/objects"
refs="$git_dir/refs"
sync_refs="$refs/markata-sync"

for dir in "$git_dir" "$objects" "$refs"; do
  if [ ! -d "$dir" ] || [ -L "$dir" ]; then
    echo "Hosted editor publishing requires a checkout with a local Git directory: $dir" >&2
    exit 1
  fi
done

if [ -L "$git_dir/config" ] || [ -L "$sync_refs" ]; then
  echo "Hosted editor publishing requires local Git config and sync refs" >&2
  exit 1
fi

# Git applies sharedRepository to new objects and refs. Repair existing
# directories too, since a retained checkout may have been created by root.
git -c "safe.directory=$1" -C "$1" config --local core.sharedRepository group
mkdir -p "$sync_refs"
chgrp 1000 "$git_dir" "$refs"
chmod g+rwxs "$git_dir"
chmod g+x "$refs"
find "$objects" "$sync_refs" -xdev -type d -exec chgrp 1000 {} +
find "$objects" "$sync_refs" -xdev -type d -exec chmod g+rwxs {} +
