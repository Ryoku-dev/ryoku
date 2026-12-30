# Changelog: system/

## Unreleased
- **Updating Ryoku on Fedora no longer leaves sleep blocked.** The step that
  hands a running session to the new version was refused by SELinux, printed
  `session cutover failed`, and after a plain `dnf upgrade` the computer would
  not suspend until a reboot.
- **Void packages build again.** The build and the installer check
  UniversalRepository's packages with its new signing key, and a failed check
  names the file and the key.
- **Lithic shows icons on Fedora.** The Fedora extras installed only the
  Rounded cut of Material Symbols, so Lithic, which draws with Sharp, showed
  each icon as its name (`wifi_off`). Sharp and Outlined now ship beside it,
  pinned to the same commit (`fedora/system/extras/ryoku-install-extra`).
- **A package update no longer runs an old home `ryoku`.** The power-policy
  handover called whatever `ryoku` came first on PATH, so a stale dev build in
  `~/.local/bin` laid the packaged config over the checkout and the shell broke.
  It now runs the `ryoku` installed beside it (`hardware/power/ryoku-power-cutover`).
- **The power-policy handover skips the install chroot.** The package guard,
  the scheduled cutover and both pacman hooks retried against the live ISO's
  logind and failed after several seconds on every install; inside a chroot
  they now do nothing (`hardware/power/ryoku-power-cutover`,
  `ryoku-desktop.install`).
- **One app that fills memory is killed before the desktop freezes.** Arch and
  CachyOS installs turn on `systemd-oomd` for apps, and the shell keeps 768M of
  RAM and no swap (`memory/`). Updates turn it on once; disabling it sticks.
- **Oni Helper's desktop authorization is removed.** Its browser setup now
  belongs to the standalone Ryoni application.
- **The container helper and its polkit rule are gone.** `ryoku-docker` and
  `46-ryoku-docker.rules` only served the retired Cobalt download engine
  (`containers/`).
- **App installs have their own narrow administrator authorization.**
  `pkexec` selects `dev.ryoku.apps.manage` only when `/usr/bin/ryoku-host`
  receives `apps` as its first argument and keeps a successful
  authentication for the session (`policy/dev.ryoku.apps.policy`,
  `policy/56-ryoku-apps.rules`).
- **A pairing code shown twice in a row is shown both times.** The agent
  dropped a display code it had just shown, even after the first request was
  canceled; a cancel or a new request now starts fresh
  (`hardware/bluetooth/ryoku-bt-agent`).
- **Pairing a phone, earbuds or another computer no longer hangs.** Devices that
  ask the user to compare a passkey (numeric comparison) were never answered:
  the pairing agent printed the question where nothing could read it, so
  bluetoothd canceled the pairing after about 30 seconds. The agent now shows a
  notification with the code and Pair and Cancel buttons,
  types the answer back, closes the notification when the request is canceled,
  and shows the code to type on the device when the device asks for one
  (`hardware/bluetooth/ryoku-bt-agent`, `../tests/bt-agent-confirm.sh`).
- **Laptops whose lid only shows up under ACPI are recognized on NixOS.**
  The `/proc/acpi/button/lid` fallback checked with `compgen`, which the bash
  Nix runs scripts with does not have, so it never matched
  (`hardware/power/ryoku-hw-laptop`).
- **The ASUS backlight fix leaves working AMD backlights alone on NixOS.**
  Its "amdgpu_bl already present" check used `compgen`, which the bash Nix runs
  scripts with does not have, so it never matched and the boot parameter was
  added anyway (`hardware/display/ryoku-hw-backlight-fix`).
- **Switching Wi-Fi to wpa_supplicant keeps Wi-Fi working on NixOS.** The
  interface checks used `compgen`, which the bash Nix runs scripts with does not
  have, so no radio got a managed interface back after iwd stopped
  (`hardware/network/ryoku-wifi-backend`).
- **GPU detection finds the graphics cards on NixOS.** Its render-node and
  ACPI lid checks used `compgen`, which the bash Nix runs scripts with does not
  have, so every GPU was skipped as display-only
  (`hardware/gpu/ryoku-gpu-detect`).
