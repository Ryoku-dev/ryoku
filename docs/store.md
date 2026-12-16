# The store

Ryostore brings desktop content and software into one store. The desktop
catalogue uses the `ryostore` backend; Ryoku Settings selects and configures
installed designs. Installing a subshell or component never activates it.
The core ships Orpheus and Kairos; optional designs belong to their Store
packages and load through generic hosts.

## Optional install counts

**Ryoku Settings → System → About → Privacy** and **Ryostore → Settings →
Privacy** share one **Share install counts** switch. It starts off. Turning
it on starts an empty log. Only successful new installs from supported
official Ryoku app and Store install paths qualify. No inventory or first
launch is reported. Updates, components, custom sources, migrations and
repairs are excluded.

The desktop Store CLI and Settings ask the content helper to record eligible
installs locally. After a random delay of one to six hours, an open Ryostore
can send an item ID and a one-use random code. **View log** shows pending
and sent reports. Turning sharing off deletes this queue and log. Reports
already in flight can still arrive.

### Crash summaries and GitHub issues

Ryoku can offer a review after a supervised shell failure or a supported
app crash reported by the current user's system journal. Detection depends
on the platform and journal permissions. Nothing is sent on detection.
Use **Review a crash report** in the same Settings page to see the most
recent local summary. Only **Share summary** sends the displayed category
and random code, once and immediately. Your install preference is independent.

**Open GitHub issue** opens a public issue form where you can describe how
to reproduce a problem. No summary or log is attached automatically.
Review anything you post for private details.

