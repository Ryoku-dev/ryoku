import QtQuick
import Lithic

// a model's or voice's mark: its initial on a tinted chip, or Oni's own on its accent tile
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string letter: "?"
    property color tint: Lithic.lapis
    property real box: 20
    property bool oni: false
    cutSize: root.oni ? Math.round(root.box * LithicTokens.size.brandCutRatio) : Look.lithic ? Look.cutToken : 20
    width: Math.round(root.box * root.s); height: width
    fill: root.oni ? Look.brandFill : Lithic.alpha(root.tint, Look.dark ? 0.24 : 0.16)
    Text {
        visible: !root.oni
        anchors.centerIn: parent
        text: root.letter
        color: Look.dark ? Lithic.mix(root.tint, "#ffffff", 0.25) : Lithic.mix(root.tint, "#000000", 0.2)
        font.family: Look.sans
        font.pixelSize: Math.round(root.box * 0.52 * root.s)
        font.weight: Font.DemiBold
        renderType: Text.NativeRendering
    }
    OniMark { visible: root.oni; anchors.centerIn: parent; size: Math.round(root.box * (root.box <= 20 ? 0.8 : 0.72) * root.s); ink: Look.brandInk }
}
