#!/usr/bin/env bash
# Hyprdrive follows the release track: stable packages build its main branch,
# testing its unstable-dev, and a stable release never adopts testing's build.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

pkgbuild_branch() {
  RYOKU_CHANNEL=$1 bash -c 'source "$1" >/dev/null 2>&1; printf "%s\n" "${source[0]##*#branch=}"' \
    _ "$root/release/packages/ryoku-hyprdrive/PKGBUILD"
}

# The fetch hook stops at the clone: a stand-in git records its arguments.
mkdir -p "$work/bin"
printf '#!/bin/sh\nprintf "%%s\\n" "$@" > "%s/git-args"\nexit 1\n' "$work" > "$work/bin/git"
chmod +x "$work/bin/git"
fedora_branch() {
  rm -f "$work/git-args"
  PATH="$work/bin:$PATH" RYOKU_CHANNEL=$1 RYOKU_FETCH_TREE="$work/tree" \
    bash "$root/fedora/packages/rpm/fetch/ryoku-hyprdrive.sh" >/dev/null 2>&1 || true
  grep -A1 -x -- --branch "$work/git-args" | tail -n1
}

for pair in stable:main testing:unstable-dev unstable-dev:unstable-dev; do
  channel=${pair%%:*} want=${pair#*:}
  [[ $(pkgbuild_branch "$channel") == "$want" ]] || fail "the $channel PKGBUILD does not build Hyprdrive's $want"
  [[ $(fedora_branch "$channel") == "$want" ]] || fail "the $channel Fedora fetch does not take Hyprdrive's $want"
done

grep -qF -- "--filter '- ryoku-hyprdrive-*'" "$root/.github/workflows/publish-repo.yml" \
  || fail "a stable Arch release adopts testing's ryoku-hyprdrive"
grep -qF -- "--filter '- ryoku-hyprdrive-*.rpm'" "$root/.github/workflows/publish-repo-fedora.yml" \
  || fail "a stable Fedora release adopts testing's ryoku-hyprdrive"
echo "PASS: Hyprdrive follows the release track"
