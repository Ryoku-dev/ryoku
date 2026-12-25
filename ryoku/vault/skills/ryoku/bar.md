# Bar styles, subshells and the dock

A **subshell** is a complete desktop: its bar, and as many of its own panels,
dock, launcher, widgets and settings as it brings. Each part can also be chosen on its
own, so the bar of one subshell can run beside the dock of another. In
`~/.config/ryoku/shell.json`, `subshell` names the complete desktop and
`barStyle` names the item that draws the bar, one at a time.

Ryoku ships two subshells, **Orpheus** (`orpheus`) and **Kairos** (`kairos`). A
new account starts on Orpheus, which is also the fallback whenever the selected
item cannot load. Every other one (MacShell, Caelestia, QS Bar, Shima, Python,
Nomarchy and more) is a Ryostore item the user installs when they want it. The
store keeps them all in one category, `subshells`, along with items that bring
only a part, such as a dock or a clock. New ones arrive and names change, so
read `ryostore catalog --category subshells` instead of trusting a list.
Sumi, Obi and Nacre are retired.

An installed item that is not in use stays packed as
`~/.local/share/ryoku/subshells/<id>/bundle.tar.gz` and costs nothing: no QML,
timers or processes of it run. It is unpacked only while it is the active
`subshell` or `barStyle`, or one of its parts (a dock design, a launcher, a
desktop widget set) is selected. That is also why an item's own IPC target, settings window and
widgets exist only while it is active.

## Picking one

GUI first:

- **Ryoku Settings > Desktop > Subshells** (`ryoku-shell hub open subshells`)
  changes the whole desktop: the bar and every part the subshell's own preset
  names. Its Presets apply one of an item's other looks.
- **Ryoku Settings > Appearance > Bar** (`ryoku-shell hub open bar`) changes only
  the bar and leaves the rest as it is. It lists the bars that work on their
  own; a desktop whose bar does not shows only under Subshells.
- Every other part has a page too: Dock and App launcher under Appearance,
  Desktop parts under Desktop.

The galleries show only what is on this computer. Use wears an item right away,
under the reload cover, Update refreshes one, and Light, Standard or Heavy says
what it costs to run. Get more subshells and Get more bars open Ryostore, where
new ones are installed.

Below the gallery, both pages choose which displays show the bar, open the
settings of the item in use, and list the parts it brings, each leading to the
page that chooses it.
**Ryoku Settings > Desktop > Subshell settings** holds the settings every installed
subshell brings.

From a terminal:

```bash
ryostore catalog --category subshells     # every subshell, bar and part, with its id
ryostore install subshells gokko          # fetch one (MacShell); it stays packed until used
ryoku-shell shells apply gokko            # wear the whole desktop
ryoku-shell barstyle gokko                # or only its bar
ryostore remove subshells gokko           # remove it; a selection of it falls back to Orpheus
```

An id is not always the name: MacShell is `gokko`, Shima is `iris` and Morph is
`sukunabikona`. `ryoku-shell barstyle <id>` sets `barStyle` and commits. It does
not install, so install a store item first. `ryoku-shell shells commit` applies a
selection that was already written, and
`ryoku-shell shells sync` rewrites the shells index. Orpheus and Kairos ship with
Ryoku and cannot be removed.

When a selected item is missing (a restored config, a rice that names a store
item), `ryoku doctor` installs it when the catalogue offers it and otherwise
falls back to Orpheus.

## What the active item can take over

An item may draw some of Ryoku's surfaces itself while it is active: the
notification banners, the OSD, the polkit prompt, the dock, the desktop widgets,
and the window close. The window close bind (Super+Q) asks the active item
first only when it owns that; otherwise it closes the window directly. Switch
away and Ryoku's own surfaces come back. An item can tie one of these to its own
setting, so the user can hand a surface back to Ryoku without switching.

## Orpheus

