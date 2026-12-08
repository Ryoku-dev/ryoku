# The `ryoku` command

The user-facing control CLI (`ryoku/cli/`, one Go program). It is the front door
to updates, rollback, status, and the shell; it orchestrates the host's package,
service, and snapshot tools rather than reimplementing them. This reference
explains what each command does, where it is meant to run, and who runs it.

## Two worlds

Every command behaves with respect to one of two ways Ryoku can exist on a
machine. Most confusion about the CLI comes from mixing them up.

- **A packaged install** the normal case. The desktop is installed from Ryoku's
  signed repository with pacman, XBPS, or DNF; `ryoku-desktop` ships the base
  config under `/usr/share/ryoku/config`, and there is no git checkout or build
  toolchain.
- **A dev checkout** a clone of this repo on a maintainer's machine. There is no
  `/usr/share/ryoku/config`; the desktop is laid down from the checkout by
  `ryoku/shell/deploy.sh` (via `ryoku deploy`). The deploy records the checkout
  root and the commit it laid down under `~/.local/state/ryoku/`, which is how
  the deployed `ryoku` binary later finds the repo again.

`ryoku update` auto-detects which world it is in (a recorded checkout means the
git path, otherwise the host package-manager path), so the same command is
correct on both. A few commands belong to only one world; that is called out per
command below.

## At a glance

|Command|What it does|Where|Who|
|---|---|---|---|
|`update [--wait] [--force]`|Snapshot when supported, then bring the system current and redeploy; held while the channel is still building|both|you|
|`status [--json]`|Version, how far behind, the channel's build or check state, snapshot count when supported|both|you, Ryoku Settings|
|`channel [--json]`|Print the effective update channel without using the network|both|you, Ryostore|
|`rollback [id]`|List releases; on snapshot-capable hosts, guide a boot-menu restore|both|you|
|`snapshots`|List snapshots when the host provides them|both|you|
|`reload`|Restart the shell and reload Hyprland|both|you|
|`materialize`|Lay the base configs into `~/.config`|packaged install|the updater/installer|
|`reset [path]`|Drop a `user_edits` override, back to the Ryoku default|both|you|
|`deploy`|Build and lay the desktop from a checkout|dev checkout|a maintainer|
|`recovery`|Last resort: reset to main and redeploy|both|you, when broken|
|`doctor`|Run idempotent reconcilers for stateful drift|both|you, the updater|
|`plugin <cmd>`|Install, remove, list, or validate a shell plugin from git|both|you, an agent|
|`profile <verb>`|Inspect, repair or scope the profile attached to this account|profile account|you, session hooks|
|`apps list [--json]`|Ryoku's own apps: installed and latest version, size, lane and channel|both|you, Ryoku Settings, Ryostore|

## Everyday commands

These are user-facing and work on any install.

### `ryoku update`

On snapshot-capable Ryoku hosts, including Arch/CachyOS, Void and Fedora, the
full safe update is wrapped in a best-effort snapper pre/post pair: an
unconfigured snapper never blocks the update, but a failed step aborts before
anything else changes. On Fedora the update writes its pid and start time to
`/run/ryoku/update-snapshot`, so the dnf snapshot hook does not nest a second
pair inside it. What the update runs next depends on the world:

- **Dev checkout:** updates through the git channel. It fetches the channel
  branch (`main` for everyone), fast-forwards the checkout when it is sitting
  cleanly on that branch, and redeploys with `deploy.sh`. A feature branch or a
  dirty tree is left to git; only the redeploy runs.
- **Packaged install:** moves the packages the signed Ryoku repository serves,
  by name. Pacman hosts leave Arch or CachyOS system updates to `sudo pacman
  -Syu`. Void uses `xbps-install -Sfy`; `sudo xbps-install -Syu` remains the
  separate system lane. Because XBPS has no snapshot hooks, use `ryoku update
  --system` when that lane should be included in Ryoku's snapshot pair. Fedora
  gives DNF the exact RPM versions in the selected repository, so the same
  transaction handles upgrades and downgrades; `sudo dnf5 upgrade --refresh`
  remains the separate Fedora lane. The run reports how many packages the
  system lane is holding.

Fedora packages are published per release. If the running release has no Ryoku
repository, `ryoku update` leaves the installed Ryoku RPMs in place and says
that packages stay at their current versions. `ryoku doctor` reports the same
condition as a `Fedora release` warning instead of treating an unavailable
repository as an empty install.

On a terminal the run is a curated console: a header, one line per step with
its time and anything it found, a live line for the step in flight, a progress
bar, and a closing card. Everything the steps and their tools print (the native
package manager, git, the builds, the doctor) goes to
`~/.local/state/ryoku/update-log.txt` instead; the console surfaces only
`error:`, `warning:` and `note:` lines, pending package config, and the doctor's
findings. On failure the card shows the error and the last lines the work
printed. When a pre-update snapshot exists, it also offers that snapshot for
rollback. On a source box the **Deploying the desktop** step opens into its
pieces: one line per compilation with its own bar, how long it usually takes on
this box (`~/.local/state/ryoku/deploy-pieces.json`), and the compiler's current
line; the first build on a box says why it is slow.

Before a packaged run snapshots or touches packages it reads the channel's
`status.json`. A build still in progress refuses the run and names the Actions
run; `--wait` polls until it finishes, `--force` proceeds anyway. A failed last
build warns and takes the previous good build. On a source box the same flags
apply to the Testing gate: the checkout fast-forwards only to the last commit
that passed every required check, `--wait` polls a gate still running, and
`--force` deploys the tip unchecked.

- `ryoku update -h` (`--help`) prints the options; an unknown option is refused
  before the run starts.

- `ryoku update -v` (`--verbose`) streams the raw output instead, including the
  native package manager's own progress.
- `ryoku update --gui` is Ryoku Settings' path: it starts the run in the background
  under a pseudo terminal and returns. The password sudo needs and any question
  come back through Ryoku Settings > Updates (`--auth` hands it the password on
  stdin), and `--cancel` stops a run: what it quiesced is given back, and a
  package transaction already committing finishes on its own. Ctrl-C on a
  terminal run stops it the same way.

Throughout, it publishes progress to `$XDG_RUNTIME_DIR/ryoku-update.json`:
the steps with their timings, the line the running work last printed, and a
watchdog read of its own process tree every two seconds (output or CPU time
is progress; three minutes of neither is a stall). Only a run that has begun
writes the file, and it names its pid, so Ryoku Settings never sits on a run that is
gone.

### `ryoku status [--json]`

