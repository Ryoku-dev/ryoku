# Repository structure

Three pillars, one job each. Everything else is documentation or tooling.

- `ryoku/` the desktop that a user runs.
- `system/` the machine the desktop runs on.
- `installation/` how that machine is built.

The golden rule: **every path has one purpose and appears once.** If you need
something that already exists, reference it; do not copy it.

## Documentation map

Start with the guide that matches the job:

- **Install and operate:** [without the Ryoku ISO](install-without-iso.md),
  [hardware requirements](installation-hardware.md), [what is
  preinstalled](preinstalled.md), [updates and rollback](updates.md), [the
  `ryoku` command](cli.md), [configuration import](config-import.md) and
  [kernels and CachyOS gaming](kernels.md).
- **Understand the desktop:** [what Ryoku is](ryoku.md), [UI and motion
  rules](ui-ux.md), [the Lithic design language](lithic/README.md), the other
  styles ([Material](material/README.md), [Adwaita](adwaita/README.md), [Fluent](fluent/README.md)), [subshells and bar styles](subshells.md), [frame bars](bar.md), [sidebars](sidebars.md),
  [Game Bar](gamebar.md), [launcher](launcher.md), [frame](frame.md), [Stage Editor](stage.md),
  [Ryogami](ryogami.md), [RyoStore](store.md), [installable
  profiles](profiles.md), [the Profile plate](profile.md), [theming](theming.md),
  [performance](performance.md), [power](power.md) and [plugins](plugins.md).
- **Work on the repository:** [conventions](conventions.md),
  [development](development.md), [Ryoku Settings](hub.md), [internationalization](i18n.md),
  [compositors](compositors.md), [adding a window
  manager](adding-a-window-manager.md), [Hyprland
  plugins](hyprland-plugins.md), [dictation](dictation.md)
  and [card system security](card-security.md).

The rest of this page maps those guides to the source tree.

## `ryoku/` the desktop

Deploys into the user's home (`~/.config`, `~/.local/...`) one way. Source of
truth for the live desktop.

- `apps/` one directory per application, holding that app's native config only:
  `kitty/`, `fish/`, `fastfetch/` (plus the `ryoku-fastfetch` launcher), `nvim/`
  (LazyVim), `yazi/`, `starship/`, `nautilus/`, `npm/` (`npmrc`), `pip/`
  (`pip.conf`), `hyprland-preview-share-picker/` (the screen-share source
  chooser xdph launches). `mimeapps.list` sets the default apps and ships to
  `/usr/local/share/applications/mimeapps.list`, the site layer: below a user's
  own `~/.config/mimeapps.list` (what "Set as default" writes), which always
  wins, and above the distro's, which no Ryoku package should fight over.
  `chromium-flags.conf` pins Chromium's keyring and Wayland backend.
  RyoManager, Ryotunes, Ryoport, Ryoni and Hikari are not under `ryoku/apps/`; each has
  its own repository and package (see [updates.md](updates.md)).
- `hyprland/` the Hyprland config, authored in **Lua**. `hyprland.lua` is the
  entry point and `require`s each module. `keyboard.lua`, `gpu.lua`,
  `monitors.lua` are hardware-managed seeds, and `monitors_user.lua.example` shows
  how to hand-pin a display that autoscale must leave alone. `modules/` is one concern per file
  (`env`, `input`, `displays`, `decoration`, `animations`, `binds`, `workspaces`
  (the per-desktop workspace grid and the scratchpad behind Super+N,
  Super+Ctrl+N and Super+H), `ryoshot`, `window_rules`, `fullscreen`,
  `autostart`). `scripts/` holds Hyprland's own leaf helpers, the ones bound to
  the compositor: `ryoku-monitor` (output arrangement) and `ryoku-workspace`
  (the grid's command line, which runs `modules/workspaces.lua` through
  `hyprctl eval`).
  The neutral screen and UI helpers the shell drives by bare name (the
  `ryoku-cmd-*` tools, `ryoku-sysinfo`, the recorder chain) moved to the shell
  tree, so every compositor ships them.
  `plugins/` holds the one compositor plugin Ryoku authors, `keysounds` (C++
  against the Hyprland plugin API, with its `hyprpm.toml` recipe; see
  `docs/hyprland-plugins.md`); it ships as a package, not with the config. The
  rest of the directory deploys to `~/.config/hypr/`.
