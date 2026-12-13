#!/usr/bin/env bash
# Testing Ryotunes releases can have an empty source asset. Build a source
# archive from the exact release commit verified by the channel resolver.
set -euo pipefail

version=${1:?expected Ryotunes version}
commit=${2:?expected release commit}
out=${3:?expected source directory}
repo=${RYOKU_RYOTUNES_REPO:-Ryoku-dev/ryotunes}
die() { printf 'ryotunes-source.sh: %s\n' "$*" >&2; exit 1; }

[[ $version =~ ^2\.[0-9]+\.[0-9]+$ && $commit =~ ^[0-9a-f]{40}$ ]] \
  || die 'invalid testing release version or commit'
[[ $repo =~ ^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$ ]] || die 'invalid source repository'
mkdir -p "$out"
work=$(mktemp -d "$out/.ryotunes.XXXXXX")
trap 'rm -rf "$work"' EXIT
name=ryotunes-$version
git init -q "$work/git"
git -C "$work/git" -c fetch.fsckObjects=true fetch -q --no-tags --depth=1 \
  "https://github.com/$repo.git" "$commit"
[[ $(git -C "$work/git" rev-parse --verify 'FETCH_HEAD^{commit}') == "$commit" ]] \
  || die 'fetched object differs from the selected release'
git -C "$work/git" archive --prefix="$name/" "$commit" | tar -xf - -C "$work"
(
  cd "$work/$name"
  [[ $(<VERSION) == "$version" ]] || die 'VERSION differs from the selected release'
  grep -qxF 'module github.com/ryoku-dev/ryotunes' go.mod || die 'unexpected Go module'
  sha256sum go.mod go.sum > ../dependencies.sha256
  export GOWORK=off GOTOOLCHAIN=local
  go mod vendor
  go mod verify >&2
  sha256sum -c --status ../dependencies.sha256 || die 'vendoring changed the release dependency files'
  [[ -s vendor/modules.txt ]] || die 'no vendored dependencies'
)
tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner \
  -C "$work" -cf - "$name" | gzip -n > "$work/source.tar.gz"
mv -f "$work/source.tar.gz" "$out/$name.tar.gz"