A read-only report. It always prints the active config base. On a checkout it
shows the channel, the deployed commit (`installed`), and how many commits behind
the channel you are; on a packaged install it shows the installed
`ryoku-desktop` version, what the signed repository offers, and the count of
pending distribution packages. Those are listed as `system:` because plain
`ryoku update` does not take them. It ends with the snapshot count. When the
channel's publisher is building or its last build failed, a `build:` line says
so with the Actions run; on a source box a `checked:` line says when the tip is
still being checked, failed its checks, or is newer than the last checked commit.

On Fedora, status uses the same publication check as update. An unpublished
running release is named directly, rather than being reported as having no
Ryoku packages installed.

`--json` is the data seam Ryoku Settings and the update island read; it is not meant for
humans.

### `ryoku track <channel-or-version>`

`stable` follows named releases as signed packages. `unstable` builds the box
from the `unstable-dev` checkout under `~/ryoku-arch`: `bin/ryoku-track`
installs the host toolchain, clones or updates the checkout, and runs
`ryoku/shell/deploy.sh`; from then on `ryoku update` fast-forwards to the last
commit the Testing gate passed and redeploys. A stable release tag pins its
frozen release directory; an unstable build name such as
`v1.0.0.dev.12+g1234567` pins the matching frozen testing build as packages.
`ryoku track stable` returns a box to packages; `ryoku track unstable`
returns a pinned box to the source lane. Pacman, XBPS, and DNF perform a package
channel move as one transaction and restore the previous repository if the
package move fails.

`--source` with `stable` builds from the `main` branch instead of selecting the
stable package repository; with `unstable` it changes nothing, since unstable
is the source lane already.


### `ryoku channel [--json]`

Prints the effective source or package channel without contacting the network.
Plain output is the display name. `--json` returns `channel`, `display` and
`stable`; Ryostore uses `stable` to decide whether its experimental Profiles
category exists. `main`, `stable` and version pins beginning with `v` are
stable. The `unstable-dev` source branch displays as `unstable`.

The packaged repository setting wins over a stale source environment. On a
source install the tracked channel wins over `RYOKU_CHANNEL`, then the
environment value is used, with `main` as the fallback.

### `ryoku profile <verb>`

These commands run as the current profile account:

- `status [--json]` reports whether this account has an active profile and, in
  JSON mode, includes its account receipt.
- `scope [--dry-run] [--json]` refreshes per-user desktop-entry overrides so
  the launcher shows Ryoku essentials and this profile's selected apps. The
  path unit runs it again when system application entries change.
- `reset [--dry-run] [--json]` restores the files managed by the profile from
  its staged payload. It never touches user-data folders or anything the
  profile did not lay.
- `check [--session] [--json]` checks selected tools, managed files,
  environment, rice, wordlists and capability copies, then writes
  `~/.local/state/ryoku/profile/check.json`. `--session` skips package queries,
  logs failures with tag `ryoku-profile` and does not fail login.
- `first-run` starts the profile's one-time welcome command and notification.
- `session-stop` disconnects NetworkManager VPNs owned by this account. The
  profile session unit runs it on logout.
- `lay --payload <dir> --system-receipt <path> [--json]` is the internal
  account-side apply step used by `ryoku-host`; users do not run it directly. It
  also installs the profile's `storeItems` with `ryostore install` as the
  account.

`status`, `scope`, `reset` and `check` are safe troubleshooting surfaces.
Profile creation, tool changes, checkpoints and removal go through the reviewed
Hub flow because they change the machine.

### `ryoku apps list [--json]`

Reports Ryoku's own apps: Ryotunes, Ryoport, Ryomanager and Ryostore. Each row
carries the installed version, the newest one this box can take, whether that
is an update, the installed size, whether the app may be removed on its own,
its lane and its channel. It never changes the system. `--json` prints
`{"schema":1,"apps":[...]}` with the keys `id`, `name`, `summary`, `package`,
`homepage`, `installed`, `version`, `latest`, `update`, `size_bytes`,
`removable`, `builtin`, `desktop_id`, `lane` and `channel`; empty values are
left out.

`lane` is `apprelease` for Ryotunes and Ryoport on Arch and CachyOS, which
install the verified package from the app's GitHub release, and `repo` for
everything Ryoku's own repository serves (every app on Fedora and Void).
`channel` is `prerelease` only for Ryotunes on a box that tracks the
`hyperion` branch, where the newest Ryotunes 2 release counts even when it is a
prerelease; it is `stable` everywhere else. Ryostore is part of
`ryoku-desktop`: always installed, updated with Ryoku, never removed alone.
Release lookups use the same one-hour cache as `ryoku update`.

### `ryoku rollback [id]`

With no arguments, this lists published tagged releases and local snapshots
where the host supports them. A box following unstable, or pinned to one of its
builds, also lists the ten frozen builds from
`channels/testing/index.json`. Void reads its ledgers below
`https://repo.ryoku.dev/stable/void/`; Fedora release `N` reads them below
`https://repo.ryoku.dev/stable/fedora/N/`.

`ryoku rollback --to <version>` moves the Ryoku package set to a frozen signed
release or unstable build without a reboot; `ryoku track <version>` is the
equivalent pin. XBPS uses one forced transaction for the move. DNF installs the
exact versions from the selected frozen RPM repository, including downgrades.
The distribution base and kernel do not move. Use `ryoku track stable` after a
release pin or `ryoku track unstable` after an unstable-build pin to follow new
versions again.

After a frozen package-version change, the boot guard watches the next boots on
every packaged edition. Two boots without a healthy desktop move the Ryoku set
back to the previous frozen version. Snapshot-capable Arch and Void installs
can escalate a third failure to the complete
`Ryoku Linux/Snapshots/<snapshot>/<kernel>` Limine path. Void runs the guard
through the `ryoku-boot-guard` runit service. Fedora uses the systemd service
and escalates a third failure to the pre-update snapshot's entry under **Ryoku
snapshots**, for the next boot only; it never restores unattended.

`ryoku rollback <id>` explains the whole-system restore path on a
snapshot-capable host. Ryoku boots the `@` subvolume directly
(`rootflags=subvol=@`), a layout `snapper rollback` cannot restore because it
flips the btrfs default subvolume, which a pinned `subvol=` ignores. Reboot,
choose **Ryoku Linux -> Snapshots -> <id>** in Limine, run `sudo
limine-snapper-restore`, then reboot into the restored system. The restore hook
resets Limine to the first kernel under **Ryoku Linux** and clears the remembered
snapshot entry.

On Fedora the snapshots are under **Ryoku snapshots** in GRUB. Hold Shift or
press Esc while booting to show the menu, or send only the next boot to a
snapshot with `sudo grub2-reboot 'ryoku-snapshots>ryoku-snapshot-<id>'`. A
snapshot boots read-only and keeps its writes in RAM, including writes to
`/home`. To keep it, run `sudo ryoku boot-menu restore` in that boot. The
restore keeps the current root subvolume as `<root>.broken-<time>` for two
weeks, and the next boot starts the restored root and brings Fedora's kernel
entries in line with it. In a snapshot boot, `ryoku rollback` and `ryoku
status` name that restore step. When the menu lists no snapshots, `ryoku
rollback <id>` falls back to `snapper -c root undochange <id>..0` on the
running system.

