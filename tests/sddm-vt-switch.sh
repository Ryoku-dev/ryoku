#!/usr/bin/env bash
# The console is switched before SDDM starts a session on Void (#1253).
set -euo pipefail

repo=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
script=$repo/ryoku/lockscreen/sddm/ryoku-vt-switch
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { printf 'sddm-vt-switch: %s\n' "$*" >&2; exit 1; }

grep -qF 'lockscreen/sddm/ryoku-vt-switch"' "$repo/release/packages/ryoku-desktop/payload.sh" ||
  fail "the desktop payload does not ship ryoku-vt-switch"

# The script pins PATH, so the stand-in chvt goes into a copy of it.
sed "s|^PATH=.*|PATH=$tmp:/usr/bin:/bin|; s/timeout 3/timeout 0.2/g" "$script" >"$tmp/run"
cat >"$tmp/chvt" <<STUB
#!/bin/sh
echo "\$1" >>"$tmp/calls"
[ -e "$tmp/hang" ] && { rm "$tmp/hang"; exec sleep 5; }
exit 0
STUB
chmod +x "$tmp/run" "$tmp/chvt"
calls() { [ -f "$tmp/calls" ] && tr '\n' ' ' <"$tmp/calls" || true; }

XDG_VTNR=8 "$tmp/run"
[ "$(calls)" = '8 ' ] || fail "expected one switch to 8, got: $(calls)"

rm -f "$tmp/calls"
env -u XDG_VTNR "$tmp/run"
XDG_VTNR='8; reboot' "$tmp/run"
[ -z "$(calls)" ] || fail "switched without a console number: $(calls)"

: >"$tmp/hang"
XDG_VTNR=7 "$tmp/run" || fail "a stuck switch blocked the login"
[ "$(calls)" = '7 7 ' ] || fail "a dropped switch was not asked for again: $(calls)"

printf 'sddm-vt-switch: PASS\n'