- **niri logins no longer log a false config-reload failure.** The session
  start drops the compositor's "does not support config.reload" notice, which
  it already treats as success, and still shows the compositor's own error when
  a reload really fails (`hardware/power/ryoku-power-cutover`,
  `../tests/power-cutover.sh`).
- **Game Mode is one click again on boxes with home copies of its helpers.**
  A `~/.local/bin` copy of `ryoku-game-tune` or `ryoku-wifi-powersave` no
  longer shadows the packaged one: Game Mode and the helpers' own escalation
  always run the root-owned `/usr/bin` copy that polkit authorizes, never a
  user-writable one. `ryoku-dns`, `ryoku-gpu-mux` and `ryoku-docker` escalate
  the same way, and the dev deploy installs the game tune helper and its rule
  to `/usr/bin`
  (`hardware/power/ryoku-game-tune`, `hardware/network/ryoku-dns`,
  `hardware/gpu/ryoku-gpu-mux`, `containers/ryoku-docker`,
  `../ryoku/shell/scripts/ryoku-cmd-game-mode`, `../tests/game-mode.sh`).
- **Bluetooth can turn back on after a legacy rfkill block.** Power-off now
  records the user's choice through BlueZ without soft-blocking platform radio
  switches, while power-on clears old blocks and waits for the controller to
  reappear (`hardware/bluetooth/ryoku-bluetooth-power`).
- **Power-profile switches no longer ask an administrator for a password.**
  A dev deploy's `~/.local/bin/ryoku-power` can shadow the packaged helper, but
  privileged writes now cross through the exact root-owned `/usr/bin/ryoku-power`
  path authorized by polkit. Already-converged profiles still skip escalation
  entirely (`hardware/power/ryoku-power`, `../tests/power.sh`).
- **Locking no longer piles up lock screens for logged-out sessions.** Old sessions
  stop retrying their locks, and a new attempt reuses the lock screen already
  running (`hardware/power/ryoku-power-cutover`, `../ryoku/shell/ipc/`).
- **QMK keyboard lighting names the package each edition can install.** Arch and
  CachyOS use the `qmk-hid` AUR package while Fedora and Void translate it to
  their shipped providers (`../fedora/packages/translations.tsv`,
  `../void/packages/translations.tsv`).
- **Global user services no longer start in the login greeter.** Every
  systemd user unit enabled for all accounts rejects system users, so SDDM
  cannot launch Rashin, take its dashboard port, or start Ryoku's other
  desktop services before login. The shared unit sources reach Arch,
  CachyOS, and Fedora 44 and 45 packages.
- **Palette Bridge starts only when requested.** Its shared service activation
  policy is on-demand, so installing the runtime does not start or enable it
  automatically. Existing manual service choices remain untouched by service
  reconciliation (`services/manifest.tsv`).

- **User changes have a narrow administrator authorization.** `pkexec` selects
  `dev.ryoku.users.manage` only when `/usr/bin/ryoku-host` receives `users` as
  its first argument, keeps a successful administrator authentication for the
  session, and leaves every later argument to the helper's typed validation
  (`policy/dev.ryoku.users.policy`, `policy/54-ryoku-users.rules`).

- **A failed display wake no longer leaves the displays marked off.** When
  every `ryoku-idle output-on` retry failed, its generation file stayed
  behind, and the shell's new presence topic reads that file as "displays
  off" and pauses its readouts. Exhausted retries now clear their own
  generation, while a newer output-off still wins
  (`hardware/power/ryoku-idle`, `tests/idle-policy.sh`).

- **The lid daemon sleeps between events.** `ryoku-clamshell daemon` woke
  every second to check whether its hardware, lid and login1 monitors were
  still alive. Each monitor now announces its own exit into the daemon's
  event pipe, so the main loop blocks for a minute at a time and keeps the
  owner monitor's 3 s grace as a deadline only while that monitor is down; a
  monitor killed without a chance to announce is still noticed within the
  minute (`hardware/power/ryoku-clamshell`, `tests/clamshell-policy.sh`).

