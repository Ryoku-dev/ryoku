#!/usr/bin/env bash
# Install the common system once, when the ISO is built, and ship it as one tar.
# The installer unpacks it instead of installing about a thousand packages one
# by one, then pacstrap adds only what the machine needs on top (drivers,
# microcode, another compositor). The package files the tar holds leave the
# [offline] repo, so the ISO does not carry them twice; their index entries stay,
# so pacman --needed still knows them (installation/backend/lib/offline.sh).
#
# usage: offline-image.sh <REPO_ROOT> <OFFLINE_REPO_DIR>   (root: runs pacstrap)
# writes image.tar.zst and image.files (the package files it replaced) beside the
# repo. The ISO stores offline/ uncompressed (profiledef.sh), so zstd does it here.
set -euo pipefail
export LC_ALL=C # sort and join must agree

REPO_ROOT=$1
REPO=$2
OUT=${REPO%/}/..
log() { printf '\033[1;36moffline-image:\033[0m %s\n' "$*"; }
die() { printf 'offline-image: error: %s\n' "$*" >&2; exit 1; }
[[ $EUID -eq 0 ]] || die "needs root to run pacstrap"
[[ -s $REPO/offline.db ]] || die "no offline repo at $REPO"

work=$(mktemp -d "${RYOKU_IMAGE_WORK:-/var/tmp}/ryoku-image.XXXXXX")
root=$work/root
cleanup() {
  umount -R "$root" 2>/dev/null || true
  rm -rf --one-file-system -- "${work:?}"
}
trap cleanup EXIT

# Everything every install gets. The desktop names mirror ryoku_desktop_packages
# (lib/deploy.sh) with Hyprland, the default compositor; tests/offline-image.sh
# keeps the two in step.
mapfile -t pkgs < <(grep -hvE '^[[:space:]]*(#|$)' "$REPO_ROOT"/system/packages/{base,dev}.packages)
pkgs+=(ryoku-keyring ryoku-desktop ryoku-desktop-hyprland ryotunes ryoport ryoni)

cat >"$work/pacman.conf" <<EOF
[options]
Architecture = x86_64 x86_64_v3
SigLevel = Never
LocalFileSigLevel = Never
CacheDir = $REPO/

[offline]
SigLevel = Never
Server = file://$REPO
EOF

# the same hook masks the installer's pacstrap uses: no initramfs, no snapper
# shellcheck disable=SC2329  # called by the sourced library
run() { "$@"; }
# shellcheck source=../backend/lib/chroot.sh
source "$REPO_ROOT/installation/backend/lib/chroot.sh"
# shellcheck disable=SC2034  # read by ryoku_pacstrap_hookdir
RYOKU_PACSTRAP_HOOKDIR=$work/hooks
ryoku_pacstrap_hookdir

log "installing ${#pkgs[@]} packages into the image"
mkdir -m 0755 "$root"
pacstrap -C "$work/pacman.conf" -c -G -M "$root" --noconfirm --hookdir "$work/hooks" "${pkgs[@]}"

# /boot is the ESP on the target, which keeps no owners or modes
[[ ! -d $root/boot || -z $(ls -A "$root/boot") ]] || die "the image put files in /boot: $(ls -A "$root/boot")"
# per machine: the installer makes a fresh keyring and machine id
rm -rf --one-file-system -- "$root/etc/pacman.d/gnupg"
rm -f -- "$root/etc/machine-id" "$root"/var/lib/pacman/sync/* "$root"/var/cache/pacman/pkg/*

# the repo files the image now holds, at the version it holds them
bsdtar -xOf "$REPO/offline.db" '*/desc' | awk '
  /^%FILENAME%$/ { getline file }
  /^%NAME%$/ { getline name }
  /^%VERSION%$/ { getline version; print name, version, file }
' | sort >"$work/repo"
pacman --config "$work/pacman.conf" --root "$root" --dbpath "$root/var/lib/pacman" -Q | sort >"$work/installed"
join -o 1.2 <(awk '{print $1 "@" $2, $3}' "$work/repo" | sort) \
  <(awk '{print $1 "@" $2}' "$work/installed" | sort) >"$OUT/image.files"

log "writing image.tar.zst"
# --long finds the same files across packages; 128 MiB window, zstd's default limit
bsdtar --acls --xattrs --fflags --numeric-owner --exclude ./boot -cf - -C "$root" . |
  zstd -q -T0 -17 --long=27 -o "$OUT/image.tar.zst"
while IFS= read -r f; do rm -f -- "$REPO/$f" "$REPO/$f.sig"; done <"$OUT/image.files"
log "image.tar.zst holds $(wc -l <"$work/installed") packages; $(wc -l <"$OUT/image.files") package files left the repo"
