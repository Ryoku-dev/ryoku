#!/usr/bin/env bash
# ryoku-media: the shell's player gets the key, playerctl is only the fallback,
# and one headphone tap acts once while quick skips all count.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/run"
export PATH="$tmp/bin:$PATH" XDG_RUNTIME_DIR="$tmp/run" LOG="$tmp/log" REPLY_FILE="$tmp/reply"

cat >"$tmp/bin/ryoku-shell" <<'SH'
#!/usr/bin/env bash
[[ -f $REPLY_FILE ]] || { echo "err no shell" >&2; exit 1; }
echo "shell ${*:3}" >>"$LOG"
[[ $(<"$REPLY_FILE") != hang ]] || exec sleep 5
cat "$REPLY_FILE"
SH
cat >"$tmp/bin/playerctl" <<'SH'
#!/usr/bin/env bash
echo "playerctl $*" >>"$LOG"
SH
chmod +x "$tmp/bin/"*

failed=0
# check <message> <reply or -> <expected status> <expected log> <commands...>
check() {
	local message=$1 reply=$2 want_status=$3 want=$4 status=0 got cmd
	shift 4
	rm -f "$LOG" "$tmp/run/ryoku-media-tap" "$REPLY_FILE"
	[[ $reply == - ]] || echo "$reply" >"$REPLY_FILE"
	for cmd in "$@"; do
		# shellcheck disable=SC2086
		bash "$root/system/hardware/audio/ryoku-media" $cmd 2>/dev/null || status=$?
	done
	got=$(paste -sd, "$LOG" 2>/dev/null || true)
	if [[ $status == "$want_status" && $got == "$want" ]]; then
		echo "PASS $message"
	else
		echo "FAIL $message: status $status, ran '$got', want $want_status, '$want'"
		failed=1
	fi
}

check "the shell's player gets the key" ok 0 "shell media control next" next
check "no verb toggles" ok 0 "shell media control play-pause" ""
check "one tap acts once" ok 0 "shell media control play" play pause
check "quick skips all count" ok 0 "shell media control next,shell media control next,shell media control previous" next next previous
check "a skip is not lost after a tap" ok 0 "shell media control pause,shell media control next" pause next
check "no player is an error, not another player" none 1 "shell media control next" next
check "a player that cannot skip is not passed over" unsupported 1 "shell media control previous" previous
check "a shell that is slow to answer does not make one key act twice" hang 1 "shell media control next" next
check "playerctl runs without the shell" - 0 "playerctl next" next
check "playerctl runs for an older shell" "err ipc media control: function not found" 0 "shell media control pause,playerctl pause" pause
check "a named player goes to playerctl" ok 0 "playerctl pause --player=mpv" "pause --player=mpv"
check "another verb goes to playerctl" ok 0 "playerctl stop" stop

exit "$failed"