- `niri/` the niri config, authored in **KDL**. `config.kdl` is the entry point
  and `include`s the rest, in override order: the `keyboard.kdl`, `gpu.kdl`,
  `monitors.kdl` and `monitors_user.kdl` seeds, then the generated
  `settings.kdl` and `rebinds.kdl`, then `user.kdl` as the last word. Every
  seed ships because a missing include is a hard config error in niri, and each
  is comments only: the generated files carry every real setting. There is no
  `modules/` and no `scripts/`, since the neutral settings come from the store
  and the keybind helpers are shell verbs. It deploys to `~/.config/niri/`.
  See `docs/compositors.md`.
- `dictation/` voice typing, Ryoku's own: `src/` is the `ryoku-dictate` daemon
  (PipeWire capture, transcribe.cpp, TinyASR, and sherpa-onnx inference, Wayland
  virtual-keyboard insertion), `proto/` the protocol XML it generates from, `systemd/user/` its
  on-demand unit, and `README.md` the socket contract, the settings file and the
  model catalogue. The desktop reaches it only through `ryoku-shell`
  (`ipc/dictate.go`), and Settings through `ryoku-hub dictation`. See
  `docs/dictation.md`.
- `keysounds/` the key-press sounds every compositor shares: `profiles.txt`
  (the Mechvibes packs the eleven shipped profiles are cut from) and
  `ryoku-keysounds-import`, the tool a user runs on any pack from mechvibes.com.
  `main.rs` is the standalone engine niri and Umbriel run in place of Hyprland's
  plugin: it reads the keyboard from evdev and plays through libcanberra, no
  crates, and stays off until enabled. The Hyprland plugin reads the same
  samples; `usage.md` is the user's guide. See `docs/hyprland-plugins.md`.
- `lockscreen/` `qylock/` (the lock theme and its quickshell lockscreen),
  `install-qylock`, and `sddm/` (the greeter setup).
- `shell/` the desktop shell subsystem: `quickshell/` (the QML UI. Every surface
  runs in-process in a single `qs -c shell` instance under `shell/`, drawn per
  monitor from one scene (`ShellBody.qml`, which `shell.qml` loads through the
  `shell` module so it and everything it imports are read by file URL and kept
  in Qt's qmlcache; `shell.qml` itself holds only the root-only pragmas and the
  `ShellRoot`): `modules/` is one directory per surface
  (`bar` the scene host that loads the active subshell or bar style
  (`Frame.qml`), plus the frame-bar kit other items build on: the four-edge
  rails, the bounded menu manager and the rail status popout cards
  (`bar/popouts/`), see `docs/bar.md`); `sidebar` the Quick settings and Companion screen-edge
  overlays, nine-section catalogue, settings editor, and
  `sidebarCard` plugin host (see `docs/sidebars.md`); `dock` the app dock on the
  edge opposite the bar (its own surface, shared by every subshell and bar
  style), `launcher`,
  `overview` (`Super+Tab`),
  `gamebar` the in-game overlay with its widget cards (see `docs/gamebar.md`),
  `wallpaper`, `visualizer` (a click-through spectrum layer that renders through
  the shared `Ryoku.Ui` spectrum field, keeping only its per-frame band math in
  its own `Motion.qml`), `osd`, `notifications`, `capture`, `confirm`, `ask` the
  Quick Ask bar and `kit` Kit's frame and sections (one folder per section under
  `kit/sections/`), which `kit.qml` beside `shell.qml` runs as its own program on
  `Super+K` (both in `docs/sidebars.md`), and
  `desktop` the wallpaper clock and enabled third-party widgets); `subshells/`
  holds the two shipped subshells, `orpheus/` and `kairos/`, each an item folder
  (`item.toml`, `README.md`, `LICENSE`, `qml/`) loaded only while it is in use,
  see `docs/subshells.md`; `services/`
  holds the shared singletons every surface reads (`Shells.qml` reads the shells
  index), `barkit/` the `shell.barkit` module items build on, `components/` the shared UI
  primitives, and `utils/` the shared JS. Every other subshell and bar style
  lives in the catalogue repo `Ryoku-dev/ryostore` and installs from
  RyoStore. Beside it are `ryoshot`, `welcome`
  (the first-run
  guided tour), and `plugins` (the third-party shell plugin runtime:
  `discover.sh` merges the catalogue with the user's `plugins.json`, the widget
  host carries desktop placements, and `kit/` is the `Ryoku.PluginKit` QML module
  a plugin imports for the signature look; see `docs/plugins.md`)),
  `plugin/` (`Ryoku.Blobs`, the C++/QML SDF metaball module the frame renders
  with, `Ryoku.Spatial3D`, the Stage depth mesh, `Ryoku.Bus`, the native
  daemon bus client with its keyed list models, and `Ryoku.Text`, the
  translation catalog and search ranking; `build.sh` builds them, and
  they ship prebuilt), `matugen/` (palette
  templates rendered on every wallpaper change),
  `qt6ct/`
  (the Qt icon theme, `qt6ct.conf`),
  `scripts/` (the neutral leaf helpers the UI drives by bare name: the
  `ryoku-cmd-*` screen and recorder tools, `ryoku-sysinfo`/`ryoku-profile-stats`,
  `ryoku-app`, `ryostage`, and the `stash-compress.sh`/`stash-install.sh`
  helpers the Nautilus menu runs, shipped with the shell so they resolve on PATH
  under any compositor),
  `systemd/` (the user session target plus profile-account launcher-scope,
  package-change and logout hooks), `ipc/` (`ryoku-shell`, the Go shell daemon
  that supervises the Quickshell components, owns wallpaper/clipboard/lock and
  the GNOME keyring password prompt (it registers as the keyring system
  prompter; see `ipc/prompter.go` and `ipc/secretexchange.go`), and serves the
  control socket), and `ryoget/` (`ryoget`, the Go download engine behind the
  bar's Downloads view, and `ryoseek`, the search daemon behind its Web view,
  shipped with the shell). `deploy.sh` and `dev-*.sh` are the live dev-loop
  tools.
