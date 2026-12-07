#!/usr/bin/env bash
# Optional user-scoped choices shared by the ISO editions: downloaded apps and
# first-login choices.
#
# First-login choices (the `first-login` rows of
# installation/installerplan/components.tsv) already ship in the desktop
# packages. Choosing one only leaves an empty marker for the primary user at
# ${XDG_STATE_HOME:-$HOME/.local/state}/ryoku/first-login/<id>, which
# ryoku-session-intro acts on at the first desktop login.

ryoku_downloads_preflight() {
  local ids=${RYOKU_FIRST_LOGIN:-} id
  local -a selected
  if [[ -n $ids ]]; then
    IFS=, read -r -a selected <<< "$ids"
    for id in "${selected[@]}"; do
      case "$id" in ryoni) ;; *) die 'Unknown first-login choice: %s' "$id" ;; esac
    done
  fi
  ids=${RYOKU_OPTIONAL_DOWNLOADS:-}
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

# Runs once the target's home belongs to the primary user: first the
# first-login markers, then the downloads.
ryoku_install_downloads() {
  ryoku_first_login_markers
  ryoku_fetch_downloads
}

# The markers are written as the user, so every directory created on the way
# is owned by them.
ryoku_first_login_markers() {
  local ids=${RYOKU_FIRST_LOGIN:-} id
  [[ -n $ids ]] || return 0
  local -a selected
  IFS=, read -r -a selected <<< "$ids"
  local runner=${RYOKU_TARGET_CHROOT:-arch-chroot} user=$RYOKU_USERNAME
  local dir="/home/$RYOKU_USERNAME/.local/state/ryoku/first-login"
  local -a as_user=("$runner" /mnt runuser -u "$user" -- env -i PATH=/usr/local/bin:/usr/bin:/bin)
  log 'Leaving first-login markers for %s: %s' "$user" "$ids"
  run "${as_user[@]}" mkdir -p -- "$dir" || die 'Could not create %s for %s.' "$dir" "$user"
  for id in "${selected[@]}"; do
    run "${as_user[@]}" touch -- "$dir/$id" || die 'Could not leave the first-login marker %s for %s.' "$dir/$id" "$user"
  done
}

ryoku_fetch_downloads() (
  local ids=${RYOKU_OPTIONAL_DOWNLOADS:-}
  [[ -n $ids ]] || return 0
  local -a selected
  IFS=, read -r -a selected <<< "$ids"
  local runner=${RYOKU_TARGET_CHROOT:-arch-chroot}
  log 'Installing selected optional apps for %s: %s' "$RYOKU_USERNAME" "$ids"
  local temporary backup_dir='' resolver_replaced=0 resolver_saved=0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    temporary=/mnt/tmp/ryoku-install-downloads.DRYRUN
    log 'DRYRUN: lend the live resolver to the target for optional downloads, then restore it'
  else
    temporary=$(mktemp /mnt/tmp/ryoku-install-downloads.XXXXXXXX)
    backup_dir=$(mktemp -d /mnt/tmp/ryoku-download-resolver.XXXXXXXX)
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
