#!/usr/bin/env bash
# The keyboard hint opened over Welcome on a new account's first login: both
# start with the session, and the hint draws on the layer above. It has to wait
# until the tour is done, then show once.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
intro="$here/../ryoku/shell/scripts/ryoku-session-intro"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

touch "$work/log"
mkdir -p "$work/bin" "$work/run" "$work/home"
cat >"$work/bin/qs" <<'QS'
#!/usr/bin/env bash
echo "$2" >>"$INTRO_LOG"
exit "${INTRO_QS_RC:-0}"
QS
printf '#!/bin/sh\nexit 0\n' | tee "$work/bin/ryoku-host" >"$work/bin/logger"
# Without this a machine's own ryoku would send its notification for real.
printf '#!/bin/sh\n[ "$*" = "apps offer-ryoni" ] && echo offer >>"$INTRO_LOG"\n' >"$work/bin/ryoku"
chmod +x "$work"/bin/*

run() {
	env -i PATH="$work/bin:$PATH" HOME="$work/home" XDG_STATE_HOME="$work/state" \
		XDG_RUNTIME_DIR="$work/run" INTRO_LOG="$work/log" INTRO_QS_RC="${rc:-0}" \
		bash "$intro" "$1" || true
	sleep 0.3 # the hint is launched in the background
}
expect() {
	local got
	got="$(tr '\n' ' ' <"$work/log")"
	[[ "$got" == "$1" ]] || { echo "session-intro: $2: wanted '$1', got '$got'" >&2; exit 1; }
}

run keys-hint
expect "" "the hint must wait while Welcome is due"
rc=1 run welcome
expect "welcome offer " "a tour that failed is not followed by the hint"
run welcome
expect "welcome offer welcome keys-hint " "the hint follows the tour, without the Ryoni offer on top"
run welcome
run keys-hint
expect "welcome offer welcome keys-hint offer " "neither shows a second time, and Ryoni is offered at the next login"

echo "session-intro: the hint waits for Welcome and shows once"