- **The lid daemon stops forking while it waits.** `ryoku-clamshell daemon`
  checked its helpers with `awk` twice a second (about 120 launches a minute
  on a laptop doing nothing) and read its state files with `cat`, `tr`, `id`
  and `readlink`. Those reads are bash builtins now, so an idle daemon launches
  nothing; the lid policy is unchanged (`hardware/power/ryoku-clamshell`,
  `tests/clamshell-policy.sh`).

- **One Bluetooth codec watcher per login.** `ryoku-bt-audio watch` takes a
  per-user lock, so a compositor reload or a switch no longer leaves a second
  `pactl subscribe` behind (`hardware/audio/ryoku-bt-audio`).

- **Logging out fully releases the graphical session.** When login1 removes the
  desktop session, the power lifecycle now stops its graphical session targets
  as well as Ryoku's services, so the next desktop can start cleanly.

- **Authorization rules survive desktop package upgrades.** Arch, Fedora, and
  Void ask the running polkit daemon for a full rules reload only after their
  package transaction has finished writing Ryoku's rules, without restarting
  the daemon or disconnecting the desktop authentication agent.

- **Service activation now comes from one manifest.** Arch, Fedora, and Void
  package hooks reconcile the same system service policy, while doctor
  reconciles each user's session roster without reviving services they disabled.
  A new systemd unit and runit service become active on update after one
  `system/services/manifest.tsv` row.

- **System package actions now work on Fedora.** The package helpers and
  Ryostore route installs, removals, availability checks, and native advice
  through the DNF host seam instead of assuming pacman. The Fedora installer
  uses the shared hardware and session helpers, switches GDM to SDDM, and keeps
  NVIDIA on nouveau in this release.
- **Void and Fedora share one package-lane resolver.**
  `system/packages/resolve` reads either edition's translation table for the
  desktop, development, hardware, session, and compositor lanes.

- **Package cutover waits for the native transaction.** The deferred live
  session cutover now waits for DNF or RPM work and the XBPS lock as well as
  pacman's database lock.

- **The system helpers ask the host instead of assuming systemd and pacman.**
  DNS, the network kill switch, the Wi-Fi backend and region, Docker, the audio
  restart, 32-bit GPU libraries and the AMD, Intel, Vulkan and NVIDIA driver
  steps now go through `ryoku-host`, so they behave the same on Void's runit
  and xbps as on Arch. Arch runs the same commands as before. On Void, NVIDIA
  installs the generation-correct nonfree branch, matching headers and optional
  32-bit libraries, then enables early KMS only after the module exists. A
  pre-initramfs kernel hook restores nouveau automatically when a later DKMS
  build fails.

- **Void exposes system service health to the desktop doctor.** Its package
  grants wheel users one passwordless, fixed-argument read-only
  `ryoku-host svc --system failed` query; every other root action keeps the
  existing sudo policy.

- **Void keeps live sessions safe through package cutovers and kernel updates.**
  Runit sessions now use `ryoku-host` transient guards and elogind inhibitors
  while sleep, lid, lock, and wallpaper owners are replaced. The packaged Void
  kernel hook also rebuilds the Limine menu after dracut creates or removes an
  initramfs, so regular `ryoku update` deliveries keep installed systems current.

- **Idle works on Void.** `ryoku-idle` drives swayidle when hypridle is not
  installed, with the same lock, screen-off and suspend timers, so Void (which
  packages swayidle, not hypridle) dims, locks and sleeps like Arch.

- **The package power cutover only touches sessions Ryoku runs in.** The
  `ryoku-desktop` hook used to pick up any Wayland session whose compositor has
  a Ryoku provider. That included a rival shell's Hyprland session during a
  shell install, where it started the Ryoku session inside that desktop. It now
  skips sessions with no Ryoku daemon running. A failed cutover also stops its
  qylock generation guard instead of leaving it holding the launch lock, which
  blocked every lock screen and later `install-qylock` run.

