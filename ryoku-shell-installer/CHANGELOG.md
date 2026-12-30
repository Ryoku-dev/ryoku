# Changelog: ryoku-shell-installer

## Unreleased
- **A finished install can always boot its kernels.** On a Fedora that was
  behind on updates, the new kernel could be left without an initramfs while the
  installer reported that all checks passed. The installer now keeps `zstd` in
  step with its library, and the final check builds a missing initramfs or stops
  and says what to run.
- **Void and Fedora are stable editions.** The plan no longer calls them
  experimental.
- **The installer no longer moves a working NetworkManager to iwd.** On a box
  that already runs NetworkManager, the Wi-Fi backend stays as it is. The
  NetworkManager switch now shows in the plan whenever it changes anything, and
  on Void it says the old services stop during the install, not at reboot.
- **Wi-Fi works after a Void install that switched to NetworkManager.** When the
  installer picks iwd on Void it now also sets iwd to run, as the Void ISO does,
  so NetworkManager is not left with no Wi-Fi after the reboot.
- **RyoManager is installed on every system** and is no longer a choice.
- **Ryoni is now independent.** The desktop installer no longer bundles it or
  offers a first-login switch, `--ryoni`, or `RYOKU_RYONI`.
- **Hyakki is not an install choice.** The existing-system installer no
  longer offers `--hyakki`, `RYOKU_HYAKKI`, or a first-login marker.
- **Umbriel is available on all four editions.** Choose it in the installer
  or pass `--compositor umbriel`. Arch, CachyOS and Fedora also offer
  Hyprland and niri. Void also offers niri. Wayfire has been retired.

### Fixed
- **Your own files come back after an uninstall.** The installer wrote over your
  GTK, btop, Ghostty, Starship, pip, bash and zsh settings, your Chromium flags
  and some more without keeping a copy. They are in the backup now, and
  `restore.sh` puts them back. On Void your own waybar service is kept too.
  It deletes nothing: files you made after the install move to a `replaced-`
  folder beside the backup, and it says where.
- **A dotfiles repo behind a link stays as it is.** Where a config is a link, the
  installer puts a copy in its place and writes there. An undo brings the link back.
- **An undo knows both runs when an install failed and you resumed it.**
- **Changing your default browser after installing now works in the launcher.**
  The installer sets the selected browser through XDG without pinning a separate
  launcher command. Any browser command you set yourself is left alone.
