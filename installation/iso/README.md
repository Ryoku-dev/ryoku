# installation/iso/

Ryoku has separate offline media for Arch, CachyOS and [Void](../../void/README.md).
One universal image downloads the selected system during installation.
All four images start Shinkigen by default and include the same two ways
to run the text installer.

## What it does at boot

1. The kernel and the archiso initramfs bring up the live system from the
   squashfs.
2. `agetty` logs root in automatically on the first console (tty1), with no
   password.
3. The login shell runs `shinkigen-session`, which starts the full-screen
   Shinkigen installer: a Wayland kiosk (`cage`) running a Quickshell program
   (`qs -p /usr/share/ryoku/installation/shinkigen/gui`). It talks to the text
   installer's own engine through `ryoku-tui bridge`. See
   `installation/shinkigen/README.md`.
4. The installer collects your answers and hands them to the backend
   (`ryoku-install`). The selected backend checks the plan, creates the file
   systems, installs the target and configures its bootloader.

The text installer is the same `ryoku-tui` as before: `ryoku-installer-session`
starts a kiosk (`cage`, software rendering) running a terminal (`foot`) that
runs it. tty1 switches to it when you pick a "Ryoku installer (text)" boot
entry, when the GUI asks for it, or when the GUI cannot start (three failed
starts, a stopped heartbeat, no display device), but never while an install is
running: then the GUI relaunches to follow it. The reason for `cage` + `foot`
instead of the bare kernel console is color: the kernel VT has 16 colors and no
Nerd Font glyphs, so the TUI would fall back to plain ASCII. `foot` gives it a
truecolor terminal with the JetBrains Mono Nerd Font, which is what the TUI is
designed for. If the graphical terminal fails to start, the same TUI runs
on the console. The safe graphics entry goes straight to the console
with `ryoku.installer=console`. A clean quit from either installer returns
you to a root shell.

The serial console (ttyS0) and any other VT stay a plain root shell, so headless
or recovery use still works: set the `RYOKU_*` answers and run `ryoku-install`
by hand (the payload it reads is at `/usr/share/ryoku`).

## Universal online image

Build with `RYOKU_VARIANT=universal installation/iso/build.sh`. Add
`--stage-only` to inspect the profile without building the image. The
`build-iso-online.yml` workflow creates a signed `ryoku-online-iso` artifact.
On a stable tag it waits until the Arch and Void channels serve that release,
then publishes the image and `latest-universal.json`. The image installs the
current packages, so the release ledger does not list it for rollbacks.

The live system boots stock Arch with the installer, its artwork and the
tools required to fetch packages. It carries no offline package repository.
Connect on **Network**, then select **System** in Shinkigen or **System and
kernel** in the text installer. Changing the target clears the previous
disk plan, credentials and erase confirmation.

| System | Kernel choices | What gets installed |
|---|---|---|
| Arch Linux | Linux or CachyOS | Arch with Arch repository priority. Choosing CachyOS keeps Linux as a fallback. |
| CachyOS | CachyOS | CachyOS repositories, kernels, hooks and tuning. |
| Void Linux | Linux or CachyOS | Void with runit. Choosing CachyOS enables third-party UniversalRepository updates and keeps the stock Void kernel as a boot option. |
| NixOS | Default, Latest or Zen | The newest Ryoku-on-NixOS version that passed a test install, with its matching nixpkgs revision. |

For Void, the installer downloads the selected UniversalRepository archives
and verifies their signatures and checksums before partitioning. This step
requires 1 GiB of available RAM and caches up to 384 MiB. The installer reuses
the verified downloads on the target. Other packages still need a working
network connection during installation.

**NixOS erases one entire disk.** Type its exact device path to confirm.
With at least 7 GiB of free memory it needs a disk of 40 GiB. With 4 to 7 GiB
free, which is what a computer with 8 GB has, it needs 57 GiB. The native
installer supports one administrator and unencrypted Btrfs here. With enough
memory the live session validates the configuration in a temporary compressed
RAM store before partitioning; with less, that store goes on the disk. It leaves any existing swap devices alone and releases the
store when the installer exits.
The other targets retain their own partitioning and account options.

A testing image asks `iso.ryoku.dev` which Ryoku-on-NixOS version to install, so a
fix there also reaches images that are already on a USB stick. `nixos-pin.yml`
installs each new `unstable-dev` commit in a VM from the newest universal
image, boots the result, then signs and publishes
`stable/nixos-testing-1.pin.asc`. A commit that fails is not published, and the
CI channel gets a message. The image checks the signature against the Ryoku
release key. Without a network answer, with a bad signature or with an older
date, it installs the version in `online/nixos-testing.pin`.

