# installation/backend/

`ryoku-install` is the script that actually installs Ryoku. The TUI collects the
answers, exports them as `RYOKU_*` environment variables, and runs this backend.
There is no archinstall and no JSON config: just plain bash doing the steps in
order, so you can read the whole thing top to bottom and follow exactly what
happens to the disk.

## Running it

```
RYOKU_DISK=/dev/nvme0n1 RYOKU_DISK_STRATEGY=whole \
RYOKU_HOSTNAME=ryoku RYOKU_USERNAME=ryo RYOKU_ROOT_MODE=locked \
RYOKU_PASSWORD_HASH="$(openssl passwd -6)" \
RYOKU_KEYMAP=us RYOKU_LOCALE=en_US.UTF-8 RYOKU_TIMEZONE=Europe/Madrid \
RYOKU_PROFILE=amd-nvidia RYOKU_BROWSER=firefox RYOKU_LOGIN_SHELL=fish \
./ryoku-install
```

It must run as root, on a UEFI machine with Secure Boot disabled, against a whole
disk of at least 32 GiB, with a working network connection (the install is
online-only). Set `RYOKU_ALLOW_SECUREBOOT=1` only if you have enrolled your own
keys; Limine ships unsigned and will not boot under enforced Secure Boot.

## Dry run

Set `RYOKU_DRYRUN=1` and nothing is written. Every destructive or system command
is printed with a `DRYRUN:` prefix instead of being run, and file writes show the
content they would produce. Preflight reports its checks and returns rather than
probing real hardware, so the full flow can be exercised on any machine without a
target disk. Secrets (the LUKS passphrase, the password hash) are never printed,
even in dry-run.
An `alongside` dry run must set `RYOKU_ESP_MODE=shared` or `dedicated`, because
preflight intentionally does not mount the real ESP to resolve `auto`.

```
RYOKU_DRYRUN=1 RYOKU_DISK=/dev/vda RYOKU_DISK_STRATEGY=whole RYOKU_HOSTNAME=ryoku RYOKU_USERNAME=ryo \
RYOKU_PASSWORD_HASH=x RYOKU_KEYMAP=us RYOKU_LOCALE=en_US.UTF-8 \
RYOKU_TIMEZONE=UTC RYOKU_PROFILE=vm RYOKU_REPO=/path/to/repo ./ryoku-install
```

## The RYOKU_* contract

Required:

| Variable              | Meaning                                                     |
|-----------------------|------------------------------------------------------------|
| `RYOKU_DISK`          | Target block device, e.g. `/dev/nvme0n1` or `/dev/sda`.    |
| `RYOKU_PASSWORD_HASH` | `openssl passwd -6` hash of the user password (no plaintext). |
| `RYOKU_DISK_STRATEGY` | `whole` (wipe the disk) or `alongside` (dual-boot; keeps existing partitions and chooses shared or dedicated ESP boot automatically). No default: an empty value aborts rather than risk a silent wipe. |
| `RYOKU_COMPOSITOR`        | Window manager to install, e.g. `hyprland`. Selects the `ryoku-desktop-<name>` variant package. |
| `RYOKU_COMPOSITOR_CONFIG_DIR` | The `~/.config` subdir that compositor owns (the TUI derives it from `wm.ConfigDir`, e.g. `hypr`); seeds the keymap and GPU pin. Empty means an unknown compositor and the install aborts. |
| `RYOKU_COMPOSITOR_GPU_PIN` | The render-pin file inside that dir the TUI derives from `wm.GpuPinFile` (`gpu.lua` on Hyprland). Empty means the compositor picks its own render device (niri) and the GPU-mode step skips. |

With defaults:

