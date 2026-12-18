# Shinkigen

Shinkigen is the full-screen QML installer on the three offline images and
the [universal online image](../iso/README.md#universal-online-image).
It runs in Quickshell with Lithic and Ryoku.Blobs. Every image carries
the same text installer (`ryoku-tui`). It runs in a Wayland terminal first
and falls back to the Linux console.

The Ryoku-on-NixOS offline image runs it as well. That image installs one
prebuilt system from `/etc/ryoku/offline`, so its facts pin every answer to
the setup in `install-values.json` and the GUI offers nothing else.

Both interfaces use the edition's `ryoku-install` backend. The offline
images carry the artwork, translations, package repository and tools
needed for installation. Network access is optional.

## Layout

| Path | What |
|---|---|
| `gui/` | the Quickshell program (`qs -p installation/shinkigen/gui`) |
| `stage.sh` | adds Shinkigen to a staged archiso profile; `--check-payload` checks the baked repo |
| `packages.x86_64` | live-session packages appended to the staged list |
| `noextract.conf` | the `NoExtract` trim for those packages |
| `airootfs/` | overlay: `usr/local/bin/shinkigen-session`, `root/.zlogin` |
| `dev/run-dryrun.sh` | run the GUI on a dev machine without touching a disk |
| `dev/session-harness.sh` | prove the tty1 session's decisions with stubs |
| `dev/mock-backend` | fake `ryoku-install` the dry run plays |

## Art credits

Each statue's credit line is in `gui/core/Look.qml` and shows on screen with it.

| Path | What |
|---|---|
| `gui/art/hands/` | the two hands of Installing and Done (white ink engravings, drawn dithered by `shaders/handdither.frag`), generated for Ryoku |
| `gui/art/socials/` | Discord, YouTube, Reddit, X and Ko-fi logos from [Simple Icons](https://simpleicons.org) (CC0 1.0) |

## Building the ISO

```sh
installation/iso/build.sh
```

`build.sh` stages the normal profile, applies the edition variant
(`RYOKU_VARIANT=cachyos` works the same), then runs `stage.sh` on the staged
copy only. The image keeps its name (`ryoku`). `stage.sh`:

- appends Qt 6, `quickshell`, `qt6-imageformats` (the WebP art) and the fonts
  the GUI draws with (Material Symbols for Lithic's icons, Noto and Noto CJK for
  every language name and the kanji). All of them come from the official
  `[extra]` repo the live `pacman.conf` already has. Geologica and Martian Mono
  need no package: Lithic loads them from the baked docs tree;
- adds `noextract.conf` under `[options]` of the staged `pacman.conf`, so
  mkarchiso leaves out what the live session never uses: every Noto face but
  Regular, Medium and Bold of the scripts the 35 installer languages need,
  every Noto CJK face but the sans in those three weights, the Outlined and
  Rounded Material Symbols, and Qt's headers, static libraries, CMake files,
  translations and build tools;
- adds the text installer to the UEFI, BIOS and GRUB loopback menus (see
  below), keeping each edition's kernel and branding;
- lays `airootfs/` over the staged tree, so tty1 starts `shinkigen-session`
  instead of `ryoku-installer-session`. tty2 onward and the serial console stay
  plain root shells.

Every edit is checked after it is made, so a drifted base profile fails the
build. After the repo is baked, `stage.sh --check-payload` fails the build
unless `/usr/share/ryoku` carries `VERSION`, `CODENAME` and every file of the
GUI (art, compiled `shaders/*.qsb`). The payload comes from `HEAD`
(`git archive`), so commit the GUI first or build with `RYOKU_ISO_WORKTREE=1`
to try uncommitted work.

### Size

The added packages and their dependencies come to about 1030 MiB installed
(130 packages, 356 MiB as compressed packages). The trim leaves about 520 MiB of
that in the live root: Noto CJK keeps 55 of 299 MiB, Noto 6 of 107 MiB, Material
Symbols 8 of 32 MiB, and Qt drops about 140 MiB of developer files. The biggest
remaining parts are the Qt runtime and the FFmpeg codecs Qt Multimedia pulls in
through `qt6-multimedia-ffmpeg` (the Ryoku.Blobs plugin links Qt Multimedia).
Scaled by the same share from the compressed package sizes, the ISO grows by
about 150 MiB. Measured with `pacman -Si`/`pacman -Ql` against the patterns in
`noextract.conf`, not from a built image.

## Boot menu

| Entry | Cmdline | Starts |
|---|---|---|
| Ryoku Linux installer (default) | | the Shinkigen GUI |
| Ryoku installer (text) | `ryoku.installer=text` | the text installer |
| Ryoku installer (text) ... (safe graphics) | `nomodeset ryoku.installer=console` | the console TUI, no Wayland |
| ... (copy to RAM, slow USB) | `copytoram` | the Shinkigen GUI, image in RAM |

Arch and CachyOS provide these entries in systemd-boot (UEFI), syslinux
(BIOS) and GRUB loopback (Ventoy GRUB2 mode). Void provides equivalent
entries in Limine and Ventoy GRUB. Speech entries use the console.

## Boot chain

```
autologin root on tty1 (getty@tty1 autologin.conf)
  -> /root/.zlogin
  -> shinkigen-session
  -> cage -s -m last          (Wayland kiosk, one output)
  -> qs -p /usr/share/ryoku/installation/shinkigen/gui
  -> ryoku-tui bridge         (JSON lines over stdin/stdout)
  -> ryoku-install            (the backend, same as the text installer)
```

`shinkigen-session` exports the look (`LITHIC_MODE=dark`, `LITHIC_DESIGN=lithic`)
and the QML import path (the baked Lithic library and the prebuilt Ryoku.Blobs
plugin). The first start uses the GPU; a failed start is retried in software
(cage on pixman, Qt on Mesa's llvmpipe). `SHINKIGEN_LITE=1` (the GUI's
`Look.lite`, a lighter look) is set only when rendering really is software: the
software retry, no `/dev/dri/renderD*` node, or display adapters without 3D
(virtio-gpu whose kernel log says `features: -virgl`, bochs, cirrus, qxl,
vmwgfx with "Disabling 3D acceleration", a firmware framebuffer). A virtual
machine with virgl keeps the full look. The journal line for each start names
the machine (physical or virtual), whether it is lite, and why.

## Fallback and exit

What the session does when the GUI exits or stops:

| Event | Session |
|---|---|
| `ryoku.installer=text` on the cmdline | starts the text installer instead of the GUI |
| `ryoku.installer=console` | goes directly to the console TUI |
| exit 75 | keyboard layout changed: relaunches cage under the layout the bridge wrote to `/tmp/ryoku-xkb`, at most 5 times in a row (a 6th counts as a failure) |
| exit 76 | the GUI asked for the text installer (its Exit panel, or a dead bridge): starts it |
| exit 77 or 0 | leaves a root shell with the recovery notice |
| any other exit | a failed start: the next start is in software; after 3, the text installer |
| heartbeat older than 20 s | the GUI hung: the session stops it and counts a failed start |
| no GUI, cage, quickshell, `ryoku-tui` or DRM device | starts the text installer |

The heartbeat is `/run/shinkigen.alive`, which the bridge's `heartbeat` op
touches every 2 s while the GUI's render loop runs. The watchdog allows 60 seconds
for the first heartbeat and 20 seconds between subsequent beats. It stops cage, qs and
the bridge but not the install backend, which runs in a process group of its
own.

While an install holds `/run/ryoku-install.lock`, the session never starts a
second installer: every route to the text installer above relaunches the GUI
instead, which finds the running install and follows it.

Read session logs with `journalctl -t shinkigen -t shinkigen-gui` on Arch and
CachyOS, or read `/var/log/shinkigen.log` on Void. All three keep the backend
log at `/var/log/ryoku-install.log`.

`dev/session-harness.sh` runs the real session against a fake root with stub
`cage`, `qs`, `ryoku-tui` and `ryoku-installer-session` and checks every row of
the table, the watchdog (including that it spares a backend in its own process
group) and the lock rule. `installation/tests/iso-preflight.sh` runs it, plus
`tests/iso-shinkigen-stage.sh` for the staging.

## Dry run on a dev machine

```sh
installation/shinkigen/dev/run-dryrun.sh
```

Runs the GUI full screen on the current Wayland session with real, read-only
facts (disks, keymaps, locales) and every write turned into a no-op. The install
is played by `dev/mock-backend`. It builds `ryoku-tui` into a temporary
directory and imports Lithic from the checkout plus the Ryoku QML modules the ISO
ships (from `~/.local/lib/qt6/qml/Ryoku`; build them with
`ryoku/shell/plugin/build.sh ~/.local/lib/qt6/qml`). Ctrl+Q quits.

| Flag | Effect |
|---|---|
| `--windowed` | a normal window instead of full screen |
| `--cage` | run inside a nested cage window, like the ISO kiosk |
| `--fail-at <step>` | the mock install fails at that step (`partition`, `filesystems`, `mount`, `pacstrap`, `configure`, `bootloader`) |
| `--speed <x>` | mock install speed factor |
| `--release <version>:<codename>` | show that release (e.g. `2.0.0:Hyperion`) instead of the checkout's `VERSION` and `CODENAME` |

It refuses to run as root.

## Check the rendered installer

Run `bash installation/shinkigen/dev/smoke-headless.sh /path/to/live-root`
against a mounted ISO root, or pass `--checkout` with Cage, Quickshell,
Go and Ryoku.Blobs installed. Both paths use Bubblewrap, a headless display
and the mock backend. The test waits for a rendered Wayland buffer and two
heartbeats in both full and lite modes. The checkout path also needs
Bubblewrap overlay support.
