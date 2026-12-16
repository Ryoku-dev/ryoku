#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd -- "$script_dir/../../../.." && pwd)
sources=${RYOKU_FETCH_SOURCES:?RYOKU_FETCH_SOURCES is required}

die() {
  printf 'fetch/ryotunes.sh: %s\n' "$*" >&2
  exit 1
}

repo=${RYOKU_RYOTUNES_REPO:-Ryoku-dev/ryotunes}
release=$(RYOKU_APP=ryotunes bash "$root/release/repo/resolve-ryotunes-release.sh") \
  || die "could not resolve a $repo release"
mkdir -p "$sources"
work=$(mktemp -d "$sources/.fetch.XXXXXX")
trap 'rm -rf "$work"' EXIT

# Both channels build Ryotunes 2 from the tag commit the resolver verified on
# the channel's branch; a Ryotunes 1 release has no Go tree and is refused.
tag=$(jq -er 'select(.draft == false) | .tag_name' <<<"$release")
[[ $tag =~ ^v2\.[0-9]+\.[0-9]+$ ]] || die "release $tag is not a Ryotunes 2 release"
version=${tag#v}
commit=$(jq -er '.ryoku_commit' <<<"$release")
bash "$root/release/repo/ryotunes-source.sh" "$version" "$commit" "$sources"
# Ryotunes takes its update track at link time: a stable release follows
# releases, a prerelease follows prereleases.
jq -r '.prerelease == true' <<<"$release" > "$sources/ryotunes-prerelease"
printf '%s\n' "$version" > "$work/.version"
mv "$work/.version" "$sources/.version"
