pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Lithic as Style

// Legacy Material role names backed by the desktop's canonical live style.
Singleton {
    // The live wallpaper palette is active only while Match wallpaper is on.
    readonly property bool matchWallpaper: colours === "wallpaper"
    readonly property string design: Style.Lithic.design
    readonly property string colours: Style.Lithic.mode === "follow" ? "wallpaper" : "ryoku"
    readonly property string contrast: Style.Lithic.contrast
    readonly property string tint: Style.Lithic.tint
    readonly property bool dark: Style.Lithic.dark
    readonly property var cuts: Style.Lithic.cut

    function cornerRadius(cut, width, height) {
        return Style.Lithic.cornerRadius(cut, width, height);
    }

    // a round design takes its Material roles as they are. Lithic's come off its own ladder: what
    // floats over the wallpaper is a sheet above the ground, and each container a step up from it
    readonly property var roles: {
        var out = Object.assign({}, _lithicRoles);
        var material = Style.Lithic.materialRoles;
        for (var key in material)
            out[key] = Qt.color(material[key]);
        return out;
    }

    readonly property bool _sheets: design === "lithic"
    readonly property var _lithicRoles: ({
        surface: _sheets ? Style.Lithic.stone1 : Style.Lithic.ground,
        surfaceVariant: Style.Lithic.stone3,
        surfaceContainerLowest: Style.Lithic.ground,
        surfaceContainerLow: _sheets ? Style.Lithic.stone2 : Style.Lithic.stone1,
        surfaceContainer: _sheets ? Style.Lithic.slab : Style.Lithic.stone2,
        surfaceContainerHigh: Style.Lithic.stone3,
        surfaceContainerHighest: _sheets ? Style.Lithic.field : Style.Lithic.stone4,
        // the inverted plate is what the shell lays under a chosen thing: Lithic's chosen tone
        inverseSurface: _sheets ? Qt.tint(Style.Lithic.stone2, Style.Lithic.container) : Style.Lithic.fg,
        inverseOnSurface: _sheets ? Style.Lithic.containerInk : Style.Lithic.ground,
        surfaceTint: Style.Lithic.gold,
        primary: Style.Lithic.gold,
        onPrimary: Style.Lithic.onGold,
        primaryContainer: Style.Lithic.container,
        onPrimaryContainer: Style.Lithic.containerInk,
        secondary: Style.Lithic.sel,
        onSecondary: Style.Lithic.onSel,
        secondaryContainer: Style.Lithic.stone3,
        onSecondaryContainer: Style.Lithic.fg,
        tertiary: Style.Lithic.gold,
        onTertiary: Style.Lithic.onGold,
        tertiaryContainer: Style.Lithic.stone4,
        onTertiaryContainer: Style.Lithic.fg,
        error: Style.Lithic.jasper,
        onError: Style.Lithic.inkOn(Style.Lithic.jasper),
        errorContainer: Style.Lithic.stone3,
        onErrorContainer: Style.Lithic.jasper,
        onSurface: Style.Lithic.fg,
        onSurfaceVariant: Style.Lithic.fg2,
        outline: Style.Lithic.vein,
        outlineVariant: Style.Lithic.edge,
        shadow: Style.Lithic.scrim,
        scrim: Style.Lithic.scrim
    })

    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/ryoku/shell.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Style.Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/ryoku/theme.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Style.Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/ryoku/matugen.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Style.Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CACHE_HOME") || Quickshell.env("HOME") + "/.cache") + "/ryoku/colors.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Style.Lithic.reload()
    }

    function reload() { Style.Lithic.reload(); }
}