On a host without Ryoku's snapshot stack, bare `rollback` still lists releases
and explains that snapshots are unavailable. Supplying a snapshot id returns
that explanation as an error without invoking snapper.

### `ryoku boot-menu`

Fedora only, as root. `sync` rewrites the **Ryoku snapshots** GRUB submenu and
keeps one kernel and initramfs copy on `/boot` for each kernel version the
snapshots need. `ryoku-snapshot-menu.path` runs it after every snapshot.
`restore`, run in a snapshot boot, makes that snapshot the root again.
`restored` runs once, on the first boot of the restored root
(`ryoku-snapshot-restored.service`).

### `ryoku snapshots`

List the root snapper snapshots on supported pacman, XBPS and DNF hosts. On
any other host it prints that snapshots are unavailable and exits with an
error without invoking snapper.

### `ryoku reload`

Restart the shell and reload Hyprland, by handing off to `ryoku-shell reload`.
Use it after changing config that is already in place.

### `ryoku reset [path]`

Drop a user override and go back to the Ryoku default. With a path (relative to
`~/.config`, e.g. `hypr/modules/binds.lua`) it resets that file; with none, and
after a confirm (`-y` skips it), the whole `user_edits` overlay. It removes only
overlay files, not Ryoku Settings' stores. On a packaged box it re-lays the base
at once; on a dev checkout it drops the override and leaves the re-lay to
`ryoku deploy`.

## Production internals

### `ryoku-host`

`ryoku-host` is the internal operating-system seam used by scripts, Ryoku Settings,
and the CLI. Package names passed to it use the Arch/Ryoku catalogue; the host
backend translates them for XBPS or DNF when needed. A Fedora translation may
name a capability rather than a concrete RPM. For example,
`power-profiles-daemon` maps to `ppd-service`, so installed, version,
availability, and install checks accept either tuned-ppd or
power-profiles-daemon without replacing the active provider. The host-facing
verbs include:

- `capabilities` prints the detected package manager and init system plus
  snapshot, AUR, and local-user-management support as one JSON object.
- `pkg why <name>` explains a catalogue package deliberately unavailable on
  Void or Fedora. A package that can be installed or an unknown name produces
  no output and returns the false-condition exit code.
- `pkg advice <name>...` prints the pacman, XBPS, or DNF install command for
  those catalogue names.
- `pkg available [--aur] <name>...` checks the native repositories. On pacman
  hosts, `--aur` marks catalogue names as available through Ryoku's AUR tooling;
  on XBPS and DNF it uses the translated repository check.
- `pkg install [--upgrade] [--aur] [--overwrite GLOB]... <name>...` installs
  packages. `--overwrite` is repeatable and passes through to pacman and AUR
  helpers; XBPS and DNF accept and ignore it because neither has an equivalent.
- `power <poweroff|reboot|suspend|hibernate>` runs the action through systemd
  or elogind.
- `time zones` prints the sorted IANA zone list. It uses `timedatectl` under
  systemd and the installed zoneinfo database on other init systems.
- `users list` and `users caps` return the local human accounts and the
  permissions/storage facilities this host can manage. Mutating verbs are
  `users add`, `delete`, `set-role`, `set-perms`, `set-password`, and
  `set-limit`; call those through `pkexec`. Passwords are one line on standard
  input, never a command argument. The helper rejects deleting the caller, a
  signed-in user, or the last Administrator, and refuses to demote the last
  Administrator. Btrfs homes are individual subvolumes with optional qgroup
  limits; other filesystems report storage limits as unsupported.
- `users provision <name> [--rice <slug>] [--hide-app <id>]...
  [--skip-welcome]` is the root-side account provisioner. It validates the
  managed account, then uses `runuser` to enter that account.
- `users seed-self [--rice <slug>] [--hide-app <id>]...
  [--skip-welcome]` is the account-side half. It copies the shipped desktop,
  application and session config with the account's ownership; root does not
  write those files into an existing home. `users add` calls `provision` after
  creating the home.

Profile host verbs return JSON lines:

- `profile api` reports the supported profile API.
- `profile status [--account <name>]` lists applied accounts, profile versions,
  selected packages, repositories, desktop-app bleed, checkpoints and whether
  each account is logged in.
- `profile plan --source <dir> --account <name> [--component <name>]...
  [--no-component <name>]... [--extra <package>]...` resolves the complete
  change without applying it. Core components are selected by default.
- `profile apply` takes the same source, account and selection plus
  `--digest <hex>`. Run it through `pkexec`; a new account password is one line
  on standard input. It refuses blockers or any plan that changed after review.
- `profile plan-remove --account <name> [--keep-account] [--erase-files]`
  previews account, package, repository, system-file, user-data and checkpoint
  changes. `profile remove` takes the same options and reviewed `--digest`;
  run it through `pkexec`.
- `profile reset --account <name> [--dry-run]` runs the account-side reset as
  that user. Run the host verb through `pkexec`.
- `profile checkpoint save|list|revert|delete` manages btrfs home checkpoints.
  Every action takes `--account`; save accepts `--label`, and revert/delete
  require `--id`. Only list is unprivileged. Revert refuses a logged-in
  account.
- `profile refresh` is the root-only pacman-hook target that refreshes
  capability copies and extracted wordlists after their packages change.

App installs and removals run through `pkexec` under the
`dev.ryoku.apps.manage` action, which keeps one administrator authentication
for the session. Ryoku Settings and Ryostore start `pkexec ryoku-host apps ...`
themselves so the kept authentication belongs to their process:

- `apps install --manager <pacman|dnf|xbps> <name>...` and
  `apps remove --manager <pacman|dnf|xbps> [--with-deps] <name>...` run gpk as
  root (`--yes --events --privilege none`) with a gpk home of its own in
  `/var/cache/ryoku-host/gpk`. The manager must be this system's; Flatpak apps
  install for the account with gpk itself, not here. AUR is refused with exit 3
  and "needs a terminal". A removal of `ryoku-desktop`, anything it depends
  on, its compositor variants, gpk, polkit or the package manager is refused
  with exit 3.
- `apps ryoku <install|update|remove> <app-id>` does the same for one app of
  the catalogue `ryoku apps list` reports. Ryotunes and Ryoport install and
  update through the verified GitHub release lane on Arch and CachyOS; every
  other case is a gpk install, upgrade or remove. Ryostore is refused (exit 3).
  The release line is read from the calling account (`PKEXEC_UID`).