| Variable                  | Default            | Meaning                                  |
|---------------------------|--------------------|------------------------------------------|
| `RYOKU_HOSTNAME`          | `ryoku`            | Hostname.                                |
| `RYOKU_USERNAME`          | `ryoku`            | First account and desktop owner; always an administrator. |
| `RYOKU_BROWSER`           | `firefox`          | Browser key: `firefox`, `chromium`, `zen`, or `none`. The other browser packages are dropped (all of them for `none`); the installed pick becomes the XDG HTTP, HTTPS and HTML default without setting a Ryoku launcher override. |
| `RYOKU_LOGIN_SHELL`       | `fish`             | Login-shell key: `fish`, `zsh`, or `bash`. The account uses `/usr/bin/<key>` and the other two shell stacks are dropped. |
| `RYOKU_KEYMAP`            | `us`               | Console keymap (`vconsole.conf`).        |
| `RYOKU_LOCALE`            | `en_US.UTF-8`      | Locale (`locale.gen` + `locale.conf`).   |
| `RYOKU_TIMEZONE`          | `UTC`              | Zoneinfo `Region/City`, whole-hour offset such as `UTC-3`, or `auto` (IP geolocation). |
| `RYOKU_PROFILE`           | `vm`               | `amd-nvidia` \| `amd` \| `intel` \| `vm`. |
| `RYOKU_ESP_GIB`           | `1`                | Whole-disk ESP size in GiB (alongside boot is a fixed 2 GiB). |
| `RYOKU_ESP_MODE`          | `auto`             | Alongside boot target: `auto`, `shared`, or `dedicated`. Auto uses dedicated when the existing ESP has less than 8 MiB free. |
| `RYOKU_SWAP_GIB`          | `0`                | Swapfile size in GiB (0 disables it).    |
| `RYOKU_SUBVOL_SNAPSHOTS`  | `1`                | Create `@snapshots` -> `/.snapshots`.    |
| `RYOKU_SUBVOL_HOME`       | `1`                | Create `@home` -> `/home`.               |
| `RYOKU_SUBVOL_BACKUPS`    | `0`                | Create `@backups` -> `/.backups`.        |
| `RYOKU_REPO`              | `/usr/share/ryoku` | Repo payload on the live system.         |
| `RYOKU_ONLINE`            | `0` on offline media, otherwise `1` | Pacstrap from network mirrors when enabled. |
| `RYOKU_FULLNAME`          | empty              | Optional display name for the first account. |
| `RYOKU_ROOT_MODE`         | `locked`           | `locked` uses administrator `sudo`; `password` requires a separate root hash. |
| `RYOKU_ROOT_PASSWORD_HASH` | empty             | Separate SHA-512 crypt hash when `RYOKU_ROOT_MODE=password`. |
| `RYOKU_EXTRA_USERS_FILE`  | empty              | Optional six-field TSV account plan described below. |
| `RYOKU_HOME_LIMIT_BYTES`  | `0`                | Default byte limit for extra-user TSV rows with an empty limit field. |

The first account remains `RYOKU_USERNAME` for desktop deployment. Extra
accounts are read from `RYOKU_EXTRA_USERS_FILE`, one record per line:

```
name<TAB>fullName<TAB>role<TAB>perm,perm<TAB>sha512-crypt-hash<TAB>limitBytes
```

`role` is `admin` or `standard`. Permissions are `devices`, `audio`,
`virtualization`, or `containers`; `admin` is accepted only for an admin role.
Every account receives `devices` even when the TSV omits it: its `input` and
`video` groups are required by mouse remapping and panel brightness. Only
mapped groups that exist in the installed target are added, and standard
accounts never join `wheel`. Names, roles, permissions, hashes, duplicate
accounts, and non-negative limits are checked before the disk is changed and
again before account creation.

Every account gets a private Btrfs subvolume at `/home/<name>`, mode `0700`,
populated from `/etc/skel`. A non-zero account limit enables Btrfs quotas for
`/home` and applies that byte limit to the account subvolume. Root is locked by
default; its password is never copied from the first account.

