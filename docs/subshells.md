# Subshells and bar styles

A **subshell** is a complete desktop bundle. An independent **bar style** is a
bar design. `shell.json` records the full bundle in `subshell` and the selected
bar in `barStyle`. A subshell preset can also choose its declared dock and
launcher. Users can replace any part without changing the other selections.
`orpheus` remains the bar fallback. Kairos remains pre-shipped with Ryoku.

Ryoku ships two subshells, **Orpheus** (`orpheus`) and **Kairos** (`kairos`).
Everything else lives in the catalogue repo
[Ryoku-dev/ryostore](https://github.com/Ryoku-dev/ryostore) and
installs from RyoStore. Complete desktops and single parts share one category
there, `subshells/<id>/`; there is no separate folder for bars. An `item.toml`
with `[shell] componentsOnly = true` brings parts and no desktop of its own, and
`standaloneBar = true` offers the item's bar on its own as well. The store's
[`subshells/registry.json`](https://github.com/Ryoku-dev/ryostore/blob/unstable-dev/subshells/registry.json)
is the current list, and `ryostore catalog --category subshells` prints it.
Runtime discovery reads the catalogue rather than a list of ids. Nacre, Obi and
Sumi are retired.

## Where items live

| What | Where |
|---|---|
| Shipped subshell | `ryoku/shell/quickshell/shell/subshells/<id>/` in this repo, installed to `/usr/share/ryoku/config/quickshell/shell/subshells/<id>/` and materialized to `~/.config/quickshell/shell/subshells/<id>/` |
| Installed store item (packed) | `$XDG_DATA_HOME/ryoku/<category>/<id>/bundle.tar.gz` |
| Receipt | `$XDG_STATE_HOME/ryoku/store/<category>/<id>.json` |
| Unpacked while in use | `$XDG_STATE_HOME/ryoku/store/unpacked/<category>/<id>/<digest>/` |
| QML module links while in use | `$XDG_STATE_HOME/ryoku/store/qml/<module>` |
| Shells index | `$XDG_STATE_HOME/ryoku/store/shells.json` |

A shipped subshell has the same layout as a catalogue item: `item.toml`,
`README.md`, `LICENSE` and `qml/` with the entry `qml/Scene.qml`.

## From repo folder to Loader

1. **Repo folder.** A catalogue item is one folder with `item.toml` and `qml/`.
   The catalogue's `tools/build.py` writes its `manifest.json` and a row in the
   category's `registry.json`.
2. **Packed bundle.** `ryostore install <category> <id>` fetches the files the
   manifest lists, checks each hash, stores them as `bundle.tar.gz` and writes
   the receipt. Nothing is unpacked or loaded.
   `--part <key>` (repeatable) fetches only that part and the item's core:
   `bar`, `desktop` (every file) or `<kind>/<rowId>`, such as
   `desktopWidgets/tansu-widgets`. The catalogue build computes each part's
   files from its entry's imports plus the item's declared `include`,
   `barInclude` and `shared` globs (`manifest.parts`). A part added later
   reuses the files already installed; `ryostore remove <category> <id> --part
   <key>` keeps whatever another installed part still needs. The receipt
   records the installed parts, updates refetch only those, and the index
   lists only their contributions and entries. The Hub's part shelves, the
   Desktop & dock widget-set shelf and the Stage editor's "From RyoStore"
   group all install a single part; picking a split item's bar or full
   desktop installs that part first.
3. **Unpacked folder.** When a selection names the item, `ryostore internal
   shells-sync` verifies the bundle, unpacks it under `unpacked/` and links each
   `[shell] modules` root into `store/qml/`.
4. **shells.json.** The same sync writes the index: the `kinds` table from
   `components.json`, every shipped subshell and every installed item, with
   `entry`, `inUse`, `prepared`, `owns`, `ownsSetting`, `settings`,
   contributions keyed by kind, lifecycle and runtime scripts, and
   `activeOwns`.
5. **Loader.** The `Shells` singleton (`shell/services/Shells.qml`) reads
   `shells.json`. `modules/bar/Frame.qml` loads `Shells.activeEntry` once per
   monitor, or once on the primary output when the item says
   `frameHost = "primary"`, and hands it the screen as `modelData`.
   Contributions load the same way through `Shells.contributions(kind)`.
   For modular subshells, the index's `entry` points to `shell.barEntry` and its
   `subshellEntry` points to the full bundle's `shell.entry`.
   `modules/subshell/Host.qml` loads only the latter's extras while `subshell`
   is selected. Swapping the bar therefore preserves the full bundle's widgets.

Shipped Orpheus and Kairos skip steps 1 to 3. Their paths in `shells.json` are
relative to the shell config root. When `shells.json` is missing or unreadable,
`Shells` falls back to a built-in record of both, so the shell always boots.

An item that is installed but still packed reads as pending: the current Scene
stays up until the sync has prepared it. A Scene that fails to load is retried
ten times, 800 ms apart, then marked broken, and Orpheus draws until `barStyle`
changes.

## Switching

- Ryoku Settings > Desktop > **Subshells** (`ryoku-shell hub open subshells`)
  applies a full bundle with `ryoku-shell shells apply <id>`. It records the
  subshell identity, selects its bar and applies its default preset. The same
  page lists every `preset` an installed item brings, to apply on its own.
- `ryoku-shell shells apply <id> <preset>` applies one of those presets whole,
  as its card's Apply does: the parts and settings it names, any part that is
  not installed yet (through `shells-require`), then its `system` block, which
  keeps your own look first. Only `<id>-default` also records the subshell; an
  unknown item or preset changes nothing.
- Appearance > **Bar** chooses the bar. Its gallery includes bar styles,
  shipped designs and subshells that opt into `standaloneBar` after their bar
  has been separated and tested.
- RyoStore's **APPLY** applies a subshell preset or selects a bar according to
  the item's category. `ryoku-shell barstyle <id>` changes only the bar.
- Every other part is its own component kind, listed once in the shell's
  `components.json`: clipboard, wallpaper picker, cheatsheet, overview, power
  menu, OSD, notification card, control menu, recording island, polkit prompt
  and lock screen. Each row names the key that holds the selection, usually
  `shell.json` `designs.<kind>`. A contribution id there selects that
  contribution; an empty value or the row's `builtin` value selects Ryoku's
  own.
- Settings lists every kind, read from the `kinds` table in `shells.json`, so a
  new kind or item needs no Settings change. A kind whose `hubPage` names a
  Settings page gets a shelf there (Dock, App launcher, Notifications & pop-ups,
  Quick settings, Clipboard, Lock screen); every other kind gets a section on
  Desktop > **Desktop parts**. Each shelf shows the kind's parts from every
  installed or catalogued item. **Use** writes the kind's selection key,
  **Install** installs the owning item, and **Use Ryoku's own** writes the
  kind's `builtin`. The flat store designs for `designs.osd`,
  `designs.notification` and `designs.sidebar` stay in their galleries beside
  it. `settings` contributions open on Desktop > **Subshell settings**.

`Shells.selected(kind)` returns the selected contribution (`item`, `id`,
`name`, `entry`, `options`, `family`) once it is installed and prepared, and
`null` otherwise. While the selection is pending it asks for a sync. Each
kind's host wraps `modules/components/ComponentHost.qml`. The host loads that
entry with the kind's properties and draws Ryoku's own while nothing is
selected, while the selection is pending, and when the entry fails to load.
For a controller kind it forwards `shown`, `show(mon)`, `hide()` and
`toggle(mon)`. A selection changed while the controller is open closes the old
one and opens the new one in its place.

`ryoku-shell shells sync` asks the daemon to run `ryostore internal
shells-sync`. The daemon also runs it at startup and whenever `subshell`,
`barStyle`, `dock.design` or any `designs` key changes. `ryoku-shell shells commit` restarts the shell under the
reload cover when the active item or the set of items in use differs from what
the running shell started with, then runs `ryostore internal shells-sync
--prune`.

`ryostore internal shells-require [--install] [--fallback] [--json]` lists
selections that name an item or part that is neither shipped nor installed,
the bar and subshell first, then each kind in `components.json` order.
`--install` installs the ones the catalogue offers and `--fallback` moves the
rest to safe defaults (`barStyle` to `orpheus`, missing `subshell` to empty,
each part to its kind's `builtin`). A part whose item the catalogue still
lists but has paused keeps its selection instead. The JSON marks it
`paused: true` under `missing` and lists it under `kept`. Ryoku's own part
draws meanwhile, a later run installs the item once it is unpaused, and
`ryoku doctor` notes it rather than reporting a problem.
Removing a subshell clears its bundle selection and selected contributions,
preserving parts chosen from other packages. `ryoku doctor` runs it as the
"selected shells and parts are installed" check, and in fix mode runs
`--install --fallback` and then `ryoku-shell shells commit`. Doctor also moves
the old `qsbar.audioBoost` key to `audio.boost`, and a `barStyle` that is
missing or names a retired style to `orpheus`. Removing the worn item in
RyoStore falls back to `orpheus` too.

## Preview media

The complete bundle uses top-level `screenshots` in `item.toml`. Its independent
bar uses `shell.barScreenshots`; each dock and launcher contribution can declare
its own `screenshots`. These are image paths under `screenshots/`, separate from
the launcher's interactive QML `preview`. The catalogue resolves the component
groups into media-only `previews`; viewing them never prepares or runs item code.
Hub opens thumbnails in a shared modal with a fitted view or a pannable 100%
view. RyoStore adds group tabs to its image lightbox. The store's
`docs/modular-subshells.md` and `docs/showcases.md` cover authoring and capture.

The Dock and App launcher pages discover each contribution separately, with
its own images and search text. Installing a contribution downloads its owning
package; using it changes only the selected dock or launcher. Applying the
complete subshell is a separate action. Opening Hub refreshes catalogue data;
it does not download and run every item's QML.

## Optional dock settings

A dock contribution can declare `options = "qml/dock/settings/Options.qml"`.
The entry receives a `page` string and emits `pageRequested(string)` for nested
pages. Ryoku's editor loads this entry from the selected prepared contribution;
the design owns its pages and helpers. Shared placement and size controls stay
in Ryoku. Imi's `ii` dock implementation is Store-owned; its existing contribution
id and `dock.ii` settings are preserved.

## The resource rule

Nothing of an item runs unless it is in use: its bar, modular full subshell or
one of its contributions is selected. No Ryoku file imports item code, not even
Orpheus or Kairos; items load only through Loaders whose source comes from
`shells.json`. Installed store items stay packed until they are in use. After a
committed switch the shell restarts, so the previous item's singletons, timers
and processes are gone, and the prune removes unpacked folders and module links
that are no longer in use.

The Keep Awake setting belongs to the shell. Read `Toggles.keepAwake` and
call `Toggles.toggleCaffeine()` from `shell.services`. A shortcut can run
`ryoku-shell ipc call keep-awake toggle` to switch the same setting.

## Surfaces an item owns

`[shell] owns` lists Ryoku surfaces the item draws itself while it is active.
Ryoku turns its own version off for that time:

| Value | Ryoku keeps off |
|---|---|
| `notifications` | its notification banners |
| `notificationSound` | its notification sound |
| `osd` | its volume and brightness OSD |
| `polkit` | its polkit island |
| `dock` | its dock surfaces and dock menus |
| `widgets` | its desktop widgets and deck frost |
| `cheatsheet` | its shortcuts sheet |
| `windowClose` | its close keybind handling; the item answers IPC target `closeConfirm`, function `trigger` |
| `recording` | its floating recording island; the item shows the capture state itself (`Recorder` in `shell.services` holds the phase, the recorded length and the target) |

`[shell.ownsSetting]` maps an owned surface to a dotted `shell.json` key. The
ownership lapses while that key is `false`, so the item's own settings can hand
a surface back to Ryoku. A key may govern a surface declared in either `owns`
(bar) or `subshellOwns` (full extras):

```toml
[shell.ownsSetting]
notifications = "python.general.notifications"
```

A component kind whose `components.json` row names one of these surfaces in
`owns` takes that surface too while one of its contributions is selected and
prepared. Ryoku's host for the kind still runs the selected entry: hosts check
`Shells.selected(kind)` before they check `Shells.owns()`.

`Shells.owns(surface)` is the one check the shell makes. Compositor binds read
only `activeOwns` from `shells.json`. An item that owns `widgets` may give
Ryoku one desktop canvas through `Shells.desktopCanvas`, which the Desktop hosts
below windows on that output.

Desktop-wide shortcuts stay Ryoku's under every item and every mix of parts:
- Super+Space opens the launcher chosen on Ryoku Settings > Appearance > App launcher.
- Super+V opens clipboard history.
- Super+comma opens Ryoku Settings. It runs `ryoku-shell hub open` on every compositor. It can be rebound but never switched off, and no component kind can take it. `ryoku-shell settings` is answered in Go, by the daemon or, with the daemon down, by the client itself, and never through the shell's QML, so a hung shell cannot keep Settings closed.
- Super+Tab runs `ryoku-shell overview`. That toggles the selected overview component, else the compositor's own overview where it has one, else Ryoku's.
- Super+W runs `ryogami wallpaper ui`, which hands over to `ryoku-shell wallpaper-picker` while `designs.wallpaperPicker` is set.
- Super+K opens the cheatsheet.
- Super+Escape opens quick settings.
- `ryoku-shell power` opens the power menu.
- Alt+Space opens Quick Ask.

## Contributions

An item can provide parts Ryoku uses while it is installed, even when another
item is active. Selecting one puts the item in use.

RyoStore reads `components.json` from the shell config root, the way it reads
the launcher catalogue, and has no list of kinds of its own. An item declares
a part as `[[provides.<kind>]]` with `id`, `name` and `entry`, plus optional
`description`, `preview`, `screenshots`, `options` and `requiresRuntime`; a
kind the table does not list rejects the item. A new row therefore needs no
RyoStore change for items to declare the kind and for the sync, the in-use
rule, `shells-require` and removal to handle it. `activeOwns` adds the `owns`
surface of every kind whose selected part is prepared.

- `[[provides.dock]]`, selected by `shell.json` `dock.design`.
- `[[provides.launcher]]`, selected by `launcher.json` `variant`. Orpheus ships
  the default launcher this way, and Kairos its island launcher. A launcher
  that wants Ryoku Settings controls (hidden apps, favourites, sections and so
  on) puts a `settings.json` beside its entry file, in the format store
  launchers use (`docs/launcher.md`, Store launchers). Settings reads it as
  data, resolving a shipped item's path under the shell config root and a store
  item's under its unpacked folder; without one it offers no controls for that
  launcher. `item.toml` takes no extra keys for this, so the item stays valid
  for an older RyoStore.
- `[[provides.desktopWidgets]]`, a roster of widget faces placed with Ryoku's
  desktop widget keys in `widgets.json`. A set is in use while one of its
  widgets is on, and `ryostore internal shells-require` installs its item when a
  widget of the set is on and the item is missing. Each record's `prefix` is the
  key stem (`<prefix>Enabled`, `<prefix>X` and so on); prefixes are unique
  across the catalogue. A widget's options page is `<Prefix>Options.qml` in the
  row's `options` folder, else the set's shared `Options.qml`; the inspector
  hands it `widget` (the prefix), `faceId` (the record id) and `config`. A page
  may set `openFirst` to open on its own settings and `preferredWidth` to widen
  the inspector. Records of kind `canvas` keep their own colours, so the
  inspector hides its ink rows for them. The ii widget faces ship this way from
  the ii-p3drovfx item, with the `ii` prefix their `widgets.json` keys always
  had.
- Data kinds (`preset`, `colorscheme`, `settings`) name a `file` under `data/`
  instead of an `entry`. The manifest and `shells.json` carry its content
  inline as `data`, so nothing is read from a packed item. Applying a complete
  subshell applies its `<id>-default` preset: `components` chooses a part per
  kind and `settings` writes dotted `shell.json` keys other than palette,
  light/dark, design and selection keys. An item without one falls back to
  `[shell.preset]`. Installing an item copies each `colorscheme` into the theme
  library (`$XDG_DATA_HOME/ryoku/themes/<id>`); removing it deletes them.
- A preset may also carry a `system` block, the rest of an upstream theme:
  `windows` (gaps, rounding, border size and colours, shadow, blur), `fonts`,
  `mode` (`dark`, `light`, `oled`, which is dark), `colorscheme` (one of the
  same item's) and `wallpaper` (a file of the item). An unknown key refuses the
  whole preset. Window colours are palette roles or `#rrggbb`. Applying it first
  keeps the values it replaces in `$XDG_STATE_HOME/ryoku/store/look-restore.json`
  (a later theme keeps that first copy), then writes through Ryoku's own
  writers: `ryoku-hub desktop save` for windows, `shell.json` for fonts and the
  scheme, ryogami for light/dark and the wallpaper. A window key the compositor
  cannot express and a font that is not installed are left as they were.
  `shells.json` lists each preset's `systemParts`, a top-level `lookRestore`,
  and `lookApplied` (`item`, `category`, `preset`), the theme applied last while
  the saved look is kept. `ryostore internal look-apply <item> <preset>` applies one
  preset's system block, and `ryostore internal look-restore` puts the saved
  look back and deletes the file.
- An item can bring the fonts its themes use, as `[[fonts]]` tables in
  `item.toml` (`family`, `files`, `license`, optional `licenseFile`; files are
  `.ttf` or `.otf` paths inside the item). Installing the item installs no font.
  When you apply a theme that names a font your system doesn't have and the
  item brings it, Ryoku copies that family into
  `~/.local/share/fonts/ryostore/<item>/` (under `$XDG_DATA_HOME` when set),
  refreshes the font cache for that folder, checks the font is found and then
  uses it. Fonts you already have are left alone. If `fc-cache` is missing the
  copy still happens and you get a note. A font whose files came with a part
  you didn't install is skipped with a note. Updating the item refreshes the
  copied files, removing the item (or the part that carried them) removes them,
  and "Restore my previous look" puts your own font back but keeps the
  installed ones.

The Bar page's **Parts it brings** section lists them. Its rows open the
the Dock or Widgets editor, or Ryoku Settings > Appearance > App launcher.

### Surface contributions

The surface kinds below are selected by a `shell.json` `designs.<kind>` key
holding the contribution id. The shell resolves each one in this order: the
selected contribution, once `Shells.selected(kind)` reports it installed and
prepared; then a flat store design of the same id (`designs.osd`,
`designs.notification` and `designs.sidebar` only); then Ryoku's own. Ryoku's
own version shows while a selection is still being prepared and when its entry
fails to load.

A selection makes `Shells.owns()` true for the surface the kind names, which
is the same switch `[shell] owns` uses, so Ryoku stops drawing its own copy.
Ryoku still hosts the selected entry and keeps the data side: the notification
server, the OSD feed, the polkit agent and the Recorder. The entry only draws.

#### `osd`

Selected by `designs.osd`; owns `osd`. The entry is loaded in Ryoku's OSD
window on each output, once per readout (volume, mic, brightness). It takes the
flat store OSD properties: `kind`, `screen`, `us`, `shown`, `value`,
`maxValue`, `muted`, `icon`, `iconSource` and `label`, kept bound while it runs.
It may expose `placement` (`top`, `bottom`, `left`, `right` or `center`) and
`reveal` (0 to 1, the window stays mapped while it is above 0), and it sizes
the window through its implicit size. The keyboard-layout readout stays
Ryoku's.

#### `notification`

Selected by `designs.notification`; owns `notifications`. The entry is one
banner card. Ryoku keeps the server and the column and creates one card per
popup with `notification`, `us`, `lifespanMs`, `position` and `showImages`;
the column follows the card's `implicitHeight`.

#### `sidebar`

Selected by `designs.sidebar`, the Super+Escape control menu. Ryoku keeps the
route, the click-away surface and the panel window. The entry gets `screen`,
`us`, `active`, `availableWidth` and `availableHeight`, may expose `placement`
(`top-left`, `top-center`, `top-right`, `left`, `right` or `center`), and
emits `closeRequested` to close.

#### `recording`

Selected by `designs.recording`; owns `recording`. The entry is loaded on the
output being recorded while a capture runs or counts down, and for a short
while after so it can play its exit. It gets `screen`, creates its own window
and reads `Recorder` in `shell.services` for the phase, the recorded length,
`stop()` and `togglePause()`. It hides itself once `Recorder.anyActive` and
`Recorder.countingDown` are both false.

#### `polkit`

Selected by `designs.polkit`; owns `polkit`. The entry is loaded while the
daemon has a prompt open and takes no properties. It creates its own window,
reads `Polkit` in `shell.services` (`prompt`, `busy` and the `refreshed`
signal after a wrong answer) and answers with `Polkit.submit(password)` or
`Polkit.cancel()`.

### Controller contributions

The controller kinds below are selected by a `shell.json` `designs.<kind>` key
holding the contribution id, and resolve the same way: the selected
contribution once `Shells.selected(kind)` reports it installed and prepared,
else Ryoku's own. The entry follows the launcher's controller contract: its root
exposes `shown`, `show(mon)`, `hide()`, `toggle(mon)` and `stateDump()`,
creates its own windows, and hides itself on its own dismiss. Ryoku's
`ComponentHost` (`modules/components/`) loads it and drives it from the route.
The entry reads its data from Ryoku's services and daemon topics; it never
probes the system itself.

#### `clipboard`

Selected by `designs.clipboard`, the Super+V clipboard (route `clipboard`).
`modules/clipboard/ClipboardSurface.qml` hosts it on the monitor whose
`clipboardOpen` flag is set: it is built on the first open and dropped after
the close, like Ryoku's own `ClipboardPanel.qml`. The entry is shown on that
monitor while the flag is set, and its own dismiss clears the flag. It reads the
history from `Clipboard` in `shell.services` (the daemon `clipboard` topic).

#### `overview`

Selected by `designs.overview`, Super+Tab (route `overview`).
`modules/overview/OverviewSurface.qml` hosts it the same way, on the monitor's
`overviewOpen` flag. A selection replaces both of Ryoku's overviews: the
compositor's own and the shell's `OverviewPanel.qml`, which only runs where the
compositor has none. The entry reads workspaces and windows from `Wm`.

#### `powerMenu`

Selected by `designs.powerMenu`, `ryoku-shell power` (route `power`).
`modules/power/PowerMenuHost.qml` is made once by the shell. Ryoku's own
`PowerMenu.qml` offers Lock, Log out, Suspend, Reboot and Power off: Lock and
Suspend run at once through `SessionActions.run`, the other three ask first
through the shell's confirmation dialog (`ShellState.askSessionAction`). An
entry does the same: `SessionActions.run("lock" | "suspend")`, and
`ShellState.askSessionAction("logout" | "reboot" | "shutdown", mon)`.

#### `wallpaperPicker`

Selected by `designs.wallpaperPicker`, Super+W (route `wallpaper-picker`).
Super+W still runs `ryogami wallpaper ui`; while a picker is selected, Ryogami
hands the toggle to `ryoku-shell wallpaper-picker`. Ryoku's own picker is
Ryogami's, so `modules/wallpaper/WallpaperPickerHost.qml` holds no QML for it:
with nothing loaded it runs `ryogami wallpaper ui builtin`, which opens
Ryogami's picker without the hand-off, so a selection still being prepared
cannot bounce between the two. The entry never draws a wallpaper. It applies
one through `WallpaperApply` in `shell.services`: `apply(path, output)`,
`preview(path, output)` and `clearPreview()`, with an absolute path and an empty
output for every output.

#### `cheatsheet`

Selected by `designs.cheatsheet`, Super+K (route `cheatsheet`); owns
`cheatsheet`. `modules/kit/CheatsheetHost.qml` is made once by the shell. With
nothing loaded it toggles Kit, unless the active bar style owns the cheatsheet
and answers the bind itself.

## Lifecycle and runtime

Scripts live in the item's `bin/` and run as the user, with `RYOKU_ITEM_DIR`
(the unpacked folder) and `RYOKU_ITEM_ID` set.

- `[lifecycle]`: the daemon runs the old item's `deactivate`, then the new
  item's `activate`, when the active item changes, and the active item's
  `palette` after a wallpaper palette regeneration, with the palette JSON path as
  its argument. An item in use for a part that sets `requiresRuntime = true`
  gets `activate` and `deactivate` the same way while that part is selected.
- `[runtime]`: for an item that runs as its own process. While it is active the
  daemon runs `check`; on exit 0 it runs `install` once when needed, then
  supervises `start` and falls back when it keeps failing.

An item in use for a part that sets `requiresRuntime = true` also gets these
while that part is selected. Its `start` runs beside the shell in its own
process group, with `RYOKU_RUNTIME_MANAGED=1`, and the daemon restarts it after
an exit. After five quick exits in a row it gives up and logs why. The output
goes to `$XDG_STATE_HOME/ryoku/surfaces/runtime-<id>.log`. Its `[shell.env]`
joins the shell's environment, and the active item's value wins a key both
set. A change to that env restarts the shell on the next commit.

### Colours for the apps

A subshell with a palette of its own can dress the apps in it, over the desktop's:
write `$XDG_CACHE_HOME/ryoku/apps-palette.json`, whole and by rename.

```json
{ "subshell": "my-shell", "colors": { "primary": "#33ff66", "surface": "#001100", "color1": "#ff5555" } }
```

The names are the ones the app templates read: Material roles in snake case and
`color0` to `color15` for terminals. What is left out keeps the desktop's colour,
except that a terminal's background and text follow the roles, and anything but
`#rrggbb` is dropped. Folder icons take `primary`, window borders `primary` and
`background`. The daemon repaints when the file changes, and lays it over only
while `subshell` is the one selected, so nothing has to be undone on the way out.
The shell's own `colors.json`, and Ryoku's apps that read it, keep the desktop's
palette. Give the person a switch for it.

No daemon code names an item id. Nomarchy's command links are such a script
inside its item; `subshells/nomarchy/README.md` in the catalogue repo covers how
they work and how they are updated from upstream.

## Settings

Item settings data stays in `Config.qml` namespaces (`orpheus`, `kairos`,
`qsbar`, `python`, `inir`); they hold data only. **Reset to defaults** on
Subshell settings clears only what is the item's own: its
`subshells/<item>/settings.json`, the part of `shell.json` named after its id
(`kairos`, or `inir.iris` through `ownsSetting`) and the keys its settings rows
write. `[shell.settings]` tells Ryoku
Settings how to open an item's own settings:

- `ipc`, `call`, `args`: on the Bar page the card of the item in use has a
  **Settings** action, which runs `ryoku-shell ipc call <ipc> <call> <args...>`.
  Inactive items are not loaded and their IPC targets do not exist, so the
  action shows only on the item in use.
- `hubEditor`: an empty compatibility field. The retired frame-rails, Nacre and
  Obi editors have been removed. New items keep their settings UI inside their
  package and expose it through the IPC fields above.

`ryoku-shell bar ...` is gone. QS Bar's settings API is its own IPC target
`qsbar`, present only while QS Bar is active; its README in the catalogue lists
the calls. `ryoku-shell dock show|hide|edge|autohide|pin|unpin|list` stays: it
edits Ryoku's universal dock.

## Orpheus

Orpheus hangs from the top edge as drops drawn by `Ryoku.Blobs`: a left drop, a
right drop, and the voice in the middle. Every drop moves with the music. Its
lower edge rises on the beat and settles on the chosen feel, traced in ink where
sound lifts it, then lies flat and still in silence. The Sound page's Gain slider
sets how much it reacts. The `islands` span keeps the three drops apart with the
side drops tucked into the screen corners, `fused` joins them into one centred
body, and `full` runs edge to edge; switching spans morphs the drops into place.
The `liquid` form melts every drop into the top edge and swells the voice like a
drop; the `square` form keeps crisp corners and hangs a row of level blocks
under the voice instead. Anything that reaches a side edge melts into it the way
every drop melts into the top. The body is the frame's paper; inside it the bar,
its pages, and its settings use Ryoku's own controls (hairlines, a hair of
rounding, a bone plate for whatever is on or chosen). All text and numbers
follow the global font.

An automatic weather location follows the physical network and is checked
again on resume or Refresh. A saved city or coordinate always wins.

The voice shows the time, date, and weather at rest. It turns into the current
track while music plays and into the newest notification for a few seconds when
one arrives. While it is busy the time moves into a small bubble beside it.
Click the voice to open the page it shows (Today, the player, or
notifications), scroll over it to step through those pages (and the recording
page while a capture runs), middle-click to play or pause, and right-click to
open Controls.

Orpheus owns Ryoku's `recording` surface, so Ryoku's floating recording pill
stays away while it is active. A capture gets one small drop in the bar band on
the bar of each output it covers: off the island's right end in `fused`, beside
the voice's right side in `islands`, and at the start of the right lane in
`full` or wherever a separate drop would not fit. It is always this drop, never
the voice's face, so nothing else in the bar moves or resizes when a capture
starts or its time ticks, and the fused island stays centred without it. It
reads [mark][time][audio]: the mark is an emptying ring with the count while
arming, a hollow ring while starting, a steady solid dot while recording, two
ink bars while paused, a sweeping arc while saving, then a check for 2.4 s or
an alert `!` for 4 s with the reason in its hint. The time is the recorded
length, pauses left out, in a slot sized for `00:00` from the start, and the
speaker and microphone glyphs show the sources being recorded (a lost half of a
mix stays, faint). Phase changes morph in under 200 ms, changed digits other
than the last roll in, and nothing animates while a recording just runs, so the
bar draws about once a second. Click the drop to open the recording page (the
state and target, the time, both audio sources, Pause or Resume, and a held
Stop; while arming the count and Cancel), right-click it to stop at once or
cancel the countdown. With auto-hide on, the drop stays docked under the top
edge while the rest of the bar is hidden, so a capture is always findable
without bringing the whole bar into the video. The Bar page's **Show recording
in the bar** switch (`orpheus.recordingInBar`) hands the surface back to Ryoku:
off shows Ryoku's pill and no mark in Orpheus.

Pages grow out of the bar and stay joined to the drop they came from; a page
that reaches a side edge melts into it. Click anywhere outside one, over a
window or the desktop, or press Escape to close it.
Today is a month calendar with events, holidays, and the day's weather. Controls
holds Wi-Fi, Bluetooth, quick toggles, volume and brightness with their own
pages, power profiles, and hold-to-activate session actions. The other pages
cover media, weather, notifications grouped by app, tray menus, power, system,
and session. Right-click empty bar space to open Controls.

Rail, Kairos and Orpheus share tray controls. Left-click brings the app's
last-used window forward, or the first one listed where the window manager keeps
no focus history. If the app already has focus or has no window, it gets the
click and can open, hide, or toggle its window. For menu-only icons, left-click
opens the menu instead. Right-click requests the menu.
Middle-click and scrolling in either direction go to the app, which decides
what they do. Hover over an icon to read its description.

Orpheus also provides the default launcher (`[[provides.launcher]]` id
`orpheus`, in `qml/launcher/`). With Orpheus as the bar, Super+Space pours it out
of the voice as a card welded to the centre drop; under another bar it hangs
from the top edge on its own. `docs/launcher.md` describes it.

Left-click the 力 logo to open settings, and right-click it to open the
launcher. The **Settings** action on its card in Ryoku Settings > Appearance > Bar opens them too, and
`ryoku-shell ipc call orpheus settings <page|close>` does the same from a
keybind or script; pass `""` to open the default Bar page. The settings pages
are Bar, Layout, Modules, Sound, and About. A choice applies at once and is
written through the shell daemon; the foot of the
settings rail reads Saved, Saving, or Not saved, and hovering Not saved shows
why. On Layout, drag a module between the left, centre, and right lanes, or into
Not shown to remove it; click a hidden module to add it back, or right-click a
placed one to remove it. The logo and the voice stay put. The modules are logo;
workspaces as dots, numbers, kanji, Greek, dashes, or app icons; window title;
voice; media; weather; system monitor; keyboard layout; microphone activity;
coding-agent limits; a paired phone; VPN (Tailscale, with its exit
node picker, LAN access and run-as-exit-node switches, and NetworkManager VPN
and WireGuard profiles, each with its own switch in the VPN card, which also
shows the public IP; Ryoku Settings > Connections > VPN installs Tailscale and
signs in); updates; tray; notifications; controls; battery; clock; shortcuts for the
launcher, Ask, overview, clipboard, screenshot, wallpaper, and Ryoku Settings; the
dock's pinned apps; and power. Auto-hide can be `off`, `smart`, or `always`; smart hides the bar while
the current workspace has windows, and touching the top edge brings it back. AI
usage, Phone, VPN and Apps are available in the Layout editor but stay out of the
default layout.

Apps shows the dock's pins (`dock.pinned`), so pinning on the Modules page, in
the Stage Editor or with `ryoku-shell dock pin` changes one list, and the dock
can stay off. The Modules page's Apps card offers the pinned and running apps,
and its search pins any installed app. Each output's bar looks only at the workspace that output shows:
a short mark under an icon means the app has a window there, longer and in the
accent colour for the focused window, and a click focuses that window or cycles
the app's windows there. With none there, a click finds the app on another
workspace or launches it. A middle click opens a new window, a right click
opens the dock's app menu (open, unpin, close) below the bar, and dragging an
icon along the bar reorders the pins. With the dock design set to `none`,
which draws no menu, a right click opens the Modules page instead. It adds no `orpheus` key.
When shown, AI usage marks a pace trend beside the five-hour total and lists
five-hour and weekly pace details in its tooltip when reset times are available.

Its settings use the `orpheus` namespace in `shell.json`:

| key | values | default | purpose |
|---|---|---|---|
| `span` | `islands`, `fused`, or `full` | `islands` | Keep the drops apart, join them, or run edge to edge. An old `fit` reads as `fused`. |
| `form` | `liquid` or `square` | `liquid` | Melt the drops into the edge with a smooth wave, or keep crisp corners with a block wave and square workspace marks. |
| `scale` | `0.85` to `1.3` | `1.0` | Scale the bar. |
| `opacity` | `0.6` to `1.0` | `0.94` | Set the body's opacity at rest; an open page is always solid. |
| `rim` | boolean | `true` | Draw a faint rim along the bar's edge. |
| `autoHide` | `off`, `smart`, or `always` | `off` | Set when the bar hides. |
| `hoverOpen` | boolean | `false` | Open a page after a short hover. |
| `hoverSwitch` | boolean | `true` | Switch pages on hover while one is open. |
| `layout` | `{left:[ids], center:[ids], right:[ids]}` | `{left:["logo","workspaces"], center:["voice"], right:["tray","controls","battery"]}` | Arrange modules in three lanes. A layout saved before the voice existed drops media, weather, and clock and puts the voice in the centre. |
| `gain` | `0` to `3` | `1` | Set how much the edge reacts to sound; `0` keeps it still. An old `reaction` of lively, calm or still reads as 1, 0.55 or 0. |
| `depth` | `8` to `40` | `22` | Set how far sound can pull the lower edge, in pixels. |
| `mirror` | boolean | `true` | Mirror the spectrum around the centre. |
| `feel` | `fluid` or `tight` | `fluid` | Set the wave spring and damping. |
| `workspaceStyle` | `dots`, `numbers`, `kanji`, `greek`, `dashes`, or `icons` | `dots` | Choose the workspace marks. Number, kanji and Greek marks share one size large enough for the widest label, and the corner follows the desktop style. |
| `workspaceShowEmpty` | boolean | `true` | Include empty workspaces. Where workspaces are numbered, gaps fill in and one free slot follows the last used unless `workspaceSpare` is off. |
| `workspaceSpare` | boolean | `true` | With `workspaceShowEmpty` on, add one free slot after the last used workspace. Off ends the strip at the last workspace that exists. |
| `workspaceCarousel` | boolean | `false` | Keep the first and last workspace fixed and slide the workspaces between them once the strip is wider than `workspaceCarouselWidth`. |
| `workspaceCarouselWidth` | `96` to `720` | `240` | Maximum width of the strip, in pixels, while the carousel is on. The window holds at least three marks. |
| `showDate` | boolean | `true` | Show the date under the idle time. |
| `seconds` | boolean | `false` | Show seconds in the idle time. |
| `voiceWeather` | boolean | `true` | Show the weather beside the idle time. |
| `clock12h` | global `TimeFormat` preference | global `TimeFormat` setting | Use the shared 12 or 24-hour format. |
| `mediaWidth` | `120` to `320` | `220` | Set the track title's maximum width. |
| `coverSpin` | boolean | `true` | Spin the artwork while media plays. |
| `wavy` | boolean | `true` | Draw a wavy media progress line. |
| `spectrum` | boolean | `true` | Show the spectrum on the media page. |
| `windowWidth` | `120` to `420` | `240` | Set the window title width. |
| `sysmonItems` | subset of `cpu`, `mem`, `temp`, `gpu`, `net` | `["cpu","mem","temp"]` | Choose bar readings. The system card uses the height below the bar and shows temperature and usage history for each GPU, side by side on hybrid systems. |
| `actions` | subset of `launcher`, `ask`, `overview`, `clipboard`, `capture`, `wallpaper`, `hub`, `quicksettings` | `["launcher","capture","clipboard"]` | Choose shortcut actions. |
| `logoAction` | `settings`, `launcher`, `ask`, `overview`, `clipboard`, `capture`, `wallpaper`, `hub`, or `quicksettings` | `settings` | Choose what a click on the logo opens. Right-click opens Orpheus settings, or the launcher when the logo opens settings. |
| `trayCollapse` | boolean | `false` | Keep tray icons inside the tray card and show a host control on the bar. Right-clicking an icon then offers Pin to bar and Open menu; with it off, right-click opens the app's menu. |
| `trayPinned` | list of StatusNotifier item ids | `[]` | With `trayCollapse`, pin chosen tray apps next to the host control. Pins follow the app id rather than its D-Bus connection name; Electron apps, which all report `chrome_status_icon_N`, also carry their tooltip title. |
| `trayLimit` | `0` to `12` | `6` | When `trayCollapse` is off, set how many icons stay on the bar before overflow. `0` keeps every icon in the tray card. |
| `statusItems` | subset of `wifi`, `bluetooth`, `volume`, `mic` | all four | Choose the icons in the Controls module. |
| `aiTools` | subset of `claude`, `codex`, `opencode` | all three | Choose which coding agents the AI usage module counts. Modules page, AI usage. An empty list hides the module. |
| `aiAlertAt` | `50` to `100` | `80` | Share of a window at which the AI usage icon turns to the alert colour. |
| `recordingInBar` | boolean | `true` | Show a screen recording as Orpheus's bar drop. Off hands the `recording` surface back to Ryoku's floating pill. |

The name is Orpheus, the musician of Greek myth whose lyre moved rivers and
stones. Made by neur0map.

## Kairos

Kairos is a single island at the top centre that carries the clock, drawn in
Android 17's Material 3 Expressive language on its own kit
(`subshells/kairos/qml/kit/`: tokens, tiles, the thick slider, wavy progress,
segmented lists, switches, buttons). Motion runs on every rendered frame,
whatever the screen's refresh rate: the island's big morphs (hover, shade,
music, the bubble appearing) are damped springs in `kit/SpringValue.qml`,
stepped by a `FrameAnimation`, so a hover reversed mid-way keeps its momentum;
smaller shape changes use `kit/Spring.qml`, the M3E expressive spatial curves.
Never use Qt's `SpringAnimation` here: it advances in whole 16 ms steps, so on
a 120 or 165 Hz screen it moves every second or third frame. The clock pill and
the music bubble are one `Ryoku.Blobs` liquid body: the bubble buds out of the
clock when a track starts, melts into it when they come close, jiggles as it
moves, and is absorbed back as the shade opens. Content is laid out once at its
open size and only slides or scales while the body grows, so nothing re-lays out
mid-motion.

Hovering the clock opens Android's first pull, the glance: the time slides
from the pill into a large clock with the date and battery under it, today's
weather on the right, and up to five round chips. The chips, and whether the
weather and battery show, are chosen on the shade's edit page
(`kairos.glanceTiles`, `kairos.glanceWeather`, `kairos.glanceBattery`).
A chip toggles on a click and opens its detail page in the shade on a right
click; the gear opens Kairos settings and the expand button opens the full
shade. A playing track adds a cover bubble beside the clock that grows
straight into the now-playing panel while the pointer rests on it; a click on
the panel raises the player. Super+Space grows the same island into its app
drawer when the Kairos launcher is picked (`docs/launcher.md`).

At rest the pill carries Android's status cues: a red dot while the screen
records and an accent dot for unread notifications. Kairos owns two of Ryoku's
surfaces (`owns = ["osd", "notifications"]`), each with its own switch:

| Surface | What Kairos draws | Switch |
|---|---|---|
| `osd` | Volume, microphone and brightness changes widen the resting pill into a level bar | `kairos.islandOsd` |
| `notifications` | A new notification grows the pill into a heads-up card; hover holds it, a click runs its default action, close or a swipe up puts it away | `kairos.islandNotifications` |

With a switch off, the ownership lapses and Ryoku's own OSD or banners return.
The OSD reads `shell.barkit`'s `OsdSource`, so its triggers and startup grace are
Ryoku's own.

Its settings open from either island gear, from Bar Studio's OPEN
SETTINGS, or with `ryoku-shell ipc call kairos settings`. The window is laid
out like Android's large-screen Settings: a searchable list of categories with
coloured icons and live summaries on the left, the selected page on the right.
Every page is built once with the window, which fades and scales in only after
its first frame is drawn. Every control writes the `kairos` key in `shell.json`
through the shell daemon (the sole writer) and applies live through
`Config.kairos`. Doctor drops the retired `kairos.dateWheel` and
`kairos.musicPeek` keys.

The glance's expand button (or `ryoku-shell ipc call kairos quickSettings`,
which a keybind can run) grows the island into an Android-style shade. This is
not a second window: the island's own pill morphs to the shade on the same
surface and grows to its page's height. Top to bottom it holds the
time, date and weather with the battery, Kairos settings and the power menu;
brightness and volume sliders, each with a button to its detail page; paged
tiles (four columns, three rows a page) with edit and Ryoku Settings buttons
and page dots; the media control while something plays; and the notifications
grouped by app, which swipe away. Tiles toggle on a click and open their detail page from the
chevron of a large Wi-Fi or Bluetooth tile or on a right click. The edit page
moves, resizes, removes and adds tiles; the order lives in `kairos.tiles` as
`[{id, large}]`. The power menu locks and sleeps at once and asks for a second
press before it shuts down, restarts or logs out. Detail pages: **Wi-Fi**,
**Bluetooth**, **Sound** and **Display**. It lives in
`subshells/kairos/qml/quicksettings/` and closes on a click outside it or on
Escape.

## Writing an item

The catalogue repo holds the authoring guide: its `CONTRIBUTING.md` (add or
update an item), `docs/items.md` (`item.toml` and the folder layout),
`docs/shells.md` (Scenes, platform imports, `owns`, contributions, lifecycle,
runtime, translations) and `templates/`. Items reach Ryoku's platform through
`shell.services` (import it qualified, `import shell.services as Ryoku`),
`shell.barkit`, `shell.modules.stage.frame`, `stage`, `Ryoku.Ui`,
`Ryoku.Ui.Singletons`, `Ryoku.Blobs`, `Ryoku.Bus`, `Ryoku.PluginKit` and
`Ryoku.FrameBars`, plus Qt and Quickshell modules. Window-manager state comes
only from `Wm` in `Ryoku.Ui.Singletons`, never a compositor module, so an item
runs on Hyprland and niri alike.

To change Orpheus or Kairos, edit `ryoku/shell/quickshell/shell/subshells/<id>/`
here. A new file or import inside a loaded Scene needs a shell restart
(`systemctl --user restart ryoku-shell`); property edits reload live.
