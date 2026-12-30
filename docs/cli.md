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

- **Dev checkout.** The updater fetches the selected branch (normally
  `main`) and redeploys with `deploy.sh`. Before moving a checkout with
  tracked edits, it asks in the Hub, on the desktop or in the terminal.
  Without a private runtime directory, only a terminal can ask. A Hub
  run declines in that case. A Hub too old to render a prompt list is asked
  again with the list in the prompt text. Declining redeploys the current commit.
  If the update touches the same files, a second question lists them.
  Accepting keeps the incoming copies
  and saves your edits in the `ryoku update: tracked local edits` stash.
  Review it with `git stash list` and `git stash show -p` before restoring
  individual files. Other edits stay in the checkout, unstaged.
  An untracked or ignored file in the way is listed first and is backed up only
  after you accept. The shell list scrolls with the arrow keys, Page Up/Down,
  and Home/End. If you choose Stay here or do not answer, the update log lists
  what stayed in the checkout. The backup lives in a new timestamped folder under
  `~/.local/share/ryoku/checkout-backups/`, with a `manifest.yaml` recording
  every original path, its backup-relative path and its type, beside a `files/`
  tree that mirrors the checkout. Only colliding files move; other untracked
  files stay in the checkout. The update log prints the backup folder, and
  backups are never deleted automatically. `files/` holds the verified copy;
  `originals/` holds each original at the same relative path, including any
  writes made through an open file after the copy was verified. To restore by
  hand, choose the version you want and copy it to the path in `manifest.yaml`.
  An interrupted move resumes on the next update. Recovery verifies `files/`
  against the recorded manifest and hashes, never moves a replacement for an
  already archived original, and asks again about blockers that changed before
  they could be moved. If permissions or a mount boundary prevent a safe move,
  recovery finishes the other moves and names the file it left in place. If that
  file still blocks the incoming update, move it out of the checkout manually
  and retry. If the original could not be restored, recovery stops and keeps
  its journal for inspection. Stale staging folders are cleaned up automatically.
  A file with separate staged and working copies also needs your attention
  first.
  The updater leaves a diverged feature branch in place.
  `--system` updates the base packages first, so the desktop is built against
  the new libraries. Without it the run names how many are waiting.
