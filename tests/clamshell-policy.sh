#!/usr/bin/env bash
set -euo pipefail

repo="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
helper="$repo/system/hardware/power/ryoku-clamshell"
tmp="$(mktemp -d)"
holder=""
legacy_pid=""
policy_pid=""
session_probe_pid=""
daemon_test_pid=""
monitor_pids_file="$tmp/monitor-pids"
cleanup() {
  [[ -z $holder ]] || kill "$holder" 2>/dev/null || true
  [[ -z $legacy_pid ]] || kill "$legacy_pid" 2>/dev/null || true
  [[ -z $policy_pid ]] || kill "$policy_pid" 2>/dev/null || true
  [[ -z $session_probe_pid ]] || kill "$session_probe_pid" 2>/dev/null || true
  [[ -z $daemon_test_pid ]] || kill "$daemon_test_pid" 2>/dev/null || true
  if [[ -r $monitor_pids_file ]]; then
    while read -r child parent; do
      kill "$child" "$parent" 2>/dev/null || true
    done <"$monitor_pids_file"
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

bin="$tmp/bin"
ps="$tmp/power_supply"
drm="$tmp/drm"
lid="$tmp/lid"
run="$tmp/run"
events="$tmp/events"
state="$run/clamshell.inhibitor"
event_fifo="$run/clamshell.events"
activity_state="$run/clamshell.activity"
daemon_state="$run/clamshell.daemon"
event_state="$run/clamshell.lid"
panel_state="$run/clamshell.panels"
power_state="$run/clamshell.panels-off"
keep_state="$run/clamshell.keep-locked"
suspend_state="$run/clamshell.suspend"
power_cfg="$tmp/power.json"
mkdir -p "$bin" "$ps/AC" "$drm/card0-eDP-1" "$drm/card0-HDMI-A-1" "$lid" "$run"
printf 'Mains\n' >"$ps/AC/type"
printf 'connected\n' >"$drm/card0-eDP-1/status"

cat >"$bin/ryoku-hw-laptop" <<'EOF'
#!/usr/bin/env bash
[[ ${1:-} == is-laptop ]]
EOF
cat >"$bin/ryoku-shell" <<'EOF'
#!/usr/bin/env bash
if [[ ${1:-} == suspend-cancel && ${2:-} == transaction ]]; then
  [[ -z ${RYOKU_SHELL_BLOCK_DIR:-} ]] || : >"$RYOKU_SHELL_BLOCK_DIR/cancelled-$3"
  exit 0
fi
if [[ ${1:-} == lock ]]; then
  printf 'shell lock\n' >>"$CLAMSHELL_EVENTS"
  if [[ ${RYOKU_SHELL_LOCK_FAIL:-0} == 1 ]]; then
    printf 'ryoku-shell: %s\n' "${RYOKU_SHELL_LOCK_FAIL_REASON:-qylock did not report locked}" >&2
    exit 1
  fi
  exit 0
fi
if [[ ${1:-} == suspend && ${2:-} == transaction ]]; then
  printf 'shell suspend\n' >>"$CLAMSHELL_EVENTS"
  if [[ -n ${RYOKU_SHELL_BLOCK_DIR:-} ]]; then
    : >"$RYOKU_SHELL_BLOCK_DIR/started-$3"
    while [[ ! -e $RYOKU_SHELL_BLOCK_DIR/cancelled-$3 ]]; do sleep 0.01; done
    exit 1
  fi
  if [[ ${RYOKU_SHELL_FAIL:-0} == 1 ]]; then
    printf 'ryoku-shell: %s\n' "${RYOKU_SHELL_FAIL_REASON:-sleep guard is unavailable}" >&2
    exit 1
  fi
  exit 0
fi
printf 'shell %s\n' "$*" >>"$CLAMSHELL_EVENTS"
[[ ${RYOKU_SHELL_FAIL:-0} != 1 ]]
EOF
cat >"$bin/ryoku" <<'EOF'
#!/usr/bin/env bash
[[ -n ${RYOKU_WM_CALL_TIMEOUT:-} ]] || exit 97
printf 'ryoku %s\n' "$*" >>"$CLAMSHELL_EVENTS"
if [[ $* == "wm state" ]]; then
  printf '{"outputs":[{"name":"eDP-1","disabled":%s}]}\n' \
    "${RYOKU_OUTPUT_DISABLED:-false}"
  exit 0
fi
if [[ -n ${RYOKU_FAIL_PANEL_ONCE:-} && $* == *"output.enable"* &&
      ! -e $RYOKU_FAIL_PANEL_ONCE ]]; then
  : >"$RYOKU_FAIL_PANEL_ONCE"
  exit 1
fi
EOF
cat >"$bin/ryoku-monitor" <<'EOF'
#!/usr/bin/env bash
printf 'monitor %s\n' "$*" >>"$CLAMSHELL_EVENTS"
EOF
cat >"$bin/ryoku-host" <<'EOF'
#!/usr/bin/env bash
[[ ${1:-} == inhibit ]] || exit 2
shift
while [[ ${1:-} == --* ]]; do shift; done
[[ $# -gt 0 ]] || exit 2
exec "$@"
EOF
cat >"$bin/pgrep" <<'EOF'
#!/usr/bin/env bash
[[ -n ${CLAMSHELL_LEGACY_PID:-} ]] && printf '%s\n' "$CLAMSHELL_LEGACY_PID"
EOF
cat >"$bin/loginctl" <<'EOF'
#!/usr/bin/env bash
[[ ${SESSION_ACTIVE_QUERY_FAIL:-0} != 1 ]] || exit 1
[[ ${1:-} == show-session && ${3:-} == -p && ${4:-} == Active ]] || exit 1
printf '%s\n' "${SESSION_ACTIVE_VALUE:-yes}"
EOF
cat >"$bin/logger" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"${JOURNAL_STUB:-/dev/null}"
EOF
cat >"$bin/busctl" <<'EOF'
#!/usr/bin/env bash
if [[ $* == *ListInhibitors* ]]; then
  if [[ ${INHIBIT_ACCEPT_STATE:-0} == 1 ]] &&
     read -r pid <"$RYOKU_CLAMSHELL_STATE"; then
    printf '{"type":"a(ssssuu)","data":[[["handle-lid-switch","ryoku-clamshell","test","block",%s,%s]]]}\n' "$UID" "$pid"
    exit 0
  fi
  if [[ -n ${INHIBIT_JSON:-} ]]; then
    printf '%s\n' "$INHIBIT_JSON"
  else
    printf '%s\n' '{"type":"a(ssssuu)","data":[[]]}'
  fi
  exit 0
fi
state="${UPOWER_LID_STATE:-unknown}"
if [[ -r ${UPOWER_LID_STATE_FILE:-} ]]; then
  state="$(<"$UPOWER_LID_STATE_FILE")"
fi
case "$state" in
  closed) printf 'b true\n' ;;
  open) printf 'b false\n' ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$bin"/*

export PATH="$bin:$PATH"
export RYOKU_POWER_SUPPLY_DIR="$ps"
export RYOKU_DRM_DIR="$drm"
export RYOKU_LID_STATE_GLOB="$lid/state"
export RYOKU_CLAMSHELL_STATE="$state"
export RYOKU_CLAMSHELL_DAEMON_STATE="$daemon_state"
export RYOKU_CLAMSHELL_LID_EVENT_STATE="$event_state"
export RYOKU_CLAMSHELL_EVENT_FIFO="$event_fifo"
export RYOKU_CLAMSHELL_ACTIVITY_STATE="$activity_state"
export RYOKU_CLAMSHELL_PANEL_STATE="$panel_state"
export RYOKU_CLAMSHELL_POWER_STATE="$power_state"
export RYOKU_CLAMSHELL_KEEP_STATE="$keep_state"
export RYOKU_POWER_CONFIG="$power_cfg"
export RYOKU_CLAMSHELL_SYNC_LOCK="$run/clamshell.sync.lock"
export RYOKU_CLAMSHELL_SUSPEND_STATE="$suspend_state"
export RYOKU_PGREP_BIN="$bin/pgrep"
export RYOKU_BIN="$bin/ryoku"
export RYOKU_BUSCTL_BIN="$bin/busctl"
export XDG_RUNTIME_DIR="$run"
export CLAMSHELL_EVENTS="$events"
export XDG_SESSION_ID=9

set_ac() { printf '%s\n' "$1" >"$ps/AC/online"; }
set_external() { printf '%s\n' "$1" >"$drm/card0-HDMI-A-1/status"; }
set_lid() { printf 'state:      %s\n' "$1" >"$lid/state"; }
reset_case() {
  : >"$events"
  rm -f "$state" "$daemon_state" "$event_state" "$panel_state" "$power_state" \
    "$suspend_state" "$power_cfg" "$keep_state"
  export INHIBIT_JSON='{"type":"a(ssssuu)","data":[[]]}'
  unset RYOKU_SHELL_FAIL || true
  unset RYOKU_SHELL_LOCK_FAIL || true
  unset RYOKU_SHELL_LOCK_FAIL_REASON || true
  unset RYOKU_CLAMSHELL_RETRY || true
  unset RYOKU_FAIL_PANEL_ONCE || true
  unset RYOKU_CLAMSHELL_WM_TIMEOUT || true
  unset RYOKU_OUTPUT_DISABLED || true
  unset SESSION_ACTIVE_QUERY_FAIL || true
  unset SESSION_ACTIVE_VALUE || true
  unset UPOWER_LID_STATE || true
  unset RYOKU_SHELL_BLOCK_DIR || true
  unset INHIBIT_ACCEPT_STATE || true
}
run_helper() { "$helper" "$@" >"$tmp/helper.out" 2>&1; }
expect_events() {
  local want="$1" got
  got="$(cat "$events" 2>/dev/null || true)"
  if [[ $got != "$want" ]]; then
    printf 'events mismatch\nwant:\n%s\ngot:\n%s\n' "$want" "$got" >&2
    cat "$tmp/helper.out" >&2
    exit 1
  fi
}

# Every non-docked combination uses the shell's secure suspend transaction.
for spec in '0 disconnected' '1 disconnected' '0 connected'; do
  read -r ac external <<<"$spec"
  reset_case
  set_ac "$ac"
  set_external "$external"
  set_lid closed
  run_helper policy close
  expect_events 'shell suspend'
done

# Docked clamshell skips the duplicate pre-lock only for a live inhibitor that
# login1 confirms belongs to this user and helper.
reset_case
set_ac 1
set_external connected
set_lid closed
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
uid="$(id -u)"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
run_helper policy close
expect_events ''
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

# A stale state file must not bypass the secure transaction.
reset_case
set_ac 1
set_external connected
set_lid closed
printf '99999999\n' >"$state"
run_helper policy close
expect_events 'shell suspend'

# `stop` is the updater's safety gate. A live PID that is not present in
# login1's inhibitor table is unverified and must make the command fail rather
# than claiming the old owner was quiesced.
reset_case
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON='{"type":"a(ssssuu)","data":[[]]}'
if run_helper stop; then
  printf 'stop accepted an unverified live inhibitor pid\n' >&2
  exit 1
fi
if ! kill -0 "$holder" 2>/dev/null; then
  printf 'stop killed an unverified process\n' >&2
  exit 1
fi
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

# A replayed compositor event while hardware definitely reports open does
# nothing. Unknown state remains fail-safe and suspends through the shell.
reset_case
set_ac 0
set_external disconnected
set_lid open
run_helper policy close
expect_events ''
reset_case
rm -f "$lid/state"
run_helper policy close
expect_events 'shell suspend'

# A transient login1 activity lookup failure cannot consume a close event.
reset_case
set_ac 0
set_external disconnected
set_lid closed
export SESSION_ACTIVE_QUERY_FAIL=1
run_helper policy close
expect_events 'shell suspend'

# UPower seeds the state when the session starts with an already-closed lid and
# firmware exposes no readable ACPI lid file.
reset_case
rm -f "$lid/state" "$event_state"
set_ac 0
set_external disconnected
UPOWER_LID_STATE=closed bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
' _ "$helper"
expect_events 'shell suspend'

# A new daemon generation discards any persisted compositor edge before using
# UPower as its physical startup seed.
reset_case
rm -f "$lid/state"
printf 'open\n' >"$event_state"
UPOWER_LID_STATE=closed bash -c '
  source "$1"
  reset_lid_event_generation
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
' _ "$helper"
expect_events 'shell suspend'

# Within that daemon generation, the ordered close remains authoritative until
# a matching open even if authentication/retry takes longer than a wall clock
# grace period and UPower is unavailable or still reports open.
reset_case
rm -f "$lid/state"
printf 'closed\n' >"$event_state"
touch -d '10 seconds ago' "$event_state"
UPOWER_LID_STATE=open bash -c '
  source "$1"
  close_event_current
' _ "$helper"

# The compositor edge is authoritative when ACPI state is unavailable. UPower
# is asynchronous and a stale open property must not discard a real close.
reset_case
rm -f "$lid/state" "$event_state"
set_ac 0
set_external disconnected
UPOWER_LID_STATE=open run_helper policy close
expect_events 'shell suspend'

# If a rejected close is cancelled by the dock returning, remember the recovered
# dock state so a later loss while still closed is a fresh suspend edge.
reset_case
set_ac 1
set_external disconnected
set_lid closed
recovered_calls="$tmp/recovered-calls"
printf '0\n' >"$recovered_calls"
# shellcheck disable=SC2016
RYOKU_CLAMSHELL_RETRY=0.01 bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  calls_file=$2
  PREV_WANTED=1
  inhibitor_active() { return 0; }
  request_suspend() {
    calls=$(cat "$calls_file")
    calls=$((calls + 1))
    printf "%s\n" "$calls" >"$calls_file"
    if (( calls == 1 )); then
      printf "connected\n" >"$RYOKU_DRM_DIR/card0-HDMI-A-1/status"
      return 1
    fi
    return 0
  }
  evaluate
  [[ $PREV_WANTED == 1 ]]
  printf "disconnected\n" >"$RYOKU_DRM_DIR/card0-HDMI-A-1/status"
  evaluate
  [[ $(cat "$calls_file") == 2 ]]
' _ "$helper" "$recovered_calls" || {
  printf 'recovered dock state suppressed the next closed-lid dock loss\n' >&2
  exit 1
}

