#!/usr/bin/env bash
# A first start of the text editor without internet must still open the file.
# It used to stop at an empty window and then quit (#1285).
set -euo pipefail
cd "$(dirname "$0")/.."
command -v nvim >/dev/null || { echo "skip: nvim is not installed"; exit 0; }

d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
mkdir -p "$d/bin" "$d/config"
cp -R ryoku/apps/nvim "$d/config/nvim"
echo "hello from a text file" >"$d/a.txt"
printf '#!/bin/sh\necho "Could not resolve host" >&2\nexit 128\n' >"$d/bin/git"
chmod +x "$d/bin/git"

out=$(PATH="$d/bin:$PATH" XDG_CONFIG_HOME="$d/config" XDG_DATA_HOME="$d/data" \
  XDG_STATE_HOME="$d/state" XDG_CACHE_HOME="$d/cache" \
  timeout 20 nvim --headless "$d/a.txt" +'%print' +'qa!' 2>&1 </dev/null) || true

grep -q "hello from a text file" <<<"$out" || {
  echo "FAIL: the file did not open without internet:"
  echo "$out"
  exit 1
}
echo "ok: the file opens without internet"
