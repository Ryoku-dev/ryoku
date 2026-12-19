#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
PROFILE=$ROOT/installation/iso
# shellcheck source=../installation/iso/stage-variant.sh
source "$PROFILE/stage-variant.sh"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
items=(profiledef.sh packages.x86_64 pacman.conf airootfs efiboot syslinux grub)

copy_profile() {
  local destination=$1 item
  mkdir -p "$destination"
  for item in "${items[@]}"; do
    cp -a "$PROFILE/$item" "$destination/"
  done
}

fail() {
  printf 'iso-variant-stage: FAIL: %s\n' "$*" >&2
  exit 1
}

copy_profile "$tmp/plain"
ryoku_stage_variant plain "$tmp/plain"
for item in "${items[@]}"; do
  diff --no-dereference -qr "$PROFILE/$item" "$tmp/plain/$item" >/dev/null \
    || fail "plain staged $item differs from the committed profile"
done

cp -a "$tmp/plain" "$tmp/cachyos"
unset RYOKU_CACHYOS_MIRROR
ryoku_stage_variant cachyos "$tmp/cachyos"

packages=$tmp/cachyos/packages.x86_64
grep -qx 'linux-cachyos' "$packages" || fail 'linux-cachyos is absent from the live package set'
if grep -qx 'linux' "$packages"; then
  fail 'bare linux remains in the CachyOS live package set'
fi
for package in cachyos-keyring cachyos-mirrorlist cachyos-v3-mirrorlist \
  cachyos-v4-mirrorlist cachyos-hooks chwd; do
  [[ $(grep -cx "$package" "$packages") -eq 1 ]] \
    || fail "$package is not present exactly once in the live package set"
done
if grep -qx 'cachyos-settings' "$packages"; then
  fail 'cachyos-settings must not enable services in the live root'
fi

preset_dir=$tmp/cachyos/airootfs/etc/mkinitcpio.d
[[ ! -e $preset_dir/linux.preset ]] || fail 'stock linux.preset remains'
[[ -f $preset_dir/linux-cachyos.preset ]] || fail 'linux-cachyos.preset is absent'
grep -qx "ALL_kver='/boot/vmlinuz-linux-cachyos'" "$preset_dir/linux-cachyos.preset" \
  || fail 'preset does not name vmlinuz-linux-cachyos'
grep -qx 'archiso_image="/boot/initramfs-linux-cachyos.img"' "$preset_dir/linux-cachyos.preset" \
  || fail 'preset does not name initramfs-linux-cachyos.img'

