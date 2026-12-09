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
- `linux-cachyos-eac`, `systemd-boot-cachyos-signed`, `cachyos-eac-signing-key`
  and `cachyos-settings` (the last one provides `eac-setup` and `eac-status`)
- The `CachyOS EAC CA` certificate enrolled in the Secure Boot database

## Setup

```bash
sudo pacman -S linux-cachyos-eac systemd-boot-cachyos-signed \
  cachyos-eac-signing-key cachyos-settings
sudo eac-setup          # CachyOS's guide handles Secure Boot key enrollment
sudo ryoku-eac-entry sync   # the helper's gate only passes once eac-setup is done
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
- To remove the menu entry: `sudo ryoku-eac-entry disable`. It never removes the
  packages or the EAC kernel.
