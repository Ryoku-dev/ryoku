#!/usr/bin/env bash
# shellcheck shell=bash
# Fully-offline install. The ISO bakes the entire package closure (base + all
# hardware + dev + CachyOS + the Ryoku desktop set) into a single [offline]
# file:// repo (installation/iso/offline-repo.sh), so pacstrap and the in-chroot
# driver step install from local disk with no network at all. Active only when
# RYOKU_ONLINE != 1 AND RYOKU_OFFLINE_REPO points at a baked repo that has a
# synced db; otherwise the online path in pacstrap.sh / deploy.sh runs unchanged.
#
# The base lays first; the desktop set, the GPU drivers and the AUR toolset then
# install as separate in-chroot transactions from the same repo, so one bad
# desktop package cannot take the base system down with it.

: "${RYOKU_OFFLINE_REPO:=}"
RYOKU_OFFLINE_REPO_NAME=offline

# Pacman opens offline.db itself. A .sig or .tar.zst without the symlink
# cannot substitute for it.
ryoku_offline_active() {
  [[ ${RYOKU_ONLINE:-1} != 1 ]] || return 1
  [[ -n $RYOKU_OFFLINE_REPO && -d $RYOKU_OFFLINE_REPO ]] || return 1
  local index=$RYOKU_OFFLINE_REPO/$RYOKU_OFFLINE_REPO_NAME.db
  [[ -f $index && -s $index ]]
}

# Check the compressed sizes recorded by repo-add without reading gigabytes
# of packages. The live filesystem check covers same-size corruption.
# A file the prebuilt image replaced (image.files) is meant to be missing.
ryoku_offline_sizes() {
  bsdtar -xOf "$RYOKU_OFFLINE_REPO/$RYOKU_OFFLINE_REPO_NAME.db" '*/desc' |
    awk -v covered="${RYOKU_OFFLINE_REPO%/*}/image.files" '
      BEGIN { while ((getline line < covered) > 0) inimage[line] }
      NR == FNR { sizes[$1]=$2; next }
      /^%FILENAME%$/ { getline file; entries++ }
      /^%CSIZE%$/ {
        getline size
        if (file in inimage) { checked++; file=""; next }
        if (!file || !size || sizes[file] != size) exit 1
        checked++
        file=""
      }
      END { if (!checked || checked != entries) exit 1 }
    ' <(find "$RYOKU_OFFLINE_REPO" -maxdepth 1 -type f -printf '%f %s\n') -
}

