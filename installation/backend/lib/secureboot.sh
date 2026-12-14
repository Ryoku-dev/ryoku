#!/usr/bin/env bash
# shellcheck shell=bash
# RYOKU_SECUREBOOT=1: make this machine's Secure Boot keys and sign its boot
# files (pacstrap laid sbctl). Runs last, because Limine is sealed to the menu
# and every earlier step may still write it. Never fatal: a machine that was not
# signed boots with Secure Boot off, as any other install does.
ryoku_secureboot() {
  [[ ${RYOKU_SECUREBOOT:-} == 1 ]] || return 0
  if [[ -n ${RYOKU_DRYRUN:-} ]]; then
    log 'DRYRUN: arch-chroot /mnt ryoku secureboot enable --installer'
    return 0
  fi
  # An ISO bakes the published ryoku, which can predate the command.
  if [[ ! -f /mnt/usr/lib/systemd/system/ryoku-boot-seal.path ]]; then
    log "Secure Boot: this image's Ryoku cannot sign boot files yet; update after the install, then run 'ryoku secureboot enable'"
    return 0
  fi
  log "Secure Boot: making keys and signing the boot files"
  run arch-chroot /mnt ryoku secureboot enable --installer \
    || log "Secure Boot: warning, the boot files were not signed; run 'ryoku secureboot enable' on the installed system"
}
