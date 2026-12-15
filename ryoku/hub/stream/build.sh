#!/bin/sh
set -efu
here=$(cd "$(dirname "$0")" && pwd)
out=${1:?output binary required}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
deps="libpipewire-0.3 libswscale libavcodec libavutil"
# shellcheck disable=SC2046,SC2086
"${CC:-cc}" -std=gnu11 ${CPPFLAGS:-} ${CFLAGS:--O2} $(pkg-config --cflags $deps libdrm) \
    "$here/stream.c" ${LDFLAGS:-} $(pkg-config --libs $deps) -o "$tmp/stream"
install -Dm755 "$tmp/stream" "$out"
