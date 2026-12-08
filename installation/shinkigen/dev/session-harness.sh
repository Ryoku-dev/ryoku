#!/usr/bin/env bash
# prove shinkigen-session's decisions without a VM or a display.
#
#   session-harness.sh
#
# Runs the real airootfs/usr/local/bin/shinkigen-session against a fake root
# (SHINKIGEN_TEST_ROOT: /proc/cmdline, a DRM card, /run, /tmp, the GUI) with
# stub cage, qs, ryoku-tui, logger and systemd-cat on PATH and a stub
# ryoku-installer-session. Each scenario gives the stub qs a plan, one action per
# GUI launch, then checks what the session did: how many GUIs it launched, with
# which renderer and layout, whether it started the text installer, and what it
# logged. Covers every GUI exit code (0, 75 and its cap, 76, 77, failures), the
# heartbeat watchdog (and that it spares the install backend), the install lock
# and the ryoku.installer=text cmdline flag. Needs bash, flock, setsid, pgrep, ps.
set -uo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
session=$here/../airootfs/usr/local/bin/shinkigen-session
[[ -f $session ]] || { echo "session-harness: no session script at $session" >&2; exit 2; }

work=$(mktemp -d "${XDG_RUNTIME_DIR:-/tmp}/shinkigen-harness.XXXXXX")
bin=$work/bin
holder=""
cleanup() {
	[[ -n $holder ]] && kill "$holder" 2>/dev/null
	for f in "$work"/*/backend.pid "$work"/*/bridge.pid; do
		[[ -f $f ]] && kill "$(<"$f")" 2>/dev/null
	done
	rm -rf "$work"
}
trap cleanup EXIT

# ── stubs ────────────────────────────────────────────────────────────────────
mkdir -p "$bin"
cat >"$bin/systemd-cat" <<'EOF'
#!/usr/bin/env bash
while [[ $1 == -* ]]; do [[ $1 == -t ]] && shift; shift; done
exec "$@"
EOF
cat >"$bin/logger" <<'EOF'
#!/usr/bin/env bash
[[ $1 == -t ]] && shift 2
[[ $1 == -- ]] && shift
echo "log: $*" >>"$HARNESS_CASE/events"
EOF
cat >"$bin/cage" <<'EOF'
#!/usr/bin/env bash
echo "launch renderer=${WLR_RENDERER:-gpu} layout=${XKB_DEFAULT_LAYOUT:-none}" >>"$HARNESS_CASE/events"
while (($#)) && [[ $1 != -- ]]; do shift; done
shift
exec "$@"
EOF
cat >"$bin/qs" <<'EOF'
#!/usr/bin/env bash
plan=$HARNESS_CASE/plan
alive=$SHINKIGEN_TEST_ROOT/run/shinkigen.alive
read -r action arg <"$plan" 2>/dev/null || action=""
sed -i 1d "$plan" 2>/dev/null
case $action in
	exit) exit "$arg" ;;
	kbd) printf 'us\n%s\n\n' "$arg" >"$SHINKIGEN_TEST_ROOT/tmp/ryoku-xkb"; exit 75 ;;
	nobeat) sleep "$arg"; exit 0 ;;
	beat)
		end=$((SECONDS + arg))
		while ((SECONDS < end)); do touch "$alive"; sleep 0.5; done
		exit 0
		;;
	beat-hang)
		# a bridge stand-in in this process group, and an install backend in its
		# own process group, like the real bridge starts it.
		sleep 300 </dev/null >/dev/null 2>&1 &
		echo $! >"$HARNESS_CASE/bridge.pid"
		setsid sleep 300 </dev/null >/dev/null 2>&1 &
		echo $! >"$HARNESS_CASE/backend.pid"
		touch "$alive"
		exec sleep 300
		;;
	*) echo "plan-empty" >>"$HARNESS_CASE/events"; exit 0 ;;
esac
EOF
printf '#!/bin/sh\nexit 0\n' >"$bin/ryoku-tui"
chmod +x "$bin"/*

# ── one scenario ─────────────────────────────────────────────────────────────
pass=0 fail=0
case_dir=""

# setup <name> <cmdline> <plan lines...>
setup() {
	local name=$1 cmd=$2 root
	shift 2
	case_dir=$work/$name
	root=$case_dir/root
	mkdir -p "$root"/{proc,run,tmp,dev/dri,sys/class/drm/card0-HDMI-A-1,usr/local/bin} \
		"$root/usr/share/ryoku/installation/shinkigen/gui"
	echo "$cmd" >"$root/proc/cmdline"
	echo connected >"$root/sys/class/drm/card0-HDMI-A-1/status"
	: >"$root/dev/dri/card0"
	: >"$root/usr/share/ryoku/installation/shinkigen/gui/shell.qml"
	cat >"$root/usr/local/bin/ryoku-installer-session" <<EOF
#!/usr/bin/env bash
echo text-installer >>"$case_dir/events"
EOF
	chmod +x "$root/usr/local/bin/ryoku-installer-session"
	printf '%s\n' "$@" >"$case_dir/plan"
	: >"$case_dir/events"
}

hold_lock() {
	local lockf=$case_dir/root/run/ryoku-install.lock
	# the lock lives on fd 9 of one process (the sleep), so killing it releases it.
	(exec 9>"$lockf" && flock -x 9 && exec sleep 600) </dev/null >/dev/null 2>&1 &
	holder=$!
	until [[ -e $lockf ]] && ! flock -n -x "$lockf" true 2>/dev/null; do sleep 0.05; done
}

release_lock() { [[ -n $holder ]] && kill "$holder" 2>/dev/null; wait "$holder" 2>/dev/null; holder=""; }

run_session() {
	HARNESS_CASE=$case_dir SHINKIGEN_TEST_ROOT=$case_dir/root \
		SHINKIGEN_WATCHDOG_SECS=2 SHINKIGEN_TICK_SECS=0.2 PATH="$bin:$PATH" \
		timeout 60 "$(type -P bash)" "$session" </dev/null 2>"$case_dir/stderr"
	echo "exit $?" >>"$case_dir/events"
}

check() { # <description> <test command...>
	local what=$1
	shift
	if "$@"; then
		pass=$((pass + 1))
	else
		fail=$((fail + 1))
		printf 'FAIL %s: %s\n' "${case_dir##*/}" "$what" >&2
		sed 's/^/    /' "$case_dir/events" >&2
	fi
}
count() { grep -c -- "$1" "$case_dir/events"; }
launches() { [[ $(count '^launch') == "$1" ]]; }
has() { grep -q -- "$1" "$case_dir/events"; }
lacks() { ! grep -q -- "$1" "$case_dir/events"; }
nth_launch() { [[ $(grep '^launch' "$case_dir/events" | sed -n "${1}p") == "launch $2" ]]; }
notice() { grep -q 'you are at a plain root shell' "$case_dir/stderr"; }