- **The base set gained the iRiS frame's fonts.** `ttf-rubik-vf` and
  `ttf-readex-pro` join `base.packages`, both shipped from [ryoku], so every
  install and update carries the numerals and title faces the frame's QML
  hardcodes; without them the desktop renders on a fallback face with wrong
  metrics.

- **Lock, wake and lid each have one owner, and suspend now fails closed.** The
  shell daemon bound to the foreground graphical session owns login1's delay
  inhibitor and long-lived hard block. Before ownership moves, the outgoing
  session is qylock-secured; every other online same-user session has its own
  session-scoped qylock and foreground observer. Only the foreground session may
  request suspend or unlock. Every shipped suspend path uses
  `ryoku-shell suspend`, which refuses to sleep until qylock is
  compositor-secure. Resume starts output and lighting recovery immediately,
  bounds every provider attempt, and retries protection in order. `hypridle`
  owns only timers. `ryoku-clamshell` owns lid events only for the active
  session, follows login1 activity and owner restarts, and treats matching
  close/open compositor edges as authoritative. AC plus an external display
  stays live without an unnecessary lock; every other close uses the secure
  transaction. Logind supplies the safe fallback when no session owns the
  switch. Hyprland alone performs the panel handoff; niri keeps native topology.
  Login, updates, package hooks and live checkout deploys use one guarded
  session-lifecycle helper while they replace shell, idle, clamshell and
  wallpaper owners; doctor stages qylock repairs under its generation guard for
  the next managed activation. Lockscreen generations are leased end to end;
  unlock substitutes a durable sleep block while a daemon generation restarts.
  Failure leaves protection held until retry or reboot. See
  `docs/compositors.md` and `system/hardware/README.md`.

- **The GPU MUX knob is GUI-reachable without a terminal.** `ryoku-gpu-mux
  set` escalates through pkexec under a scoped polkit grant
  (`hardware/gpu/45-ryoku-gpu-mux.rules`, wheel, the one program), so the
  Hub's Machine page can flip display routing; the change still only takes
  effect at a reboot the user performs.


- **The base set no longer installs Spotify.** `spotify-launcher`,
  `spicetify-cli` and `spicetify-marketplace` are out of
  `system/packages/base.packages`; Ryotunes is the music app a fresh install
  gets. A Spotify a user installs themselves is untouched.

