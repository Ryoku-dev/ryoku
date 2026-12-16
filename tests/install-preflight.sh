#!/usr/bin/env bash
# fixture test for the Secure Boot preflight gate (installation/backend/lib/
# preflight.sh): Limine ships unsigned, so a box enforcing Secure Boot installs
# a system that then dies at a firmware security violation on first boot. the
# gate reads the SecureBoot efivar (last byte 1 = on) and aborts unless
# RYOKU_ALLOW_SECUREBOOT=1. the efivar path is overridden with RYOKU_SB_VAR, so
# we assert the byte parse and the override wiring against temp files without
# touching firmware.
# the mocks are single-quoted on purpose: they are shell snippets eval'd in a
# subshell and must not expand here.
# shellcheck disable=SC2016
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# a SecureBoot efivar payload: 4-byte attribute prefix + a 1-byte state.
sb_var() { printf '\x06\x00\x00\x00%b' "$1" >"$tmp/sb"; printf '%s' "$tmp/sb"; }

# sb_enabled <RYOKU_SB_VAR>: run ryoku_secureboot_enabled against that path,
# leaving the exit code in $rc (0 = Secure Boot on).
sb_enabled() {
  rc=0
  RYOKU_SB_VAR="$1" ROOT="$root" bash -c '
    source "$ROOT/installation/backend/lib/preflight.sh"
    ryoku_secureboot_enabled
  ' || rc=$?
}

# --- last byte 1 -> enabled ----------------------------------------------------
sb_enabled "$(sb_var '\x01')"
[[ $rc -eq 0 ]] || fail "SecureBoot var ending in 0x01 must read as enabled (rc=$rc)"

# --- last byte 0 -> not enabled ------------------------------------------------
sb_enabled "$(sb_var '\x00')"
[[ $rc -ne 0 ]] || fail "SecureBoot var ending in 0x00 must read as not enabled"

# --- var absent -> not enabled (the common no-UEFI-var case) -------------------
sb_enabled "$tmp/does-not-exist"
[[ $rc -ne 0 ]] || fail "an absent SecureBoot var must read as not enabled"

# --- gate wiring: the exact preflight branch, driven with a real enabled var ---
# ryoku_preflight's own root/UEFI checks precede this branch and cannot be
# faked in a unit test (EUID is readonly), so we exercise the gate condition as
# written in preflight.sh against the REAL ryoku_secureboot_enabled: the
# RYOKU_ALLOW_SECUREBOOT override decides whether an enabled box is blocked.
gate() {
  local allow=$1 var=$2
  RYOKU_ALLOW_SECUREBOOT="$allow" RYOKU_SB_VAR="$var" ROOT="$root" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/preflight.sh"
    if [[ ${RYOKU_ALLOW_SECUREBOOT:-} != 1 ]] && ryoku_secureboot_enabled; then
      die "Secure Boot is enabled and Limine is unsigned"
    fi
    echo "preflight would proceed"
  ' 2>&1
}

on="$(sb_var '\x01')"
rc=0; out="$(gate '' "$on")" || rc=$?
[[ $rc -ne 0 ]] || fail "an enabled Secure Boot box must abort preflight when RYOKU_ALLOW_SECUREBOOT is unset"
grep -qF 'Secure Boot is enabled' <<<"$out" || fail "the abort did not explain the Secure Boot failure"

rc=0; out="$(gate 1 "$on")" || rc=$?
[[ $rc -eq 0 ]] || fail "RYOKU_ALLOW_SECUREBOOT=1 must let an enabled box through (rc=$rc): $out"
grep -qF 'preflight would proceed' <<<"$out" || fail "the override did not let preflight proceed"

# a box with Secure Boot OFF proceeds regardless of the override.
off="$(sb_var '\x00')"
rc=0; out="$(gate '' "$off")" || rc=$?
[[ $rc -eq 0 ]] || fail "a Secure Boot-off box must pass the gate without the override (rc=$rc): $out"


esp_mode() {
  RYOKU_ESP_MODE=$1 AVAIL=$2 ROOT=$root bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/preflight.sh"
    ryoku_resolve_esp_mode "$AVAIL"
  '
}

[[ $(esp_mode auto 6144) == dedicated ]] || fail "auto mode must avoid a 6 MiB shared ESP"
[[ $(esp_mode auto 8192) == shared ]] || fail "auto mode must share an ESP with 8 MiB free"
[[ $(esp_mode dedicated 0) == dedicated ]] || fail "explicit dedicated mode must not require shared ESP space"
rc=0; out=$(esp_mode shared 6144 2>&1) || rc=$?
[[ $rc -ne 0 ]] || fail "explicit shared mode must refuse a 6 MiB ESP"
grep -q 'needs >= 8 MiB' <<<"$out" || fail "shared-mode refusal lacks the 8 MiB explanation"

