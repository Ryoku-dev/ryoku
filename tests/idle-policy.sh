#!/usr/bin/env bash
set -euo pipefail

repo="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
helper="$repo/system/hardware/power/ryoku-idle"
tmp="$(mktemp -d)"
idle_pid=""
replacement_pid=""
cleanup() {
  [[ -z $idle_pid ]] || kill "$idle_pid" 2>/dev/null || true
  [[ -z $replacement_pid ]] || kill "$replacement_pid" 2>/dev/null || true
  [[ ! -r $tmp/output-state/wake.pid ]] ||
    kill "$(<"$tmp/output-state/wake.pid")" 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
bin="$tmp/bin"
conf="$tmp/hypridle.conf"
mkdir -p "$bin" "$tmp/proc"

# fake_daemon <path>: a process that stays alive under its own name (comm is
# the script's basename). Not a renamed copy of sleep: on uutils coreutils
# sleep is a multicall binary that dispatches on argv[0] and exits at once
# under any other name.
fake_daemon() {
  cat >"$1" <<'EOF'
#!/bin/sh
sleep "${1:-60}" &
child=$!
trap 'kill "$child" 2>/dev/null; exit 0' TERM INT HUP
wait "$child"
EOF
  chmod +x "$1"
}

# wait_fake_ready <pid>: the fake has read its script and forked its sleeper,
# so its file may be replaced and its comm is already its own name.
wait_fake_ready() {
  local _
  for _ in {1..300}; do
    [[ -n $(pgrep -P "$1" 2>/dev/null) ]] && return 0
    sleep 0.01
  done
  printf 'fake daemon %s did not start\n' "$1" >&2
  return 1
}

cat >"$bin/ryoku-power" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$RYOKU_IDLE_TEST_POLICY"
EOF
cat >"$bin/ryoku-hw-laptop" <<'EOF'
#!/usr/bin/env bash
[[ ${1:-} == is-laptop ]]
EOF
cat >"$bin/ryoku-hw-backlight" <<'EOF'
#!/usr/bin/env bash
printf 'intel_backlight\n'
EOF
cat >"$bin/ryoku" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$RYOKU_IDLE_WM_LOG"
if [[ $* == "wm act output.power on" ]]; then
  count=0
  [[ ! -r $RYOKU_IDLE_WM_COUNT ]] || count="$(<"$RYOKU_IDLE_WM_COUNT")"
  count=$((count + 1))
  printf '%s\n' "$count" >"$RYOKU_IDLE_WM_COUNT"
  if [[ -e ${RYOKU_IDLE_WM_FAIL_ALWAYS:-/nonexistent} ]] ||
     (( count <= ${RYOKU_IDLE_WM_FAIL_ON_COUNT:-0} )); then
    exit 1
  fi
fi
EOF
cat >"$bin/brightnessctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
operation=""
value=""
while (( $# )); do
  case "$1" in
    --device=*) device="${1#*=}" ;;
    --device|-d) shift; device="${1:-}" ;;
    get|max) operation="$1" ;;
    set) operation=set; shift; value="${1:-}" ;;
  esac
  shift
done
[[ ${device:-} == intel_backlight ]]
case "$operation" in
  get)
    cat "$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
    ;;
  max)
    cat "$RYOKU_IDLE_TEST_BACKLIGHT/max_brightness"
    ;;
  set)
    current="$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")"
    case "$value" in
      *-)
        next=$((current - ${value%-}))
        (( next >= 0 )) || next=0
        ;;
      *)
        next="$value"
        ;;
    esac
    printf '%s\n' "$next" >"$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
    ;;
  *)
    exit 2
    ;;