# A secure transaction rejected by a temporary global update guard is retried
# while the physical lid remains closed, then stops cleanly when it reopens.
reset_case
set_ac 0
set_external connected
set_lid closed
export RYOKU_SHELL_FAIL=1
export RYOKU_CLAMSHELL_RETRY=0.01
run_helper policy close &
policy_pid=$!
for _ in {1..100}; do
  [[ $(grep -c '^shell suspend$' "$events" 2>/dev/null || true) -ge 2 ]] && break
  sleep 0.01
done
attempts=$(grep -c '^shell suspend$' "$events" 2>/dev/null || true)
if (( attempts < 2 )); then
  printf 'lid close did not retry a rejected secure transaction\n' >&2
  exit 1
fi
set_lid open
wait "$policy_pid"
policy_pid=""

# The rejection reason reaches the journal, and identical consecutive reasons
# are journalled once: a retry loop must not flood the journal while the lid
# stays closed.
reset_case
set_ac 0
set_external disconnected
set_lid closed
export RYOKU_SHELL_FAIL=1
export RYOKU_SHELL_FAIL_REASON='daemon not reachable at /run/user/9/ryoku-shell.sock'
export RYOKU_CLAMSHELL_RETRY=0.01
journal="$tmp/journal"
export JOURNAL_STUB="$journal"
run_helper policy close &
policy_pid=$!
for _ in {1..100}; do
  [[ $(grep -c '^shell suspend$' "$events" 2>/dev/null || true) -ge 3 ]] && break
  sleep 0.01