- **`ryoku update` no longer deadlocks on the Oh My Zsh swap.** CachyOS-era
  installs carry `cachyos-zsh-config`, which depends on `oh-my-zsh-git`;
  ryoku-oh-my-zsh previously conflicted with that package without providing
  it, so pacman offered the removal and then refused it ("removing
  oh-my-zsh-git breaks dependency"), failing every full upgrade. The package
  now version-provides, conflicts with and replaces both `oh-my-zsh` and
  `oh-my-zsh-git`, so `-Syu` swaps the AUR tree in one transaction. This same
  package contract serves existing systems, the script installer and the ISO
  package closure (`release/packages/ryoku-oh-my-zsh/PKGBUILD`).

- **CachyOS's Qt5 SDDM greeter now has its native Wayland platform plugin.**
  `qt6-wayland` cannot supply a QPA plugin to a Qt5 process; base installs and
  the `ryoku-desktop` dependency closure now include `qt5-wayland`, so the
  Wayland greeter starts on fresh ISO installs, script conversions, and
  existing systems after an update.

- **The render pin now covers laptops.** `ryoku-gpu` pinned the strongest GPU
  only on desktops, so a hybrid laptop composited, blurred and decoded video on
  its iGPU -- the same die as the CPU -- and the package cooked while a discrete
  GPU sat parked. The default policy now pins the discrete GPU everywhere; the
  graphics mode the user chose is stamped into gpu.lua
  (`-- ryoku-gpu-mode: hybrid|performance|passthrough`) and login-time
  `persist` honours it, so Hybrid stays an explicit opt-out for battery.
  `check-pin` grew a `missing-pin` verdict so the ryoku doctor writes the pin
  on machines the old policy left unpinned, and `mode performance` names the
  reboot-gated `ryoku-gpu-mux set discrete` step on MUX laptops
  (`system/hardware/gpu/ryoku-gpu`, `tests/gpu-pin-policy.sh`).

### Added
- **Profile and lab-host changes have narrow polkit actions.** Local active
  sessions authenticate as an administrator for only the matching
  `ryoku-host profile` or `ryoku-host hosts` command.
- `hardware/gpu/ryoku-gpu`: `order --effective [PATH]` prints the AQ_DRM_DEVICES
  value the compositor would actually read, straight from the pin file, while
  the plain `order` keeps reporting the policy's recommendation (and keeps
  exiting 1 under a stored hybrid/passthrough choice). doctor's reverse-PRIME
  guard (#270) audits the machine as it is, and previously went blind exactly
  when a forced or drifted pin coexisted with an opt-out mode stamp.
- `ttf-maple-mono-nf` (release/packages + base.packages): Maple Mono, Nerd Font
  variant, shipped from [ryoku] as the upstream prebuilt NF release so it
  pacstraps on install and updates with `ryoku update`. Offered as the monospace
  font in Hub > Global.
- `containers/ryoku-docker` and `containers/46-ryoku-docker.rules`: the one
  privileged door for container work, which is what makes the stash "Cobalt
  engine" switch a switch instead of a chore list. Verbs: `state` (read-only
  facts, never escalates), `provision` (enable `docker.service`, ensure the
  `docker` group, add the invoking user, wait for the socket), and
  `container-status` / `container-up` / `container-down` for the single
  `ryoku-cobalt` container.

  It escalates through pkexec rather than relying on the `docker` group, and that
  choice is the whole reason first-run setup needs no reboot: adding a user to a
  group does not affect the session they are already in, so a group-based design
  ends its first run at a reboot prompt. The group is still added, because a user
  who types `docker` wants it, but nothing here waits on it.

  SECURITY: the polkit grant is passwordless, so there is deliberately NO docker
  passthrough verb. Every container action is a fixed argument vector with a
  hardcoded image and container name, and the only caller-supplied value (a port)
  is range-checked to an integer 1024-65535 before anything escalates. A helper
  that forwarded caller flags to `docker run` would be root via `-v /:/host`.
  `tests/cobalt-setup.sh` asserts the refusals rather than the acceptances, and
  that each one happens before the privilege boundary.
- `policy/52-ryoku-timedate.rules`: a polkit rule that lets the active desktop
  user (in `wheel`) set the system time zone without a password, so the Hub's
  world-map time zone picker applies `org.freedesktop.timedate1.set-timezone`
  in one click. Installed to `/usr/share/polkit-1/rules.d/` by the ryoku-desktop
  package.

### Fixed
- **The kill switch no longer locks the shared state dir.** `ryoku-network-kill`
  created its marker's parent with `install -d -m 700`, which chmods an existing
  directory: every Hub Connections toggle put `/var/lib/ryoku` back to
  root-only, against the tmpfiles contract of 0755. Sessions then could not
  record their boot-ok files and `ryoku update` could not stat the power-cutover
  marker. The helper now matches the contract and repairs a drifted mode
  (`hardware/network/ryoku-network-kill`, `tests/network-kill.sh`).
- **Deploys and updates no longer strand a niri desktop.** On a niri login
  started through niri-session the compositor runs outside the login scope, so
  the power cutover found no session environment, stopped the shell and never
  restarted it; it now falls back to the session's own Wayland clients
  (`hardware/power/ryoku-power-cutover`).
- `hardware/power/ryoku-power-cutover`: a killed generation guard releases
  its locks. The hold's keep-alive coprocess inherited the launch and
  generation flock fds, so a holder killed mid-swap left the locks pinned by
  an orphan and every later cutover waited on the guard forever
  (`tests/power-cutover.sh`).
