#!/usr/bin/env bash
# Adapt the shared plan to the native Ryoku-on-NixOS ISO backend. Its lock,
# device identity and capacity checks run before it partitions anything.
set -euo pipefail
fail() { printf 'NixOS: %s\n' "$*" >&2; exit 1; }

# The pin names the Ryoku-on-NixOS and nixpkgs commits to install. CI installs
# each new one in a VM, signs it and publishes it, so a fix reaches images that
# are already on a USB stick. This step erases a disk, so only a pin signed by
# the Ryoku release key counts. Raise the number when a pin stops working with
# the arguments used below.
channel=$(awk -F= '$1=="channel" {print $2}' "$RYOKU_REPO/.payload")
case $channel in
  testing) track=unstable-dev ;;
  stable) track=main ;;
  *) fail 'Unknown update channel.' ;;
esac
pin_url=https://iso.ryoku.dev/stable/nixos-$channel-1.pin.asc
read_pin() {
  local format=$'^date=([1-9][0-9]{9})\nrevision=([0-9a-f]{40})\nnixpkgs=([0-9a-f]{40})$'
  [[ $1 =~ $format ]]
}
pin=(0)
# Stable has no built-in version before its first one passes.
builtin_pin=$RYOKU_REPO/installation/iso/online/nixos-$channel.pin
if [[ -f $builtin_pin ]]; then
  read_pin "$(<"$builtin_pin")" || fail 'The image has no valid NixOS version. Download it again.'
  pin=("${BASH_REMATCH[@]:1}")
fi
if published=$(curl -fsS --proto '=https' --connect-timeout 5 --max-time 15 --retry 2 "$pin_url" |
  gpgv -q --keyring "$RYOKU_REPO/release/packages/ryoku-keyring/ryoku.gpg" --output - - 2>/dev/null) &&
  read_pin "$published"; then
  ((BASH_REMATCH[1] <= pin[0])) || pin=("${BASH_REMATCH[@]:1}")
elif ((!pin[0])); then
  fail 'No tested version for this release, or no network. Nothing was changed.'
else
  echo 'Could not read the newest tested NixOS version. Using the one in this image.'
fi
# The installer asks this before it offers NixOS on a stable image.
[[ ${1:-} != available ]] || exit 0

[[ ${RYOKU_VARIANT:-} == nixos && ${RYOKU_ONLINE:-} == 1 && ${RYOKU_UNIVERSAL:-} == 1 ]] ||
  fail 'Use the universal online installer.'
