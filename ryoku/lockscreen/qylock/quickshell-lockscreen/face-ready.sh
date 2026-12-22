#!/usr/bin/env bash
# Succeeds when face unlock may run here: Howdy or FaceLock is installed and
# its camera is infrared. A photo can fool a normal webcam, so one never counts.
# The lock tries both modules, so each one installed has to pass.
set -euo pipefail

root=${RYOKU_FACE_ROOT:-}

installed() {
    local lib
    for lib in /usr/lib /usr/lib64 /lib /run/current-system/sw/lib; do
        [[ ! -e $root$lib/security/$1 ]] || return 0
    done
    return 1
}

# An infrared camera offers grayscale formats only.
infrared() {
    local formats
    formats=$(timeout 2 v4l2-ctl -d "$1" --list-formats 2>/dev/null |
        sed -n "s/.*\]: '\([^']*\)'.*/\1/p") || return 1
    [[ -n $formats ]] && ! grep -qvE '^(GREY|Y8I|Y10|Y12|Y16) *$' <<<"$formats"
}

# Howdy reads the one camera its config names.
howdy_ready() {
    local device
    device=$(sed -n 's/^device_path *= *//p' "$root/etc/howdy/config.ini" 2>/dev/null) || return 1
    [[ $device == /dev/* ]] && infrared "$root$device"
}

# FaceLock refuses a camera that is not infrared, unless its config says not to.
facelock_ready() {
    local config=$root/etc/facelock/config.toml device
    if [[ -e $config ]]; then
        [[ -r $config ]] || return 1
        ! grep -qE '^[^#]*require_ir["'\'']?[[:space:]]*=[[:space:]]*false' "$config" || return 1
    fi
    for device in "$root"/dev/video*; do
        ! infrared "$device" || return 0
    done
    return 1
}

ready=1
if installed pam_howdy.so; then
    howdy_ready || exit 1
    ready=0
fi
if installed pam_facelock.so; then
    facelock_ready || exit 1
    ready=0
fi
exit "$ready"
