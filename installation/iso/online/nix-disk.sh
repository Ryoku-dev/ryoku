#!/usr/bin/env bash
# Sourced by nixos.sh after nix-store.sh, which sets nix_index.
# shellcheck disable=SC2154,SC2034
# For computers with too little free memory to hold Nix's store in
# compressed memory alone (nix-store.sh). The store stays on a compressed
# memory device, but older pages move to a scratch partition at the end of
# the chosen disk. When the install succeeds, that partition is removed and
# the root partition grows over it.
#
# The native installer refuses a disk with anything mounted on it and only
# formats the partitions it is given in manual mode. Memory writeback mounts
# nothing, so its checks stay unchanged. The disk is partitioned here, before
# the native installer's own checks, so a failure after this point leaves
# the disk erased: the person already confirmed that.

nix_disk_scratch_gib=12

nix_disk_part() {
  lsblk -nrpo NAME,PARTN "$nix_disk" | awk -v n="$1" '$2 == n {print $1; exit}'
}

# Same layout as the native installer's whole-disk mode, plus the scratch
# partition at the end. It is too small to be offered as a root partition.
nix_disk_partition() {
  local available=$1 size root_gib part start
  nix_disk=$(readlink -e "$RYOKU_DISK") || fail 'Cannot identify the selected disk. Choose it again.'
  ((available >= 4 * 1024 * 1024)) ||
    fail "NixOS needs 4 GiB of free memory, this computer has $((available / 1048576)) GiB free."
  [[ $(lsblk -dnro TYPE,RO "$nix_disk") == 'disk 0' ]] || fail 'The selected disk is not a writable disk.'
  [[ -z $(lsblk -nro MOUNTPOINTS "$nix_disk" | tr -d '[:space:]') ]] ||
    fail 'The selected disk is in use. Restart the live image.'
  if lsblk -nro TYPE "$nix_disk" | grep -qvx 'disk\|part'; then
    fail 'Close encrypted, RAID or volume mappings on the selected disk first.'
  fi
  size=$(lsblk -bdnro SIZE "$nix_disk")
  # The native installer wants 40 GiB for the root partition.
  root_gib=$((size / 1073741824 - 1 - nix_disk_scratch_gib))
  ((root_gib >= 40)) ||
    fail "With less than 7 GiB of free memory, NixOS needs a disk of at least $((41 + nix_disk_scratch_gib)) GiB."
  # Erasing first would leave an empty disk behind a failed download.
  curl -fsS --proto '=https' --connect-timeout 5 --max-time 15 --retry 2 -o /dev/null https://cache.nixos.org/nix-cache-info ||
    fail 'No network. Nothing was changed.'
  echo "Less than 7 GiB of free memory: Nix keeps part of its store on a ${nix_disk_scratch_gib} GiB scratch partition at the end of $nix_disk."
  wipefs -aq "$nix_disk"
  parted -s "$nix_disk" mklabel gpt
  if [[ -d /sys/firmware/efi ]]; then
    nix_disk_firmware=uefi start=1025MiB
    parted -s -a optimal "$nix_disk" mkpart ESP fat32 1MiB 1025MiB set 1 esp on
  else
    nix_disk_firmware=bios start=3MiB
    parted -s -a optimal "$nix_disk" mkpart BIOSBOOT 1MiB 3MiB set 1 bios_grub on
  fi
  parted -s -a optimal "$nix_disk" -- mkpart primary "$start" "-${nix_disk_scratch_gib}GiB" \
    mkpart ryoku-nix-scratch "-${nix_disk_scratch_gib}GiB" 100%
  partprobe "$nix_disk"
  udevadm settle
  for part in 1 2 3; do
    part=$(nix_disk_part "$part") && [[ -n $part ]] || fail 'The new partitions did not appear.'
    # Old signatures at the same offsets would make the native installer
    # refuse the partitions.
    wipefs -aq "$part"
  done
  udevadm settle
}

# Attach the scratch partition to the store device and keep moving pages
# that were not touched in the last two seconds out to it.
nix_disk_open() {
  nix_disk_partition "$1"
  nix_store_open "$1" "$(nix_disk_part 3)"
  trap nix_disk_close EXIT
  (
    while sleep 2; do
      echo all >"/sys/block/zram$nix_index/idle" || :
      echo idle >"/sys/block/zram$nix_index/writeback" || :
    done
  ) >/dev/null 2>&1 &
  nix_disk_flusher=$!
  # The completion event waits until the scratch partition is gone.
  nix_hold_done='/^@@RYOKU_DONE$/d'
}

nix_disk_close() {
  local rc=$?
  kill "$nix_disk_flusher" 2>/dev/null || :
  wait "$nix_disk_flusher" 2>/dev/null || :
  nix_store_close || :
  return "$rc"
}

# Manual mode keeps this partition table and formats only root and boot. It
# refuses --confirm-disk; --confirm-root takes its place.
nix_disk_args() {
  local backend=$1 inventory root i
  inventory=$("$backend" --iso --disk "$nix_disk" --firmware "$nix_disk_firmware" --list-partitions) &&
    [[ $inventory =~ \"snapshot\":\"([0-9a-f]{64})\" ]] || fail 'Could not read the new partitions.'
  root=$(nix_disk_part 2)
  for i in "${!args[@]}"; do
    [[ ${args[i]:-} != --confirm-disk ]] || unset 'args[i]' 'args[i+1]'
  done
  args=("${args[@]}" --partitioning manual --partition-snapshot "${BASH_REMATCH[1]}"
    --root-partition "$root" --confirm-root "$root" --boot-partition "$(nix_disk_part 1)"
    --boot-action "$([[ $nix_disk_firmware == uefi ]] && echo format || echo bios)")
}

# After a successful install: release the scratch partition, delete it and
# grow root over the space. If this fails the system still boots, with that
# space unused.
nix_disk_finish() {
  local root mnt=''
  trap - EXIT
  nix_disk_close
  root=$(nix_disk_part 2)
  if [[ ! -e /sys/block/zram$nix_index ]] && mnt=$(mktemp -d) &&
    sfdisk -q --delete "$nix_disk" 3 && sfdisk -q -N 2 "$nix_disk" <<<', +' &&
    udevadm settle && mount -t btrfs "$root" "$mnt" && btrfs filesystem resize max "$mnt"; then
    echo "Gave the scratch partition's space back to $root."
  else
    echo "NixOS: could not give the ${nix_disk_scratch_gib} GiB scratch partition back to $root. The system works without it." >&2
  fi
  [[ -z $mnt ]] || { umount "$mnt" 2>/dev/null || :; rmdir "$mnt"; }
  echo '@@RYOKU_DONE'
}
