#!/usr/bin/env bash
# prove shinkigen-session's decisions without a VM or a display.
#
#   session-harness.sh
#
# Runs both real ISO session scripts against a fake root
# (SHINKIGEN_TEST_ROOT: /proc/cmdline, a DRM card, /run, /tmp, the GUI) with
# stub cage, qs, foot, ryoku-tui, logger and systemd-cat on PATH.
# Each scenario gives the stub qs a plan, one action per
# GUI launch, then checks what the session did: how many GUIs it launched, with
# which renderer and layout, whether it started the text installer, and what it
# logged. Covers every GUI exit code (0, 75 and its cap, 76, 77, failures), the
# heartbeat watchdog (and that it spares the install backend), the install lock,
# the ryoku.installer=text cmdline flag and SHINKIGEN_LITE (software retry, no
# render node, display adapters without 3D from a fake sysfs and kernel log).
# Needs bash, flock, setsid, pgrep.
set -uo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
session=$here/../airootfs/usr/local/bin/shinkigen-session
text_session=$here/../../iso/airootfs/usr/local/bin/ryoku-installer-session
[[ -f $session ]] || { echo "session-harness: no session script at $session" >&2; exit 2; }
[[ -x $text_session ]] || { echo "session-harness: no text session at $text_session" >&2; exit 2; }

