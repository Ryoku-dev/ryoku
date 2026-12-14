#!/usr/bin/env bash
# The [ryoku] prune keeps the previous build's packages for boxes that are still
# downloading it, and drops the build before that.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
for tool in rclone bsdtar; do
  command -v "$tool" >/dev/null || { echo "SKIP: $tool is not installed"; exit 0; }
done
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
live=$work/live
mkdir "$live"

# build <version>: a repository holding a moving package and a pinned one
build() {
  local out=$work/build-$1 name
  mkdir -p "$out"
  for name in "ryoku-$1" gpk-1; do
    mkdir -p "$work/db-$1/$name"
    printf '%%FILENAME%%\n%s.pkg.tar.zst\n\n%%NAME%%\nx\n' "$name" > "$work/db-$1/$name/desc"
    touch "$out/$name.pkg.tar.zst" "$out/$name.pkg.tar.zst.sig"
  done
  bsdtar -czf "$out/ryoku.db" -C "$work/db-$1" .
}

publish() {
  build "$1"
  "$root/release/repo/prune-repo.sh" names "$live" > "$work/replaced"
  cp "$work/build-$1"/* "$live/"
  "$root/release/repo/prune-repo.sh" prune "$work/build-$1" "$live" "$work/replaced"
}

expect() {
  local got want
  got=$(find "$live" -name 'ryoku-*.pkg.tar.zst*' -printf '%f\n' | sort | paste -sd' ')
  want=$(for v in "$@"; do printf 'ryoku-%s.pkg.tar.zst\nryoku-%s.pkg.tar.zst.sig\n' "$v" "$v"; done | sort | paste -sd' ')
  [[ $got == "$want" ]] || { echo "FAIL: live holds '$got', want '$want'"; exit 1; }
  [[ -e $live/gpk-1.pkg.tar.zst.sig && -e $live/status.json && -e $live/ryoku.db ]] \
    || { echo "FAIL: the prune took a file the repository needs"; exit 1; }
}

touch "$live/status.json"
publish 1; expect 1
publish 2; expect 1 2
publish 3; expect 2 3
echo "repo-prune: OK"
