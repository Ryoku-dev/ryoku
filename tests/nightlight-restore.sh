#!/usr/bin/env bash
# Simulate a slow compositor, a failed restore and a toggle during login.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
script="$root/ryoku/shell/scripts/ryoku-cmd-nightlight"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export PATH="$tmp:$PATH" XDG_STATE_HOME="$tmp"
cat >"$tmp/ryoku" <<'STUB'
#!/usr/bin/env bash
case "$2" in
  caps)
    if [[ -e $XDG_STATE_HOME/slow ]]; then rm "$XDG_STATE_HOME/slow"; exit 1; fi
    echo '{"nightLightProcess":"test-light"}'
    ;;
  act)
    echo "$3 ${4:-}" >>"$XDG_STATE_HOME/attempts"
    [[ ! -e $XDG_STATE_HOME/fail ]]
    ;;
esac
STUB
cat >"$tmp/sleep" <<'STUB'
#!/usr/bin/env bash
if [[ -e $XDG_STATE_HOME/disable ]]; then rm -f "$XDG_STATE_HOME/ryoku-nightlight-enabled"; fi
STUB
printf '#!/bin/sh\nexit 0\n' >"$tmp/notify-send"
chmod +x "$tmp/"{ryoku,sleep,notify-send}
marker="$tmp/ryoku-nightlight-enabled"
echo 3450 >"$tmp/ryoku-nightlight"
touch "$marker" "$tmp/slow"
"$script" restore
[[ $(cat "$tmp/attempts") == 'nightlight.on 3450' ]]
touch "$tmp/fail"
"$script" restore 2>/dev/null || true
[[ -f $marker ]]
touch "$tmp/disable" "$tmp/slow"
: >"$tmp/attempts"
"$script" restore
[[ ! -f $marker && ! -s $tmp/attempts ]]
if "$script" on 2200 2>/dev/null; then exit 1; fi
[[ ! -f $marker ]]
echo "PASS: login waits for the night light backend and respects the saved preference"
