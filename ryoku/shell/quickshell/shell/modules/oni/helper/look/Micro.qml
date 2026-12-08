import QtQuick
import Lithic

// the small running label over a group: tracked mono capitals in Lithic, plain elsewhere
Text {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    color: Lithic.fg3
    font.family: Look.monoMicro ? Look.mono : Look.sans
    font.pixelSize: Math.round((Look.monoMicro ? 9 : 12) * root.s)
    font.weight: Look.monoMicro ? Font.Normal : Font.Medium
    font.capitalization: Look.monoMicro ? Font.AllUppercase : Font.MixedCase
    font.letterSpacing: Look.tracking * root.s
    renderType: Text.NativeRendering
    elide: Text.ElideRight
}
