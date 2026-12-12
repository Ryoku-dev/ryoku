pragma ComponentBehavior: Bound
import QtQuick
import shell.modules.desktop.Singletons

// Preview scrubs on the widget, but only persist once per gesture.
MenuInkPicker {
    id: pick

    property string scope: ""
    property bool gradient: false
    readonly property string accentHex: hexOf(Scheme.accent)

    roles: gradient ? [
        { key: scope + "Color", fallback: accentHex },
        { key: scope + "Color2", fallback: accentHex }
    ] : [{ key: scope + "Color", fallback: accentHex }]
    readColor: (key, fallback) => Config.get(key) || fallback
    previewColor: (key, hex) => Config.setLive(key, hex)
    writeColor: (key, hex) => Config.set(key, hex)
}
