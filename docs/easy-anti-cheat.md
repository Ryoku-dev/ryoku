# Fortnite and Easy Anti-Cheat v2

Fortnite's Linux beta uses Easy Anti-Cheat v2. It checks the boot chain, not just
the running kernel, so a Ryoku box needs a second boot entry: the daily Ryoku
UKI is signed with your own key and EAC does not recognise it.

When the CachyOS EAC packages are installed, Ryoku adds a **Fortnite (EAC)**
entry to the Limine menu and keeps it across menu regenerations. It starts the
CachyOS-signed systemd-boot, which boots the EAC kernel with the options EAC
requires. Normal Ryoku entries are unchanged.

## Requirements

- CachyOS, or Arch with the CachyOS repositories enabled
- UEFI with Secure Boot enabled, TPM 2.0 and IOMMU enabled (VT-d / AMD-Vi)
- `linux-cachyos-eac`, `systemd-boot-cachyos-signed` and
  `cachyos-eac-signing-key` (`cachyos-settings` is only needed for `eac-status`)
- The `CachyOS EAC CA` certificate enrolled in the Secure Boot database

Do not run CachyOS's `eac-setup` on Ryoku: it refuses to run while
`ENABLE_UKI=yes` is set in `/etc/default/limine`, which is Ryoku's default.
The steps below are the same enrollment `eac-setup` performs, done manually
so the UKI entries stay untouched.

## Setup

```bash
sudo pacman -S linux-cachyos-eac systemd-boot-cachyos-signed \
  cachyos-eac-signing-key cachyos-settings

# Enroll the CachyOS EAC CA. The signing-key package already ships the
# certificate under sbctl's custom db directory; appending it signs the
# change with your Key Exchange Key, no Setup Mode needed.
sudo sbctl enroll-keys --append --partial db --custom --ignore-immutable

# If the firmware is in Setup Mode (no keys enrolled yet), enroll a full
# key set instead, then re-run the append above if needed:
#   sudo sbctl create-keys && sudo sbctl enroll-keys --microsoft --custom
# Warning: enrolling keys can make BitLocker ask for its recovery key and a
# TPM-bound LUKS disk ask for its passphrase. Have both at hand.

# Put the CachyOS-signed systemd-boot on the ESP (the alpm hook only copies
# it once the directory exists), then add the menu entry.
sudo install -Dm644 /usr/lib/systemd/boot/efi/systemd-bootx64.efi.signed \
  /boot/EFI/cachyos-eac/systemd-bootx64.efi
sudo ryoku-eac-entry sync
```

Optionally create the `CachyOS EAC` firmware entry for the reliable path
described under [Boot-key caveat](#boot-key-caveat):

```bash
esp_disk=$(lsblk -no PKNAME "$(findmnt -no SOURCE /boot)")
sudo efibootmgr --create --disk "/dev/$esp_disk" --part 1 \
  --label "CachyOS EAC" --loader '\EFI\cachyos-eac\systemd-bootx64.efi'
```

Reboot, then pick **Fortnite (EAC)** from the Limine menu. Verify from that
boot with `sudo eac-status`.

## Boot-key caveat

EAC verifies the TPM event log for an authority event naming the CachyOS EAC CA.
Firmware records that when it starts the CachyOS-signed systemd-boot directly.
Chainloading it from Limine is not guaranteed to produce the same event: if
`eac-status` from the menu-entry boot reports *"Boot was not verified by
CachyOS EAC CA"*, start the `CachyOS EAC` firmware entry from the UEFI menu
instead. That path skips Limine entirely and is the reliable one.

## Notes

- The EAC options (`lockdown`, `lsm`, `module.sig_enforce`, IOMMU, kexec) live
  only in the EAC entry's command line. They are not added to your normal boot.
- The helper restores `/boot/<machine-id>/linux-cachyos-eac/` because the UKI
  rebuild removes it, and creates the systemd-boot loader entry when the signed
  kernel and its initramfs are present.
- This systemd-boot serves only the EAC entry, so the helper pins
  `default cachyos-eac.conf` in `/loader/loader.conf` (other lines are kept).
  Normal Ryoku boots never go through it, so nothing else changes.
- If your normal command line selects an LSM stack (`lsm=...apparmor`), the
  EAC entry keeps it and adds the LSMs EAC requires, with a warning, instead
  of silently replacing it.
- The copied kernel, initramfs and loader entry carry a hash manifest
  (`/boot/<machine-id>/linux-cachyos-eac/.ryoku-eac-manifest`). Sync rewrites
  the loader entry every time and warns when the ESP copies drift from the
  recorded hashes.
- To remove the menu entry: `sudo ryoku-eac-entry disable`. The opt-out is
  persistent across menu rebuilds; `sudo ryoku-eac-entry enable` brings the
  entry back. Neither command removes the packages or the EAC kernel.
