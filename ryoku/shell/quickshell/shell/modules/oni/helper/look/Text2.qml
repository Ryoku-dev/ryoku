import QtQuick
import Lithic

// plain helper text in Geologica: size and weight in reference px
Text {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property real px: 14
    property int w: Font.Normal
    color: Lithic.fg
    font.family: Look.sans
    font.pixelSize: Math.round(root.px * root.s)
    font.weight: root.w
    renderType: Text.NativeRendering
    elide: Text.ElideRight
}
