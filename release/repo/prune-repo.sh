#!/usr/bin/env bash
# Delete what a published [ryoku] directory no longer needs, one build late: a
# box that synced the previous db minutes ago is still downloading the packages
# it names. A missing .sig answers with a web page, which pacman reports as
# "Exceeded the maximum allowed file size (16384)".
#
#   prune-repo.sh names <remote>                 packages the live db lists
#   prune-repo.sh prune <src> <remote> <names>   delete all but src and those
#
# Run `names` before the new db goes up, `prune` after it.
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

case ${1:-}:$# in
  names:2)
    rclone copyto "${2%/}/ryoku.db" "$work/db" 2>/dev/null || true
    [[ -s $work/db ]] || exit 0 # a new directory has no previous db
    mkdir "$work/x"
    bsdtar -xf "$work/db" -C "$work/x"
    find "$work/x" -name desc -exec awk '/^%FILENAME%$/ { getline; print; nextfile }' {} + \
      | sort -u
    ;;
  prune:4)
    src=$2 remote=${3%/}
    [[ -s $src/ryoku.db ]] || { echo "prune-repo.sh: $src holds no ryoku.db" >&2; exit 1; }
    {
      find "$src" -maxdepth 1 \( -type f -o -type l \) -printf '%f\n'
      sed -n 's/.*/&\n&.sig/p' "$4"
      printf '%s\n' release.json status.json
    } | sort -u > "$work/keep"
    rclone lsf "$remote/" --files-only | sort -u | comm -23 - "$work/keep" > "$work/stale"
    [[ -s $work/stale ]] || exit 0
    rclone delete "$remote/" --files-from-raw "$work/stale"
    ;;
  *)
    sed -n '2,11p' "$0" >&2
    exit 2
    ;;
esac