- Stdout is gpk's progress stream, one JSON object per line: `plan`, `step`
  start, `log`, `progress`, `step` done and a final `done` with `ok`, `exit`
  and `error`. Every call that names a verb ends with exactly one `done`, also
  for refusals (whose reason is on stderr as well). `--stdin-cancel` right
  after `apps` stops the run when stdin ends or reads a line `cancel`; SIGINT,
  SIGTERM and SIGHUP do the same. A stopped run ends with exit 130.

The lab hosts seam is separate from general host-file editing:

- `hosts list` reports the managed entries and suffixes declared by applied
  profiles.
- `hosts add <ip> <name>...`, `remove <name>...` and `clear` run through
  `pkexec`. They rewrite only the marked Ryoku block in `/etc/hosts`. Addresses
  must be private, CGNAT or ULA, and names must be lowercase DNS names ending
  in an applied profile's allowed suffix.

### `ryoku-pkg-blackarch`

`ryoku-pkg-blackarch enable|disable|sync|status [--json]` owns Ryoku's marked
BlackArch repository block on pacman systems. `enable`, `disable` and `sync`
require root. Enable verifies the keyring package against pinned BlackArch
fingerprints, installs the signed mirror-list package and keeps BlackArch last
in `pacman.conf`. Sync uses a temporary config containing only BlackArch, so it
never performs a partial whole-system refresh. Disable removes only the block
with Ryoku's marker and keeps support packages when another installed package
still requires them. Status reports `enabled`, `ours` and `keyring`.

### `ryoku materialize`

Lays Ryoku's base configs into `~/.config`, declaratively and override-safe. It
copies every file the package ships under the base config dir (clobbering the
previous Ryoku copy), prunes files a past release shipped but this one dropped
(tracked by a manifest at `~/.local/state/ryoku/materialized`), and never touches
files the package never shipped your own overrides like `hypr/user.lua`,
`hypr/monitors_user.lua`, `kitty/user.conf`, `fish/user.fish` are left alone.

After the base is laid, materialize overlays your edits: every file under
`~/.config/ryoku/user_edits` (mirroring `~/.config`) is copied on top, so a file
there wins at its mirrored path. The overlay is sparse, so a new base file still
lands; a whole-file fork shadows its base copy (visible in the overlay, `ryoku
reset` hands it back). See `docs/updates.md`.

Per-machine generated drop-ins (`hypr/monitors.lua` written by `ryoku-monitor`,
`hypr/gpu.lua` by `ryoku-gpu`) are seeded only when absent and never clobbered or
pruned, so an update refreshes the shipped config without ever resetting your
display layout, GPU pin, or any setting.

The base dir is `/usr/share/ryoku/config`, shipped by the `ryoku-desktop`
package. This command is the packaged-install replacement for `deploy.sh`'s
config copy: it is run for you by `ryoku update` and by the installer's deploy
step, not usually by hand. **On a dev checkout it fails** (`base config dir not
found: /usr/share/ryoku/config`) because that path only exists once the package
is installed; use `ryoku deploy` there instead. To point it at a base tree
yourself, set `RYOKU_CONFIG_BASE`.

### `ryoku owner <path>...`

Answers the question a coding agent (or you) has before touching a config file:
who writes this, and where does my change belong so an update does not overwrite
it. It classifies each path against the same materialize contract an update
follows, so the verdict always matches what actually happens on the next update.
A path can be absolute, `~/...`, or relative to `~/.config`.

Each path prints its class (`overlay`, `forked`, `generated`, `store`, `seed`,
`user-override`, `ryoku`, `user`, `package`, `unmanaged`), who writes it, and the
file to edit instead, if any. `--json` prints the same as an array for a tool to
read; `--map` prints the whole-machine ownership summary carried by the
Ryoku vault so every agent knows the rules.

```
$ ryoku owner ~/.config/kitty/kitty.conf
/home/you/.config/kitty/kitty.conf
  class:   ryoku
  writer:  the ryoku-desktop package, through materialize
  advice:  Ryoku ships this and overwrites it on every update. Put your change in ~/.config/kitty/user.conf instead.
  edit:    /home/you/.config/kitty/user.conf
```

## Keyring

### `ryoku keyring`

Chooses how the GNOME keyring unlocks your saved passwords and secrets at
sign-in, so browsers and apps stop prompting. **The default is `never-ask`: out
of the box no app ever prompts.** First login runs `ryoku keyring init`, which
records the mode and seeds a blank, passwordless default keyring; from then on
every libsecret app (browsers, editors, the SSH agent) uses it silently, and it
persists across reboots. Three modes:

- `never-ask` (default) the default keyring is blank (stored in plaintext), so it
  is already unlocked and nothing ever prompts. Works the same under SDDM
  autologin or a password login, and is seeded automatically at first login.
- `unlock-on-login` PAM unlocks (or creates) the login keyring with your login
  password at sign-in; the store stays encrypted at rest and the desktop never
  prompts. Opt in for an encrypted store. The default keyring points at `login`.
- `ask` the store stays locked until an app asks, and gnome-keyring prompts then.

`ryoku keyring init` is the first-login default, run from each compositor's
autostart. It is idempotent: it records the inferred mode and seeds the
never-ask keyring, is a no-op once you have chosen a mode, and never destroys a
pre-existing encrypted keyring (it records the policy and points you at
`set --reset` instead).

`ryoku keyring status [--json]` reports the configured (or, when unset, inferred)
mode, whether `/etc/pam.d/sddm` carries `pam_gnome_keyring`, whether autologin is
configured, whether the keyring daemon is running, and each keyring file's format
(encrypted, plaintext, or absent). `ryoku keyring set <mode>` records the choice
in `~/.config/ryoku/keyring.json`, converges the keyring files over D-Bus, and
escalates the root PAM edit through `pkexec` (`--convert` rekeys an encrypted
keyring, reading passwords on stdin; `--reset` backs the files up and starts
fresh). Ryoku Settings > Accounts > Sign-in & security drives all of this; `ryoku doctor` watches for
drift and drops the duplicate keyring lines older installs added beside SDDM's
stock ones. `$RYOKU_PAM_FILE` overrides the PAM path for tests.

## Developer-only commands

### `ryoku deploy`

The dev loop, never used on production installs. It builds the Go binaries and
the QML plugin and lays the repo into `~/.config` from a checkout, by running
`ryoku/shell/deploy.sh`. It requires `RYOKU_REPO` to point at the checkout and
errors otherwise. The deploy also records the checkout root and the commit it
laid down under `~/.local/state/ryoku/`, which is what lets `status` and `update`
track the git channel afterwards.

## Emergency command

### `ryoku recovery`