done
set_lid open
wait "$policy_pid"
policy_pid=""
grep -q 'daemon not reachable' "$journal" || {
  printf 'the suspend rejection reason never reached the journal\n' >&2
  exit 1
}
reasons=$(grep -c 'daemon not reachable' "$journal" || true)
if (( reasons != 1 )); then
  printf 'the identical rejection reason was journalled %s times, want 1\n' "$reasons" >&2
  exit 1
fi

# A compositor close event remains authoritative when ACPI exposes no readable
# lid state. A rejected transaction retries until the matching open event
# cancels it, rather than becoming a one-shot suspend attempt.
reset_case
set_ac 0
set_external connected
rm -f "$lid/state"
export RYOKU_SHELL_FAIL=1
export RYOKU_CLAMSHELL_RETRY=0.01
run_helper policy close &
policy_pid=$!
for _ in {1..100}; do
  [[ $(grep -c '^shell suspend$' "$events" 2>/dev/null || true) -ge 2 ]] && break
  sleep 0.01
done
attempts=$(grep -c '^shell suspend$' "$events" 2>/dev/null || true)
if (( attempts < 2 )); then
  printf 'unreadable lid state reduced a real close event to one attempt\n' >&2
  exit 1
fi
run_helper policy open
wait "$policy_pid"
policy_pid=""
[[ $(<"$event_state") == open ]] || {
  printf 'niri policy open did not cancel the unreadable-state close retry\n' >&2
  exit 1
}
if grep -q '^ryoku wm act output.enable' "$events"; then
  printf 'niri policy open changed compositor-owned output state\n' >&2
  exit 1