- `hardware/power/logind-ryoku-lid.conf`: raise `InhibitDelayMaxSec` to 15s.
  The always-on shell daemon holds a `sleep` delay inhibitor across suspend while
  it puts a secure lock up, and logind's 5s default expired first on a Quickshell
  lock that also had to wait out a display reconfigure (undocking as the lid
  shuts), so the machine suspended with the session unlocked. logind logged it
  and went ahead anyway: "Delay lock is active ... but inhibitor timeout is
  reached". The inhibitor is released the moment the lock is up, so a normal lid
  close still suspends immediately.
- `boot/limine/limine.conf`: ship `default_entry: 1` (the bootable flat
  placeholder) plus `remember_last_entry: yes`, not the bare `2`. Limine's
  numeric `default_entry` counts top-level entries, so once
  limine-mkinitcpio-hook makes entry 1 a directory, `2` lands on the `/EFI
  fallback` sibling, which chainloads Limine and loops the countdown forever.
  The installer finalize and the doctor reconciler repoint it at the kernel's
  entry path.
- `boot/limine/default.conf`: `MAX_SNAPSHOT_ENTRIES` now matches snapper's
  `NUMBER_LIMIT` (10). At 5 every limine-snapper-sync run warned about the
  snapshots it could not list, and the boot menu showed half the rollback
  depth the retention policy keeps.

### Added
- `extras/ryoku-extras-install`: `plugin` bundle items now install (fetched into
  `~/.local/share/ryoku/plugins` via `ryoku-hub extras plugin`) instead of being
  deferred, and report real present/absent state. Removal deletes the plugin's
  files while leaving the user's placement in `plugins.json`.
- `packages/`: base, hardware (per-vendor GPU drivers and microcode), aur, and dev
  package lists.
- `boot/`: Limine config with Ryoku branding, the Plymouth theme, and the
  mkinitcpio hooks.
- `hardware/`: `ryoku-gpu` (picks and pins the strongest GPU), `ryoku-monitor`
  (HiDPI autoscale), the GPU udev rule, and per-vendor driver scripts. GPU and
  monitor settings are written as Hyprland Lua drop-ins.
- `extras/`: the helpers behind the Hub's Extras section (`ryoku-extras-install`
  and the `ryoku-pkg-*` routing wrappers) that install, remove, and report the
  optional bundles from the `ryoku-extras` catalogue.

### Fixed
- `hardware/drivers/nvidia.sh`: keeps an already-installed NVIDIA module
  package instead of forcing a -dkms one next to it. CachyOS ships
  kernel-matched prebuilt modules (`linux-cachyos-nvidia-open`) that conflict
  with `nvidia-open-dkms`, so the old behaviour aborted the whole transaction
  under `--noconfirm`. The initramfs pacman hook also lost its
  `Depends=mkinitcpio` and now probes for limine-mkinitcpio, mkinitcpio, or
  dracut, and prebuilt module packages join its trigger list.
- `hardware/display/ryoku-monitor`: autoscale picked absurd scales inside
  virtual machines. A hypervisor fabricates the guest display's EDID, so the
  px/mm density math ran on fiction (a plausible fake physical size sails past
  the existing zero/absurd-DPI guards straight into the 1.25-2.0 buckets).
  Autoscale now pins the 1x bucket for every output of a VM guest
  (`systemd-detect-virt --vm`) and for `Virtual-*` connectors on bare metal;
  the host window does the real scaling anyway. `RYOKU_MONITOR_VM` overrides
  detection for tests, and `monitors_user.lua` pins still win as before.
- `hardware/gpu/ryoku-gpu-detect`: GPU detection could hang indefinitely. It
  reads NVIDIA VRAM from `nvidia-smi` (and model names from `lspci`), and a
  runtime-suspended or wedged GPU can make `nvidia-smi` block forever, stalling
  `ryoku-gpu detect` and every caller (including the Hub GPU page). The host
  probes now run once, in parallel, under a hard `timeout` (8s default, override
  with `RYOKU_GPU_PROBE_TIMEOUT`): a single pass covers every GPU, so the wait is
  one window instead of one per card and the budget can be generous without
  serialising. A probe that times out degrades to no VRAM/model rather than
  hanging; the GPU is still detected and classified.