- `ui/` `Ryoku.Ui`, the shared QML module the shell, the Hub and the apps all
  import for one look: the design tokens (`Singletons/Tokens.qml`), the shared
  primitives, and the wallpaper palette. It also hosts the desktop spectrum
  renderer, so the wallpaper and the Hub preview draw one geometry:
  `SpectrumField.qml` with the analytic `shaders/spectrum.frag(.qsb)` pass draws
  the boxed looks, `AuraField.qml` with `shaders/aura.frag(.qsb)` draws the edge
  field, `Singletons/VizStyles.qml` is the single catalogue of the looks (with
  the GPU-shader `stars` look living in
  `shell/modules/visualizer/Starfield.qml` and `shaders/stars.frag(.qsb)`), and `lib/spectrum.js` (with `spectrum.test.mjs` beside it) is the pure
  band math, `lib/place.js` (with `place.test.mjs`) the placement math for a box that turns
  and leans, `lib/aura.js` (with `aura.test.mjs`) the sector folding for the field.
  Packages install it compiled to `/usr/lib/qt6/qml/Ryoku/Ui` (`CMakeLists.txt`
  and `build.sh`, run by the ryoku-desktop build); a dev box copies the sources
  (`install.sh`).
- `i18n/` the translation catalog and the three runtimes that read it. English
  source strings are the keys, so a developer only ever writes English and a
  missing translation shows English rather than nothing: `langs.json` is the one
  language table (eight languages, add one here and nowhere else),
  `catalog/<code>.json` the generated strings, `catalog/overrides/<code>.json`
  the human fixes the generator may never overwrite, `i18n.go`/`langs.go` the Go
  runtime the CLI and both installers link (module `ryoku-i18n`), and `tools/`
  the extractor/translator (`sync.py`, shipped as `/usr/bin/ryoku-i18n`) and the
  QML AST wrapper. Installs to `/usr/share/ryoku/i18n`, which the QML singleton
  (`ui/Singletons/I18n.qml`), the Go runtime and the installer's shell
  (`installation/backend/lib/i18n.sh`) all read. See `docs/i18n.md`.