The last resort when the desktop is too broken to update normally: it resets the
checkout to `main` and redeploys, **overwriting configs**. It hands off to
`bin/ryoku-recovery`, preferring the copy in a local checkout and otherwise
fetching the canonical script from the repo over the network, so it still works
when the local build is broken.

## Self-healing

### `ryoku doctor`

Runs the convergent reconcilers: idempotent checks (and, where it is safe, fixes)
for stateful drift the package and config layers cannot express. Each reconciler
reports `ok` when the machine matches the desired state, otherwise it converges,
proposes the exact fix, or flags it for a human. A healthy machine is quiet;
`--check` (or `-n`) shows the full list without changing anything, and `--json`
emits the findings as a machine-readable array (name, status, detail, remedy)
for a GUI. `ryoku update` runs `ryoku doctor` itself, so healing is seamless and
a finding never aborts the update.

Current reconcilers live in `ryoku/cli/internal/doctor/`. Common checks cover
desktop sessions, channel health, the keyring unlock policy, compositor config,
backlights, pending package config, orphaned packages, and whether the selected
subshell or bar style and its parts are installed (see `docs/subshells.md`).
Host-specific checks
stay on their host: pacman lock and progress settings on Arch/CachyOS, Turnstile
and runit state on Void, and RPM repository metadata plus `.rpmnew` and
`.rpmsave` files on Fedora. Fedora omits the snapper and Limine checks because
that edition does not provide them.

Reconcilers retire once every supported install has run them, so the set stays
small rather than growing like an ordered migration list.

**When doctor cannot fix something** (or finds an unknown problem), it writes a
single shareable text report and points you to it. Generate one any time with
`ryoku doctor --report [file]`: it bundles the findings with system state (btrfs
usage and device errors, `/proc/swaps`, failed units, recent journal errors,
native package and Ryoku channel state, session env, and hardware: backlight
devices, GPU drivers, kernel cmdline, recent display-driver log) into one `.txt`
the maintainers can read. It contains no passwords or keys.

**When you want it to reason, not just match rules**, `ryoku doctor --explain`
sends that same report to a cloud model and prints its root-cause analysis and fix
steps. This is the long tail the reconcilers cannot pre-encode: it reasons over
the evidence the way a human would, then tells you what to change (including
hardware/BIOS causes it cannot touch). It is strictly **advisory and read-only**,
it never runs anything, so a wrong answer can only mislead. It is opt-in and uses
**your own key**: nothing is sent unless you set one. Defaults target Groq (free,
fast); OpenRouter's free models work by overriding the URL and model. See the
environment variables below.

## Plugins

### `ryoku plugin`

Install, remove, list, and validate shell plugins: small widgets a user drops
into the desktop (see `docs/plugins.md`). Ryostore stays the curated front;
`ryoku plugin add` is the open door for any git repo.

- `ryoku plugin add <git-url> [--bar] [--yes]` clones the repo to a staging dir,
  validates its `manifest.json`, and, only if it holds together, installs it with
  `ryostore install plugins <id> --from <dir>`. Going through the store's install
  transaction (rather than a plain copy) is what lets the shell load it: the
  transaction writes the receipt, the content-hashed view, and the journal that
  `discover.sh` requires, into `~/.local/share/ryoku/plugins/<id>` and
  `~/.local/state/ryoku/store`. Validation refuses a manifest whose id is
  malformed, is a built-in widget id of an unpacked bar item (QS Bar's
  `qml/core/widgets.json`), or is already installed, whose
  entry points are absolute, escape the tree with `..`, or do not exist, whose
  hosts are not a subset of `framePopout`, `desktopWidget`, `topbarGlyph`, or
  whose tree contains a symlink. A plugin runs unsandboxed inside your shell, so
  the command prints a warning and asks for confirmation (`--yes` skips the
  prompt; a non-interactive run without it declines). `--bar` enables it on the
  bar (host `topbarGlyph`, drawn by QS Bar while it is active). It never
  executes anything from the plugin.
  `ryoku plugin add https://github.com/you/weather-card --bar`
- `ryoku plugin remove <id>` uninstalls through `ryostore remove plugins <id>`
  (dropping the receipt, view, and files together) and clears the plugin's
  placement so the shell stops loading it. `ryoku plugin remove weather-card`
- `ryoku plugin list [--json]` lists installed plugins merged with their
  placement; each row carries a `source` of `store` (a receipt-owned install) or
  `dev` (a `RYOSTORE_PLUGINS_DIR` override, which shadows the store). `--json`
  is the data seam for agents. `ryoku plugin list --json`
- `ryoku plugin validate <dir>` checks a local plugin tree without installing
  it, for plugin authors. `ryoku plugin validate .`

## Subshells, bar styles and the dock

The daemon owns `shell.json`, so these verbs live on `ryoku-shell`, not `ryoku`.
See `docs/subshells.md` for the model.

- `ryoku-shell barstyle <id>` sets `barStyle` and commits the switch.
  `ryoku-shell barstyle kairos`
- `ryoku-shell shells sync` asks the daemon to run `ryostore internal
  shells-sync`, which unpacks the items now in use and rewrites `shells.json`.
- `ryoku-shell shells commit` restarts the shell under the reload cover when the
  active item or the set of items in use changed, then prunes what is no longer
  in use.
- `ryostore internal shells-require [--install] [--fallback] [--json]` lists
  selections that name an item that is not shipped or installed, installs the
  ones the catalogue offers, and falls the rest back to safe defaults. Doctor
  runs it.

`ryoku-shell bar ...` is gone. A bar layout belongs to the item that draws it:
QS Bar answers on its own IPC target `qsbar` while it is active, for example
`ryoku-shell ipc call qsbar move clock right after:media`. The calls are listed
in the QS Bar item's README in the catalogue repo.

### `ryoku-shell ipc`

Calls into the running shell's IPC handlers, the same ones `qs ipc` reaches,
through the daemon: over the shell's bus connection when the shell serves that
target there, otherwise through `qs ipc`. Either way it also finds a subshell
that replaced the resident shell.

- `ipc call <target> <function> [args...]` runs one function and prints what it
  returns. Every argument is passed as is, empty ones included.
  `ryoku-shell ipc call desktop editSection widgets ""`
- `ipc get <target> <property>` prints one property.
  `ryoku-shell ipc get camera active`

It exits 1 with an `err ...` line when the target, function or property does
not exist, no shell is running, a call takes longer than 3 seconds, or `qs`
fails. A shell that is still starting or reloading gets 1.5 seconds to answer.

### `ryoku-shell dock`

The dock is a first-class shell surface on the edge opposite the bar; its state
is the top-level `dock` object in `shell.json`.

