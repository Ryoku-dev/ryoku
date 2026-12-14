#!/usr/bin/env bash
# Pack one Ryofiles commit, with its Go modules, so every edition builds the same
# bytes without a network. Publish the result as release v<version> on
# Ryoku-dev/ryofiles, then move the version and checksum in the three recipes.
set -euo pipefail

checkout=$(realpath -- "${1:?usage: make-source.sh CHECKOUT OUTDIR [COMMIT]}")
out=$(realpath -- "${2:?usage: make-source.sh CHECKOUT OUTDIR [COMMIT]}")
commit=$(git -C "$checkout" rev-parse "${3:-HEAD}^{commit}")
version=$(git -C "$checkout" show "$commit:VERSION" | tr -d '[:space:]').r$(git -C "$checkout" rev-list --count "$commit")
name=ryofiles-$version

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
git -C "$checkout" archive --prefix="$name/" "$commit" | tar -x -C "$work"
printf '%s\n' "$commit" > "$work/$name/REVISION"
rm -rf "$work/$name/docs/media"
(cd "$work/$name/backend" && GOWORK=off GOFLAGS='' go mod vendor)
tar --sort=name --owner=0 --group=0 --numeric-owner --mode=go-w \
  --mtime="@$(git -C "$checkout" log -1 --format=%ct "$commit")" -C "$work" -cf - "$name" |
  gzip -n9 > "$out/$name.tar.gz"
sha256sum "$out/$name.tar.gz"