mapfile -d '' boot_configs < <(
  find "$tmp/cachyos/efiboot" "$tmp/cachyos/grub" "$tmp/cachyos/syslinux" \
    -type f \( -name '*.conf' -o -name '*.cfg' \) -print0
)
((${#boot_configs[@]} > 0)) || fail 'no boot configs were discovered'
references=0
while IFS= read -r token; do
  references=$((references + 1))
  case $token in
    vmlinuz-linux-cachyos | initramfs-linux-cachyos.img) ;;
    *) fail "unexpected kernel path token in boot configs: $token" ;;
  esac
done < <(grep -hEo 'vmlinuz-[[:alnum:]_.-]+|initramfs-[[:alnum:]_.-]+\.img' \
  "${boot_configs[@]}" || true)
((references > 0)) || fail 'boot configs contain no kernel or initramfs paths'

pacman_conf=$tmp/cachyos/pacman.conf
cachyos_line=$(grep -n '^\[cachyos\]$' "$pacman_conf" | cut -d: -f1)
core_line=$(grep -n '^\[core\]$' "$pacman_conf" | cut -d: -f1)
[[ -n $cachyos_line && -n $core_line && $cachyos_line -lt $core_line ]] \
  || fail '[cachyos] is not above [core]'
grep -qxF 'Server = https://mirror.cachyos.org/repo/$arch/$repo' "$pacman_conf" \
  || fail '[cachyos] does not use the configured TLS mirror'

grep -qx 'iso_application="Ryoku Linux Installer (CachyOS)"' \
  "$tmp/cachyos/profiledef.sh" || fail 'CachyOS iso_application is absent'
grep -q 'installer (CachyOS edition, live)' "$tmp/cachyos/airootfs/etc/motd" \
  || fail 'CachyOS edition is absent from the motd'
# quitting Shinkigen drops to a shell; the motd must say how to start it again
for motd in "$tmp/cachyos/airootfs/etc/motd" "$ROOT/void/iso/rootfs/etc/motd"; do
  grep -q 'shinkigen-session' "$motd" || fail "${motd#"$tmp"/} does not say how to restart Shinkigen"
done
for config in "${boot_configs[@]}"; do
  while IFS= read -r title; do
    [[ $title == *'Ryoku Linux installer (CachyOS)'* ]] \
      || fail "unbranded boot menu title in ${config#$tmp/cachyos/}: $title"
  done < <(grep -E '^[[:space:]]*(title|menuentry|MENU (TITLE|LABEL))[[:space:]].*Ryoku Linux installer' "$config" || true)
done

cp -a "$tmp/cachyos" "$tmp/once"
ryoku_stage_variant cachyos "$tmp/cachyos"
diff --no-dereference -qr "$tmp/once" "$tmp/cachyos" >/dev/null \
  || fail 'running the CachyOS transform twice changes its output'

copy_profile "$tmp/universal"
ryoku_stage_variant universal "$tmp/universal"
ryoku_stage_variant universal "$tmp/universal"
(
  declare -A file_permissions=()
  # shellcheck source=/dev/null
  source "$tmp/universal/profiledef.sh"
  for exe in /usr/local/bin/xbps-{install,query} \
    /usr/share/ryoku/{installation/backend/ryoku-install,void/iso/backend/ryoku-install,system/packages/resolve,installation/iso/online/nixos.sh,system/boot/limine/ryoku-windows-entry}; do
    [[ ${file_permissions[$exe]:-} == 0:0:755 ]] || fail "mkarchiso would strip the execute bit from $exe"
  done
)
for pkg in linux nix cachyos-keyring cachyos-mirrorlist; do
  [[ $(grep -cx "$pkg" "$tmp/universal/packages.x86_64") == 1 ]] || fail "missing or duplicate live $pkg"
done
! grep -qx linux-cachyos "$tmp/universal/packages.x86_64" || fail "universal must boot stock Linux"
awk '/^\[extra\]$/{extra=NR} /^\[cachyos\]$/{cachy=NR} END{exit !(extra && extra<cachy)}' "$tmp/universal/pacman.conf" ||
  fail "universal images must keep Arch first"
for file in "$tmp/universal"/efiboot/loader/entries/*.conf "$tmp/universal/syslinux/archiso_sys-linux.cfg" "$tmp/universal/grub/loopback.cfg"; do
  grep -q 'cow_spacesize=50%' "$file" || fail "missing online overlay limit in $file"
done
# archiso's default is copytoram=auto, which puts the 2 GB image in RAM unasked
# and leaves the NixOS install short of memory. Only the menu entry may ask.
while IFS= read -r line; do
  [[ " $line " =~ \ copytoram(=n)?\  && $(grep -o copytoram <<<"$line" | wc -l) == 1 ]] ||
    fail "boot entry leaves copy to RAM on auto: $line"
done < <(grep -rhE '^[[:space:]]*(options|APPEND|linux)[[:space:]].*archisobasedir=' \
  "$tmp/universal/efiboot" "$tmp/universal/syslinux" "$tmp/universal/grub")
grep -q ' copytoram$' "$tmp/universal/efiboot/loader/entries/03-ryoku-copytoram.conf" ||
  fail 'the copy to RAM entry must still copy'

# build.sh bakes the offline packages to this path; the image must store them
# as they are rather than spend zstd -19 on archives that are compressed already.
# shellcheck disable=SC2016  # the literal text in build.sh
grep -qF '"$AIROOTFS/usr/share/ryoku/offline/repo"' "$ROOT/installation/iso/build.sh" ||
  fail 'build.sh no longer bakes the offline repo where profiledef.sh expects it'
(
  declare -A file_permissions=()
  # shellcheck source=/dev/null
  source "$PROFILE/profiledef.sh"
  # shellcheck disable=SC2154  # set by profiledef.sh
  [[ " ${airootfs_image_tool_options[*]} " == *" -action uncompressed@subpathname(usr/share/ryoku/offline) "* ]]
) || fail 'the offline packages are compressed a second time in the live image'

printf 'iso-variant-stage: PASS\n'
