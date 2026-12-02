#!/usr/bin/env bash
# ryoku-hw-laptop's last fallback is an ACPI lid under /proc/acpi/button/lid.
# It must hold on a bash without compgen (Nix patches the script onto one):
# unknown chassis, no battery, no input lid switch, so only the lid dir decides.
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
script="$here/system/hardware/power/ryoku-hw-laptop"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/ps" "$tmp/lid/LID0" "$tmp/empty"
echo 2 >"$tmp/chassis"

status() {
  RYOKU_CHASSIS_TYPE_FILE="$tmp/chassis" RYOKU_POWER_SUPPLY_DIR="$tmp/ps" \
    RYOKU_INPUT_NAME_GLOB="$tmp/no-input/event*/device/name" RYOKU_LID_DIR="$1" \
    bash -c 'enable -n compgen; . "$0" status' "$script" 2>&1
}

[[ $(status "$tmp/lid") == laptop ]] || { echo "FAIL: an ACPI lid was not a laptop" >&2; exit 1; }
[[ $(status "$tmp/empty") == desktop ]] || { echo "FAIL: an empty lid dir was a laptop" >&2; exit 1; }
[[ $(status "$tmp/missing") == desktop ]] || { echo "FAIL: a missing lid dir was a laptop" >&2; exit 1; }

echo "PASS: ryoku-hw-laptop finds an ACPI-only lid without compgen"
