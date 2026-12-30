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

# The default look lands late only on an account nobody has made their own.
for c in ryoku-shell ryogami; do printf '#!/bin/sh\nexit 0\n' >"$work/bin/$c"; done
cat >"$work/bin/ryoku-hub" <<'HUB'
#!/usr/bin/env bash
echo "apply $3" >>"$INTRO_LOG.rice"
# the shell writes its defaults some seconds after it starts to answer
[[ ! -e $INTRO_LOG.late ]] || (/bin/sleep 0.3; echo '{"barStyle":"orpheus"}' >"$HOME/.config/ryoku/shell.json") >/dev/null 2>&1 &
exit "$(cat "$INTRO_LOG.hub-rc" 2>/dev/null || echo 0)"
HUB
printf '#!/bin/sh\nexec /bin/sleep 0.05\n' >"$work/bin/sleep"
chmod +x "$work"/bin/*
marker="$work/state/ryoku/default-rice-pending"
cfg="$work/home/.config/ryoku"
fresh() {
	rm -rf "$work/state" "$cfg" "$work/log.rice"
	mkdir -p "$work/state/ryoku" "$cfg"
	printf 'default\n' >"$marker"
	printf '{"hypr":{"appearance":{"gapsOut":12,"rounding":0}}}\n' >"$cfg/desktop.json"
	printf '/old.webp\n' >"$work/state/ryoku-wallpaper"
	printf '{}\n' >"$cfg/shell.json"
}
login() { # login <rc of the apply>
	echo "$1" >"$work/log.hub-rc"
	run welcome
}
applies() {
	local got=0
	[[ -r $work/log.rice ]] && got=$(wc -l <"$work/log.rice")
	[[ $got == "$1" ]] || { echo "session-intro: $2: wanted $1 applies, got $got" >&2; exit 1; }
}
gone() { [[ ! -e $marker ]] || { echo "session-intro: $1: the marker stayed" >&2; exit 1; }; }

fresh
login 1
login 0
applies 2 "an untouched account gets its look at the next login"
gone "after the look landed"

fresh
login 1
printf '{ "hypr": { "appearance": { "rounding": 0, "gapsOut": 12 } } }\n' >"$cfg/desktop.json"
login 0
applies 2 "a file rewritten with the same settings is untouched"

fresh
login 1
printf '{"hypr":{"appearance":{"gapsOut":4,"rounding":0}}}\n' >"$cfg/desktop.json"
login 0
applies 1 "changed gaps are theirs"
gone "after somebody changed a setting"

fresh
login 1
printf '/mine.jpg\n' >"$work/state/ryoku-wallpaper"
login 0
applies 1 "a chosen wallpaper is theirs"

# a marker left by the old script: a tour finished long after it means they were in
fresh
touch -d '2 hours ago' "$marker"
printf '21' >"$work/state/ryoku/welcome-seen"
login 0
applies 0 "somebody has used this desktop since the look was queued"
gone "after an old marker met a used account"

# provisioning writes the marker and welcome-seen together: still a first login
fresh
printf '21' >"$work/state/ryoku/welcome-seen"
login 0
applies 1 "a provisioned account's first login gets its look"

# a look queued on an account that was in use before (a profile) still lands
fresh
printf '21' >"$work/state/ryoku/welcome-seen"
touch -d '2 days ago' "$work/state/ryoku/welcome-seen"
login 0
applies 1 "a newly queued look lands on an older account"

echo "session-intro: a late retry never replaces what somebody set"

# a login where the desktop never came up leaves nothing to compare against
fresh
rm "$cfg/shell.json"
printf '#!/bin/sh\nexit 1\n' >"$work/bin/ryoku-shell"
login 0
printf '{}\n' >"$cfg/shell.json"
printf '#!/bin/sh\nexit 0\n' >"$work/bin/ryoku-shell"
login 0
applies 1 "the first desktop that does come up gets the look"

echo "session-intro: a desktop that never started does not lose its look"

fresh
rm "$cfg/shell.json"
touch "$work/log.late"
login 1
rm "$work/log.late"
login 0
applies 2 "the desktop's own first files are not somebody's settings"

echo "session-intro: the desktop's first writes do not cost the retry"