# ── scenarios ────────────────────────────────────────────────────────────────
setup exit0 "quiet" "exit 0"
run_session
check "one launch" launches 1
check "no text installer" lacks text-installer
check "recovery notice" notice

setup exit77 "quiet" "exit 77"
run_session
check "one launch" launches 1
check "no text installer" lacks text-installer
check "recovery notice" notice

setup exit76 "quiet" "exit 76"
run_session
check "one launch" launches 1
check "text installer started" has text-installer

setup exit76-locked "quiet" "exit 76" "exit 0"
hold_lock
run_session
release_lock
check "GUI relaunched instead" launches 2
check "no text installer under the lock" lacks text-installer
check "logged the refusal" has "an install is running"

setup keyboard "quiet" "kbd de" "exit 0"
run_session
check "relaunched once" launches 2
check "first launch default layout" nth_launch 1 "renderer=gpu layout=none"
check "second launch under de, still on the GPU" nth_launch 2 "renderer=gpu layout=de"
check "no text installer" lacks text-installer

setup keyboard-cap "quiet" "kbd de" "kbd de" "kbd de" "kbd de" "kbd de" "kbd de" "exit 1" "exit 1"
run_session
check "6 keyboard exits then 2 failures = 8 launches" launches 8
check "5 relaunches logged" bash -c "[[ \$(grep -c 'keyboard layout changed' '$case_dir/events') == 5 ]]"
check "the 6th 75 counted as a failure" has "keyboard relaunch limit reached"
check "launch 7 in software" nth_launch 7 "renderer=pixman layout=de"
check "text installer after 3 failures" has text-installer

setup failures "quiet" "exit 1" "exit 1" "exit 1"
run_session
check "three launches" launches 3
check "first on the GPU" nth_launch 1 "renderer=gpu layout=none"
check "second in software" nth_launch 2 "renderer=pixman layout=none"
check "third in software" nth_launch 3 "renderer=pixman layout=none"
check "text installer" has text-installer

setup failures-locked "quiet" "exit 1" "exit 1" "exit 1" "exit 0"
hold_lock
run_session
release_lock
check "fourth launch instead of the text installer" launches 4
check "no text installer under the lock" lacks text-installer

setup watchdog "quiet" "beat-hang" "exit 0"
run_session
check "watchdog fired" has "stopped responding"
check "relaunched after the kill" launches 2
check "relaunch in software" nth_launch 2 "renderer=pixman layout=none"
check "bridge stand-in (same process group) killed" bash -c "! kill -0 \$(<'$case_dir/bridge.pid') 2>/dev/null"
check "install backend (own process group) left running" bash -c "kill -0 \$(<'$case_dir/backend.pid')"
check "no text installer" lacks text-installer

setup no-first-beat "quiet" "nobeat 4"
run_session
check "never armed without a beat" lacks "stopped responding"
check "one launch, clean exit" launches 1

setup live-beat "quiet" "beat 4"
run_session
check "a live beat is not killed" lacks "stopped responding"
check "one launch" launches 1

setup cmdline-text "quiet ryoku.installer=text console=tty0" "exit 0"
run_session
check "no GUI launched" launches 0
check "text installer started" has text-installer

setup cmdline-text-locked "quiet ryoku.installer=text" "exit 0"
hold_lock
run_session
release_lock
check "GUI follows the running install" launches 1
check "no text installer under the lock" lacks text-installer

setup cmdline-lookalike "quiet ryoku.installer=textual" "exit 0"
run_session
check "only the exact flag counts" launches 1
check "no text installer" lacks text-installer

setup gui-missing "quiet" "exit 0"
rm "$case_dir/root/usr/share/ryoku/installation/shinkigen/gui/shell.qml"
run_session
check "no GUI launched" launches 0
check "text installer for a missing GUI" has text-installer

printf 'session-harness: %d checks passed, %d failed\n' "$pass" "$fail"
((fail == 0))