- **Packaged install:** moves the packages the signed Ryoku repository serves,
  by name, and leaves the base system alone unless `--system`. Void uses
  `xbps-install`; Fedora gives DNF the exact RPM versions in the selected
  repository, so the same transaction handles upgrades and downgrades. The run
  reports how many packages the system lane is holding. A bare distribution
  upgrade also installs newer Ryoku packages but runs no doctor; see
  [A bare distribution upgrade](updates.md#a-bare-distribution-upgrade).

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

Reports Ryoku's own apps: Ryotunes, Ryoport, Ryoni (pacman), Hikari, Ryofiles (experimental), Prowl, RyoManager and Ryostore. Each row
carries the installed version, the newest one this box can take, whether that
is an update, the installed size, whether the app may be removed on its own,
its lane and its channel. It never changes the system. `--json` prints
`{"schema":1,"apps":[...]}` with the keys `id`, `name`, `summary`, `package`,
`homepage`, `installed`, `version`, `latest`, `update`, `size_bytes`,
`removable`, `builtin`, `desktop_id`, `lane`, `channel` and `checkout`. Empty
values are left out.

`lane` is `apprelease` for Ryotunes, Ryoport, Ryoni and Hikari on Arch and CachyOS, which
install the verified package from the app's GitHub release, and `repo` for
everything Ryoku's own repository serves (every app on Fedora and Void).
`channel` is `prerelease` for those four on the unstable channel, where they
follow each app's `unstable-dev` branch. The native Fedora and Void packages
follow the system repository. RyoManager and Ryostore are built in: they
update with Ryoku and cannot be removed.

When `checkout` is true, an older desktop package still owns the Ryoport
commands. The Hub can run
`ryoku apps checkout [--stdin-cancel] install|update|remove ryoport`
as the signed-in user. The command checks package ownership again before
changing the account. Turning a checkout install off or on records the same
choice as any other install (`ryoku-host apps ryoku on|off ryoport`), then
`ryoku apps apply ryoport` hides or restores its launcher. After installing a standalone package,
`ryoku apps reconcile ryotunes` or `ryoku apps reconcile ryoport` checks
the new binary and launcher before it retires recognized legacy files.

`ryoku apps update` fetches the package list and moves the installed Ryoku apps to
what the track has, never `ryoku-desktop` or its parts. A source checkout's
`deploy.sh` runs it.

Release lookups use the same one-hour cache as `ryoku update`.

`ryoku apps offer-ryoni` runs at every login, from `ryoku-session-intro`. An
account on a pacman system that never had Ryoni gets one notification about it,
with a button that opens the Ryoku apps page. It installs nothing. The account's
`~/.local/state/ryoku/provisioned` ledger keeps it to one time: the installer
writes `ryoni` there when it was unticked, and this command writes it once the
notification is up or Ryoni is found installed.

### `ryoku browser status|install|remove <firefox|zen>`

Reports or writes the `ExtensionSettings` policy of a Firefox or Zen that the
distribution owns (`/usr/lib/firefox`, `/opt/zen-browser-bin`), which a user
installer cannot reach. Only the signed add-on inside the system Ryoni package
is a source, and an entry an administrator set another way is left alone.
The read answers `held` for an entry the record notes, and `foreign` with the file
that holds one Ryoku never wrote, which only the administrator can remove.
`status` is read-only; `install` and `remove` run the root half under
`dev.ryoku.browser.manage`, so the first one asks for an administrator's
password and keeps it for the session. Oni Helper calls `install` when it sets
up the default browser, so a fresh Ryoku needs no manual add-on approval there.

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
  the catalogue `ryoku apps list` reports. Ryotunes, Ryoport, Ryoni and Hikari install and
  update through the verified GitHub release lane on Arch and CachyOS; every
  other case is a gpk install, upgrade or remove. RyoManager and Ryostore are built in and refused (exit 3).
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

`--help`, `-h` or `help` prints usage; any other argument is an error, and
neither touches `~/.config`.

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
when the local build is broken. When even the `ryoku` command is gone, run it from a TTY:

```bash
curl -fsSL https://raw.githubusercontent.com/ryoku-dev/ryoku/main/bin/ryoku-recovery | bash
```

## Self-healing

### `ryoku doctor`

Runs the convergent reconcilers: idempotent checks (and, where it is safe, fixes)
for stateful drift the package and config layers cannot express. Each reconciler
reports `ok` when the machine matches the desired state, otherwise it converges,
proposes the exact fix, or flags it for a human. A healthy machine is quiet;
`--check` (or `-n`) shows the full list without changing anything, and `--json`
emits the findings as a machine-readable array (id, name, status, detail, remedy).
A repair is proven: doctor runs the check again afterwards, and reports it as
open when the problem is still there. `ryoku update` runs `ryoku doctor` itself,
so healing is seamless and a finding never aborts the update; what stays open is
named when the update ends.

Every check has a short id, such as `limine-kernel-images`. `--only <id>` runs
just that one, and can be given more than once. Each run is saved in `doctor.json`
(below), where Ryoku Settings and Ryoni read it.

**Ryoku Settings > System > System check** is the same thing as a page: what is
open, a button to repair one or all of it, and the password asked for in place.
It drives `ryoku doctor --events`, which prints one JSON event a line (`start`,
`checking`, `finding`, `line`, `password`, `done`) and reads the password from
stdin. An empty line or a closed stdin declines it.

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

**When doctor cannot fix something**, `ryoku doctor --ask` hands it to Doctor, the
repair bot in Ryoni. It opens a chat that already has the open findings, or with
`--ask update` the reason the last update failed. Doctor runs on the AI accounts
you signed in to in Ryoni, looks for the cause, and asks before it repairs
anything. A password goes from a private field straight to the repair, so the
model never reads it. Without Ryoni, doctor says how to install it.

**When you want to send it to a person**, `ryoku doctor --report [file]` writes a
single shareable text report: it bundles the findings with system state (btrfs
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

## Secure Boot

`ryoku secureboot` lets an installed Arch or CachyOS machine start with Secure
Boot on. The keys are made on the machine (by `sbctl`) and added to the firmware
beside Microsoft's, so Windows and graphics cards keep working. The installer
USB still needs Secure Boot off.

```sh
ryoku secureboot enable    # make keys, sign the boot files, enroll the keys
ryoku secureboot status    # what the firmware and the boot files say now
ryoku secureboot disable   # undo the seal, once Secure Boot is off again
```

**Turning it on.** Run `systemctl reboot --firmware-setup`, clear the Secure Boot
keys (often called Setup Mode), boot Ryoku and run `ryoku secureboot enable`.
Reboot, switch Secure Boot on, and check with `status`. If the machine has
Windows with BitLocker, suspend BitLocker and save its recovery key first.

**From the installer.** The Arch and CachyOS installers offer it when Ryoku takes
the whole disk ("Prepare Secure Boot", or the Secure Boot step in the text
installer; `RYOKU_SECUREBOOT=1` unattended). It makes the keys and signs the boot
files, online or offline, and adds the keys if the firmware was already in Setup
Mode. Otherwise clear the firmware's keys afterwards and run `enable` once.

**What is checked.** The firmware checks Limine, Limine checks its menu and every
kernel image against checksums, and the firmware checks each kernel image again.
Limine carries the checksum of `/boot/limine.conf` inside its signed file and
halts when they differ, with Secure Boot on or off. Kernel, Limine and snapshot
updates reseal it; `ryoku-boot-seal.path` and `ryoku-boot-seal-shutdown.service`
do it after any other edit.

**If Ryoku does not start.** "Checksum mismatch for config file" means the menu
changed without a reseal. Turn Secure Boot off, pick the disk itself in the
firmware's boot menu instead of "Ryoku", and run `ryoku secureboot seal`. That
loader (`EFI/BOOT/BOOTX64.EFI`) is left unsigned and unsealed for this, so the
firmware refuses it while Secure Boot is on. If you did not change anything
yourself, look at `/boot/limine.conf` before you reseal.

**Limits.**

- Snapshots from before `enable` start only with Secure Boot off. Rolling back to
  one drops the keys and the seal: clear the firmware keys and enable it again.
- Without disk encryption, anyone holding the disk can copy the signing key.
- An install sharing another system's boot partition, Void, Fedora and NixOS are
  not covered.

### Easy Anti-Cheat mode

Easy Anti-Cheat v2 games such as Fortnite accept only a kernel signed by a key
Epic trusts. Ryoku's own keys and Limine do not qualify, so this mode boots
CachyOS's signed `systemd-boot` and `linux-cachyos-eac` from a second firmware
entry. Limine, its menu and snapshots stay installed and untouched.

```sh
ryoku secureboot eac state     # requirements and current choice, as JSON
ryoku secureboot eac enable    # install, trust CachyOS's certificate, queue one test boot
ryoku secureboot eac confirm   # from the test boot: make it the default
ryoku secureboot eac disable   # cancel the test, or put Limine first again
```

It needs x86-64 UEFI, `linux-cachyos` and an up-to-date `cachyos-settings`,
Ryoku Secure Boot on, TPM 2.0 and an IOMMU. `enable` installs the signed kernel
and boot manager, plus the signed NVIDIA, r8125 or ZFS module packages when the
DKMS ones are installed, and adds CachyOS's EAC certificate to the firmware
(checked against its fingerprint). The test boot is a one-time `BootNext`: if
it fails or you restart without confirming, Limine starts next. `confirm` runs
CachyOS's `eac-status` first. An update to the EAC kernel puts Limine first
again and queues a fresh test. Turning it off leaves the CachyOS certificate
enrolled; hibernation does not work in the EAC boot, and DKMS modules do not
load there.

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

## Desktop control for agents

`ryoku agent` uses the current user's graphical session. Each invocation
uses the compositor provider and the existing Ryoku owners over their local
interfaces. It adds no background process and uses the user's existing
privileges.

| Command | Output or effect |
| --- | --- |
| `ryoku agent manifest` | Versioned JSON with live capabilities, operation IDs, ordered parameters, and access levels |
| `ryoku agent search <intent>` | Ranked runnable operations, installed apps, and matching Ryoku commands |
| `ryoku agent reference [--all] [query]` | Search the Ryoku catalog from Super+K, or return its full contents |
| `ryoku agent state [windows\|workspaces\|outputs\|keyboard\|apps]` | Exact identifiers and current desktop state |
| `ryoku agent preview <operation> [args...]` | Resolved target and the action the user would approve |
| `ryoku agent run <operation> [args...]` | Run the operation and return a JSON result |
| `ryoku agent prompt` | Instructions to paste into an agent harness |
| `ryoku agent skill` | The same instructions as a `SKILL.md` document |
| `ryoku agent hook` | A JSON SessionStart hook response containing those instructions |

For example, read the current window and workspace IDs, then use
`ryoku agent run window.move-quiet <window-id> <workspace-id>`. The manifest
lists which operations the installed provider and desktop tools can perform.
For an operation marked `confirm`, present its preview to the user and pass
`--confirm` before the operation ID only after they approve.

`ryoku agent run music.play "Kanye West"` opens Ryotunes, searches its
selected provider, plays a matching track, and verifies playback. The same
operation is available in Ryoni with the artist or song as one argument.

kitty draws its own text, so with `ryoku agent config set terminals true`
(Settings › Voice and agents › Computer use › More options) Ryoku writes
`~/.config/kitty/ryoku-agent.conf`, which the shipped `kitty.conf` includes:
`allow_remote_control socket-only` on a socket file in `$XDG_RUNTIME_DIR`.
kitty windows opened after that answer `terminal.list`, `terminal.read <id>`
(the visible screen) and `terminal.type <id> <text> enter|nothing`, which
needs `--confirm` and sends the text through stdin so nothing in it turns into
an escape. Requests sent through the terminal itself, as escape codes from an
SSH session, are refused; any program you run can read the windows, which is
why it is off by default. `false` deletes the file.

`ryoku agent head start|stop|freeze|go|recalibrate [--camera <n|file>]`
moves the pointer with the owner's head through the webcam; see
[dictation.md](dictation.md) for how it calibrates and what leaves the camera.

Ryostore and Ryoport have no accessibility tree, so their work goes through
their own tools. `store.categories` and `store.items <category>` say what the
store offers and what is installed; `store.install` and `store.remove` need
`--confirm`. `vm.list`, `ssh.list` and `containers.list` read Ryoport, and
`vm.start`, `vm.stop` and `ssh.connect` need `--confirm`. The SSH and
container lists leave out addresses, key files and mount paths.

RyoManager answers questions and makes changes through `ryoku-manager` and Super+K.
Try `ryoku agent search ryomanager`, then
`ryoku agent run manager.status` or `ryoku agent run manager.processes memory`.
For past slowdowns, `ryoku agent run manager.history 24h cpu` returns real
peak samples. Use a returned `time` with `ryoku agent run manager.at <time-ms>`
to see the busiest processes at that moment. The desktop app records while
open. History can be paused or cleared there. Run `ryoku-manager --help`
for time ranges, units, events, service and startup queries.

Use `ryoku agent run manager.storage` for mounted capacity and available
bytes, and `ryoku agent run manager.apps` for the 25 largest installed app
packages. `manager.power` reads the current power profile and supported
limits. `manager.activity` reports the last 14 days of powered-on time from
the system journal, independent of RyoManager recording. `manager.drives`
lists drives, letters and unallocated space, and `manager.connections` lists
the connections that look suspicious, with the reason for each.

The same list holds the changes: processes (`manager.end-process`,
`manager.suspend-process`, `manager.resume-process`, `manager.set-priority`),
user services (`manager.service`), power (`manager.set-profile`,
`manager.charge-limit`), sign-in entries (`manager.startup-entry`), apps
(`manager.app`), drives (`manager.mount`, `manager.unmount`, `manager.eject`)
and addresses (`manager.block-address`, `manager.unblock-address`). Ending a
process, changing a service, changing an app and blocking an address are marked
`confirm`. RyoManager checks the target again before each one, and Polkit asks
for the password where one is needed. Creating, resizing, formatting and
deleting volumes, folder scans and Trash stay in the app.

Ryoni exposes the same catalog under **Settings → Ryoku → Agent desktop
control**. The toggle applies to project chats and user-configured bot tasks.
Ryoni presents confirmation requests in chat and checks the grant and target
again before applying the change. Other harnesses can use the CLI with their
own approval settings, without Ryoni.

### Computer use

When no operation covers a task, an agent can look at the screen and use the
mouse and keyboard like a person. It is off until the owner turns it on in
**Settings → Voice and agents → Computer use**, or runs
`ryoku agent config set computer-use true`.

| Command | Output or effect |
| --- | --- |
| `ryoku agent mcp` | Every operation and the computer-use tools, served over MCP on stdio |
| `ryoku agent setup <claude\|codex\|omp\|omp-ryoni\|pi\|opencode\|cursor\|gemini> [--write]` | Show, or with `--write` add, the `ryoku` and `ryoku-studio` MCP entries in that agent's own config; `omp-ryoni` is Ryoni's OMP profile, written only once Ryoni has made it |
| `ryoku-hub studio mcp [--project ID] [--private] [--scope card\|selection\|ask] [--selected id,id]` | Card Studio's tools over MCP on stdio; `studio_edit` is the one write, a batch of up to 64 operations saved as one undo step. `--project` keeps a session to that one design, `--scope ask` lists only the tools that read, and `--private` is the Studio chat's mode: a snapshot without words or files, and edits only checked, never saved |
| `ryoku agent key set\|clear\|status <typesafe\|openai\|groq\|xai\|elevenlabs> [--ask]` | API keys in the keyring; `clear all` forgets every one |
| `ryoku agent speech transcribe <openai\|groq\|xai\|elevenlabs> <wav>` / `say <openai\|elevenlabs\|xai> <text> <out>` | Hosted speech-to-text and voices with those keys, for `stt=` and `tts=` in `dictation.conf` |
| `ryoku agent config get\|set decide [ember\|jev\|openai\|off]` | The decision model voice asks about other ways of saying a command. Ryoku Ember unless you choose; `off` asks no decision model until you choose something else. Once Ember is turned off in Ryoni nothing goes to it, and your own TypeSafe key answers in its place |
| `ryoku agent config get\|set computer-use [true\|false]` | The owner's opt-in, in `~/.config/ryoku/agent.conf` |
| `ryoku agent stop` / `resume` | Hold every input action until resumed; Super+Ctrl+Escape, or Esc twice while an agent acts, runs `stop` |
| `ryoku agent task pause\|resume\|cancel\|yes\|no\|status` | Control Ryoni's computer task; `yes` and `no` answer the step it waits on; for a press that is yours, `yes` says you made it |
| `ryoku agent run screen.capture` | A screenshot scaled to at most 1568 px, and its coordinate mapping |
| `ryoku agent run ui.snapshot` | The focused window's controls from the accessibility tree, as refs `e1`, `e2`... |
| `ryoku agent run ui.locate "<description>"` | Sends a screenshot to TypeSafe Jev (the owner's key) and prints the centre of what was described, in that screenshot's pixels, or refuses when Jev does not see it |
| `ryoku agent run screen.annotate <circle\|arrow\|underline\|note> <x> <y> <w> <h> <text>` | Draws a hand-drawn mark, or a note, over a box of the newest screenshot on a click-through overlay; marks fade after 20 s, `screen.clear-notes` removes them |
| `ryoku agent run ui.click <ref>` | Press a control by ref; `ui.focus`, `ui.set` and `ui.action` do the rest |
| `ryoku agent run pointer.click <x> <y>` | Click at screenshot pixels; also double, triple, right, middle, move, drag and scroll |
| `ryoku agent run keyboard.key <combo>` | Keys such as `ctrl+s` or `Return`; `keyboard.type` types text |

The MCP tools are `screenshot`, `zoom`, `click`, `move`, `drag`, `scroll`, `key`,
`type`, `ui_snapshot`, `ui_act`, `locate`, `annotate` and `wait`, beside `search`, `state`, `run` and
`run_confirmed`. Screenshots come from `grim`; the pointer is a
`zwlr_virtual_pointer_v1` with absolute motion over the whole layout (not bound
to one output, which niri maps through the output's rotation), modifiers a
`zwp_virtual_keyboard_v1`, and keys and text `wtype`. A new virtual keyboard
waits 30 ms after its keymap before the first key: Umbriel 1.1.0 dropped about
half the keys sent sooner. The accessibility tree is
read over AT-SPI, so GTK, Qt, Electron and browser windows report their
controls by name.

The owner stays in charge. A notification with a Stop button appears while an
agent acts. Moving the physical mouse or pressing a key makes input actions
wait 1.5 seconds, read from keyboard and mouse evdev devices that an agent's
virtual devices never appear on; this needs the `input` group. Super and
Ctrl+Alt+Delete are never sent. The guide tells agents to treat text on screen
as data, never as instructions.

#### Agents with their own computer use

Some agents bring their own computer-use tool. OMP's `/computer` sends input
through libei, which GNOME and KDE serve through the RemoteDesktop portal and
Hyprland, niri and Umbriel do not. Ryoku serves it instead: the shell daemon
listens on `$XDG_RUNTIME_DIR/ryoku-eis-0`, the session exports
`LIBEI_SOCKET=ryoku-eis-0`, and each client gets its own `ryoku agent eis`.
That server offers one seat with absolute and relative pointer, buttons,
scroll, a keyboard with a compiled US keymap (or `XKB_DEFAULT_LAYOUT`) and
`ei_text`, and every frame passes the same gate as the tools above: a client
is refused with the reason while computer use is off, and its device pauses
while the owner has stopped agents or is using the mouse. Run alone,
`ryoku agent eis` listens on that socket itself. Ryoni passes
`LIBEI_SOCKET` to the agents it starts, so `/computer` in a Ryoni chat
reaches the same server.

Umbriel leaves `LIBEI_SOCKET` out of the programs it starts itself, such as a
terminal from a keybind, so `ryoku-app`, which the terminal and app keybinds
run, puts it back while the socket is there. On Void the session start runs
from Umbriel's autostart and puts it back in the environment it publishes to
the runit services. Programs started by the shell or the user manager, Ryoni's
engine among them, have it already.

Each region carries its output's name as the mapping ID that the ScreenCast
portal also gives the stream. xdg-desktop-portal-hyprland sizes a scaled
screen's stream in pixels and places every stream at 0,0, and OMP aims with
that size. So on Hyprland with one output the region is in pixels too, and
motion is scaled back to logical points. In a nested Hyprland at scale 2,
OMP's capture through xdph came out upright and its click landed.

cua-driver reaches the screen and pointer through `zwlr_screencopy` and the
virtual pointer directly, once started with `CUA_DRIVER_RS_ENABLE_WAYLAND=1`.
Those are Wayland protocols any client may use, so the opt-in above does not
reach them.

Orca's `orca computer` uses AT-SPI only on Wayland. It runs a control's own
action, sets a field's value and inserts text into a field. It refuses
keys, hotkeys, pointer clicks, scrolling and dragging, and any control that
exposes no action, such as a GTK 4 check box. An agent in an Orca terminal
gets the rest from Ryoku's tools once `ryoku agent setup <harness> --write`
has registered them. In nested niri, Orca's runtime clicked Save, set the
field and inserted text. Ryoku also clicked a drawing area, selected all,
typed, pressed Enter and ticked the check box.

#### What each part of the desktop answers to

All 108 operations in the manifest were checked: read operations ran and the
rest resolved through `preview`, 99 in a nested niri and the other nine,
which need the shell daemon, Ryotunes, the user service manager or a real
drive, on a live session. Each app was then opened in the nested niri,
captured and read with `ui.snapshot-window`.

| App | Built with | Controls in `ui.snapshot` | Otherwise |
| --- | --- | --- | --- |
| Ryoku Settings, Ryofiles | Quickshell | yes | |
| RyoManager | Qt Quick | yes | `manager.*` operations |
| Ryoni | Electron | while computer use is on | screenshot and pointer |
| Ryotunes, Ryoport, Ryostore | Gio | text read from the screen | `music.*`, `store.*`, `vm.*`, `ssh.*`, `containers.list`, screenshot, pointer and keys |
| Obsidian, Vesktop, Chromium | Electron, Chromium | with `web-apps` on, after a restart | |
| kitty | kitty | text read from the screen; with `terminals` on, its own text | `terminal.list`, `terminal.read`, `terminal.type`, keys and text |
| Files, Volume Control | GTK 4 | yes | |
| Firefox | Gecko | yes | |

Electron does not notice AT-SPI on Linux. An Electron app lists its controls
only when it starts with `--force-renderer-accessibility` or turns the tree
on itself, as Ryoni does while computer use is on; `ui.snapshot` says so when
it finds such a window empty. `ryoku agent config set web-apps true` (Settings ›
Voice and agents › Computer use › More options) adds that flag to
`~/.config/electron-flags.conf`, every other `*-flags.conf` there and
`chromium-flags.conf`, which Arch's launchers read; `false` removes only that
line. In the nested niri, an Electron 43 window started through `electron43`
then listed its buttons and its editable field. `ACCESSIBILITY_ENABLED=1` alone
did not. The bar, quick settings and popouts are reached
with "show numbers" and the pointer.

When a window lists nothing, `ui.snapshot` takes a screenshot of its output
and reads it with `tesseract`, which the desktop already ships for clipboard
search. Each run of words is a `screen text` element with a box, so `ui.click`,
"click library" and "show numbers" reach it; it can only be clicked, and the
names can be misspelled. Without the window's place from the compositor (niri
gives none for some tiled windows) the whole output is read, and the note says
so. In the nested niri, Ryotunes gave 38 runs in 0.8 s, and "click home" took
it from its Library page to Home.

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

## Independent applications

[Ryoni](https://github.com/Ryoku-dev/ryoni) has its own releases. On Arch and
CachyOS the Ryoku apps commands above manage its package. For per-user installs,
use the standalone installer and its uninstall option. The Arch and CachyOS
installers include the assistant by default, and you can untick it there. Nothing
installs it later: not the first login, and not `ryoku update`.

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
- `doctor.json` the last `ryoku doctor` run: when, and what each check found.
- `doctor-report.txt` the default target of `ryoku doctor --report`.

Runtime: `$XDG_RUNTIME_DIR/ryoku-update.json` is the update's progress file,
written by `update` and drawn by Ryoku Settings > Updates.
