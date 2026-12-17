#!/usr/bin/env bash
# Install the common system once, when the ISO is built, and ship it as parts of
# one image. The installer unpacks them in parallel instead of installing about
# a thousand packages one by one; pacstrap then adds only what the machine needs
# on top (drivers, microcode, a choice other than the default). The package
# files the image holds leave the [offline] repo, so the ISO does not carry them
# twice; their index entries stay, so pacman --needed still knows them
# (installation/backend/lib/offline.sh).
#
# usage: offline-image.sh <REPO_ROOT> <OFFLINE_REPO_DIR> [OUT_DIR]   (root: pacstrap)
# writes OUT_DIR/image/{0..8}.tar.zst and OUT_DIR/image.files (the package files
# it replaced); OUT_DIR defaults to the repo's parent. The ISO stores offline/
# uncompressed (profiledef.sh), so zstd compresses here.
#        offline-image.sh <REPO_ROOT> <PACMAN_CONF> <OUT_DIR>
# builds the same image from network repositories, for the online installer
# (ryoku-image-fetch); nothing is pruned.
set -euo pipefail
export LC_ALL=C # sort and join must agree

REPO_ROOT=$1
REPO=$2
OUT=${3:-${REPO%/}/..}
conf=$REPO
PARTS=8
log() { printf '\033[1;36moffline-image:\033[0m %s\n' "$*"; }
die() { printf 'offline-image: error: %s\n' "$*" >&2; exit 1; }
[[ $EUID -eq 0 ]] || die "needs root to run pacstrap"
[[ -f $conf || -s $REPO/offline.db ]] || die "no offline repo or pacman.conf at $REPO"

work=$(mktemp -d "${RYOKU_IMAGE_WORK:-/var/tmp}/ryoku-image.XXXXXX")
root=$work/root
cleanup() {
  umount -R "$root" 2>/dev/null || true
  rm -rf --one-file-system -- "${work:?}"
}
trap cleanup EXIT

# Everything a fresh install gets with the installer's defaults. The desktop
# names mirror ryoku_desktop_packages (lib/deploy.sh) with Hyprland, the default
# compositor; tests/offline-image.sh keeps the two in step. The choices a user
# did not take (Chromium, Zsh, Dolphin...) stay out and install only when picked.
drops=$(RYOKU_REPO=$REPO_ROOT bash -c '
  set -euo pipefail
  source "$1/installation/backend/lib/common.sh"
  source "$1/installation/backend/lib/choices.sh"
  ryoku_choice_apply_fresh Arch >/dev/null
  printf %s "$RYOKU_DROP_PACKAGES"' _ "$REPO_ROOT") || die "cannot read the installer's default choices"
mapfile -t pkgs < <(grep -hvE '^[[:space:]]*(#|$)' "$REPO_ROOT"/system/packages/{base,dev}.packages |
  grep -vxF -f <(tr , '\n' <<<"$drops"))
pkgs+=(ryoku-keyring ryoku-desktop ryoku-desktop-hyprland ryotunes ryoport ryoni)

[[ -f $conf ]] || { conf=$work/pacman.conf; cat >"$conf"; } <<EOF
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

log "installing ${#pkgs[@]} packages into the image (left out: $drops)"
mkdir -m 0755 "$root"
pacstrap -C "$conf" -c -G -M "$root" --noconfirm --hookdir "$work/hooks" "${pkgs[@]}"

# /boot is the ESP on the target, which keeps no owners or modes
[[ ! -d $root/boot || -z $(ls -A "$root/boot") ]] || die "the image put files in /boot: $(ls -A "$root/boot")"
# per machine: the installer makes a fresh keyring and machine id
rm -rf --one-file-system -- "$root/etc/pacman.d/gnupg"
rm -f -- "$root/etc/machine-id" "$root"/var/lib/pacman/sync/* "$root"/var/cache/pacman/pkg/*

pacman --config "$conf" --root "$root" --dbpath "$root/var/lib/pacman" -Q 2>/dev/null | sort >"$work/installed"
# the repo files the image now holds, at the version it holds them
offline=0
if [[ $conf != "$REPO" ]]; then
  offline=1
  bsdtar -xOf "$REPO/offline.db" '*/desc' | awk '
    /^%FILENAME%$/ { getline file }
    /^%NAME%$/ { getline name }
    /^%VERSION%$/ { getline version; print name, version, file }
  ' | sort >"$work/repo"
  join -o 1.2 <(awk '{print $1 "@" $2, $3}' "$work/repo" | sort) \
    <(awk '{print $1 "@" $2}' "$work/installed" | sort) >"$OUT/image.files"
fi

# Part 0 holds every directory, link and hard-linked file and unpacks first; the
# other parts split the plain files by size and unpack side by side.
log "writing image/ in $((PARTS + 1)) parts"
rm -rf -- "${OUT:?}/image"
mkdir -p "$OUT/image" "$work/lists"
(
  cd "$root"
  find . -path ./boot -prune -o ! \( -type f -links 1 \) -print >"$work/lists/0"
  find . -path ./boot -prune -o -type f -links 1 -printf '%s\t%p\n' | sort -t$'\t' -k1,1nr |
    awk -F'\t' -v n="$PARTS" -v dir="$work/lists" '
      { b = 1; for (i = 2; i <= n; i++) if (t[i] < t[b]) b = i; t[b] += $1; print $2 > (dir "/" b) }'
)
for list in "$work"/lists/*; do
  # --long finds the same bytes across packages; 128 MiB window, zstd's default limit
  bsdtar --acls --xattrs --fflags --numeric-owner --no-recursion -cf - -C "$root" -T "$list" |
    zstd -q -T0 -17 --long=27 -o "$OUT/image/${list##*/}.tar.zst"
done
log "image/ holds $(wc -l <"$work/installed") packages, $(du -sh "$OUT/image" | cut -f1)"
((offline)) || exit 0
while IFS= read -r f; do rm -f -- "$REPO/$f" "$REPO/$f.sig"; done <"$OUT/image.files"
log "$(wc -l <"$OUT/image.files") package files left the repo"
