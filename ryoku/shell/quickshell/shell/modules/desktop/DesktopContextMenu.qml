pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ui.Singletons
import shell.services as Services
import "../stage/Singletons" as StageCfg
import stage.modules.ii.background.shortcuts as StageShortcuts

// The rows of the bare-wallpaper right-click menu, drawn by DesktopPopupMenu:
// the way into the Stage Editor, the desktop's own icon verbs, then the
// wallpaper and the settings it leads to, and the power menu. Every row targets
// the screen the menu opened on (the owning Desktop), never the focused output.
QtObject {
    id: menu

    property var desktop: null
    // The click point, where a new folder or an added app lands.
    property point point: Qt.point(0, 0)

    readonly property Component appPicker: Component {
        StageShortcuts.DesktopShortcutAppPicker {
            screenName: menu.desktop ? menu.desktop.monitorName : ""
            folderId: ""
            targetX: menu.point.x
            targetY: menu.point.y
            onApplicationAdded: menu.desktop.closeMenu()
            onDone: menu.desktop.closeMenu()
        }
    }

    function items(x, y) {
        const d = menu.desktop;
        const mon = d.monitorName;
        const icons = StageShortcuts.DesktopShortcuts;
        const opts = icons.options;
        const keepSorted = opts.keepSorted === true;
        const autoArrange = opts.autoArrange === true;
        const sortRow = (key, label) => ({
            label: label, checked: opts.sortBy === key, run: () => icons.sortBy(mon, key)
        });
        menu.point = Qt.point(x, y);
        return [
            { label: I18n.tr("Edit desktop"), glyph: "dashboard_customize", shortcut: "Super+Shift+D",
              run: () => StageCfg.StageSession.enterWidgets(mon) },
            { divider: true },
            { label: I18n.tr("New folder"), glyph: "create_new_folder", run: () => d.newDesktopFolder(x, y) },
            { label: I18n.tr("Add app…"), glyph: "add_to_home_screen",
              dialog: { title: I18n.tr("Add app"), body: menu.appPicker } },
            { label: I18n.tr("Sort icons"), glyph: "sort", shortcut: "›", sub: [
                sortRow("name", I18n.tr("Name")),
                sortRow("type", I18n.tr("Type")),
                sortRow("added", I18n.tr("Date added")),
                sortRow("used", I18n.tr("Most used")),
                { divider: true },
                { label: I18n.tr("Keep sorted"), checked: keepSorted, toggle: true, run: () => icons.setKeepSorted(!keepSorted) },
                { label: I18n.tr("Auto-arrange"), checked: autoArrange, toggle: true, run: () => icons.setAutoArrange(!autoArrange) }
            ] },
            { label: I18n.tr("Show desktop icons"), glyph: "visibility", checked: !icons.hidden, toggle: true,
              run: () => icons.setHidden(!icons.hidden) },
            { divider: true },
            { label: I18n.tr("Change wallpaper…"), glyph: "wallpaper", shortcut: "Super+W",
              run: () => Services.ShellState.requestSurface("wallpaper", mon, undefined) },
            { label: I18n.tr("Display settings"), glyph: "monitor", run: () => Bus.run("hub open displays") },
            { label: I18n.tr("Settings"), glyph: "settings", run: () => Bus.run("hub open") },
            { divider: true },
            { label: I18n.tr("Power…"), glyph: "power_settings_new",
              run: () => Services.ShellState.requestSurface("power", mon, undefined) }
        ];
    }
}
