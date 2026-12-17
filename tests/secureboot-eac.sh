#!/usr/bin/env bash
# Run the packaged CLI with a private ESP, kernel tree, EFI variables and
# package tools. Pass the public cachyos-eac-ca.crt as the first argument.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
cert=${1:-/usr/share/cachyos-eac/cachyos-eac-ca.crt}
[[ -r $cert ]] || { echo "Pass cachyos-eac-ca.crt from cachyos-eac-signing-key" >&2; exit 77; }
work=$(mktemp -d)
trap '[[ -n ${KEEP:-} ]] || rm -rf "$work"' EXIT
export RYOKU_SRC=$repo RYOKU_BUILD_DIR=$work/build
"$repo/release/packages/ryoku/payload.sh" build
root=$work/root
(
 # shellcheck disable=SC2034 # read by package() in the PKGBUILD
 startdir="$repo/release/packages/ryoku" srcdir="$work/build" pkgdir="$root"
 # shellcheck source=/dev/null
 source "$startdir/PKGBUILD"
 package
)
cd "$root"
mkdir -p boot/EFI/{Linux,limine} sys/{firmware/{efi/efivars,acpi/tables},class/{tpm/tpm0,block/test1}} \
 etc/default var/lib/sbctl/keys/{db,custom/db} run/lock proc/sys/kernel/random \
 usr/lib/{modules/7.3-cachyos-eac,systemd/{system,boot/efi}} usr/share/cachyos-eac
cp "$cert" usr/share/cachyos-eac/cachyos-eac-ca.crt
openssl x509 -in "$cert" -outform DER >var/lib/sbctl/keys/custom/db/cachyos-eac-ca.der
printf 'ENABLE_UKI=yes\nENABLE_ENROLL_LIMINE_CONFIG=yes\n' >etc/default/limine
echo 'boot():/EFI/Linux/ryoku_linux-cachyos.efi' >boot/limine.conf
echo normal >boot/EFI/Linux/ryoku_linux-cachyos.efi
b2sum boot/limine.conf | cut -d' ' -f1 >boot/EFI/limine/limine_x64.efi
printf '0000\1' >sys/firmware/efi/efivars/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c
printf '%s\n' '-----BEGIN CERTIFICATE-----' 'ZmFrZQ==' '-----END CERTIFICATE-----' >var/lib/sbctl/keys/db/db.pem
echo fake >sys/firmware/efi/efivars/db-d719b2cb-3d3a-4596-a3bc-dad00e67656f
echo 2 >sys/class/tpm/tpm0/tpm_version_major
touch sys/firmware/acpi/tables/IVRS
echo 1 >sys/class/block/test1/partition
echo 'root=/dev/mapper/root cryptdevice=UUID=abc:root rw' >proc/cmdline
echo first >proc/sys/kernel/random/boot_id
echo 7.3-cachyos >proc/sys/kernel/osrelease
echo linux-cachyos-eac >usr/lib/modules/7.3-cachyos-eac/pkgbase
echo kernel >usr/lib/modules/7.3-cachyos-eac/vmlinuz
echo loader >usr/lib/systemd/boot/efi/systemd-bootx64.efi.signed
cat >boots <<'BOOT'
BootCurrent: 0001
BootOrder: 0001,0002
Boot0001* Ryoku HD(1,GPT,x,0x800,0x400)/\EFI\limine\limine_x64.efi
Boot0002* Windows HD(1,GPT,z,0x800,0x400)/\EFI\Microsoft\Boot\bootmgfw.efi
BOOT
cat >usr/bin/mock <<'MOCK'
#!/bin/bash
set -eu
case ${0##*/} in
findmnt) echo /dev/test1 ;;
bootctl) echo /boot ;;
lsblk) if [[ $2 == PARTUUID ]]; then echo x; else echo test; fi ;;
sbctl)
 case "$1" in
 verify) echo '[{"is_signed":1}]' ;;
 list-files) ;;
 enroll-keys) cat /var/lib/sbctl/keys/custom/db/*.der >>/sys/firmware/efi/efivars/db-d719b2cb-3d3a-4596-a3bc-dad00e67656f ;;
 *) exit 1 ;;
 esac ;;
sbverify) echo 'signature 1'; if [[ -e /double ]]; then echo 'signature 2'; fi ;;
mkinitcpio) echo "$2" >"$4" ;;
pacman) [[ ! -e /missing || $2 != linux-cachyos ]] ;;
eac-status) [[ ! -e /fail ]] ;;
efibootmgr)
 case ${2:-} in
 '') cat /boots ;;
 --create-only) echo 'Boot0003* Ryoku Easy Anti-Cheat HD(1,GPT,x,0x800,0x400)/\EFI\ryoku-eac\systemd-bootx64.efi' >>/boots ;;
 --bootnext) echo "BootNext: $3" >>/boots ;;
 --delete-bootnext) sed -i '/BootNext/d' /boots ;;
 --bootorder) sed -i "s/^BootOrder:.*/BootOrder: $3/" /boots ;;
 *) exit 1 ;;
 esac ;;
