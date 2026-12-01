#!/usr/bin/env bash
# ryoku-avrcp-status reports playback and does not take the play or pause keys.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
helper="$ROOT/system/hardware/bluetooth/ryoku-avrcp-status"
unit="$ROOT/ryoku/shell/systemd/user/ryoku-avrcp-status.service"
run="$ROOT/void/init/user/ryoku-avrcp-status/run"

fail() { echo "avrcp-status: $*" >&2; exit 1; }

[[ -x $helper ]] || fail "helper is not executable"
python3 -m py_compile "$helper"
"$helper" --self-check

for flag in CanPlay CanPause CanControl; do
	grep -q "\"$flag\": dbus.Boolean(False)" "$helper" \
		|| fail "$flag is not forced false"
done

grep -q '^ExecStart=/usr/bin/ryoku-avrcp-status$' "$unit" || fail "unit ExecStart drifted"
grep -q '^ConditionUser=!@system$' "$unit" || fail "unit can start for a system account"
grep -q 'bluetooth.service' "$unit" && fail "unit orders against system bluetooth.service"
grep -q 'ConditionPathExists' "$unit" && fail "unit skips startup when no adapter is present"
grep -q 'No players found' "$helper" || fail "a missing player is not told from another failure"
grep -q 'registered\["paths"\]' "$helper" && fail "a remembered adapter path can skip re-registration"
grep -qF 'ryoku-avrcp-status' "$run" || fail "runit service does not exec the helper"
grep -q 'sv down' "$run" && fail "runit service parks when no adapter is present"

echo "avrcp-status checks passed"
