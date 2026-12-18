#!/usr/bin/env bash
# fixture test for the format step (installation/backend/lib/filesystem.sh,
# ryoku_filesystems). Install test run 50271269484 (v2.0.1, VM install plain)
# died right after partitioning with "mkfs.vfat: unable to open /dev/vda1:
# Device or resource busy": mkfs opens the new partition O_EXCL while udev is
# still handling the partition table the step before just wrote. a busy device
# must be retried and logged; a device that stays busy must fail with a clear
# message; any other mkfs error must fail at once, never retried. mkfs and the
# mount/btrfs calls are mocked, so no root and no disk.
# the mocks are single-quoted on purpose: they are eval'd in a subshell.
# shellcheck disable=SC2016
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# each mkfs mock fails its first $<TOOL>_FAILS calls with $<TOOL>_ERR, then
# succeeds; every call is counted in $TMP/<tool>.calls.
mocks='
mock_mkfs() {
  local tool=$1 fails=$2 err=$3 n
  n=$(( $(cat "$TMP/$tool.calls" 2>/dev/null || echo 0) + 1 ))
  echo "$n" >"$TMP/$tool.calls"
  if (( n <= fails )); then echo "$tool: unable to open $DEV: $err" >&2; return 1; fi
  echo "$tool ok"
}
mkfs.vfat()  { DEV=$ESP_DEV  mock_mkfs mkfs.vfat  "${VFAT_FAILS:-0}"  "${VFAT_ERR:-Device or resource busy}"; }
mkfs.btrfs() { DEV=$ROOT_DEV mock_mkfs mkfs.btrfs "${BTRFS_FAILS:-0}" "${BTRFS_ERR:-Device or resource busy}"; }
mount()   { :; }
umount()  { :; }
btrfs()   { :; }
udevadm() { :; }
sleep()   { :; }
'

# run_fs [env assignments...]: run ryoku_filesystems in REAL mode with the mocks.
# leaves the output in $out and the exit code in $rc.
run_fs() {
  rm -f "$tmp"/*.calls
  rc=0
  out="$(env "$@" ROOT="$root" TMP="$tmp" MOCKS="$mocks" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/filesystem.sh"
    export ESP_DEV=/dev/vda1 ROOT_DEV=/dev/vda2 RYOKU_DISK_STRATEGY=whole
    eval "$MOCKS"
    set -euo pipefail
    ryoku_filesystems
    echo FORMAT_DONE
  ' 2>&1)" || rc=$?
}
calls() { cat "$tmp/$1.calls" 2>/dev/null || echo 0; }

# --- busy once: the ESP format is retried and the install goes on -------------
run_fs VFAT_FAILS=1
[[ $rc -eq 0 ]] || fail "a partition busy once failed the install (rc=$rc): $out"
[[ $(calls mkfs.vfat) -eq 2 ]] || fail "mkfs.vfat ran $(calls mkfs.vfat) times, expected 2"
[[ $(calls mkfs.btrfs) -eq 1 ]] || fail "mkfs.btrfs ran $(calls mkfs.btrfs) times, expected 1"
grep -qF '/dev/vda1 is busy' <<<"$out" || fail "the retry was not logged: $out"
grep -qF FORMAT_DONE <<<"$out" || fail "ryoku_filesystems did not finish"
echo "  busy once: mkfs.vfat retried and logged, install continues [ok]"

# --- the root format gets the same retry --------------------------------------
run_fs BTRFS_FAILS=2
[[ $rc -eq 0 ]] || fail "root busy twice failed the install (rc=$rc): $out"
[[ $(calls mkfs.btrfs) -eq 3 ]] || fail "mkfs.btrfs ran $(calls mkfs.btrfs) times, expected 3"
echo "  root busy twice: mkfs.btrfs retried [ok]"

# --- busy for good: fail with a clear message, root never formatted -----------
run_fs VFAT_FAILS=99
[[ $rc -ne 0 ]] || fail "a partition that never stopped being busy was formatted (rc=0)"
grep -qF 'stayed busy' <<<"$out" || fail "persistent busy did not fail clearly: $out"
[[ $(calls mkfs.vfat) -gt 1 && $(calls mkfs.vfat) -lt 10 ]] || fail "mkfs.vfat ran $(calls mkfs.vfat) times, expected a few bounded tries"
[[ $(calls mkfs.btrfs) -eq 0 ]] || fail "formatted root after the ESP format failed"
grep -qF FORMAT_DONE <<<"$out" && fail "ryoku_filesystems went on after the ESP format failed"
echo "  busy for good: fails after $(calls mkfs.vfat) tries with a clear message [ok]"

# --- any other error: no retry, the real message shows ------------------------
run_fs VFAT_FAILS=1 VFAT_ERR='Invalid argument'
[[ $rc -ne 0 ]] || fail "an mkfs error other than busy was ignored"
[[ $(calls mkfs.vfat) -eq 1 ]] || fail "retried a non-busy mkfs error ($(calls mkfs.vfat) calls)"
grep -qF 'Invalid argument' <<<"$out" || fail "the mkfs error text was swallowed: $out"
[[ $(calls mkfs.btrfs) -eq 0 ]] || fail "formatted root after the ESP format failed"
echo "  other errors: fail at once, message kept [ok]"

echo "install-format-busy: ok"
