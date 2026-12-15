#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd -- "$script_dir/../../../.." && pwd)
source "$script_dir/release-source.sh"

sources=${RYOKU_FETCH_SOURCES:?RYOKU_FETCH_SOURCES is required}
repo=${RYOKU_RYOMANAGER_REPO:-Ryoku-dev/ryomanager}
release=$(RYOKU_APP=ryomanager bash "$root/release/repo/resolve-ryotunes-release.sh")
mkdir -p "$sources"
work=$(mktemp -d "$sources/.fetch.XXXXXX")
trap 'rm -rf "$work"' EXIT
fetch_github_release_source "$repo" ryomanager "$work" "$release" '^v[0-9]+\.[0-9]+\.[0-9]+$'

tar -xzf "$RYOKU_FETCH_ARCHIVE_PATH" -C "$work"
source_dir="$work/ryomanager-$RYOKU_FETCH_VERSION"
# The release carries QML sources and vendored Go modules, so the RPM build needs no network.
[[ -f $source_dir/vendor/modules.txt && -f $source_dir/ui/Main.qml && -f $source_dir/ui/vendor/qml/Lithic/qmldir ]] || {
  printf 'fetch/ryomanager.sh: %s does not contain the expected source tree\n' \
    "$RYOKU_FETCH_ARCHIVE" >&2
  exit 1
}
mv "$RYOKU_FETCH_ARCHIVE_PATH" "$sources/"
printf '%s\n' "$RYOKU_FETCH_VERSION" > "$work/.version"
mv "$work/.version" "$sources/.version"
