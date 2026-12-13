#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd -- "$script_dir/../../../.." && pwd)
source "$script_dir/release-source.sh"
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

case ${RYOKU_CHANNEL:-local} in
  testing|unstable-dev)
    tag=$(jq -er 'select(.draft == false) | .tag_name' <<<"$release")
    [[ $tag == v* ]] || die 'invalid release tag'
    version=${tag#v}
    commit=$(jq -er '.ryoku_commit' <<<"$release")
    bash "$root/release/repo/ryotunes-source.sh" "$version" "$commit" "$sources"
    printf '%s\n' "$version" > "$work/.version"
    mv "$work/.version" "$sources/.version"
    exit 0
    ;;
esac

for tool in tar gzip pnpm; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is required"
done

fetch_github_release_source "$repo" ryotunes "$work" "$release" '^v1\.[0-9]+\.[0-9]+$'
version=$RYOKU_FETCH_VERSION
tar -xzf "$RYOKU_FETCH_ARCHIVE_PATH" -C "$work"
source_dir="$work/ryotunes-$version"
[[ -f $source_dir/Cargo.lock && -f $source_dir/ui/pnpm-lock.yaml ]] \
  || die "$RYOKU_FETCH_ARCHIVE does not contain the expected source tree"
grep -Eq "^version = \"$version\"$" "$source_dir/Cargo.toml" \
  || die "$RYOKU_FETCH_ARCHIVE Cargo workspace version does not match $version"

(
  cd "$source_dir/ui"
  pnpm install --frozen-lockfile \
    --virtual-store-dir=node_modules/.pnpm \
    --config.prefer-symlinked-executables=true
  rm -f node_modules/.modules.yaml node_modules/.pnpm-workspace-state-v1.json
  rm -rf .svelte-kit build
  tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner \
    --format=pax \
    --pax-option=exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime \
    -cf - node_modules |
    gzip -n > "$work/ryotunes-$version-node_modules.tar.gz"
)
mv "$RYOKU_FETCH_ARCHIVE_PATH" "$work/ryotunes-$version-node_modules.tar.gz" "$sources/"
printf '%s\n' "$version" > "$work/.version"
mv "$work/.version" "$sources/.version"