- `dock show` / `dock hide` turn the dock on or off. `ryoku-shell dock show`
- `dock edge auto|top|bottom|left|right` anchor the dock (`auto` tracks the edge
  opposite the bar). `ryoku-shell dock edge bottom`
- `dock autohide on|off` keep the dock as a peek strip until hovered.
  `ryoku-shell dock autohide on`
- `dock pin <app-id>` / `dock unpin <app-id>` add or remove a pinned app.
  `ryoku-shell dock pin org.kitty`
- `dock list [--json]` report the dock's enabled, edge, autohide, and pinned
  state. `ryoku-shell dock list --json`

The ii design also offers **Dock design & settings > Behaviour > Stay above
windows** (`dock.ii.onTop`, default `false`). It keeps a pinned dock above normal
app windows, including during workspace transitions, without changing auto-hide,
reserved space, or **Not over fullscreen**. Turn it off to restore the pinned
dock's desktop layer.

## Screen recording

### `ryoku-shell record`

Drives the screen recorder, `ryoku-cmd-record` on GPU Screen Recorder.

- `record start [--fullscreen | --monitor NAME | --region [--geometry WxH+X+Y]]
  [--with-desktop-audio] [--with-microphone-audio] [--discord]` starts a
  capture in the background. `ryoku-shell record start --monitor eDP-1`
- `record stop` saves it and prints the file. A second stop while it saves does
  nothing.
- `record pause` / `record resume` hold and continue it. A repeat changes
  nothing, and neither does anything while it saves.
- `record status` prints `recording` or `idle`, `record info` the backend as JSON.
- `record settings [KEY VALUE]` prints or writes `~/.config/ryoku/recording.json`.
- A bare `record` stops a live capture, else starts a fullscreen one.

Two files under `~/.local/state/ryoku` hold the state every recording surface
reads, each renamed into place whole:

- `recorder-status.json` exists exactly while a capture is live: `recorderPid`,
  `startedAt` (fractional epoch seconds), `requestedAudioMode`,
  `activeAudioMode`, `audioFallback`, `target` (the monitor, `screen`, or the
  `WxH+X+Y` box), `paused`, `pausedAt`, `pausedTotal` (seconds spent paused) and
  `stopping` (saving).
- `recorder-result.json` is rewritten when every start ends, saved, failed or
  refused before it launched, and before the status file goes: `endedAt`, `ok`,
  `path`, `reason` (what the notification said) and `cancelled` (a region
  selection that was dismissed).

The shell's `Recorder` service turns them into one phase: `arming` for the
countdown, `starting`, `recording`, `paused`, `stopping`, then `saved` or
`failed` for a moment, and `idle`. Its clock leaves paused time out.

## Oni

Oni has its own two programs, both shipped in `ryoku-shell`. The full list of
verbs, what each does and where Oni keeps its files is in `docs/oni.md`.

### `ryoni`