fi

# A matching open cancels the daemon-side transaction, not just its waiting CLI.
reset_case
set_ac 0
set_external disconnected
set_lid closed
block_dir="$tmp/suspend-block"
mkdir -p "$block_dir"
export RYOKU_SHELL_BLOCK_DIR="$block_dir"
run_helper policy close &
policy_pid=$!
for _ in {1..100}; do
  compgen -G "$block_dir/started-*" >/dev/null && break
  sleep 0.01
done
compgen -G "$block_dir/started-*" >/dev/null || {
  printf 'lid close never entered the cancellable suspend transaction\n' >&2
  exit 1
}
# A duplicate compositor/daemon close joins the transaction already retrying;
# it must not replace or cancel that token.
run_helper policy close
[[ $(find "$block_dir" -maxdepth 1 -name 'started-*' -type f | wc -l) -eq 1 ]] || {
  printf 'duplicate lid close started a competing suspend transaction\n' >&2
  exit 1
}
if compgen -G "$block_dir/cancelled-*" >/dev/null; then
  printf 'duplicate lid close cancelled the transaction already in flight\n' >&2
  exit 1
fi
set_lid open
run_helper policy open
wait "$policy_pid"
policy_pid=""
compgen -G "$block_dir/cancelled-*" >/dev/null || {
  printf 'lid open did not reach the daemon-side suspend cancellation\n' >&2
  exit 1
}
expect_events 'shell suspend'

# A daemon retry must not pin lid ownership after its login1 session becomes
# inactive, even while an in-flight shell suspend request is still blocked.
retry_activity="$tmp/retry-activity"
retry_deactivated="$tmp/retry-deactivated"
printf 'active\n' >"$retry_activity"
# shellcheck disable=SC2016
timeout 3 bash -c '
  source "$1"
  retry_activity_path=$2
  retry_deactivated_path=$3
  DAEMON_SESSION_ACTIVE=1
  close_event_current() { return 0; }
  clamshell_wanted() { return 1; }
  inhibitor_active() { return 1; }
  session_active_state() { cat "$retry_activity_path"; }
  deactivate_session_owner() {
    DAEMON_SESSION_ACTIVE=0
    : >"$retry_deactivated_path"
  }
  request_suspend() { sleep 10; return 1; }
  (sleep 0.2; printf "inactive\n" >"$retry_activity_path") &
  changer=$!
  suspend_while_closed
  wait "$changer"
  [[ -e $retry_deactivated_path && $DAEMON_SESSION_ACTIVE == 0 ]]
' _ "$helper" "$retry_activity" "$retry_deactivated" || {
  printf 'inactive session stayed wedged in the suspend retry loop\n' >&2
  exit 1
}

# The Hyprland handoff records only a panel that was enabled before this close.
# A physically connected panel that the user had already disabled stays off
# across both lid edges.
reset_case
set_ac 1
set_external connected
set_lid closed
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
export RYOKU_OUTPUT_DISABLED=false
run_helper lid close
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off'
[[ $(<"$panel_state") == eDP-1 ]] || {
  printf 'enabled internal panel was not recorded for lid-open restore\n' >&2
  exit 1
}
set_lid open
export SESSION_ACTIVE_VALUE=no
run_helper lid open
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off'
[[ -e $panel_state ]] || {
  printf 'inactive session consumed the active compositor panel receipt\n' >&2
  exit 1
}
export SESSION_ACTIVE_VALUE=yes
run_helper lid open
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off\nryoku wm act output.enable eDP-1 on'
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

