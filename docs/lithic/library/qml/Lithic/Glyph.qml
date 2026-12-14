import QtQuick

Text {
    id: root

    property alias name: root.text
    property color ink: Lithic.fg
    // a chosen item fills its icon in the styles that work in state layers
    property bool filled: false
    property int size: LithicTokens.size.iconPlaqueIcon

    color: ink
    font.family: Lithic.iconFamily(Lithic.styleOf(root))
    font.variableAxes: root.filled ? ({ "FILL": 1 }) : ({})
    font.pixelSize: Math.round(root.size * Lithic.scaleOf(root))
    font.weight: Font.Normal
    renderType: Text.NativeRendering
    horizontalAlignment: Text.AlignHCenter
    verticalAlignment: Text.AlignVCenter
}