A stable image works the same way with `stable/nixos-stable-1.pin.asc` and
Ryoku-on-NixOS `main`. The workflow skips `main` until its `VERSION` is 2.0, and
the installer offers NixOS on a stable image only when that file exists. So
NixOS appears on its own, also on stable images that are already out.
`stable/nixos-stable.js` tells the website the same.

- **Refresh the built-in version:** copy the published file's three lines into
  `online/nixos-<channel>.pin`. Images built from then on carry it.
- **Change the arguments `online/nixos.sh` passes to the NixOS installer:** raise
  the number in the file name there and in `nixos-pin.yml`. Older images keep
  the last version that works with them.
- **Try a version yourself:**
  `installation/tests/install-vm-nixos.py --iso ISO --pin FILE --work DIR`.

Ryoku-on-NixOS also builds an offline image of its own: run its `nix-iso.yml`
on `main` with `variant=offline` and `publish=false`. `publish-nixos-iso.yml`
here picks up that run's artifact, signs it with the release key and publishes
it with `stable/latest-nixos.json`, so the port holds neither the R2 keys nor
the signing key. It checks every three hours and on each `unstable-dev` push.

A testing build follows the testing package repositories and the NixOS
`unstable-dev` track. A stable build follows the stable repositories and
the NixOS `main` track. The live kernel never determines the target kernel.

## Offline Arch and CachyOS images

`build.sh` takes `RYOKU_VARIANT` (default `plain`) and bakes the choice into the
airootfs at `/usr/share/ryoku/variant`. Both variants are fully offline (the
package closure is baked into a `file://` `[offline]` repo) and use the same TUI
and backend:

- **plain** is the Arch edition. Its live system boots `linux`, and its target
  installs Arch plus the Ryoku desktop.
- **cachyos** is the CachyOS edition from the live kernel onward. In the
  throwaway profile, `stage-variant.sh` replaces `linux` with
  `linux-cachyos`, adds `cachyos-keyring`, the CachyOS mirrorlists,
  `cachyos-hooks`, and `chwd`, places generic `[cachyos]` above `[core]`, and
  rewrites the mkinitcpio and UEFI, BIOS, GRUB, and syslinux boot paths. The ISO
  application name and `/etc/motd` identify the CachyOS edition.

The installed CachyOS target also resolves against generic `[cachyos]` above
Arch's repositories. It receives the CachyOS kernel pair, repositories, tuning,
hooks, tools, and identity, with the Ryoku desktop on top. The install remains
fully offline. On the first full update, CachyOS's target repository
configuration moves CPUs with a supported optimized tier onto that tier's
builds.

`stage-variant.sh` only edits the staged profile copy. The committed profile
remains generic, and staging the plain variant leaves it byte-for-byte
unchanged.

CI builds both variants from the same tree: `build-iso.yml` (plain) and
`build-iso-cachyos.yml` (cachyos) each call the reusable
`build-iso-reusable.yml`. Separate workflows keep independent run counters, so
the tracking id is per variant (plain `r164`, cachyos `r1`), and each publishes
its own `latest*.json` pointer to R2 on release. Builds on `unstable-dev`
use testing packages and only upload workflow artifacts. The installed
target follows the package channel stamped into the image, even offline.

## What is baked in

The committed profile holds only the live environment definition. The installer
itself and the repo payload are added by `build.sh` at build time, so binaries
are never committed here.

Live environment packages (`packages.x86_64`): the base system and kernel, the
archiso boot hooks, both bootloaders (syslinux for BIOS, systemd-boot for UEFI),
the backend toolchain (partitioning, filesystems, pacstrap, Limine),
NetworkManager + iwd for Wi-Fi, and `cage` + `foot` + the Nerd Font for the
text installer session. `installation/shinkigen/stage.sh` appends the GUI's
packages to the staged copy (Qt 6, `quickshell`, Noto fonts, Material Symbols;
`installation/shinkigen/packages.x86_64`) and trims their fonts and Qt
developer files with `NoExtract` (`installation/shinkigen/noextract.conf`).
There is no Go toolchain on the ISO: the TUI ships prebuilt.

The target system's own packages are not in this list. The backend installs them
with `pacstrap` from `system/packages` at install time.

## On-ISO layout

What `build.sh` places into the image:

