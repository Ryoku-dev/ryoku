#!/usr/bin/env bash
# The live ISO reads the prebuilt image into memory while the installer asks its
# questions (installation/iso/airootfs/usr/local/bin/ryoku-image-warm). It must
# do so only when the image fits with 2 GiB to spare, never when the ISO is
# already in memory, and quietly do nothing on an ISO without an image.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
warm="$here/../installation/iso/airootfs/usr/local/bin/ryoku-image-warm"
fail() { echo "FAIL: $1" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/image"
head -c $((1024 * 1024)) /dev/zero >"$tmp/image/0.tar.zst"
head -c $((1024 * 1024)) /dev/zero >"$tmp/image/1.tar.zst"

run() { # run AVAILABLE_KIB [env...]
  printf 'MemTotal: 99999999 kB\nMemAvailable: %s kB\n' "$1" >"$tmp/meminfo"
  shift
  env RYOKU_IMAGE_DIR="$tmp/image" RYOKU_MEMINFO="$tmp/meminfo" \
    RYOKU_COPYTORAM_DIR="$tmp/none" "$@" bash "$warm"
}

out=$(run $((2 * 1024 * 1024 + 4096)))
[[ $out == *"reading 2 MiB"*"done"* ]] || fail "it did not read an image that fits: $out"
out=$(run $((2 * 1024 * 1024)))
[[ $out == *skipped* ]] || fail "it read an image that leaves less than 2 GiB free: $out"
mkdir "$tmp/copytoram"
out=$(run 99999999 RYOKU_COPYTORAM_DIR="$tmp/copytoram")
[[ $out == *"already in memory"* ]] || fail "it read an image the ISO already holds in memory: $out"
out=$(run 99999999 RYOKU_IMAGE_DIR="$tmp/empty")
[[ -z $out ]] || fail "it was not silent on an ISO without an image: $out"
grep -qF 'systemctl stop ryoku-image-warm.service' "$here/../installation/backend/lib/offline.sh" \
  || fail "the installer does not stop the read-ahead before unpacking"

echo "image-warm: OK"