# Simulate hotplug during a long repository check, without a block device.
disk_check() (
  source "$root/installation/backend/lib/common.sh"
  source "$root/installation/backend/lib/preflight.sh"
  RYOKU_DRYRUN=
  RYOKU_DISK=/dev/sdz
  local device='disk sdz' fake_seq=24 fake_mounts=/mnt
  lsblk() {
    case "$*" in
      '-dnro TYPE,KNAME -- /dev/sdz') printf '%s\n' "$device" ;;
      '-nlo MOUNTPOINTS -- /dev/sdz') printf '%s\n' "$fake_mounts" ;;
      *) return 1 ;;
    esac
  }
  cat() {
    if [[ $1 == /sys/class/block/sdz/diskseq ]]; then
      printf '%s\n' "$fake_seq"
    else
      command cat "$@"
    fi
  }
  RYOKU_PREFLIGHT_DISK=$(ryoku_disk_identity "$RYOKU_DISK") || exit 1
  case $1 in
    same) fake_mounts=$'/mnt\n/mnt/boot\n/run/media/usb' ;;
    replaced) fake_seq=25 ;;
    missing) fake_seq= ;;
    partition) device='part sdz1' ;;
    live) fake_mounts=$'/run/media/usb\n'"$2" ;;
  esac
  ryoku_recheck_disk
)

disk_check same || fail 'a retry on the same disk must allow ordinary mounts'
for change in replaced missing partition; do
  if disk_check "$change" 2>"$tmp/refusal"; then fail "accepted $change disk"; fi
  grep -q '/dev/sdz' "$tmp/refusal" || fail "missing disk in $change refusal"
done
for mount in / /run/archiso/bootmnt /run/initramfs/live; do
  if disk_check live "$mount" 2>"$tmp/refusal"; then fail "accepted the live disk at $mount"; fi
  grep -q 'live installer' "$tmp/refusal" || fail "missing live disk explanation for $mount"
done

for backend in installation/backend/ryoku-install void/iso/backend/ryoku-install; do
  awk '
    /^  (timed )?ryoku_downloads_preflight$/ { downloads=NR }
    /^  (timed )?ryoku_recheck_disk$/ { recheck=NR }
    /^  step partition$/ { stage=NR }
    /^  (timed )?ryoku_carve$/ { carve=NR }
    /^  (timed )?ryoku_partition$/ { partition=NR }
    END { exit !(downloads && downloads < recheck && recheck < stage && stage < carve && carve < partition) }
  ' "$root/$backend" || fail "$backend must recheck the disk before any resize or partition"
done
# The done screens offer a restart into the firmware settings, and say whether
# the keys went in, from the marker ryoku_secureboot writes: "enrolled" only when
# the firmware left Setup Mode during the signing.
efi_byte() { printf '\007\000\000\000'; printf "\\$(printf %03o "$1")"; }
sb_outcome() { # <SetupMode before> <after> <enable exit code>
  local d
  d=$(mktemp -d)
  mkdir -p "$d/efivars" "$d/mnt/usr/lib/systemd/system"
  : >"$d/mnt/usr/lib/systemd/system/ryoku-boot-seal.path"
  efi_byte "$1" >"$d/efivars/SetupMode-8be4df61-93ca-11d2-aa0d-00e098032b8c"
  (
    log() { :; }
    run() { efi_byte "$AFTER" >"$EFI/SetupMode-8be4df61-93ca-11d2-aa0d-00e098032b8c"; return "$CODE"; }
    # shellcheck source=../installation/backend/lib/secureboot.sh
    source <(sed "s#/mnt/usr#$d/mnt/usr#" "$root/installation/backend/lib/secureboot.sh")
    AFTER=$2 CODE=$3 EFI=$d/efivars RYOKU_EFIVARS=$d/efivars RYOKU_SECUREBOOT=1 \
      RYOKU_SECUREBOOT_RESULT=$d/result ryoku_secureboot
  )
  cat "$d/result" 2>/dev/null || echo none
  rm -rf --one-file-system -- "${d:?}"
}
[[ $(sb_outcome 1 0 0) == enrolled ]] || fail "keys taken in Setup Mode were not reported as enrolled"
[[ $(sb_outcome 0 0 0) == signed ]] || fail "signing without Setup Mode was not reported as signed only"
[[ $(sb_outcome 1 0 1) == none ]] || fail "a failed signing still offered the firmware restart"

echo "install-preflight: all checks passed"
