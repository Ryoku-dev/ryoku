#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
TUNE="$ROOT/system/hardware/bluetooth/ryoku-bluetooth-tune"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
CONF="$WORK/main.conf"

cat >"$CONF" <<'EOF'
[General]
#Experimental = false
FastConnectable = false
# JustWorksRepairing = never
MultiProfile = single
#AlwaysPairable = false
Name = keep-me

[Policy]
AutoEnable = false
EOF

RYOKU_BT_MAIN_CONF="$CONF" "$TUNE" >/dev/null
cp "$CONF" "$WORK/first-run.conf"
RYOKU_BT_MAIN_CONF="$CONF" "$TUNE" >/dev/null

if ! cmp -s "$WORK/first-run.conf" "$CONF"; then
  printf 'Bluetooth tuning is not idempotent\n' >&2
  diff -u "$WORK/first-run.conf" "$CONF" >&2 || true
  exit 1
fi

assert_one() {
  local setting=$1
  if [[ $(grep -Fxc "$setting" "$CONF") -ne 1 ]]; then
    printf 'expected one %q in tuned main.conf\n' "$setting" >&2
    cat "$CONF" >&2
    exit 1
  fi
}

assert_one 'Experimental = true'
assert_one 'FastConnectable = true'
assert_one 'JustWorksRepairing = always'
assert_one 'MultiProfile = multiple'
assert_one 'AlwaysPairable = true'
assert_one 'AutoEnable = true'
assert_one 'Name = keep-me'

# The package hooks restart bluetoothd only when the tune rewrote main.conf: a
# restart on every upgrade drops every connected device (#1148).
mkdir -p "$WORK/bin" "$WORK/systemd"
cat >"$WORK/bin/ryoku-bluetooth-tune" <<'EOF'
#!/bin/sh
echo "ryoku-bluetooth-tune: $TUNE_SAYS"
EOF
cat >"$WORK/bin/systemctl" <<'EOF'
#!/bin/sh
echo "systemctl $*" >>"$HOOK_LOG"
EOF
cat >"$WORK/bin/sv" <<'EOF'
#!/bin/sh
[ "$1" = status ] && { echo "run: $2"; exit 0; }
echo "sv $*" >>"$HOOK_LOG"
EOF
chmod +x "$WORK/bin"/*
fedora_hook="$WORK/fedora-post"
awk '/^case "\$\(\/usr\/bin\/ryoku-bluetooth-tune/,/^esac/' "$ROOT/fedora/packages/rpm/ryoku-desktop.spec" |
  sed "s|/usr/bin/|$WORK/bin/|" >"$fedora_hook"
[[ -s $fedora_hook ]] || { printf 'Fedora %%post lost its bluetooth tune step\n' >&2; exit 1; }
hook_restarts() {
  : >"$WORK/hook.log"
  export HOOK_LOG="$WORK/hook.log" TUNE_SAYS=$1 RYOKU_SYSTEMD_RUNTIME_DIR="$WORK/systemd"
  PATH="$WORK/bin:$PATH" sh -c '. "$1"; _bluetooth_tune' _ "$ROOT/release/packages/ryoku-desktop/ryoku-desktop.install"
  PATH="$WORK/bin:$PATH" sh "$fedora_hook"
  PATH="$WORK/bin:$PATH" sh -c '. "$1"; tune_bluetooth' _ "$ROOT/void/packages/srcpkgs/ryoku-desktop/INSTALL"
  grep -c 'restart' "$WORK/hook.log" || true
}
[[ $(hook_restarts "/etc/bluetooth/main.conf already tuned; no change") == 0 ]] || {
  printf 'an upgrade that changed nothing restarted bluetoothd\n' >&2; cat "$WORK/hook.log" >&2; exit 1; }
[[ $(hook_restarts "tuned /etc/bluetooth/main.conf") == 3 ]] || {
  printf 'a retuned main.conf did not restart bluetoothd on every edition\n' >&2; cat "$WORK/hook.log" >&2; exit 1; }

printf 'Bluetooth tuning checks passed\n'
