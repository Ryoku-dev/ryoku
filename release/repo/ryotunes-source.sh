#!/usr/bin/env bash
# Ryotunes 2 releases can have an empty source asset. Build a source
# archive from the exact release commit verified by the channel resolver.
set -euo pipefail

version=${1:?expected Ryotunes version}
commit=${2:?expected release commit}
out=${3:?expected source directory}
repo=${RYOKU_RYOTUNES_REPO:-Ryoku-dev/ryotunes}
die() { printf 'ryotunes-source.sh: %s\n' "$*" >&2; exit 1; }

# one lost connection used to end the whole publish
retry_download() {
  "$@" && return
  sleep 10
  "$@" && return
  sleep 20
  "$@"
}

[[ $version =~ ^2\.[0-9]+\.[0-9]+$ && $commit =~ ^[0-9a-f]{40}$ ]] \
  || die 'invalid Ryotunes 2 release version or commit'
[[ $repo =~ ^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$ ]] || die 'invalid source repository'
mkdir -p "$out"
work=$(mktemp -d "$out/.ryotunes.XXXXXX")
trap 'rm -rf "$work"' EXIT
name=ryotunes-$version
git init -q "$work/git"
retry_download git -C "$work/git" -c fetch.fsckObjects=true fetch -q --no-tags --depth=1 \
  "https://github.com/$repo.git" "$commit"
[[ $(git -C "$work/git" rev-parse --verify 'FETCH_HEAD^{commit}') == "$commit" ]] \
  || die 'fetched object differs from the selected release'
git -C "$work/git" archive --prefix="$name/" "$commit" | tar -xf - -C "$work"
(
  cd "$work/$name"
  # Ryotunes tags a release without a commit, so VERSION holds the floor of its
  # line. Write the tag's version, as Ryotunes' own release build does.
  committed=$(<VERSION)
  [[ ${committed%%.*} == 2 && $(printf '%s\n' "$committed" "$version" | sort -V | tail -n1) == "$version" ]] \
    || die "VERSION $committed is not on the line of release $version"
  printf '%s\n' "$version" > VERSION
  grep -qxF 'module github.com/ryoku-dev/ryotunes' go.mod || die 'unexpected Go module'
  sha256sum go.mod go.sum > ../dependencies.sha256
  export GOWORK=off GOTOOLCHAIN=local
  retry_download go mod vendor
  go mod verify >&2
  sha256sum -c --status ../dependencies.sha256 || die 'vendoring changed the release dependency files'
  [[ -s vendor/modules.txt ]] || die 'no vendored dependencies'
)
tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner \
  -C "$work" -cf - "$name" | gzip -n > "$work/source.tar.gz"
mv -f "$work/source.tar.gz" "$out/$name.tar.gz"
