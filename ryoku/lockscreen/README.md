# lockscreen/

The login screen and the in-session lock. Both render the same qylock skin
(clockwork/orbital by default): a plain Qt6 QML greeter that needs no Ryoku
desktop shell, so it works on a clean session under either supported
compositor. The in-session lock is compositor-independent: it is a Quickshell
`WlSessionLock` surface, the Wayland session-lock protocol both Hyprland and
niri serve, so the same lock runs on both.

## What's here

- `qylock/` The vendored qylock bundle (clockwork theme + Quickshell
  lockscreen), trimmed to just what Ryoku ships. Copied verbatim from upstream;
  see `qylock/README.ryoku.md` for the source commit and license.
- `install-qylock` Installs the greeter and prepares the in-session lock on the
  target machine: the default skin goes to `/usr/share/sddm/themes/ryoku`, the
  SDDM selection to `/etc/sddm.conf.d/99-ryoku.conf`, and the Quickshell client
  to the user's home. An existing managed session stages the user generation;
  its service activates client and core theme together after the old daemon
  stops. A fresh offline install activates it directly.
- `ryoku-qylock-lock` is the stable launcher. It leases the selected generation
  before entering replaceable client code.
- `ryoku-qylock-unlock-prepare` restores the daemon's sleep block before
  unlock. If the daemon is between generations, it holds a transient login1
  block until the replacement daemon publishes equivalent protection.
- `sddm/setup` The install-time SDDM wiring: enable the service, default to the
  graphical target, wire `pam_gnome_keyring` once into the SDDM PAM stack (or
  strip it under autologin), and make sure a Hyprland wayland session exists.
- `sddm/ryoku-greeter` SDDM's `[Wayland] CompositorCommand`: weston in kiosk
  mode on the card that can show the login screen, at each output's top mode.
  weston runs supervised: SDDM 0.21 reads any death of the Wayland greeter as a
  finished login and starts nothing afterwards, so a weston that dies before
  the greeter connects is reported to the system log (`ryoku-greeter` tag) and
  started again with the card chosen afresh, while a stop request from SDDM
  ends it.
- `sddm/ryoku-wayland-session` SDDM's `[Wayland] SessionCommand`: prepares the
  GPU handoff and lays a missing Ryoku tree before the session compositor runs.
- `sddm/ryoku-vt-switch` shows a session's console before SDDM starts the
  session on it. SDDM 0.21 switches in the child it then turns into the session,
  and a display that is slow to switch signals the session instead, which kills
  it (`sddm-helper exited with 63`). `ryoku-host session ensure --system` adds
  it as the last session line of SDDM's PAM files on Void.
- `sddm/ryoku-greeter-guard` and its unit: the login screen guard, a root
  service on every edition (`greeter-guard` in `system/services/manifest.tsv`).
  When the sddm daemon runs with no helper at all, no greeter and no session,
  for 20s, it restarts the display manager, three times per boot at most, and
  says so in the system log (`ryoku-greeter-guard` tag). This is the recovery
  for a greeter client that dies after connecting, which nothing inside SDDM
  can recover from.
- `sddm/ryoku-fprintd-sleep.service`: stops fprintd before suspend on systemd
  editions (`fprintd-sleep` in `system/services/manifest.tsv`). The old daemon
  keeps a dead handle to a reader that reset during resume, so every scan after
  wake failed until it idle-exited; the next scan now starts a fresh fprintd.
- `sddm/maclock/`: lightweight pure-Qt6 SDDM theme porting the MacShell
  (`maclock`) visual lock screen (Liquid Glass clock, password pill, user
  avatar, and Restart/Shut Down buttons) without Quickshell dependencies.
- `sddm/maclock-wallpaper-sync` and `sddm/maclock-wallpaper-sync.{path,service}`:
  user-space systemd path watcher that syncs `~/.local/state/ryoku-wallpaper`
  into `/var/cache/maclock-wallpaper/current` (`0644`) whenever the wallpaper
  changes, so SDDM always renders the current or last-used wallpaper.
- `README.md`, `CHANGELOG.md` This file and the change log.

## Two pieces, one theme

