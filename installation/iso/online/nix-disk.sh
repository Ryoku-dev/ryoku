#!/usr/bin/env bash
# For computers with too little free memory to hold Nix's store in
# compressed memory (nix-store.sh). The store goes on a scratch partition at
# the end of the chosen disk instead. When the install succeeds, that
# partition is removed and the root partition grows over it.
#
# The native installer refuses a disk with a mounted partition and only
# formats the partitions it is given in manual mode. The store is mounted
# from a loop device over the scratch partition, so no partition of the disk
# is mounted and its checks stay unchanged. (zram writeback to the partition
# could not keep up with downloads: writes failed at zram's memory limit.)
# The disk is partitioned here, before the native installer's own checks, so
# a failure after this point leaves the disk erased: the person already
# confirmed that.

nix_disk_scratch_gib=16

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

nix_disk_open() {
  local part
  [[ ! -L /nix && ! -L /mnt ]] &&
    awk '$5 ~ /^\/(nix|mnt)(\/|$)/ {exit 1}' /proc/self/mountinfo ||
    fail 'An existing mount or link is using /nix or /mnt. Restart the live image.'
  nix_disk_partition "$1"
  part=$(nix_disk_part 3)
  nix_disk_loop=$(losetup -f --show "$part") || fail 'Could not open the scratch partition.'
  trap nix_disk_close EXIT
  mkfs.ext4 -q -m 0 -O ^has_journal "$nix_disk_loop"
  mkdir -p /nix
  mount -o noatime "$nix_disk_loop" /nix
  # The native disk-space check copies derivations into a second store
  # under mktemp. Keep that copy off the live system's in-memory /tmp.
  install -d -m0700 /nix/.work
  export TMPDIR=/nix/.work XDG_CACHE_HOME=/nix/.cache
  # The completion event waits until the scratch partition is gone.
  # shellcheck disable=SC2034 # read by nixos.sh
  nix_hold_done='/^@@RYOKU_DONE$/d'
}

# Unmount the store and let go of the scratch partition. Fails if the store
# is still busy.
nix_disk_close() {
  local rc=$?
  if mountpoint -q /nix && ! umount /nix; then
    echo 'NixOS: the temporary store on the disk is still busy.' >&2
    return 1
  fi
  losetup -d "$nix_disk_loop" || return 1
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
  root=$(nix_disk_part 2)
  if nix_disk_close && mnt=$(mktemp -d /tmp/ryoku-root.XXXXXX) &&
    sfdisk -q --delete "$nix_disk" 3 && sfdisk -q -N 2 "$nix_disk" <<<', +' &&
    udevadm settle && mount -t btrfs "$root" "$mnt" && btrfs filesystem resize max "$mnt"; then
    echo "Gave the scratch partition's space back to $root."
  else
    echo "NixOS: could not give the ${nix_disk_scratch_gib} GiB scratch partition back to $root. The system works without it." >&2
  fi
  [[ -z $mnt ]] || { umount "$mnt" 2>/dev/null || :; rmdir "$mnt"; }
  echo '@@RYOKU_DONE'
}