```
/usr/local/bin/ryoku-tui                  the prebuilt installer TUI (Go)
/usr/local/bin/ryoku-install              wrapper: execs the backend below
/usr/local/bin/ryoku-installer-session    the cage + foot + ryoku-tui launcher (text)
/usr/local/bin/shinkigen-session         the cage + quickshell GUI launcher (tty1)
/usr/local/lib/ryoku/backend/ryoku-install   the real backend script
/usr/local/lib/ryoku/backend/lib/*           the backend's library (sourced)
/usr/share/ryoku/                         the repo payload (RYOKU_REPO)
```

The backend finds its `lib/` by resolving the real path of its own script, so the
real script and its `lib/` must live together. They do, under
`/usr/local/lib/ryoku/backend`. The `/usr/local/bin/ryoku-install` wrapper just
`exec`s the real script, so `realpath` still points at the backend directory and
the library is found. The installer session exports `RYOKU_REPO=/usr/share/ryoku`
and `RYOKU_BACKEND=ryoku-install`, which is how the TUI locates both the payload
and the backend on `PATH`.

## Building it

`build.sh` does everything: it stages a throwaway copy of this profile, applies
the selected edition with `stage-variant.sh`, adds the Shinkigen GUI with
`installation/shinkigen/stage.sh`, builds the TUI from `../tui`, bakes the TUI,
backend, and repository into the staged airootfs, checks that the payload
carries the whole GUI (`stage.sh --check-payload`), and then runs `mkarchiso`.
The committed profile is never modified.

Requirements on the build host: `go` (the TUI and Go daemons), `cmake`, `ninja`,
and the Qt6 development libraries (qt6-base, qt6-declarative,
qt6-shadertools; the Ryoku.Blobs plugin), `archiso` (for `mkarchiso`), `curl`
and `bsdtar`, and root (mkarchiso needs it).

Before a CachyOS build invokes `mkarchiso`, it establishes CachyOS package trust
on the build host without a keyserver. It fetches `cachyos-keyring` over TLS,
checks the package SHA-256 against the generic repository metadata, verifies
the pinned fingerprint
`882DCFE48E2051D48E2562ABF3B607488DB35A47`, installs the keyring files, and
runs `pacman-key --populate cachyos`. A mismatch stops the build.

```
cd installation/iso
./build.sh
```

The ISO lands in `installation/iso/out/`. To stage everything but stop before
`mkarchiso` (useful without root):

```
./build.sh --stage-only
```

The payload under `/usr/share/ryoku` is baked from `HEAD`. To test uncommitted
work, bake the working tree instead (no commit is made):

```
RYOKU_ISO_WORKTREE=1 ./build.sh
```

If `mkarchiso` is missing, `build.sh` stages the profile and prints the exact
command to finish by hand:

```
sudo --preserve-env=SOURCE_DATE_EPOCH mkarchiso -v -w work -o out ./staging/profile
```

Output, work, and staging directories live under `installation/iso/` and are
git-ignored, as is the package cache the offline bake keeps per variant
(`offline-cache-plain`, `offline-cache-cachyos`) so a rebuild downloads only
what changed.

`tests/iso-variant-stage.sh` is the focused gate for this split. It checks that
plain staging is unchanged and CachyOS staging has the expected packages,
repository order, kernel boot paths, edition labels, and idempotent output.
`tests/iso-shinkigen-stage.sh` does the same for the Shinkigen layer on both
editions (boot entries, packages, `NoExtract`, the tty1 session), and
`installation/shinkigen/dev/session-harness.sh` checks the session's fallback
decisions. `installation/tests/iso-preflight.sh` runs them with the other ISO
gates.

## Booting it

Write the ISO to a USB stick with `dd` (or **Rufus in DD mode** on Windows):

```
dd if=ryoku-<date>-x86_64.iso of=/dev/sdX bs=4M status=progress oflag=sync
```

**Ventoy is supported.** Ventoy does not write the ISO to a disk; it presents the
ISO file as a virtual block device. In UEFI it hooks the firmware block-I/O
protocol and chainloads the ISO's own systemd-boot; once the kernel is up its
initramfs hook recreates the mapping with device-mapper (`vtoydm`/`dmsetup`). The
virtual device carries the ISO's own label, so archiso's `archisosearchuuid`
finds the squashfs and the live session runs the same as a raw `dd` write. The
boot entries carry `cow_spacesize=1G`, so the live writable overlay is a 1 GiB
tmpfs (larger than archiso's 256 MiB default, which a long install can exhaust
into "no space left" errors). Ventoy's default (normal) mode is the primary
path for this systemd-boot ISO. When that device-mapper injection fails on a
given firmware -- archiso then waits for a medium that never appears and drops to
an initramfs rescue prompt where the USB keyboard is often dead -- boot the ISO
in Ventoy's **GRUB2 mode** (its secondary boot menu, or `Ctrl+r`). That mode
reads `grub/loopback.cfg` from the image and boots by file with `img_dev`/
`img_loop` instead of a label search, so `archiso_loop_mnt` mounts the ISO
directly. A raw `dd` / Rufus-DD write to a dedicated stick is the last resort if
a machine's firmware balks at Ventoy's shim entirely.

