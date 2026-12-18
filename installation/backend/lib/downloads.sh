#!/usr/bin/env bash
# Optional user-scoped downloaded apps shared by the ISO editions.

ryoku_downloads_preflight() {
  local ids=${RYOKU_OPTIONAL_DOWNLOADS:-} id
  local -a selected
  [[ -n $ids ]] || return 0
  IFS=, read -r -a selected <<< "$ids"
  for id in "${selected[@]}"; do
    case "$id" in valen|omp|claude-code|codex|pi|opencode) ;; *) die 'Unknown optional download: %s' "$id" ;; esac
  done
  [[ -f $RYOKU_REPO/installation/installerplan/install-downloads.sh ]] || die 'The optional app installer is missing from the ISO payload.'
  if [[ -z ${RYOKU_DRYRUN:-} ]]; then
    curl -fsSI --connect-timeout 10 --max-time 20 https://github.com >/dev/null || die 'Selected optional apps require a connection to GitHub. Connect or deselect them before installing.'
  fi
}

# Runs once the target's home belongs to the primary user.
ryoku_install_downloads() {
  ryoku_fetch_downloads
}

ryoku_fetch_downloads() (
  local ids=${RYOKU_OPTIONAL_DOWNLOADS:-}
  [[ -n $ids ]] || return 0
  local -a selected
  IFS=, read -r -a selected <<< "$ids"
  local runner=${RYOKU_TARGET_CHROOT:-arch-chroot}
  log 'Installing selected optional apps for %s: %s' "$RYOKU_USERNAME" "$ids"
  # arch-chroot mounts a fresh tmpfs over the target's /tmp, which would hide
  # the staged helper from the command it runs (#1156).
  local stage=/mnt/var/tmp temporary backup_dir='' resolver_replaced=0 resolver_saved=0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    temporary=$stage/ryoku-install-downloads.DRYRUN
    log 'DRYRUN: lend the live resolver to the target for optional downloads, then restore it'
  else
    temporary=$(mktemp "$stage/ryoku-install-downloads.XXXXXXXX")
    backup_dir=$(mktemp -d "$stage/ryoku-download-resolver.XXXXXXXX")
    cleanup_downloads() {
      rm -f "$temporary"
      if (( resolver_replaced )); then
        rm -f /mnt/etc/resolv.conf
        if (( resolver_saved )); then mv "$backup_dir/resolv.conf" /mnt/etc/resolv.conf; fi
      fi
      rmdir "$backup_dir"
    }
    trap cleanup_downloads EXIT
    if [[ -e /mnt/etc/resolv.conf || -L /mnt/etc/resolv.conf ]]; then
      mv /mnt/etc/resolv.conf "$backup_dir/resolv.conf"
      resolver_saved=1
    fi
    resolver_replaced=1
    cp -L /etc/resolv.conf /mnt/etc/resolv.conf
  fi
  run install -m755 "$RYOKU_REPO/installation/installerplan/install-downloads.sh" "$temporary"
  if ! run "$runner" /mnt runuser -u "$RYOKU_USERNAME" -- env -i PATH=/usr/local/bin:/usr/bin:/bin "HOME=/home/$RYOKU_USERNAME" "USER=$RYOKU_USERNAME" "LOGNAME=$RYOKU_USERNAME" bash "${temporary#/mnt}" "${selected[@]}"; then
    die 'An optional app failed to install; see the output above.'
  fi
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then run rm -f "$temporary"; fi
)
