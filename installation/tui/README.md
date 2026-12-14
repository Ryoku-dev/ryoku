# installation/tui/

`ryoku-tui` is the Ryoku installer front-end: a full-screen terminal app that
collects the install choices and hands them to the `ryoku-install` backend. It is
a Go program built on **Bubble Tea v2** (`charm.land/bubbletea/v2`), with
`lipgloss/v2` for styling, `harmonica` for the spring animations, `qrterminal`
for the on-screen QR codes, and `sahilm/fuzzy` for the picker filters. There is
no Go toolchain on the ISO; `iso/build.sh` ships the binary prebuilt.

## Main files

- **`main.go` is pure UI.** Screens, layout, the wizard state machine, the
  palette and glyphs, and all the layout math. It never shells out.
- **`system.go` is the only file that touches the machine.** The live lists for
  the pickers (keymaps, locales, time zones, disks, Wi-Fi), hardware detection,
  the small live actions (apply a keymap, join Wi-Fi), and the streamed handoff
  to the backend. Every `exec.Command` lives here.
- **`password.go` hashes the password**, in-process: sha512-crypt (`$6$`) written
  against its specification, so the one step of the wizard that cannot fall back
  needs no tool, no `PATH` and no readable live medium. It used to run
  `openssl passwd -6`, and a live session where that child process could not run
  left a user stuck at the password screen with a perfectly good password.
  `password_test.go` pins it to the published vectors and to the C library's own
  `crypt(3)`, which is what verifies the hash at every later login.
- **`apps.go` is the product-choice table**: the three browsers plus None, the three
  login shells and their package stacks, the keep/remove app rows (packages,
  defaults, and the REQUIRED reason each required row refuses to drop), the
  flattened checklist rows the `apps` step renders, and the summary Review
  shows. Membership follows the release's own tables (`ryokumanifest.Apps()`,
  the feature map in `tests/shell-tool-availability.sh`); hard depends of
  `ryoku-desktop` are deliberately absent because they back required surfaces.
- **`universal.go` defines the online targets** shared by the terminal sessions
  and Shinkigen. `bridge.go` serves the choices and validates the answers before
  handing them to the same backend.

`system.go`'s `installEnv` builds the `RYOKU_*` environment the backend reads;
that contract is documented in `../backend/README.md`.

## The step flow

The wizard (`steps()` in `main.go`) walks these steps in order:

`keyboard -> locale -> timezone -> network -> hardware -> profile -> gpu ->
compositor -> browser -> login-shell -> file-manager -> Gaming ->
Apps & tools -> diskpick (target disk) -> disk (strategy) -> partitions
(layout) -> hostname -> administrator account -> root account -> other people
-> encryption -> review`

When the image variant is `universal`, the installer asks for the system and
kernel after Network. Arch and Void offer their stock kernel or the CachyOS
kernel. The second option on Void enables UniversalRepository updates and
keeps the stock kernel as a fallback. CachyOS offers its own kernel. NixOS
offers Default, Latest and Zen. Changing the selection retains the language,
time and network choices and clears the previous install plan.

Shinkigen reads `targets` from `facts`, then sends the selected ID in a new
`facts` request with the current keymap. The response contains the choices
and disks for that target. The matching ID must be present in `answers.target`
at install time. The bridge derives the distribution and kernel from that ID.

NixOS supports a base keyboard layout, Firefox or Chromium, Fish or Zsh,
and a subset of the app list. It creates one administrator and uses its
native disk layout with no encryption. Both BIOS and UEFI use a whole disk of
at least 40 GiB. Review requires typing the exact device path even on a blank
disk. The graphical installer passes that text in `answers.confirmDisk`.

Gaming appears on the Arch, CachyOS, and Void images, after File manager and before
Apps & tools. It defaults to No. Fedora has no Gaming component, so the shared
flow omits the step there.

On Arch the step is **Gaming with CachyOS**. It needs both a live network
connection and x86-64-v3 support; the control is disabled with the missing
requirement when either check fails. A Yes becomes
`RYOKU_CACHYOS_LAYER=1`, which lets the backend add the network-only CachyOS
kernel, tuning, schedulers, Steam, and gaming meta-package. CachyOS and Void use
their offline image contents instead: No adds that edition's Gaming component
packages to `RYOKU_DROP_PACKAGES`, while Yes leaves them in the install.

`system.go` reads `/usr/share/ryoku/variant` before the wizard is built. The
Arch flow offers Hyprland, niri, or Umbriel. You can pick Firefox, Chromium,
Zen, or no browser, and Fish, Zsh, or Bash.

The Void flow opens with a short edition notice after Welcome. It offers niri
or Umbriel, greys out Hyprland with its packaging reason, and omits AUR-only
apps. Selecting Umbriel enables UniversalRepository for compositor and portal
updates. The snapshot toggle, all three login shells, and the four hardware
profiles remain available from the Void package table.

Some steps are conditional: the `gpu` (graphics mode) step matters only on a
hybrid iGPU + dGPU laptop, and the pickers fall back to a small built-in list
when the live tools return nothing, so the wizard renders anywhere. `review` is
the last safe point; nothing is written until it launches the backend, whose
streamed output drives the install screen and its staged rows.

The administrator screen collects the first user's login name, optional full
name, and password. That account always has administrator access and owns the
installed desktop. Root is locked by default, or can receive a separate
password. The optional Other people screen adds and removes Administrator or
Standard accounts before Review. Passwords are hashed in-process; additional
accounts are handed to the backend as a private six-field TSV under
`/run/ryoku-installer`.

