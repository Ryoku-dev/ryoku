# Changelog: system/hardware/

## Unreleased

### Changed
- `power/ryoku-idle`: **screens that idle turned off stay off until real input.**
  Hyprland restarts the idle timers when a window maps or focus moves, and
  `ryoku-idle` took that for the user coming back. While the screens are off, a
  second `hypridle` now listens for input only and decides when to wake them.
  `output-sync` turns a display off again when it reconnects in that state, as
  monitors that drop their HDMI link in deep standby do. Input in the
  first second after the screens go dark, and switching idle off, both end that
  state, so a display plugged in later cannot turn the screens off on someone at
  the PC. A window that opens within that first second still wakes them. Covered
  by `tests/idle-policy.sh`.
- `bluetooth/ryoku-bluetooth-power`: **an adapter that is already on is left alone
  (#1277).** At login the helper asked for power again after BlueZ had turned the
  adapter on, and on some PCs `bluetoothctl` crashed on that call every time.
  Covered by `tests/bluetooth-power-persist.sh`.
- `audio/ryoku-media`: **the media keys act on the player the bar shows.** Next
  and previous ran bare `playerctl`, which takes the first player on the bus, so
  a paused browser tab could get the key while a song played. All the keys now ask
  the shell for its player and use `playerctl` only when the shell cannot be
  reached. Quick repeated skips all count. Covered by `tests/media-keys.sh`.
- `bluetooth/ryoku-bt-agent`: **the pairing agent no longer wakes every second.**
  The helper holds `bluetoothctl`'s stdin open with `sleep infinity`, as the
  Hyperion unit did, instead of `tail -f /dev/null`.
- `audio/ryoku-volume`: **Volume boost reads the shared `audio.boost` setting.**
  The 150% limit no longer depends on which bar is active.
- `audio/ryoku-volume`: **the volume keys step by a setting.** The grid comes
  from `audio.volumeStep` in shell.json (1 to 20 percent, 5 shipped, the same
  key and range as #927), so Ryoku Settings and the keys agree and one number
  replaces the five-point literal. The old 65 to 67 detour before 70 is gone:
  every press lands on the grid, and `qsbar.audioBoost` still caps the range at
  150%.

### Added
- `power/ryoku-clamshell`: **closed-lid work can continue on battery by choice.**
  The new `onlyWhenPluggedIn` option defaults on, preserving AC-only behavior
  for existing configs. Turning it off keeps the locked, blanked laptop running
  after a battery close or unplug, with secure suspend on lock failure.
  `ryoku-clamshell status` prints `keep-running-battery=allowed|no`. Covered
  by `tests/clamshell-policy.sh` and `tests/power.sh`.
- `audio/ryoku-volume`: **the shared output-volume step is configurable.** The
  helper reads the Hub's 1-20% setting, keeps the existing five-point curve by
  default, and saves changes through `ryoku-shell`. Covered by
  `tests/ryoku-volume.sh`.
- `bluetooth/ryoku-bt-agent`: **the pairing agent no longer floods the journal
  (#869).** The agent unit ran an interactive `bluetoothctl`, so every
  advertising packet from every nearby device during a scan became a journal
  line (400-600 a minute). The shared helper keeps pairing prompts, errors and a
  device's pair, trust, bond and connect changes, and drops the rest, on systemd
  and runit alike. Covered by `tests/bt-agent-filter.sh`.
- `audio/ryoku-bt-audio`: **a choice for the headset mic switch (#878).**
  `ryoku-bt-audio mic off` keeps headsets in stereo playback when an app opens
  a microphone (the mic is then not offered), `mic on` goes back to the default,
  and plain `mic` prints the current choice. It is a saved WirePlumber setting,
  so it survives restarts and updates. Covered by `tests/bt-audio-codec.sh`.
- `power/ryoku-clamshell`: **run on AC with the lid closed (#906).** With the
  new `ryoku-power lid set keepRunningOnAc true` opt-in, a non-docked close on
  AC locks the session through `ryoku-shell` and blanks the internal panel
  through the window-manager seam's `output.power` action instead of
  suspending; opening the lid restores it without changing the saved layout.
  Battery always suspends, an unconfirmed lock falls back to the secure suspend
  transaction, and unplugging AC while the lid is shut suspends at once.
  `ryoku-clamshell lid sync` applies the same policy on a config reload with
  the lid already shut. Covered by `tests/clamshell-policy.sh` and
  `tests/power.sh`.
- `audio/ryoku-media`: **one toggle per media tap.** Runs `playerctl` and drops
  a second call within 200 ms, for headphones that send play and pause together.
- `display/ryoku-monitor`: **a hand-entered resolution is forced, not ignored.**
  When a layout carries a `WxH@rate` mode the panel does not advertise (the Hub's
  new Displays "Custom…" entry), `apply`/`save` generate a CVT reduced-blanking
  modeline (`cvt`, from the already-present libxcvt) and use that, which Hyprland
  accepts as a forced timing; advertised modes pass through unchanged. Covered by
  `tests/monitor-custom-mode.sh`.
- `power/ryoku-power-cutover`: **a shell-owner restart covers the desktop.**
  `restart_shell_owner` raises the reload cover before restarting
  `ryoku-shell.service`, so a session-start recovery, a compositor switch, or
  a power-policy cutover never leaves the screen bare while the fresh shell
  cold-loads. A live cover from the login chain makes the call a no-op, and a
  headless one exits at once.

### Fixed
- `power/ryoku-clamshell`: **unplugging with the lid closed suspends in
  Plugged in mode.** The daemon recognizes a keep-running close even if no
  hardware event updated its cached state before unplugging. Covered by
  `tests/clamshell-policy.sh`.
- `audio/ryoku-mic`: **a saved microphone level is kept at login.** The helper
  capped the default source at Base Volume on every login, overwriting the level
  WirePlumber restored. It now skips the cap when WirePlumber already has a
  saved route for the active input port, while a fresh hot mic is still capped.
  Covered by `tests/ryoku-mic.sh`.
- `power/ryoku-power-cutover`: **locking the screen works after an update that
  ran while it was locked.** `generation-guard-start` gave up after 30 s but left
  its guard queued; the guard took the lockscreen locks at the next unlock and
  held them, so every later lock request hung. Withdrawing it no longer waits on
  the lock the shell's stop step already holds, so stopping the shell while
  locked cannot hang.
- `power/ryoku-power` hides PCIe power saving when the kernel exposes PCI
  link groups without controls. A firmware refusal during login no longer
  fails the rest of the power setup (#1013, #1032).
- `power/ryoku-power`: **PCIe power saving no longer fails over and over on
  firmware that keeps it (#1013).** When the firmware does not hand ASPM to
  Linux, the kernel refuses every policy change, even from root, yet the policy
  still reads, so Settings offered a choice that always failed with a raw
  "write error: Operation not permitted". The refusal now says the firmware
  keeps the setting, and the setting is hidden until the kernel, its command
  line or the BIOS changes (`../tests/power.sh`).
- `gpu/ryoku-gpu-mux`: **a switch undone before restarting is not pending.**
  `status --json` adds `booted_mode`: the wiring in effect since boot, read from
  the card the built-in panel is connected to. `reboot_pending` is true only
  when the chosen mode differs from it. The firmware's own flag stays set after
  a switch back, so it is used only when the booted wiring cannot be seen
  (`booted_mode` "unknown"). Covered by `tests/gpu-mux.sh`.
- `power/ryoku-power`: **a refused battery, ASPM or CPU profile change is not
  kept.** The value was saved to `power.json` before the privileged write, so
  a dismissed password prompt or a value the kernel rejected stayed saved and
  was applied again at every sign-in. `power.json` now goes back to exactly
  what it was when the write fails. Covered by `tests/power.sh`.
- `audio/ryoku-volume`: **a sink that reports a rounded level no longer stalls
  the volume keys (#910).** Some sinks read back one point above what was set
  (65 reports 66), so volume down computed the same level again and took extra
  presses to move. A reported level within one point of the step grid now snaps
  onto it before stepping, for steps of 4 and up; a value genuinely between
  levels still moves one step in that direction, and the 100% cap and the 150%
  boost limit are unchanged. Covered by `tests/key-steps.sh`.
- `gpu/ryoku-gpu`: **a pinned desktop keeps hardware cursors.** Every pinned
  multi-GPU box forced software cursors, for monitors wired to a GPU other than
  the renderer, even with no such monitor. A software cursor is painted into
  every captured frame, so screenshots could show it. `gpu.lua` now forces them
  only while `ryoku-gpu other-screen` finds a monitor connected to another GPU,
  once the config has loaded and on every hotplug: unplugging the last such
  monitor restores the cursor setting the config chose (Hyprland's default or
  a `user.lua` choice) without a restart. Covered by `tests/gpu-pin-policy.sh`.
  Existing pins get it too: `ryoku-gpu check-pin` reports a pin that still
  forces them as `old-cursor`, and `ryoku doctor` (run by `ryoku update`)
  rewrites it with `ryoku-gpu refresh`, which keeps its devices, mode and any
  `RYOKU_GPU_FORCE` override.
- `network/ryoku-dns`: **the DNS picker changes DNS where systemd-resolved
  does the lookups.** NetworkManager stores `[global-dns]` but does not apply it
  with its systemd-resolved backend, so every connection kept the DNS its
  network handed out and choosing Cloudflare, Google or custom servers changed
  nothing. With resolved running, ryoku-dns now stops NetworkManager pushing
  connection DNS (`dns=none`) and gives the servers to resolved as its global
  DNS for every domain; `dhcp` removes both and connection DNS returns.
  `[global-dns]` is still written, so the bar shows the choice.
  Covered by `tests/ryoku-dns.sh`.
- `network/ryoku-dns`: **the resolved takeover only runs where NetworkManager
  feeds resolved.** It needs resolved and NetworkManager running and
  `/etc/resolv.conf` pointing at resolved; it reverts only the links
  NetworkManager manages (a VPN client's DNS stays), and a custom server with
  a leading zero is refused.
- `gpu/ryoku-gpu`: **Performance works again with a monitor on the discrete GPU.**
  When the laptop panel is on the built-in GPU but the dGPU has its own ports,
  Performance pins the dGPU at login only while a monitor is plugged into one.
- `bluetooth/ryoku-bluetooth-power`: **turning Bluetooth off right after login
  stays off.** A login reset still waiting up to 15 s for a slow controller
  could power the radio back on after the newer off; each attempt now checks
  the saved choice first, so the latest on or off wins.
- `audio/ryoku-media`: **one action per media tap, whatever the keys.** The
  200 ms window is shared by every verb, so play-pause followed by pause from
  one headphone tap runs only the first (#764).
- `network/ryoku-wifi-backend`: **switching from iwd back to wpa_supplicant
  keeps Wi-Fi.** iwd swaps each radio's default interface for one of its own,
  which the kernel deletes when iwd quits, so the switch left no Wi-Fi interface
  until a reboot. Leaving iwd now gives every radio that had an interface, and
  lost it, a managed one again (`iw`, each watched for up to 3 s since the
  kernel drops iwd's interfaces just after iwd exits, one radio at a time).
  Covered by `tests/void-wifi-backend.sh`.
- `display/ryoku-hw-backlight-fix`: **ASUS TUF A15 FA507XV brightness keeps
  using its working EC control.** The native-backlight override is now limited
  to the confirmed FA506NCG quirk. An update removes the old broad drop-in from
  every other board and rebuilds its Limine entry.
- `bluetooth/ryoku-bluetooth-power`: **a saved on choice survives the login
  reset.** The same `AutoEnable` window refuses `bluetoothctl power on` with
  `org.bluez.Error.Busy`, and the on path returned that refusal after a single
  try, so `ryoku-bluetooth-reset.service` failed at every session start for the
  default saved choice. Powering on now retries the window the off path already
  waited out. Covered by `tests/bluetooth-power-persist.sh`.
- `bluetooth/ryoku-bluetooth-power`: **a slow controller no longer fails the
  login reset.** Power on and off now wait up to 15 seconds for the controller
  to register and accept, and a refused power on counts once BlueZ reports it on.
- `gpu/ryoku-gpu`: **hybrid laptops no longer pin a renderer that does not own
  the internal panel.** Default and Performance avoid Aquamarine's blank
  login/DPMS path; doctor clears old managed pins. Covered by
  `tests/gpu-pin-policy.sh`.
- `gpu/ryoku-gpu status --json`: **the Hub can gate Performance from the owning
  GPU policy.** It reports availability and the MUX action without duplicating
  panel detection in the UI.
- `power/ryoku-power`: **vendor battery-care controls reach the charge-limit
  backend.** Standard stop thresholds, SMAPI, IdeaPad, LG, Samsung, Sony and
  Huawei interfaces are capability-gated and normalized to the choices their
  firmware supports. Covered by `tests/power.sh`.
- `bluetooth/ryoku-bluetooth-power`: **Bluetooth stays off after login when it
  was turned off.** The login reset restarts bluetoothd, and BlueZ's
  `AutoEnable` is still powering the new controller on when `restore` runs, so
  `power off` was refused with `org.bluez.Error.Busy`, the radio came up on, and
  `ryoku-bluetooth-reset.service` failed. Turning off now waits for the
  controller and retries until BlueZ reports it off, as turning on already
  waited. Covered by `tests/bluetooth-power-persist.sh`.
- `power/ryoku-clamshell`: **lid syncs no longer pile up behind each other.**
  Every compositor config reload starts `lid sync`, and in a reload loop
  hundreds of them queued on the panel lock. A sync that starts while another
  runs now exits at once: the running one reads the lid state itself, and lid
  edges keep their own binds. Covered by `tests/clamshell-policy.sh`.
- `network/50-ryoku-dns.rules`: **the passwordless DNS grant no longer matches
  any path ending in `ryoku-dns`.** The rule tested the program with a basename
  regex, so any executable a local wheel user placed at a path ending in
  `/ryoku-dns` ran as root through `pkexec` with no password: a local privilege
  escalation (GHSA-683q-8wvh-7m89). The grant now pins the exact installed
  helper, `action.lookup("program") === "/usr/bin/ryoku-dns"`, matching every
  other `ryoku-*` polkit rule. Dev boxes keep working because `deploy.sh`
  installs the helper to `/usr/bin` and the shell's `dnsHelperPath()` prefers
  that path.
- `input/62-ryoku-qmk-hid.rules`: **keyboard lighting returns after hotplug.**
  A connected QMK or Vial board triggers the saved lighting apply for each
  active local desktop user on systemd and Void
  (`input/ryoku-hw-qmk`).
- `ddc/ryoku-i2c.sysusers`: **udev no longer fails on the `i2c` group at boot.**
  `60-ryoku-i2c.rules` assigns `/dev/i2c-*` to an `i2c` group that only the Void
  template created, so Fedora and Arch logged `Failed to resolve group 'i2c'` on
  every boot. Systemd editions now ship it as `/usr/lib/sysusers.d/ryoku-i2c.conf`;
  session access through `uaccess` is unchanged.
- `power/ryoku-power-cutover`: **the session watcher reacts only to its own
  session going foreground or background.** `watch-session` subscribes to its
  own login1 session object instead of every session, and ignores idle and
  lock hint changes, so other logins and the greeter no longer make it re-run
  its activity check. Covered by `tests/power-cutover.sh`.
- `audio/ryoku-bt-audio`: **the codec watcher stays asleep between reconnects.**
  `watch` filters the PulseAudio event stream down to card events before bash
  sees it, and a burst of card events from one reconnect now costs one apply
  pass instead of one per event. Covered by `tests/bt-audio-codec.sh`.
- `power/ryoku-idle`: **idle dimming never makes a dark screen brighter.**
  The shared idle policy now lowers the selected panel only when it is above
  20%, keeps the original raw level across overlapping battery and AC
  listeners, and restores it exactly once on input. Interrupted and repeated
  idle cycles use the same runtime transaction on every compositor. Covered by
  `tests/idle-policy.sh`.
- `bluetooth/ryoku-bluetooth-tune`: **paired devices keep their bond after
  disconnecting.** BlueZ now keeps the adapter pairable independently of the
  session agent, so it stores link keys for later reconnects. The existing
  install and upgrade hooks apply the setting on Arch, CachyOS, Fedora, and
  Void. Covered by `tests/bluetooth-tune.sh`.
- `power/ryoku-power-cutover`: **session rebinding cannot erase a live display.**
  The systemd and Turnstile environment bind still clears every session key
  so a handle left by another compositor never survives, but it clears
  `DISPLAY` only when the selected session supplies one. A startup snapshot
  taken before the X server came up now leaves the manager's working value
  alone, so X11 apps started from the launcher keep a display (#494). Covered
  for systemd and runit by `tests/power-cutover.sh`.
- `gpu/ryoku-gpu install-udev`: **packaged installs can find the rule they
  already ship.** The command looked beside `/usr/bin/ryoku-gpu`, while every
  edition installs the source rule in `/usr/lib/udev/rules.d`; it now uses that
  vendor path when no checkout-adjacent source exists.
- `bluetooth/ryoku-bluetooth-power`: **turning Bluetooth off now survives a
  restart.** Every shell toggle records the choice and soft-blocks the radio,
  letting systemd-rfkill restore it before BlueZ starts. The A2DP login reset
  restores the recorded choice after restarting BlueZ, so `AutoEnable=true`
  remains only the fresh-install default. Void has no systemd-rfkill boot
  restore, so its translated login reset applies the same state immediately
  after restarting bluetoothd. Covered by `tests/bluetooth-power-persist.sh`.
- `power/ryoku-power-cutover`: **updates recover a niri-session environment
  without reviving its previous compositor socket.** If no process retained
  `WAYLAND_DISPLAY`, the bind failed even though the sole graphical session's
  user manager still held it. The manager display is now accepted only for one
  unambiguous Ryoku session, and its opaque handles are discarded before
  services restart. The niri provider also replaces a dead inherited
  `NIRI_SOCKET` with the live socket for that Wayland display. Covered by
  `tests/power-cutover.sh` and `ryoku/wm/niri/session_environment_test.go`.
- `drivers/nvidia.sh`: **pre-Turing NVIDIA cards get their driver at install.**
  The target already carries `nvidia-utils` (hardware.packages lays it, and
  CachyOS's hyprland, steam, and proton builds depend on it), and the 580xx and
  470xx utils conflict with it without replacing it. Under `--noconfirm` pacman
  answers that conflict "no", so the driver transaction failed and Maxwell,
  Pascal, Volta, and Kepler cards stayed on nouveau. The legacy branches now
  remove the Turing+ userspace with `-Rdd` first (the legacy utils provide both
  names) and put it back if the install fails. Covered by
  `tests/nvidia-driver-selection.sh`.
- `gpu/ryoku-gpu-lib32`: **a pre-Turing NVIDIA card gets its own 32-bit
  userspace.** It asked for `lib32-nvidia-utils` on every NVIDIA box, which
  pacman resolves to the Turing+ package even when a legacy branch provides the
  name, so the Gaming bundle's driver step conflicted with `nvidia-580xx-utils`
  or `nvidia-470xx-utils` and failed. It now asks for the `lib32-` half of
  whichever package owns `nvidia-utils`. Covered by `tests/gpu-lib32.sh`.
- `gpu/ryoku-gpu-lib32`: **installs on every edition, and as root.** It
  asks `ryoku-host pkg status` which of the wanted 32-bit driver packages the
  edition provides and installs only those, turning on Void's multilib
  repository first. Run as root it no longer dies with
  `line 51: : command not found`, which an empty privilege prefix expanded to.
- `power/ryoku-power-cutover`: **launcher apps inherit the late X display at
  login.** The first fix preserved `DISPLAY` only when Xwayland was already in
  the session scope as the environment bind ran. The bind now waits a bounded
  interval for the compositor's X server before it starts the shell services,
  so Zoom, Nuvio, Java and other X11 clients open from the launcher without a
  second shell restart. Covered by `test_late_session_display_bind` in
  `tests/power-cutover.sh`.
- **`ryoku-wifi-backend` keeps iwd supervised on a runit host.** Switching the
  backend on Void wrote the drop-in and restarted NetworkManager, which cannot
  D-Bus-activate iwd there; the switch now maintains
  `/var/lib/ryoku/wifi-iwd.enabled`, reconciles the service manifest (its
  `wifi-iwd` row links or unlinks `/etc/sv/iwd`) and raises iwd when it is the
  backend. On systemd nothing changes: NetworkManager activates iwd itself
  (`system/hardware/network/ryoku-wifi-backend`, `tests/void-wifi-backend.sh`).
- `power/ryoku-clamshell`: **Wayfire lid close now locks, suspends, or enters
  docked clamshell mode instead of being swallowed by the lid inhibitor.**
  Wayfire 0.11 receives switch devices internally but exposes no switch binding
  or IPC event, so its provider declares a system lid-edge source. The neutral
  clamshell owner watches ACPI state, falls back to UPower, and routes each
  transition through the existing cancellable policy and panel handoff. Other
  providers keep their native switch callbacks and never start the watcher.
  Covered by `tests/clamshell-policy.sh`.
- **The lockscreen cutover waiter can no longer restart forever.** It ran the
  staged helper under /run, which the cutover retires once it finishes, so a
  waiter left behind failed every two seconds until the next reboot. It now
  runs the installed helper, a new waiter replaces an old one, and login
  clears any stale waiter (`power/ryoku-power-cutover`).
- `gpu/ryoku-gpu`: **display-only DRM cards are no longer treated as render
  GPUs.** Ranking now requires a `device/drm/renderD*` node, so KMS-only
  devices such as the Touch Bar's `appletbdrm` never enter `AQ_DRM_DEVICES`.
  Covered by `tests/gpu-pin-policy.sh`.
- `power/ryoku-power-cutover`: **the session bind no longer strips the live X
  display.** Xwayland starts lazily with the first X client, so the compositor
  child whose environment the bind snapshots often predates it: the file then
  carries WAYLAND_DISPLAY but no DISPLAY, and the manager bind, which clears
  the key before replaying the file, removed the DISPLAY the compositor
  bootstrap had already pushed. Every X11-only app the launcher spawned died
  at startup (Steam: "XOpenDisplay failed") until the next full relogin, and
  whether a boot was affected depended on which process won the snapshot
  race. The snapshot writer now borrows a missing DISPLAY from the session's
  own X server process (matched by scope cgroup, session id, and the X server
  binary itself, never a client, whose DISPLAY could name another machine);
  with no X server in the session the file is written exactly as before.
- `tpm/60-ryoku-tpm-nvpcr.rules`: **four TPM units no longer fail on every
  boot.** systemd 262 sets up NvPCRs only from a PCR-signed UKI's
  `tpm2-pcr-public-key.pem`, which Ryoku does not build, so
  `systemd-tpm2-setup-early`, `systemd-pcrproduct` and each
  `systemd-pcrlogin@` failed with "No such file or directory". The rule marks
  such a TPM `TPM2_BROKEN_NVPCR`, systemd's own switch, and they skip cleanly;
  a box that carries the key keeps its NvPCRs. Shipped in `ryoku-desktop` and
  laid by `deploy.sh`.
- `power/ryoku-clamshell`: **a refused lid suspend now says why in the
  journal.** The close path runs detached from the compositor, so the
  rejection reason `ryoku-shell` printed died with the process and a laptop
  that locked but never suspended gave support nothing to read. The reason is
  captured and journalled once per distinct message (`logger -t
  ryoku-clamshell`), so `journalctl -t ryoku-clamshell` names the suspect
  while a retry loop cannot flood the journal. Covered by
  `tests/clamshell-policy.sh`.
- `power/ryoku-power-cutover`: **a failed cutover never strands its sleep
  guard.** The session cutover and the login startup take a durable sleep
  inhibitor before they stop the lid and idle owners, and only the success
  paths released it. Any failure after that point (a wallpaper daemon in
  start-limit-hit, a session-bind that cannot resolve the compositor
  environment) exited with the block still live, and logind denied every
  later suspend, lid-close included, with "Operation denied due to active
  block inhibitor" until logout or a reboot (#282, #285). Both entry points
  now release the guard on any non-zero exit, and the wallpaper restart is
  demoted to a warning: it is cosmetic, and it used to abort a cutover that
  had already succeeded. A run whose session is closing keeps the guard,
  because that session's own user manager takes the inhibitor down with it,
  and releasing early would open the suspend window the guard exists to
  close (`tests/power-cutover.sh` covers the leak, the release, and the
  closing-session hold). Systemd liveness probes and shell-owner restart
  failures now propagate explicitly through Bash 5.2 exit handling.
- `power/ryoku-power-cutover`: **a uwsm-launched compositor is found.** uwsm
  deliberately keeps transient session variables out of the user manager, so
  its Hyprland runs as a session service carrying no `XDG_SESSION_ID` at all,
  and the login1 scope holds only sddm-helper and the launcher. Neither the
  scope scan nor the user scan could resolve the compositor environment, so
  every package cutover on such a box failed at session-bind and left the
  shell stopped (#282). The user scan now accepts a Wayland process with no
  session id when its desktop name identifies this compositor *and* this user
  holds exactly one open graphical Ryoku session, which makes the attribution
  unambiguous; with two sessions open it still refuses, and an exact match
  found later still outranks it.
- `power/ryoku-power-cutover`: **a killed generation guard releases its
  locks.** The hold keeps the launch and generation flocks exclusive while a
  cutover swaps lockscreen generations, and its keep-alive coprocess inherited
  both descriptors; a holder killed mid-swap left an orphaned sleep pinning
  the locks, and every later cutover waited on the guard forever. The
  keep-alive now starts without the lock fds, so the flocks belong to the
  holder alone and die with it (`tests/power-cutover.sh` covers the kill and
  the reacquire).
- `power/ryoku-clamshell`: **every lid close has one fail-closed owner.** The
  daemon holds `handle-lid-switch` only while its login1 session is active and
  reacquires it after activity changes or a login1 restart. Hyprland's close
  and open binds and niri's native `lid-close`/`lid-open` events run the same
  policy: verified live docked mode (AC plus an external display) remains
  awake; every other close calls `ryoku-shell suspend`, which cannot proceed
  without compositor-secure qylock. ACPI supplies physical state when present;
  UPower seeds an already-closed startup otherwise, but its asynchronous value
  cannot veto an ordered compositor close edge. Losing the dock while already
  closed uses the same transaction, and a close rejected by an update guard
  retries until the matching open edge. Hyprland serializes its panel handoff
  and restores only connectors this helper disabled; niri keeps native
  topology. Package hooks, login and checkout deploy share a guarded
  session-lifecycle handoff. It selects the confirmed foreground login1
  session, secures every other online same-user session with its own qylock and
  observer, then replaces shell, idle, lid and wallpaper owners. The watchers
  and rebind transients have no finite restart burst. Failed adoption stays
  blocked until retry or reboot.
- `power/logind-ryoku-lid.conf`: **login1 supplies the safe lid fallback and the
  final bounded lock handshake.** Undocked lid closes suspend when no active
  session inhibitor owns them, docked closes remain ignored, and
  `InhibitDelayMaxSec` gives the foreground shell time to finish its one delay
  handshake. Inactive sessions are secured before ownership moves rather than
  claiming duplicate per-user daemon delay FDs.
- `display/ryoku-monitor`: **an active monitor is no longer treated as disabled
  on Hyprland builds that mislabel it.** hyprland-git reports `"disabled": true`
  for a plainly active output (focused, DPMS on, a real mode, an active
  workspace); Ryoku trusted the flag, so every `select(.disabled | not)` dropped
  the live panel -- no scale, wrong `GDK_SCALE` -- and `write_monitors_conf`
  persisted `disabled = true` into `monitors.lua`, disabling it for real on the
  next login (the Hub also showed it disabled, and workspaces on it broke).
  `monitors_json` now derives disabled from the mode (a genuinely off output has
  no resolution, `0x0`), which is stable across Hyprland versions and keeps a
  DPMS-asleep panel enabled.
- `display/ryoku-monitor`: **display settings survive a reboot and a power-cycled
  TV; an HDMI output no longer reverts as if freshly connected.** A saved layout
  was recalled only when the connected identity set matched the saved one
  exactly, so an LG TV that reports a different (or empty) serial between boots,
  or is still asleep when `autoscale` runs at login, invalidated the whole layout
  and dropped it to DPI scaling; `monitors.lua` was then regenerated from the
  live outputs alone, dropping the missing display's stanza entirely. Matching is
  now per-display and identity-first: make/model/serial, then make/model when a
  serial drifts, with an EDID-less display keyed on its connector. A saved
  display absent at that instant keeps its stanza, and a connector rename remaps
  it; booting the same disk on another machine still falls back to DPI rather
  than draping one panel's settings over a different panel on the same port. The
  generated `monitors.lua` header now points hand edits at
  `~/.config/hypr/monitors_user.lua`, which is loaded after it and never
  rewritten. Covered by `tests/monitor-persist.sh` (#152).
- `bluetooth/ryoku-bluetooth-reset.service`: **a Bluetooth audio device that
  connected then dropped a second later now stays connected.** BlueZ 5.83+
  actively disconnects a device whose authentication is retried mid-stream (an
  upstream regression, bluez#1545); the reliable remedy is restarting the
  bluetooth service once the session audio stack (WirePlumber, which owns BlueZ's
  A2DP endpoints) is up. A new user-session unit does exactly that, gated on a
  Bluetooth radio being present and ordered after WirePlumber, with a scoped
  polkit rule (`54-ryoku-bluetooth-a2dp.rules`) so it needs no password.
  Restarting before anything is connected clears the race with no audible drop;
  if polkit ever denies it the fix simply no-ops, never a regression (#63).
- `display/ryoku-hw-backlight`: **brightness keys work on multi-backlight
  laptops instead of driving a dead device.** A laptop can register several
  `/sys/class/backlight` devices -- one per backlight-capable DRM connector, plus
  a phantom for the discrete GPU (e.g. `amdgpu_bl0` for a disconnected connector
  beside `amdgpu_bl2` for the real panel, or `nvidia_0` next to `amdgpu_bl*`). The
  old fixed name-priority list (which omarchy and end-4/brightnessctl also use)
  grabbed the first `amdgpu_bl*` or a device that controls nothing, so the keys
  went dead. It now selects by ground truth -- the backlight whose DRM connector
  is a CONNECTED internal panel (eDP/LVDS/DSI), resolving the discrete-GPU case
  through its PCI node -- and falls back to the name list only when no connector
  mapping exists. Covered by `tests/backlight-pick.sh`.
- `audio/99-ryoku-audio-powersave.conf`: **the headphone hiss/whine that only
  sounds while audio plays is gone.** The kernel default (`snd_hda_intel
  power_save=10`) powers the codec and its headphone amp down ~10s after a stream
  stops and back up on playback; on many codecs the amp's noise floor is a faint
  high-frequency whine audible only while it is energised -- the "mosquito" /
  tinnitus hiss on headphones, gone at idle. A new `/usr/lib/modprobe.d` drop-in
  sets `power_save=0 power_save_controller=N` so the codec stays steady (nothing
  re-writes it at runtime: power is power-profiles-daemon, not TLP). Shipped in
  `ryoku-desktop` so it reaches everyone on update; no reboot needed to test
  (`echo 0 | sudo tee /sys/module/snd_hda_intel/parameters/power_save`). Costs
  ~0.3-0.5 W idle on laptops; override in `/etc/modprobe.d` to keep the saving on
  hardware that does not hiss.
- `input/72-ryoku-keyboard-uaccess.rules`: **the recorder's "show keyboard"
  keycast works for every user, not just the install account.** The daemon reads
  keyboard evdev to draw the keypress overlay, but keyboards are `root:input` and
  the installer only puts freshly-created accounts in the `input` group -- so
  upgraders and pre-existing users hit "Cannot read keyboard input: permission
  denied." A new udev rule grants the active-seat user a `uaccess` ACL on
  keyboards (the approach the references recommend over the broad `input` group),
  shipped in `ryoku-desktop` so it reaches everyone on update, no reboot.
- `display/ryoku-hw-backlight-fix`: **stops breaking brightness on Intel+NVIDIA
  laptops (#54).** The AMD-only `acpi_backlight=native` quirk gated on
  `nvidia_wmi_ec_backlight` present and no `amdgpu_bl*` -- but that NVIDIA WMI EC
  backlight also registers on Intel+NVIDIA machines with no AMD GPU, so the quirk
  fired there and fought the correct `i915.enable_dpcd_backlight=1` fix. It now
  requires a real AMD GPU (PCI vendor `0x1002` on a DRM card) before anything
  else, so it only touches the ASUS AMD+NVIDIA panels it was meant for.
- `display/ryoku-monitor`: **GTK apps stay crisp on fractional monitors, and the
  scale stepper no longer offers sub-1.** `GDK_SCALE` now rounds to the nearest
  whole scale when the monitors agree (a 1.5x panel gets 2, so GTK renders at 2x
  and the compositor downscales, crisp) instead of falling to 1 and upscaling
  (blurry). The Hub's per-resolution scale ladder now stops at 1x: below 1,
  GTK/Qt/XWayland apps render in a sub-region with empty margin, so it was never
  a usable choice.
- `power/ryoku-power`: **the CPU frequency slider stops inventing a cap.**
  `capabilities` reported `maxFreqPct` as `scaling_max_freq` over the boost
  ceiling, and on `amd-pstate-epp` that is not a cap: `scaling_max_freq` rests at
  the nominal clock while boost is delivered through the CPPC perf request. So an
  entirely unconstrained machine reported **76%** and the Machine page drew the
  slider three quarters down, which is exactly the display that invites the one
  interaction that makes it true. Once a `maxFreqPct` is stored,
  `write_cpu_profile` pins `scaling_max_freq` on every core at every login and
  every profile switch, in a retry loop built to outlast ppd, and the slider floor
  is 20% (about 1.05 GHz here). An unset knob now reports 100, because uncapped is
  the truth on a machine nobody has capped; a cap set outside Ryoku is not guessed
  at, since there is no way to tell one from the driver idling at nominal.
- `power/ryoku-power`: **a defined knob can be undone.** `charge-limit` has always
  had a `clear`; profiles did not. `profile set <p> <key> ""` is refused by the
  validators and nothing else removed a key, so a definition could only be undone
  by editing `power.json` by hand, which is the thing shipped config is not
  supposed to need. `profile clear <p> [<key>]` un-defines one knob or the whole
  profile. `tests/power.sh` had been asserting the 76, so it was defending the
  bug; it now asserts an unconfigured machine reads 100.

### Added
- `bluetooth/99-ryoku-bt-autosuspend.conf`: **Bluetooth headphones stop dropping
  seconds after they connect.** `btusb` autosuspends the controller in an audio
  stream's idle gaps, and on combo Wi-Fi+BT chips (Intel AX2xx, Realtek RTL8761,
  MediaTek MT7921) the resume races the link. A `modprobe.d` drop-in sets
  `options btusb enable_autosuspend=0`, shipped by `ryoku-desktop`; reboot or
  `modprobe -r btusb && modprobe btusb` to apply. `tests/controllers.sh` pins it.
- `power/ryoku-game-tune` and `power/53-ryoku-game-tune.rules`: the system-level
  half of Game Mode. Deep CPU idle states off (C3 costs 350 us to leave on this
  hardware, C2 costs 18, so the choice is made by exit cost rather than by state
  name and the cheap ones keep working), the NMI watchdog off, split/bus-lock
  mitigation off, proactive compaction off, shorter page-lock waits, and
  swappiness down because swap here is a disk-backed file and eviction mid-frame
  costs a disk round trip. Every prior value is recorded before it is changed and
  replayed on restore, in `/run` so a reboot clears the record and the knobs
  together. A knob the running kernel does not expose is skipped, which is what
  lets one toggle serve both the Arch and CachyOS kernels.
  It deliberately does not touch CPU boost, `throttle_thermal_policy` or the
  PPT/TDP knobs: those were measured on this hardware and do nothing (writes are
  accepted, the package still pins the same wattage and the same 95 C), and a
  gaming toggle that flips placebos is worse than one that admits the ceiling.
  It also skips what a stock Arch install already gets right rather than
  rewriting it for show: the NVMe scheduler is already `none`, transparent huge
  pages already `always`, and `vm.max_map_count` already raised by `filesystem`.
- **A run with redirected paths refuses to escalate.** `pkexec` strips the
  environment, so escalating from a run whose paths were redirected would drop
  the redirection and apply to the real `/proc` and `/sys` instead. Found the
  hard way: an early version did exactly that during a test and tuned the live
  machine. The save/restore was exact so it came back clean, but the widened
  scope was the bug, and it is now a test.
- `tests/controllers.sh` and a `Controllers` workflow pin controller and
  Bluetooth-adapter support, which is almost entirely a delivery problem: every
  failure it guards is invisible on the build host and shows up only as "my
  controller does not work" on a real machine. It catches the ERTM option
  flipping back, a driver drifting into `aur.packages` where `ryoku update` can
  never reach it, a `base.packages` entry with no `[ryoku]` recipe for pacman to
  resolve, `meson` leaving the build toolchain, and `xone` arriving by default.
  Each of those five was introduced deliberately and confirmed to fail the test
  before the test was committed.
- `input/99-ryoku-controller.conf`: Xbox pads pair over Bluetooth instead of
  refusing to. Their L2CAP handshake does not survive the kernel's Enhanced
  Retransmission Mode, so with `disable_ertm` at its default `N` they either
  never finish pairing or connect and drop within seconds, which reads as a
  broken controller and is the most common "my Xbox pad will not connect on
  Linux" report. Shipped as a `modprobe.d` drop-in so it applies on first module
  load and survives a kernel change. Checked against xpadneo 0.10.4, which does
  not set this itself: its own `modprobe.d` file is only HID aliases binding
  Xbox VID/PIDs to `hid_xpadneo`, so the driver and this option are
  complementary rather than redundant.
- `audio/ryoku-bt-audio` remembers a Bluetooth device's A2DP codec and puts it
  back on every reconnect. WirePlumber persists a device's profile (headset vs
  A2DP) but not its codec, so a hand-picked codec was lost every single time the
  device came back, which is the part users otherwise redo forever. `set` refuses
  a codec the device never offered, because remembering one would mean retrying a
  doomed switch on each reconnect, and a device already on the wanted codec is
  left alone, because the switch renegotiates the A2DP link and audibly drops
  audio. No root: codec switching is a session operation through pipewire-pulse.
  Login autostart runs `watch`, which is inert for anyone who never picked one.

- `input/ryoku-hw-asus-aura` identifies laptops with a supported ASUS Aura
  keyboard from DMI product families or the `asus-nb-wmi` platform driver. The
  same quiet exit-status probe is used by both installers and `ryoku doctor`, so
  hardware selection has one definition.

- `power/ryoku-power`: the CPU side of the power profiles is now the user's to
  define. `capabilities --json` reports what the machine actually exposes
  (governor, EPP, a frequency ceiling as a percent, the ACPI platform profile),
  `profile get|set` stores a per-profile definition in `power.json`, and
  `apply-profile` writes it to sysfs. `apply` gained the CPU half so a stored
  definition also lands at login, not only on the next profile switch.
  Deliberately absent: CPU boost and the PPT/TDP limits, both measured as
  firmware placebos on this hardware.

  Three ordering and timing facts the implementation had to learn the hard way,
  each verified on real hardware. The platform profile is written first because
  `cpuinfo_max_freq` is dynamic on amd-pstate and a quiet profile clamps it, so a
  frequency written before the envelope widens is silently truncated. The governor
  pass then completes for every cpu before the EPP pass starts, because writing
  `scaling_governor` resets EPP to that governor's default. And the whole apply is
  a write-verify-retry loop under a lock, because ppd writes its own values
  asynchronously after the profile-changed signal and a single write loses that
  race. EPP options come from a governor-independent list: amd-pstate narrows
  `energy_performance_available_preferences` to just `performance` while the
  performance governor is in force, which would otherwise make a definition
  un-editable depending on the machine's current state.
- `power/ryoku-power`: the two laptop power levers that are global rather than
  per-profile -- battery charge limit and PCIe ASPM policy. Neither belongs to
  power-profiles-daemon, and on this hardware CPU boost and the PPT/TDP knobs are
  firmware-governed placebos (measured: writes accepted, but the package still
  pins the same wattage and 95 C), so they are not offered at all. The CPU knobs
  ppd does set are re-applied over it by the profile programmer above, not
  duplicated here. `charge-limit get|set <50-100>|clear` caps
  `power_supply/*/charge_control_end_threshold` so the pack is not held at 100%
  (the attribute reads ENODATA -- "No data available" -- until the first write,
  which `get` reports as `unset`); `aspm get|set <policy>` reads/writes
  `/sys/module/pcie_aspm/parameters/policy`, unwrapping the kernel's `[selected]`
  format and validating against the offered list. The desired state lives in
  `~/.config/ryoku/power.json` (`chargeLimit`, `aspm`) so a user edit survives
  updates; `apply` is the idempotent convergent entry point (laptop-only, like
  ryoku-idle; a desktop or knob-less box exits 0), and a missing file or key
  means "leave the hardware alone", never a forced default. A root-owned sysfs
  write it cannot do directly re-execs the whole command once under pkexec,
  authorized for the active wheel user by `47-ryoku-power.rules`; the
  `ryoku-desktop` PKGBUILD installs the helper via the hardware glob and the
  rule under `polkit-1/rules.d`.
- `power/47-ryoku-power.rules`: authorize `ryoku-power` for the active wheel
  user without a password, so the charge ceiling `apply` re-applies at login
  never blocks on a prompt. The threshold is a plain sysfs value that does not
  survive a reboot, so Hyprland autostart runs `ryoku-power apply` on every
  login; through an interactive `sudo` that would hang or fail with no terminal,
  and the stored `charge_control_end_threshold` would lapse silently. Unlike the
  WiFi power-save helper this one takes an argument, but the grant stays safe
  because it is a closed, validated set -- the charge limit is range-checked to
  50-100 and the ASPM policy must be one the kernel currently offers -- so
  nothing arbitrary reaches the privileged write. Installed to
  `/usr/share/polkit-1/rules.d` by `ryoku-desktop`, matching the network rules.
- `network/ryoku-wifi-regdom` + `network/48-ryoku-wifi-regdom.rules`: pin the
  Wi-Fi regulatory domain so 5 GHz works. A non-self-managed wiphy boots on world
  domain `00`, where most 5 GHz channels are disabled or no-IR, so a dual-band
  SSID is only ever seen on its 2.4 GHz BSS -- the "can only connect to 2.4 GHz"
  bug. Nothing set a country, so this helper does: `set <CC>` writes the single
  active `WIRELESS_REGDOM` line in the wireless-regdb backup file (re-applied at
  boot by its shipped udev rule), sets iwd's `[General] Country`, and runs `iw reg
  set` now; `apply` (idempotent, install/upgrade/boot) seeds iwd's `[Rank]
  BandModifier5GHz` when absent and re-asserts the country when the live domain
  drifted, never inventing one; `get`/`status` report for support. A polkit rule
  authorizes exactly this program for the active wheel user without a password (it
  takes only a validated two-letter code), matching the other network helpers. The
  `ryoku-desktop` PKGBUILD installs the helper via the hardware glob and the rule
  under `polkit-1/rules.d`; the `.install` runs `apply` on install + upgrade, and
  the installer seeds the country from geolocation or the locale.
- `audio/70-ryoku-maono.rules`: reach the control features on Maono USB mics.
  The PD400X and its siblings put gain, EQ, compressor, limiter and the monitor
  mix behind a vendor-defined HID page (usage page `0xFF01`) instead of the audio
  interface, and the kernel leaves both `/dev/hidraw*` and the raw USB node
  root-owned, so a control app running as the user cannot open either one. The
  rule grants the active-session user access (`uaccess`, no group setup), the
  same pattern as `60-ryoku-i2c.rules`. Shipped to `/usr/lib/udev` by
  `ryoku-desktop`. The four standard USB-audio controls (mic gain and mute,
  headphone level and mute) already worked without it.
- `leds/ryoku-leds`: `RYOKU_LEDS_DISABLE=1` turns the OpenRGB accent sync off.
  `ryoku-leds apply` runs from Hyprland autostart and again from the shell daemon
  on every wallpaper change, and there was no off switch short of forking the
  autostart module; the gate makes `apply` a no-op. Set `env = RYOKU_LEDS_DISABLE, 1`
  in Hyprland (Ryoku Settings > Environment, or `hypr/user.lua`) to keep LEDs dark
  across updates; `color`/`status` still report for debugging.
- `drivers/ryoku-nvidia-guard` + `drivers/nvidia.sh`: end the SDDM login loop on
  NVIDIA. nvidia.sh blacklists nouveau and forces DRM modeset while an nvidia
  module exists, but the `-dkms` branches (a custom kernel, or a pre-Turing/Kepler
  card on 580xx/470xx-dkms) rebuild per kernel; a failed rebuild left nouveau
  blacklisted with no nvidia module, so no driver bound the card -- the greeter
  drew on simpledrm but Hyprland could not, and SDDM looped the login. The new
  guard runs from nvidia.sh's pacman hook, which now also fires on kernel updates
  (a `usr/lib/modules/*/vmlinuz` trigger + `NeedsTargets`): when it finds that
  state it restores nouveau and rebuilds the initramfs, otherwise it just keeps
  the image in step with a driver update, and it no-ops on a non-NVIDIA box or
  mid-install. `ryoku doctor` writes the same hook onto boxes installed before it
  existed. Ships to `/usr/bin` via ryoku-desktop; covered by
  `tests/nvidia-guard.sh`.
- Battery-aware idle: `power/ryoku-idle` gains `on-battery`/`on-ac` (exit-status
  guards read the `/sys/class/power_supply` mains state), and the generated idle
  config pairs a battery-aggressive listener with an AC-relaxed one at each stage,
  gated by those guards. On battery the backlight dims at 2 min, the session
  locks at 5, the screen (DPMS) turns off at 5.5 and the machine suspends at 15;
  on AC the prior 5/10/11/30 hold. An unknown or absent mains reads as AC, so a
  desktop or an unreadable laptop keeps the relaxed policy.
- `audio/ryoku-restart-audio`: recover sound when it does not come back. Restarts
  the PipeWire stack (wireplumber, pipewire, pipewire-pulse) and resets a stuck
  USB audio device. Bound to Super+Shift+A. Ported from omarchy.
- `drivers/intel.sh` now installs `sof-firmware`: recent Intel laptops route audio
  through a DSP that stays silent without it.
- `bluetooth/ryoku-bluetooth-tune`: BlueZ pairing/reconnect tuning. bluez owns
  `/etc/bluetooth/main.conf` and has no drop-in dir, so this sets the keys in
  place: `Experimental` (device battery + newer profiles), `JustWorksRepairing`
  (re-pair after suspend), `FastConnectable`, `AutoEnable`. Run by the
  `ryoku-desktop` `.install` on install + upgrade.
- `display/ryoku-hw-backlight` + `ryoku-hw-backlight-fix`: brightness on ASUS
  AMD+NVIDIA laptops. The panel hangs off the AMD iGPU but the kernel registers
  only `nvidia_wmi_ec_backlight` and hides `amdgpu_bl0`, so brightness would not
  lower. The fix adds `acpi_backlight=native` (a hardware-gated limine drop-in) to
  reveal `amdgpu_bl0`, and `ryoku-cmd-brightness` now pins the real device with
  `brightnessctl -d`. `90-ryoku-backlight.rules` grants the `video` group write
  access. Ref: ArchWiki/Backlight, basecamp/omarchy#5067.
- `input/99-ryoku-uinput.conf`: load `uinput` at boot for Steam Input and the
  userspace game-controller drivers.
- `drivers/nvidia.sh`: detect NVIDIA by scanning `/sys/bus/pci` (vendor `0x10de`,
  display class) as well as `lspci`, so a card is found even when `pciutils` is
  absent in the install chroot (the reason nvidia drivers were silently skipped);
  also installs `lib32-nvidia-utils` when multilib is enabled.
- `network/50-ryoku-dns.rules`: the network panel's DNS switch applies without a
  password. `ryoku-dns` runs as root through pkexec but shipped no polkit grant,
  so the DNS buttons silently did nothing; a rule now authorizes any `ryoku-dns`
  helper (basename match, so a dev checkout's non-`/usr/bin` path also works) for
  the active wheel user, matching the WiFi power-save helper. Installed to
  `/usr/share/polkit-1/rules.d` by `ryoku-desktop`.
- `network/ryoku-dns`: persistent system-wide DNS provider switching for
  DHCP, Cloudflare, Google, and validated custom IPv4/IPv6 servers. The helper
  writes one NetworkManager global-DNS drop-in, reloads the active resolver
  state, and removes only its own drop-in when returning to DHCP; it is
  privilege-separated behind polkit and ships through `ryoku-desktop`.
- `ddc/`: external-monitor brightness over DDC/CI. `ryoku-i2c.conf` loads the
  `i2c-dev` module (`/etc/modules-load.d/`) so `ddcutil` can open `/dev/i2c-*`, and
  `60-ryoku-i2c.rules` grants the active-session user access (`uaccess`, no group
  setup). Drives the pill DISPLAY faders and the new `XF86MonBrightness` keys
  (`ryoku-cmd-brightness`). Shipped to `/etc` + `/usr/lib/udev` by `ryoku-desktop`.

### Removed
- `leds/ryoku-leds`: the old accent-to-all-devices helper is gone, along with
  the RYOKU_LEDS_* environment knobs (RYOKU_LEDS_DISABLE, RYOKU_LEDS_COLOR,
  RYOKU_LEDS_PALETTE, RYOKU_LEDS_FALLBACK, RYOKU_LEDS_MODE, RYOKU_LEDS_TIMEOUT).
  It applied the wallpaper palette accent to every OpenRGB device on every
  wallpaper change with no per-device opt-in, the behaviour users blame OpenRGB
  for. Use Settings > Appearance > Lighting and `ryoku-hub lighting` instead,
  which is opt-in per device and persists settings in `~/.config/ryoku/lighting.json`.

### Security
- `display/ryoku-monitor`: `apply_specs` now renders monitor string fields
  (`output`, `mode`, `position`, `mirror`) through jq's `@json`, which emits a
  properly escaped quoted literal, before interpolating them into the
  `hl.monitor({ ... })` Lua passed to `hyprctl eval`. The incoming layout JSON
  (from a saved profile or the Hub) could otherwise carry a value with an
  embedded `"` that broke out of the Lua string and injected code into the
  eval. Connector names from the kernel can't contain quotes, so the live path
  was not reachable, but user-supplied profile JSON is; the escape closes it
  with no behaviour change (empty/absent fields still render as `""`).

### Added
- `power/ryoku-clamshell`: macOS-style clamshell (closed-lid) mode for laptops.
  A laptop-only daemon (autostarted from Hyprland, like `ryoku-idle`) holds a
  systemd `handle-lid-switch` inhibitor while the machine is on AC power AND an
  external display is connected, so closing the lid keeps the session running on
  the external instead of suspending; it drops the inhibitor (and suspends if the
  lid is already shut) the moment either condition is lost. The `lid` subcommand,
  driven by the Hyprland lid-switch bind (`hypr/modules/lid.lua`), blanks the
  internal panel on close when an external is present and restores the layout on
  open. Event-driven via `udevadm monitor` (power_supply + drm), no polling.
- `power/logind-ryoku-lid.conf`: a logind drop-in (shipped by `ryoku-desktop` to
  `/etc/systemd/logind.conf.d/10-ryoku-lid.conf`) that sets `HandleLidSwitch`,
  `HandleLidSwitchExternalPower`, and `HandleLidSwitchDocked` all to `suspend`, so
  logind suspends on lid close in every case and `ryoku-clamshell` is the sole
  thing that keeps a closed lid awake -- power AND an external display, matching
  macOS (the default `docked=ignore` would keep it awake on battery too).
- `display/ryoku-monitor`: the Settings paths carry per-output colour management.
  `list` reports each monitor's `cm` (from Hyprland's `colorManagementPreset`,
  normalised to srgb/wide/hdr) and its SDR brightness; `apply`/`save`/`load` write
  `cm` with the bit depth it implies (sRGB -> 8-bit, Wide/HDR -> 10-bit) and, in
  HDR, `sdrbrightness`, into the `hl.monitor({ ... })` calls and the persisted
  layout. The colour spec is written on every enabled monitor rather than omitted
  at its default, so switching a display out of HDR live actually clears the
  10-bit / raised-brightness state instead of leaving it stuck. Covered by
  `tests/monitor-profiles.sh`.
- `gpu/ryoku-gpu-lib32`: installs the 32-bit (lib32) GPU userspace for the
  detected hardware, so 32-bit and Proton/DXVK games render on the real GPU
  instead of falling back to software. The base install and the 64-bit driver
  scripts are multilib-free; this runs after `[multilib]` is enabled (the Gaming
  bundle orders its `requires` as multilib, then gpu-lib32) and, reusing
  `ryoku-gpu-detect`, maps each GPU's loaded DRM driver to its Vulkan ICD
  (`amdgpu`/`radeon` -> `lib32-vulkan-radeon`, `i915`/`xe` ->
  `lib32-vulkan-intel`, `nvidia` -> `lib32-nvidia-utils`, `nouveau` ->
  `lib32-vulkan-nouveau`) on a `lib32-mesa` + `lib32-vulkan-icd-loader`
  baseline. A hybrid box gets both ICDs, Mesa once. Idempotent (pacman
  `--needed`), `RYOKU_DRYRUN=1` prints the plan. Shipped to `/usr/bin` by the
  `ryoku-desktop` hardware glob (and to `~/.local/bin` by the dev deploy);
  covered by `tests/gpu-lib32.sh`.
- `network/ryoku-wifi-powersave` + `network/49-ryoku-wifi-powersave.rules`: a
  privileged helper that disables, and later restores, 802.11 power-save on every
  WiFi device for Game Mode, via `iw` with no reconnect and no throughput cap,
  saving each device's prior state. A polkit rule authorizes exactly this program
  for the active wheel user without a password, so the deck toggle stays one click.
  The `ryoku-desktop` PKGBUILD installs the helper to `/usr/bin` and the rule under
  `/usr/share/polkit-1/rules.d`. Covered by `tests/wifi-powersave.sh`.
- `display/ryoku-monitor`: a `settle` subcommand re-asserts each output's intended
  mode so a display recovers in place when a cold-boot or post-upgrade link comes
  up advertising only a fallback resolution (e.g. 800x600) that Hyprland's
  `highrr`/`preferred` then pins. It generalises the old refresh-only settle to
  resolution too, reads intent from `monitors.lua` (so an explicit Ryoku Settings
  pick is restored, never overridden, and `monitors_user.lua` pins are skipped),
  and powers both `ryoku doctor` and the login/hotplug/Settings `autoscale` path.
  `settle --check` reports drift (exit 1) without changing anything.
- `gpu/ryoku-gpu`: a `detect --json` machine-readable GPU list and a `mode
  hybrid|performance|passthrough` switch (passthrough pins the iGPU alone, freeing
  the dGPU for a VM). Both feed the new Ryoku Settings -> GPU page and its
  Looking-Glass passthrough VM.
- `display/ryoku-monitor`: honours a hand-written `~/.config/hypr/monitors_user.lua`.
  Any output pinned there is left out of the generated `monitors.lua` and skipped
  by `autoscale` (scale and position), so a manually forced panel (a wrong/fake
  EDID that needs a custom mode or modeline) is never fought by auto-detection.
- `display/ryoku-monitor`: a GUI/profile surface for Ryoku Settings. `list` prints
  the connected monitors (identity, modes, layout) as JSON; `apply JSON` applies an
  explicit layout live and persists it with the chosen modes (not highrr); `save
  NAME JSON`/`load NAME`/`profiles`/`rm NAME` manage named layout profiles under
  `~/.config/ryoku/monitors/`. Profiles match on monitor hardware identity
  (make|model|serial), so they survive connector renames, and `autoscale` applies
  a matching profile at login/hotplug, falling back to DPI scaling when none fits
  (`--no-profile` forces DPI). Fixture mode (`RYOKU_MONITOR_JSON`) now skips the
  hyprctl requirement so the path is testable without a live compositor.
- `display/ryoku-monitor`: `mirror`, `extend`, and `toggle` subcommands to
  duplicate displays or lay them side by side (driven by `Super + P`). Live
  changes now go through `hyprctl eval` (the `hl.monitor` API), since the Lua
  config manager rejects `hyprctl keyword`; this also makes `autoscale` apply
  scaling live, including on hotplug, instead of only on the next login.
- `gpu/ryoku-gpu`: ranks every DRM GPU (eGPU over discrete over integrated, then
  by VRAM) and pins the strongest as Hyprland's primary renderer. Subcommands
  `detect`, `order`, `persist`, `disable`, `install-udev`, `status`. Pins the
  discrete GPU on desktops and external GPUs anywhere; keeps the iGPU primary on
  laptops for battery (override with `RYOKU_GPU_FORCE=1`). Writes a Lua drop-in
  (`~/.config/hypr/gpu.lua`) using the `hl` API.
- `gpu/ryoku-gpu-detect`: sourced detection helpers (GPU records, VRAM recovery,
  classification, laptop vs desktop). NVIDIA is always discrete; an AMD/Intel APU
  is integrated when its VRAM is a fully CPU-visible UMA carveout at or under
  8 GiB; a discrete card needs at least 2 GiB. Override seams make it testable
  against a synthesized `/sys` tree.
- `gpu/ryoku-gpu-mux`: report and switch the ASUS hardware GPU MUX -- which GPU
  the internal panel is physically wired to -- because that, not the
  `AQ_DRM_DEVICES` render pin, is what decides whether the discrete GPU can ever
  sleep. This class of ROG laptop ships the MUX in Discrete, so the only
  connected connector is on the dGPU and it can never runtime-suspend (measured
  ~10 W and 62 C sitting idle); Hybrid routes the panel to the iGPU so the dGPU
  can suspend. `status [--json]` reports capability, mode, interface, whether the
  panel is on the dGPU, the dGPU idle draw, and reboot-pending; `get`/`capable`
  are cheap silent predicates; `set <hybrid|discrete>` writes the firmware knob
  but a reboot is required (the firmware re-routes the panel at POST), so it is
  never done automatically and no reconciler ever flips it. Prefers the
  authoritative `firmware-attributes` (asus-armoury) knob over the deprecated
  asus-nb-wmi platform node, reuses `ryoku-gpu-detect` for GPU classification,
  and stays hermetic under the `RYOKU_MUX_ARMOURY_ROOT`/`RYOKU_MUX_LEGACY_ROOT`
  test seams. nvidia-smi is spawned only for `status` (measuring wakes the dGPU,
  the very cost this exposes). Shipped to `/usr/bin` by the `ryoku-desktop`
  hardware glob.
- `gpu/90-ryoku-gpu.rules`: udev rule creating boot-stable, colon-free
  `/dev/dri/ryoku-gpu-<pci-slot>` symlinks so `AQ_DRM_DEVICES` can reference GPUs
  by slot.
- `display/ryoku-monitor`: DPI-derived per-monitor scaling (buckets at 1x, 1.25,
  1.5, 1.75, 2x) with `GDK_SCALE` kept in step (integer only when every monitor
  agrees on a whole scale of 2 or more, else 1). `autoscale` applies live through
  `hyprctl` and writes `~/.config/hypr/monitors.lua`; `persist` saves the current
  layout. Catch-all monitor rule written last for hotplug.
- `power/ryoku-hw-laptop`: shared laptop/desktop detector using DMI chassis type,
  battery presence, and lid switches.
- `power/ryoku-idle`: laptop-only `hypridle` launcher for Ryoku's dim, lock,
  display-off, and suspend policy.
- `leds/ryoku-leds`: reads the current wallust Hyprland palette and applies the
  active accent to OpenRGB-compatible keyboards and attached lighting devices via
  generic OpenRGB mode/color controls. Missing or unsupported RGB hardware is
  non-fatal.
- `audio/ryoku-mic`: caps the default microphone at its Base Volume (0 dB
  hardware gain) so codecs that map a 100% source to maximum analog gain do not
  clip speech into distortion. Reads the level from the device and only lowers an
  over-amplified mic, never raising a quiet one. Launched from Hyprland autostart.
- `drivers/nvidia.sh`, `drivers/intel.sh`, `drivers/amd.sh`, `drivers/vulkan.sh`:
  per-vendor, hardware-gated, idempotent install scripts with a `RYOKU_DRYRUN=1`
  print mode. NVIDIA uses the open modules on Turing and newer and the
  proprietary modules otherwise.

### Fixed
- `display/ryoku-monitor`: connecting a second monitor no longer throws Hyprland
  errors or resets the display you already tuned. The hotplug catch-all brings an
  unknown display up at `preferred` (always valid on an untrained link) instead of
  `highrr` (which errored until the link resolved; autoscale + settle still raise
  it to highrr afterwards). And the autoscale DPI pass now skips displays already
  configured in Ryoku Settings (the applied layout), so plugging in a new screen
  DPI-scales only the new one and leaves the existing display's chosen scale
  alone (fixture-covered in `tests/monitor-profiles.sh`).
- `audio/ryoku-eq`: the equalizer no longer splits the volume, and toggling it
  never silences or jumps audio that was already playing. Node volumes multiply
  along `app -> ryoku.eq.sink -> ryoku.eq.out -> hardware`, so enabling the EQ
  (which makes `ryoku.eq.sink` the default) used to force that sink to 100% while
  the real level stayed on the hardware sink: a second, hidden volume the OSD,
  the mixer, and the volume keys could no longer reach. Enable now carries the
  current master level onto `ryoku.eq.sink` and pins the hardware leg at unmuted
  unity, so `@DEFAULT_AUDIO_SINK@` stays the one global volume every control
  reads and writes and the toggle never jumps the level; disable carries it back
  onto the hardware sink before repointing the default. Enable still pulls any
  stream on the old default across, and disable still moves every stream off
  `ryoku.eq.sink` before killing the filter chain (tearing the sink out from
  under a live stream made clients like mpv and browsers cork themselves, heard
  as audio that never came back). Full playing->enable->disable cycles stay
  audible under one continuous volume (verified live), and the crash-recovery
  self-heal is unchanged.
- `display/ryoku-monitor`: the Settings paths (`apply`, `save`, `load`) now
  snap every explicit scale to the nearest Hyprland-valid value for its mode (a
  1/120 multiple dividing width and height to whole logical pixels), the same
  rule `autoscale` already applied. A stale draft or an old profile carrying
  e.g. 1.5 for a 1280x720 mode was sent raw: Hyprland drew the "Invalid scale"
  overlay, picked its own value, and the invalid number was still written to
  monitors.lua and the applied layout, so the overlay came back at every login.
  `list` now also emits per-resolution `scaleLadders` (the valid scales between
  0.5x and 3x that keep at least a 640x360 logical desktop: a 720p panel tops
  out at 2x, and the odd 1366x768 offers exactly 0.5/0.67/1/2) for the Hub's
  scale stepper, and the shared snap searches 0.25x-6x so a deliberate sub-1x
  choice on a small panel survives instead of being forced up. Covered by
  `tests/monitor-profiles.sh` (snap on apply/save/load, ladder contents).
- `drivers/nvidia.sh`: on the stock `linux` kernel install the PREBUILT
  `nvidia-open` (matched to the kernel, so there is no DKMS build to fail on a
  fresh kernel) instead of `nvidia-open-dkms`; custom kernels still use `-dkms` +
  headers. The mkinitcpio `MODULES` drop-in is written only when `modinfo` finds
  the module for an installed kernel, so a missing or failed build can no longer
  force a broken initramfs (the machine boots on the integrated GPU). Pre-Turing
  cards -- which the open module cannot drive, and whose proprietary packages are
  gone from the repos -- are skipped with a pointer to the AUR legacy driver
  instead of pulling a package that no longer exists.
- `display/ryoku-monitor`: write each output's refresh as `highrr` instead of the
  live rate, and settle the refresh after applying scale. A panel whose
  DisplayPort link first comes up at a low refresh (common on a discrete GPU at
  cold boot) no longer has that low rate captured back into the drop-in and locked
  in; every monitor now holds its highest refresh across reboots.
- `display/ryoku-monitor`: `autoscale` now snaps each DPI-derived scale to the
  nearest Hyprland-valid value for the panel (a 1/120 multiple dividing both
  width and height to whole pixels) before applying it. Hyprland rejects any
  other scale outright with an "Invalid scale" error overlay (1.5 on a 2560 panel
  is 1706.67px), so the raw DPI bucket spammed the screen with errors on many
  panels; now a 2560x1600 laptop gets 1.6, a 4K panel keeps 1.5, a 1080p stays 1x.
- `display/ryoku-monitor`: `autoscale` lays the displays in one flush,
  non-overlapping row, positioning every output from its real (accepted) logical
  width rather than the live or "auto" x. A freshly plugged display lands exactly
  beside the laptop instead of overlapping it, which a stale position could do
  once the scales differed (the overlap also tripped Hyprland's "layout set up
  incorrectly" overlay).
- `drivers/nvidia.sh`: also write the early-KMS modprobe option
  (`nvidia_drm modeset=1`) and the initramfs `MODULES`, which are mandatory for a
  working NVIDIA Wayland session. Detection-gated, so they apply whenever an
  NVIDIA GPU is present, not only on the amd-nvidia profile.
- `gpu/ryoku-gpu`: let shellcheck follow the sourced detect helper from any cwd.
- `power/ryoku-idle`: ignore defunct `hypridle` zombies when deciding whether the
  idle daemon is already running, so a dead first start cannot block a restart.