The Oni command line, a thin client of `onid`. A harness uses its agent verbs
(`context`, `ask`, `tool`, `http`, `run`, `fill`, `kura`, `saved`, and `bot`
from a bot's own run), which also work inside the Shield; you use the rest to
check and switch Oni.

- `ryoni status` shows Oni, its harness, the Shield, the Gate and Kura.
- `ryoni on` / `ryoni off` flip the master switch in `shell.json`.
- `ryoni app [page]` opens the Oni app. `ryoni app kura`
- `ryoni harness connect <id>` installs Oni's skill and hook into a harness.
  `ryoni harness connect claude`
- `ryoni gate on` / `ryoni gate off` switch the Gate.
  `ryoni gate provider put` saves a provider you add (one JSON object on
  stdin; its `key` names a Kura item) and `ryoni gate provider remove <id>`
  removes it. `ryoni gate login add|remove codex|claude` adds or removes
  Codex's or Claude Code's own sign-in as a provider, and `ryoni gate logins`
  lists both. `ryoni gate model set|test-tools|favourite` saves a model's
  class, tool support and vision (`vision=yes|no`), tests it, or marks it for
  automatic routing,
  `ryoni gate decider [set|test]` shows, saves (JSON on stdin) or tries the
  optional decision model, and `ryoni gate local add|move|remove|
  start|stop|download` lists llama.cpp servers and runs the local decider.
- `ryoni chat new|send|log|list|fork|stop|cancel|delete|mode|model` drives the
  harness chats `onid` hosts. `ryoni chat send <id> <message>` prints the turn
  as JSON lines and exits 0, 3 if cancelled or 1 if it failed; each
  `--link=<chat>` (at most three) sends a short summary of that chat with the
  message and lets this chat's harness read it.
- `ryoni chat fork <id> [--seq=N] [--mode=auto|exact|recap] [--title=T]
  [--cwd=DIR]` copies a chat up
  to a finished turn into a new chat, in another checkout with `--cwd`. Its
  `forkMode` says what the harness got:
  `exact` when it copied its own session (at the last finished turn, while the
  chat is not working, for a
  harness that offers session forks, such as omp), `recap` when the new
  session starts with a summary of the conversation. A fork keeps `parent`,
  `forkTurn` and `forkSeq`, and `chat list` shows each chat's `children`.
- `ryoni tool chat new [--title T] [--harness H] [--mode M] -- <task>` lets a
  harness running in an Oni chat start a child chat once you allow it (tool
  class `chat`; `-` after `--` reads the task from standard input). The child
  gets only the task, works in the same folder, runs in a mode no wider than
  its parent's, and its questions come to you; a chat has at most 8 children
  running and children go two levels deep. `ryoni tool chat list|read|send|
  wait|stop` follows it; `read` reaches only the chat itself, its parent, its
  children and the chats you linked into it.
- `ryoni work projects|add|forget` lists, adds or forgets your Git projects
  (`ryoni work add` adds the repository holding the current folder; forgetting
  touches no file). `ryoni work checkouts <project>` lists the main checkout
  and every worktree with its branch, ahead/behind its upstream, changed files
  and the chats working there.
  `ryoni work new <project> <name> [--mode=M] [--branch=B] [--base=REF]
  [--copy-env]` adds a worktree under
  `~/.local/share/ryoku/oni/worktrees/<project>/<name>`: on a new branch
  (`--mode=new-branch`, the default; `ryoni/<name>` unless `--branch` names
  one), on an existing branch as it is (`--mode=existing-branch`, refused when
  another checkout has it, naming that folder; `origin/x` makes a local branch
  tracking it), or with no branch at `--base` (`--mode=detached`).
  `--copy-env` also copies untracked `.env`, `.env.*` and `.envrc` files.
  `ryoni work remove
  <folder> [--force]` removes a worktree and keeps its branch; changes, a lock
  or a chat in it need `--force`, a chat working right now always refuses, and
  the main checkout is never removed.
  `ryoni work branches [--remote]` and `ryoni work switch <branch> [--create]`
  list and switch branches; a switch that would overwrite changed files, or a
  checkout a chat is working in, is refused with a sentence naming them.
  `ryoni work status [--base=REF]`, `ryoni work diff <file>` and
  `ryoni work log [--limit=N]` read changes, one file's hunks and recent
  commits. Folders default to the current one, and only checkouts of projects
  you added are read. `onid` runs your `git` with hooks off.
  `ryoni work new 3f2a9c1d0b4e fix-footer --copy-env`
- `ryoni bot list|show|new|set|pause|resume|copy|delete|restore` keeps your
  bots: persistent agents, each a folder under
  `~/.local/share/ryoku/oni/bots/<id>/` with `bot.json`, `SOUL.md` (who it is),
  `MEMORY.md` and `memory/` (plain Markdown), `skills/`, `tasks.json`,
  `schedules.json`, `runs/` and `work/`, its home inside the Shield. Nothing
  exists until `ryoni bot new <name>`; `ryoni bot set <id>` takes the changes as
  JSON on stdin (folders it may read or change, at most 16 writable and never
  `/`, your home or another bot's; hidden paths; tool classes `ask`, `allow` or
  `off`; the Kura items it may use; limits; helpers). A deleted bot can be
  restored for ten minutes. `ryoni bot export <id> <folder>` and `ryoni bot
  import <folder>` move one between computers without runs, tasks or secrets;
  it arrives paused with its schedules off.
- `ryoni bot schedule add|set <id> < schedule.json`, `schedule remove` and
  `ryoni bot schedules` keep schedules: cron (every 15 minutes at most), once
  or manual; a missed fire is skipped or run once within its grace, an overlap
  skipped or queued, at most 20 on at once, and five failures in a row switch
  one off. `ryoni bot schedule preview <cron>` says it in words with its next
  five fires. Nothing polls: `onid` tells the shell daemon the next fire, the
  shell holds one timer, re-armed when the clock jumps, and starts `onid` for
  it; there is no systemd or runit unit. `ryoni bot start <id> [--schedule=S]
  [-- text]` runs one now, skipping the precheck.
  `ryoni bot schedule preview 0 9 * * 1-5`
- A run is an ordinary chat in the bot's work folder with its soul and memory
  as instructions. When it needs you (a question, or a permission its mode would
  ask about) it parks: its harness stops, its task shows `needs-you` and the
  question waits in the Inbox (approvals of kind `bot`) for the bot's approval
  hours, 24 by default; your answer resumes the same chat, and no answer counts
  as no. `ryoni bot runs [id]` lists runs with status, duration, tokens, report
  and chat, `ryoni bot run <id> <run>` shows one, and `ryoni bot inbox`,
  `accept` and `dismiss` handle reports, proposals and blocked lines. From
  inside its run a bot uses `ryoni bot report|ask|task|remember|forget|propose|
  handoff`; it can propose a schedule or a bot but never make one. Each of
  those runs as one plain command with its text quoted, which every mode lets
  through; anything more in the command waits for you. `ryoni bot stop <id>
  <run>` stops a running or parked run and puts its task back as it was.
  A bot works one task at a time unless its `running` says up to four; a run
  over that waits as `queued`, kept across restarts, and starts, first queued
  first, when one ends. `ryoni bot give <id> --title=T [--done-means=D] [--
  brief]` gives a bot a task and `ryoni bot tasks <id>` lists its tasks.
  `ryoni bot clear <id>` removes its finished tasks (done
  or stopped) and keeps their runs. `ryoni bot show <id>` gives this month's
  tokens by schedule and by task against its `monthTokens`, and up to four next
  steps, the thing it lacks most first (a harness that cannot run it, a locked
  Kura it needs, a missing folder, a pause, its month near the limit, never
  having run, a schedule that is off). When its month crosses `warnPercent`
  of `monthTokens` (80 unless set), and again when it reaches the limit, the
  Inbox gets one limit card; a dream's manager holds the limit for its hires.
- `ryoni bot settings` shows what every bot shares and `ryoni bot settings set
  < changes.json` changes it, leaving what the JSON does not name as it was:
  `paused` holds every bot (no run starts, no schedule fires, no event is
  watched, and setting it stops what runs or waits; `ryoni bot pause --all`
  and `resume --all` say the same); `maxRunning`, 2 unless set and at most
  16, is how many runs work at once across all bots, the rest waiting as
  queued; `keepDays`, 30 unless set, is how long an ended run is kept beside
  the 500 newest of each bot (0 keeps those 500), though runs of the current
  month always stay since its tokens count them; `wake` off keeps the shell
  from starting `onid` for a bot, its timer and event watches disarmed, so
  bots run only while `onid` runs for something else; `hidden` are paths
  every bot's Shield shows as empty, beside each bot's own; and `defaults`
  (`mode`, `notify`, `monthTokens`, `warnPercent`, `approvalHours`) are what
  a new bot starts with when it names nothing else.
- `ryoni bot templates` lists the bots to start from (System caretaker, Morning
  brief, Repo caretaker, Research desk, Look around, Memory upkeep, Page
  watcher, Release notes) and `ryoni bot new --template=<id>` makes one; its
  schedules arrive switched off. A bot's quiet hours (`"quiet":{"from":"22:00",
  "to":"07:00"}` in `bot set`) hold its desktop notices, never its runs, until
  they end. A schedule on the hour starts up to a minute late, by a spread
  fixed for that schedule. Editing a schedule never drops a fire that was due:
  one that keeps its timing still runs, under the edit, and one that changes
  its timing first runs or skips what was due by its missed and overlap rules.
- Event schedules (`"when":{"kind":"event","event":{...}}`) run when something
  happens: `webhook` (a POST to `http://127.0.0.1:47615/hook/<hook>` with the
  schedule's secret in the `X-Oni-Secret` header, never in the address, at
  most 200 KiB of text, refused from browser pages, and only when it matches
  the optional `match` pattern), `battery` (`plugged`, `unplugged`, or `low`
  below `below` percent), `network` (`online`, `offline`), `usb` (`added`,
  `removed`) or `session` (`locked`, `unlocked`, `login`). The secret is shown
  once, when the schedule is made or by `ryoni bot schedule secret <id> <s>`,
  and Oni keeps only its hash. The shell watches for them: it listens on the
  port only while a webhook schedule is on and reads USB events only while a
  USB schedule is on. What came with the event goes into the run as untrusted
  data between `<fire-payload>` marks, and one schedule starts an event run at
  most every 15 minutes.
