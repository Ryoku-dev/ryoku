import QtQuick
import Lithic

// A Material Symbols glyph in the design's own cut of the family: Sharp for
// Lithic, Rounded for Material and Adwaita, a thin Outlined for Fluent
Text {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property alias name: root.text
    property real size: 18
    property color ink: Lithic.fg2
    property bool chosen: false
    color: root.ink
    font.family: Look.icons
    font.pixelSize: Math.round(root.size * root.s)
    font.variableAxes: ({ "FILL": root.chosen ? 1 : 0, "wght": Look.iconWeight, "opsz": Math.min(48, Math.max(20, root.size)) })
    renderType: Text.NativeRendering
    horizontalAlignment: Text.AlignHCenter
    verticalAlignment: Text.AlignVCenter
    Accessible.ignored: true
}
