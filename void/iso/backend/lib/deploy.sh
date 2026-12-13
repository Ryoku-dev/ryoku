#!/usr/bin/env bash

void_plan_desktop() {
  local -a args=(--lane desktop --lane dev)
  local lane lanes resolved
  lanes=$(ryoku_profile_lanes) || die 'Could not select the Void hardware packages.'
  while IFS= read -r lane; do args+=(--lane "$lane"); done <<<"$lanes"
  local -a drop_args=()
  mapfile -t drop_args < <(ryoku_resolver_drop_args)
  args+=("${drop_args[@]}")

  # The desktop lane includes every published variant and its own portal.
  # Filter only this transaction so later compositor switches remain possible.
  local id pkg selected=${RYOKU_CHOICE_PACKAGES[compositor:$RYOKU_COMPOSITOR]}
  local -a variant_packages
  for id in "${RYOKU_COMPOSITOR_CHOICES[@]}"; do
    [[ $id != "$RYOKU_COMPOSITOR" ]] || continue
    IFS=, read -ra variant_packages <<<"${RYOKU_CHOICE_PACKAGES[compositor:$id]}"
    for pkg in "${variant_packages[@]}"; do
      [[ ,$selected, == *,"$pkg",* ]] || args+=(--drop "$pkg")
    done
  done

  local -a packages=()
  resolved=$(void_resolve "${args[@]}") || die 'Could not resolve the Void desktop packages.'
  mapfile -t packages <<<"$resolved"
  packages+=(ryoku-keyring ryoku-desktop "ryoku-desktop-$RYOKU_COMPOSITOR")
  local source target package
  local -a sources=(ryoport ryotunes ryomanager) file_sources=()
  local file_key="file-manager:$RYOKU_FILE_MANAGER"
  IFS=, read -ra file_sources <<<"${RYOKU_CHOICE_PACKAGES[$file_key]}"
  sources+=("${file_sources[@]}")
  for source in "${sources[@]}"; do
    ryoku_drop_pkg "$source" && continue
    target=${RYOKU_CHOICE_TARGET[$source]-}
    [[ -n $target && $target != - ]] \
      || die 'Void package translation is missing for selected package %s' "$source"
    [[ $target != @repo ]] || target=$source
    for package in $target; do packages+=("$package"); done
  done
  mapfile -t VOID_DESKTOP_PACKAGES < <(printf '%s\n' "${packages[@]}" | awk 'NF && !seen[$0]++')
}

void_desktop_install() {
  void_keep_uninstalled_packages VOID_DESKTOP_PACKAGES
  void_install_packages 'Ryoku desktop' "${VOID_DESKTOP_PACKAGES[@]}"
}

void_deploy_user() {
  local user=$RYOKU_USERNAME home=/mnt/home/$RYOKU_USERNAME
  local shell=/usr/bin/fish id account
  local -a args=(users seed-self --rice default)

  case ${RYOKU_LOGIN_SHELL:-fish} in
    zsh) shell=/usr/bin/zsh ;;
    bash) shell=/usr/bin/bash ;;
  esac
  if [[ -n ${RYOKU_HIDE_APPS:-} ]]; then
    local -a hidden=()
    IFS=, read -ra hidden <<<"$RYOKU_HIDE_APPS"
    for id in "${hidden[@]}"; do args+=(--hide-app "$id"); done
  fi

  ryoku_seed_keymap
  ryoku_seed_wallpapers "$home"
  ryoku_deploy_chown "$user"
  for account in "${RYOKU_ACCOUNT_NAMES[@]}"; do
    ryoku_narrate_seed_self "$account" default \
      "${RYOKU_HIDE_APPS:-}" "${RYOKU_DROP_PACKAGES:-}" "$shell" runit \
      "${RYOKU_LOCALE:-C.UTF-8}"
    log 'provisioning the Ryoku desktop for %s' "$account"
    run "$RYOKU_TARGET_CHROOT" /mnt chpst -u "$account:$account" \
      env -i "HOME=/home/$account" "USER=$account" "LOGNAME=$account" "SHELL=$shell" \
      "PATH=/usr/local/bin:/usr/bin:/bin" "LANG=${RYOKU_LOCALE:-C.UTF-8}" \
      "RYOKU_HOST_INIT=runit" "RYOKU_DROP_PACKAGES=${RYOKU_DROP_PACKAGES:-}" \
      /usr/bin/ryoku-host "${args[@]}"
  done
  ryoku_deploy_qylock
}

