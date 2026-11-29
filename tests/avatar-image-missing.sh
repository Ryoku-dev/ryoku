#!/usr/bin/env bash
# AvatarImage must not hand a missing face-icon path to Qt's Image: every probe
# logs "Cannot open", and reload() replayed all of them on each revision (#977).
# The harness runs a real AvatarImage with no icon files, forces reloads, then
# points it at a real image to confirm existing icons still load.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/imports/Ryoku" "$tmp/empty" "$tmp/filled" "$tmp/runtime" "$tmp/config"
ln -s "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
cp "$root/ryoku/ui/grain.png" "$tmp/filled/.face"
sed -e "s|EMPTY_HOME|$tmp/empty|" -e "s|FILLED_HOME|$tmp/filled|" \
  "$root/tests/avatar-image-missing.qml" >"$tmp/shell.qml"

set +e
timeout 30s env XDG_RUNTIME_DIR="$tmp/runtime" XDG_CONFIG_HOME="$tmp/config" \
  QT_QPA_PLATFORM=offscreen QML_IMPORT_PATH="$tmp/imports" QML2_IMPORT_PATH="$tmp/imports" \
  qs -p "$tmp/shell.qml" >"$tmp/output" 2>&1
status=$?
set -e
cat "$tmp/output"
if [[ $status -ne 0 ]] || grep -q 'FAIL:' "$tmp/output" || ! grep -q 'PASS:' "$tmp/output"; then
  echo "avatar-image-missing: harness did not pass" >&2
  exit 1
fi
if grep -q 'Cannot open' "$tmp/output"; then
  echo "avatar-image-missing: a missing icon was still handed to Qt Image" >&2
  exit 1
fi
