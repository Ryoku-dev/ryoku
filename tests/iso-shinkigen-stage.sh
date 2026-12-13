#!/usr/bin/env bash
# iso-shinkigen-stage: installation/shinkigen/stage.sh on throwaway copies of the
# plain and CachyOS staged profiles. stage.sh verifies its own edits and dies on a
# drifted base; this adds what it cannot see itself: both editions stage, the
# boot menus carry the text installer entries with the right kernel, the GUI
# packages and NoExtract trim are in, tty1 starts shinkigen-session, and running
# it twice changes nothing.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
PROFILE=$ROOT/installation/iso
STAGE=$ROOT/installation/shinkigen/stage.sh
# shellcheck source=../installation/iso/stage-variant.sh
source "$PROFILE/stage-variant.sh"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
items=(profiledef.sh packages.x86_64 pacman.conf airootfs efiboot syslinux grub)

fail() {
  printf 'iso-shinkigen-stage: FAIL: %s\n' "$*" >&2
  exit 1
}

unset RYOKU_CACHYOS_MIRROR
for variant in plain cachyos universal; do
  p=$tmp/$variant
  mkdir -p "$p"
  for item in "${items[@]}"; do cp -a "$PROFILE/$item" "$p/"; done
  ryoku_stage_variant "$variant" "$p"
  bash "$STAGE" "$p" >/dev/null || fail "$variant: stage.sh failed"

  kernel=vmlinuz-linux
  [[ $variant == cachyos ]] && kernel=vmlinuz-linux-cachyos

  # UEFI: four entries, the text one sorted second, the default untouched.
  e=$p/efiboot/loader/entries
  [[ $(grep -h '^sort-key' "$e"/*.conf | sort | tr '\n' ' ') == "sort-key 01 sort-key 02 sort-key 03 sort-key 04 " ]] ||
    fail "$variant: UEFI sort keys are not 01-04"
  grep -q "^default 01-ryoku-linux.conf$" "$p/efiboot/loader/loader.conf" || fail "$variant: UEFI default moved"
  grep -q "^linux .*/$kernel\$" "$e/04-ryoku-text.conf" || fail "$variant: UEFI text entry boots the wrong kernel"
  grep -q ' ryoku.installer=text$' "$e/04-ryoku-text.conf" || fail "$variant: UEFI text entry"
  grep -q ' nomodeset ryoku.installer=console$' "$e/02-ryoku-nomodeset.conf" || fail "$variant: UEFI safe graphics"
  for menu in "$p/syslinux/archiso_sys-linux.cfg" "$p/grub/loopback.cfg"; do
    [[ $(grep -c ' ryoku.installer=' "$menu") == 2 ]] || fail "$variant: unexpected installer flags in $menu"
    grep -q ' ryoku.installer=text$' "$menu" || fail "$variant: no text option in $menu"
    grep -q ' nomodeset ryoku.installer=console$' "$menu" || fail "$variant: no console option in $menu"
  done
  grep -q '^DEFAULT ryoku$' "$p/syslinux/archiso_sys.cfg" || fail "$variant: syslinux default moved"
  grep -q '^default=ryoku$' "$p/grub/loopback.cfg" || fail "$variant: GRUB default moved"
  if [[ $variant == cachyos ]]; then
    grep -rq 'Ryoku installer (text) (CachyOS)' "$p/efiboot" "$p/syslinux" "$p/grub" ||
      fail "cachyos: text entries lost the edition branding"
  fi

  # packages, trim, session.
  for pkg in quickshell qt6-base qt6-declarative noto-fonts-cjk; do
    [[ $(grep -cx "$pkg" "$p/packages.x86_64") == 1 ]] || fail "$variant: $pkg not listed exactly once"
  done
  grep -q '^NoExtract = usr/share/fonts/noto-cjk/\*$' "$p/pacman.conf" || fail "$variant: no CJK trim"
  grep -q '^NoExtract = !usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc ' "$p/pacman.conf" ||
    fail "$variant: CJK Regular not kept"
  [[ -x $p/airootfs/usr/local/bin/shinkigen-session ]] || fail "$variant: session not executable"
  grep -q '/usr/local/bin/shinkigen-session' "$p/airootfs/root/.zlogin" || fail "$variant: tty1 not on Shinkigen"
  grep -q '"/usr/local/bin/shinkigen-session"' "$p/profiledef.sh" || fail "$variant: no file_permissions entry"
  grep -qx 'iso_name="ryoku"' "$p/profiledef.sh" || fail "$variant: the image is no longer named ryoku"

  cp -a "$p" "$p.once"
  bash "$STAGE" "$p" >/dev/null || fail "$variant: second stage.sh run failed"
  diff --no-dereference -qr "$p.once" "$p" >/dev/null || fail "$variant: stage.sh is not idempotent"
done

printf 'iso-shinkigen-stage: PASS\n'
