#!/usr/bin/env bash
# Universal media boot Arch. Only the selected target determines the package
# order, desktop, kernel and subsequent update source.
declare -a RYOKU_ARCH_KERNEL_PACKAGES=()

ryoku_universal_target() {
  local package csv
  local -a packages=()
  [[ ${RYOKU_VARIANT:-} == plain || ${RYOKU_VARIANT:-} == cachyos ]] ||
    die 'Choose Arch or CachyOS before starting this installer.'
  [[ ${RYOKU_UNIVERSAL:-0} == 1 ]] || return 0
  [[ ${RYOKU_ONLINE:-} == 1 ]] || die 'The universal installer requires an online installation.'
  [[ -z ${RYOKU_PACMAN_CONF:-} ]] || die 'The universal installer needs its own target-specific pacman configuration.'
  case "$RYOKU_VARIANT:${RYOKU_KERNEL:-}" in
    plain:linux | plain:linux-cachyos) ;;
    cachyos:linux-cachyos)
      [[ ${RYOKU_CACHYOS_LAYER:-0} == 0 ]] ||
        die 'The Arch gaming layer cannot be applied to a full CachyOS install.'
      for package in linux-cachyos linux-cachyos-headers linux-cachyos-lts linux-cachyos-lts-headers \
        cachyos-keyring cachyos-mirrorlist cachyos-v3-mirrorlist cachyos-v4-mirrorlist cachyos-hooks; do
        if ryoku_drop_pkg "$package"; then
          die 'Cannot exclude %s from the selected CachyOS installation.' "$package"
        fi
      done
      return 0 ;;
    *) die 'Unsupported kernel %s for %s.' "${RYOKU_KERNEL:-unset}" "$RYOKU_VARIANT" ;;
  esac

  # Stock Linux remains the rescue entry on Arch even when the CachyOS
  # kernel is preferred. The gaming bundle is a separate opt-in.
  if [[ ${RYOKU_CACHYOS_LAYER:-0} == 1 ]]; then
    csv=$(ryoku_cachyos_layer_packages) || die 'The CachyOS gaming package list is missing.'
    IFS=, read -ra packages <<<"$csv"
  elif [[ $RYOKU_KERNEL == linux-cachyos ]]; then
    packages=(linux-cachyos linux-cachyos-headers)
  fi
  if (( ${#packages[@]} )); then
    RYOKU_ARCH_KERNEL_PACKAGES=(cachyos-keyring cachyos-mirrorlist "${packages[@]}")
  fi
  for package in linux linux-headers "${RYOKU_ARCH_KERNEL_PACKAGES[@]}"; do
    if ryoku_drop_pkg "$package"; then
      die 'Cannot exclude %s from the selected Arch installation.' "$package"
    fi
  done
}

# Arch must stay ahead of CachyOS both during pacstrap and after first boot.
ryoku_arch_kernel_repo() {
  local conf=$1 list=$2
  if [[ -z ${RYOKU_DRYRUN:-} ]] && grep -qxF '[cachyos]' "$conf"; then
    die 'Unexpected CachyOS repository in the Arch configuration at %s.' "$conf"
  fi
  printf '\n[cachyos]\nInclude = %s\n' "$list" | append_file "$conf"
}

# Resolve against an empty local package database. The live Arch installation
# would otherwise satisfy dependencies that are absent on the new machine.
ryoku_universal_resolve() (
  local db resolved desktop core override=
  db=$(mktemp -d) || die 'No temporary space for the package check.'
  trap 'rm -rf -- "$db"' EXIT
  # Pacman's unprivileged downloader needs traversal to its own sync directory.
  chmod 0711 "$db" || die 'Cannot prepare the temporary package database.'
  mkdir -m 0711 "$db/sync" || die 'Cannot prepare the temporary sync directory.'
  local -a pm=(pacman --config "$RYOKU_PACMAN_CONF" --dbpath "$db" --noconfirm --noprogressbar)
  "${pm[@]}" -Sy >&2 || die 'Cannot sync the selected package repositories. Check the network and signing keys.'
  # name, version, size, URL; the last two feed ryoku_universal_prefetch
  pm+=(-Sp --print-format '%n %v %s %l')
  if ! resolved=$("${pm[@]}" "$@" 2>&1); then
    # The headers sometimes need a newer pahole than Arch serves. Only
    # qualify that package if pacman rejects the Arch-first transaction.
    if [[ -n ${RYOKU_ARCH_KERNEL_PACKAGES[0]:-} && $resolved == *pahole* && $resolved == *linux-cachyos-headers* ]]; then
      override=cachyos/pahole
      resolved=$("${pm[@]}" "$@" "$override" 2>&1) || die 'Cannot resolve the selected kernel packages: %s' "$resolved"
    else
      die 'The selected packages cannot be installed together: %s' "$resolved"
    fi
  fi
  printf '%s\n' "$resolved" >"$RYOKU_PREFETCH_LIST" 2>/dev/null || true
  # the names pacstrap installs; ryoku_universal_prefetch fetches them first.
  # base is the caller's (ryoku_universal_preflight) array.
  "${pm[@]}" "${base[@]}" ${override:+"$override"} 2>/dev/null |
    awk '{print $1}' >"$RYOKU_PREFETCH_LIST.base" 2>/dev/null || true
  desktop=$(awk '$1=="ryoku-desktop" {print $2; exit}' <<<"$resolved")
  desktop=${desktop#*:}
  core=$(<"$RYOKU_REPO/VERSION")
  [[ -n $desktop && ${desktop%%.*} == "${core%%.*}" ]] ||
    die 'The selected repository does not provide a matching Ryoku %s desktop.' "$core"
  printf '%s' "$override"
)

RYOKU_PREFETCH_LIST=${RYOKU_PREFETCH_LIST:-/run/ryoku-prefetch.list}

# ryoku_universal_prefetch PART: ryoget fetches the resolved packages of 8 MiB or
# more, several connections at a time, into the target's pacman cache. PART base
# is what pacstrap installs, fetched before it; PART desktop is the rest, fetched
# in the background while pacstrap unpacks (ryoku_universal_prefetch_start).
# pacman still checks each signature and fetches what ryoget missed, so this is
# best effort and never fails the install.
ryoku_universal_prefetch() {
  local part=${1:-base}
  command -v ryoget >/dev/null 2>&1 && command -v jq >/dev/null 2>&1 || return 0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'DRYRUN: ryoget fetches the %s packages of 8 MiB or more into /mnt/var/cache/pacman/pkg' "$part"
    return 0
  fi
  [[ -s $RYOKU_PREFETCH_LIST && -f $RYOKU_PREFETCH_LIST.base ]] || return 0
  local root=${RYOKU_PREFETCH_ROOT:-/mnt} home=${RYOKU_PREFETCH_HOME:-/run/ryoku-ryoget}-$part
  local stage=$root/var/cache/pacman/ryoget-$part cache=$root/var/cache/pacman/pkg
  local -a urls=()
  # FILENAME, not NR==FNR: an empty base list would read as the main list
  mapfile -t urls < <(awk -v want="$part" '
    FILENAME == ARGV[1] { base[$1]; next }
    (($1 in base) ? "base" : "desktop") == want && $3 >= 8388608 && $4 ~ /^https?:\/\// { print $4 }
  ' "$RYOKU_PREFETCH_LIST.base" "$RYOKU_PREFETCH_LIST")
  ((${#urls[@]})) || return 0
  mkdir -p "$home/config/ryoku" "$stage" "$cache" || return 0
  printf '{"dir":"%s","maxActive":8,"connections":8,"minSplitMiB":4,"seed":false,"dht":false,"notify":false,"resumeOnStart":false,"ytdlpFallback":false,"sortByType":false}\n' \
    "$stage" >"$home/config/ryoku/downloads.json"
  log 'ryoget: fetching %d large %s packages' "${#urls[@]}" "$part"
  (
    export HOME=$home XDG_RUNTIME_DIR=$home XDG_CONFIG_HOME=$home/config XDG_STATE_HOME=$home/state
    ryoget serve >/dev/null 2>&1 &
    local daemon=$! _
    # || true: a failed kill (the daemon never started) would become the exit code
    trap 'kill "$daemon" 2>/dev/null || true' EXIT
    for _ in {1..50}; do [[ -S $home/ryoget.sock ]] && break; sleep 0.1; done
    printf '%s\n' "${urls[@]}" | ryoget add - --dir "$stage" >/dev/null || exit 0
    # stop when nothing is left to fetch, after a minute without progress, or
    # when the installer itself has exited ($$ is the installer, even here)
    local json got=0 last=-1 stalled=$SECONDS
    while json=$(ryoget list --json 2>/dev/null); do
      kill -0 "$$" 2>/dev/null || exit 0
      jq -e 'any(.[]; .state == "queued" or .state == "resolving" or .state == "active")' \
        <<<"$json" >/dev/null || break
      got=$(jq '[.[].done] | add // 0' <<<"$json")
      ((got == last)) || { last=$got; stalled=$SECONDS; }
      ((SECONDS - stalled < 60)) || { log 'ryoget: stalled; pacman fetches the rest'; break; }
      sleep 1
    done
    # pacman looks packages up by file name, so file each one under its URL's name
    jq -r '.[] | select(.state == "done") | [.path, (.url | split("/") | last)] | @tsv' <<<"$json" |
      while IFS=$'\t' read -r path name; do mv -f -- "$path" "$cache/$name"; done
  )
  log 'ryoget: %s packages ready in the cache' "$(find "$cache" -maxdepth 1 -name '*.pkg.tar.*' | wc -l)"
  rm -rf --one-file-system -- "${stage:?}" "${home:?}"
}

# The desktop set downloads while pacstrap unpacks the base, so its download no
# longer waits in line. ryoku_universal_prefetch_wait joins it before the deploy.
RYOKU_PREFETCH_PID=
ryoku_universal_prefetch_start() {
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then ryoku_universal_prefetch desktop; return 0; fi
  ryoku_universal_prefetch desktop &
  RYOKU_PREFETCH_PID=$!
}
ryoku_universal_prefetch_wait() {
  [[ -n $RYOKU_PREFETCH_PID ]] || return 0
  wait "$RYOKU_PREFETCH_PID" || true
  RYOKU_PREFETCH_PID=
}

# The online Arch install unpacks the same prebuilt system the offline ISO
# carries, from parts matching a list the release key signs (ryoku-image-fetch);
# pacstrap -u then brings it current. With no list, network or room it installs
# package by package as before. An explicit RYOKU_IMAGE_BASE (the VM test) must work.
ryoku_universal_image() {
  [[ ${RYOKU_UNIVERSAL:-0} == 1 && $RYOKU_VARIANT == plain ]] || return 0
  local fetch=${RYOKU_IMAGE_FETCH:-ryoku-image-fetch} ram=${RYOKU_IMAGE_RAM:-/run/ryoku-image}
  local dir=/mnt/var/cache/ryoku-image
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'DRYRUN: would unpack the prebuilt system from the signed image list'
    return 0
  fi
  command -v "$fetch" >/dev/null || return 0
  # the boot-time download (ryoku-image-fetch.service) used memory when it had
  # room; the fetch waits for it. Otherwise download onto the new disk.
  if mountpoint -q "$ram"; then dir=$ram; else ryoku_universal_image_drop "$ram"; fi
  if ! "$fetch" "$dir"; then
    ryoku_universal_image_drop "$dir"
    [[ -z ${RYOKU_IMAGE_BASE:-} ]] || die 'online install: the prebuilt system at %s did not download.' "$RYOKU_IMAGE_BASE"
    log 'online: no prebuilt system; installing package by package'
    return 0
  fi
  log 'online: unpacking the prebuilt system'
  ryoku_image_unpack "$dir" /mnt ||
    die 'online install: the prebuilt system did not unpack. Check the disk and run the installer again.'
  systemd-machine-id-setup --root=/mnt >/dev/null || die 'online install: could not write a machine id.'
  # shellcheck disable=SC2034  # read by lib/pacstrap.sh and ryoku-install
  RYOKU_IMAGE_USED=1
  ryoku_universal_image_drop "$dir"
}
ryoku_universal_image_drop() {
  systemctl stop ryoku-image-fetch.service 2>/dev/null || true
  umount -q -- "$1" 2>/dev/null || true
  rm -rf --one-file-system -- "${1:?}" "$1.lock"
}

ryoku_universal_preflight() {
  local list=${RYOKU_CACHYOS_MIRRORLIST:-/etc/pacman.d/cachyos-mirrorlist}
  local -a base=() desktop=()
  if [[ $RYOKU_VARIANT == cachyos || -n ${RYOKU_ARCH_KERNEL_PACKAGES[0]:-} ]]; then
    if [[ -z ${RYOKU_DRYRUN:-} ]]; then
      [[ -s $list ]] || die 'Missing CachyOS mirror list at %s. Check the installer image.' "$list"
      if [[ ${RYOKU_CACHYOS_LAYER:-0} == 1 && -z $(ryoku_cachyos_cpu_level) ]]; then
        die 'The optional Arch gaming layer needs an x86-64-v3 CPU.'
      fi
    fi
    run pacman-key --populate cachyos || die 'The installer cannot trust the CachyOS signing key.'
  fi
  ryoku_online_prepare
  ryoku_rank_mirrors
  ryoku_pacstrap_packages base
  ryoku_desktop_packages desktop preflight
  log 'Checking the %s installation with kernel %s before partitioning.' "$RYOKU_VARIANT" "$RYOKU_KERNEL"
  if [[ -z ${RYOKU_DRYRUN:-} ]]; then
    local override
    override=$(ryoku_universal_resolve "${base[@]}" "${desktop[@]}") || return 1
    if [[ -n $override ]]; then
      log 'Using %s to satisfy the selected kernel headers.' "$override"
      RYOKU_ARCH_KERNEL_PACKAGES+=("$override")
    fi
  fi
}
