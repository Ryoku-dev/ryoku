#!/bin/sh
set -efu
out=${1:?output binary required}
here=$(cd "$(dirname "$0")" && pwd)
dictation="$here/../../dictation"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cflags=$(pkg-config --cflags wayland-client xkbcommon)
libs=$(pkg-config --libs wayland-client xkbcommon)

set --
for xml in "$dictation/proto/virtual-keyboard-unstable-v1.xml" "$here/wlr-virtual-pointer-unstable-v1.xml"; do
    name=$(basename "$xml" .xml)
    wayland-scanner client-header "$xml" "$tmp/$name-client-protocol.h"
    wayland-scanner private-code "$xml" "$tmp/$name.c"
    # shellcheck disable=SC2086
    "${CC:-cc}" ${CPPFLAGS:-} ${CFLAGS:--O2} $cflags -c "$tmp/$name.c" -o "$tmp/$name.o"
    set -- "$@" "$tmp/$name.o"
done
# shellcheck disable=SC2086
"${CXX:-c++}" -std=c++20 ${CPPFLAGS:-} ${CXXFLAGS:--O2} $cflags -I"$tmp" -I"$dictation/src" \
    "$here/input.cpp" "$dictation/src/insert.cpp" "$@" \
    ${LDFLAGS:-} $libs -o "$tmp/helper"
install -Dm755 "$tmp/helper" "$out"