case ${RYOKU_KERNEL:-} in default|latest|zen) ;; *) fail 'Select a supported NixOS kernel.' ;; esac
[[ ${RYOKU_DISK_STRATEGY:-} == whole && ${RYOKU_DISK:-} == /dev/* &&
   ${RYOKU_WIPE_CONFIRMED:-} == 1 && ${RYOKU_CONFIRM_DISK:-} == "$RYOKU_DISK" ]] ||
  fail 'NixOS erases the whole disk. Type the exact device path to confirm.'
[[ ${RYOKU_ENCRYPT:-0} == 0 && -z ${RYOKU_LUKS_PASSPHRASE:-} &&
   ${RYOKU_ROOT_MODE:-locked} == locked && -z ${RYOKU_EXTRA_USERS_FILE:-} ]] ||
  fail 'This NixOS installer supports one administrator and an unencrypted whole disk.'
[[ -z ${RYOKU_XKB_VARIANT:-} ]] || fail 'Choose a base keyboard layout for NixOS.'

printf 'Ryoku-on-NixOS %s, tested %(%F)T.\n' "${pin[1]:0:12}" "${pin[0]}"

source_ref=github:Ryoku-dev/Ryoku-on-NixOS/${pin[1]}
export RYOKU_INSTALL_NIXPKGS_SOURCE=github:NixOS/nixpkgs/${pin[2]}
# Pass the pinned source in the environment: the backend's --source would also
# become the branch flake.nix follows, in place of the track.
export RYOKU_INSTALL_SOURCE=$source_ref RYOKU_INSTALL_TARGET_SOURCE=$source_ref
export RYOKU_INSTALL_TARGET_TRACK=github:Ryoku-dev/Ryoku-on-NixOS/$track
export NIX_REMOTE=local
# The live Nix client can stall on multiplexed archive transfers. One file
# that does not arrive ends the install, so each gets ten tries, not five
export NIX_CONFIG=$'experimental-features = nix-command flakes\nmax-jobs = 1\ncores = 2\nhttp-connections = 3\nhttp2 = false\nstalled-download-timeout = 25\ndownload-attempts = 10'
unset RYOKU_INSTALL_TARGET_ROOT
hash=${RYOKU_PASSWORD_HASH:-}
unset RYOKU_PASSWORD_HASH
args=(--iso --yes
  --disk "$RYOKU_DISK" --confirm-disk "$RYOKU_CONFIRM_DISK" --filesystem btrfs
  --hostname "$RYOKU_HOSTNAME" --username "$RYOKU_USERNAME"
  --timezone "$RYOKU_TIMEZONE" --locale "$RYOKU_LOCALE"
  --keyboard "${RYOKU_XKB_LAYOUT:-us}" --kernel "$RYOKU_KERNEL" --gpu auto --firmware auto
  --compositor "$RYOKU_COMPOSITOR" --browser "$RYOKU_BROWSER"
  --shell "$RYOKU_LOGIN_SHELL" --apps "${RYOKU_NIX_APPS:-none}" --config-mode ryoku)
# The native installer checks device identity again before erasing. Cover
# the earlier interval while this live system downloads that installer.
disk_sequence() {
  local disk
  disk=$(readlink -e "$RYOKU_DISK") || return 1
  [[ -b $disk && $(lsblk -dnro TYPE "$disk") == disk ]] || return 1
  cat "/sys/class/block/${disk##*/}/diskseq"
}

if [[ -n ${RYOKU_DRYRUN:-} ]]; then
  args+=(--dry-run)
else
  [[ -n $hash ]] || fail 'The administrator needs a password.'
  sequence=$(disk_sequence) || fail 'Cannot identify the selected disk. Choose it again.'
  available=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
  # shellcheck source=installation/iso/online/nix-store.sh
  source "$RYOKU_REPO/installation/iso/online/nix-store.sh"
  # The store peaked at 5 GiB compressed, with 2 GiB kept back for the rest.
  if ((available >= 7 * 1024 * 1024)); then
    nix_store_open "$available"
  else
    # Less memory, such as 8 GB of RAM: the store goes on the disk.
    # shellcheck source=installation/iso/online/nix-disk.sh
    source "$RYOKU_REPO/installation/iso/online/nix-disk.sh"
    nix_disk_open "$available"
  fi
fi

echo 'Preparing the Ryoku NixOS installer from its pinned source.'
backend=$(nix build --no-link --no-write-lock-file --print-out-paths "$source_ref#ryoku-install-backend") ||
  fail 'Could not download the NixOS installer. Check the network and try again.'
[[ -x $backend/bin/ryoku-install-backend ]] || fail 'Missing NixOS installation tools.'
if [[ -z ${RYOKU_DRYRUN:-} ]]; then
  [[ -n $sequence && $(disk_sequence) == "$sequence" ]] || fail 'The disk changed while downloading. Select it again.'
  [[ -z ${nix_disk:-} ]] || nix_disk_args "$backend/bin/ryoku-install-backend"
fi
RYOKU_INSTALL_PASSWORD_HASH=$hash "$backend/bin/ryoku-install-backend" "${args[@]}" 2>&1 |
  sed -u -e 's/^@@RYOKU_STEP configuration$/@@RYOKU_STEP mount/' \
    -e 's/^@@RYOKU_STEP install$/@@RYOKU_STEP pacstrap/' \
    -e 's/^@@RYOKU_STEP finalize$/@@RYOKU_STEP bootloader/' -e "${nix_hold_done:-}"
[[ -z ${nix_disk:-} ]] || nix_disk_finish
# The native dry run prints a human summary without the completion event.
if [[ -n ${RYOKU_DRYRUN:-} ]]; then
  echo '@@RYOKU_DONE'
fi