# The compositor-owned startup sync handles a session that begins with the lid
# already closed even though no switch edge fires in that compositor instance.
reset_case
set_ac 1
set_external connected
rm -f "$lid/state"
export UPOWER_LID_STATE=closed
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
export RYOKU_OUTPUT_DISABLED=false
run_helper lid sync
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off'
export UPOWER_LID_STATE=open
run_helper lid sync
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off\nryoku wm act output.enable eDP-1 on'
# A sync that starts while another sync runs exits at once and changes nothing.
# In a config reload loop, hundreds of syncs queued on the panel lock.
export UPOWER_LID_STATE=closed
: >"$events"
exec {sync_hold}>"$RYOKU_CLAMSHELL_SYNC_LOCK"
flock "$sync_hold"
if ! timeout 5 "$helper" lid sync >"$tmp/helper.out" 2>&1; then
  printf 'a sync behind a running sync did not exit at once\n' >&2
  cat "$tmp/helper.out" >&2
  exit 1
fi
expect_events ''
exec {sync_hold}>&-
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

# A close-side provider failure is retried without waiting for another physical
# close edge, and the pre-close enabled state remains owned for reopen restore.
reset_case
set_ac 1
set_external connected
set_lid closed
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
export RYOKU_OUTPUT_DISABLED=false
export RYOKU_FAIL_PANEL_ONCE="$tmp/panel-close-failed-once"
export RYOKU_CLAMSHELL_RETRY=0.01
run_helper lid close
expect_events $'ryoku wm state\nryoku wm act output.enable eDP-1 off\nryoku wm state\nryoku wm act output.enable eDP-1 off'
[[ $(<"$panel_state") == eDP-1 ]] || {
  printf 'retried close forgot the panel enabled before handoff\n' >&2
  exit 1
}
set_lid open
run_helper lid open
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

reset_case
set_ac 1
set_external connected
set_lid closed
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
export RYOKU_OUTPUT_DISABLED=true
run_helper lid close
expect_events 'ryoku wm state'
[[ ! -e $panel_state ]] || {
  printf 'user-disabled internal panel was claimed by the lid handoff\n' >&2
  exit 1
}
set_lid open
run_helper lid open
expect_events 'ryoku wm state'
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
holder=""

# Reopening restores only panels this helper recorded after disabling them; a
# replayed open must not enable a user-disabled internal output.
reset_case
set_lid open
run_helper lid open
expect_events ''
printf 'eDP-1\n' >"$panel_state"
run_helper lid open
expect_events 'ryoku wm act output.enable eDP-1 on'
[[ ! -e $panel_state ]] || {
  printf 'successful panel restore left stale ownership state\n' >&2
  exit 1
}

# A transient provider failure is retried while the matching open edge remains.
reset_case
printf 'eDP-1\n' >"$panel_state"
export RYOKU_FAIL_PANEL_ONCE="$tmp/panel-failed-once"
export RYOKU_CLAMSHELL_RETRY=0.01
run_helper lid open
expect_events $'ryoku wm act output.enable eDP-1 on\nryoku wm act output.enable eDP-1 on'
unset RYOKU_FAIL_PANEL_ONCE

# The opt-in closed-lid policy: on AC a shut lid locks and blanks the panel
# instead of suspending, and reopening lights it again without touching the
# saved output layout.
keep_running_cfg() { printf '{"lid":{"keepRunningOnAc":%s,"onlyWhenPluggedIn":%s}}\n' "$1" "${2:-true}" >"$power_cfg"; }
hold_lid_owner() {
  sleep 60 &
  holder=$!
  printf '%s\n' "$holder" >"$state"
  export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
}
release_lid_owner() {
  kill "$holder" 2>/dev/null || true
  wait "$holder" 2>/dev/null || true
  holder=""
}

reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg true
hold_lid_owner
run_helper lid close
expect_events $'shell lock\nryoku wm act output.power off eDP-1'
[[ $(<"$power_state") == eDP-1 ]] || {
  printf 'keep-running close never recorded the blanked internal panel\n' >&2
  exit 1
}
set_lid open
run_helper lid open
expect_events $'shell lock\nryoku wm act output.power off eDP-1\nryoku wm act output.power on eDP-1'
[[ ! -e $power_state ]] || {
  printf 'keep-running panel restore left stale ownership state\n' >&2
  exit 1
}
release_lid_owner

# A reload while the lid is already shut runs the same close policy, so it must
# lock and blank rather than reach the suspend transaction.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg true
hold_lid_owner
run_helper lid sync
expect_events $'shell lock\nryoku wm act output.power off eDP-1'
set_lid open
run_helper lid open
release_lid_owner

# Battery never keeps running, even with the setting on: a laptop shut in a bag
# still suspends.
reset_case
set_ac 0
set_external disconnected
set_lid closed
keep_running_cfg true
run_helper policy close
expect_events 'shell suspend'

# A pre-upgrade config with no subordinate key remains AC-only.
reset_case
set_ac 0
set_external disconnected
set_lid closed
printf '{"lid":{"keepRunningOnAc":true}}\n' >"$power_cfg"
run_helper policy close
expect_events 'shell suspend'

# Explicitly allowing battery power keeps the locked machine running.
reset_case
set_ac 0
set_external disconnected
set_lid closed
keep_running_cfg true false
hold_lid_owner
run_helper lid close
expect_events $'shell lock\nryoku wm act output.power off eDP-1'
release_lid_owner