All three boot paths (UEFI systemd-boot, BIOS syslinux, GRUB loopback) expose
the same four entries; the default is always the first. `build.sh` adds the
text installer entries to the staged copy (`installation/shinkigen/stage.sh`):

1. **Ryoku Linux installer** -- the Shinkigen GUI, with kernel mode-setting on.
   The installed NVIDIA system already gets `nvidia_drm.modeset=1` on its own
   cmdline; this is the live-image default.
2. **Ryoku installer (text)** -- the text installer: the same boot with
   `ryoku.installer=text` on the cmdline, which `shinkigen-session` turns into
   `ryoku-installer-session`. Use it when the GUI does not start or you prefer
   the TUI.
3. **Ryoku installer (text) … (safe graphics)** -- the text installer with
   `nomodeset`. Use it when the screen goes black or garbled at boot; some laptop
   GPUs need it to reach an installer at all.
4. **… (copy to RAM, slow USB)** -- the GUI with `copytoram`, loading the whole
   image into RAM before boot so the install runs without the stick. Slow to
   start on a slow stick, but resilient to a flaky or removed drive.

## Reproducibility

`build.sh` pins every timestamp-bearing step to the commit's committer date via
`SOURCE_DATE_EPOCH` (from `git log -1 --pretty=%ct`), which `mkarchiso`, `tar`,
`gzip`, and the squashfs writer all honor; `profiledef.sh` reads the same value
for `iso_label` (`RYOKU_<YYYYMM>`) and `iso_version` (`<YYYY.MM.DD>`). The three
prebuilt Go binaries (the TUI, `ryoku-shell`, `ryoku-hub`) build with
`-trimpath`, `-ldflags '-s -w -buildid='`, and `CGO_ENABLED=0`, and each module
pins its compiler with a `toolchain` line, so a fixed commit plus toolchain
yields byte-identical binaries. After `mkarchiso` finishes, `build.sh` writes
`SHA256SUMS` next to the ISO.

What is deterministic *when*: given the same commit and Go toolchain, the staged
tree and the prebuilt binaries are byte-identical -- this is exactly what
`installation/tests/iso-stage-check.sh` verifies (it stages twice and diffs).
The *packages* baked into the image are not deterministic by default: the build
pulls whatever the live Arch mirrors serve that day, so an image built weeks
later differs by upstream churn. Set `RYOKU_ISO_REPRO=1` to repoint the staged
`pacman.conf`'s `[core]`/`[extra]` at the Arch Linux Archive snapshot dated from
the commit (`archive.archlinux.org/repos/<YYYY/MM/DD>`), freezing the exact
package versions. Reproducible here means *frozen*, not *latest* -- use it only
to reproduce a specific historical ISO, never for a normal release build.

## Version skew: the ISO vs the [ryoku] repo

A live ISO is a snapshot: it bakes the repo payload (`/usr/share/ryoku`) and the
prebuilt binaries from one commit, but the target it installs pulls Ryoku
packages from the live `[ryoku]` pacman repo, which keeps moving. Two mechanisms
keep an old ISO usable against a newer repo:

- **Payload stamp.** `build.sh` writes `/usr/share/ryoku/.payload` with the
  commit hash, commit date, and `VERSION` (e.g. `0.4.7-beta.17`) the image was
  built from, and fills the same values into the live `/etc/motd`. The install's
  deploy step reads the stamp and warns -- never fatally -- when the baked
  payload's version has drifted from the `ryoku-desktop` version the live repo
  now serves, so a months-old USB stick surfaces the skew instead of silently
  mixing eras.
- **Umbrella-package indirection.** The deploy step installs the umbrella meta
  packages (`ryoku-keyring`, `ryoku-desktop`) rather than a hand-listed set. The
  umbrella PKGBUILD version-pins every monorepo component, so an old ISO that
  only knows the umbrella name still survives component renames, splits, and
  additions in a newer repo -- the indirection absorbs the churn.