[How the collector works](https://github.com/Ryoku-dev/ryoku-telemetry)
explains what the hosting provider sees. [Public totals](https://ryoku.dev/api/telemetry)
are rounded down to groups of five and measure voluntary reports. They
cannot identify unique or active users.

## Catalogue boundaries

- `Ryoku-dev/ryostore` supplies subshells and their independent components under
  `subshells/<id>/`, and rices under `rices/<id>/`. The authored `item.toml`
  files generate manifests and one `registry.json` for each category.
- It has two branches. A machine on Ryoku's stable channel reads `main`, and one on
  the unstable channel reads `unstable-dev`, where new work lands first.
- When `main` carries `tracks.json` (schema 2), subshells and rices come from it
  instead: each item's stable and unstable version, each fetched from the
  catalogue commit it is pinned to. A stable machine gets the stable version and
  sees an item with only an unstable one marked `unstable`; Settings asks before
  updating it. An unstable machine gets the unstable version. Only the track a
  machine installs is checked, and a bad item is left out on its own. Without
  the file, or with another schema, the branch's `registry.json` is read as
  before, so taking `tracks.json` off `main` turns tracks off. A chosen source
  (`RYOSTORE_REVAMPED_BASE` or `ryostore-revamped-base`) never reads tracks.
- The `old` branch preserves the earlier catalogue for direct operations on
  legacy content. Existing `RYOSTORE_BASE` and `ryostore-base` overrides
  apply to those providers only. The desktop browser lists the v2 catalogue.
- Nacre, Obi, Sumi, Ryotunes skins, decor/launcher artwork and
  account profiles are retired from the desktop catalogue. Old receipt-owned
  products remain removable; package-manager-owned applications are removed
  through their package manager.
- **Decor** groups Fastfetch presets and emblems. Developer tools inside the
  repositories remain source tooling, not products to install.

Opening a catalogue reads metadata using its normal cache and refresh policy;
it does not clone every item or run its QML. Failed categories report their own
error, while cached and installed content remains usable. Opening Hub refreshes
the bar/subshell catalogue through the backend; it does not unconditionally
fetch every repository file on each open.

The default source is
`https://raw.githubusercontent.com/Ryoku-dev/ryostore/main`, or the same address
ending in `unstable-dev` when `ryoku channel --json` reports an unstable machine. If
the channel cannot be read, the machine counts as stable. `unstable-dev` has its own
cache, and a file it cannot serve is read from `main`.
`RYOSTORE_REVAMPED_BASE` overrides it for the current process. A one-line base
URL, `file://` path or plain local path in
`${XDG_CONFIG_HOME:-~/.config}/ryoku/ryostore-revamped-base` is the persistent
override. Each non-default source gets its own cache namespace under
`$XDG_CACHE_HOME/ryoku/ryostore/v2/sources/`.

## Subshells

**Subshells** is one catalogue containing full presets and independent components.
Each item lives under `subshells/<id>/`. `shell.componentsOnly` marks packages
without a full-desktop preset, and `standaloneBar` exposes an independent bar.
Orpheus and Kairos appear here as installed and cannot be removed. See
[subshells.md](subshells.md) for selection and loading.

- **Install** downloads the manifest's files, checks each hash, stores them
  packed as `$XDG_DATA_HOME/ryoku/subshells/<id>/bundle.tar.gz`, writes the
  receipt and runs `ryostore internal shells-sync`. It does not unpack or select
  the item.
- **APPLY** selects only the bar for a `componentsOnly` item. For a full preset it runs
  `ryoku-shell shells apply <id>`, selecting its full identity, bar and declared
  dock/launcher preset. Omitted preset keys preserve independent choices.
- **Remove** deletes the bundle, its unpacked folders, module links and receipt,
  clears its selected full identity and contributions, and moves its worn bar
  back to `orpheus`. Parts supplied by other packages stay selected.
- An item with `listed = false` in its `item.toml` stays in the catalogue repo
  for review but is left out of `registry.json`, so the Store never lists it.
  `downloadPaused` with a `downloadPauseReason` keeps it listed and removable
  but refuses install and update (see the pause rule below).
- Older releases installed bar styles as loose files under
  `$XDG_DATA_HOME/ryoku/barstyles/<id>/`. The provider reinstalls a verified
  loose install from the catalogue as a packed item, under `subshells/` when the
  catalogue lists the id there, then deletes the loose copy and the old
  `barstyle-views` copies and `barstyles.json` index. Packed receipts for moved
  items are also verified and reclassified without changing their ids or
  overwriting locally modified payloads.

These internal verbs serve the shell, the daemon, doctor and Ryoku Settings:

- `ryostore internal shells-sync [--prune] [--json]` works out what is in use
  from `subshell`, `barStyle`, `dock.design`, the launcher `variant` and the desktop widget
  keys, unpacks those items, links their QML modules and writes
  `$XDG_STATE_HOME/ryoku/store/shells.json`. Only `--prune` deletes unpacked
  folders and links that are no longer in use.
- `ryostore internal shells-require [--install] [--fallback] [--json]` lists
  selections that name an item that is neither shipped nor installed,
  `--install` installs the ones the catalogue offers, and `--fallback` moves the
  rest to safe defaults.
- `ryostore internal look-apply <item> <preset>` applies a preset's `system`
  block (windows, fonts, light/dark, colours, wallpaper) after keeping the
  user's own look in `look-restore.json`; `ryostore internal look-restore`
  puts that look back and deletes the file. `ryostore internal look-forget`
  deletes it without restoring, which the Hub runs when you pick your own
  colours or fonts in Appearance. See `docs/subshells.md`.

## Rices

A rice is a look saved in Ryogami, the wallpaper picker. **Install** puts it in
`~/.config/ryoku/rices/<id>/`, and Ryogami lists it under Rices with your own. Installing
never applies it, and it never replaces a rice you made or edits you made to an
installed one. Rices carry no resource tier.

**Submit to the Store**, on a rice's page in Ryogami, sends one in
(`RiceSubmit.qml`):

1. It asks `gh` whether you are signed in, and says what to do if you are not.
2. `ryoku-hub rice picture --empty <id>` goes to an empty workspace, takes a picture
   and comes back. The rice has to be the one in use.
3. You check that picture, can add up to two more, and write the description.
4. `ryostore submit <id>` checks the rice, pushes it to your fork and opens the pull
   request page with the form filled in.

Your location, saved by some bar styles for the weather, is left out of anything sent or exported.

### Resource tiers

The catalogue measures every subshell and bar style against Orpheus in the
Hyperion lab and publishes the result on its registry row as
`metadata.resourceTier` (`light`, `standard` or `heavy`) with the measured
`metadata.resourceDelta` (`pssMB`, `gpuMB`, `cpuPct`, `wakeupsPerSec`,
`launchesPerMin`). The tier rule lives with the measurements in
`ryostore`. The backend accepts exactly those keys, only on the two
shell categories; anything else fails the registry like any unknown field. An
unmeasured item simply has no tier.

- A card names its tier beside its category (`BAR STYLES / HEAVY`), the
  showroom stage does the same, and the detail shows the tier as a tag and the
  delta as two `VS ORPHEUS` lines under the metadata.
- The backend works out the machine once per catalogue build and records it as
  `machine` (`memoryGB`, `graphics`, `modest`): MemTotal from `/proc/meminfo`
  rounded up to whole GiB, and the DRM cards classified with the same rule as
  `system/hardware/gpu/ryoku-gpu-detect` (`machine.go`; a test runs the shell
  detector on the same fixture trees). It reads sysfs only and never wakes a
  sleeping discrete GPU. A machine with under 8 GB or no discrete GPU is modest.
- On a modest machine a heavy item comes back `notRecommended`. That is a
  note, never a gate: the card chips `NOT RECOMMENDED` while it is not
  installed, the stage and the detail say why, and install and apply work as
  usual. The two shell categories are then listed shipped and light first,
  then standard, then unmeasured, then heavy; on any other machine they stay
  A to Z. Discover never leads with a not-recommended item when there is
  another, and puts them last.
- A snapshot built on another machine, or before the store recorded the
  machine, is rebuilt instead of served. A change of tier moves the catalogue
  revision (a new delta inside the same tier does not).
- The gallery on Ryoku Settings > Appearance > Bar names each item's tier (Light,
  Standard or Heavy) on its tile (`ryoku/hub/quickshell/components/shells/ShellCatalog.qml`).

## Ownership and transactions

Store code lives under `ryoku/apps/ryostore/`: `backend/` normalizes providers,
verifies manifests and owns transactions; `quickshell/` owns catalogue browsing,
search, details, media and transaction feedback. The package builds the Go
backend to `/usr/bin/ryostore` and ships the QML tree, desktop entry and icon.
Runtime implementations remain with their owning subsystem, with no second
copy of optional item code in the core.

The public command surface is:

```text
ryostore catalog [--refresh] [--category subshells|rices [--installed]]
ryostore install subshells|rices <id> [--source <id>]
ryostore remove <category> <id> [--source <id>]
ryostore sources list --json
ryostore sources add <url> [--name N]
ryostore sources remove|enable|disable <id>
ryostore open <discover|library|category|sources>
ryostore settings <category> [id]
ryostore new <subshell|widget|bar|dock|launcher> <name>
ryostore test <folder> [--check|--done|--remove]
ryostore submit <folder|rice>
```

`catalog --category <c> --installed` lists only what this computer has, retired
categories included, with its pictures from the local cache. Pictures not there
yet keep their web address and are fetched in the background for the next read
(`ryostore warm --category <c>`). Ryoku Settings reads every store list this way.

`open` starts the Ryostore window. The app has no argument for a section, so it
opens on its front page whichever section was named.

Providers produce one `Catalog` with categories and items, including source,
version, installed/active/update state, compatibility, download pause reasons,
art, screenshot groups and resource metadata. QML renders that contract rather
than running its own installation model. `Store.qml` keeps operations and
progress alive when a detail closes. Install/update/remove actions are single
flight. Failed operations offer a retry and preserve the browse/search context.

A download pause keeps a candidate visible and removable while refusing install
and update. The backend checks the authoritative registry again before fetching
payloads; an added-source request cannot bypass retirement or a pause. Window
manager and package-manager requirements are also checked through the platform
seam, with an explicit unavailable reason. A snapshot from another machine or
provider is rebuilt rather than reused as current compatibility advice.

Manifests name payload files and hashes. The common transaction engine stages
and verifies an installation, owns its receipt and journals changes. Removal
uses receipt ownership and preserves unrelated user state. The shell indexes
are built from verified installations. Added stores have separate paths and
cannot silently replace another source's installed product.

## Making something for the Store

People build an addition in its own repo and send it with `new`, `test` and
`submit`. The rules and steps are in the Store's
[CONTRIBUTING.md](https://github.com/Ryoku-dev/ryostore/blob/main/CONTRIBUTING.md).

`submit` uses `gh`, and opens the pull request against the Store's `unstable-dev`.
Accepted work reaches machines on the unstable channel first. A maintainer merges
`unstable-dev` into `main` to give it to everyone.

Ryoku holds none of those rules. `contribute.go` keeps a small copy of the Store's
`tools/`, `schema/`, `templates/` and `security/` from `unstable-dev` in
`$XDG_CACHE_HOME/ryoku/ryostore/kit`, refreshes it on every run, and hands over to
its `tools/contribute.py`. A rule changed in the Store therefore applies at once,
without a Ryoku update. Offline it uses the last copy. Set `RYOSTORE_KIT` to a Store
checkout to try changes to the tools themselves.

`test` installs through the normal path. It writes a one-item store to
`$XDG_DATA_HOME/ryoku/being-tested`, adds it as the source **Being tested** and runs
`ryostore install` from it, so the work shows up wherever a Store item of its kind
would: subshells in Settings, widgets in the Stage editor's list, a bar, dock or
launcher on its own page. `--done` and `--remove` take the item, the source and the
folder away again. What passed is recorded in `$XDG_STATE_HOME/ryoku/being-tested`.

A widget on its own has `componentsOnly` without `standaloneBar`, and no `entry`.

## Store sources

Ryostore has one permanent official source, `ryostore`. Existing installations
with the source ID `ryostore-revamped` still resolve to that source.
Users can add more in Ryostore's Sources view or
with `ryostore sources add <url>`. The list lives in
`$XDG_CONFIG_HOME/ryoku/ryostore-sources.json`:

```json
{"schema": 1, "sources": [{"id": "example-store", "name": "Example store",
  "url": "https://example.org/store", "enabled": true, "added": "2026-11-16T12:00:00Z"}]}
```

A store is a static tree with a `ryostore.json` index (`schema`, `name`,
`description`, `homepage`, `categories`) and one canonical `<category>/registry.json`
per category, in the same format as the official store. Authors follow
[ryostore/docs/host-a-store.md](https://github.com/Ryoku-dev/ryostore/blob/main/docs/host-a-store.md).

- **Addresses.** `https://`, `http://` only on 127.0.0.1, localhost and `[::1]`,
  and `file:///absolute`. No credentials, query or fragment. `add` reads and
  validates the index and every registry it lists before it saves anything.
- **Categories.** A user store may serve only subshells, docks,
  launchers, OSDs, notifications, sidebars and plugins. Each of these installs
  through the hashed manifest transaction and runs from Ryostore's own receipt-built
  index. Supported official-only content includes colour schemes,
  lock screens, Fastfetch and Vesktop themes. Retired offerings cannot be
  installed through an added source either. A store listing an unsupported
  category is refused as a whole, and the backend repeats the rule on every
  path it builds.
- **Official is a property of the source.** An item from a user store has
  `official: false` and a plugin is marked community, whatever its registry says.
  Ryostore shows the store's name as a badge on its cards and the warning
  *From <store>, a store you added. Ryoku does not review it: it runs inside your
  shell with your permissions, so only install it if you trust the store.* on
  its detail.
- **Namespaces.** A user store's receipts are
  `$XDG_STATE_HOME/ryoku/store/sources/<id>/<category>/<item>.json`, its files
  `$XDG_DATA_HOME/ryoku/sources/<id>/<category>/<item>/`, and its transaction
  journals `store/transactions/sources/<id>/`. Every receipt, journal and Store
  revision records `source`, and a receipt is read only as the source whose
  folder holds it. `store/sources/<id>/source.json` keeps the store's name and
  address for as long as anything installed from it remains.
- **One copy per id.** The shell, its indexes and the user's selections know a
  product by `<category>/<id>`. Both stores' items are listed, each with its own
  installed and update state, but installing one while another store's copy is
  installed is refused (`plugins/clock is already installed from Acme; remove it
  first`), and the other item carries `installedFrom`. No store can replace,
  adopt or shadow another store's install. The plugin index, the shell QML
  indexes, `shells.json` and the shell's `plugins/discover.sh` include user
  store installs, and each one is checked against a receipt from its own store.
- **Turning off and removing.** `disable` and `remove` keep installed items
  working. They stay listed with `metadata.sourceUnavailable` and can be
  removed, but they get no updates. `sources list` reports a removed store that
  still owns installs with `status: "removed"`. `ryostore remove <category> <id>`
  without `--source` removes whichever store's copy is installed. When the last
  install of a removed store goes, its folders go with it.
- **Snapshot.** The launch snapshot is keyed by the set of enabled user stores
  (`catalog.json` with none, `catalog-<hash>.json` otherwise), and every change
  to the source list drops the old snapshots.

`ryostore sources list --json` prints
`{schema: 1, sources: [{id, name, url, official, enabled, status, error?,
description?, homepage?, added?, items?, categories?, installed, note?}]}`. The
status is `ok` or `error` for a store that was read, `disabled` for one the
user turned off, and `removed` for a removed store that still owns installs.
`add` prints one such object, `enable` and `disable` print the updated one, and
`remove` prints `{id, removed, installed, note?}`.

## Search, components and preview images

Ryostore has Discover, Library, category browsing, global search and Sources.
Details show the owning source, compatibility, installation state and the real
transaction action. Returning from a detail restores the previous route,
filters and scroll position. The media viewer preserves image proportions,
provides grouped screenshots, arrow navigation and fitted/100% zoom.

Hub exposes **Desktop > Subshells** for complete presets and **Appearance >
Bar, Dock, App launcher** for independent parts, and lists only installed ones;
Ryostore is where they are added. Choosing a dock or launcher changes only
`dock.design` or launcher `variant`, never the complete preset. Installed parts
stay listed when the remote catalogue is unavailable.

Top-level screenshots describe the full package; `shell.barScreenshots` and
contribution screenshots describe their own components. Hub's modal supports
fitted images and panning at 100%. Viewing images resolves metadata-only URLs;
it never prepares executable item code. See
[subshells.md](subshells.md#preview-media) and the Store's
[showcase guide](https://github.com/Ryoku-dev/ryostore/blob/main/docs/showcases.md).

## Supported providers and activation

- **Lockscreens:** install qylock themes. Settings owns preview and activation.
- **Plugins:** hashed receipt-owned installation; `plugins.json` owns enablement,
  placement and settings. Installing a plugin never enables it.
- **Themes:** install palette data into the theme library. The shell daemon
  resolves it into `themePalette`; the wallpaper/colour picker applies it.
  All surfaces still follow the global four-style and colour-source choice.
- **Subshells and bars:** packed installation and selected-use preparation,
  described above. Complete bundles and independent bar selections are separate.
- **Standalone docks, launchers, OSDs, notification cards and sidebars:** the
  shared shell-QML provider publishes receipt-backed content-addressed views.
  Generic shell hosts own their windows, data and input. Removing a selected
  design restores its safe default in the same transaction. A full subshell's
  `subshellOwns` can replace notification/OSD surfaces while its extras run;
  `ownsSetting` can hand them back to the platform.
- **Fastfetch and emblems:** install under Decor; terminal settings apply them.
- **Vesktop themes:** install into their owning application theme directory.

`ryostore settings` opens the relevant editor: subshells opens `subshells`, launchers opens `launcher`, plugins opens its Add-ons entry, OSDs
and notifications open `notifications`, sidebars opens `quick-settings/panel-design`,
Fastfetch opens `terminal`. Standalone dock
placement continues to use the desktop editor. No application marketplace or
legacy installer/bundle execution route is exposed by the Store.

## Verification and contributing

Backend tests use local HTTP/file fixtures and temporary XDG directories for
normalization, cache fallback, compatibility, transaction rollback, receipt
ownership, install-only behavior, independent selection, category migration and
retired-product refusal/removal. Native QML checks cover search, status/gates,
install failure/retry, exact return restoration, small window sizes and actual
image loading/zoom. Item checks additionally load each part independently, mix
it with another package and unload it without surviving surfaces or helpers.

Real previews require settled native rendering and source/platform/wallpaper
provenance. Hardware behavior, owner acceptance and current resource measurements
remain distinct release gates. A paused candidate is not release certification.

Start with the revamped Store's
[contribution guide](https://github.com/Ryoku-dev/ryostore/blob/main/CONTRIBUTING.md),
[modular tutorial](https://github.com/Ryoku-dev/ryostore/blob/main/docs/modular-subshells.md)
and [porting guide](https://github.com/Ryoku-dev/ryostore/blob/main/docs/porting.md).
For delivery ownership see [updates.md](updates.md) and [development.md](development.md).