*) exit 1 ;;
esac
MOCK
chmod +x usr/bin/mock
for cmd in efibootmgr findmnt bootctl lsblk pacman eac-status sbctl sbverify mkinitcpio limine-enroll-config; do
 ln -s mock "usr/bin/$cmd"
done
for cmd in bash cat sed cmp b2sum; do ln -s "/tools/$cmd" "usr/bin/$cmd"; done
# Never expose the host's /dev, /sys, /proc or EFI partition to this process.
run_eac() {
 bwrap --unshare-all --uid 0 --gid 0 --bind "$root" / --dev /dev --ro-bind /usr/bin /tools \
  --ro-bind /usr/lib /lib --ro-bind /usr/lib64 /lib64 --symlink usr/bin /bin \
  --clearenv --setenv PATH /usr/bin --setenv LD_LIBRARY_PATH /lib:/lib/x86_64-linux-gnu /usr/bin/ryoku secureboot eac "$@"
}
reject() { if run_eac "$@"; then echo "Unexpected success: $*" >&2; exit 1; fi; }
before=$(b2sum boot/limine.conf boot/EFI/limine/* boot/EFI/Linux/*)
touch missing
reject enable --yes
rm missing
echo 'BootNext: 0002' >>boots
reject enable --yes
grep -q 'BootNext: 0002' boots
sed -i '/BootNext/d' boots
mkdir -p boot/loader
echo other >boot/loader/loader.conf
reject enable --yes
grep -qx other boot/loader/loader.conf
rm boot/loader/loader.conf
touch double
reject enable --yes
rm double
run_eac enable --yes
grep -q '"pending":true' <<<"$(run_eac state)"
grep -qx 'BootOrder: 0001,0002' boots
reject confirm
run_eac disable
grep -q BootNext boots && exit 1
run_eac enable --yes
# Firmware consumes BootNext even if startup fails before the OS runs.
sed -i '/BootNext/d' boots
grep -q '"on":false,"pending":false,"trial":false' <<<"$(run_eac state)"
reject confirm
run_eac enable --yes
sed -i '/BootNext/d;s/BootCurrent: 0001/BootCurrent: 0003/' boots
echo second >proc/sys/kernel/random/boot_id
echo 7.3-cachyos-eac >proc/sys/kernel/osrelease
sed -n 's/^options //p' boot/loader/entries/ryoku-eac.conf >proc/cmdline
grep -q '"trial":true' <<<"$(run_eac state)"
touch fail
reject confirm
rm fail
grep -qx 'BootOrder: 0001,0002' boots
run_eac confirm
grep -qx 'BootOrder: 0003,0001,0002' boots
run_eac before-update
grep -qx 'BootOrder: 0001,0002' boots
echo updated >usr/lib/modules/7.3-cachyos-eac/vmlinuz
run_eac after-update
grep -qx updated boot/vmlinuz-linux-cachyos-eac
grep -qx 'BootNext: 0003' boots
reject confirm
run_eac disable
grep -qx 'BootOrder: 0001,0002' boots
[[ $before == "$(b2sum boot/limine.conf boot/EFI/limine/* boot/EFI/Linux/*)" ]]
echo "EAC trial, recovery, promotion and package refresh passed"
