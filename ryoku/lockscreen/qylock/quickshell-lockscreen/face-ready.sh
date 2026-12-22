#!/usr/bin/env bash
# Succeeds when face unlock may run here: Howdy or FaceLock is installed and
# its camera is infrared. A photo can fool a normal webcam, so one never counts.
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
if installed pam_howdy.so; then
    device=$(sed -n 's/^device_path *= *//p' "$root/etc/howdy/config.ini" 2>/dev/null) || exit 1
    [[ $device == /dev/* ]] && infrared "$root$device"
    exit
fi

installed pam_facelock.so || exit 1
for device in "$root"/dev/video*; do
    ! infrared "$device" || exit 0
done
exit 1
