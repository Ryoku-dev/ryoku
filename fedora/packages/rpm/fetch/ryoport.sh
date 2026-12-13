#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd -- "$script_dir/../../../.." && pwd)
source "$script_dir/release-source.sh"

sources=${RYOKU_FETCH_SOURCES:?RYOKU_FETCH_SOURCES is required}

command -v tar >/dev/null 2>&1 || {
  printf 'fetch/ryoport.sh: tar is required\n' >&2
  exit 1
}

repo=${RYOKU_RYOPORT_REPO:-Ryoku-dev/ryoport}
release=$(RYOKU_APP=ryoport bash "$root/release/repo/resolve-ryotunes-release.sh")
case ${RYOKU_CHANNEL:-local} in
  testing|unstable-dev) pattern='^v2\.[0-9]+\.[0-9]+$' ;;
  *) pattern='^v1\.[0-9]+\.[0-9]$' ;;
esac
mkdir -p "$sources"
work=$(mktemp -d "$sources/.fetch.XXXXXX")
trap 'rm -rf "$work"' EXIT
fetch_github_release_source "$repo" ryoport "$work" "$release" "$pattern"

tar -xzf "$RYOKU_FETCH_ARCHIVE_PATH" -C "$work"
source_dir="$work/ryoport-$RYOKU_FETCH_VERSION"
[[ -f $source_dir/go.mod && -f $source_dir/vendor/modules.txt && \
   -f $source_dir/cmd/ryoport/main.go ]] && \
  grep -qxF "const Version = \"$RYOKU_FETCH_VERSION\"" "$source_dir/internal/version/version.go" || {
  printf 'fetch/ryoport.sh: %s does not contain the expected vendored source tree\n' \
    "$RYOKU_FETCH_ARCHIVE" >&2
  exit 1
}
mv "$RYOKU_FETCH_ARCHIVE_PATH" "$sources/"
printf '%s\n' "$RYOKU_FETCH_VERSION" > "$work/.version"
mv "$work/.version" "$sources/.version"
