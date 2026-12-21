#!/usr/bin/env bash
# ryoku-mic caps a fresh hot mic at unity, but must not reset a level the user
# picked once WirePlumber has saved that route.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
helper="$repo_root/system/hardware/audio/ryoku-mic"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/.local/state/wireplumber"
export HOME="$tmp"
export XDG_STATE_HOME="$tmp/.local/state"
export PATH="$tmp/bin:/usr/bin:/bin"
export PACTL_LOG="$tmp/pactl.log"
routes="$tmp/.local/state/wireplumber/default-routes"

fail() {
	echo "ryoku-mic-test: $*" >&2
	exit 1
}

cat >"$tmp/bin/pactl" <<'SH'
#!/usr/bin/env bash
case "$1" in
get-default-source)
	printf '%s\n' "$MOCK_SOURCE"
	;;
list)
	cat <<EOF
Source #1
	Name: $MOCK_SOURCE
	Mute: no
	Volume: front-left: $MOCK_CUR / 30% / 0.00 dB,   front-right: $MOCK_CUR / 30% / 0.00 dB
	Base Volume: $MOCK_BASE / 10% / -60.00 dB
	Properties:
EOF
	[[ -n ${MOCK_DEVICE:-} ]] && printf '\t\tdevice.name = "%s"\n' "$MOCK_DEVICE"
	[[ -n ${MOCK_PORT:-} ]] && printf '\tActive Port: %s\n' "$MOCK_PORT"
	;;
set-source-volume)
	printf '%s\n' "$*" >>"$PACTL_LOG"
	;;
*)
	exit 2
	;;
esac
SH
chmod +x "$tmp/bin/pactl"

run_mic() {
	: >"$PACTL_LOG"
	"$helper" "${1:-apply}"
}

expect_cap() {
	local description="$1" expected="$2"
	local got
	got="$(cat "$PACTL_LOG")"
	[[ $got == "$expected" ]] || fail "$description produced ${got:-nothing}, expected ${expected:-nothing}"
}

export MOCK_SOURCE="alsa_input.pci-0000_65_00.6.analog-stereo"
export MOCK_DEVICE="alsa_card.pci-0000_65_00.6"
export MOCK_PORT="analog-input-internal-mic"
export MOCK_CUR=65536 MOCK_BASE=6554
: >"$routes"

run_mic
expect_cap "fresh hot mic" "set-source-volume $MOCK_SOURCE 6554"

printf '%s\n' 'alsa_card.pci-0000_65_00.6:input:analog-input-internal-mic={"channelVolumes":[0.08, 0.08]}' >"$routes"
MOCK_CUR=19660 run_mic
expect_cap "saved higher user level" ""

printf '%s\n' 'alsa_card.pci-0000_65_00.6:input:analog-input-headset-mic={"channelVolumes":[1, 1]}' >"$routes"
run_mic
expect_cap "other port saved" "set-source-volume $MOCK_SOURCE 6554"

rm -f "$routes"
MOCK_CUR=6554 run_mic
expect_cap "mic at unity" ""

MOCK_CUR=19660
status="$("$helper" status)"
[[ $status == *$'volume=19660 base=6554' ]] || fail "status printed $status"

: >"$PACTL_LOG"
dry="$(RYOKU_DRYRUN=1 "$helper")"
[[ $dry == "pactl set-source-volume $MOCK_SOURCE 6554" ]] || fail "dry run printed $dry"
expect_cap "dry run" ""

unset MOCK_DEVICE MOCK_PORT
MOCK_CUR=65536 run_mic
expect_cap "source without a saved route key" "set-source-volume $MOCK_SOURCE 6554"

echo "PASS: ryoku-mic caps a fresh hot mic and keeps saved route levels"
