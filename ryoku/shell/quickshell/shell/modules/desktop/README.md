# Desktop widgets

The desktop widget host draws every widget that sits on the wallpaper. The shell
mounts `Desktop.qml` from `ShellBody.qml`: one bottom-layer surface per monitor,
below normal windows, taking pointer input only on bare wallpaper and on the
widgets themselves. Run `ryoku-shell reload` after changing QML.

## Where widgets come from

`Desktop.qml` lists every widget in `addItems`, the model behind the Stage
Editor's Widgets catalogue, in three groups:

- **Built-ins** (group `""`): clock, calendar, music, all-in-one, system stats,
  weather, notes, day progress, shape and the visualizer. Each has its own
  folder here and one `WidgetSlot`.
- **Contributed sets**: an installed store item ships a widget set with
  `[[provides.desktopWidgets]]` in its `item.toml`. `ContributedWidgets.js`
  reads them from `Services.Shells.contributions("desktopWidgets")`; each roster
  record gets a `WidgetSlot` that loads the set's `widget` file only while
  `<prefix>Enabled` is on and the item is unpacked. Selecting a record of a
  packed item writes widgets.json and asks for `ryoku-shell shells sync`. The ii
  widget faces are one such set, from the ii-p3drovfx store item (prefix `ii`).
  A set's options page is `<Prefix>Options.qml` in its `options` folder, else
  the set's shared `Options.qml`.
- **Plugins**: enabled store plugins whose placement host is `desktopWidget`,
  grouped by their manifest's `set`. `Registry` lists them and each one runs in a
  `PluginDesktopSlot`.

Nothing here names a store item.

## Editing

The Stage Editor is the one place to arrange the desktop. Right-click bare
wallpaper and choose **Edit desktop**, or press `Super+Shift+D` for the Widgets
catalogue. The editor turns widgets on and off, moves, scales and locks them, and
opens each widget's options page from `options/` in its inspector
(`WidgetInspector.qml`). Right-click opens one Lithic menu at the pointer
(`DesktopPopupMenu.qml`), with rows from `DesktopContextMenu.qml` on bare
wallpaper and `WidgetMenu.qml` on a widget, visualizer or store plugin. See
`docs/stage.md`.

## Structure

    Desktop.qml              monitor layers, every slot, addItems, the editor mount
    WidgetSlot.qml           placement, drag, scale, lock and the backing plate
    WidgetSeat.qml           a widget whose content moves on its own, in a small window
    SceneCover.qml           what the desktop paints over such a window, drawn again
    attached/                the small window and the switch between it and the desktop
    PluginDesktopSlot.qml    one placed store plugin
    WidgetInspector.qml      the editor's per-widget settings panel
    DesktopPopupMenu.qml     the right-click menu host (Lithic Popover + Menu)
    DesktopContextMenu.qml   bare-wallpaper rows
    WidgetMenu.qml           widget, visualizer and plugin rows
    ContributedWidgets.js    contributed set records
    options/                 per-widget options pages
    Singletons/
      Config.qml             ~/.config/ryoku/widgets.json
      WidgetKeys.js          suffix rules and defaults for item-provided keys
      Registry.qml           enabled plugin catalogue
      Theme.qml              widget tokens (style-resolved corners, faces, inks)
      Scheme.qml             live palette and wallpaper ink ladder
      Now.qml                shared clock tick
    clock/  calendar/  music/  aio/  stats/  weather/  notes/  dayprogress/  shape/

## Style

Every built-in follows the reader's design (Lithic, Material, Adwaita, Fluent)
and colours.

- Take corners from `Theme.radius`, `radiusWidget` and `radiusTile`; they
  resolve through the active design. The `WidgetSlot` plate is a Lithic
  `CutRect` wearing the design's card plane.
- Take type from `Theme.font`, `Theme.display` and `Theme.mono`. The user's
  widget font overrides the first two.
- Paint a widget that sits on the wallpaper with the ink ladder
  (`Theme.inkOn2`, `inkDimOn2`, `accentOn2`), which picks a legible tone for the
  patch of picture under it and honours a pinned colour. Use `Scheme` and
  `Lithic` roles for anything else; `Theme.brand` is only an accent choice.
- Scale dimensions and font sizes inside a face rather than with `Item.scale`,
  and report `implicitWidth` and `implicitHeight`.
- Keep one face or date treatment per file.

## Idle cost

A widget claims its feeds (`Sysinfo`, `StatsFeed`, `AudioBars`, `Music`) only
while it is enabled and visible, and runs no animation of its own when nothing
moves. The music widgets share one 20 Hz `tick` from `MusicWidget`, running
only while a track plays on a shown widget.

## Adding a clock face

1. Add one `Item` under `clock/` with explicit implicit dimensions.
2. Register its key in `clock/Clock.qml`.
3. Add the key to the clock design lists in `WidgetMenu.qml` and
   `WidgetInspector.qml`.

## Configuration

The editor, the menus and dragging all write `~/.config/ryoku/widgets.json`.
`Singletons/Config.qml` watches it, so a write retunes the running desktop
without IPC. Item-provided keys live under `contributed` in that file; read
them with `Config.get(key)`, never `Config[key]`.

Placement is `auto` (the wallpaper's calmest region), one of nine compass
zones, or free monitor pixels. Plugin placement goes through
`ryoku-plugins-place`; plugin settings stay in the plugin store.