# An AC close allowed to run on battery remains awake after unplugging.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg true false
hold_lid_owner
run_helper lid close
set_ac 0
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 1 ]]
' _ "$helper" || { printf 'battery-allowed close suspended after unplugging\n' >&2; exit 1; }
expect_events $'shell lock\nryoku wm act output.power off eDP-1'
release_lid_owner

# Status says whether a closed lid may keep running on battery.
run_helper status
grep -qx 'keep-running-battery=allowed' "$tmp/helper.out" \
  || { printf 'status did not report the battery allowance\n' >&2; exit 1; }
keep_running_cfg true
run_helper status
grep -qx 'keep-running-battery=no' "$tmp/helper.out" \
  || { printf 'status reported battery allowed while AC-only\n' >&2; exit 1; }
keep_running_cfg true false

# The enable and AC-only condition must come from the same config snapshot.
# A two-read decision can combine the old enable with a new battery permission.
reset_case
set_ac 0
set_external disconnected
set_lid closed
keep_running_cfg true false
hold_lid_owner
CLAMSHELL_REAL_JQ="$(command -v jq)"
CLAMSHELL_JQ_READS="$tmp/lid-jq-reads"
export CLAMSHELL_REAL_JQ CLAMSHELL_JQ_READS
cat >"$bin/jq" <<'EOF'
#!/usr/bin/env bash
if [[ " $* " == *"$RYOKU_POWER_CONFIG"* ]]; then
  printf 'read\n' >>"$CLAMSHELL_JQ_READS"
fi
exec "$CLAMSHELL_REAL_JQ" "$@"
EOF
chmod +x "$bin/jq"
# shellcheck disable=SC2016
bash -c 'source "$1"; keep_closed_desired' _ "$helper" \
  || { printf 'battery-allowed policy was not selected\n' >&2; exit 1; }
[[ $(wc -l <"$CLAMSHELL_JQ_READS") == 1 ]] \
  || { printf 'lid policy read config more than once per decision\n' >&2; exit 1; }
rm -f "$bin/jq"
unset CLAMSHELL_REAL_JQ CLAMSHELL_JQ_READS
release_lid_owner

# Battery permission cannot bypass the lock or the main opt-in.
reset_case
set_ac 0
set_external disconnected
set_lid closed
keep_running_cfg true false
hold_lid_owner
export RYOKU_SHELL_LOCK_FAIL=1
run_helper lid close
expect_events $'shell lock\nshell suspend'
release_lid_owner
reset_case
set_ac 0
set_external disconnected
set_lid closed
keep_running_cfg false false
run_helper policy close
expect_events 'shell suspend'

# Off by default is the same as an explicit false on AC.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg false
run_helper policy close
expect_events 'shell suspend'

# An unconfirmed lock leaves the session readable behind the lid, so the close
# falls back to the secure suspend transaction.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg true
hold_lid_owner
export RYOKU_SHELL_LOCK_FAIL=1
run_helper lid close
expect_events $'shell lock\nshell suspend'
release_lid_owner

# A docked close hands the panel to the external display without locking. If
# that display goes away while the lid stays shut, the hardware edge must lock
# before the opt-in keeps the session awake; a stale docked decision may never
# carry over.
reset_case
set_ac 1
set_external connected
set_lid closed
keep_running_cfg true
hold_lid_owner
run_helper policy close
expect_events ''
set_external disconnected
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 1 ]]
' _ "$helper" || {
  printf 'the undocked edge did not keep the session awake\n' >&2
  exit 1
}
expect_events $'shell lock\nryoku wm act output.power off eDP-1'

# A subsequent evaluate with the lock already confirmed does not re-lock.
: >"$events"
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 1 ]]
' _ "$helper" || {
  printf 'a subsequent evaluate failed with keep-running confirmed\n' >&2
  exit 1
}
expect_events ''

# Reconnecting the external monitor clears the keep-lock confirmation so that
# unlocking while docked cannot leave a later undocked edge unprotected.
: >"$events"
set_external connected
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 1 ]]
' _ "$helper" || {
  printf 're-docked evaluate failed\n' >&2
  exit 1
}
expect_events ''
[[ ! -f $keep_state ]] || {
  printf 're-docking did not clear the keep-lock confirmation\n' >&2
  exit 1
}

# Disconnecting again requires and confirms a fresh lock.
: >"$events"
set_external disconnected
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 1 ]]
' _ "$helper" || {
  printf 'second undock did not keep the session awake\n' >&2
  exit 1
}
expect_events $'shell lock\nryoku wm act output.power off eDP-1'
[[ -f $keep_state ]] || {
  printf 'second undock did not confirm the fresh lock\n' >&2
  exit 1
}
release_lid_owner

# The same edge falls back to suspend when that lock cannot be confirmed.
reset_case
set_ac 1
set_external connected
set_lid closed
keep_running_cfg true
hold_lid_owner
run_helper policy close
set_external disconnected
export RYOKU_SHELL_LOCK_FAIL=1
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  evaluate
  [[ $PREV_WANTED == 0 ]]
' _ "$helper" || {
  printf 'the undocked edge stayed awake after a refused lock\n' >&2
  exit 1
}
expect_events $'shell lock\nshell suspend'
release_lid_owner