- `ryoni bot memory add|forget <id> -- <fact>` changes memory a fact at a time
  and `ryoni bot memory undo <id> <change>` undoes one listed change, the
  bot's own included. A bot changes `MEMORY.md` only through `bot remember`
  and `bot forget`: when a run writes the file itself, a line it took out is
  put back, a line it added is listed as its change, and a line that looks
  like a secret is taken out. `ryoni bot skills <id>` and `ryoni bot skill
  add <id> <folder> | on | off | remove` keep its skills, copied from a folder
  with `SKILL.md` and without links or secret-looking files. `ryoni bot grants
  <id>` lists the Kura grants a bot holds and `ryoni bot grant revoke <id>
  <grant>` takes one back; you give a bot the use of an item ahead in Kura
  (`kura.grant.add`, which needs the passphrase), for its `http` or `run`
  bindings. Each bot's browser keeps a profile of its own, removed with it.
- `ryoni bot dreams new [--bot=ID] [--folder=F] [--month-tokens=N] --
  <statement>` starts a dream: a manager bot works through interviewing,
  designing, planning, building and testing in the dream's folder (a new one
  under `~/Dreams` by default). It hires the helpers it needs without asking,
  a bot listed as its helper or a new one that can change files only in the
  dream's folder, inside the dream's month of tokens, and releases them; it
  asks you only about the design and the task. It presents what it built and
  waits: `ryoni bot dreams accept <id> <task>` ends the dream and removes its
  new hires, `ryoni bot dreams notes <id> <task> -- <notes>` sends it back to
  work, and `ryoni bot dreams resume <id> <task>` starts its manager again. In
  its run the manager uses `ryoni bot dream|hire|release|present`.
- `ryoni tool desktop <verb>` reads and drives other apps (`list`, `windows`,
  `state`, `wait`, `click`, `move`, `action`, `set-value`, `type`, `paste`,
  `scroll`, `key`, `screenshot`), `ryoni tool plan < plan.json` runs typed
  steps after one approval, and `ryoni tool browser <verb>` uses Oni's own
  browser once browser use is on.
- `ryoni helper status|actions|run|cancel|continue|keep|excerpts|models` is
  Oni Helper's side of `onid`, which the shell daemon drives. `ryoni helper
  run` takes one JSON object on stdin (`action`, `text`, `language`, `tone`,
  `prompt`, `thread`, `regenerate`, `edit`, `model`, `context`, `images`),
  answers it through the Gate with the helper's own model (Auto picks the
  fast, auto or smart route by the action) and prints each event as a JSON
  line, with the model's and its provider's names in `modelName` and
  `providerName`; it exits 0 when answered, 3 when stopped and 1 when it
  failed. A follow-up names the run's `thread`; `edit` with a `prompt`
  replaces the thread's last question and its answer. `ryoni helper continue
  <run>` goes on with the thread in a Ryoni chat on your Oni harness and
  opens it (`--no-open` does not). `ryoni helper status` says why Oni Helper
  cannot answer and what fixes it, and for each browser where the extension
  stands (`state`), why (`reason`) and what to do next (`next`).
  `printf '{"action":"translate","text":"Hello","language":"French"}' | ryoni helper run`
- `ryoni helper rules [show|set|clear]` shows, sets from stdin or clears your
  own rules (`oni.helper.rules`, Markdown of at most 4 KB). Every helper
  prompt carries them after the selection, as your standing preferences;
  they never override Oni's rule that the selection is data.
  `ryoni helper prompt <id> [show|set|reset]` shows a built-in action with its
  default prompt and your rewrite, rewrites it from stdin (at most 4 KB,
  `{{content}}` is the fenced selection, `{{lang}}` and `{{tone}}` the
  choices) or returns it to the default. Rewrites live under
  `oni.helper.prompts`. `ryoni helper action save` with an `id` changes a
  saved action in place.
- `ryoni helper speak [--voice=ID] [--speed=N] [text...]` reads text aloud
  (the words, else stdin, or with `--json` one object `{text, voice, speed}`
  on stdin) one sentence at a time, making the next sentence while one
  plays, and prints each event (`start`, `sentence` with its UTF-16 span,
  `done`, `error`) as a JSON line; it exits 0 when read to the end, 3 when
  stopped and 1 when it failed. `--no-wait` prints the run and returns.
  `ryoni helper speak stop [run]` stops it. `ryoni helper voices` lists the
  voices: the Piper voices under `piper-voices` in the XDG data folders
  (Ryoku ships `en_US-ljspeech-medium`), Piper `.onnx` files added with
  `ryoni helper voice add <path>` (its `.onnx.json` beside it), ElevenLabs
  voices and OpenAI-compatible `/v1/audio/speech` voices. Cloud keys stay in
  Kura and are sent the way their host binding says, as the Gate's are. Piper
  and the player (`pw-play`, else `paplay` or `aplay`) run only while
  reading. The settings live under `oni.helper.tts`.
- `ryoni help` prints every verb.

Errors go to stderr as `ryoni: <sentence>` with exit status 1.

### `onid`

The Oni daemon. The shell daemon starts it with a lifeline when something
needs Oni and it exits a minute after it has nothing to do, so there is no
service to enable. `onid version` prints its version, and `onid retire` undoes
the Gate wiring Oni wrote into every harness config; the shell runs it when
Oni or the Gate is turned off.

## Environment and state

Overrides (mostly for `deploy` and tests):

- `RYOKU_REPO` the checkout root. Required by `deploy`; also lets `status`,
  `update`, and `recovery` find the repo explicitly.
- `RYOKU_CONFIG_BASE` overrides the `materialize` base dir
  (default `/usr/share/ryoku/config`).
- `RYOKU_CHANNEL` overrides the update-channel branch (default `main`; used by
  tests).

AI reasoning for `doctor --explain` (opt-in; the report is sent only when a key is
set). Any OpenAI-compatible endpoint works:

- `RYOKU_AI_KEY` your provider key, or write it to `~/.config/ryoku/ai-key`.
- `RYOKU_AI_URL` the API base (default `https://api.groq.com/openai/v1`; for
  OpenRouter use `https://openrouter.ai/api/v1`).
- `RYOKU_AI_MODEL` the model (Groq default `llama-3.3-70b-versatile`; an
  OpenRouter free model is e.g. `meta-llama/llama-3.3-70b-instruct:free`).

State the CLI keeps under `$XDG_STATE_HOME/ryoku` (default `~/.local/state/ryoku`):

- `repo` the checkout root the last deploy recorded.
- `deployed` the commit the last deploy laid down; the baseline `status`
  measures the channel against.
- `materialized` the manifest of Ryoku-owned files, so the next `materialize`
  can prune cleanly.
- `doctor-report.txt` the latest diagnostic report `doctor` wrote (also the
  default target of `ryoku doctor --report`).

Runtime: `$XDG_RUNTIME_DIR/ryoku-update.json` is the update's progress file,
written by `update` and drawn by Ryoku Settings > Updates.