- **The Fedora installer no longer upgrades the whole system (#1183).** It
  refreshes the package cache only; the install guide asks you to upgrade
  Fedora yourself first, so a failed install cannot leave you on a new kernel
  and a moved boot entry. Where the full upgrade stays (Arch, CachyOS, Void,
  Debian), the plan now says the base system and kernel are upgraded and the
  default boot entry may change, and a failed install lists the steps it
  already finished.
- **Layouts carried over from KDE or GNOME come with a way to switch (#875).**
  Those desktops keep the switch in their own shortcuts, so the pair arrived
  with none. The installer adds Alt+Shift unless a switch key came along.

### Added
- **The script installer now uses the ISO install catalogue.** It offers the
  file manager, Rashin, Ryoku apps, required edition components, and the
  edition's optional Gaming component. Unattended runs can make the same
  choices with flags or environment variables, and omitted packages stay
  omitted on later updates.
- **The script installer offers the same Gaming choice as each ISO.** Arch uses
  `--cachyos-layer` for the network- and x86-64-v3-gated CachyOS kernel,
  tuning, Steam, and Proton-CachyOS set. CachyOS and Void use `--gaming` or
  `RYOKU_GAMING=1` for their native Steam bundles. The interactive plan reads
  all three from the shared installer catalogue alongside its file manager,
  Rashin, Ryoku apps, and required edition components.
- **The browser step accepts None.** A machine that brings its own browser
  installs none of the three, and the default-browser step leaves the desktop
  role unset instead of pointing it at an absent package.
- **Fedora is now a packaged shell-installer lane.** Mutable Fedora Workstation
  and Server systems use dnf5 or dnf, verify and import the Ryoku release key,
  configure the signed stable, testing or frozen RPM repository plus
  package-restricted dependency COPRs, and install either compositor variant.
  The shared session, configuration, doctor and verification steps finish the
  install; rpm-ostree systems are refused and Fedora stays on nouveau this
  release.
- **Fedora installs are release-gated and table-driven.** Before sudo or any
  system change, the installer requires published repository metadata for the
  running Fedora release and reports the published release list when refusing;
  local `RYOKU_RPM_REPO` tests skip the gate. Fedora's edition table supplies
  the Hyprland and niri choices and resolves desktop, development, hardware and
  Hyprland package lanes through the same resolver Void uses. The plan explains
  why Wayfire is unavailable. Workstation moves from GDM to SDDM, KDE keeps its
  configured greeter, and `power-profiles-daemon` is enabled only when its unit
  is installed so tuned-ppd remains active.
- **Void btrfs conversions now describe snapshot rollback accurately.** Plans
  use the same btrfs check as Arch, omit the old unsupported warning, and explain
  that `ryoku update --system` keeps base updates inside the snapshot safety net.
  The niri-only and unavailable-app notes remain.
- **Void installs Ryoku from the signed XBPS repository.** The installer seeds
  the repository key before its first sync, selects stable or testing from the
  requested ref, resolves runtime and hardware package lanes without the build
  set, and installs `ryoku-keyring`, `ryoku-desktop` and
  `ryoku-desktop-niri`. It then materializes the packaged config and provisions
  the runit and Turnstile session. The old source build and font-fetch path is
  gone on Void.
- **Void and Fedora package planning share one resolver.** The installer asks
  `system/packages/resolve` for each edition's desktop, selected development
  and detected hardware lanes plus the Hyprland lane when selected. Void adds
  its session set and retains the exact XBPS package plan. Browser and
  login-shell exclusions pass through the same resolver.
- **Debian source installs include Ryoku's Bibata cursor family.** They fetch
  the pinned upstream archive used by `ryoku-cursors`, verify its checksum and
  install every left- and right-handed colour variant.
- **Browser and login-shell choices now carry through the whole conversion.**
  The plan starts with Firefox, Chromium and Zen plus Fish, Zsh and Bash
  single-choice rows. The same picks work under `--yes` through `--browser`,
  `--shell`, `RYOKU_BROWSER` and `RYOKU_LOGIN_SHELL`. The package transaction
  keeps only the selected stacks, Zen forces its AUR build on Arch, the
  account shell and browser defaults follow the picks, and omitted packages
  are recorded so later health checks do not add them back.
- **The installer now looks like Ryoku.** Every screen uses the warm dark
  terminal palette, paper-and-ink contrast, quiet hairlines and one vermilion
  力 seal instead of the old generic card and status-colour treatment. The plan
  and live install views stay bounded at the 80 x 24 minimum terminal size.
- **The unstable script installs onto the unstable channel.**
  `RYOKU_SHELL_REF=unstable-dev` now points `[ryoku]` at the testing channel
  its payload is built against (any other ref stays on stable) and records the
  choice like `ryoku track` does. Before, it paired an unstable-dev payload
  with stable packages and failed on packages only testing carries. A rerun
  from the other ref moves the channel and redoes the payload and package
  steps, so a stuck stable install can be finished on unstable.

### Fixed
- **Fedora installs no longer fail when the Hyprland COPR moves ahead.** The
  plugins the Hyprland variant only recommends are left to dnf instead of being
  named in the transaction, so an unsolvable plugin is skipped, not fatal.
- **Zen opens from the browser shortcut after conversion.** The installer
  stores the `zen-browser` executable shipped by `zen-browser-bin`.
- **Fresh Arch-based conversions receive newer Ryoku package overrides.**
  After the desktop transaction, the installer aligns every installed package
  that `[ryoku]` serves at a newer version without downgrading packages whose
  official or CachyOS build is already ahead.
- **Uninstalling on Fedora stops trusting Ryoku's signing key.** Removing the
  repository files now also deletes the key rpm imported, so the machine no
  longer accepts packages signed by Ryoku. The key file itself leaves with the
  `ryoku-keyring` package and is deleted by hand only on older installs.
- **Rashin can be left out on Void and Fedora.** The Rashin row was locked on
  there because the desktop package required it. It is a normal choice on
  every edition now, and `--rashin=false` works everywhere.
- **Carried keyboard settings now reach every compositor and the system
  keymap.** The installer merges the salvaged layout, variant, and options into
  the neutral desktop store before materialization, while keeping a later Hub
  choice on repair runs, and puts the same layout on the console and the login
  screen through `localectl` with the sudo it already holds. Left to the doctor,
  that step went through polkit and stalled an unattended run on a password
  prompt nothing could answer. The Hub, login screen, console, and boot prompt
  now converge on the same setting.
- **Fedora Server and spin installs bring up installed Bluetooth support.**
  The session step enables `bluetooth.service` only when its unit is present
  and not already enabled, and records how to disable it in the restore script.
- **The shell installer identifies filtered Ryoku DNS.** A private, loopback,
  or known sinkhole answer for `repo.ryoku.dev` gets a direct warning and a link
  to the recovery steps instead of the generic unreachable-repository message.
- **SDDM opens the compositor selected during installation.** When the plan
  switches the display manager, the installer records the chosen Wayland
  session in SDDM's state without dropping its remembered user or other
  settings. The original state is included in the generated restore script.
- **Arrow keys move through every plan row in GNOME Terminal and Ptyxis.** The
  plan now reads key codes instead of the key's text form, so VTE's cursor
  encodings walk every choice and toggle, and only a real Enter installs.
  Fedora and Void offer only browsers their package tables can install, and
  Fedora's plan never claims snapshot rollback.
- **Unavailable edition choices fail before installation.** Browser,
  login-shell and compositor flags now use the same manifest and package-table
  availability as the interactive plan. Fedora and Void reject Zen with the
  edition's package-table reason instead of accepting an un-installable plan;
  `--yes` and existing-shell defaults pass through the same gate.
- **Carried monitor layouts no longer leave a laptop panel dark without a
  live alternative.** GNOME, KDE, Hyprland, niri and sway output settings keep
  an internal panel disabled only when another enabled connector is currently
  connected. Otherwise the installer carries the panel over as enabled, while
  preserving intentional disabled outputs on desktop layouts.
- **Release plans name experimental paths before installation.** Void and Fedora
  plans show one experimental-edition notice, Wayfire is marked experimental
  in the compositor choice, and payloads are fetched from the canonical
  `ryoku-dev/ryoku` repository. The Void documentation now matches its packaged
  Ryotunes, GlazePKG, controller, and shell extras.
- **Debian source installs keep a complete checkout that `ryoku update` can
  use.** They clone into `~/ryoku-arch` with full history and source paths,
  refresh the requested ref in place on reruns, and leave deploy's recorded
  checkout pointer valid. Packaged Arch and Void installs use a shallow sparse
  payload cache.
- **Void installs repair and verify the Turnstile session chain.** After the
  packages install `ryoku-host`, the installer provisions the system and user
  session, then removes nested D-Bus launch wrappers while backing them up for
  `restore.sh`. Final verification reports each remaining Turnstile or
  session-bus problem with its repair.
- **Void installs enable required XBPS repositories before desktop packages.**
  Repository packages from the shared Void plan now install in a first
  transaction, then XBPS syncs again while installing the remaining packages,
  so multilib and nonfree dependencies resolve on a stock Void system.
- **Void installs now preserve system service logs.** The package plan includes
  `socklog-void`, and runit enables both `socklog-unix` and `nanoklogd` so
  service output reaches the system log.
- **Keeping bash or zsh as the login shell now gets the Ryoku terminal.** Only
  the Hub's shell picker wrote the rc line that loads Ryoku's shell config, so
  an install that kept or chose bash or zsh opened bare terminals: no fastfetch
  readout, no Ryoku prompt, no `~/.local/bin` on PATH. The login-shell step now
  writes it through the same code (`ryoku-hub shell loaders`).
- **Debian source installs no longer stop partway through the build.** The
  build step now pulls Qt's private GUI headers (the Ryogami picker needs them)
  and the GTK and WebKitGTK headers the Rashin app links against, and the
  configs step no longer runs `ryoku materialize`, which only applies to a
  packaged install; the source build already lays the config.
- **NVIDIA conversion now defaults on when nouveau currently drives the card.**
  The hardware script keeps nouveau available unless the proprietary module is
  built successfully, then replaces it after reboot. Unsigned Secure Boot
  installs remain held off.
- **The install no longer hangs at 9/15 "Wiring the login session".** A
  power-policy cutover left behind by the desktop package could keep holding
  the lock screen's locks, and `install-qylock` then waited on them forever with
  no output. The session step now stops those leftover guard units first.
  `install.sh` also stopped ending every run, including successful ones, with
  `work: unbound variable` and exit 1. Rebuilt the committed binary + checksum.
- **Converting a box that runs oh-my-zsh-git no longer dies at the desktop
  transaction.** ryoku-oh-my-zsh provides and replaces both upstream
  frameworks, but a plain removal under --noconfirm refuses while an installed
  plugin package depends on oh-my-zsh-git, and the resulting dependency conflict
  aborted the whole desktop install ("la preparation de la transaction a
  echoue"). The conflict step now drops the upstream framework with -Rdd first;
  its plugins re-resolve against ryoku-oh-my-zsh's provides in the same install
  step, and the undo script puts the framework back. Rebuilt the committed
  binary + checksum.

### Fixed
- **Converting a box no longer aborts on the Plymouth splash theme.**
  `ryoku-desktop` owns `/usr/share/plymouth/themes/ryoku/`, so a resume after a
  killed run, a box carrying an older Ryoku deploy, or the ISO installer's seeded
  theme made `pacman -Syu ryoku-desktop` die with
  `/usr/share/plymouth/themes/ryoku/bullet.png exists in filesystem`. The desktop
  transaction now `--overwrite`s that path alongside the privileged helpers and
  polkit rules (`ryokuOverwriteGlob`), matching the ISO installer and `ryoku
  update`, so the package adopts the unowned copies instead of aborting. Rebuilt
  the committed binary + checksum.
- **Converting a host that keeps its own bootloader no longer aborts on the
  limine hooks.** `limine-mkinitcpio-hook` and `limine-snapper-sync` pull limine
  and mkinitcpio back in as depends and ship hooks under `/etc/pacman.d/hooks`,
  which collide with a distro that already owns those paths (Garuda's
  `garuda-hooks`). They now sit in the boot-chain skip list next to limine,
  mkinitcpio and snapper, so a converted box keeps its existing boot stack.
- **Existing Arch systems with a supported ASUS Aura laptop keyboard now select
  the native `asusctl` provider during conversion.** The installer sparse-checks
  out and runs the same hardware probe as the ISO backend; other hardware never
  receives the package.

- **Installing over Omarchy 4 no longer dies at "Updating the system".** Omarchy
  ships an alpm hook (`00-omarchy-update-guard.hook`, `AbortOnFail`) that refuses
  any `pacman -S -u` it did not start, and both `updateCmd` and `installCmd` are
  `-Syu`, so the conversion aborted with `failed to commit transaction (failed to
  run transaction hooks)` before a single package was fetched. The hook is now part
  of what "Retire the Omarchy repo" retires -- moved aside as `.pre-ryoku` with the
  undo in `restore.sh`, because it would otherwise keep blocking `ryoku update` on
  the converted box -- and every `pacman` call carries the escape hatch the guard
  itself documents until that happens, so declining the retirement no longer means
  declining the install. Rebuilt the committed binary + checksum.
- **Converting a box no longer seeds over its default apps.** The installer
  seeded Ryoku's map into `~/.config/mimeapps.list`, the file every "Set as
  default" writes, which then froze: the user's later picks were what an update
  overwrote. `ryoku-desktop` (and, from source, `deploy.sh`) installs the map to
  `/usr/share/applications/mimeapps.list` instead, so the seed is gone from
  `engine.go` and the user's own file is never written by the install. Rebuilt
  the committed binary + checksum.
- **The GPU driver step no longer aborts the whole install, and no longer
  installs against a stale package db.** `stepDrivers` ran the per-vendor
  `pacman -S` scripts (amd/intel/vulkan/nvidia) with no db refresh and returned
  the first non-zero straight up, so a transient mirror hiccup -- or a repo
  publish or a resume landing on this step after the earlier `pacman -Syu`
  steps were already skipped -- made pacman try to fetch package versions the
  mirror no longer serves ("failed retrieving file"), killing the desktop
  install at "Setting up GPU drivers" for AMD and NVIDIA boxes alike. It now
  clears resumed `.part` downloads and runs `pacman -Syu` first (the same
  hardening `stepPackages` already has), then treats a failing vendor script as
  a warning and continues -- matching `installation/backend/lib/drivers.sh` --
  so the box still boots on the iGPU/software renderer and `ryoku doctor` heals
  the driver on first boot. Rebuilt the committed binary + checksum.

- **A shell-installed box now gets the identical package set an ISO box does.** The
  installer reads `system/packages/base.packages` from the payload -- the same
  manifest the ISO pacstraps -- instead of a hand-kept `sessionPkgs` list that had
  drifted (missing `bluez`, `rtkit`, `ddcutil`, `gpu-screen-recorder`, `hyprsunset`,
  fonts and more), so features silently differed between ISO and shell users. The
  boot chain (bootloader/initramfs/encryption/snapshots) is skipped since a
  converting machine owns its own. `ryokuPkgs` is reduced to `ryoku-keyring` +
  `ryoku-desktop` (the umbrella pulls the rest), matching the ISO. Rebuilt the
  committed binary + checksum.

### Added

- Safety gates: non-systemd systems (Artix/openrc/runit/s6/dinit) are
  refused before anything runs; Secure Boot is read from the
  SecureBoot/SetupMode efivars and, when enforcing, forces the NVIDIA
  toggle off and locked (unsigned DKMS modules are rejected at boot while
  nouveau gets denylisted: black screen), with the way out named in the
  plan and at verify time; Manjaro requires typed consent in the TUI, is
  refused under `--yes`, and `RYOKU_ALLOW_MANJARO=1` overrides both.
- DE coexistence: GNOME/KDE/Cinnamon/Xfce are detected, never uninstalled,
  and named as still selectable at login. The greeter theme is its own
  toggle, default off when KDE's `kde_settings.conf` owns
  `/etc/sddm.conf.d` (turning it on writes a `zz-ryoku.conf` that sorts
  last and wins). Ex-GNOME boxes get `pam_gnome_keyring` re-added to
  `/etc/pam.d/sddm` so the GDM-era login keyring keeps auto-unlocking.
  Keyboard and monitor salvage learned GNOME (gsettings input-sources,
  `monitors.xml`) and KDE (`kxkbrc` with `Use=true`, Plasma 6
  `kwinoutputconfig.json`).
- Rice migration: ML4W, HyDE (and hyprdots), JaKooLit, end-4
  illogical-impulse, and Caelestia are detected by marker paths and named
  in the plan; HyDE's user units joined the conflict list and
  `illogical-impulse-*` metas are swept into the rival removal. Plain
  Hyprland setups get their `monitor=`/`monitorv2`/`input` intent salvaged
  from the hyprlang tree (`source=` includes, `$var` expansion, `desc:`
  pins kept) into `monitors_user.lua`/`keyboard.lua`.
- sway salvage: output and input grammar (multi-subcommand lines folded per
  output, `type:keyboard` > `*` > first device) feeds the same pin path;
  sway stays installed as a fallback session and its config joins the
  backup.
- Cross-run resume: completed step ids and the backup dir persist in
  `~/.local/state/ryoku/shell-install-state.json`; a rerun offers to resume
  from the failed step (automatic with `--yes`) and continues the same
  backup dir. Deleted after a fully successful run.
- `--uninstall`: removes the ryoku packages, drops the `[ryoku]` stanza,
  and walks the backup chain newest to oldest running each `restore.sh`
  with confirmation, which also re-enables the services recorded there.
- The plan screen groups toggles under section headers once the list grows
  past ten entries.

### Added

- Standalone no-ISO installer: `install.sh` curl bootstrap plus the
  `ryoku-shell-install` bubbletea TUI. Scans the machine, backs up configs
  with a generated `restore.sh`, removes rival quickshell shells, disables
  conflicting daemons and display managers, trusts the `[ryoku]` repo, installs
  the desktop set, wires SDDM/qylock/NetworkManager, materializes per-user
  config (salvaging the keyboard layout from a niri setup), builds the AUR
  extras, and converges with `ryoku doctor`. Headless `--yes` and `--dry-run`
  modes included.

### Added

- Developer toolchain toggle (default on): installs `dev.packages`
  (go/rust/node/python/mise) for ISO parity. Without go, `ryoku recovery`
  (rebuild from source) failed its preflight on shell-installed machines.
- Omarchy retirement: an ex-Omarchy box keeps the `[omarchy]` repo and routes
  core/extra through Omarchy's own mirror. When detected, the installer drops
  the repo stanza, restores a standard Arch mirrorlist, and removes
  `omarchy-keyring` (originals kept as `*.pre-ryoku`, undo lines in
  `restore.sh`).

- niri migration now carries real intent over: the full xkb setup (layout,
  variant, options) read across config.kdl and its includes lands in
  keyboard.lua, and output blocks (rotation, scale, position, mode, off, VRR)
  become monitors_user.lua pins that autoscale respects. User-level
  xdg-desktop-portal config is moved aside, the systemd user tree is backed
  up so restore.sh can put wants-wiring back, and clipboard/gamma daemons
  joined the conflict list.

### Changed

- `wallust` dropped from the installer's AUR extras (`aurPkgs`): it now ships from
  the `[ryoku]` repo as a hard `ryoku-desktop` dependency, so the packages step
  already pulls it. `stepVerify` treats it as a hard check (colors follow the
  wallpaper) and `stepAUR` no longer best-effort-builds it; awww/mpvpaper stay
  healed by the `ryoku doctor` pass.
- `rust` installs by default now (moved from the devtools-gated `devPkgs` into the
  always-installed `sessionPkgs`), matching the ISO. The shell's Rust AUR
  dependencies (such as `awww`) need the toolchain to build, so it ships whether or
  not the developer-tools toggle is on.

### Fixed

- The `[ryoku]` stanza swap pins `/etc/pacman.conf` to 0644. The whole-file
  rename writes a new inode whose mode followed the invoking user's umask
  (sudo propagates it), so a umask-077 box flipped pacman.conf to 0600 and
  broke every non-root pacman reader, including this installer's own resume
  read; the swap now chmods before the atomic mv, and the stanza is composed
  in one redirection so no helper temp file can be left behind.
- `install.sh` refuses a non-systemd system before downloading anything. The
  binary already refuses (the session and services are systemd units), but the
  bootstrap let Artix users fetch the installer first and fail mid-run; the
  gate now sits with the other preflight checks.
- The `[ryoku]` pacman.conf stanza lands via a whole-file rename, not `>>`.
  A crash mid-append could leave a truncated stanza that pacman rejects while
  a resumed install's "already present" check still matched `[ryoku]` and
  skipped the repair, wedging pacman until a hand edit.
- The post-driver initramfs rebuild probes for the box's actual generator
  (limine-mkinitcpio, mkinitcpio, dracut) and warns instead of aborting the
  install when none is found or the rebuild fails.

- Icon theme reaches shell-installed boxes: `ryoku-desktop` now depends on
  `papirus-icon-theme` (the theme its shipped `qt6ct.conf` selects), so the
  installer pulls it in with the desktop set and the launcher's all-apps grid
  resolves every app logo. The migration backup also carries `.config/qt6ct`
  aside (was `.config/kdeglobals`, no longer shipped) so a prior Qt config is
  preserved before `ryoku materialize` lays the Ryoku one.

- First boot flashed Hyprland's "Your config has errors" overlay: the shipped
  config pcall-requires optional drop-ins that don't exist on a fresh home and
  Hyprland reports the caught failure anyway. The installer now seeds
  comment-only stubs for the six optional files after `ryoku materialize`;
  they become redundant (but stay harmless) once the searchpath-probing
  loader ships in `ryoku-desktop`.
- The package step now survives a repo publish landing mid-install. It
  clears leftover `.part` downloads first (a resume against a mirror whose
  same-name bytes changed trips pacman's "Maximum file size exceeded" cap,
  and every retry inherited the stale prefix), and installs with
  `pacman -Syu` instead of `-S`, so a resumed run transacts against the db
  the mirror serves now rather than the one its first attempt synced. Pairs
  with the publish-side fix that makes published filenames immutable.
- Child output no longer tears the install screen. AUR builds shell out to
  curl, whose progress meter repaints with bare carriage returns; rendered
  raw inside the log panel they jump the cursor to column 0, smear box
  borders across the terminal, and leave panels drawn in the wrong place.
  Every line now passes through a terminal-semantics cleanup (keep the text
  after the last \r, space out tabs, drop control bytes) before it reaches
  the TUI or the log file.
- No child of the installer can ask for a password over the TUI anymore. A
  CachyOS convert watched "[sudo] password for ..." sit on top of the install
  screen until the fish step: the AUR step's `makepkg -si` and the helper's
  own sudo prompt straight on /dev/tty when the cached credential lapses, and
  the TUI never repaints that region, so the prompt both blocks and lingers.
  The yay bootstrap now builds unprivileged and installs through the engine's
  `sudo -n`, helpers run with `--sudoflags=-n`, the driver/sddm/qylock
  scripts use `sudo -n`, and the keepalive refreshes every 20s instead of
  60s, so short sudoers timeouts stay covered and any lapse fails loudly
  into the log instead of hanging invisibly. Each step change also clears
  the screen, so nothing a child writes to the tty can stick around.
- Downloads no longer look like a stalled password prompt. pacman's progress
  repaints end in carriage returns, and the log panel only surfaced
  newline-terminated lines, so multi-minute downloads showed a frozen panel
  with ":: Proceed with installation? [Y/n]" as the last visible line. The
  output reader now treats \r as a line ending too and streams the repaints
  as live progress lines that replace themselves in the panel, rate-capped,
  while the log file keeps only completed lines.