The greeter you see at boot is SDDM rendering the selected skin (clockwork/orbital
by default). After you log in, locking the session -- the lock keybind, or an idle
timeout -- enters `ryoku-qylock-lock`, which selects and runs the active
Quickshell `WlSessionLock` generation with the same skin. The greeter reads
`/etc/sddm.conf.d/99-ryoku.conf`; the in-session lock reads
`~/.config/qylock/theme`.

The skin is chosen in Ryoku Settings (**Lockscreen**), which browses the full qylock
catalogue live from upstream with looping previews. Selecting a skin rewrites
`~/.config/qylock/theme` (the in-session lock) and reinstalls it as the SDDM greeter
under `/usr/share/sddm/themes/ryoku`. The greeter half lives on a system path, so the
Hub escalates it with pkexec (`ryoku-hub lock apply-greeter`) and records the global
12/24-hour preference in the installed theme config.

A security key can unlock the in-session lock too. `ryoku security-key set lock
on` (Ryoku Settings > Accounts > Sign-in & security > Where each is used >
Security key on the lock screen) writes `~/.config/qylock/pam/ryoku-lock-key`, and
the lock runs it beside the password and fingerprint conversations; nothing in
`/etc/pam.d` changes. A key that needs a PIN is offered only under a skin that
draws the key's state (Orbital does); see `qylock/README.ryoku.md`. The sign-in screen picks up a
new clock choice the next time its skin is applied or Ryoku updates. Skins not yet
present download into `~/.local/share/qylock/themes` first. The login/auth flow is
untouched.

## Store lock screens

A store item can offer a whole lock screen as a `lockscreen` contribution
(`[[provides.lockscreen]]` with an `entry`). Selecting one in Ryoku Settings
(**Lock screen**) writes its id to `designs.lockscreen` in
`~/.config/ryoku/shell.json`; empty means the skin above.

At each lock, `lock.sh` looks the id up in
`$XDG_STATE_HOME/ryoku/store/shells.json`: the item's `provides.lockscreen`
row gives the entry file inside its prepared folder, and an item that declares
`[shell] modules` gets the store's module folder (`moduleRoot`) on the QML
import path. While a contribution is selected, `lock.sh` also puts the shell's
config root on the import path (`$RYOKU_SHELL_DIR/quickshell` for a checkout
run, else `~/.config/quickshell`, which deploy.sh and the packaged update both
lay), so the entry can `import shell.services`; the skin gets neither folder.
`lock_shell.qml` then loads the entry inside every lock surface, where the
skin would be. It hands the entry two properties:

| Property | What it is |
|---|---|
| `screen` | The output this surface covers. |
| `lock` | `authenticate(password)`, `state` (`idle`, `busy`, `failed` or `ok`), `message`, `user`, `fingerprintAvailable`, `cancelFingerprint()`. |

From `shell.services` a lock entry may read data services only: `Media`
(MPRIS players and the current track), `AudioBars` (the cava levels),
`Session` (`wallpaper`, the active wallpaper path), `Theme`, `Battery` and
`Weather`. It must not call session actions (`SessionActions`), change the
wallpaper (`WallpaperApply`), set volume or anything else, and it never
touches PAM; unlocking goes through `lock` alone. Each singleton is created
only when the entry first refers to it, so an entry pays only for the
services it reads, and the built-in lock loads none of them.

Qt modules resolve to Qt's own: `import QtMultimedia` gives the full Qt 6
module (`AudioOutput`, `SoundEffect` and the rest). qylock's Qt 5 media
stand-in answers only `import QtMultimedia 5.x`.

`lock.authenticate()` answers the same password conversation the skins use,
and the fingerprint and security-key (touch) conversations keep running beside
it, with the fingerprint overlay and layout badge drawn above the entry as
they are above any skin. A security key that asks for a PIN is not offered:
only a skin draws the key's state. The session lock, the secure proof, unlock
and the sleep block stay with `lock_shell.qml` and the daemon.