The shell stacks are exact: Fish keeps `fish`; Zsh keeps `zsh`,
`zsh-autosuggestions`, `zsh-history-substring-search`,
`zsh-syntax-highlighting`, and `ryoku-oh-my-zsh`; Bash keeps `blesh`. Bash
itself and the shared terminal tools (`starship`, `fastfetch`, `zoxide`, `fzf`,
`eza`, `bat`, and `mise`) remain installed with every choice.

Encryption (set together):

| Variable                | Meaning                                              |
|-------------------------|-----------------------------------------------------|
| `RYOKU_ENCRYPT`         | `1` to encrypt root with LUKS2.                     |
| `RYOKU_LUKS_PASSPHRASE` | The LUKS passphrase (required when encrypting).     |

Secure Boot (Arch and CachyOS):

| Variable           | Meaning                                              |
|--------------------|------------------------------------------------------|
| `RYOKU_SECUREBOOT` | `1` to make the machine's keys and sign its boot files, so Secure Boot can be turned on afterwards. Enrolls the keys too when the firmware is in Setup Mode. An install sharing another system's boot partition is left unsigned. |

Other (all optional, env-only):

| Variable                  | Meaning                                                              |
|---------------------------|----------------------------------------------------------------------|
| `RYOKU_DROP_PACKAGES`     | Comma-separated package names removed by installer choices. The backend adds both losing browsers and both losing shell stacks, filters the full set from pacstrap and AUR sources, then records it in the doctor's provisioning ledger. |
| `RYOKU_OPTIONAL_DOWNLOADS` | Comma-separated opt-in apps: `valen`, `omp`, `claude-code`, `codex`, `pi`, `opencode`. They require internet, use pinned upstream releases with SHA-256 verification, and install for the primary user. |
| `RYOKU_GPU_MODE`          | Hybrid-GPU render mode, **consumed** after driver install: `offload` (iGPU-first default), `sync` (pin the dGPU as primary), `vfio` (pin the iGPU alone, freeing the dGPU for a VM). Applied with `ryoku-gpu mode` to the user's render pin, the file named by `RYOKU_COMPOSITOR_GPU_PIN` (empty, as on niri, skips the step: that compositor picks its own device). |
| `RYOKU_REGION_START` / `RYOKU_REGION_END` | For `alongside`: the exact start/end SECTORS of the free region the TUI's probe chose. The backend places the boot + root partitions there and re-validates the range is still free before writing. Omitted -> the backend picks the largest free region itself. |
| `RYOKU_RECLAIM_LEFTOVERS` | `1` lets `alongside` DELETE *unmounted* partitions labeled exactly `ryoku`/`ryokuboot` (leftovers of a prior failed run). Without it, finding such partitions aborts the install (they may be a working Ryoku install). The TUI sets it after the typed `ERASE` ack. |
| `RYOKU_WIPE_CONFIRMED`    | `1` lets `whole` wipe a non-empty disk (the TUI's typed `ERASE` ack). |
| `RYOKU_REBOOT`            | Non-empty reboots after a successful install.                        |
| `RYOKU_SKIP_AUR`          | Skip the optional AUR set (unattended / CI install).                 |
| `RYOKU_ALLOW_SECUREBOOT`  | `1` to install despite firmware Secure Boot being on (Limine is unsigned). |
| `RYOKU_ALLOW_DIRTY_NTFS`  | `1` to install alongside a hibernated / Fast-Startup Windows volume anyway (the gate otherwise refuses: Windows Startup Repair can rewrite the table on its next boot). |
| `RYOKU_DRYRUN`            | Print destructive commands instead of running them (see Dry run).    |

## Disk strategies

`RYOKU_DISK_STRATEGY` picks how the target is laid out:

- `whole` wipes the disk and writes a fresh GPT: a `RYOKU_ESP_GIB` GiB ESP
  (FAT32, label `BOOT`) plus a Btrfs root taking the rest. A disk that already
  holds partitions needs `RYOKU_WIPE_CONFIRMED=1` (the TUI sets it after the
  typed `ERASE` ack); a blank disk installs without it.
- `alongside` keeps every existing partition. It creates one 2 GiB FAT32 boot
  partition plus the Btrfs root in the chosen free region. With at least 8 MiB
  free on the existing ESP, the boot partition is an XBOOTLDR and a static
  Limine hop is backed up and added under `/EFI/ryoku` on the shared ESP. When
  the existing ESP is too full, the same 2 GiB partition becomes a dedicated
  Ryoku ESP: loader, kernels and menu stay there and the existing ESP is never
  mounted read-write or modified. Windows or another OS is chainloaded by its
  ESP PARTUUID, and its original firmware entry remains unchanged. A recorded
  non-Windows entry is restored by the packaged post-update hook after Limine
  regenerates the menu. `RYOKU_ESP_MODE` may force either path; the TUI uses
  `auto`.
  Partitions labeled exactly `ryoku`/`ryokuboot` that are verified failed-run
  debris (no filesystem, an empty/kernel-less boot FAT, or an `@`-less Btrfs)
  abort the install unless
  `RYOKU_RECLAIM_LEFTOVERS=1` (the TUI's typed `ERASE` ack) is set, which deletes
  the *unmounted* ones so re-runs never stack partitions; a mounted one, a living
  install (even carrying our label), or a partition it cannot inspect is always
  left alone.

  Minimum free region for `alongside` is `2 + 20 + RYOKU_SWAP_GIB` GiB -- a 2 GiB
  boot partition plus a 20 GiB root floor (the base + dev + desktop closure with
  headroom for AUR builds and snapshots). Make room first by carving an existing
  partition (the TUI's carve view shrinks it in place).

## Online and offline installs

Universal media run with `RYOKU_UNIVERSAL=1` and `RYOKU_ONLINE=1`. The
installer sends the selected target separately from the live image.

| `RYOKU_VARIANT` | `RYOKU_KERNEL` | Installed system |
|---|---|---|
| `plain` | `linux` | Arch, with its stock kernel first |
| `plain` | `linux-cachyos` | Arch with the CachyOS kernel and headers, with stock Linux as a fallback |
| `cachyos` | `linux-cachyos` | Full CachyOS with its own repositories and LTS kernel |

On Arch, `RYOKU_CACHYOS_LAYER=1` adds the optional gaming bundle on an
x86-64-v3 CPU while keeping the chosen default kernel. If a required NVIDIA
module is unavailable for the CachyOS kernel, setup keeps stock Linux first.
Arch repositories have priority on both Arch targets. The universal backend
checks signing keys and resolves the base, selected desktop and kernel
together against fresh package databases before partitioning.

The backend installs either way, keyed on `RYOKU_ONLINE`:

- **Offline (the ISO default).** The live ISO bakes the entire package closure
  (base, every hardware profile, dev, the CachyOS layer, the Ryoku desktop, and
  the AUR set) into one `file://` `[offline]` repo
  (`installation/iso/offline-repo.sh`). The image records `mode=offline` in
  `.payload`. Before partitioning, the backend checks the index and the size
  of every package it lists. With `RYOKU_ONLINE=0`, `lib/offline.sh` points pacstrap and
  every in-chroot transaction at that repo, so the install needs no network. The
  base lays first; the desktop, GPU drivers, and AUR toolset each install as
  separate chroot transactions, so one bad package cannot take the base down.
- **Online.** With no baked repo (or `RYOKU_ONLINE=1`), the base, desktop, and
  dev toolchains download from the Arch mirrors and the signed `[ryoku]` repo.
  pacstrap runs with its own pacman configuration
  (`/tmp/ryoku-online-pacman.conf`): the live `/etc/pacman.conf` plus
  `[multilib]` and `[ryoku]` (and `[cachyos]` above `[core]` on the CachyOS
  edition), since the base set needs all of them; the installed system keeps
  `[multilib]` enabled ahead of `[ryoku]`. The Ryoku release key is
  trusted in the live keyring first, because pacstrap verifies against it. A
  package no configured repository serves stops the install at once with the
  missing names and the repositories searched, never as a mirror or Wi-Fi
  problem. The installer probes DNS and HTTP reach *before* the disk is touched
  and fails early with plain guidance if it cannot reach them (a dead-CMOS clock
  that breaks TLS is auto-corrected from the mirror's own clock).

An offline install trusts the baked packages (vetted over TLS at ISO-build time,
`SigLevel = Never` for the local repo) and re-verifies against real keyrings on
the target's first online update. The baked set is a snapshot, so run `ryoku
update` after first boot to pull current packages.

## Progress protocol

The backend streams its log to stdout. To drive the staged rows in the TUI it
also prints sentinel lines:

```
@@RYOKU_STEP <id>
```

at the start of each stage, with `<id>` in order: `partition`, `filesystems`,
`mount`, `pacstrap`, `configure`, `bootloader`. On success it prints
`@@RYOKU_DONE` and exits 0. On any failure it exits non-zero without printing
`@@RYOKU_DONE`.

## Layout

`ryoku-install` is the entrypoint; it sets defaults, validates the required
variables, prints the sentinels, and calls the stage functions in order. The
stages live in `lib/`, split by concern (see `lib/README.md`). The `configure`
stage runs two: the chroot config (`chroot.sh`) then the desktop install
(`deploy.sh`: add the `[ryoku]` repo, `pacman -S` the Ryoku packages, then
`ryoku materialize`), both under the one `configure` sentinel. After the
bootloader and AUR steps, `ryoku_bootloader_finalize` promotes the Limine menu
to the tool-managed UKI tree when its hook is installed. Shared-ESP alongside
mode maintains its two-stage menu; whole-disk and dedicated-ESP mode use the
normal ESP-root menu. `snapshots.sh` then wires Btrfs snapshots.

## What it consumes from the repo

At `$RYOKU_REPO` the backend reads:

- `.payload` records the package channel. A testing image uses the testing
  repository for online installs and for updates after an offline install.
  Release images and older media without the field use stable. The backend
  checks the channel before partitioning and records it in the installed
  system's `/var/lib/ryoku/channel-intent` for recovery.
- `system/packages/base.packages` for the pacstrap set, plus the matching
  section of `system/packages/hardware.packages` for microcode and GPU drivers.
- `system/boot/limine/limine.conf` (branding) and `default.conf` (cmdline
  template with the `@@CMDLINE@@` token), `system/boot/mkinitcpio/ryoku.conf`
  (HOOKS drop-in), and `system/boot/plymouth/ryoku/` (the splash theme). Each
  has a built-in fallback so a dry run works even before those files exist.
- During the `configure` stage (after the chroot config, no separate sentinel) it
  installs the Ryoku desktop from the signed `[ryoku]` pacman repository: it adds
  `[ryoku]` to the target `pacman.conf`, copies the live mirrorlist in, imports the
  release key from `release/packages/ryoku-keyring` (`pacman-key --populate ryoku`),
  `pacman -S`es the desktop set (`ryoku-keyring ryoku-desktop` -- the ryoku-desktop
  umbrella version-pins and pulls every monorepo component), then runs `ryoku
  materialize` as the user to lay
  `~/.config` from `/usr/share/ryoku/config`. A few unpackaged bits are still
  seeded from the payload: the brand assets, the wallpaper collection,
  `ryoku/apps/npm/npmrc`, the neovim `.desktop`/mimeapps editor defaults, and the
  qylock bundle plus `ryoku/lockscreen/{sddm/setup,install-qylock}` (run in the
  chroot); the home is then chowned. Online-gated and best-effort; `RYOKU_DRYRUN`
  is passed through and missing sources are skipped.

The backend enables `sddm`, `NetworkManager`, `bluetooth`, and `rtkit-daemon`.
When `RYOKU_GPU_MODE` is set it applies the pick once here via `ryoku-gpu mode`
(writing the user's `hypr/gpu.lua`); first-login autostart otherwise runs
`ryoku-gpu persist` and `ryoku-monitor`, so those are not run here.
