#!/usr/bin/env bash
# The launcher's own variants (hero, main, okshell) in the four styles: words must not overlap,
# spill or leave their shape. shell-style-faults.sh draws only the launcher the reader picked
# (Orpheus's by default), so this runs its harness with launcher-variants-probe.qml as the
# surface list. Arguments and SHELL_STYLE_PICTURES are the same as there.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
tree="$(mktemp -d)"
trap 'rm -rf "$tree"' EXIT
mkdir -p "$tree/tests/ui"
ln -s "$repo/ryoku" "$tree/ryoku"
ln -s "$repo/docs" "$tree/docs"
cp "$here/shell-style-faults.sh" "$here/style-faults.js" "$tree/tests/ui/"
cp "$here/launcher-variants-probe.qml" "$tree/tests/ui/shell-style-faults.qml"
bash "$tree/tests/ui/shell-style-faults.sh" "$@"