- `cli/` the user-facing control CLI and the host seam. `ryoku` provides
  `update`, `rollback`, `snapshots`, `status`, `channel`, `profile`, `apps`,
  `materialize`, and `reload`; `main.go` is a thin dispatcher over
  `internal/updater`, `internal/doctor`, `internal/profile`, and the shared
  primitives in `internal/sys`. `cmd/ryoku-host` builds
  `/usr/bin/ryoku-host`, the one runtime boundary for init-system, package
  manager, user, profile, app and managed lab-host operations. Its implementation
  in `internal/host` selects systemd or runit and pacman, XBPS, or DNF, so
  scripts, daemons, QML, and other Go modules do not grow host checks.
  `internal/ryokuapps` is the table of Ryoku's own apps, the `ryoku apps list`
  report and the `ryoku-host apps` verbs; `internal/apprelease` installs the
  GitHub-released apps on Arch and CachyOS. Per-command reference, user- vs
  developer-facing, is in `docs/cli.md`.
- `vault/` the Ryoku-core machine map, read-only wiki, and the `ryoku`, `ryoku-cleanup`,
  and `ryoku-styles` agent skills.
  The CLI refreshes the live copy at `~/.local/share/ryoku/vault/`, makes
  that map available to installed agent tools, and keeps user-owned memory
  and journal files outside generated fences. See `docs/vault.md`.
  [Ryoni](https://github.com/Ryoku-dev/ryoni) ships from its own repository.
  The app catalogue in `cli/` manages its optional package and Kit in `shell/`
  connects to its local engine.
- `hub/` Ryoku Settings, the settings app (`Super + ,`): `backend/`
  (`ryoku-hub`, the Go program the pages call for anything outside the shell
  daemon: it saves the window manager's neutral store
  `~/.config/ryoku/desktop.json` and has the active provider apply it, reads
  the keybind legend and the provider's own settings rows through the
  window-manager seam, keeps Settings' own state in `~/.config/ryoku/hub.toml`,
  and speaks the OpenRGB SDK (protocol 5 and 6), so the wallpaper picker's
  Lighting settings drive keyboards and mice per device) and `quickshell/`
  (the Qt6/QML app on Lithic: `registry/registry.js` declares the categories
  and pages, `schema/<page-id>.js` holds each page's rows, `pages/<Name>.qml`
  is each page, and `Singletons/Changes.qml` is the one write path). The product
  is "Ryoku Settings"; the binary and config keep the internal `hub` name.
  Deployed to `~/.config/quickshell/hub`; built by the shell's `deploy.sh`. How
  it is built and how to extend it is in `docs/hub.md`.
- `assets/` `brand/` the 力 logo and icons,
  `wallpapers/` the shipped wallpaper set (installs to `Wallpapers/` under the
  configured Pictures folder), and `ryodecors/` the decor art the
  `Decor`/`Placard` components render (installs to the Pictures folder's
  `ryodecors/`, kept current by `ryoku doctor`; bake more with
  `bin/art/ryodither`).

## `system/` the machine

System-level definition installed into the target.

- `boot/` the boot chain: `limine/`, `mkinitcpio/`, `plymouth/`.
- `boot/limine/50-ryoku-limine` rebuilds Void's Limine menu after a kernel or initramfs change.
- `hardware/` hardware policy and helper scripts (shipped to `/usr/bin` by
  `ryoku-desktop`): `gpu/` (`ryoku-gpu`, `ryoku-gpu-detect`, `ryoku-gpu-mux`,
  udev rule), `display/` (`ryoku-monitor`), `audio/` (`ryoku-mic`, the mic-gain
  normalizer), `drivers/` (per-vendor
  `nvidia`/`intel`/`amd`/`vulkan` install scripts), `power/` (`ryoku-hw-laptop`,
  the shared laptop detector; `ryoku-idle`, the laptop-gated `hypridle` launcher;
  `ryoku-power`, the battery charge ceiling and PCIe link power). What actually
  moves power draw and temperature, measured, is in `docs/power.md`.
- `hardware/drivers/nvidia-xbps.sh` and `hardware/drivers/15-ryoku-nvidia` select Void's generation-correct NVIDIA package and keep nouveau available when DKMS fails.
- `extras/` the helpers behind the Hub and Ryostore, shipped to `/usr/bin` by
  `ryoku-desktop`: `ryostore-install` (installs, removes, and reports the
  optional bundles from the `ryostore` catalogue), the `ryoku-pkg-*` routing
  wrappers (repo, AUR, remove, multilib and the pinned BlackArch profile
  repository), and `ryoku-cmd-present`.
- `packages/` the package sets: `base.packages` (every machine, pacstrapped),
  `hardware.packages` (per-profile microcode and GPU drivers), `dev.packages`
  (language toolchains, pacstrapped), `aur.packages` (built post-install), and
  `resolve`, the shared lane resolver used by Void and Fedora.
- `services/manifest.tsv` is the activation source for systemd and runit. It
  records each service's scope, lifecycle, two implementations, and the rule
  that keeps an explicit user disable intact.
- `policy/` contains the narrow polkit actions and rules for privileged desktop
  seams. Profile management and managed lab hosts use
  `dev.ryoku.profiles.manage`, `dev.ryoku.hosts.manage` and
  `55-ryoku-profiles.rules`; app installs and removals from Settings and
  Ryostore use `dev.ryoku.apps.manage` and `56-ryoku-apps.rules`; adding the
  Ryoku extension to a system Firefox or Zen uses `dev.ryoku.browser.manage` and
  `57-ryoku-browser.rules`. Each requires administrator authentication from a
  local active session, keeps it for the session, and permits only the matching
  `ryoku-host` verb.

## `installation/` the build

- `tui/` the Go terminal installer (Bubble Tea). Collects choices, writes the
  `RYOKU_*` contract, gates BIOS/Secure Boot/live-medium/wipe/online, and drives
  the backend.
- `backend/` `ryoku-install` (the orchestrator) and `lib/` (one file per step:
  `preflight`, `disk`, `luks`, `filesystem`, `pacstrap`, `mirrors`, `chroot`,
  `deploy`, `network`, `drivers`, `bootloader`, `aur`, `snapshots`). It reads
  `system/packages/`, adds the `[ryoku]` package repository, and installs the
  desktop onto the target. `alongside` dual-boots with ANY existing OS (Windows or
  another Linux) by creating a 2 GiB XBOOTLDR boot partition + root in free space
  and sharing the disk's existing ESP: Limine lands in its own `/EFI/ryoku`, no
  other vendor's directory is touched.
- `iso/` the archiso profile. `build.sh` bakes the repo payload into the image,
  prebuilds the Go binaries, and runs `mkarchiso` (reproducible for a fixed
  commit). `profiledef.sh`, `packages.x86_64` (live-only set), and `airootfs/`
  complete the live image.
- `tests/` install verification: `container-install.sh` (packaged install in a
  container), `install-vm.py` (real unattended install in QEMU), and
  `iso-stage-check.sh` (the staged ISO tree is byte-reproducible).

## The distribution model

- The desktop ships as signed native packages. Arch and CachyOS use pacman
  packages from `release/packages/`, Void uses XBPS templates under
  `void/packages/srcpkgs/`, and Fedora uses RPM specs under
  `fedora/packages/rpm/`. `ryoku-desktop` is the umbrella in each edition and
  pulls in the desktop components and the selected compositor.
- Each installer configures the edition's signed repository and installs the
  desktop package set. Per-user config is then copied into `~/.config` by
  `ryoku materialize`, which clobbers Ryoku-owned files and prunes dropped ones
  but never touches user files.
- It only ever flows **repo to system**. A change starts in the repo, is built
  into a package, and is installed; nothing is harvested back from a live
  machine.

## Shared, not duplicated

When two subsystems need the same thing, it lives once and both reference it:
`ryoku-hw-laptop` is the single laptop/desktop detector used by both GPU policy
and the idle policy. Reuse the helper; never re-implement its logic.

## `ryoku-shell-installer/` the no-ISO installer

The standalone way into an existing system: a curl-able `install.sh` bootstrap
plus the `ryoku-shell-install` Go TUI. Arch, Void, and Fedora install from their
signed native Ryoku repositories; Debian remains the source-build path. The
installer backs up config with a generated `restore.sh`, migrates rival shells
and daemons, installs the desktop set, wires SDDM and qylock, and runs `ryoku
materialize`. After it runs once the machine updates through `ryoku update` like
any other. The binary and its checksum are committed so raw.githubusercontent.com
serves them with no release infrastructure.

## `release/` packaging

- `packages/` one directory per pacman package in the `[ryoku]` repo, each a
  `PKGBUILD`. 40 in all, in four groups by why they exist:
  - built from the checked-out monorepo: the components (`ryoku-shell`,
    `ryoku-hub`, `ryoku`, `ryoku-blobs`,
    `ryotunes`, `ryogami` the wallpaper daemon), the `ryoku-desktop` umbrella,
    `ryoku-keyring`, the `gpk` package manager, and the on-demand key sounds:
    `ryoku-keysounds-profiles` (the samples and the importer, shared) and
    `ryoku-keysounds-niri` (the standalone engine for niri and Umbriel,
    installed from Ryoku Settings > Desktop > Sounds, never by default).
  - Hyprland plugins: `hypr-dynamic-cursors`, `ryoku-hypr-plugins`, `hyprglass`,
    `imgborders`, `ryoku-keysounds`; each lays an `.abi` receipt beside its
    `.so` (see `docs/hyprland-plugins.md`).
  - rebuilt from upstream so `ryoku update` can reach them, because it is pacman
    and pacman never touches the AUR: `asusctl`,
    `hyprland-preview-share-picker`, `limine-mkinitcpio-hook`,
    `limine-snapper-sync`, `otf-space-grotesk`, `ryoku-cursors`,
    `ryoku-cursor-material`.
  - hardware support, same reasoning: `xpadneo-dkms` (Xbox pads over Bluetooth,
    which the in-kernel `xpad` does not do), `game-devices-udev` (hidraw
    permissions and battery reporting for 27 vendors' pads),
    `broadcom-bt-firmware` (the `.hcd` patchram blobs the default
    `linux-firmware` set omits, without which a Broadcom adapter never comes up),
    and `dualsensectl` (DualSense lightbar, LEDs and mic; opt-in, since most
    machines have no DualSense).
- `repo/` builds the signed `[ryoku]` repo from those PKGBUILDs: `build-repo.sh`
  runs `makepkg`, signs every artifact with the release key, and `repo-add`s the
  signed `ryoku.db` into `out/`, laid out exactly as the public mirror serves it.
  Publishing keeps moving stable and testing heads, freezes tagged releases and
  tested unstable builds, then rebuilds their ledgers with
  `bin/ryoku-release-ledger`.
- `r2-retention/` is the scheduled Cloudflare Worker for the shared `ryoku-iso`
  bucket. Its planner keeps six frozen package directories (the current one
  plus five rollback targets) per edition, channel, and Fedora release, and the
  newest build of the three newest ISO versions per variant and channel. It
  removes incomplete frozen uploads after 48 hours and preserves moving heads,
  current pointers, and protected objects. `plan.js` prints its exact delete
  list without changing the bucket.
- `download-count/` is the scheduled Cloudflare Worker behind the number of
  downloads on ryoku.dev. It reads totals from Cloudflare's analytics and
  publishes one number.

## `void/` the Void Linux port

The x86_64 glibc Void edition, with XBPS package translation and runit plus
Turnstile init integration. `void/README.md` is the index.

- `packages/` translates the shared package closure without copying it:
  `translations.tsv` maps package names and lanes, and `sets/` holds Void-only
  additions. The shared `system/packages/resolve` emits the selected XBPS
  names.
- `packages/srcpkgs/` holds the Ryoku XBPS templates.
  `ryoku-keyring/files/` contains the committed public-key plist shipped to
  trust the signed repository.
- `packages/repo/` builds, signs, and indexes the XBPS repository.
- `iso/` builds the Void live ISO; `iso/backend/` owns the Void install steps
  and reuses the neutral libraries in `installation/backend/lib/`.
- `.github/workflows/publish-repo-void.yml` publishes the testing and stable
  XBPS repositories. `.github/workflows/build-iso-void.yml` builds the Void ISO.
- `init/` is the systemd-to-runit translation. `translations.tsv` is the
  completeness map enforced by `tests/void-init.sh`; `system/` and `user/`
  hold runit service directories, `env/` handles the Turnstile environment,
  `lib/wait-for` supplies bounded dependency waits, and `session/session-start`
  starts the login session from the per-user roster that `ryoku-host` derives
  from `system/services/manifest.tsv`.

Runtime code does not import this directory. It invokes `/usr/bin/ryoku-host`,
built from `ryoku/cli/cmd/ryoku-host` with the backends in
`ryoku/cli/internal/host`.

## `fedora/` the Fedora port

The mutable Fedora 44 and 45 `x86_64` editions, with DNF package translation,
systemd, and Hyprland, niri or Umbriel. Workstation, KDE Plasma, Server, and spins
are supported; Atomic and other rpm-ostree systems are refused.
`fedora/README.md` is the index.

- `releases` lists the Fedora releases the publish workflow builds and uploads
  to `stable/fedora/releases`.
- `packages/translations.tsv` maps the shared Arch package catalogue and lanes
  to Fedora names and explains each unavailable package.
- `packages/coprs.tsv` names the package-restricted COPR repositories used only
  for the Hyprland stack, starship, lazygit, and yazi pieces Fedora lacks.
- `packages/rpm/` holds the Ryoku-tree and upstream RPM specs. `sources/`
  contains checksum manifests, `fetch/` contains verified source hooks, and
  `prepare-srpms.sh` vendors Go and Cargo dependencies for offline rebuilds.
  The repository build can reuse an identical trusted upstream RPM already
  published for the same Fedora release.
- `system/` holds the Fedora-only boot and dnf pieces. `boot/` has the Ryoku
  GRUB theme and what the **Ryoku snapshots** submenu needs: the `grub.d`
  snippet and its helper, the dracut module for snapshot boots, the snapper
  plugin and the menu units. `snapshots/` has the libdnf5 hook that takes a
  snapshot pair around every dnf transaction.
- `.github/workflows/publish-repo-fedora.yml` builds and install-tests every
  supported Fedora release, then publishes moving stable and testing heads,
  frozen releases and unstable builds, and their ledgers below
  `stable/fedora/<N>/`.

Fedora is installed by the shell installer onto an existing supported Fedora
system. It leaves NVIDIA on nouveau, keeps GRUB, and provides Ryoku snapshots
with a snapshot boot submenu in GRUB. Package rollback and the boot guard use
DNF downgrades.

## Tooling

- `bin/` repo tooling: the release version helpers (`ryoku-release-version`,
  `ryoku-release-bump`), the CI and hook checks
  (`ryoku-dev-scan-slop`, `ryoku-dev-audit-shell-binds`,
  `ryoku-dev-verify-qml-bindings`), the
  `ryoku-edition-parity` package coverage gate, the delivery gates the
  workflows share (`ryoku-ci-gate` waits for every required check on a commit;
  `ryoku-channel-status` and `ryoku-checked-pointer` write a channel's
  `status.json` and the testing `checked.json`; `ryoku-release-train` moves
  every repository's `main` for a release, and `ryoku-ryostore-pin` checks the
  Store pin it moves the Store app to), `ryoku-discord` (every
  message CI posts to the Ryoku Discord), `ryoku-track` (the source
  lane behind `ryoku track unstable`), `ryoku-dev-perf-baseline` (what the
  running desktop costs in memory, CPU, wakeups, GPU and power, per process and
  per surface, and with `--budget` the gate that fails when the base desktop
  exceeds `ryoku/shell/perf-budget.json`; see `docs/performance.md`), and
  `art/` for art authoring (`ryodither` bakes an image or gif into a 1-bit
  bone-on-transparent decor; `tiling-demos` generates the Appearance
  tiling-layout preview loops).
- `tests/` standalone CI check scripts (install chroot-safety, shell tool
  availability).
- `.github/` the workflows and issue/PR templates; `.githooks/` the commit gates.
  `testing-gate.yml` runs on every `unstable-dev` push and advances the source
  lane; the three `publish-repo*.yml` publishers run the same gate before they
  upload; `i18n.yml` runs only by hand, and so does `release-train.yml`, apart
  from a dry run when its own files change. `docs/updates.md`, "Publishing",
  has the channel layout they write and the release train.
- `VERSION` the base semver (on `unstable-dev`, the next stable release);
  `.woke.yml` the inclusive-language config;
  `.rashin-reviewer.yaml` the pre-commit review gate's settings.