## Safety gates

The TUI refuses to hand a layout to the backend that the backend would reject or
that would destroy data unintentionally:

- **Legacy BIOS depends on the edition.** `detectHardware` sets `hwBIOS` when
  `/sys/firmware/efi` is absent. On Arch and CachyOS the hardware step will not
  advance (their backend is UEFI-only) and the card shows the "disable CSM /
  enable UEFI" guidance. The Void backend installs Limine for BIOS on a whole
  disk, so on Void the card shows a caution, the disk step offers only the
  whole-disk strategy, and `installEnv` passes `RYOKU_FIRMWARE_MODE=bios`.
- **Secure Boot blocks Review.** `secureBootEnabled` reads the last byte of the
  `SecureBoot` efivar. When it is on, `secureBootBlocked` prevents installation
  because Limine is unsigned. This mirrors the backend's preflight gate.
- **Signing for later.** On Arch and CachyOS a whole-disk install offers the
  `secureboot` step, which hands the backend `RYOKU_SECUREBOOT=1`. Alongside
  installs skip it, because a shared boot partition holds another system's loader.
- **Live-medium exclusion.** `liveDisk` resolves the disk behind an Arch, CachyOS
  or Void boot medium and `excludeDisk` hides it (plus zram / loop / `sr` / eMMC boot
  areas) from the target-disk picker, so the installer never offers to erase the
  stick it booted from.
- **Wipe acknowledgement.** Outside NixOS a `whole` strategy on a disk that already holds
  partitions requires the user to type `ERASE` on Review (`wipeStage`); only then
  does `installEnv` emit `RYOKU_WIPE_CONFIRMED=1`, which the backend's
  `ryoku_partition_whole` demands. A blank disk skips the extra step. The
  strategy picker also lists the non-destructive "alongside" first so a quick
  Enter is never a wipe.
- **Offline packages.** Shinkigen and both text sessions check the image mode
  recorded in `.payload`. Offline Arch and CachyOS images need a nonempty
  `offline.db` and package archives. Void needs `x86_64-repodata` and XBPS
  packages under `/run/initramfs/live/ryoku/repo`. The installer checks again
  before handing `RYOKU_ONLINE=0` and `RYOKU_OFFLINE_REPO` to the backend.
  Missing or empty media blocks the installation even with a connection.
  Deliberately online images require a connection and use `RYOKU_ONLINE=1`.

## Layout math, and how it mirrors the backend

The constants in `main.go` keep the TUI's free-space gate in lockstep with the
backend, so `Tab` never advances a layout that `ryoku-install` would reject
mid-install:

- `minDiskGiB = 32` -- the target-disk floor; matches preflight's 32 GiB check.
- `minRootGiB = 20` -- the minimum root partition; matches the backend's
  `ryoku_min_root_gib` (`20 + swap`).
- `availRoot()` -- the root size: the free region (alongside) or the disk minus
  kept partitions (whole), less the boot partition. Alongside always reserves
  2 GiB; it is an XBOOTLDR when the existing ESP has at least 8 MiB free and a
  dedicated Ryoku ESP otherwise.
- `swapCeil()` -- caps swap at 64 GiB and always leaves at least `minRootGiB` of
  usable root, so swap can never starve the system partition.
- alongside `partReady` requires `minRootGiB + 2` GiB free, matching the backend.

## Running it off-ISO

Normal launch needs an interactive terminal:

```
cd installation/tui
go run .
```

To eyeball the screens on any machine without a TTY, a live disk, or the ISO,
use the built-in snapshot mode. `main()` dispatches `os.Args[1] == "snapshot"`
to `snapshot()`, which renders a fixed sequence of frames to stdout, each under a
`### <title> ###` header:

```
go run . snapshot
```

It renders the welcome screen (plain and with the social QR), the network step
(connected and offline), hardware (detected and the graceful fallback), the
graphics-mode step, the window-manager picker, browser picker, login-shell
picker, apps keep/remove checklist (defaults and a curated slim install), the
target-disk and partition steps, the password step (with the strength meter),
the done screen, and the install and failure screens. The
install/failure frames use `stepLog` sample output; a live install streams the
real backend output instead. Because the pickers fall back to built-in lists,
the snapshot renders even where the live tools (`localectl`, `lsblk`, ...) return
nothing.

## Tests

Pure-function unit tests, no machine or ISO required:

```
cd installation/tui
go test ./...
```

`partition_test.go` covers the layout math and the safety gates (root carves
swap, the alongside free-space floor, the wipe-confirm plumbing);
`done_test.go` covers the done-screen exit action; `password_test.go` covers the
sha512-crypt hash the whole install hangs on (the published vectors, the block
boundaries, the shape `chpasswd -e` needs, a fresh salt per call, and agreement
with `crypt(3)` where a Perl is around to reach it); `accounts_test.go` covers
name validation, duplicate and reserved-name rejection, root mode, and the
environment/TSV handoff; `apps_test.go` covers the product choices (ordered
browser and login-shell choices, their defaults, required rows refusing to
toggle, and `installEnv` carrying `RYOKU_BROWSER`, `RYOKU_LOGIN_SHELL`, and
every losing browser, shell stack, and deselected app in
`RYOKU_DROP_PACKAGES`).

The shell package policy is exact. Fish keeps `fish`; Zsh keeps `zsh`,
`zsh-autosuggestions`, `zsh-history-substring-search`,
`zsh-syntax-highlighting`, and `ryoku-oh-my-zsh`; Bash keeps `blesh`. Bash
itself and the shared terminal tools remain installed for all three choices.