# ryoku_offline_verify: an offline install must have a repo it can actually
# install from. RYOKU_ONLINE=0 with no usable baked repo used to sail through
# preflight and only fail at pacstrap -- after the disk was already wiped --
# because every network step politely skips itself when offline and pacstrap then
# reached for a mirror that is not there. Fail here instead, before the disk is
# touched, and say which half is missing.
ryoku_offline_verify() {
  [[ ${RYOKU_ONLINE:-1} != 1 ]] || return 0
  if [[ -z $RYOKU_OFFLINE_REPO ]]; then
    die "this is an offline install (RYOKU_ONLINE=0) but RYOKU_OFFLINE_REPO is unset, so there is nothing to install from. Boot an ISO that bakes the offline repo, or connect to a network and install online."
  fi
  if [[ ! -d $RYOKU_OFFLINE_REPO ]]; then
    die 'offline install: the baked package repo is missing at %s. This image is incomplete; connect to a network to install online, or re-download the ISO.' "$RYOKU_OFFLINE_REPO"
  fi
  ryoku_offline_active ||
    die 'offline install: %s has no %s.db or it is empty. This image is incomplete. Check the USB or download the ISO again.' "$RYOKU_OFFLINE_REPO" "$RYOKU_OFFLINE_REPO_NAME"
  local file
  for file in "$RYOKU_OFFLINE_REPO"/*.pkg.tar.{zst,xz}; do
    [[ -f $file && -s $file ]] || continue
    [[ -n ${RYOKU_DRYRUN:-} ]] || ryoku_offline_sizes ||
      die 'The offline package index is unreadable or a package is missing or truncated. Check the USB before installing.'
    return 0
  done
  die 'The offline repository contains no usable package archives. Check the USB before installing.'
}

# ryoku_offline_prepare: write the pacstrap-time pacman.conf pointing [offline]
# at the baked repo and export RYOKU_PACMAN_CONF so lib/pacstrap.sh passes
# `pacstrap -C` (and -c, so pacstrap keeps the CacheDir lines). TrustAll: the packages were vetted over TLS at ISO-build time
# and re-verified against real keyrings on the target's first online -Syu.
ryoku_offline_prepare() {
  ryoku_offline_active || return 0
  local conf=${RYOKU_PACMAN_CONF:-/tmp/ryoku-offline-pacman.conf}
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'offline: would write %s ([offline] -> file://%s, TrustAll) and pacstrap from it' "$conf" "$RYOKU_OFFLINE_REPO"
    export RYOKU_PACMAN_CONF=$conf
    return 0
  fi
  cat >"$conf" <<EOF
[options]
Architecture = x86_64 x86_64_v3
HoldPkg = pacman glibc
ParallelDownloads = 5
SigLevel = Never
LocalFileSigLevel = Never
# Read packages where they lie on the image: pacman otherwise copies every
# file:// package into the target's cache, gigabytes written and left behind.
CacheDir = $RYOKU_OFFLINE_REPO/
CacheDir = /mnt/var/cache/pacman/pkg/

[$RYOKU_OFFLINE_REPO_NAME]
SigLevel = Never
Server = file://$RYOKU_OFFLINE_REPO
EOF
  export RYOKU_PACMAN_CONF=$conf
  log 'offline: pacstrap installs from the baked [offline] repo at %s' "$RYOKU_OFFLINE_REPO"
}

# The offline ISO can carry the common system prebuilt (installation/iso/
# offline-image.sh). Unpacking it replaces installing about a thousand packages;
# pacstrap --needed then adds only what this machine needs on top.
RYOKU_OFFLINE_IMAGE_USED=0
ryoku_offline_image() {
  ryoku_offline_active || return 0
  local image=${RYOKU_OFFLINE_REPO%/*}/image
  [[ -f $image/0.tar.zst ]] || return 0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'offline: would unpack the prebuilt system %s into /mnt' "$image"
    return 0
  fi
  # the live ISO's read-ahead (ryoku-image-warm) has done its part; free the disk
  systemctl stop ryoku-image-warm.service 2>/dev/null || true
  log 'offline: unpacking the prebuilt system'
  ryoku_image_unpack "$image" /mnt ||
    die 'offline install: the prebuilt system on the ISO did not unpack. Check the USB or download the ISO again.'
  # the image leaves these out: every machine gets its own
  systemd-machine-id-setup --root=/mnt >/dev/null || die 'offline install: could not write a machine id.'
  RYOKU_OFFLINE_IMAGE_USED=1
}

# ryoku_image_unpack DIR TARGET: part 0 (directories, links, hard-linked files)
# first, then the other parts side by side, each through its own zstd and bsdtar.
ryoku_image_unpack() {
  local dir=$1 target=$2
  zstd -dcq -- "$dir/0.tar.zst" | bsdtar -xpf - -C "$target" --numeric-owner || return 1
  find "$dir" -maxdepth 1 -name '[1-9]*.tar.zst' -print0 |
    xargs -0 -r -n1 -P "$(nproc)" bash -c \
      'set -o pipefail; zstd -dcq -- "$1" | bsdtar -xpf - -C "$0" --numeric-owner' "$target"
}

# After pacstrap: fill the keyring pacstrap -K created (the keyring packages came
# with the image, so their install scripts never ran here), and take out the
# image's apps the user deselected, unless something else needs them. Neither
# needs a repository, so pacman reads no config.
ryoku_offline_image_finish() {
  ((RYOKU_OFFLINE_IMAGE_USED)) || return 0
  arch-chroot /mnt pacman-key --populate >/dev/null ||
    die 'offline install: could not load the package signing keys into the new system.'
  local -a drop=() unneeded=()
  local p
  IFS=, read -ra drop <<<"${RYOKU_DROP_PACKAGES:-}"
  ((${#drop[@]})) || return 0
  mapfile -t unneeded < <(arch-chroot /mnt pacman --config /dev/null -Qqt)
  local -a remove=()
  for p in "${drop[@]}"; do
    [[ " ${unneeded[*]} " == *" $p "* ]] && remove+=("$p")
  done
  ((${#remove[@]})) || return 0
  log 'offline: removing the deselected apps: %s' "${remove[*]}"
  arch-chroot /mnt pacman --config /dev/null -Rns --noconfirm "${remove[@]}" ||
    log 'offline: warning, could not remove %s; they stay installed' "${remove[*]}"
}

# ryoku_offline_pacstrap_extra: a no-op hook, kept so lib/pacstrap.sh's call site
# needs no change. The desktop set used to be folded into the offline pacstrap
# here, but that put the whole desktop (its umbrella pulls ~everything, including
# large packages) into the base transaction: one corrupt or
# conflicting desktop package then aborted the entire pacstrap as "could not lay
# the base system", bricking the install. The desktop now installs as a SEPARATE
# chroot transaction from the same [offline] repo (lib/deploy.sh), so the base
# always lays and a desktop-package failure is isolated and recoverable. omarchy
# stages its install the same way: a base set first, then the rest.
ryoku_offline_pacstrap_extra() {
  return 0
}

# The config every in-chroot offline transaction runs with, path inside the
# target. It registers [offline] and nothing else: pacman fails a transaction
# outright ("could not find database") when ANY registered repo has no synced db,
# and in a fresh target core/extra/multilib, the CachyOS repos and [ryoku] are all
# registered and unsynced.
RYOKU_OFFLINE_CHROOT_CONF=/etc/pacman.d/ryoku-offline.conf

# ryoku_offline_pacman ARGS...: pacman in the target, restricted to the baked
# repo. Every offline in-chroot install goes through this. stdin closed, like
# run(): nothing here may wait on an answer.
ryoku_offline_pacman() {
  arch-chroot /mnt pacman --config "$RYOKU_OFFLINE_CHROOT_CONF" "$@" </dev/null
}

# ryoku_offline_chroot_on: make the baked repo resolvable INSIDE the target chroot
# so the desktop set, the GPU driver step and the AUR toolset can install offline.
# bind the repo into /mnt at the same path (so file:// resolves), write the
# [offline]-only config, and add an [offline] stanza to the target pacman.conf too
# (for anything that shells out to plain pacman). best-effort: a bind failure must
# not abort an install whose drivers are already present (e.g. a VM).
ryoku_offline_chroot_on() {
  ryoku_offline_active || return 0
  local conf=/mnt/etc/pacman.conf
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'offline: would bind %s into the chroot, write the [offline]-only %s, and add [offline] to %s' "$RYOKU_OFFLINE_REPO" "$RYOKU_OFFLINE_CHROOT_CONF" "$conf"
    return 0
  fi
  run mkdir -p "/mnt$RYOKU_OFFLINE_REPO"
  if ! mountpoint -q "/mnt$RYOKU_OFFLINE_REPO" 2>/dev/null; then
    mount --bind "$RYOKU_OFFLINE_REPO" "/mnt$RYOKU_OFFLINE_REPO" \
      || log "offline: warning, could not bind the offline repo into the chroot (driver installs will be skipped)"
  fi
  ryoku_offline_chroot_conf
  grep -q '^\[offline\]' "$conf" 2>/dev/null && return 0
  append_file "$conf" <<EOF

[offline]
SigLevel = Never
Server = file://$RYOKU_OFFLINE_REPO
EOF
}

# chroot_conf: DBPath stays at its default, so this shares the db pacstrap
# synced, and the cache is the bound repo itself. x86_64_v3 is for the
# CachyOS variant's v3 builds.
ryoku_offline_chroot_conf() {
  write_file "/mnt$RYOKU_OFFLINE_CHROOT_CONF" <<EOF
# Ryoku installer, offline install window only. Removed when it closes.
[options]
Architecture = x86_64 x86_64_v3
HoldPkg = pacman glibc
ParallelDownloads = 5
SigLevel = Never
LocalFileSigLevel = Never
# Read packages where they lie on the image: pacman otherwise copies every
# file:// package into the target's cache, gigabytes written and left behind.
CacheDir = $RYOKU_OFFLINE_REPO/
CacheDir = /var/cache/pacman/pkg/

[$RYOKU_OFFLINE_REPO_NAME]
SigLevel = Never
Server = file://$RYOKU_OFFLINE_REPO
EOF
}

# ryoku_offline_chroot_off: undo ryoku_offline_chroot_on before the install ends,
# so the installed system's pacman.conf carries only the real (http) repos and
# no dangling file:// [offline] that a later `pacman -Syu` would choke on. drop
# the synced offline db too. idempotent; safe from the failure trap.
ryoku_offline_chroot_off() {
  ryoku_offline_active || return 0
  [[ -n ${RYOKU_DRYRUN:-} ]] && { log 'offline: would strip [offline] from the target pacman.conf, drop %s, and unmount the bound repo' "$RYOKU_OFFLINE_CHROOT_CONF"; return 0; }
  rm -f "/mnt$RYOKU_OFFLINE_CHROOT_CONF" 2>/dev/null || true
  local conf=/mnt/etc/pacman.conf
  if [[ -f $conf ]]; then
    # delete the [offline] stanza: the header line and its two directive lines.
    sed -i '/^\[offline\]$/,/^Server = file:\/\//d' "$conf" 2>/dev/null || true
    # tidy a stray blank line the delete can leave at EOF.
    sed -i -e :a -e '/^\n*$/{$d;N;ba}' "$conf" 2>/dev/null || true
  fi
  rm -f /mnt/var/lib/pacman/sync/"$RYOKU_OFFLINE_REPO_NAME".db* 2>/dev/null || true
  if mountpoint -q "/mnt$RYOKU_OFFLINE_REPO" 2>/dev/null; then
    umount "/mnt$RYOKU_OFFLINE_REPO" 2>/dev/null || umount -l "/mnt$RYOKU_OFFLINE_REPO" 2>/dev/null || true
  fi
  rmdir "/mnt$RYOKU_OFFLINE_REPO" 2>/dev/null || true
}

# ryoku_offline_aur: install the AUR toolset bundled into the baked [offline] repo
# (offline-repo.sh bake_aur_set). every ISO install is offline, so this is the only
# place the AUR set an online install builds actually lands. runs inside the
# [offline] window (repo bound + db synced by pacstrap), best-effort: a tool that
# did not bake is filtered out (one unknown name would abort the whole -S batch),
# and a failed install (e.g. a DKMS module) warns instead of aborting the install.
ryoku_offline_aur() {
  ryoku_offline_active || return 0
  local aur_file="$RYOKU_REPO/system/packages/aur.packages"
  [[ -f $aur_file ]] || return 0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log "DRYRUN: install the bundled AUR toolset from the baked [offline] repo (best-effort)"
    return 0
  fi
  local -a want=() have=()
  mapfile -t want < <(ryoku_drop_from < <(grep -vE '^[[:space:]]*(#|$)' "$aur_file"))
  (( ${#want[@]} )) || return 0
  local p
  for p in "${want[@]}"; do
    ryoku_offline_pacman -Sp "$p" >/dev/null 2>&1 && have+=("$p")
  done
  (( ${#have[@]} )) || { log "AUR: no bundled tools found in the offline repo (built best-effort at ISO time); skipping"; return 0; }
  log 'AUR: installing %d bundled tool(s) from the baked [offline] repo' "${#have[@]}"
  ryoku_offline_pacman -S --noconfirm --needed "${have[@]}" \
    || log "AUR: warning, some bundled tools did not install (e.g. a DKMS module); continuing"
  return 0
}
