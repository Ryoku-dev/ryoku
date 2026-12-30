#!/usr/bin/env bash
# Hermetic behavior test for graphical-session selection and the per-user half
# of the package power cutover.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
helper="$here/../system/hardware/power/ryoku-power-cutover"
tmp="$(mktemp -d)"
session_env_pid=""
lock_client_pid=""
stable_launcher_pid=""
cleanup() {
  [[ -z $session_env_pid ]] || kill "$session_env_pid" 2>/dev/null || true
  [[ -z $lock_client_pid ]] || kill "$lock_client_pid" 2>/dev/null || true
  [[ -z $stable_launcher_pid ]] || kill "$stable_launcher_pid" 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
fail() { echo "FAIL: $1" >&2; exit 1; }

cat >"$tmp/ryoku-host" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${1:-} == init ]]; then
  printf '%s\n' "${RYOKU_TEST_INIT:-systemd}"
  exit 0
fi
if [[ ${1:-} == pkgmgr ]]; then
  printf '%s\n' "${RYOKU_TEST_PKGMGR:-pacman}"
  exit 0
fi
[[ ${RYOKU_TEST_INIT:-systemd} == runit ]]
printf 'ryoku-host %s\n' "$*" >>"$RUNIT_LOG"
state=${RUNIT_STATE:?}
case "${1:-}:${2:-}" in
  transient:start)
    job=$3
    : >"$state/transient-$job"
    args="$*"
    [[ $args != *elogind-inhibit* ]] || : >"$CUTOVER_STATE/runit-inhibitor"
    if [[ $args == *generation-guard-hold* ]]; then
      printf 'test\n' >"${*: -1}"
    elif [[ $args == *launch-guard-hold* ]]; then
      printf 'test\n' >"${*: -1}"
    elif [[ $args == *'watch-session '* ]]; then
      sid=${*: -1}
      if [[ $sid == unbound ]]; then
        sid=${*: -2:1}
        printf '%s\n' "$sid" >"$XDG_RUNTIME_DIR/ryoku-session-observer.$sid.ready"
      else
        printf '%s\n' "$sid" >"$XDG_RUNTIME_DIR/ryoku-session-guard.$sid.ready"
      fi
    elif [[ $args == *ryoku-session-lock-* ]]; then
      for arg in "$@"; do
        [[ $arg == XDG_SESSION_ID=* ]] || continue
        : >"$CUTOVER_STATE/proof-${arg#*=}"
      done
    fi
    ;;
  transient:is-active)
    [[ -e $state/transient-$3 ]]
    ;;
  transient:stop)
    rm -f "$state/transient-$3"
    [[ $3 != ryoku-power-cutover-guard ]] ||
      rm -f "$CUTOVER_STATE/runit-inhibitor"
    ;;
  svc:--user)
    verb=${3:-}
    shift 3
    case "$verb" in
      env)
        mkdir -p "$TURNSTILE_ENV_DIR"
        for entry in "$@"; do
          printf '%s' "${entry#*=}" >"$TURNSTILE_ENV_DIR/${entry%%=*}"
        done
        printf 'dbus-update-activation-environment %s\n' "$*" >>"$RUNIT_LOG"
        ;;
      is-active)
        unit=${1%%.*}
        [[ -e $state/service-$unit ]]
        ;;
      start|restart)
        sv "$verb" "$@" >/dev/null
        for unit in "$@"; do
          : >"$state/service-${unit%%.*}"
          case "${unit%%.*}" in
            ryoku-shell) : >"$CUTOVER_STATE/started" ;;
            ryoku-idle) : >"$CUTOVER_STATE/idle-unit" ;;
            ryoku-clamshell) : >"$CUTOVER_STATE/clamshell-unit" ;;
          esac
        done
        ;;
      stop)
        sv "$verb" "$@" >/dev/null
        for unit in "$@"; do rm -f "$state/service-${unit%%.*}"; done
        ;;
      reset-failed|daemon-reload) ;;
      *) exit 2 ;;
    esac
    ;;
  *) exit 2 ;;
esac
EOF
chmod +x "$tmp/ryoku-host"
export RYOKU_HOST_BIN="$tmp/ryoku-host"

test_deferred_transaction_wait() {
  local manager=$1
  local busy=$tmp/transaction-$manager
  rm -rf "$busy" "$tmp/deferred-$manager" "$tmp/deferred-marker"
  case "$manager" in
    pacman|xbps) : >"$busy" ;;
    dnf)
      mkdir -p "$busy"
      printf 'dnf5\n' >"$busy/comm"
      ;;
  esac
  RYOKU_TEST_PKGMGR="$manager" \
    RYOKU_PACMAN_DB_LOCK="$busy" RYOKU_XBPS_DB_LOCK="$busy" \
    RYOKU_PROC_ROOT="$tmp/transaction-proc-$manager" \
    RYOKU_CUTOVER_MARKER="$tmp/deferred-marker" \
    RYOKU_PACKAGE_WAIT_ATTEMPTS=100 RYOKU_PACKAGE_WAIT_DELAY=0.01 \
    RYOKU_DEFERRED_PROOF="$tmp/deferred-$manager" \
    RYOKU_DEFERRED_BUSY="$busy" \
    bash -c '
      set -euo pipefail
      source "$1"
      manager=$2
      case "$manager" in
        dnf)
          mkdir -p "$RYOKU_PROC_ROOT/42"
          cp "$RYOKU_DEFERRED_BUSY/comm" "$RYOKU_PROC_ROOT/42/comm"
          released="$RYOKU_PROC_ROOT/42"
          ;;
        xbps)
          exec 9<>"$RYOKU_DEFERRED_BUSY"
          flock 9
          ;;
        *) released="$RYOKU_DEFERRED_BUSY" ;;
      esac
      root_cutover() {
        if package_transaction_busy "$manager"; then
          echo "cutover ran while $manager was busy" >&2
          return 91
        fi
        : >"$RYOKU_DEFERRED_PROOF"
      }
      if [[ $manager == xbps ]]; then
        (sleep 0.08; flock -u 9) &
      else
        (sleep 0.08; rm -rf "$released") &
      fi
      finish_deferred_cutover "$manager"
      wait
    ' _ "$helper" "$manager"
  [[ -e $tmp/deferred-$manager ]] \
    || fail "$manager deferred cutover did not run after its transaction released"
}

for manager in pacman dnf xbps; do
  test_deferred_transaction_wait "$manager"
done

mkdir -p "$tmp/session-bin" "$tmp/provider-bin" "$tmp/runtime"/{1001,1002,1003,1004,1005,1006}
python3 - \
  "$tmp/runtime/1001/bus" "$tmp/runtime/1002/bus" \
  "$tmp/runtime/1003/bus" "$tmp/runtime/1004/bus" \
  "$tmp/runtime/1005/bus" "$tmp/runtime/1006/bus" <<'PY'
import socket
import sys

for path in sys.argv[1:]:
    sock = socket.socket(socket.AF_UNIX)
    sock.bind(path)
    sock.close()
PY
cat >"$tmp/session-bin/loginctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${LOGINCTL_FAIL_LIST:-0} == 1 && $1 == list-sessions ]]; then
  exit 1
fi
if [[ $1 == list-sessions ]]; then
  cat <<'SESSIONS'
1 1001 alice seat0
7 1001 alice seat0
2 1002 sddm seat0
3 1003 worker -
4 1004 locker seat0
5 1005 carol seat1
6 1006 gnome seat0
SESSIONS
  exit 0
fi
if [[ $1 == show-session && $# == 2 ]]; then
  exit 0
fi
[[ $1 == show-session && $3 == -p && $5 == --value ]]
if [[ ${LOGINCTL_FAIL_PROPERTY:-} == "$2:$4" ]]; then
  exit 1
fi
case "$2:$4" in
  1:Type|2:Type|3:Type|4:Type|6:Type|7:Type) echo wayland ;;
  5:Type) echo x11 ;;
  1:Class|7:Class) echo user ;;
  2:Class) echo greeter ;;
  3:Class) echo background ;;
  4:Class) echo lock-screen ;;
  5:Class) echo user-early ;;
  6:Class) echo user ;;
  1:Desktop|3:Desktop|4:Desktop|7:Desktop) echo Hyprland ;;
  2:Desktop) echo SDDM ;;
  5:Desktop) echo niri ;;
  6:Desktop) echo GNOME ;;
  1:User|7:User) echo 1001 ;;
  2:User) echo 1002 ;;
  3:User) echo 1003 ;;
  4:User) echo 1004 ;;
  5:User) echo 1005 ;;
  6:User) echo 1006 ;;
  1:State) echo online ;;
  5:State|7:State) echo active ;;
  1:Active) echo no ;;
  5:Active|7:Active) echo yes ;;
  *) exit 1 ;;
esac
EOF
cat >"$tmp/session-bin/getent" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ $1 == passwd ]]
case "$2" in
  1001) echo 'alice:x:1001:1001::/home/alice:/bin/bash' ;;
  1002) echo 'sddm:x:1002:1002::/var/lib/sddm:/usr/bin/nologin' ;;
  1003) echo 'worker:x:1003:1003::/var/lib/worker:/usr/bin/nologin' ;;
  1004) echo 'locker:x:1004:1004::/home/locker:/bin/bash' ;;
  1005) echo 'carol:x:1005:1005::/home/carol:/bin/bash' ;;
  1006) echo 'gnome:x:1006:1006::/home/gnome:/bin/bash' ;;
  *) exit 2 ;;
esac
EOF
cat >"$tmp/session-bin/pgrep" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ $1 == -u && $3 == -x ]] || exit 2
[[ " ${RYOKU_RUNNING_UIDS-1001} " == *" $2 "* ]]
EOF
chmod +x "$tmp/session-bin/loginctl" "$tmp/session-bin/getent" "$tmp/session-bin/pgrep"
for provider in hyprland niri; do
  : >"$tmp/provider-bin/ryoku-wm-$provider"
  chmod +x "$tmp/provider-bin/ryoku-wm-$provider"
done
users="$(
  PATH="$tmp/session-bin:$PATH" RYOKU_CUTOVER_RUNTIME_ROOT="$tmp/runtime" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    bash -c 'source "$1"; session_users' _ "$helper"
)"
[[ $users == 'alice 1001 7' ]] \
  || fail "session selection did not choose only each user's active Ryoku Wayland login: $users"
for running in 1001 ""; do
  users="$(
    RYOKU_RUNNING_UIDS="$running" PATH="$tmp/session-bin:$PATH" \
      RYOKU_CUTOVER_RUNTIME_ROOT="$tmp/runtime" \
      RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
      bash -c 'source "$1"; package_session_users' _ "$helper"
  )"
  if [[ -n $running ]]; then
    [[ $users == 'alice 1001 7' ]] \
      || fail "the package hook skipped a session Ryoku runs in: $users"
  else
    [[ -z $users ]] \
      || fail "the package hook selected a session running another shell, not Ryoku: $users"
  fi
done
if LOGINCTL_FAIL_LIST=1 PATH="$tmp/session-bin:$PATH" \
    RYOKU_CUTOVER_RUNTIME_ROOT="$tmp/runtime" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    bash -c 'source "$1"; session_users' _ "$helper" >/dev/null 2>&1; then
  fail "a login1 session-list failure was accepted as an empty session set"
fi
if LOGINCTL_FAIL_PROPERTY=1:Type PATH="$tmp/session-bin:$PATH" \
    RYOKU_CUTOVER_RUNTIME_ROOT="$tmp/runtime" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    bash -c 'source "$1"; session_users' _ "$helper" >/dev/null 2>&1; then
  fail "a live session property failure was accepted as an absent session"
fi

mkdir -p "$tmp/guard-bin"
cat >"$tmp/guard-bin/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  is-active) [[ -e $GUARD_STATE ]] ;;
  reset-failed) ;;
  stop) rm -f "$GUARD_STATE" ;;
  *) exit 2 ;;
