#!/usr/bin/env bash
# Archiso limits its writable root to half of RAM. Use a new compressed
# memory device in the installer's private mount namespace for Nix's
# pre-erase evaluation. Never reuse a disk or an existing swap device.

nix_store_close() {
  local rc=$?
  if [[ $nix_mounted == 1 ]] && ! umount /nix; then
    echo 'NixOS: the temporary store is still busy. Reboot the live image to free its memory.' >&2
    return "$rc"
  fi
  if ! printf '%s\n' "$nix_index" >/sys/class/zram-control/hot_remove; then
    echo 'NixOS: could not release the temporary memory device.' >&2
  fi
  return "$rc"
}

nix_store_open() {
  local available=$1 device number
  [[ ! -L /nix && ! -L /mnt ]] &&
    awk '$5 ~ /^\/(nix|mnt)(\/|$)/ {exit 1}' /proc/self/mountinfo ||
    fail 'An existing mount or link is using /nix or /mnt. Restart the live image.'
  modprobe zram || fail 'The live kernel does not support compressed memory.'
  read -r nix_index </sys/class/zram-control/hot_add || fail 'Could not allocate compressed memory for Nix.'
  [[ $nix_index =~ ^[0-9]+$ ]] || fail 'Invalid memory device number.'
  nix_mounted=0
  trap nix_store_close EXIT
  udevadm settle
  device=/dev/zram$nix_index
  number=$(stat -c '%Hr:%Lr' "$device")
  [[ -b $device && ! -L $device && /sys/dev/block/$number -ef /sys/devices/virtual/block/zram$nix_index ]] ||
    fail 'The new compressed memory device could not be verified.'
  zramctl -a zstd -s 12G "$device"
  # Leave memory for evaluating the flake, the live desktop and the kernel.
  printf '%s\n' "$(((available - 2 * 1024 * 1024) * 1024))" >"/sys/block/zram$nix_index/mem_limit"
  mkfs.ext4 -q -m 0 -O ^has_journal "$device"
  mkdir -p /nix
  mount -o noatime,discard "$device" /nix
  nix_mounted=1
  # The native disk-space check copies derivations into a second store
  # under mktemp. Keep that copy off the live system's uncompressed /tmp.
  install -d -m0700 /nix/.work
  export TMPDIR=/nix/.work
  export XDG_CACHE_HOME=/nix/.cache
}