esac
EOF
chmod +x "$bin"/*

export PATH="$bin:$PATH"
export HOME="$tmp/home"
export RYOKU_HYPRIDLE_CONF="$conf"
export RYOKU_PROC_DIR="$tmp/proc"
export RYOKU_IDLE_OUTPUT_STATE_DIR="$tmp/output-state"
export RYOKU_IDLE_WM_LOG="$tmp/wm.log"
export RYOKU_IDLE_WM_COUNT="$tmp/wm.count"
export RYOKU_OUTPUT_ON_RETRY_DELAY=0.05
export RYOKU_IDLE_BRIGHTNESS_STATE_DIR="$tmp/brightness-state"
export RYOKU_IDLE_TEST_BACKLIGHT="$tmp/backlight/intel_backlight"
mkdir -p "$RYOKU_IDLE_TEST_BACKLIGHT"
printf '100\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/max_brightness"
printf '50\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
export RYOKU_IDLE_TEST_POLICY='{"enabled":false,"onDesktops":false}'
"$helper" render

grep -Fxq '    lock_cmd = ryoku-shell lock' "$conf"
grep -Fxq '    inhibit_sleep = 0' "$conf"
if grep -Eq 'before_sleep_cmd|after_sleep_cmd' "$conf"; then
  printf 'hypridle still owns suspend or wake hooks\n' >&2
  exit 1
fi
if grep -Fq 'listener {' "$conf"; then
  printf 'disabled idle policy emitted listeners\n' >&2
  exit 1
fi

export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"lockSec":30,"screenOffSec":60},"ac":{"lockSec":120,"screenOffSec":300}}'
"$helper" render
[[ $(grep -Fc 'listener {' "$conf") == 4 ]]
grep -Fq 'on-timeout = ryoku-idle on-battery && ryoku-shell lock' "$conf"
grep -Fq 'on-timeout = ryoku-idle on-ac && ryoku-idle output-off' "$conf"
grep -Fq 'on-resume = ryoku-idle output-on' "$conf"
if grep -Eq 'before_sleep_cmd|after_sleep_cmd' "$conf"; then
  printf 'idle listeners reintroduced suspend or global wake ownership\n' >&2
  exit 1
fi

# Void runs the same policy through swayidle when hypridle is unavailable. Keep
# this PATH isolated so a host-installed hypridle cannot mask the fallback.
sway_bin="$tmp/sway-bin"
sway_log="$tmp/swayidle.argv"
mkdir -p "$sway_bin"
for tool in bash chmod dirname flock id jq mkdir mktemp mv rm; do
  ln -s "$(command -v "$tool")" "$sway_bin/$tool"
done
ln -s "$bin/ryoku-power" "$sway_bin/ryoku-power"
ln -s "$bin/ryoku-hw-laptop" "$sway_bin/ryoku-hw-laptop"
ln -s "$bin/ryoku-hw-backlight" "$sway_bin/ryoku-hw-backlight"
ln -s "$bin/brightnessctl" "$sway_bin/brightnessctl"
cat >"$sway_bin/swayidle" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$RYOKU_IDLE_SWAY_LOG"
EOF
chmod +x "$sway_bin/swayidle"
export RYOKU_IDLE_SWAY_LOG="$sway_log"
export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"dimSec":120,"lockSec":300,"screenOffSec":330,"suspendSec":900},"ac":{"dimSec":300,"lockSec":600,"screenOffSec":660,"suspendSec":1800}}'
PATH="$sway_bin" "$helper" start
cat >"$tmp/swayidle-default.expected" <<'EOF'
-w
lock
ryoku-shell lock
timeout
120
ryoku-idle on-battery && ryoku-idle brightness-dim
resume
ryoku-idle brightness-restore
timeout
300
ryoku-idle on-ac && ryoku-idle brightness-dim
resume
ryoku-idle brightness-restore
timeout
300
ryoku-idle on-battery && ryoku-shell lock
timeout
600
ryoku-idle on-ac && ryoku-shell lock
timeout
330
ryoku-idle on-battery && ryoku-idle output-off
resume
ryoku-idle output-on
timeout
660
ryoku-idle on-ac && ryoku-idle output-off
resume
ryoku-idle output-on
timeout
900
ryoku-idle on-battery && ryoku-shell suspend
timeout
1800
ryoku-idle on-ac && ryoku-shell suspend
EOF
cmp "$tmp/swayidle-default.expected" "$sway_log"

printf '10\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
"$helper" brightness-dim
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 10 ]]
"$helper" brightness-dim
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 10 ]]
"$helper" brightness-restore
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 10 ]]
[[ ! -e $RYOKU_IDLE_BRIGHTNESS_STATE_DIR/state ]]

printf '80\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
"$helper" brightness-dim
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 20 ]]
"$helper" brightness-dim
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 20 ]]
"$helper" brightness-restore
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 80 ]]
"$helper" brightness-restore
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 80 ]]

printf '101\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/max_brightness"
printf '37\n' >"$RYOKU_IDLE_TEST_BACKLIGHT/brightness"
"$helper" brightness-dim
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 20 ]]
"$helper" brightness-restore
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 37 ]]
"$helper" brightness-dim
"$helper" brightness-restore
[[ "$(<"$RYOKU_IDLE_TEST_BACKLIGHT/brightness")" == 37 ]]

# An active policy with every stage switched off still carries swayidle's lock
# event, but emits no timeout or resume pairs.
export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"dimSec":0,"lockSec":0,"screenOffSec":0,"suspendSec":0},"ac":{"dimSec":0,"lockSec":0,"screenOffSec":0,"suspendSec":0}}'
PATH="$sway_bin" "$helper" start
cat >"$tmp/swayidle-off.expected" <<'EOF'
-w
lock
ryoku-shell lock
EOF
cmp "$tmp/swayidle-off.expected" "$sway_log"

rm -f "$sway_log"
export RYOKU_IDLE_TEST_POLICY='{"enabled":false,"onDesktops":false}'
PATH="$sway_bin" "$helper" start
[[ ! -e $sway_log ]]

# hypridle remains preferred when both ext-idle-notify clients are installed.
cat >"$sway_bin/hypridle" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$RYOKU_IDLE_HYPR_LOG"
EOF
chmod +x "$sway_bin/hypridle"
export RYOKU_IDLE_HYPR_LOG="$tmp/hypridle.argv"
export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"lockSec":30},"ac":{"lockSec":120}}'
PATH="$sway_bin" "$helper" start
printf '%s\n' -c "$conf" >"$tmp/hypridle.expected"
cmp "$tmp/hypridle.expected" "$RYOKU_IDLE_HYPR_LOG"
[[ ! -e $sway_log ]]

# USB-C/USB PD supplies participate in battery detection, while an unreadable
# or absent external supply keeps the conservative AC fallback.
mkdir -p "$tmp/power/usb-c"
printf 'USB_C\n' >"$tmp/power/usb-c/type"
printf '0\n' >"$tmp/power/usb-c/online"
export RYOKU_POWER_SUPPLY_DIR="$tmp/power"
"$helper" on-battery
printf '1\n' >"$tmp/power/usb-c/online"
"$helper" on-ac
rm -rf "$tmp/power/usb-c"
"$helper" on-ac

# The stub fails at once, so the ordinary resume edge owns the wake below.
printf '#!/bin/sh\nexit 1\n' >"$bin/hypridle"
chmod +x "$bin/hypridle"

# Ordinary idle-DPMS resume retries transient WM failures and clears its
# generation only after outputs are confirmed on.
: >"$RYOKU_IDLE_WM_LOG"
rm -f "$RYOKU_IDLE_WM_COUNT"
export RYOKU_IDLE_WM_FAIL_ON_COUNT=2
"$helper" output-off
"$helper" output-on
unset RYOKU_IDLE_WM_FAIL_ON_COUNT
[[ $(grep -Fxc 'wm act output.power on' "$RYOKU_IDLE_WM_LOG") == 3 ]]
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]

# A failed wake still clears its own generation: output-on means the user is
# back, and stale dark state must not hide visible shell surfaces.
: >"$RYOKU_IDLE_WM_LOG"
rm -f "$RYOKU_IDLE_WM_COUNT"
"$helper" output-off
touch "$tmp/fail-on"
export RYOKU_IDLE_WM_FAIL_ALWAYS="$tmp/fail-on"
if "$helper" output-on; then
  printf 'an exhausted output-on retry unexpectedly succeeded\n' >&2
  exit 1
fi
unset RYOKU_IDLE_WM_FAIL_ALWAYS
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]

# A newer off edge cancels an older wake generation between bounded retries;
# no stale retry is allowed to turn the newly idle display back on.
: >"$RYOKU_IDLE_WM_LOG"
rm -f "$RYOKU_IDLE_WM_COUNT"
"$helper" output-off
touch "$tmp/fail-on"
export RYOKU_IDLE_WM_FAIL_ALWAYS="$tmp/fail-on"
"$helper" output-on &
wake_pid=$!
for _ in {1..200}; do
  [[ -r $RYOKU_IDLE_WM_COUNT ]] && break
  sleep 0.01
done
"$helper" output-off
wait "$wake_pid"
unset RYOKU_IDLE_WM_FAIL_ALWAYS
last_action="$(tail -n 1 "$RYOKU_IDLE_WM_LOG")"
[[ $last_action == 'wm act output.power off' ]]
[[ -s $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]

# While the input watcher runs, a resume without input (a window mapped, focus
# moved) leaves the screens off, a display that reconnects is turned off again,
# and only real input wakes them and retires the watcher.
wake_lock="$RYOKU_IDLE_OUTPUT_STATE_DIR/wake.lock"
wait_wake_lock() {  # held|free
  local _
  for _ in {1..200}; do
    # look, never lock: a watcher that starts while this holds the lock gives up
    if ! grep -q ":$(stat -c %i "$wake_lock" 2>/dev/null || echo none) " /proc/locks; then
      [[ $1 == held ]] || return 0
    else
      [[ $1 == free ]] || return 0
    fi
    sleep 0.01
  done
  printf 'the input watcher lock never became %s\n' "$1" >&2
  return 1
}
"$helper" output-on
wait_wake_lock free
printf '#!/bin/sh\nexec sleep 60\n' >"$bin/hypridle"
: >"$RYOKU_IDLE_WM_LOG"
"$helper" output-off
wait_wake_lock held
grep -Fxq '    ignore_inhibit = true' "$RYOKU_IDLE_OUTPUT_STATE_DIR/wake.conf"
# Until the watcher has seen a second without input it cannot report any, so a
# resume that early is somebody at the keyboard.
"$helper" output-on
grep -Fxq 'wm act output.power on' "$RYOKU_IDLE_WM_LOG"
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]
wait_wake_lock free
: >"$RYOKU_IDLE_WM_LOG"
"$helper" output-off
wait_wake_lock held
sh -c "$(sed -n 's/^    on-timeout = //p' "$RYOKU_IDLE_OUTPUT_STATE_DIR/wake.conf")"
"$helper" output-on
"$helper" output-sync
[[ $(grep -Fxc 'wm act output.power off' "$RYOKU_IDLE_WM_LOG") == 2 ]]
# The first window restarted the ordinary timer, so it runs out again while the
# same watcher still listens. A second window is no input either.
"$helper" output-off
"$helper" output-on
if grep -Fxq 'wm act output.power on' "$RYOKU_IDLE_WM_LOG"; then
  printf 'a resume without input woke the screens\n' >&2
  exit 1
fi
[[ -s $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]
"$helper" output-wake
grep -Fxq 'wm act output.power on' "$RYOKU_IDLE_WM_LOG"
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]
wait_wake_lock free
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/wake.armed ]]

# A watcher that died while armed decides nothing: its mark must neither keep a
# resume from waking the screens nor pass to the next watcher.
arm_and_kill_watcher() {
  "$helper" output-off
  wait_wake_lock held
  until kill "$(cat "$RYOKU_IDLE_OUTPUT_STATE_DIR/wake.pid")" 2>/dev/null; do sleep 0.01; done
  wait_wake_lock free
  : >"$RYOKU_IDLE_OUTPUT_STATE_DIR/wake.armed"
}
arm_and_kill_watcher
: >"$RYOKU_IDLE_WM_LOG"
"$helper" output-on
grep -Fxq 'wm act output.power on' "$RYOKU_IDLE_WM_LOG"
arm_and_kill_watcher
"$helper" output-off
wait_wake_lock held
: >"$RYOKU_IDLE_WM_LOG"
"$helper" output-on
grep -Fxq 'wm act output.power on' "$RYOKU_IDLE_WM_LOG"
wait_wake_lock free

# Awake screens are left alone when a display is plugged in.
: >"$RYOKU_IDLE_WM_LOG"
"$helper" output-sync
[[ ! -s $RYOKU_IDLE_WM_LOG ]]

# Stopping the idle daemon also ends the watcher and forgets the dark state.
"$helper" output-off
wait_wake_lock held
"$helper" stop
wait_wake_lock free
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]

# So does a start that finds idle switched off: the marker of an earlier run
# would let the next display blank the screens.
"$helper" output-off
wait_wake_lock held
RYOKU_IDLE_TEST_POLICY='{"enabled":false,"onDesktops":false}' "$helper" start
wait_wake_lock free
[[ ! -e $RYOKU_IDLE_OUTPUT_STATE_DIR/generation ]]

# An update can begin with the old generated hooks still on disk. `apply`
# replaces them immediately and sends every idle suspend through the shell's
# fail-closed transaction.
cat >"$conf" <<'EOF'
general {
    before_sleep_cmd = ryoku-shell lock
    after_sleep_cmd = ryoku wm act output.power on
}
EOF
export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"suspendSec":600},"ac":{"suspendSec":1800}}'
"$helper" apply
[[ $(grep -Fc 'on-timeout = ryoku-idle on-battery && ryoku-shell suspend' "$conf") == 1 ]]
[[ $(grep -Fc 'on-timeout = ryoku-idle on-ac && ryoku-shell suspend' "$conf") == 1 ]]
if grep -Eq 'before_sleep_cmd|after_sleep_cmd|systemctl suspend' "$conf"; then
  printf 'apply preserved the pre-upgrade suspend contract\n' >&2
  exit 1
fi

# `apply` is an update safety gate: a running daemon with the old generated
# hooks must actually be gone before it reports success.
fake_daemon "$bin/hypridle"
"$bin/hypridle" 60 &
idle_pid=$!
wait_fake_ready "$idle_pid"
ln -s "/proc/$idle_pid" "$tmp/proc/$idle_pid"
export RYOKU_IDLE_TEST_POLICY='{"enabled":false,"onDesktops":false}'
"$helper" apply
if kill -0 "$idle_pid" 2>/dev/null; then
  printf 'apply returned while the pre-upgrade hypridle was still alive\n' >&2
  exit 1
fi
wait "$idle_pid" 2>/dev/null || true
rm -f "$tmp/proc/$idle_pid"
idle_pid=""

# `apply` also replaces a running swayidle process and detaches the replacement
# when no service manager owns the process.
rm -f "$sway_bin/hypridle"
ln -s "$(command -v setsid)" "$sway_bin/setsid"
ln -s "$(command -v sleep)" "$sway_bin/sleep"
fake_daemon "$sway_bin/swayidle"
PATH="$sway_bin" "$sway_bin/swayidle" 60 &
idle_pid=$!
wait_fake_ready "$idle_pid"
ln -s "/proc/$idle_pid" "$tmp/proc/$idle_pid"
rm -f "$sway_bin/swayidle"
cat >"$sway_bin/swayidle" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$$" >"$RYOKU_IDLE_SWAY_PID"
printf '%s\n' "$@" >"$RYOKU_IDLE_SWAY_LOG"
exec sleep 60
EOF
chmod +x "$sway_bin/swayidle"
export RYOKU_IDLE_SWAY_PID="$tmp/swayidle.pid"
export RYOKU_IDLE_TEST_POLICY='{"enabled":true,"onDesktops":false,"battery":{"lockSec":30},"ac":{"lockSec":120}}'
PATH="$sway_bin" "$helper" apply
if kill -0 "$idle_pid" 2>/dev/null; then
  printf 'apply returned while the old swayidle process was still alive\n' >&2
  exit 1
fi
wait "$idle_pid" 2>/dev/null || true
rm -f "$tmp/proc/$idle_pid"
idle_pid=""
for _ in {1..200}; do
  [[ -r $RYOKU_IDLE_SWAY_PID ]] && break
  sleep 0.01
done
replacement_pid="$(<"$RYOKU_IDLE_SWAY_PID")"
kill -0 "$replacement_pid"
kill "$replacement_pid"
wait "$replacement_pid" 2>/dev/null || true
replacement_pid=""
printf 'idle policy: ok\n'
