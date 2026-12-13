#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=tests/install-dryrun-harness.sh
source "$here/install-dryrun-harness.sh"
repo=$INSTALL_DRYRUN_ROOT
backend=$(install_dryrun_backend_path void)
builder=$repo/void/iso/build.sh

fail() {
  printf 'void installer dry-run matrix: %s\n' "$*" >&2
  exit 1
}

mapfile -t sourced_shared < <(
  sed -n 's|^[[:space:]]*source "\$SHARED_LIB_DIR/\([A-Za-z0-9_-]*\)\.sh"$|\1|p' \
    "$backend"
)
mapfile -t staged_shared < <(
  awk '
    /^[[:space:]]*for library in / {
      for (i = 4; i <= NF; i++) {
        gsub(/;/, "", $i)
        if ($i == "do") exit
        print $i
      }
      exit
    }
  ' "$builder"
)
((${#sourced_shared[@]})) || fail 'no shared backend imports found'
((${#staged_shared[@]})) || fail 'no staged shared backend libraries found'

declare -A staged_set=()
for library in "${staged_shared[@]}"; do
  staged_set[$library]=1
  [[ -f $repo/installation/backend/lib/$library.sh ]] \
    || fail "staged shared library has no source: $library"
done
for library in "${sourced_shared[@]}"; do
  [[ -n ${staged_set[$library]:-} ]] \
    || fail "shared backend library is not staged: $library"
done
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
run_case() {
  local name=$1 strategy=$2 profile=$3 encrypt=$4 firmware=$5
  local esp_mode=${6:-shared} online=${7:-0} snapshots=${8:-1} compositor=${9:-niri} repo_id=${10:-main}
  local out=$tmp/$name.out
  local -a envs=(
    RYOKU_DRYRUN=1
    RYOKU_DISK=/dev/vda
    RYOKU_PASSWORD_HASH=x
    RYOKU_DISK_STRATEGY="$strategy"
    RYOKU_PROFILE="$profile"
    RYOKU_REPO="$repo"
    RYOKU_COMPOSITOR="$compositor"
    RYOKU_COMPOSITOR_CONFIG_DIR="$compositor"
    RYOKU_BROWSER=firefox
    RYOKU_LOGIN_SHELL=fish
    RYOKU_KEYMAP=de
    RYOKU_ONLINE="$online"
    RYOKU_XKB_LAYOUT=de
    RYOKU_FIRMWARE_MODE="$firmware"
    RYOKU_ESP_MODE="$esp_mode"
    RYOKU_SUBVOL_SNAPSHOTS="$snapshots"
  )
  if [[ $encrypt == yes ]]; then
    envs+=(RYOKU_ENCRYPT=1 RYOKU_LUKS_PASSPHRASE=secret)
  fi
  install_dryrun_run void "$out" "${envs[@]}"

  mapfile -t stages < <(grep '^@@RYOKU_STEP ' "$out" | awk '{print $2}')
  [[ ${stages[*]} == 'partition filesystems mount pacstrap configure bootloader' ]] \
    || { printf '%s: bad stages: %s\n' "$name" "${stages[*]}" >&2; exit 1; }
  [[ $(grep -c '^@@RYOKU_DONE$' "$out") == 1 ]]
  grep -q 'xbps-install -r /mnt -R /run/initramfs/live/ryoku/repo -i -Sy' "$out"
  local transaction package
  transaction=$(grep -E 'xbps-install -r /mnt .* ryoku-desktop-' "$out")
  for package in ryoku-desktop-"$compositor" "$compositor" xdg-desktop-portal-gtk; do
    [[ " $transaction " == *" $package "* ]] || fail "$name lacks $package"
  done
  if [[ $repo_id == universal ]]; then
    [[ " $transaction " == *" xdg-desktop-portal-umbriel "* ]] || fail "$name lacks the portal"
    if grep -Eq ' (ryoku-desktop-niri|niri|xdg-desktop-portal-gnome)( |$)' <<<"$transaction"; then
      fail "$name installed a second compositor or portal"
    fi
    grep -qF 'chroot /mnt ryoku-host repo enable universal --offline-key-dir /run/initramfs/live/ryoku/repo/keys/universal' "$out" \
      || fail "$name omitted the offline update key"
  else
    [[ " $transaction " == *" xdg-desktop-portal-gnome "* ]] || fail "$name lacks the portal"
    if grep -Eq ' (ryoku-desktop-umbriel|umbriel|xdg-desktop-portal-umbriel)( |$)|repo enable universal' "$out"; then
      fail "$name installed an unselected compositor, portal or repository"
    fi
  fi
  grep -q 'ryoku-host session ensure --system' "$out"
  grep -q 'desktop.input.kbLayout=de' "$out"
  grep -q '/Pictures/Wallpapers' "$out"
  local seed_intent
  seed_intent=$(grep -F 'DRYRUN: users seed-self account=ryoku ' "$out" | tail -n1)
  [[ -n $seed_intent ]] \
    || { printf '%s: materialize, XDG, recordings and account-service setup were not delegated\n' "$name" >&2; exit 1; }
  [[ $seed_intent == *" hidden-apps=none "* ]] \
    || { printf '%s: default install delegated unexpected hidden launchers: %s\n' "$name" "$seed_intent" >&2; exit 1; }
  [[ $seed_intent == *" rice=default "* ]] \
    || { printf '%s: default rice was not delegated: %s\n' "$name" "$seed_intent" >&2; exit 1; }
  [[ $seed_intent == *" init=runit "* ]] \
    || { printf '%s: Turnstile user-service setup was not delegated: %s\n' "$name" "$seed_intent" >&2; exit 1; }
  [[ $seed_intent == *" provisioned-ledger="* ]] \
    || { printf '%s: provisioning-ledger intent was not delegated: %s\n' "$name" "$seed_intent" >&2; exit 1; }
  ! grep -q 'XBPS_REPOSITORY=' "$out"
  ! grep -q 'Snapshots are not available on Void Linux' "$out"
  if [[ $snapshots == 1 ]]; then
    grep -q 'btrfs subvolume create /mnt/@snapshots' "$out"
    grep -q 'mount -o compress=zstd:1,noatime,subvol=@snapshots .* /mnt/.snapshots' "$out"
    grep -q $'/.snapshots\tbtrfs\tcompress=zstd:1,noatime,subvol=@snapshots' "$out"
    grep -q 'write /mnt/etc/snapper/configs/root' "$out"
    grep -q 'write /mnt/etc/conf.d/snapper' "$out"
    grep -q 'NUMBER_LIMIT="10"' "$out"
    grep -q 'SNAPPER_CONFIGS="root"' "$out"
    grep -q 'write /mnt/etc/default/limine' "$out"
    grep -q 'TARGET_OS_NAME="Ryoku Linux"' "$out"
    grep -q 'ESP_PATH="/boot"' "$out"
    grep -q 'MAX_SNAPSHOT_ENTRIES=10' "$out"
    grep -q 'SNAPSHOT_FORMAT_CHOICE=5' "$out"
    grep -q 'ln -sfn /etc/sv/snapper-cleanup /mnt/etc/runit/runsvdir/default/snapper-cleanup' "$out"
    grep -q 'ln -sfn /etc/sv/limine-snapper-sync /mnt/etc/runit/runsvdir/default/limine-snapper-sync' "$out"
    grep -qE 'xbps-install .* snapper( |$)' "$out"
    grep -qE 'xbps-install .* limine-snapper-sync( |$)' "$out"
    local snap_config_line limine_hook_line
    snap_config_line=$(grep -n -m1 'write /mnt/etc/snapper/configs/root' "$out" | cut -d: -f1)
    limine_hook_line=$(grep -n -m1 '/etc/kernel.d/post-install/50-ryoku-limine' "$out" | cut -d: -f1)
    (( snap_config_line < limine_hook_line )) \
      || { printf '%s: snapshot config was written after the Limine hook\n' "$name" >&2; exit 1; }
    ! grep -q '/mnt/etc/ryoku/snapshots-disabled' "$out"
  else
    ! grep -q 'subvol=@snapshots' "$out"
    grep -q 'write /mnt/etc/ryoku/snapshots-disabled' "$out"
    grep -q 'Snapshots were declined at install (RYOKU_SUBVOL_SNAPSHOTS=0)' "$out"
    ! grep -q 'write /mnt/etc/snapper/configs/root' "$out"
    ! grep -q 'write /mnt/etc/default/limine' "$out"
  fi

  local package_line keymap_line wallpapers_line chown_line seed_line
  local qylock_line system_services_line
  package_line=$(grep -n -m1 'installing Ryoku desktop' "$out" | cut -d: -f1)
  keymap_line=$(grep -n -m1 'desktop.input.kbLayout=de' "$out" | cut -d: -f1)
  wallpapers_line=$(grep -n -m1 '/Pictures/Wallpapers' "$out" | cut -d: -f1)
  chown_line=$(grep -n -m1 'fixing ownership of /home/' "$out" | cut -d: -f1)
  seed_line=$(grep -n -m1 'DRYRUN: users seed-self account=ryoku ' "$out" | cut -d: -f1)
  qylock_line=$(grep -n -m1 'deploying qylock bundle' "$out" | cut -d: -f1)
  system_services_line=$(grep -n -m1 'ryoku-host session ensure --system' "$out" | cut -d: -f1)
  (( package_line < keymap_line &&
     keymap_line < wallpapers_line &&
     wallpapers_line < chown_line &&
     chown_line < seed_line &&
     seed_line < qylock_line &&
     qylock_line < system_services_line )) \
    || { printf '%s: desktop provisioning order regressed\n' "$name" >&2; exit 1; }
  if [[ $online == 0 ]]; then
    local mask_line drivers_line unmask_line final_repo_line
    mask_line=$(grep -n -m1 \
      'install -Dm644 /dev/null /mnt/etc/xbps.d/00-repository-main.conf' "$out" \
      | cut -d: -f1)
    drivers_line=$(grep -n -m1 'installing drivers for the detected hardware' "$out" \
      | cut -d: -f1)
    unmask_line=$(grep -n -m1 \
      'rm -f /mnt/etc/xbps.d/00-repository-main.conf' "$out" \
      | cut -d: -f1)
    final_repo_line=$(grep -n -m1 \
      'write /mnt/etc/xbps.d/20-ryoku.conf' "$out" \
      | cut -d: -f1)
    (( mask_line < drivers_line &&
       drivers_line < unmask_line &&
       unmask_line < final_repo_line )) \
      || { printf '%s: offline XBPS mask order regressed\n' "$name" >&2; exit 1; }
  else
    ! grep -q 'masking target XBPS remotes' "$out"
    ! grep -q 'install -Dm644 /dev/null /mnt/etc/xbps.d/' "$out"
  fi
  if [[ $encrypt == yes ]]; then
    grep -q 'cryptsetup luksFormat' "$out"
    grep -q 'rd.luks.uuid=' "$out"
  fi
  if [[ $firmware == bios ]]; then
    grep -q 'mkpart BIOSBOOT .*MiB .*MiB' "$out"
    grep -q 'bios_grub on' "$out"
    grep -q 'mkfs.vfat -F32 -n BOOT /dev/vda1' "$out"
    grep -q 'mount /dev/vda1 /mnt/boot' "$out"
    grep -q '/etc/kernel.d/post-install/50-ryoku-limine' "$out"
    grep -q 'limine-bios.sys /mnt/boot/limine/limine-bios.sys' "$out"
    grep -q 'limine bios-install /dev/vda 2' "$out"
    ! grep -q 'efibootmgr --create' "$out"
  else
    grep -q 'EFI/BOOT/BOOTX64.EFI' "$out"
  fi
}

run_case whole-vm whole vm no uefi
run_case whole-umbriel whole vm no uefi shared 0 1 umbriel universal
run_case whole-umbriel-online whole vm no uefi shared 1 1 umbriel universal
run_case whole-amd-crypt whole amd yes uefi
run_case whole-intel-bios whole intel no bios
run_case whole-online whole vm no uefi shared 1
run_case whole-no-snapshots whole vm no uefi shared 0 0
run_case alongside-shared alongside vm no uefi shared
run_case alongside-dedicated alongside amd-nvidia yes uefi dedicated

bios_alongside_out=$tmp/alongside-bios-refused.out
if install_dryrun_run void "$bios_alongside_out" \
  RYOKU_DISK_STRATEGY=alongside \
  RYOKU_PROFILE=vm \
  RYOKU_COMPOSITOR=niri \
  RYOKU_COMPOSITOR_CONFIG_DIR=niri \
  RYOKU_FIRMWARE_MODE=bios \
  RYOKU_ESP_MODE=shared; then
  fail 'legacy BIOS accepted an alongside install'
fi
grep -q 'legacy BIOS supports whole-disk installation only' "$bios_alongside_out" \
  || fail 'legacy BIOS alongside refusal did not explain the whole-disk requirement'
! grep -q '^@@RYOKU_STEP ' "$bios_alongside_out" \
  || fail 'legacy BIOS alongside refusal reached an install stage'

# Exercise the pre-partition check against a scratch ISO tree. The host
# helper verifies key contents separately before installing the key.
(
  # shellcheck source=installation/backend/lib/choices.sh
  source "$repo/installation/backend/lib/choices.sh"
  # shellcheck source=void/iso/backend/lib/common.sh
  source "$repo/void/iso/backend/lib/common.sh"
  die() { printf '%s\n' "$1" >&2; exit 1; }
  log() { :; }
  export RYOKU_REPO=$repo
  export RYOKU_DRYRUN=
  export RYOKU_RESOLVER=$repo/system/packages/resolve
  RYOKU_OFFLINE_REPO=$tmp/iso
  mkdir -p "$RYOKU_OFFLINE_REPO/keys/universal"
  printf index >"$RYOKU_OFFLINE_REPO/x86_64-repodata"
  printf package >"$RYOKU_OFFLINE_REPO/example.xbps"
  (cd "$RYOKU_OFFLINE_REPO" && stat -c '%s %n' x86_64-repodata ./*.xbps >package-sizes)
  ryoku_choice_init Void "$repo/void/packages/translations.tsv"
  RYOKU_COMPOSITOR=niri void_offline_verify
  printf half >"$RYOKU_OFFLINE_REPO/example.xbps"
  if (RYOKU_COMPOSITOR=niri void_offline_verify) 2>"$tmp/size-error"; then fail "truncated package passed preflight"; fi
  grep -q truncated "$tmp/size-error" || fail "wrong package size error"
  printf package >"$RYOKU_OFFLINE_REPO/example.xbps"
  export RYOKU_COMPOSITOR=umbriel
  if (void_offline_verify) 2>"$tmp/key-error"; then fail "missing offline key passed preflight"; fi
  grep -q 'the disk has not been touched' "$tmp/key-error" || fail "wrong offline key error"
  printf 'test key\n' >"$RYOKU_OFFLINE_REPO/keys/universal/key.plist"
  void_offline_verify
  printf 'other key\n' >"$RYOKU_OFFLINE_REPO/keys/universal/other.plist"
  if (void_offline_verify) 2>"$tmp/key-error"; then fail "extra offline key passed preflight"; fi
)

mkdir -p "$tmp/bin"
cat >"$tmp/bin/xbps-query" <<'EOF'
#!/usr/bin/env bash
cat <<'PACKAGES'
ii base-system-0.114_1
ii adwaita-icon-theme-47.0_1
ii qt6-5compat-6.9.2_1
uu stale-package-1.0_1
PACKAGES
EOF
chmod +x "$tmp/bin/xbps-query"
# shellcheck source=void/iso/backend/lib/base.sh
source "$repo/void/iso/backend/lib/base.sh"
packages=(base-system adwaita-icon-theme qt6-5compat ryoku-desktop)
PATH="$tmp/bin:$PATH" void_keep_uninstalled_packages packages
[[ ${packages[*]} == ryoku-desktop ]] \
  || { printf 'installed package filter kept: %s\n' "${packages[*]}" >&2; exit 1; }

printf 'void installer dry-run matrix: ok\n'