esac
EOF
cat >"$tmp/guard-bin/systemd-run" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
: >"$GUARD_STATE"
EOF
cat >"$tmp/guard-bin/systemd-inhibit" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ ${1:-} == --list ]]
[[ -e $GUARD_STATE ]] && printf 'sleep ryoku-package-cutover block\n'
EOF
chmod +x "$tmp/guard-bin"/*
GUARD_STATE="$tmp/guard-active" PATH="$tmp/guard-bin:$PATH" \
  bash -c 'source "$1"; start_guard' _ "$helper"
[[ -e $tmp/guard-active ]] \
  || fail "package cutover guard did not survive its acquiring process"
GUARD_STATE="$tmp/guard-active" PATH="$tmp/guard-bin:$PATH" \
  bash -c 'source "$1"; start_guard; stop_guard' _ "$helper"
[[ ! -e $tmp/guard-active ]] \
  || fail "successful package cutover did not release its durable guard"

mkdir -p "$tmp/pre-upgrade-systemd"
for lifecycle in pre_install pre_upgrade; do
  GUARD_STATE="$tmp/guard-active" \
    RYOKU_SYSTEMD_RUNTIME_DIR="$tmp/pre-upgrade-systemd" \
    PATH="$tmp/guard-bin:$PATH" \
    bash -c 'source "$1"; "$2"' _ \
      "$here/../release/packages/ryoku-desktop/ryoku-desktop.install" "$lifecycle"
  [[ -e $tmp/guard-active ]] \
    || fail "$lifecycle did not block sleep before package extraction"
  GUARD_STATE="$tmp/guard-active" PATH="$tmp/guard-bin:$PATH" systemctl stop \
    ryoku-power-cutover-guard.service
done

mkdir -p "$tmp/install-bin"
cat >"$tmp/install-bin/systemd-run" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >"$CUTOVER_SCHEDULE_LOG"
exit "${CUTOVER_SCHEDULE_FAIL:-0}"
EOF
chmod +x "$tmp/install-bin/systemd-run"
RYOKU_MANAGED_UPDATE=1 CUTOVER_SCHEDULE_LOG="$tmp/scheduled" \
  PATH="$tmp/install-bin:$PATH" sh -c '. "$1"; _schedule_power_cutover' _ \
  "$here/../release/packages/ryoku-desktop/ryoku-desktop.install"
[[ ! -e $tmp/scheduled ]] \
  || fail "managed first rollout raced stage2 with a deferred cutover"

mkdir -p "$tmp/systemd-runtime"
: >"$tmp/cutover-helper"
chmod +x "$tmp/cutover-helper"
if CUTOVER_SCHEDULE_FAIL=1 CUTOVER_SCHEDULE_LOG="$tmp/schedule-failed" \
    RYOKU_SYSTEMD_RUNTIME_DIR="$tmp/systemd-runtime" \
    RYOKU_POWER_CUTOVER_HELPER="$tmp/cutover-helper" \
    RYOKU_POWER_CUTOVER_MARKER="$tmp/no-marker" PATH="$tmp/install-bin:$PATH" \
    sh -c '. "$1"; _schedule_power_cutover' _ \
      "$here/../release/packages/ryoku-desktop/ryoku-desktop.install" >/dev/null 2>&1; then
  fail "first-rollout cutover accepted a failed migration enqueue"
fi
CUTOVER_SCHEDULE_LOG="$tmp/schedule-ok" \
  RYOKU_SYSTEMD_RUNTIME_DIR="$tmp/systemd-runtime" \
  RYOKU_POWER_CUTOVER_HELPER="$tmp/cutover-helper" \
  RYOKU_POWER_CUTOVER_MARKER="$tmp/no-marker" PATH="$tmp/install-bin:$PATH" \
  sh -c '. "$1"; _schedule_power_cutover' _ \
    "$here/../release/packages/ryoku-desktop/ryoku-desktop.install"
grep -q -- '--property=StartLimitIntervalSec=0' "$tmp/schedule-ok" \
  || fail "first-rollout migration did not disable transient-unit rate limiting"

if (( EUID == 0 )); then
  mkdir -p "$tmp/systemd-package-bin"
  ln -s "$tmp/ryoku-host" "$tmp/systemd-package-bin/ryoku-host"
  cat >"$tmp/systemd-package-bin/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ $* == *'stop ryoku-qylock-cutover-wait.service'* &&
      -e ${STAGED_HELPER:?} ]]; then
  printf 'late waiter retirement\n' >>"$CUTOVER_LOG"
fi
printf 'systemctl %s\n' "$*" >>"$CUTOVER_LOG"
EOF
  for command in systemd-inhibit systemd-run pgrep; do
    cat >"$tmp/systemd-package-bin/$command" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
  done
  chmod +x "$tmp/systemd-package-bin"/*
  : >"$tmp/systemd-package.log"
  CUTOVER_LOG="$tmp/systemd-package.log" \
    STAGED_HELPER="$tmp/systemd-package-helper" \
    RYOKU_HOST_BIN="$tmp/systemd-package-bin/ryoku-host" \
    RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/systemd-package-helper" \
    RYOKU_CUTOVER_RUNTIME_SESSIONS="$tmp/systemd-package-sessions" \
    RYOKU_CUTOVER_MARKER="$tmp/systemd-package-marker" \
    PATH="$tmp/systemd-package-bin:$PATH" \
    bash -c 'source "$1"
      package_session_users() { printf "alice 1000 9\n"; }
      start_guard() { return 0; }
      prepare_package' _ "$helper"
  grep -qxF \
    'systemctl --user --machine=alice@ stop ryoku-qylock-cutover-wait.service' \
    "$tmp/systemd-package.log" ||
    fail "package preparation did not retire the session waiter"
  if grep -qF 'late waiter retirement' "$tmp/systemd-package.log"; then
    fail "package preparation staged the runtime helper before retiring its waiter"
  fi
  [[ -x $tmp/systemd-package-helper ]] ||
    fail "package preparation did not stage its runtime helper"

  mkdir -p "$tmp/runit-package-bin" "$tmp/runit-package-state" \
    "$tmp/runit-package-target"
  cat >"$tmp/runit-package-bin/elogind-inhibit" <<'EOF'
#!/usr/bin/env bash
if [[ ${1:-} == --list && -e $CUTOVER_STATE/runit-inhibitor ]]; then
  printf 'sleep ryoku-package-cutover block\n'
fi
EOF
  cat >"$tmp/runit-package-bin/loginctl" <<'EOF'
#!/usr/bin/env bash
case "${1:-}" in
  list-sessions|reload) exit 0 ;;
  *) exit 1 ;;
esac
EOF
  for command in systemctl systemd-run systemd-inhibit systemd-escape; do
    cat >"$tmp/runit-package-bin/$command" <<'EOF'
#!/usr/bin/env bash
printf 'forbidden %s %s\n' "$(basename "$0")" "$*" >>"$RUNIT_LOG"
exit 97
EOF
  done
  chmod +x "$tmp/runit-package-bin"/*
  printf '#!/bin/sh\nexit 0\n' >"$tmp/runit-package-target/ryoku-idle"
  cp "$tmp/runit-package-target/ryoku-idle" \
    "$tmp/runit-package-target/ryoku-clamshell"
  chmod +x "$tmp/runit-package-target"/*
  : >"$tmp/runit-package.log"
  RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/runit-package.log" \
    RUNIT_STATE="$tmp/runit-package-state" \
    CUTOVER_STATE="$tmp/runit-package-state" \
    RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/runit-package-helper" \
    RYOKU_CUTOVER_RUNTIME_SESSIONS="$tmp/runit-package-sessions" \
    RYOKU_CUTOVER_MARKER="$tmp/runit-package-marker" \
    RYOKU_CUTOVER_TARGET_ROOT="$tmp/runit-package-target" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    PATH="$tmp/runit-package-bin:$PATH" "$helper" prepare-package
  [[ -e $tmp/runit-package-state/runit-inhibitor ]] ||
    fail "runit package preparation did not hold sleep across extraction"
  RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/runit-package.log" \
    RUNIT_STATE="$tmp/runit-package-state" \
    CUTOVER_STATE="$tmp/runit-package-state" \
    RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/runit-package-helper" \
    RYOKU_CUTOVER_RUNTIME_SESSIONS="$tmp/runit-package-sessions" \
    RYOKU_CUTOVER_MARKER="$tmp/runit-package-marker" \
    RYOKU_CUTOVER_TARGET_ROOT="$tmp/runit-package-target" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    PATH="$tmp/runit-package-bin:$PATH" "$helper" package
  [[ ! -e $tmp/runit-package-helper ]] ||
    fail "transaction cutover left its staged helper behind"
  cat >"$tmp/failing-package-helper" <<'EOF'
#!/usr/bin/env bash
: >"$STALE_HELPER_RAN"
exit 97
EOF
  chmod +x "$tmp/failing-package-helper"
  cp "$tmp/failing-package-helper" "$tmp/runit-package-helper"
  if RYOKU_TEST_INIT=runit \
      STALE_HELPER_RAN="$tmp/stale-helper-ran" \
      RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/runit-package-helper" \
      "$helper" package; then
    fail "transaction accepted a failed staged helper"
  fi
  [[ -e $tmp/stale-helper-ran ]] ||
    fail "transaction did not run its staged helper"
  [[ ! -e $tmp/runit-package-helper ]] ||
    fail "failed transaction cutover left its staged helper behind"
  rm -f "$tmp/stale-helper-ran"
  cp "$tmp/failing-package-helper" "$tmp/runit-package-helper"
  RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/runit-package.log" \
    RUNIT_STATE="$tmp/runit-package-state" \
    CUTOVER_STATE="$tmp/runit-package-state" \
    STALE_HELPER_RAN="$tmp/stale-helper-ran" \
    RYOKU_CUTOVER_STAGED=1 \
    RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/runit-package-helper" \
    RYOKU_CUTOVER_RUNTIME_SESSIONS="$tmp/runit-package-sessions" \
    RYOKU_CUTOVER_MARKER="$tmp/runit-package-marker" \
    RYOKU_CUTOVER_TARGET_ROOT="$tmp/runit-package-target" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/provider-bin" \
    PATH="$tmp/runit-package-bin:$PATH" "$helper" package
  [[ ! -e $tmp/stale-helper-ran ]] ||
    fail "installed recovery executed a stale staged helper"
  [[ ! -e $tmp/runit-package-helper ]] ||
    fail "installed recovery did not remove the stale staged helper"
  [[ ! -e $tmp/runit-package-state/runit-inhibitor ]] ||
    fail "runit package cutover did not release its sleep guard"
  if grep -q '^forbidden ' "$tmp/runit-package.log"; then
    fail "runit package cutover invoked a systemd primitive"
  fi
fi

if (( EUID == 0 )); then
  echo "power-cutover: user transaction skipped as root"
  exit 0
fi

mkdir -p "$tmp/bin" "$tmp/state" "$tmp/runtime-user"
export RYOKU_SESSION_DISPLAY_TRIES=0
cat >"$tmp/bin/fake" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
name="$(basename "$0")"
if [[ ${RYOKU_TEST_INIT:-systemd} == runit ]]; then
  case "$name" in
    systemctl|systemd-run|systemd-inhibit|systemd-escape)
      printf '%s %s\n' "$name" "$*" >>"$CUTOVER_LOG"
      exit 97
      ;;
  esac
fi
if [[ $name == systemctl && ${1:-} == --user && ${2:-} == is-active ]]; then
  case "${4:-}" in
    ryoku-clamshell.service|ryoku-clamshell-cutover.service) [[ -e $CUTOVER_STATE/clamshell-unit ]] ;;
    ryoku-idle.service|ryoku-idle-cutover.service) [[ -e $CUTOVER_STATE/idle-unit ]] ;;
    ryoku-power-cutover-guard.service) [[ -e $CUTOVER_STATE/user-guard ]] ;;
    ryoku-qylock-generation-guard.service) [[ -e $CUTOVER_STATE/generation-guard ]] ;;
    ryoku-qylock-launch-guard.service) [[ -e $CUTOVER_STATE/launch-guard ]] ;;
    ryoku-session-guard@*.service) [[ ${NO_WATCH_READY:-0} != 1 ]] ;;
    ryoku-session-observer@*.service) [[ -e $CUTOVER_STATE/session-observer ]] ;;
    *) exit 1 ;;
  esac
  exit
fi
if [[ $name == systemctl && ${1:-} == --user &&
      ${2:-} == reset-failed &&
      ${3:-} == ryoku-qylock-*-guard.service ]]; then
  exit 0
fi
if [[ $name == systemctl && ${1:-} == --user && ${2:-} == stop ]]; then
  case "${3:-}" in
    ryoku-qylock-generation-guard.service)
      rm -f "$CUTOVER_STATE/generation-guard" \
        "$XDG_RUNTIME_DIR/ryoku-qylock-generation-guard.ready"
      exit 0
      ;;
    ryoku-qylock-launch-guard.service)
      rm -f "$CUTOVER_STATE/launch-guard" \
        "$XDG_RUNTIME_DIR/ryoku-qylock-launch-guard.ready"
      exit 0
      ;;
  esac
fi
if [[ $name == systemctl && ${1:-} == --user &&
      ${2:-} == show-environment ]]; then
  [[ ${MANAGER_ENVIRONMENT:-0} == 1 ]] || exit 1
  printf '%s\n' \
    'XDG_CURRENT_DESKTOP=testwm' \
    'WAYLAND_DISPLAY=wayland-manager' \
    'TESTWM_SOCKET=stale-session'
  exit 0
fi
if [[ $name == systemctl && ${1:-} == show && ${2:-} == test.scope ]]; then
  printf '/test.scope\n'
  exit 0
fi
if [[ $name == systemctl && ${1:-} == --user && ${2:-} == cat &&
      ${NO_POWER_UNITS:-0} == 1 ]]; then
  printf '%s %s\n' "$name" "$*" >>"$CUTOVER_LOG"
  exit 1
fi
if [[ $name == systemd-inhibit && ${1:-} == --list ]]; then
  if [[ -e $CUTOVER_STATE/user-guard ]]; then
    printf '[{"what":"sleep","who":"ryoku-session-cutover","why":"test","mode":"block","uid":%s,"pid":1}]\n' "$(id -u)"
  else
    printf '[]\n'
  fi
  exit 0
fi
if [[ $name == elogind-inhibit && ${1:-} == --list ]]; then
  if [[ -e $CUTOVER_STATE/runit-inhibitor ]]; then
    printf 'sleep ryoku-session-cutover block\n'
  fi
  exit 0
fi
if [[ $name == systemd-run ]]; then
  if [[ $* == *ryoku-session-lock-* ]]; then
    sid=""
    for arg in "$@"; do
      [[ $arg == XDG_SESSION_ID=* ]] && sid=${arg#*=}
    done
    [[ $sid =~ ^[A-Za-z0-9_.-]+$ ]] || exit 87
    printf 'systemd-run session-lock %s\n' "$sid" >>"$CUTOVER_LOG"
    if [[ ${DISAPPEAR_SESSION:-} == "$sid" ]]; then
      : >"$CUTOVER_STATE/gone-$sid"
    elif [[ ${NO_LOCK_PROOF:-0} != 1 ]]; then
      : >"$CUTOVER_STATE/proof-$sid"
    fi
    [[ $* != *'/ryoku/qylock-next/lockscreen/lock.sh'* ]] ||
      : >"$CUTOVER_STATE/staged-lock-used"
  elif [[ $* == *watch-session* ]]; then
    [[ $* == *'--property=StartLimitIntervalSec=0'* ]] || exit 89
    if [[ ${REQUIRE_USER_GUARD:-0} == 1 && ! -e $CUTOVER_STATE/user-guard ]]; then
      exit 88
    fi
    if [[ ${*: -1} == unbound ]]; then
      sid=${*: -2:1}
      printf 'systemd-run session-observer %s\n' "$sid" >>"$CUTOVER_LOG"
      : >"$CUTOVER_STATE/session-observer"
      printf '%s\n' "${*: -4:1}" >"$CUTOVER_STATE/session-observer-helper"
      [[ ${NO_WATCH_READY:-0} == 1 ]] ||
        printf '%s\n' "$sid" >"$XDG_RUNTIME_DIR/ryoku-session-observer.$sid.ready"
    else
      sid=${*: -1}
      printf 'systemd-run session-guard\n' >>"$CUTOVER_LOG"
      if [[ ${NO_WATCH_READY:-0} != 1 ]]; then
        printf '%s\n' "$sid" >"$XDG_RUNTIME_DIR/ryoku-session-guard.$sid.ready"
      fi
    fi
  elif [[ $* == *generation-guard-hold* ]]; then
    : >"$CUTOVER_STATE/generation-guard"
    : >"${*: -1}"
  elif [[ $* == *launch-guard-hold* ]]; then
    : >"$CUTOVER_STATE/launch-guard"
    : >"${*: -1}"
  elif [[ $* == *ryoku-qylock-cutover-wait* ]]; then
    printf 'systemd-run qylock-wait\n' >>"$CUTOVER_LOG"
    if [[ -n ${QYLOCK_WAITER_PATH_LOG:-} ]]; then
      printf '%s\n' "${*: -1}" >"$QYLOCK_WAITER_PATH_LOG"
    fi
    if [[ -n ${QYLOCK_WAITER_COMMAND_LOG:-} ]]; then
      printf '%s\n' "$*" >"$QYLOCK_WAITER_COMMAND_LOG"
    fi
    if [[ ${QYLOCK_WAITER_EXECUTE:-0} == 1 ]]; then
      rm -f "${*: -1}"
      while (($#)) && [[ $1 != /bin/sh ]]; do shift; done
      [[ ${1:-} == /bin/sh ]] || exit 91
      "$@"
    fi
  elif [[ $* == *ryoku-idle*" start" ]]; then
    printf 'systemd-run idle-daemon\n' >>"$CUTOVER_LOG"
    : >"$CUTOVER_STATE/idle-unit"
  elif [[ $* == *ryoku-session-cutover* ]]; then
    : >"$CUTOVER_STATE/user-guard"
  elif [[ $* == *ryoku-shell-cutover.service* ]]; then
    printf 'systemd-run shell-fallback\n' >>"$CUTOVER_LOG"
  else
    printf 'systemd-run clamshell-daemon\n' >>"$CUTOVER_LOG"
    : >"$CUTOVER_STATE/clamshell-unit"
  fi
  exit 0
fi
if [[ ${REQUIRE_USER_GUARD:-0} == 1 &&
      ! -e $CUTOVER_STATE/user-guard &&
      ! -e $CUTOVER_STATE/runit-inhibitor &&
      "$name ${1:-}" != "loginctl show-session" ]]; then
  exit 88
fi
printf '%s %s\n' "$name" "$*" >>"$CUTOVER_LOG"
if [[ $name == systemctl && ${1:-} == --user &&
      -n ${SYSTEMD_ENV_DIR:-} ]]; then
  verb=${2:-}
  shift 2
  mkdir -p "$SYSTEMD_ENV_DIR"
  case "$verb" in
    unset-environment)
      for key in "$@"; do
        rm -f "$SYSTEMD_ENV_DIR/$key"
      done
      exit 0
      ;;
    set-environment)
      for entry in "$@"; do
        printf '%s' "${entry#*=}" >"$SYSTEMD_ENV_DIR/${entry%%=*}"
      done
      exit 0
      ;;
  esac
fi
case "$name:${1:-}" in
  ryoku:wm)
    if [[ $* == "wm act config.reload" && ${WM_RELOAD_UNSUPPORTED:-0} == 1 ]]; then
      echo "ryoku: window manager does not support this action: config.reload" >&2
      exit 4
    fi
    if [[ $* == "wm act config.reload" && ${WM_RELOAD_BROKEN:-0} == 1 ]]; then
      echo "reload rejected" >&2
      exit 7
    fi
    ;;
  ryoku-shell:quit)
    : >"$CUTOVER_STATE/stopped"
    ;;
  ryoku-shell:ping)
    [[ ! -e $CUTOVER_STATE/stopped ]]
    ;;
  ryoku-shell:sleep-ready)
    [[ -e $CUTOVER_STATE/started ]]
    ;;
  ryoku-idle:status)
    printf 'idle=active\nrunning=yes\n'
    ;;
  ryoku-clamshell:status)
    if [[ ${SESSION_INACTIVE:-0} == 1 ]]; then
      printf 'owner-monitor=ready\nsession=inactive\ninhibitor=none\n'
    elif [[ ${LEGACY_CLAMSHELL:-0} == 1 ]]; then
      printf 'clamshell=inactive\ninhibitor=none\n'
    else
      printf 'owner-monitor=ready\nsession=active\ninhibitor=held\n'
    fi
    ;;
  loginctl:list-sessions)
    if [[ ${EXTRA_SESSION:-0} == 1 ]]; then
      if [[ ${ONLY_SESSION_NINE:-0} == 1 ]]; then
        printf '9 %s user seat0\n' "$(id -u)"
      else
        printf '9 %s user seat0\n8 %s user seat0\n' "$(id -u)" "$(id -u)"
      fi
    fi
    ;;
  loginctl:show-session)
    if [[ -e $CUTOVER_STATE/gone-${2:-} ||
          ${DEAD_SESSION:-} == "${2:-}" ]]; then
      exit 1
    fi
    if [[ ${EXTRA_SESSION:-0} == 1 ]]; then
      case "${4:-}" in
        Active)
          if [[ ${NO_ACTIVE_SESSIONS:-0} == 1 ]]; then
            printf 'no\n'
          elif [[ ${2:-} == 9 ]]; then
            printf 'yes\n'
          else
            printf 'no\n'
          fi
          ;;
        Scope) printf 'test.scope\n' ;;
        Type) printf 'wayland\n' ;;
        Class) printf 'user\n' ;;
        Desktop) printf 'testwm\n' ;;
        User) id -u ;;
        State) printf 'online\n' ;;
        *) exit 1 ;;
      esac
    else
      case "${4:-}" in
        Active) printf '%s\n' "${SESSION_ACTIVE:-yes}" ;;
        Scope) printf 'test.scope\n' ;;
        Type) printf 'wayland\n' ;;
        Desktop) printf 'testwm\n' ;;
        State) printf '%s\n' "${SESSION_STATE:-active}" ;;
        *) printf '%s\n' "${SESSION_STATE:-active}" ;;
      esac
    fi
    ;;
  systemctl:--user)
    if [[ ${2:-} == restart ]]; then
      if [[ ${3:-} == ryoku-shell.service &&
            ${SHELL_RESTART_FAIL:-0} == 1 ]]; then
        exit 1
      fi
      case "${3:-}" in
        ryoku-shell.service) : >"$CUTOVER_STATE/started" ;;
        ryoku-idle.service) : >"$CUTOVER_STATE/idle-unit" ;;
        ryoku-clamshell.service) : >"$CUTOVER_STATE/clamshell-unit" ;;
      esac
    fi
    if [[ ${2:-} == stop && ${3:-} == ryoku-power-cutover-guard.service ]]; then
      rm -f "$CUTOVER_STATE/user-guard"
    fi
    ;;
esac
EOF
cat >"$tmp/bin/pgrep" <<'EOF'
#!/usr/bin/env bash
[[ ${QYLOCK_ACTIVE:-0} == 1 ]] && exit 0
exit 1
EOF
cat >"$tmp/qylock-install" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${1:-} == --print-generation ]]; then
  printf '%064d\n' 0
  exit 0
fi
printf 'qylock-install %s %s\n' "${RYOKU_QYLOCK_USER_ONLY:-}" "${RYOKU_QYLOCK_MODE:-}" >>"$CUTOVER_LOG"
EOF
cat >"$tmp/qylock-lock" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat >"$tmp/qylock-proof" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${PROOF_AFTER_RETRY:-0} == 1 && ${1:-} == status ]]; then
  if [[ -e $CUTOVER_STATE/retry-probed ]]; then
    : >"$CUTOVER_STATE/proof-${2:-}"
  else
    : >"$CUTOVER_STATE/retry-probed"
  fi
fi
[[ ${1:-} == status && -e $CUTOVER_STATE/proof-${2:-} ]]
EOF
cat >"$tmp/bin/ryoku-wm-testwm" <<'EOF'
#!/usr/bin/env bash
if [[ ${1:-} == environment ]]; then
  printf 'TESTWM_SOCKET=session-nine\0'
fi
EOF
chmod +x "$tmp/bin/fake" "$tmp/bin/pgrep" "$tmp/qylock-install" \
  "$tmp/qylock-lock" "$tmp/qylock-proof" "$tmp/bin/ryoku-wm-testwm"
for name in ryoku ryoku-shell ryoku-idle ryoku-clamshell systemctl systemd-run systemd-inhibit elogind-inhibit loginctl dbus-monitor sv; do
  ln -s fake "$tmp/bin/$name"
done
ln -s "$tmp/ryoku-host" "$tmp/bin/ryoku-host"
mkdir -p "$tmp/cgroup/test.scope"
env -i XDG_SESSION_ID=9 XDG_SESSION_TYPE=wayland WAYLAND_DISPLAY=wayland-test \
  /usr/bin/sleep 300 &
session_env_pid=$!
printf '%s\n' "$session_env_pid" >"$tmp/cgroup/test.scope/cgroup.procs"
export RYOKU_CGROUP_ROOT="$tmp/cgroup"

# A deferred qylock handoff must not execute through the transaction's /run
# copy: package cleanup unlinks that copy as soon as this scheduling call
# returns. Replacing any prior transient also adopts units left by old builds.
cp "$helper" "$tmp/staged-cutover-helper"
cp "$helper" "$tmp/installed-cutover-helper"
chmod +x "$tmp/staged-cutover-helper" "$tmp/installed-cutover-helper"
: >"$tmp/calls"
QYLOCK_WAITER_PATH_LOG="$tmp/qylock-waiter-path" \
  QYLOCK_WAITER_COMMAND_LOG="$tmp/qylock-waiter-command" \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/staged-cutover-helper" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$tmp/installed-cutover-helper" \
  PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; schedule_qylock_cutover' _ "$tmp/staged-cutover-helper"
[[ $(<"$tmp/qylock-waiter-path") == "$tmp/installed-cutover-helper" ]] ||
  fail "deferred qylock cutover depended on the staged transaction helper"
grep -qxF \
  'systemctl --user stop ryoku-qylock-cutover-wait.service' "$tmp/calls" ||
  fail "deferred qylock cutover did not replace the previous waiter"
grep -qF -- '--property=StartLimitIntervalSec=600' \
  "$tmp/qylock-waiter-command" ||
  fail "deferred qylock cutover did not bound its retry interval"
grep -qF -- '--property=StartLimitBurst=3' "$tmp/qylock-waiter-command" ||
  fail "deferred qylock cutover did not bound its restart burst"
grep -qF -- '/bin/sh -c test -x "$1" || exit 0;' \
  "$tmp/qylock-waiter-command" ||
  fail "deferred qylock cutover did not guard a removed executable"
cp "$helper" "$tmp/disposable-cutover-helper"
chmod +x "$tmp/disposable-cutover-helper"
QYLOCK_WAITER_EXECUTE=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$tmp/disposable-cutover-helper" \
  PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; schedule_qylock_cutover' _ "$tmp/staged-cutover-helper"
[[ ! -e $tmp/disposable-cutover-helper ]] ||
  fail "missing-executable waiter fixture did not remove its executable"

# Fedora's SELinux keeps a program that lives in /run in systemd's own domain,
# where it may not write a person's lock file: the staged copy must be labelled
# as a program before it runs, or the sessions are never handed over.
mkdir -p "$tmp/selinux-bin"
printf '#!/bin/sh\necho "chcon $*" >>"$CUTOVER_LOG"\n' >"$tmp/selinux-bin/chcon"
printf '#!/bin/sh\nexit 1\n' >"$tmp/selinux-bin/systemd-detect-virt"
printf '#!/bin/sh\necho staged-ran >>"$CUTOVER_LOG"\n' >"$tmp/labelled-helper"
chmod +x "$tmp"/selinux-bin/* "$tmp/labelled-helper"
: >"$tmp/selinux.log"
CUTOVER_LOG="$tmp/selinux.log" RYOKU_CUTOVER_RUNTIME_HELPER="$tmp/labelled-helper" \
  PATH="$tmp/selinux-bin:$tmp/bin:$PATH" "$helper" package ||
  fail "the staged package cutover did not run"
[[ $(<"$tmp/selinux.log") == "chcon -t bin_t $tmp/labelled-helper"$'\n'staged-ran ]] ||
  fail "the staged helper ran without its program label: $(<"$tmp/selinux.log")"


: >"$tmp/calls"
WM_RELOAD_UNSUPPORTED=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; reload_wm_config' _ "$helper" \
  2>"$tmp/reload.err"
grep -qxF 'ryoku wm act config.reload' "$tmp/calls" \
  || fail "unsupported file-watching compositor did not traverse the reload boundary"
[[ ! -s $tmp/reload.err ]] \
  || fail "an unsupported reload logged: $(cat "$tmp/reload.err")"
WM_RELOAD_BROKEN=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; reload_wm_config' _ "$helper" \
  2>"$tmp/reload.err" && fail "a failed reload reported success"
grep -qxF 'reload rejected' "$tmp/reload.err" \
  || fail "a failed reload hid the compositor's error"
: >"$tmp/calls"

# Guard teardown cannot cross a publisher that owns the qylock mutation lock.
# This keeps both full and launch-only admission barriers alive through moves.
guard_runtime="$tmp/guard-runtime"
mkdir -p "$guard_runtime"
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$guard_runtime" PATH="$tmp/bin:$PATH" \
  "$helper" launch-guard-start
exec 6>"$guard_runtime/ryoku-qylock-mutation.lock"
flock 6
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$guard_runtime" PATH="$tmp/bin:$PATH" \
  "$helper" launch-guard-stop &
guard_stop_pid=$!
sleep 0.1
kill -0 "$guard_stop_pid" 2>/dev/null ||
  fail "launch guard teardown crossed qylock mutation ownership"
[[ -e $tmp/state/launch-guard ]] ||
  fail "launch guard dropped while qylock mutation was active"
flock -u 6
exec 6>&-
wait "$guard_stop_pid"
[[ ! -e $tmp/state/launch-guard ]] ||
  fail "launch guard remained after serialized teardown"

: >"$tmp/state/user-guard"
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" XDG_RUNTIME_DIR="$tmp/runtime-user" \
  XDG_SESSION_ID=9 XDG_STATE_HOME="$tmp/state-home" RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
  RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" \
  PATH="$tmp/bin:$PATH" "$helper" user

cat >"$tmp/want" <<'EOF'
loginctl show-session 9 -p Active --value
ryoku-clamshell stop
ryoku-idle stop
systemctl --user stop ryoku-shell.service
ryoku-shell quit
qylock-install 1 stage
ryoku materialize
systemctl --user daemon-reload
loginctl show-session 9 -p State --value
loginctl show-session 9 -p Active --value
loginctl list-sessions --no-legend --no-pager
loginctl show-session 9 -p Scope --value
loginctl show-session 9 -p Type --value
loginctl show-session 9 -p Desktop --value
loginctl show-session 9 -p Scope --value
loginctl show-session 9 -p Type --value
ryoku wm handles
systemctl --user unset-environment XDG_SESSION_ID XDG_SESSION_TYPE XDG_CURRENT_DESKTOP XDG_SESSION_DESKTOP XDG_SEAT XDG_VTNR WAYLAND_DISPLAY RYOKU_WM
systemctl --user set-environment XDG_SESSION_ID=9 XDG_SESSION_TYPE=wayland WAYLAND_DISPLAY=wayland-test RYOKU_WM=testwm TESTWM_SOCKET=session-nine
systemctl --user stop ryoku-session.target
systemctl --user stop ryoku-session-guard@*.service
systemctl --user reset-failed ryoku-session-guard@9.service
systemd-run session-guard
systemctl --user reset-failed ryoku-shell.service ryogami.service ryoku-idle.service ryoku-clamshell.service
systemctl --user start ryoku-session.target
systemctl --user cat ryoku-idle.service
systemctl --user stop ryoku-idle-cutover.service
systemctl --user reset-failed ryoku-idle.service
systemctl --user restart ryoku-idle.service
ryoku-idle status
ryoku wm act config.reload
systemctl --user reset-failed ryoku-shell.service
systemctl --user restart ryoku-shell.service
ryoku-shell sleep-ready
ryoku-clamshell is-laptop
systemctl --user cat ryoku-clamshell.service
systemctl --user stop ryoku-clamshell-cutover.service
systemctl --user reset-failed ryoku-clamshell.service
systemctl --user restart ryoku-clamshell.service
ryoku-clamshell status
systemctl --user reset-failed ryogami.service
systemctl --user restart ryogami.service
loginctl show-session 9 -p State --value
systemctl --user stop ryoku-power-cutover-guard.service
EOF

if ! diff -u "$tmp/want" "$tmp/calls"; then
  fail "session owners were not replaced in the guarded order"
fi
printf 'XDG_SESSION_ID=8\0XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-eight\0' \
  >"$tmp/runtime-user/ryoku-session.8.environment"
: >"$tmp/calls"
rm -f "$tmp/state/proof-8" "$tmp/state/session-observer"
EXTRA_SESSION=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
  RYOKU_QYLOCK_LOCK_SCRIPT="$tmp/qylock-lock" \
  RYOKU_QYLOCK_LAUNCHER="$tmp/qylock-lock" \
  RYOKU_QYLOCK_PROOF_HELPER="$tmp/qylock-proof" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; secure_unbound_sessions 9' _ "$helper"
grep -qxF 'systemd-run session-lock 8' "$tmp/calls" \
  || fail "pre-existing inactive session was not locked before guard release"
grep -qxF 'systemd-run session-observer 8' "$tmp/calls" \
  || fail "secured inactive session was not watched for foreground activation"
guard_release_line=$(grep -n \
  '^systemctl --user stop ryoku-qylock-unlock-guard-8.service$' "$tmp/calls" |
  cut -d: -f1)
observer_line=$(grep -n '^systemd-run session-observer 8$' "$tmp/calls" |
  cut -d: -f1)
[[ -n $guard_release_line && -n $observer_line &&
   $guard_release_line -lt $observer_line ]] ||
  fail "proof-backed inactive session kept its fallback sleep guard"
[[ $(readlink -f "$(<"$tmp/state/session-observer-helper")") == "$(readlink -f "$helper")" ]] \
  || fail "checkout observer handed future session rebinds to the packaged helper"

# A session can vanish after its retained launcher starts but before proof or
# the unbound observer exists. That is a completed cleanup, not a failed cutover.
printf 'XDG_SESSION_ID=8\0XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-eight\0' \
  >"$tmp/runtime-user/ryoku-session.8.environment"
: >"$tmp/calls"
rm -f "$tmp/state/proof-8" "$tmp/state/gone-8"
DISAPPEAR_SESSION=8 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" \
  RYOKU_QYLOCK_LOCK_SCRIPT="$tmp/qylock-lock" \
  RYOKU_QYLOCK_LAUNCHER="$tmp/qylock-lock" \
  RYOKU_QYLOCK_PROOF_HELPER="$tmp/qylock-proof" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; secure_session_direct 8' _ "$helper"
grep -qxF \
  'systemctl --user stop ryoku-session-lock-8-*.service ryoku-qylock-unlock-guard-8.service' \
  "$tmp/calls" ||
  fail "vanished pre-observer session did not stop its queued lock clients"
[[ ! -e $tmp/runtime-user/ryoku-session.8.environment ]] \
  || fail "vanished pre-observer session kept stale compositor environment"

# A removed session must finish its rebind unit successfully, without ever
# acquiring an inhibitor or scheduling another lock.
: >"$tmp/calls"
DEAD_SESSION=8 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; start_login_session 8 && schedule_session_rebind 8 "$1"' _ "$helper" ||
  fail "removed session did not finish its startup and rebind cleanly"
if grep -Evq '^loginctl show-session 8( |$)' "$tmp/calls"; then
  fail "removed session scheduled a new rebind or guard"
fi

# The second direct attempt waits for the existing wrapper's proof rather than
# creating a second transient client for the same live session.
rm -f "$tmp/state/gone-8"
printf 'XDG_SESSION_ID=8\0XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-eight\0' \
  >"$tmp/runtime-user/ryoku-session.8.environment"
mkdir -p "$tmp/lock-proc/8888"
printf 'Uid:\t%s\t%s\t%s\t%s\n' "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" \
  >"$tmp/lock-proc/8888/status"
printf 'bash\0/home/user/.local/share/quickshell-lockscreen/lock.sh\0' \
  >"$tmp/lock-proc/8888/cmdline"
printf 'XDG_SESSION_ID=8\0' >"$tmp/lock-proc/8888/environ"
: >"$tmp/calls"
rm -f "$tmp/state/proof-8" "$tmp/state/retry-probed"
PROOF_AFTER_RETRY=1 EXTRA_SESSION=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_PROC_ROOT="$tmp/lock-proc" XDG_RUNTIME_DIR="$tmp/runtime-user" \
  RYOKU_QYLOCK_LOCK_SCRIPT="$tmp/qylock-lock" \
  RYOKU_QYLOCK_LAUNCHER="$tmp/qylock-lock" \
  RYOKU_QYLOCK_PROOF_HELPER="$tmp/qylock-proof" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; secure_session_direct 8' _ "$helper"
if grep -qF 'systemd-run session-lock 8' "$tmp/calls"; then
  fail "retry spawned another lock client while the first wrapper was alive"
fi
rm -f "$tmp/state/proof-8" "$tmp/state/retry-probed"
: >"$tmp/calls"
NO_LOCK_PROOF=1 RYOKU_LOCK_PROOF_TRIES=2 EXTRA_SESSION=1 CUTOVER_LOG="$tmp/calls" \
  CUTOVER_STATE="$tmp/state" RYOKU_PROC_ROOT="$tmp/empty-lock-proc" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" \
  RYOKU_QYLOCK_LOCK_SCRIPT="$tmp/qylock-lock" \
  RYOKU_QYLOCK_LAUNCHER="$tmp/qylock-lock" \
  RYOKU_QYLOCK_PROOF_HELPER="$tmp/qylock-proof" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; ! secure_session_direct 8' _ "$helper"
grep -q 'systemctl --user stop ryoku-session-lock-8-' "$tmp/calls" ||
  fail "failed lock proof left its transient lock client running"
printf 'XDG_SESSION_ID=8\0XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-eight\0' \
  >"$tmp/runtime-user/ryoku-session.8.environment"

: >"$tmp/calls"
rm -f "$tmp/state/proof-8" "$tmp/state/proof-9" "$tmp/state/session-observer"
rm -f "$tmp/runtime-user"/ryoku-session-observer.*.ready
NO_ACTIVE_SESSIONS=1 EXTRA_SESSION=1 CUTOVER_LOG="$tmp/calls" \
  CUTOVER_STATE="$tmp/state" XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$helper" RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" \
  RYOKU_QYLOCK_LOCK_SCRIPT="$tmp/qylock-lock" \
  RYOKU_QYLOCK_LAUNCHER="$tmp/qylock-lock" \
  RYOKU_QYLOCK_PROOF_HELPER="$tmp/qylock-proof" PATH="$tmp/bin:$PATH" \
  "$helper" user
for sid in 8 9; do
  grep -qxF "systemd-run session-lock $sid" "$tmp/calls" \
    || fail "inactive package cutover did not secure login1 session $sid"
  grep -qxF "systemd-run session-observer $sid" "$tmp/calls" \
    || fail "inactive package cutover did not observe login1 session $sid"
done
first_lock=$(grep -n '^systemd-run session-lock ' "$tmp/calls" | cut -d: -f1 | sort -n | sed -n '1p')
stage_line=$(grep -n '^qylock-install 1 stage$' "$tmp/calls" | cut -d: -f1)
[[ -n $stage_line && -n $first_lock && $stage_line -lt $first_lock ]] \
  || fail "inactive package cutover did not stage qylock before securing old sessions"
shell_stop=$(grep -n '^ryoku-shell quit$' "$tmp/calls" | cut -d: -f1)
[[ -n $shell_stop && -n $stage_line && $shell_stop -lt $stage_line ]] \
  || fail "inactive package cutover published qylock before quiescing the old daemon"
[[ ! -e $tmp/state/user-guard ]] \
  || fail "secure inactive-session cutover left its temporary sleep guard active"

: >"$tmp/calls"
rm -f "$tmp/runtime-user/ryoku-session.id" "$tmp/runtime-user"/ryoku-session-guard.*.ready
if NO_WATCH_READY=1 RYOKU_SESSION_READY_TRIES=2 \
    CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 \
    RYOKU_CUTOVER_INSTALLED_HELPER="$helper" PATH="$tmp/bin:$PATH" \
    bash -c 'source "$1"; start_session_lifecycle 9' _ "$helper" >/dev/null 2>&1; then
  fail "session target started without a watcher subscription acknowledgement"
fi
if grep -qxF 'systemctl --user start ryoku-session.target' "$tmp/calls"; then
  fail "session target started before the watcher acknowledged readiness"
fi
[[ ! -e $tmp/runtime-user/ryoku-session.id ]] \
  || fail "failed watcher readiness left a live session marker"

: >"$tmp/calls"
printf '8\n' >"$tmp/runtime-user/ryoku-session.id"
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 \
  RYOKU_CUTOVER_INSTALLED_HELPER="$helper" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; start_session_lifecycle 9' _ "$helper"
reset_line=$(grep -nF \
  'systemctl --user reset-failed ryoku-shell.service ryogami.service ryoku-idle.service ryoku-clamshell.service' \
  "$tmp/calls" | cut -d: -f1)
target_line=$(grep -nF 'systemctl --user start ryoku-session.target' \
  "$tmp/calls" | cut -d: -f1)
[[ -n $reset_line && -n $target_line && $reset_line -lt $target_line ]] ||
  fail "session binding did not clear service start limits before target start"
mapfile -t handoff_calls <"$tmp/calls"
[[ ${handoff_calls[0]:-} == 'loginctl show-session 9 -p State --value' &&
   ${handoff_calls[1]:-} == 'loginctl show-session 9 -p Active --value' &&
   ${handoff_calls[3]:-} == 'loginctl show-session 8 -p State --value' &&
   ${handoff_calls[4]:-} == 'ryoku-shell lock session 8' ]] \
  || fail "replacement session stopped the outgoing shell before secure lock proof"


: >"$tmp/calls"
rm -f "$tmp/state/user-guard" "$tmp/state/stopped"
REQUIRE_USER_GUARD=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 \
  XDG_STATE_HOME="$tmp/state-home" \
  RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
  RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; start_login_session_logged 9' _ "$helper"
[[ ! -e $tmp/state/user-guard ]] \
  || fail "successful login startup left its temporary sleep guard active"
grep -qxF 'ryoku wm act config.reload' "$tmp/calls" \
  || fail "login startup enabled lid ownership without a successful config reload"
grep -qxF \
  'systemctl --user stop ryoku-qylock-cutover-wait.service' "$tmp/calls" \
  || fail "login startup did not retire the obsolete qylock waiter"
: >"$tmp/calls"
: >"$tmp/state/user-guard"
if SESSION_STATE=closing CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 XDG_STATE_HOME="$tmp/state-home" \
    RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
    RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" PATH="$tmp/bin:$PATH" \
    "$helper" user >/dev/null 2>&1; then
  fail "a closing login1 session released its cutover as ready"
fi
if grep -qxF 'systemctl --user stop ryoku-power-cutover-guard.service' "$tmp/calls"; then
  fail "closing-session cutover released its durable sleep guard"
fi
rm -f "$tmp/state/user-guard"

# A cutover that fails mid-flight while its session stays open must not
# strand the durable sleep guard: a leaked block denies every later suspend
# with logind's "Operation denied due to active block inhibitor" (#282, #285).
: >"$tmp/calls"
if SHELL_RESTART_FAIL=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" XDG_SESSION_ID=9 XDG_STATE_HOME="$tmp/state-home" \
    RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
    RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" PATH="$tmp/bin:$PATH" \
    "$helper" user >/dev/null 2>&1; then
  fail "a cutover whose shell restart failed reported success"
fi
grep -qxF 'systemctl --user stop ryoku-power-cutover-guard.service' "$tmp/calls" \
  || fail "a failed cutover leaked its durable sleep guard"
[[ ! -e $tmp/state/generation-guard ]] \
  || fail "a failed cutover left its qylock generation guard holding the launch lock"

# uwsm keeps transient session variables out of the user manager, so its
# compositor carries no XDG_SESSION_ID at all. When this user holds exactly
# one open graphical session, the user scan must attribute such a Wayland
# process to it; with a second session open the attribution is ambiguous and
# must be refused (#282).
mkdir -p "$tmp/proc/90001" "$tmp/empty-cgroup/test.scope"
printf 'Name:\thyprland\nUid:\t%s\t%s\t%s\t%s\n' \
  "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" >"$tmp/proc/90001/status"
printf 'WAYLAND_DISPLAY=wayland-uwsm\0XDG_CURRENT_DESKTOP=testwm\0' \
  >"$tmp/proc/90001/environ"
: >"$tmp/empty-cgroup/test.scope/cgroup.procs"
rm -f "$tmp/runtime-user/ryoku-session.9.environment"
if ! ONLY_SESSION_NINE=1 EXTRA_SESSION=1 PATH="$tmp/bin:$PATH" \
    CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
    RYOKU_CGROUP_ROOT="$tmp/empty-cgroup" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    bash -c 'source "$1"; discover_session_environment 9' _ "$helper"; then
  fail "the user scan refused a Wayland process with no XDG_SESSION_ID"
fi
envmap=$(tr '\0' '\n' <"$tmp/runtime-user/ryoku-session.9.environment")
grep -qx 'XDG_SESSION_ID=9' <<<"$envmap" \
  || fail "the attributed session environment named the wrong session"
grep -qx 'WAYLAND_DISPLAY=wayland-uwsm' <<<"$envmap" \
  || fail "the attributed session environment lost the compositor display"
grep -qx 'RYOKU_WM=testwm' <<<"$envmap" \
  || fail "the attributed session environment lost the window-manager tag"
grep -qx 'TESTWM_SOCKET=session-nine' <<<"$envmap" \
  || fail "the attributed session environment lost the provider IPC socket"
rm -f "$tmp/runtime-user/ryoku-session.9.environment"
if EXTRA_SESSION=1 PATH="$tmp/bin:$PATH" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
    RYOKU_CGROUP_ROOT="$tmp/empty-cgroup" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    bash -c 'source "$1"; discover_session_environment 9' _ "$helper"; then
  fail "the user scan attributed an ownerless process across two open sessions"
fi
[[ ! -e $tmp/runtime-user/ryoku-session.9.environment ]] \
  || fail "an ambiguous attribution still wrote the session environment"

# niri-session can leave WAYLAND_DISPLAY only in the user manager: niri itself
# started before the variable existed and the login1 scope contains no clients.
# A single graphical session makes the manager display attributable, but its
# opaque compositor handle may be stale and must never be republished.
printf 'XDG_CURRENT_DESKTOP=testwm\0TESTWM_SOCKET=stale-session\0' \
  >"$tmp/proc/90001/environ"
rm -f "$tmp/runtime-user/ryoku-session.9.environment"
if ! ONLY_SESSION_NINE=1 EXTRA_SESSION=1 MANAGER_ENVIRONMENT=1 \
    PATH="$tmp/bin:$PATH" CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
    RYOKU_CGROUP_ROOT="$tmp/empty-cgroup" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    bash -c 'source "$1"; discover_session_environment 9' _ "$helper"; then
  fail "the user-manager display did not recover a niri-session login"
fi
envmap=$(tr '\0' '\n' <"$tmp/runtime-user/ryoku-session.9.environment")
grep -qx 'XDG_SESSION_ID=9' <<<"$envmap" \
  || fail "the manager fallback named the wrong login1 session"
grep -qx 'WAYLAND_DISPLAY=wayland-manager' <<<"$envmap" \
  || fail "the manager fallback lost the compositor display"
grep -qx 'RYOKU_WM=testwm' <<<"$envmap" \
  || fail "the manager fallback lost the window-manager tag"
if grep -q '^TESTWM_SOCKET=' <<<"$envmap"; then
  fail "the manager fallback republished a stale compositor handle"
fi
rm -f "$tmp/runtime-user/ryoku-session.9.environment"
if EXTRA_SESSION=1 MANAGER_ENVIRONMENT=1 PATH="$tmp/bin:$PATH" \
    XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
    RYOKU_CGROUP_ROOT="$tmp/empty-cgroup" RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    bash -c 'source "$1"; discover_session_environment 9' _ "$helper"; then
  fail "the manager fallback crossed two open graphical sessions"
fi
[[ ! -e $tmp/runtime-user/ryoku-session.9.environment ]] \
  || fail "an ambiguous manager fallback wrote the session environment"

# Xwayland is lazy: it appears with the first X client, so a compositor child
# snapshotted before that moment carries WAYLAND_DISPLAY but no DISPLAY while
# the session's X server is already alive. The snapshot must borrow the
# DISPLAY from that X server, or the manager bind that replays the file
# strips the DISPLAY the compositor bootstrap pushed and every X11-only app
# the launcher starts (Steam: "XOpenDisplay failed") dies.
mkdir -p "$tmp/proc/90009" "$tmp/proc/90010"
printf 'Name:\tkitty\nUid:\t%s\t%s\t%s\t%s\n' \
  "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" >"$tmp/proc/90009/status"
printf 'XDG_SESSION_ID=9\0WAYLAND_DISPLAY=wayland-early\0' \
  >"$tmp/proc/90009/environ"
printf 'kitty\0--class=early\0\0' >"$tmp/proc/90009/cmdline"
printf 'Name:\tXwayland\nUid:\t%s\t%s\t%s\t%s\n' \
  "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" >"$tmp/proc/90010/status"
printf 'XDG_SESSION_ID=9\0WAYLAND_DISPLAY=wayland-test\0DISPLAY=:0\0' \
  >"$tmp/proc/90010/environ"
printf 'Xwayland\0:0\0-rootless\0\0' >"$tmp/proc/90010/cmdline"
printf '%s\n90009\n90010\n' "$session_env_pid" \
  >"$tmp/cgroup/test.scope/cgroup.procs"
rm -f "$tmp/runtime-user/ryoku-session.9.environment"
XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
  PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; bind_session_environment 9' _ "$helper"
envmap="$(tr '\0' '\n' <"$tmp/runtime-user/ryoku-session.9.environment")"
grep -qx 'WAYLAND_DISPLAY=wayland-early' <<<"$envmap" \
  || fail "the session environment did not snapshot the scope's first client"
grep -qx 'DISPLAY=:0' <<<"$envmap" \
  || fail "the session environment lost the X server's DISPLAY"
rm -rf "$tmp/proc/90009" "$tmp/proc/90010"
printf '%s\n' "$session_env_pid" >"$tmp/cgroup/test.scope/cgroup.procs"

test_late_session_display_bind() {
  local envmap publisher_pid
  mkdir -p "$tmp/proc/90019"
  printf 'Name:\tkitty\nUid:\t%s\t%s\t%s\t%s\n' \
    "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" >"$tmp/proc/90019/status"
  printf 'XDG_SESSION_ID=9\0WAYLAND_DISPLAY=wayland-late\0' \
    >"$tmp/proc/90019/environ"
  printf 'kitty\0--class=early\0\0' >"$tmp/proc/90019/cmdline"
  printf '%s\n90019\n' "$session_env_pid" \
    >"$tmp/cgroup/test.scope/cgroup.procs"
  (
    sleep 0.05
    mkdir -p "$tmp/proc/90020"
    printf 'Name:\txwayland-satellite\nUid:\t%s\t%s\t%s\t%s\n' \
      "$(id -u)" "$(id -u)" "$(id -u)" "$(id -u)" >"$tmp/proc/90020/status"
    printf 'XDG_CURRENT_DESKTOP=testwm\0WAYLAND_DISPLAY=wayland-late\0DISPLAY=:7\0' \
      >"$tmp/proc/90020/environ"
    printf 'xwayland-satellite\0:7\0\0' >"$tmp/proc/90020/cmdline"
  ) &
  publisher_pid=$!
  : >"$tmp/calls"
  rm -f "$tmp/runtime-user/ryoku-session.9.environment"
  ONLY_SESSION_NINE=1 EXTRA_SESSION=1 RYOKU_SESSION_DISPLAY_TRIES=10 \
    XDG_RUNTIME_DIR="$tmp/runtime-user" RYOKU_PROC_ROOT="$tmp/proc" \
    CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
    PATH="$tmp/bin:$PATH" \
    bash -c 'source "$1"; bind_session_environment 9' _ "$helper"
  wait "$publisher_pid"
  envmap="$(tr '\0' '\n' <"$tmp/runtime-user/ryoku-session.9.environment")"
  grep -qx 'DISPLAY=:7' <<<"$envmap" \
    || fail "the session bind did not wait for the late X server"
  grep -q '^systemctl --user set-environment .*DISPLAY=:7' "$tmp/calls" \
    || fail "the session bind did not publish the late X display"
  if grep -q '^systemctl --user restart ryoku-shell.service' "$tmp/calls"; then
    fail "the late X display restarted the shell"
  fi
  rm -rf "$tmp/proc/90019" "$tmp/proc/90020"
  printf '%s\n' "$session_env_pid" >"$tmp/cgroup/test.scope/cgroup.procs"
}

test_late_session_display_bind

test_missing_session_display_preserved() {
  local init=$1 env_dir="$tmp/$1-bind-env" display wayland vtnr
  rm -rf "$env_dir"
  mkdir -p "$env_dir" "$tmp/runit-state"
  printf ':55' >"$env_dir/DISPLAY"
  printf 'stale-wayland' >"$env_dir/WAYLAND_DISPLAY"
  printf '7' >"$env_dir/XDG_VTNR"
  printf 'XDG_SESSION_ID=9\0XDG_SESSION_TYPE=wayland\0' \
    >"$tmp/runtime-user/ryoku-session.9.environment"
  printf 'XDG_CURRENT_DESKTOP=testwm\0WAYLAND_DISPLAY=wayland-preserved\0' \
    >>"$tmp/runtime-user/ryoku-session.9.environment"
  printf 'RYOKU_WM=testwm\0' \
    >>"$tmp/runtime-user/ryoku-session.9.environment"
  : >"$tmp/calls"
  RYOKU_TEST_INIT="$init" RUNIT_LOG="$tmp/calls" \
    RUNIT_STATE="$tmp/runit-state" TURNSTILE_ENV_DIR="$env_dir" \
    SYSTEMD_ENV_DIR="$env_dir" CUTOVER_LOG="$tmp/calls" \
    CUTOVER_STATE="$tmp/state" XDG_RUNTIME_DIR="$tmp/runtime-user" \
    PATH="$tmp/bin:$PATH" \
    bash -c '
      source "$1"
      discover_session_environment() { return 0; }
      bind_session_environment 9
    ' _ "$helper"
  display="$(cat "$env_dir/DISPLAY" 2>/dev/null || true)"
  wayland="$(cat "$env_dir/WAYLAND_DISPLAY" 2>/dev/null || true)"
  vtnr="$(cat "$env_dir/XDG_VTNR" 2>/dev/null || true)"
  [[ $display == :55 ]] \
    || fail "$init session bind cleared DISPLAY without a replacement"
  [[ $wayland == wayland-preserved ]] \
    || fail "$init session bind did not replace the published Wayland display"
  [[ -z $vtnr ]] \
    || fail "$init session bind kept a stale session key the new session does not set"
}

for init in systemd runit; do
  test_missing_session_display_preserved "$init"
done

mkdir -p "$tmp/watch-bin" "$tmp/watch-runtime"
watch_runtime_root="$tmp/watch-user-runtime"
mkdir -p "$watch_runtime_root/$(id -u)"
python3 - "$watch_runtime_root/$(id -u)/bus" <<'PY'
import socket
import sys

sock = socket.socket(socket.AF_UNIX)
sock.bind(sys.argv[1])
sock.close()
PY
# dbus-monitor's real layout: a header line, then the body indented beneath it.
cat >"$tmp/watch-bin/dbus-monitor" <<'EOF'
#!/usr/bin/env bash
[[ -z ${DBUS_MATCH_LOG:-} ]] || printf '%s\n' "$@" >>"$DBUS_MATCH_LOG"
printf 'signal time=1.0 sender=org.freedesktop.DBus -> destination=:1.9 serial=2 path=/org/freedesktop/DBus; interface=org.freedesktop.DBus; member=NameAcquired\n'
printf '   string ":1.9"\n'
changed() {
  printf 'signal time=1.1 sender=:1.3 -> destination=(null destination) serial=40 path=/org/freedesktop/login1/session/_39; interface=org.freedesktop.DBus.Properties; member=PropertiesChanged\n'
  printf '   string "org.freedesktop.login1.Session"\n   array [\n      dict entry(\n'
  printf '         string "%s"\n         variant             boolean false\n' "$1"
  printf '      )\n   ]\n   array [\n   ]\n'
}
changed_value() {
  printf 'signal time=1.1 sender=:1.3 -> destination=(null destination) serial=40 path=/org/freedesktop/login1/session/_39; interface=org.freedesktop.DBus.Properties; member=PropertiesChanged\n'
  printf '   string "org.freedesktop.login1.Session"\n   array [\n      dict entry(\n         string "Desktop"\n         variant             string "Active"\n      )\n   ]\n   array [\n   ]\n'
}
if [[ ${REMOVAL_FIRST:-0} != 1 ]]; then
  changed IdleHint
  changed LockedHint
  changed_value
  changed Active
fi
printf 'signal time=1.2 sender=:1.3 -> destination=(null destination) serial=41 path=/org/freedesktop/login1; interface=org.freedesktop.login1.Manager; member=SessionRemoved\n'
printf '   string "9"\n   object path "/org/freedesktop/login1/session/_39"\n'
EOF
cat >"$tmp/watch-bin/loginctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${ACTIVE_REBIND_SID:-} && $1 == list-sessions ]]; then
  printf '%s %s user seat0\n' "$ACTIVE_REBIND_SID" "$(id -u)"
  exit 0
fi
if [[ ${ACTIVE_REBIND_SID:-} && $1 == show-session &&
      ${2:-} == "$ACTIVE_REBIND_SID" ]]; then
  case "${4:-}" in
    Type) printf 'wayland\n' ;;
    Class) printf 'user\n' ;;
    Desktop) printf 'testwm\n' ;;
    User) id -u ;;
    State) printf 'active\n' ;;
    Active) printf 'yes\n' ;;
    *) exit 1 ;;
  esac
  exit 0
fi
if [[ $* == *'-p Active --value'* ]]; then
  printf 'no\n'
fi
[[ $1 == show-session ]]
EOF
cat >"$tmp/watch-bin/ryoku-clamshell" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$SESSION_ACTIVITY_LOG"
EOF
cat >"$tmp/watch-bin/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$SESSION_WATCH_LOG"
[[ $* != *'is-active --quiet ryoku-session-rebind@'* ]]
EOF
cat >"$tmp/watch-bin/systemd-run" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'systemd-run %s\n' "$*" >>"$SESSION_WATCH_LOG"
EOF
chmod +x "$tmp/watch-bin"/*
mkdir -p "$tmp/watch-provider"
printf '#!/bin/sh\n' >"$tmp/watch-provider/ryoku-wm-testwm"
chmod +x "$tmp/watch-provider/ryoku-wm-testwm"

# A removed login1 session cannot leave a retained qylock wrapper holding its
# generation lease after the compositor and session scope are gone.
env XDG_SESSION_ID=dead-session \
  bash -c "exec -a 'quickshell -p /tmp/qylock-next/lockscreen/lock_shell.qml' sleep 300" &
lock_client_pid=$!
env XDG_SESSION_ID=dead-session \
  bash -c "exec -a 'ryoku-qylock-lock' sleep 300" &
stable_launcher_pid=$!
sleep 0.05
SESSION_WATCH_LOG="$tmp/dead-lock-calls" XDG_RUNTIME_DIR="$tmp/watch-runtime" \
  PATH="$tmp/watch-bin:$PATH" \
  bash -c 'source "$1"; cleanup_removed_session_locks dead-session' _ "$helper"
if kill -0 "$lock_client_pid" 2>/dev/null ||
   kill -0 "$stable_launcher_pid" 2>/dev/null; then
  fail "removed login1 session left a qylock client or queued launcher running"
fi
wait "$lock_client_pid" 2>/dev/null || true
wait "$stable_launcher_pid" 2>/dev/null || true
lock_client_pid=""
stable_launcher_pid=""
grep -qF -- \
  '--user stop ryoku-session-lock-dead\x2dsession-*.service ryoku-qylock-unlock-guard-dead-session.service' \
  "$tmp/dead-lock-calls" ||
  fail "removed session did not stop its lock and unlock-guard units"

# If the activity edge scheduled a rebind just before SessionRemoved, the new
# lifecycle still retires the vanished previous session before binding itself.
mkdir -p "$tmp/missing-session-bin"
cat >"$tmp/missing-session-bin/loginctl" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
chmod +x "$tmp/missing-session-bin/loginctl"
printf 'dead-session\n' >"$tmp/watch-runtime/ryoku-session.id"
SESSION_WATCH_LOG="$tmp/rebind-cleanup-calls" XDG_RUNTIME_DIR="$tmp/watch-runtime" \
  PATH="$tmp/missing-session-bin:$tmp/watch-bin:$PATH" \
  bash -c 'source "$1"; secure_previous_session 10' _ "$helper"
grep -qF -- \
  '--user stop ryoku-session-lock-dead\x2dsession-*.service ryoku-qylock-unlock-guard-dead-session.service' \
  "$tmp/rebind-cleanup-calls" ||
  fail "rebind did not retire a previous session removed after its activity edge"
rm -f "$tmp/watch-runtime/ryoku-session.id"

# A lifecycle caller holds the transaction lock while it waits for the watcher
# subscription. The watcher must acknowledge the D-Bus match before its initial
# activity synchronization waits on that same lock.
printf '9\n' >"$tmp/watch-runtime/ryoku-session.id"
exec 8>"$tmp/watch-runtime/ryoku-power-cutover.lock"
flock 8
SESSION_WATCH_LOG="$tmp/watch-lock-calls" \
  SESSION_ACTIVITY_LOG="$tmp/watch-lock-activity" \
  XDG_RUNTIME_DIR="$tmp/watch-runtime" PATH="$tmp/watch-bin:$PATH" \
  bash -c 'source "$1"; watch_session 9' _ "$helper" 8>&- &
watch_pid=$!
watch_ready=0
for _ in {1..40}; do
  if [[ -r $tmp/watch-runtime/ryoku-session-guard.9.ready ]]; then
    watch_ready=1
    break
  fi
  sleep 0.01
done
flock -u 8
wait "$watch_pid" 2>/dev/null || true
exec 8>&-
(( watch_ready == 1 )) \
  || fail "session watcher deadlocked before acknowledging its subscription"
rm -f "$tmp/watch-runtime/ryoku-session-guard.9.ready"

# A removed desktop session releases systemd's generic graphical targets so the
# display manager can start a different desktop without stale session state.
printf '9\n' >"$tmp/watch-runtime/ryoku-session.id"
SESSION_WATCH_LOG="$tmp/watch-calls" SESSION_ACTIVITY_LOG="$tmp/activity-calls" \
  DBUS_MATCH_LOG="$tmp/watch-matches" \
  XDG_RUNTIME_DIR="$tmp/watch-runtime" PATH="$tmp/watch-bin:$PATH" \
  bash -c 'source "$1"; watch_session 9' _ "$helper"
# login1 encodes a leading digit, so session 9 lives at .../session/_39.
grep -q "member='PropertiesChanged'" "$tmp/watch-matches" &&
  grep -qF "path='/org/freedesktop/login1/session/_39'" "$tmp/watch-matches" &&
  ! grep -q 'path_namespace=' "$tmp/watch-matches" \
  || fail "session watcher subscribed to other login1 sessions' property changes"
cat >"$tmp/watch-want" <<'EOF'
--user stop ryoku-session.target
--user is-active --quiet graphical-session.target
--user stop graphical-session.target
--user is-active --quiet graphical-session-pre.target
--user stop graphical-session-pre.target
--user stop ryoku-session-lock-9-*.service ryoku-qylock-unlock-guard-9.service
--user is-active --quiet ryoku-power-cutover-guard.service
--user stop ryoku-power-cutover-guard.service
EOF
if ! diff -u "$tmp/watch-want" "$tmp/watch-calls"; then
  fail "removed login1 session did not stop its graphical targets and failed cutover guard"
fi
[[ ! -e $tmp/watch-runtime/ryoku-session.id ]] \
  || fail "removed login1 session left its lifecycle marker behind"
# One at startup and one for the Active edge; the IdleHint and LockedHint
# edges before it must not each cost a resynchronization.
[[ $(grep -c '^session-active no$' "$tmp/activity-calls") == 2 ]] \
  || fail "session watcher missed the Active edge or reacted to IdleHint/LockedHint"

: >"$tmp/watch-calls"
: >"$tmp/activity-calls"
printf '10\n' >"$tmp/watch-runtime/ryoku-session.id"
SESSION_WATCH_LOG="$tmp/watch-calls" SESSION_ACTIVITY_LOG="$tmp/activity-calls" \
  XDG_RUNTIME_DIR="$tmp/watch-runtime" PATH="$tmp/watch-bin:$PATH" \
  bash -c 'source "$1"; watch_session 9' _ "$helper"
cat >"$tmp/stale-watch-want" <<'EOF'
--user stop ryoku-session-lock-9-*.service ryoku-qylock-unlock-guard-9.service
EOF
if ! diff -u "$tmp/stale-watch-want" "$tmp/watch-calls"; then
  fail "stale session watcher did not retire that session's lock clients"
fi
[[ ! -s $tmp/activity-calls ]] \
  || fail "a stale session watcher changed the replacement login's lid owner"

: >"$tmp/watch-calls"
: >"$tmp/activity-calls"
printf '9\n' >"$tmp/watch-runtime/ryoku-session.id"
ACTIVE_REBIND_SID=10 SESSION_WATCH_LOG="$tmp/watch-calls" \
  SESSION_ACTIVITY_LOG="$tmp/activity-calls" XDG_RUNTIME_DIR="$tmp/watch-runtime" \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/watch-provider" \
  RYOKU_CUTOVER_RUNTIME_ROOT="$watch_runtime_root" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$tmp/not-installed" \
  PATH="$tmp/watch-bin:$PATH" bash -c 'source "$1"; watch_session 9' _ "$helper"
if ! grep -qF -- '--unit=ryoku-session-rebind@10.service' "$tmp/watch-calls"; then
  cat "$tmp/watch-calls" >&2
  fail "same-UID active-session handoff did not schedule the replacement login"
fi
grep -qF -- '--property=StartLimitIntervalSec=0' "$tmp/watch-calls" \
  || fail "replacement login retry was subject to systemd start limiting"
grep -qF -- 'ryoku-power-cutover session-start 10' "$tmp/watch-calls" \
  || fail "replacement login did not bind the selected login1 session"
[[ ! -s $tmp/activity-calls ]] \
  || fail "outgoing watcher changed lid ownership after scheduling its replacement"

: >"$tmp/calls"
rm -f "$tmp/state/clamshell-unit"
LEGACY_CLAMSHELL=1 NO_POWER_UNITS=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_SESSION_ID=9 PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; start_target_clamshell ping' _ "$helper"
grep -qxF 'ryoku-clamshell status' "$tmp/calls" \
  || fail "legacy target daemon was not checked under its conditional inhibitor policy"

: >"$tmp/calls"
SESSION_ACTIVE=no LEGACY_CLAMSHELL=1 NO_POWER_UNITS=1 \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" XDG_SESSION_ID=9 \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; start_target_clamshell ping' _ "$helper"
if grep -q '^systemd-run ' "$tmp/calls"; then
  fail "legacy lid owner started while its login1 session was inactive"
fi

: >"$tmp/calls"
rm -f "$tmp/state/clamshell-unit"
SESSION_INACTIVE=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; start_target_clamshell sleep-ready' _ "$helper"
grep -qxF 'ryoku-clamshell status' "$tmp/calls" \
  || fail "inactive session was not accepted after releasing its lid inhibitor"

: >"$tmp/calls"
RYOKU_CUTOVER_TARGET_ROOT="$tmp/missing-target" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"; start_target_session' _ "$helper"
[[ ! -s $tmp/calls ]] \
  || fail "base removal restarted a partial desktop from a surviving shell dependency"

: >"$tmp/calls"
rm -f "$tmp/state/stopped" "$tmp/state/started"
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$tmp/missing-cutover-helper" \
  RYOKU_QYLOCK_INSTALLER="$tmp/missing-qylock-installer" \
  PATH="$tmp/bin:$PATH" bash -c 'source "$1"
    target_policy_present() { return 0; }
    start_session_lifecycle() { user_unit_start ryoku-session.target; }
    start_target_idle() { return 0; }
    reload_wm_config() { return 0; }
    start_target_clamshell() { return 0; }
    start_target_session' _ "$helper"
target_line=$(grep -nF 'systemctl --user start ryoku-session.target' \
  "$tmp/calls" | cut -d: -f1)
shell_reset_line=$(grep -nF 'systemctl --user reset-failed ryoku-shell.service' \
  "$tmp/calls" | cut -d: -f1)
shell_restart_line=$(grep -nF 'systemctl --user restart ryoku-shell.service' \
  "$tmp/calls" | cut -d: -f1)
wallpaper_reset_line=$(grep -nF 'systemctl --user reset-failed ryogami.service' \
  "$tmp/calls" | cut -d: -f1)
wallpaper_restart_line=$(grep -nF 'systemctl --user restart ryogami.service' \
  "$tmp/calls" | cut -d: -f1)
[[ -n $target_line && -n $shell_reset_line && -n $shell_restart_line &&
   -n $wallpaper_reset_line && -n $wallpaper_restart_line &&
   $target_line -lt $shell_reset_line &&
   $shell_reset_line -lt $shell_restart_line &&
   $shell_restart_line -lt $wallpaper_reset_line &&
   $wallpaper_reset_line -lt $wallpaper_restart_line ]] ||
  fail "target session did not reset each service immediately before restart"

# Materialize runs the ryoku CLI beside the cutover helper, not an older home
# build that may sit earlier on the session's PATH.
mkdir -p "$tmp/cutover-root" "$tmp/path-shadow"
cat >"$tmp/cutover-root/ryoku" <<'EOF'
#!/usr/bin/env bash
printf 'cutover-root-ryoku %s\n' "$*" >>"$CUTOVER_LOG"
EOF
cat >"$tmp/path-shadow/ryoku" <<'EOF'
#!/usr/bin/env bash
printf 'stale-path-ryoku %s\n' "$*" >>"$CUTOVER_LOG"
EOF
chmod +x "$tmp/cutover-root/ryoku" "$tmp/path-shadow/ryoku"
: >"$tmp/calls"
rm -f "$tmp/state/stopped" "$tmp/state/started"
CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  RYOKU_CUTOVER_TARGET_ROOT="$tmp/cutover-root" \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$tmp/missing-cutover-helper" \
  RYOKU_QYLOCK_INSTALLER="$tmp/missing-qylock-installer" \
  PATH="$tmp/path-shadow:$tmp/bin:$PATH" bash -c 'source "$1"
    target_policy_present() { return 0; }
    start_session_lifecycle() { return 0; }
    start_target_idle() { return 0; }
    reload_wm_config() { return 0; }
    start_target_clamshell() { return 0; }
    start_target_session' _ "$helper"
grep -qxF 'cutover-root-ryoku materialize' "$tmp/calls" \
  || fail "target session materialized with a stale ryoku from PATH"
if grep -q '^stale-path-ryoku ' "$tmp/calls"; then
  fail "target session ran the PATH ryoku instead of the helper's own"
fi

: >"$tmp/calls"
if SHELL_RESTART_FAIL=1 CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
    PATH="$tmp/bin:$PATH" bash -c 'source "$1"; restart_shell_owner' _ "$helper"; then
  fail "failed guarded shell unit was treated as a successful restart"
fi
if grep -qxF 'systemd-run shell-fallback' "$tmp/calls"; then
  fail "failed guarded shell unit was bypassed by a direct daemon fallback"
fi

: >"$tmp/calls"
mkdir -p "$tmp/empty-home"
cat >"$tmp/bin/ryoku-qylock-activate" <<'EOF'
#!/usr/bin/env bash
printf 'qylock-activate\n' >>"$CUTOVER_LOG"
EOF
chmod +x "$tmp/bin/ryoku-qylock-activate"
HOME="$tmp/empty-home" SHELL_RESTART_FAIL=1 NO_POWER_UNITS=1 \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" PATH="$tmp/bin:$PATH" \
  bash -c 'source "$1"; restart_shell_owner' _ "$helper"
grep -qxF 'systemd-run shell-fallback' "$tmp/calls" \
  || fail "unitless legacy session did not receive the guarded shell fallback"

# The runit path uses only the host seam, elogind and Turnstile. Keep the
# systemd fakes on PATH so any accidental call is observable.
mkdir -p "$tmp/runit-state" "$tmp/runit-env"
: >"$tmp/runit-roster"
: >"$tmp/calls"
RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/calls" RUNIT_STATE="$tmp/runit-state" \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" TURNSTILE_ENV_DIR="$tmp/runit-env" \
  PATH="$tmp/bin:$PATH" "$helper" generation-guard-start
[[ -e $tmp/runtime-user/ryoku-qylock-generation-guard.ready ]] ||
  fail "doctor's runit generation-guard-start did not publish readiness"
grep -q '^ryoku-host transient start ryoku-qylock-generation-guard ' "$tmp/calls" ||
  fail "runit generation guard was not supervised through ryoku-host"
RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/calls" RUNIT_STATE="$tmp/runit-state" \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" \
  XDG_RUNTIME_DIR="$tmp/runtime-user" TURNSTILE_ENV_DIR="$tmp/runit-env" \
  PATH="$tmp/bin:$PATH" "$helper" generation-guard-stop

: >"$tmp/calls"
rm -f "$tmp/state"/{runit-inhibitor,stopped,started,proof-9}
: >"$tmp/runit-state/service-ryoku-shell"
: >"$tmp/runit-state/service-ryoku-idle"
: >"$tmp/runit-state/service-ryoku-clamshell"
printf 'XDG_SESSION_ID=9\0XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-test\0RYOKU_WM=testwm\0' \
  >"$tmp/runtime-user/ryoku-session.9.environment"
RYOKU_TEST_INIT=runit RUNIT_LOG="$tmp/calls" RUNIT_STATE="$tmp/runit-state" \
  CUTOVER_LOG="$tmp/calls" CUTOVER_STATE="$tmp/state" REQUIRE_USER_GUARD=1 \
  XDG_RUNTIME_DIR="$tmp/runtime-user" TURNSTILE_ENV_DIR="$tmp/runit-env" \
  XDG_SESSION_ID=9 XDG_STATE_HOME="$tmp/state-home" \
  RYOKU_RUNIT_SESSION_SERVICES="$tmp/runit-roster" \
  RYOKU_CUTOVER_TARGET_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_PROVIDER_ROOT="$tmp/bin" \
  RYOKU_CUTOVER_INSTALLED_HELPER="$helper" \
  RYOKU_QYLOCK_INSTALLER="$tmp/qylock-install" \
  PATH="$tmp/bin:$PATH" "$helper" user
if grep -Eq '^(systemctl|systemd-run|systemd-inhibit|systemd-escape) ' "$tmp/calls"; then
  fail "runit session cutover invoked a systemd primitive"
fi
guard_start=$(grep -n '^ryoku-host transient start ryoku-power-cutover-guard ' "$tmp/calls" |
  cut -d: -f1)
owner_stop=$(grep -n '^ryoku-clamshell stop$' "$tmp/calls" | cut -d: -f1)
owner_ready=$(grep -n '^ryoku-host svc --user restart ryoku-clamshell.service$' "$tmp/calls" |
  cut -d: -f1)
guard_stop=$(grep -n '^ryoku-host transient stop ryoku-power-cutover-guard$' "$tmp/calls" |
  cut -d: -f1)
[[ -n $guard_start && -n $owner_stop && -n $owner_ready && -n $guard_stop &&
   $guard_start -lt $owner_stop && $owner_stop -lt $owner_ready &&
   $owner_ready -lt $guard_stop ]] ||
  fail "runit sleep guard did not span the idle and lid owner swap"
grep -q '^sv restart ryoku-clamshell.service$' "$tmp/calls" ||
  fail "runit user-service restart did not reach sv through ryoku-host"
[[ $(<"$tmp/runit-env/XDG_SESSION_ID") == 9 ]] ||
  fail "runit session bind did not update the Turnstile envdir"
grep -q '^dbus-update-activation-environment ' "$tmp/calls" ||
  fail "runit session bind did not update the D-Bus activation environment"
[[ ! -e $tmp/state/runit-inhibitor ]] ||
  fail "successful runit cutover left its sleep guard active"

# A killed guard must release its locks. Call the real hold verb, SIGKILL
# the holder, and take both exclusive locks while the keep-alive coprocess is
# still alive: an inherited lock fd would pin the flock past the holder and
# the next generation-guard-start would block forever with nothing wrong.
"$helper" generation-guard-hold "$tmp/g-launch" "$tmp/g-generation" "$tmp/g-ready" &
guard_pid=$!
for _ in {1..100}; do [[ -r $tmp/g-ready ]] && break; sleep 0.05; done
[[ -r $tmp/g-ready ]] || fail "generation hold never published readiness"
keepalive="$(pgrep -P "$guard_pid" -x sleep | head -n1)"
[[ -n $keepalive ]] || fail "generation hold started no keep-alive child"
kill -9 "$guard_pid"
wait "$guard_pid" 2>/dev/null || true
flock -n "$tmp/g-launch" -c true \
  || fail "a surviving keep-alive pinned the launch lock"
flock -n "$tmp/g-generation" -c true \
  || fail "a surviving keep-alive pinned the generation lock"
kill -9 "$keepalive" 2>/dev/null || true

# The launch guard's keep-alive must not inherit the lock fds either: a killed
# holder whose sleep child keeps fd 8 pins the launch lock, and every later
# launch guard (and the generation guard, which takes the launch lock first)
# blocks forever (#273).
"$helper" launch-guard-hold "$tmp/l-launch" "$tmp/l-ready" &
lg_pid=$!
for _ in {1..100}; do [[ -r $tmp/l-ready ]] && break; sleep 0.05; done
[[ -r $tmp/l-ready ]] || fail "launch hold never published readiness"
lg_keepalive="$(pgrep -P "$lg_pid" -x sleep | head -n1)"
[[ -n $lg_keepalive ]] || fail "launch hold started no keep-alive child"
kill -9 "$lg_pid"
wait "$lg_pid" 2>/dev/null || true
flock -n "$tmp/l-launch" -c true \
  || fail "a surviving keep-alive pinned the launch lock"
kill -9 "$lg_keepalive" 2>/dev/null || true

# A guard still queued when the wait gives up must not stay queued: it would
# take both locks at the next unlock and never let go, so no lock screen could
# start again.
mkdir -p "$tmp/stuck-bin" "$tmp/stuck-runtime"
cat >"$tmp/stuck-bin/systemctl" <<'EOS'
#!/bin/sh
case "$2" in
  is-active)
    if [ -e "$STUCK_UNIT" ]; then [ "$3" = --quiet ] || echo active; exit 0; fi
    [ "$3" = --quiet ] || echo inactive
    exit 3 ;;
  stop) rm -f "$STUCK_UNIT" ;;
esac
EOS
printf '#!/bin/sh\n: >"$STUCK_UNIT"\n' >"$tmp/stuck-bin/systemd-run"
printf '#!/bin/sh\n' >"$tmp/stuck-bin/sleep" # collapse the 30 s wait
chmod +x "$tmp/stuck-bin"/*
stuck_guard() {
  STUCK_UNIT="$tmp/stuck-unit" XDG_RUNTIME_DIR="$tmp/stuck-runtime" \
    PATH="$tmp/stuck-bin:$PATH" "$helper" "$1" >"$tmp/stuck.log" 2>&1
}
stuck_guard generation-guard-start && fail "generation-guard-start succeeded without readiness"
grep -q 'did not become ready' "$tmp/stuck.log" ||
  fail "generation-guard-start did not reach its readiness timeout"
[[ ! -e $tmp/stuck-unit ]] ||
  fail "timed-out generation-guard-start left its guard queued"
# The deferred cutover queues the guard before its waiter runs. The waiter stops
# after three starts, so a guard it leaves queued has no owner left.
: >"$tmp/stuck-unit"
stuck_guard wait-qylock && fail "wait-qylock succeeded on a guard that never got ready"
grep -q 'did not become ready' "$tmp/stuck.log" ||
  fail "wait-qylock did not reach the guard readiness timeout"
[[ ! -e $tmp/stuck-unit ]] ||
  fail "timed-out wait-qylock left the deferred cutover's guard queued"
# ryoku-qylock-activate --prepare-stop (the shell's stop step) holds the
# mutation lock while it starts the guard, so withdrawing a timed-out guard
# must not wait on that lock again, or stopping the shell while locked hangs.
mkdir -p "$tmp/stuck-home/.local/bin"
ln -sf "$helper" "$tmp/stuck-home/.local/bin/ryoku-power-cutover"
: >"$tmp/stuck-unit"
stuck_rc=0
HOME="$tmp/stuck-home" STUCK_UNIT="$tmp/stuck-unit" \
  XDG_RUNTIME_DIR="$tmp/stuck-runtime" PATH="$tmp/stuck-bin:$PATH" \
  timeout 20 "$here/../ryoku/lockscreen/ryoku-qylock-activate" --prepare-stop \
  >"$tmp/stuck.log" 2>&1 || stuck_rc=$?
(( stuck_rc != 124 )) || fail "a timed-out guard waited on its caller's mutation lock"
(( stuck_rc != 0 )) || fail "--prepare-stop went on without the generation guard"
[[ ! -e $tmp/stuck-unit ]] ||
  fail "timed-out guard under --prepare-stop stayed queued"

# Inside the install chroot the guard and the cutover used to retry against the
# live ISO's logind and fail after seconds, on every install. They must skip.
mkdir -p "$tmp/chroot-bin"
printf '#!/bin/sh\n[ "$1" = --chroot ]\n' >"$tmp/chroot-bin/systemd-detect-virt"
printf '#!/bin/sh\n: >"$CHROOT_TOUCHED"\nexit 1\n' >"$tmp/chroot-bin/systemd-run"
chmod +x "$tmp/chroot-bin"/*
for fn in _pre_upgrade_power_guard _schedule_power_cutover; do
  CHROOT_TOUCHED="$tmp/chroot-touched" \
    RYOKU_SYSTEMD_RUNTIME_DIR="$tmp/systemd-runtime" \
    RYOKU_POWER_CUTOVER_HELPER="$tmp/cutover-helper" \
    RYOKU_POWER_CUTOVER_MARKER="$tmp/no-marker" PATH="$tmp/chroot-bin:$PATH" \
    sh -c '. "$1"; "$2"' _ \
      "$here/../release/packages/ryoku-desktop/ryoku-desktop.install" "$fn" \
    || fail "$fn failed inside a chroot instead of skipping"
done
for cmd in prepare-package package package-deferred; do
  CHROOT_TOUCHED="$tmp/chroot-touched" PATH="$tmp/chroot-bin:$PATH" \
    "$helper" "$cmd" || fail "ryoku-power-cutover $cmd failed inside a chroot"
done
[[ ! -e $tmp/chroot-touched ]] || fail "the chroot skip still started a systemd unit"

echo "power-cutover: ok"
