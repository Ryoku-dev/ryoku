#!/usr/bin/env bash
set -euo pipefail

# A compositor may refuse a lock or give it up. The lock client used to stay
# alive then: lock.sh kept its guard with nothing locked, and every later lock
# in that session was skipped without a word (21 hours on one PC). Here a hidden
# niri is held by one lock while a second one is refused; once the first is
# gone, the second must have locked the session by itself.
for tool in weston niri qs; do
    command -v "$tool" >/dev/null || { echo "SKIP: $tool is not installed"; exit 0; }
done
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d /var/tmp/lock-refused.XXXXXX)"
pids=()
cleanup() {
    pkill -9 -f "$tmp/qylock" || true
    ((${#pids[@]})) && kill -9 "${pids[@]}" 2>/dev/null || true
    rm -rf "$tmp"
}
trap cleanup EXIT
mkdir -p "$tmp"/{home,config,bin,imports/Ryoku}
mkdir -m700 "$tmp/runtime"
ln -s "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
cp -R "$root/ryoku/lockscreen/qylock" "$tmp/qylock"
lock="$tmp/qylock/quickshell-lockscreen"
printf '#!/bin/sh\necho active\n' >"$tmp/bin/loginctl"
printf '#!/bin/sh\nexit 0\n' | tee "$tmp/bin/killall" >"$tmp/bin/ryoku"
chmod +x "$tmp"/bin/*
printf 'hotkey-overlay {\n    skip-at-startup\n}\n' >"$tmp/niri.kdl"

imports="$tmp/imports:$lock/imports:${QML_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_RUNTIME_DIR="$tmp/runtime"
export XDG_SESSION_TYPE=wayland PATH="$tmp/bin:$PATH"
export QML_IMPORT_PATH="$imports" QML2_IMPORT_PATH="$imports"
unset NIRI_SOCKET HYPRLAND_INSTANCE_SIGNATURE DISPLAY WAYLAND_DISPLAY RYOKU_SHELL_DIR

wait_for() {
    local seconds=$1
    shift
    for ((i = 0; i < seconds * 5; i++)); do
        "$@" >/dev/null 2>&1 && return 0
        sleep 0.2
    done
    return 1
}
weston --backend=headless --renderer=gl --socket=parent --idle-time=0 >"$tmp/weston.log" 2>&1 &
pids+=("$!")
wait_for 10 test -S "$XDG_RUNTIME_DIR/parent"
WAYLAND_DISPLAY=parent niri -c "$tmp/niri.kdl" >"$tmp/niri.log" 2>&1 &
pids+=("$!")
wait_for 10 test -S "$XDG_RUNTIME_DIR/wayland-1"
export WAYLAND_DISPLAY=wayland-1

start_lock() { XDG_SESSION_ID=$1 bash "$lock/lock.sh" clockwork/orbital >"$tmp/$1.log" 2>&1 & }
start_lock first
first=$!
wait_for 15 "$lock/proof.sh" status first || { cat "$tmp/first.log"; echo "FAIL: the first lock never became secure"; exit 1; }
start_lock second
sleep 5
if "$lock/proof.sh" status second; then
    echo "FAIL: the refused lock claims to be secure"
    exit 1
fi
kill -9 "$first"
for proc in /proc/[0-9]*; do
    grep -qzx 'XDG_SESSION_ID=first' "$proc/environ" 2>/dev/null && kill -9 "${proc#/proc/}"
done || true
wait_for 20 "$lock/proof.sh" status second || {
    tail -5 "$tmp/second.log"
    echo "FAIL: a refused lock never locked the session again"
    exit 1
}
echo "PASS: a refused lock starts over and locks the session"
