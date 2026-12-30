#!/usr/bin/env bash
# Online Void transaction and failure gates without accessing disks or mirrors.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=tests/install-dryrun-harness.sh
source "$here/install-dryrun-harness.sh"
repo=$INSTALL_DRYRUN_ROOT
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fail() { printf 'install-void-online: %s\n' "$*" >&2; exit 1; }
base=(RYOKU_DISK_STRATEGY=whole RYOKU_PROFILE=vm RYOKU_FIRMWARE_MODE=uefi RYOKU_VARIANT=void
  RYOKU_UNIVERSAL=1 RYOKU_ONLINE=1 RYOKU_REF=unstable-dev RYOKU_OFFLINE_REPO=/unused-usb)

for desktop in niri:main umbriel:universal; do
  wm=${desktop%:*}
  source_repo=${desktop#*:}
  for kernel in linux linux-cachyos; do
    out=$tmp/$wm-$kernel
    install_dryrun_run void "$out" "${base[@]}" RYOKU_KERNEL="$kernel" RYOKU_COMPOSITOR="$wm" RYOKU_COMPOSITOR_CONFIG_DIR="$wm"
    ! grep -Eq '/unused-usb|00-ryoku-offline|masking target XBPS' "$out" || fail "online install uses offline repositories"
    grep -Fq 'repository=https://repo.ryoku.dev/stable/void/channels/testing/x86_64' "$out"
    probe=$(grep -n -m1 'xbps-install .* -ny ' "$out")
    partition=$(grep -n -m1 '^@@RYOKU_STEP partition' "$out")
    (( ${probe%%:*} < ${partition%%:*} )) || fail 'preflight ran after disk writes'
    [[ $probe == *" ryoku-desktop-$wm "* ]] || fail "missing selected desktop"
    [[ $(grep -c 'xbps-install -r /mnt .* -y ' "$out") == 2 ]] || fail 'expected base and desktop transactions'
    if [[ $kernel == linux-cachyos ]]; then
      [[ $probe == *' linux-cachyos linux-cachyos-headers '* && $probe == *' linux '* ]]
      grep -qF 'chroot /mnt xbps-reconfigure -f linux-cachyos' "$out"
      grep -qF 'write /mnt/etc/ryoku/void-kernel' "$out"
    else
      ! grep -q 'linux-cachyos' "$out" || fail 'unexpected kernel'
    fi
    if [[ $source_repo == universal || $kernel == linux-cachyos ]]; then
      grep -qF -- '-R https://universalrepo.pages.dev/void' "$out"
      grep -qF 'ryoku-host repo enable universal --offline-key-dir /run/ryoku-xbps.DRYRUN/universal' "$out"
    else
      ! grep -Eq 'universalrepo|enable universal' "$out" || fail 'unexpected UniversalRepository opt-in'
    fi
    grep -q '^@@RYOKU_DONE$' "$out"
  done
done

for invalid in RYOKU_KERNEL=unknown RYOKU_ONLINE=0 RYOKU_VARIANT=plain; do
  if install_dryrun_run void "$tmp/rejected" "${base[@]}" RYOKU_COMPOSITOR=niri RYOKU_COMPOSITOR_CONFIG_DIR=niri "$invalid"; then
    fail "accepted $invalid"
  fi
  ! grep -q '^@@RYOKU_STEP ' "$tmp/rejected" || fail 'invalid selection reached partitioning'
done

# A changed archive must fail before installing any bootstrap files.
mkdir "$tmp/stage"
echo broken >"$tmp/bad.tar.xz"
if RYOKU_XBPS_STATIC_ARCHIVE=$tmp/bad.tar.xz bash "$repo/void/iso/stage-xbps.sh" "$tmp/stage" >"$tmp/hash" 2>&1; then
  fail 'accepted altered XBPS bootstrap'
fi
grep -q FAILED "$tmp/hash"
[[ ! -e $tmp/stage/usr ]]

# shellcheck source=void/iso/backend/lib/online.sh
source "$repo/void/iso/backend/lib/online.sh"
# shellcheck source=void/iso/backend/lib/bootloader.sh
source "$repo/void/iso/backend/lib/bootloader.sh"
die() { exit 1; }
RYOKU_REPO=$tmp
printf '2.0.0\n' >"$tmp/VERSION"
curl() { printf '%s\n' "$fixture_manifest"; }
fixture_manifest='{"channel":"testing","release":"v2.0.0.dev.14+g1234567","version":"2.0.0.r14.g1234567"}'
pointer=https://repo.ryoku.dev/stable/void/channels/testing/x86_64
void_pin_online_repo "$pointer"
[[ $VOID_XBPS_REPO == "${pointer%/x86_64}/builds/v2.0.0.dev.14_g1234567/x86_64" ]]
fixture_manifest='{"channel":"stable","release":"v2.0.0","version":"2.0.0.r14.g1234567"}'
void_pin_online_repo https://repo.ryoku.dev/stable/void/x86_64
[[ $VOID_XBPS_REPO == https://repo.ryoku.dev/stable/void/releases/v2.0.0/x86_64 ]]
if (void_pin_online_repo "$pointer"); then fail 'accepted a stable manifest for testing'; fi
fixture_manifest='{"channel":"testing","release":"v1.1.0","version":"1.1.0.r1"}'
if (void_pin_online_repo "$pointer"); then fail 'accepted v1 for v2'; fi

RYOKU_KERNEL=linux-cachyos
RYOKU_COMPOSITOR=niri
declare -A RYOKU_CHOICE_REASON_BY_PACKAGE=()
cat >"$tmp/plan" <<PLAN
linux6.18-6.18.67_1 install x86_64 official
linux6.18-headers-6.18.67_1 install x86_64 official
linux-cachyos-7.3.8+cachyos1_2 install x86_64 $VOID_UNIVERSAL_URL
linux-cachyos-headers-7.3.8+cachyos1_2 install x86_64 $VOID_UNIVERSAL_URL
PLAN
void_verify_plan "$tmp/plan"
(
  VOID_XBPS_WORK=$tmp
  mkdir -p "$tmp/void/packages/repo"
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$tmp/key" 2>/dev/null
  openssl pkey -in "$tmp/key" -pubout -out "$tmp/void/packages/repo/universal.pub"
  printf 'test package' >"$tmp/archive"
  openssl dgst -sha256 -sign "$tmp/key" -out "$tmp/sig" "$tmp/archive"
  xbps-query() { sha256sum "$tmp/archive" | cut -d' ' -f1; }
  log() { :; }
  curl() {
    case ${!#} in
      *.sig2) cp "$tmp/sig" "${!#}" ;;
      *.xbps)
        [[ " $* " == *' --retry '* && " $* " == *' --max-filesize '* ]] || return 1
        case $response in
          502) return 22 ;;
          corrupt) echo modified >"${!#}" ;;
          ok) cp "$tmp/archive" "${!#}" ;;
        esac ;;
      *) return 1 ;;
    esac
  }
  for response in 502 corrupt; do
    if (void_verify_universal_signatures); then fail "accepted $response third-party archive"; fi
  done
  response=ok
  void_verify_universal_signatures
  for pkg in linux-cachyos linux-cachyos-headers; do
    cached=$tmp/root/var/cache/xbps/$pkg-7.3.8+cachyos1_2.x86_64.xbps
    cmp "$tmp/archive" "$cached"
    cmp "$tmp/sig" "$cached.sig2"
  done
  echo broken >"$tmp/sig"
  if (void_verify_universal_signatures) 2>/dev/null; then fail 'accepted invalid archive signature'; fi
)
# The image writes the key under its fingerprint; the installer must look there.
(
  RYOKU_REPO=$tmp/image VOID_XBPS_WORK=$tmp/work RYOKU_XBPS_KEYRING_DIR=$tmp/ring
  bash "$repo/void/iso/universal-key.sh" "$RYOKU_REPO/void/iso/keys/universal"
  mkdir -p "$RYOKU_XBPS_KEYRING_DIR"
  touch "$RYOKU_XBPS_KEYRING_DIR/ryoku.plist" "$tmp/void.plist"
  install() { command install "${@/#\/var\/db\/xbps\/keys\/*/$tmp/void.plist}"; }
  void_uses_universal() { :; }
  void_online_seed_keys
  cmp "$RYOKU_REPO"/void/iso/keys/universal/*.plist "$VOID_XBPS_WORK"/universal/*.plist
) || fail 'the installer does not find the UniversalRepository key'
sed 's/headers-7.3.8/headers-7.3.7/' "$tmp/plan" >"$tmp/stale"
if (void_verify_plan "$tmp/stale"); then fail 'accepted mismatched headers'; fi
echo "extra-1_1 install x86_64 $VOID_UNIVERSAL_URL" >>"$tmp/plan"
if (void_verify_plan "$tmp/plan") 2>/dev/null; then fail 'accepted unrequested third-party package'; fi

xbps-query() { printf '%s\n' 'ii linux6.18-6.18.67_1' 'ii linux-cachyos-7.3.8+cachyos1_2' 'ii linux-cachyos-headers-7.3.8+cachyos1_2'; }
[[ $(LC_ALL=C void_kernel_packages) == $'linux-cachyos\nlinux6.18' ]] || fail 'wrong dracut kernel list'
mkdir "$tmp/boot"
echo 'default_entry: Ryoku Linux/linux-cachyos' >"$tmp/boot/limine.conf"
for version in 6.18.67_1 7.3.8-cachyos1_2; do
  mkdir -p "$tmp/usr/lib/modules/$version" "$tmp/usr/src/kernel-headers-$version"
  echo image >"$tmp/boot/vmlinuz-$version"
  echo image >"$tmp/boot/initramfs-$version.img"
  entry=linux6.18
  [[ $version != *-cachyos* ]] || entry=linux-cachyos
  printf '  //%s\n  path: boot():/vmlinuz-%s\n  module_path: boot():/initramfs-%s.img\n' "$entry" "$version" "$version" >>"$tmp/boot/limine.conf"
done
void_verify_kernel_menu "$tmp"
sed -i 's/linux-cachyos/linux7.3/g' "$tmp/boot/limine.conf"
void_verify_kernel_menu "$tmp"
sed -i '1s/linux7.3/linux6.18/g' "$tmp/boot/limine.conf"
if (void_verify_kernel_menu "$tmp"); then fail 'accepted wrong default'; fi
sed -i '1s/linux6.18/linux7.3/g' "$tmp/boot/limine.conf"
rm "$tmp/boot/initramfs-6.18.67_1.img"
if (void_verify_kernel_menu "$tmp"); then fail 'accepted missing stock fallback'; fi
echo 'Void online installer: ok'