# An in-flight secure suspend is never cancelled by the opt-in: only a live
# docked close, or a lock confirmed for this very close, may stop it, because
# anything less could leave the session unlocked behind the lid.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg false
hold_lid_owner
block_dir="$tmp/keep-block"
mkdir -p "$block_dir"
export RYOKU_SHELL_BLOCK_DIR="$block_dir"
run_helper policy close &
policy_pid=$!
for _ in {1..100}; do
  compgen -G "$block_dir/started-*" >/dev/null && break
  sleep 0.01
done
compgen -G "$block_dir/started-*" >/dev/null || {
  printf 'keep-running regression test never entered the suspend transaction\n' >&2
  exit 1
}
keep_running_cfg true
sleep 0.2
if compgen -G "$block_dir/cancelled-*" >/dev/null; then
  printf 'the keep-running opt-in cancelled an in-flight secure suspend\n' >&2
  exit 1
fi
set_lid open
run_helper policy open
wait "$policy_pid"
policy_pid=""
release_lid_owner
expect_events 'shell suspend'

# Unplugging AC while the lid is already shut is a fresh suspend edge, even
# though no closed-lid event arrives from the compositor. The confirmed lock is
# what let the lid stay shut awake in the first place.
reset_case
set_ac 1
set_external disconnected
set_lid closed
keep_running_cfg true
printf 'locked\n' >"$keep_state"
# shellcheck disable=SC2016
bash -c '
  source "$1"
  DAEMON_SESSION_ACTIVE=1
  PREV_WANTED=1
  inhibitor_active() { return 0; }
  awake_wanted || exit 10
  printf "0\n" >"$RYOKU_POWER_SUPPLY_DIR/AC/online"
  evaluate
  [[ $PREV_WANTED == 0 ]]
' _ "$helper" || {
  printf 'unplugging AC with the lid shut did not release the keep-running hold\n' >&2
  exit 1
}
expect_events 'shell suspend'


# The login1 activity watcher keeps the daemon alive but transfers low-level
# lid ownership away from an inactive session and back on activation.
rm -f "$state" "$activity_state" "$event_fifo"
mkfifo -m 600 "$event_fifo"
SESSION_CONTROL_FIFO="$event_fifo" SESSION_CONTROL_STATE="$state" \
  SESSION_CONTROL_ACTIVITY="$activity_state" bash -c '
    exec 3<>"$SESSION_CONTROL_FIFO"
    while read -r event <&3; do
      case "$event" in
        "RYOKU_SESSION_ACTIVE no")
          rm -f "$SESSION_CONTROL_STATE"
          printf "inactive\n" >"$SESSION_CONTROL_ACTIVITY"
          ;;
        "RYOKU_SESSION_ACTIVE yes")
          printf "%s\n" "$$" >"$SESSION_CONTROL_STATE"
          printf "active\n" >"$SESSION_CONTROL_ACTIVITY"
          ;;
      esac
    done
  ' &
session_probe_pid=$!
TARGET_PID="$session_probe_pid" bash -c '
  source "$1"
  daemon_pid() { printf "%s\n" "$TARGET_PID"; }
  inhibitor_active() { [[ -e $INHIBIT_STATE ]]; }
  cmd_session_active no
' _ "$helper"
[[ $(<"$activity_state") == inactive && ! -e $state ]] || {
  printf 'inactive session did not release its lid owner\n' >&2
  exit 1
}
TARGET_PID="$session_probe_pid" bash -c '
  source "$1"
  daemon_pid() { printf "%s\n" "$TARGET_PID"; }
  inhibitor_active() { [[ -e $INHIBIT_STATE ]]; }
  cmd_session_active yes
' _ "$helper"
[[ $(<"$activity_state") == active && -e $state ]] || {
  printf 'reactivated session did not reacquire its lid owner\n' >&2
  exit 1
}
kill "$session_probe_pid"
wait "$session_probe_pid" 2>/dev/null || true
session_probe_pid=""
rm -f "$state" "$activity_state" "$event_fifo"

# Monitor exits normally publish into the event FIFO, so recovery does not wait
# for the silent-death fallback. A SIGKILL still gets noticed at that deadline.
cat >"$bin/dbus-monitor" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' 'signal sender=org.freedesktop.DBus -> destination=:1.1 interface=org.freedesktop.DBus; member=NameAcquired'
exec sleep infinity
EOF
cat >"$bin/udevadm" <<'EOF'
#!/usr/bin/env bash
printf '%s %s\n' "$BASHPID" "$PPID" >>"$CLAMSHELL_MONITOR_PIDS"
if [[ ${CLAMSHELL_UDEV_MODE:-} == announced ]] &&
   [[ ! -e $CLAMSHELL_UDEV_ONCE ]]; then
  : >"$CLAMSHELL_UDEV_ONCE"
  exit 0
fi
exec sleep infinity
EOF
chmod +x "$bin/dbus-monitor" "$bin/udevadm"

wait_for_monitor_count() {
  local wanted=$1 attempts
  for attempts in {1..120}; do
    [[ -r $monitor_pids_file ]] &&
      [[ $(wc -l <"$monitor_pids_file") -ge $wanted ]] && return 0
    sleep 0.05
  done
  return 1
}