The entry tells the host it can take a password in one of two ways. An entry
that reads keys itself (a key buffer, a PIN pad, a custom field) declares
`readonly property bool lockReady`, bound so it is true once its key handler
is in place. The Loader holding the entry takes keyboard focus when it loads,
so the item that reads keys sets `focus: true`, and `lockReady` can follow that
item's `focus`. Do not bind it to `activeFocus`: with several outputs only the
surface holding the keyboard has active focus, so the others would read false
and every surface would drop to the skin. An entry without `lockReady` must
hold a password field instead: a `TextInput` with a password echo mode,
anywhere in its item tree.

The lock never stays up without a working prompt. The skin comes back on
every surface at once when the selection is not installed and prepared, the
entry fails to load, or 1.5s after it loads the entry neither has `lockReady`
true nor holds a password field. A lock client that fails while an entry is
loaded runs the skin for the rest of that lock.

The entry runs inside the lock process, so it is trusted code, not a
sandbox: it could reach anything the lock process can. Store review is the
gate, and an entry only ever runs because the user selected it. The
contract keeps it away from PAM: it gets `lock`, not the conversations, and
the password it passes to `authenticate()` goes straight to the password
conversation.

## Keyboard layout

Both screens can be reached with a layout other than the one a password was set
on, so neither may depend on a desktop keybind. The in-session lock draws a
control above any skin (`LayoutBadge.qml`) with the active layout; a click or
Ctrl+Alt+Space cycles it through `ryoku wm act keyboard.cycleLayout`, and the
name follows the shell daemon's window-manager topic, so it works the same on
every compositor. The sign-in screen cannot read or set the layout from QML
under SDDM's Wayland greeter, so `ryoku-greeter` hands weston every layout in
`/etc/X11/xorg.conf.d/00-keyboard.conf`, adds `grp:alt_shift_toggle` when more
than one is set and no `grp:` option is, and `sddm-host/Main.qml` names the
layouts and the key.

## What owns the lock, the lid and sleep

qylock draws the lock surface and nothing more: `lock_shell.qml` uses
`WlSessionLock` and publishes a token to `qylock.<session>.locked` only once the
compositor confirms every output is covered. The shell accepts it only when the
expected generation matches a live qylock client from that login1 session.
Everything around the lock belongs to the shell daemon:

- the daemon bound to the foreground session owns login1's delay inhibitor and
  hard sleep block. Before a same-user session handoff, it locks and confirms
  the outgoing session first;
- every other online session gets its own qylock client and login1 observer, so
  it is already secure without pretending that a second user daemon owns
  another delay FD;
- `ryoku-shell suspend` releases the active block only after compositor-secure
  qylock, then completes the bounded delay handshake;
- unlock names the qylock session explicitly to both the daemon and login1.
  The daemon restores the block and confirms that exact session is active. If
  the daemon generation is restarting, the stable unlock helper substitutes a
  durable transient login1 block until the replacement is ready;
- `PrepareForSleep` starts output recovery immediately on resume, bounds every
  provider attempt, and reasserts power across the panel retrain window while
  lighting is restored;
- ordinary hypridle screen wake uses the same bounded provider calls and retries
  until outputs return; a newer idle-off generation cancels stale wake retries.

hypridle owns the idle timers only -- dim, lock, screen-off, suspend -- and sends
the suspend timer to `ryoku-shell suspend`. `ryoku-clamshell` owns lid events
only while its login1 session is active. Live docked mode stays awake and every
other close uses the same secure transaction. Hyprland handles the panel
handoff; niri sends both native close and open switch events and keeps its
topology. See `system/hardware/README.md` and `docs/compositors.md`.

## Installing by hand

```
sudo ryoku/lockscreen/sddm/setup        # service + session wiring
ryoku/lockscreen/install-qylock         # greeter theme + in-session lock
```

Both take `--dry-run` (or `RYOKU_DRYRUN=1`) to print the plan without changing
anything. `install-qylock` chooses staged activation when the managed activation
unit is present and direct activation on a fresh offline home. Internal package
and deployment callers set `RYOKU_QYLOCK_MODE=stage|live` explicitly. The
install backend runs both scripts for you on a normal install.

## Packages it needs

The greeter and lock are Qt6 QML and depend on these (install them from the
package set, not from these scripts):

```
qt6-declarative qt6-5compat qt6-svg qt6-multimedia qt6-multimedia-ffmpeg quickshell
```
