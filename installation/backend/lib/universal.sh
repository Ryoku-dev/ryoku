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
  pm+=(-Sp --print-format '%n %v')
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
  desktop=$(awk '$1=="ryoku-desktop" {print $2; exit}' <<<"$resolved")
  desktop=${desktop#*:}
  core=$(<"$RYOKU_REPO/VERSION")
  [[ -n $desktop && ${desktop%%.*} == "${core%%.*}" ]] ||
    die 'The selected repository does not provide a matching Ryoku %s desktop.' "$core"
  printf '%s' "$override"
)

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