reset_case
: >"$monitor_pids_file"
export INHIBIT_ACCEPT_STATE=1
export CLAMSHELL_MONITOR_PIDS="$monitor_pids_file"
export CLAMSHELL_UDEV_MODE=announced
export CLAMSHELL_UDEV_ONCE="$tmp/udev-announced"
RYOKU_CLAMSHELL_MONITOR_FALLBACK=30 "$helper" daemon >"$tmp/daemon-announced.out" 2>&1 &
daemon_test_pid=$!
wait_for_monitor_count 2 || {
  cat "$tmp/daemon-announced.out" >&2
  printf 'announced hardware monitor exit waited for the fallback deadline\n' >&2
  exit 1
}
kill "$daemon_test_pid" 2>/dev/null || true
wait "$daemon_test_pid" 2>/dev/null || true
daemon_test_pid=""

reset_case
: >"$monitor_pids_file"
export INHIBIT_ACCEPT_STATE=1
export CLAMSHELL_UDEV_MODE=blocked
RYOKU_CLAMSHELL_MONITOR_FALLBACK=1 "$helper" daemon >"$tmp/daemon-silent.out" 2>&1 &
daemon_test_pid=$!
wait_for_monitor_count 1 || {
  cat "$tmp/daemon-silent.out" >&2
  printf 'hardware monitor did not start for the silent-exit case\n' >&2
  exit 1
}
read -r silent_child silent_parent <"$monitor_pids_file"
kill -KILL "$silent_parent" "$silent_child" 2>/dev/null || true
wait_for_monitor_count 2 || {
  cat "$tmp/daemon-silent.out" >&2
  printf 'silently killed hardware monitor missed its fallback deadline\n' >&2
  exit 1
}
kill "$daemon_test_pid" 2>/dev/null || true
wait "$daemon_test_pid" 2>/dev/null || true
daemon_test_pid=""
unset CLAMSHELL_UDEV_MODE CLAMSHELL_UDEV_ONCE CLAMSHELL_MONITOR_PIDS INHIBIT_ACCEPT_STATE

# `stop` adopts a pre-upgrade daemon that has no PID state file, using the
# exact current-user daemon command line rather than killing unrelated jobs.
cat >"$bin/ryoku-clamshell" <<'EOF'
#!/usr/bin/env bash
trap 'exit 0' TERM INT HUP
while :; do sleep 0.05; done
EOF
chmod +x "$bin/ryoku-clamshell"
"$bin/ryoku-clamshell" daemon &
legacy_pid=$!
export CLAMSHELL_LEGACY_PID="$legacy_pid"
sleep 0.05
sleep 60 &
holder=$!
printf '%s\n' "$holder" >"$state"
export INHIBIT_JSON="{\"type\":\"a(ssssuu)\",\"data\":[[[\"handle-lid-switch\",\"ryoku-clamshell\",\"test\",\"block\",$uid,$holder]]]}"
run_helper stop
for _ in {1..40}; do
  kill -0 "$legacy_pid" 2>/dev/null || break
  sleep 0.05
done
if kill -0 "$legacy_pid" 2>/dev/null; then
  printf 'pre-upgrade clamshell daemon was not adopted and stopped\n' >&2
  exit 1
fi
wait "$legacy_pid" 2>/dev/null || true
legacy_pid=""
if kill -0 "$holder" 2>/dev/null; then
  printf 'pre-upgrade lid inhibitor was left orphaned\n' >&2
  exit 1
fi
wait "$holder" 2>/dev/null || true
holder=""


# A leaked non-daemon holder (the pre-fix orphan udevadm monitor) must be
# reclaimed instead of answered with a silent exit 0, and a holder that IS the
# recorded daemon must stay untouched and read as "already running" (#274).
log() { printf '%s\n' "$*" >&2; }
# shellcheck source=/dev/null
source <(sed -n '/^lock_holder_pids()/,/^}/p;/^reclaim_stale_clamshell_lock()/,/^}/p' "$helper")
# read by the sourced reclaim function, not by this file directly
# shellcheck disable=SC2034
DAEMON_STATE="$daemon_state"

spawn_orphan() {
  setsid bash -c 'exec 9>"'"$run"'/ryoku-clamshell.lock"; flock 9; exec sleep 30' &
  orphan_pid=$!
  local _
  for _ in {1..50}; do flock -n "$run/ryoku-clamshell.lock" -c true 2>/dev/null || return 0; sleep 0.05; done
  printf 'test could not establish the orphan lock holder\n' >&2
  exit 1
}

spawn_orphan
rm -f "$daemon_state"
reclaim_stale_clamshell_lock
rc=$?
[[ $rc -eq 0 ]] || { printf 'reclaim of a leaked non-daemon holder must succeed, got %s\n' "$rc" >&2; exit 1; }
for _ in {1..50}; do kill -0 "$orphan_pid" 2>/dev/null || break; sleep 0.05; done
kill -0 "$orphan_pid" 2>/dev/null && { printf 'the leaked holder survived the reclaim\n' >&2; exit 1; }
flock -n "$run/ryoku-clamshell.lock" -c true 2>/dev/null   || { printf 'the lock stayed pinned after the reclaim\n' >&2; exit 1; }

spawn_orphan
printf '%s\n' "$orphan_pid" >"$daemon_state"
if reclaim_stale_clamshell_lock; then
  printf 'a recorded live daemon holder must never be reclaimed\n' >&2
  exit 1
fi
kill -0 "$orphan_pid" 2>/dev/null || { printf 'the recorded daemon holder was killed\n' >&2; exit 1; }
kill "$orphan_pid" 2>/dev/null || true
wait "$orphan_pid" 2>/dev/null || true
orphan_pid=""

printf 'clamshell policy: ok\n'
