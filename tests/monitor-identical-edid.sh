#!/usr/bin/env bash
# Fixture test for two displays that report the same EDID identity (#960): two
# units of one LG panel share make|model|serial, so every saved stanza used to
# resolve to the first of them, the second output was never claimed, and each
# login re-laid the desk out from DPI at highrr. Runs in fixture mode
# (RYOKU_MONITOR_JSON), so no live compositor is needed.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
mon="$here/../ryoku/hyprland/scripts/ryoku-monitor"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

conf="$tmp/monitors.lua"
export RYOKU_MONITORS_CONF="$conf"
export RYOKU_MONITORS_DIR="$tmp/profiles"
export RYOKU_MONITORS_APPLIED="$tmp/applied.json"
export RYOKU_MONITORS_USER="$tmp/none-user.lua"
export RYOKU_MONITOR_VM=0
export RYOKU_CLAMSHELL_LID_EVENT_STATE="$tmp/clamshell.lid"
export RYOKU_CLAMSHELL_PANEL_STATE="$tmp/clamshell.panels"
export RYOKU_LID_STATE_GLOB="$tmp/lid-switch"
export RYOKU_MONITOR_TOGGLE_STATE="$tmp/toggle.json"

fail() { echo "FAIL: $1" >&2; exit 1; }
has() { grep -qF -- "$2" "$1" || fail "$3"; }

desk() { # $1 = DP-1 serial, $2 = HDMI-A-1 serial
  cat <<JSON
[
  {"name":"DP-1","make":"LG Electronics","model":"LG FULL HD","serial":"$1","width":1920,"height":1080,"refreshRate":74.97,"x":-1920,"y":0,"scale":1.0,"transform":0,"vrr":false,"disabled":false,"focused":false,"mirrorOf":"none","physicalWidth":480,"physicalHeight":270,"availableModes":["1920x1080@74.97Hz","1920x1080@60.00Hz","1024x768@75.03Hz"],"colorManagementPreset":"srgb","sdrBrightness":1.0},
  {"name":"HDMI-A-1","make":"LG Electronics","model":"LG FULL HD","serial":"$2","width":1920,"height":1080,"refreshRate":74.97,"x":0,"y":0,"scale":1.0,"transform":0,"vrr":false,"disabled":false,"focused":true,"mirrorOf":"none","physicalWidth":480,"physicalHeight":270,"availableModes":["1920x1080@74.97Hz","1920x1080@60.00Hz","1024x768@75.03Hz"],"colorManagementPreset":"srgb","sdrBrightness":1.0}
]
JSON
}
desk 0x01010101 0x01010101 >"$tmp/twins.json"
desk 0x01010101 0x01010102 >"$tmp/fixed.json"
printf '[]\n' >"$tmp/none.json"

layout='[
  {"output":"DP-1","mode":"1920x1080@74.97","position":"-1920x0","scale":1,"transform":0,"vrr":0,"mirror":"none","disabled":false},
  {"output":"HDMI-A-1","mode":"1920x1080@74.97","position":"0x0","scale":1,"transform":0,"vrr":0,"mirror":"none","disabled":false}
]'
login() { RYOKU_MONITOR_JSON="$tmp/$1" "$mon" autoscale 2>&1; }

# --- twins: each saved stanza claims its own output, the connector breaking
# the identity tie, so the applied layout is recalled as it was set. ----------
RYOKU_MONITOR_JSON="$tmp/twins.json" "$mon" apply "$layout" >/dev/null
out="$(login twins.json)"
grep -qF 'recalled the applied layout' <<<"$out" \
  || fail "two identical panels did not recall the applied layout: $out"
has "$conf" 'output = "DP-1", mode = "1920x1080@74.97", position = "-1920x0"' \
  "DP-1 lost its applied mode or position"
has "$conf" 'output = "HDMI-A-1", mode = "1920x1080@74.97", position = "0x0"' \
  "HDMI-A-1 lost its applied mode or position"

# --- the same twins, saved stanzas in the other order: still one each. -------
jq '.monitors |= reverse' "$RYOKU_MONITORS_APPLIED" >"$tmp/rev.json"
mv "$tmp/rev.json" "$RYOKU_MONITORS_APPLIED"
out="$(login twins.json)"
grep -qF 'recalled the applied layout' <<<"$out" \
  || fail "the saved order decided whether identical panels matched: $out"
has "$conf" 'output = "DP-1", mode = "1920x1080@74.97", position = "-1920x0"' \
  "a reversed saved order swapped the identical panels"

# --- a changed identity is adopted on the next Apply instead of leaving the
# saved layout keyed to the old one forever. ----------------------------------
stale="$(jq -c 'map(. + {id: "LG Electronics|LG FULL HD|0x01010101"})' <<<"$layout")"
RYOKU_MONITOR_JSON="$tmp/fixed.json" "$mon" apply "$stale" >/dev/null
[[ $(jq -r '.monitors[] | select(.output == "HDMI-A-1") | .id' "$RYOKU_MONITORS_APPLIED") == "LG Electronics|LG FULL HD|0x01010102" ]] \
  || fail "Apply kept a stale identity for a connector whose display changed"
out="$(login fixed.json)"
grep -qF 'recalled the applied layout' <<<"$out" \
  || fail "a re-keyed layout was not recalled: $out"

# --- no output enumerated yet at login: the last layout file is kept. --------
before="$(cat "$conf")"
login none.json >/dev/null
[[ $(cat "$conf") == "$before" ]] || fail "a login with no outputs yet rewrote monitors.lua"

echo "monitor-identical-edid: twins recall one-to-one, re-key on apply, empty login keeps the file"