work=$(mktemp -d "${TMPDIR:-${XDG_RUNTIME_DIR:-/tmp}}/shinkigen-harness.XXXXXX")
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
echo journal >>"$HARNESS_CASE/events"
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
while (($#)) && [[ $1 != -- ]]; do shift; done
shift
[[ -d ${XDG_RUNTIME_DIR:-} ]] || exit 1
if [[ $1 == foot ]]; then
	echo terminal >>"$HARNESS_CASE/events"
	exec "$@"
fi
echo "launch renderer=${WLR_RENDERER:-gpu} layout=${XKB_DEFAULT_LAYOUT:-none}" >>"$HARNESS_CASE/events"
echo "lite=${SHINKIGEN_LITE:-0}" >>"$HARNESS_CASE/events"
exec "$@"
EOF
cat >"$bin/foot" <<'EOF'
#!/usr/bin/env bash
while (($#)) && [[ $1 != -e ]]; do shift; done
shift
case $(cat "$HARNESS_CASE/terminal" 2>/dev/null) in
	fail) exit 1 ;;
	hang) exec sleep 30 ;;
esac
exec "$@"
EOF
cat >"$bin/ryoku-tui" <<'EOF'
#!/usr/bin/env bash
echo "text-installer $RYOKU_SESSION layout=${XKB_DEFAULT_LAYOUT:-none}" >>"$HARNESS_CASE/events"
if [[ -f $HARNESS_CASE/repick ]]; then
	printf 'it\nit\n\n' >"$SHINKIGEN_TEST_ROOT/tmp/ryoku-xkb"
	rm "$HARNESS_CASE/repick"
fi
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
# systemd-detect-virt: prints the case's machine type, "none" (exit 1) on bare metal.
cat >"$bin/systemd-detect-virt" <<'EOF'
#!/usr/bin/env bash
echo "${HARNESS_VIRT:-none}"
[[ ${HARNESS_VIRT:-none} != none ]]
EOF
# the kernel log the session reads for virtio-gpu / vmwgfx 3D: the case's text.
cat >"$bin/journalctl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "${HARNESS_KLOG:-}"
EOF
printf '#!/bin/sh\nexit 0\n' >"$bin/dmesg"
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
	mkdir -p "$root"/{proc,run/systemd/journal,tmp,var/log,dev/dri,sys/class/drm/card0-HDMI-A-1,usr/local/bin} \
		"$root/usr/share/ryoku/installation/shinkigen/gui"
	echo "$cmd" >"$root/proc/cmdline"
	echo connected >"$root/sys/class/drm/card0-HDMI-A-1/status"
	: >"$root/dev/dri/card0"
	: >"$root/usr/share/ryoku/installation/shinkigen/gui/shell.qml"
	cp "$text_session" "$root/usr/local/bin/ryoku-installer-session"
	printf '%s\n' "$@" >"$case_dir/plan"
	: >"$case_dir/events"
	virt_kind=none
	klog=""
	gpu amdgpu
}

# gpu <driver> [render-node: 1|0]: the case's display adapter, as sysfs shows it
# (card0/device/driver -> .../drivers/<driver>), with or without /dev/dri/renderD128.
gpu() {
	local drv=$1 render=${2:-1} root=$case_dir/root
	mkdir -p "$root/sys/bus/drivers/$drv" "$root/sys/class/drm/card0/device"
	ln -sfn "$root/sys/bus/drivers/$drv" "$root/sys/class/drm/card0/device/driver"
	rm -f "$root/dev/dri/renderD128"
	((render)) && : >"$root/dev/dri/renderD128"
	return 0
}

hold_lock() {
	local lockf=$case_dir/root/run/ryoku-install.lock
	# the lock lives on fd 9 of one process (the sleep), so killing it releases it.
	(exec 9>"$lockf" && flock -x 9 && exec sleep 600) </dev/null >/dev/null 2>&1 &
	holder=$!
	until [[ -e $lockf ]] && ! flock -n -x "$lockf" true 2>/dev/null; do sleep 0.05; done
}

release_lock() { [[ -n $holder ]] && kill "$holder" 2>/dev/null; wait "$holder" 2>/dev/null; holder=""; }

# SHINKIGEN_LITE=1 is passed in on purpose: the session must decide it per
# launch, so a bare-metal GPU launch still reads lite=0.
run_session() {
	HARNESS_CASE=$case_dir SHINKIGEN_TEST_ROOT=$case_dir/root HARNESS_VIRT=$virt_kind XDG_RUNTIME_DIR='' \
		SHINKIGEN_STARTUP_SECS=2 RYOKU_TERMINAL_STARTUP_SECS=1 \
		HARNESS_KLOG=$klog SHINKIGEN_LITE=1 SHINKIGEN_WATCHDOG_SECS=2 SHINKIGEN_TICK_SECS=0.2 PATH="$bin:$PATH" \
		timeout 20 "$(type -P bash)" "${1:-$session}" </dev/null 2>"$case_dir/stderr"
	echo "exit $?" >>"$case_dir/events"
	check "session exited cleanly" has '^exit 0$'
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
relaunch_hint() { grep -qF "run \`shinkigen-session\`" "$case_dir/stderr"; }
nth_lite() { [[ $(grep '^lite=' "$case_dir/events" | sed -n "${1}p") == "lite=$2" ]]; }

# ── scenarios ────────────────────────────────────────────────────────────────
setup exit0 "quiet" "exit 0"
run_session
check "one launch" launches 1
check "no text installer" lacks text-installer
check "recovery notice" notice
check "the notice says how to start Shinkigen again" relaunch_hint
check "bare-metal GPU launch is not lite (an inherited SHINKIGEN_LITE is dropped)" nth_lite 1 0

setup exit77 "quiet" "exit 77"
run_session
check "one launch" launches 1
check "no text installer" lacks text-installer
check "recovery notice" notice
check "the notice says how to start Shinkigen again" relaunch_hint

setup exit76 "quiet" "exit 76"
run_session
check "one launch" launches 1
check "graphical TUI started" has "text-installer graphical"
check "a clean quit ends the session" lacks "text-installer console"
check "journald captured the GUI" has '^journal$'

setup runit "quiet" "kbd de" "exit 76"
rm -rf "$case_dir/root/run/systemd"
run_session
check "no journal needed" lacks '^journal$'
check "file logging on a runit live image" test -s "$case_dir/root/var/log/shinkigen.log"
check "launcher creates the private runtime dir" test -d "$case_dir/root/run/user/0"
check "graphical TUI keeps the selected keyboard" has "text-installer graphical layout=de"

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
check "bare-metal GPU start is not lite" nth_lite 1 0
check "software retries are lite" nth_lite 2 1
check "every software retry stays lite" nth_lite 3 1
check "text installer" has text-installer

# a VM whose virtio-gpu has virgl (3D through the host GPU) keeps the full look.
setup vm-virgl "quiet" "kbd de" "exit 0"
virt_kind=kvm
gpu virtio_gpu
klog='[drm] features: +virgl +edid -resource_blob -host_visible'
run_session
check "two launches" launches 2
check "a virgl VM runs on the GPU" nth_launch 1 "renderer=gpu layout=none"
check "a virgl VM is not lite" nth_lite 1 0
check "a virgl VM keyboard relaunch is not lite" nth_lite 2 0
check "logged the virtual machine" has "machine: virtual (kvm)"
check "logged why it is not lite" has "lite: no"

# a virtio-gpu without virgl draws in llvmpipe: lite, and the reason is logged.
setup vm-novirgl "quiet" "exit 0"
virt_kind=kvm
gpu virtio_gpu
klog='[drm] features: -virgl +edid -resource_blob -host_visible'
run_session
check "a non-virgl VM still tries the GPU path" nth_launch 1 "renderer=gpu layout=none"
check "a non-virgl VM is lite" nth_lite 1 1
check "logged virtio-gpu without virgl" has "lite: yes (display adapter without 3D: virtio-gpu (no virgl))"

# a virtio-gpu whose virgl state the log does not tell counts as 3D-capable.
setup vm-unknown "quiet" "exit 0"
virt_kind=kvm
gpu virtio_gpu
run_session
check "unknown virgl state is not lite" nth_lite 1 0

# bochs (QEMU's std VGA) has no 3D at all.
setup vm-bochs "quiet" "exit 0"
virt_kind=kvm
gpu bochs-drm
run_session
check "a bochs VM is lite" nth_lite 1 1
check "logged bochs" has "bochs-drm (no 3D)"

# vmwgfx with 3D disabled by the host.
setup vm-vmwgfx "quiet" "exit 0"
virt_kind=vmware
gpu vmwgfx
klog='vmwgfx 0000:00:0f.0: [drm] Disabling 3D acceleration.'
run_session
check "vmwgfx without 3D is lite" nth_lite 1 1

# no render node at all (a firmware framebuffer only).
setup no-render "quiet" "exit 0"
gpu simpledrm 0
run_session
check "no render node is lite" nth_lite 1 1
check "logged the missing render node" has "no GPU render node"

# a bare-metal GPU keeps the full look.
setup real-gpu "quiet" "exit 0"
run_session
check "a bare-metal GPU is not lite" nth_lite 1 0
check "logged a physical machine" has "machine: physical"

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

setup no-first-beat "quiet" "nobeat 15" "exit 1" "exit 1"
run_session
check "startup deadline before any heartbeat" has "first heartbeat"
check "retry in software" nth_launch 2 "renderer=pixman layout=none"
check "reaches graphical TUI" has "text-installer graphical"

setup slow-first-beat "quiet" "nobeat 1"
run_session
check "clean exit during startup is respected" launches 1
check "no spurious fallback" lacks text-installer

setup live-beat "quiet" "beat 4"
run_session
check "a live beat is not killed" lacks "stopped responding"
check "one launch" launches 1

setup cmdline-text "quiet ryoku.installer=text console=tty0" "exit 0"
touch "$case_dir/repick"
run_session
check "no GUI launched" launches 0
check "text installer started" has "text-installer graphical layout=none"
check "text installer relaunches after a keyboard change" has "text-installer graphical layout=it"

setup cmdline-console "quiet ryoku.installer=console"
run_session
check "no GUI launched" launches 0
check "skips graphical terminal" lacks '^terminal$'
check "direct console" has "text-installer console"

setup no-connector "quiet"
echo disconnected >"$case_dir/root/sys/class/drm/card0-HDMI-A-1/status"
run_session
check "no GUI launched" launches 0
check "skips graphical terminal without a connected display" lacks '^terminal$'
check "console when DRM cards have no displays" has "text-installer console"

setup both-fail "quiet" "exit 1" "exit 1" "exit 1"
echo fail >"$case_dir/terminal"
run_session
check "GUI retries exhausted" launches 3
check "tries the terminal before the VT" has '^terminal$'
check "terminal failure reaches the console TUI" has "text-installer console"

setup terminal-hang "quiet ryoku.installer=text"
echo hang >"$case_dir/terminal"
run_session
check "stalled terminal reaches the console TUI" has "text-installer console"

setup locked-text "quiet ryoku.installer=console"
hold_lock
run_session "$text_session"
release_lock
check "direct text launcher refuses a running install" lacks text-installer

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