void_services() {
  log "enabling the Void desktop services"
  void_supervise_iwd
  run chroot /mnt env RYOKU_HOST_INIT=runit ryoku-host session ensure --system
  run chroot /mnt env RYOKU_HOST_INIT=runit ryoku-host svc reconcile --system
  if [[ ${RYOKU_ENABLE_SERIAL:-0} == 1 ]]; then
    if [[ -n ${RYOKU_DRYRUN:-} || ! -e /mnt/etc/sv/agetty-ttyS0 ]]; then
      run cp -a /mnt/etc/sv/agetty-generic /mnt/etc/sv/agetty-ttyS0
    fi
    void_enable_service agetty-ttyS0
  fi
}

# NetworkManager cannot D-Bus-activate iwd on Void (the package ships no
# activation file), so the backend ryoku_network pinned decides whether iwd runs
# supervised: the manifest's wifi-iwd row links /etc/sv/iwd while this marker
# exists. ryoku-wifi-backend keeps marker and service in step after install.
void_supervise_iwd() {
  local conf=/mnt/etc/NetworkManager/conf.d/wifi-backend.conf
  if [[ -z ${RYOKU_DRYRUN:-} && -r $conf ]] \
    && grep -qiE '^[[:space:]]*wifi\.backend[[:space:]]*=[[:space:]]*wpa_supplicant' "$conf"; then
    log 'Wi-Fi backend is wpa_supplicant: iwd stays unsupervised'
    return 0
  fi
  log 'Wi-Fi backend is iwd: marking it for supervision (/var/lib/ryoku/wifi-iwd.enabled)'
  run mkdir -p /mnt/var/lib/ryoku
  write_file /mnt/var/lib/ryoku/wifi-iwd.enabled <<'EOF'
EOF
}
void_default_browser() {
  local user=$RYOKU_USERNAME browser=${RYOKU_BROWSER:-firefox} desktop command
  case $browser in
    chromium) desktop=chromium.desktop; command=chromium ;;
    zen) desktop=zen.desktop; command=zen-browser ;;
    *) desktop=firefox.desktop; command=firefox ;;
  esac
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'DRYRUN: set %s as the xdg and Ryoku desktop browser for %s' "$browser" "$user"
    return 0
  fi
  if [[ ! -f /mnt/usr/share/applications/$desktop ]]; then
    log 'default browser: %s is not installed; leaving the role unchanged' "$browser"
    return 0
  fi
  if chroot /mnt runuser -u "$user" -- env HOME="/home/$user" USER="$user" LOGNAME="$user" \
    xdg-mime default "$desktop" x-scheme-handler/http x-scheme-handler/https text/html; then
    log 'default browser: set %s for %s' "$browser" "$user"
  else
    log 'default browser: could not set xdg handlers for %s; continuing' "$browser"
  fi
  run chroot /mnt env TARGET_USER="$user" BROWSER_CMD="$command" sh -c '
    store=/home/$TARGET_USER/.config/ryoku/desktop.json
    mkdir -p "${store%/*}"
    tmp=$store.tmp
    if [ -s "$store" ]; then
      jq --arg browser "$BROWSER_CMD" ". * {desktop:{apps:{browser:\$browser}}}" "$store" >"$tmp"
    else
      jq -n --arg browser "$BROWSER_CMD" "{desktop:{apps:{browser:\$browser}}}" >"$tmp"
    fi
    mv "$tmp" "$store"
    chown "$TARGET_USER:$TARGET_USER" "$store"
  '
}