Orpheus drops on the top edge with a voice in the middle for the time, music,
notifications and recordings. Its Sound page's gain slider sets how much the bar
reacts to music. Its Bar page picks a liquid or square form; the square one
keeps crisp corners and shows sound as blocks. Left-click its 力 logo to open its
settings, where the Layout page arranges its modules by drag and drop;
right-click the logo for the launcher. Optional modules include coding-agent
limits from the shared usage caches, a paired phone shortcut into Kit, and a VPN
mark whose card switches Tailscale and NetworkManager VPN/WireGuard profiles;
none is in the default layout. Its keys live under `orpheus` in `shell.json` and
are listed in `docs/subshells.md`.

While Orpheus is active its settings window also opens with
`ryoku-shell ipc call orpheus settings ""`.

## Kairos

Kairos keeps a compact clock island at rest and grows it into music, quick
settings and its own launcher. While it is active its settings open with
`ryoku-shell ipc call kairos settings`. Its launcher is a part: pick it on Ryoku
Settings > Appearance > App launcher (`ryoku-shell hub open launcher`).

## QS Bar

QS Bar (`qsbar`) is a store item (`ryostore install subshells qsbar`). While
it is active its layout is data in `shell.json` under `qsbar.layout` (ordered id
lists for left, center and right), it carries **QS Bar Settings** (the bar's
launcher mark opens it), and it answers on its own IPC target `qsbar`. Nothing of
this exists while another item is active, and there is no `ryoku-shell bar`
command any more.

```
ryoku-shell ipc call qsbar list | catalog | layout
ryoku-shell ipc call qsbar move <id> <left|center|right> <placement>
ryoku-shell ipc call qsbar show <id> | hide <id> | set <id> <key> <value>
ryoku-shell ipc call qsbar position top|bottom | form full|fit|dock|notch|islands | defaults
ryoku-shell ipc call qsbar settings <route>
```

Pass every argument. A placement is `""` (the end), a 0-based index,
`before:<id>` or `after:<id>`. `settings ""` opens QS Bar Settings, a route
(`bars`, `identity`, `layout`, `widgets`, `dock`, `community`) opens that page,
and `settings close` closes it. Writes answer `ok` or `err qsbar: <reason>`;
`list`, `catalog` and `layout` answer JSON. `launcher`, `workspaces` and `clock`
are always shown, so `show` and `hide` refuse them.

```bash
ryoku-shell ipc call qsbar move clock right 0
ryoku-shell ipc call qsbar hide gpu
ryoku-shell ipc call qsbar set cputemp barTemperatureSource gpu
ryoku-shell ipc call qsbar position bottom
ryoku-shell ipc call qsbar form islands
```

Volume boost is platform policy at `audio.boost` in `shell.json`, shared by every
bar; the QS Bar volume widget's `audioBoost` setting writes it. The doctor moves
an old `qsbar.audioBoost` there.

QS Bar is also the bar that hosts bar plugins (host `topbarGlyph`). A bar plugin
shows on the bar and under QS Bar Settings > Community only while QS Bar is
active. The full widget table and every call are in the item's README
(`subshells/qsbar/README.md` in the `Ryoku-dev/ryostore` catalogue).

## The dock

Ryoku's own dock is platform: it works under every subshell and bar style,
unless the active item draws its own. Its GUI is the **Stage Editor**
(Super+Shift+D, then its Dock section), also reached from Ryoku Settings >
Appearance > Dock (`ryoku-shell hub open dock`) or straight with
`ryoku-shell ipc call desktop editSection dock ""`. Installed items can add dock
designs; they show on that page and in the Stage Editor.

```
ryoku-shell dock show | dock hide
ryoku-shell dock edge auto|top|bottom|left|right
ryoku-shell dock autohide on|off
ryoku-shell dock pin <app-id> | dock unpin <app-id>
ryoku-shell dock list [--json]
```

`dock list --json` returns the `dock` object from `shell.json`. A bad verb or
value answers `err dock: <reason>`.

```bash
ryoku-shell dock pin org.mozilla.firefox
ryoku-shell dock edge bottom
ryoku-shell dock autohide on
```

The shell daemon is the only writer of `shell.json`; change these through the
GUI or the commands above, never by editing the file.
