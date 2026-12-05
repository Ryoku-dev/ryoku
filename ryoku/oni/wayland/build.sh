#!/bin/sh
set -eu

pointer=${1:?usage: build.sh POINTER KEYBOARD}
keyboard=${2:?usage: build.sh POINTER KEYBOARD}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT HUP INT TERM
wayland-scanner client-header "$here/wlr-virtual-pointer-unstable-v1.xml" "$build/wlr-virtual-pointer-unstable-v1-client-protocol.h"
wayland-scanner private-code "$here/wlr-virtual-pointer-unstable-v1.xml" "$build/pointer-protocol.c"
# shellcheck disable=SC2086,SC2046
${CC:-cc} ${CFLAGS:-} $(pkg-config --cflags wayland-client) -I "$build" \
  "$here/pointer.c" "$build/pointer-protocol.c" ${LDFLAGS:-} $(pkg-config --libs wayland-client) -o "$pointer"
keyboard_xml="$here/../../dictation/proto/virtual-keyboard-unstable-v1.xml"
wayland-scanner client-header "$keyboard_xml" "$build/virtual-keyboard-unstable-v1-client-protocol.h"
wayland-scanner private-code "$keyboard_xml" "$build/keyboard-protocol.c"
# shellcheck disable=SC2086,SC2046
${CC:-cc} ${CFLAGS:-} $(pkg-config --cflags wayland-client) -c "$build/keyboard-protocol.c" -o "$build/keyboard-protocol.o"
# shellcheck disable=SC2086,SC2046
${CXX:-c++} -std=c++17 ${CXXFLAGS:-} $(pkg-config --cflags wayland-client xkbcommon) \
  -I "$build" -I "$here/../../dictation/src" "$here/keyboard.cpp" "$here/../../dictation/src/insert.cpp" \
  "$build/keyboard-protocol.o" ${LDFLAGS:-} $(pkg-config --libs wayland-client xkbcommon) -o "$keyboard"
