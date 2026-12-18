#!/usr/bin/env bash
# Build ryogami-web, the WebKitGTK layer-shell host for Wallpaper Engine web wallpapers.
#   build.sh [output-path]   default: ./ryogami-web
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
out="${1:-$here/ryogami-web}"
# shellcheck disable=SC2046  # intentional: split pkg-config's flags into argv
cc -O2 -Wall -Wextra -o "$out" "$here/ryogami-web.c" \
  $(pkg-config --cflags --libs gtk+-3.0 webkit2gtk-4.1 gtk-layer-shell-0) -lpthread
