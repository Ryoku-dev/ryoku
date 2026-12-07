import QtQuick
import Lithic

// the ascii ramp as a texture: each glyph of `ramp` set in a `cellW` x `cellH` tile of a
// grid, white on transparent, captured once into a ShaderEffectSource for lens.frag's
// `atlas` (grid = atlasGrid, count = glyphs). The shader draws glyphs into square cells,
// so keep the tiles square and about twice the size they are drawn at. The atlas takes no
// room and draws nothing itself.
Item {
    id: root

    property string ramp: " .:-=+*#%@"
    property string font: "Martian Mono"
    property real cellW: 20
    property real cellH: 20

    readonly property var texture: capture
    readonly property size grid: Qt.size(sheet.cols, sheet.rows)
    readonly property int count: sheet.glyphList.length

    width: 0
    height: 0

    function recapture() {
        Qt.callLater(capture.scheduleUpdate);
    }

    onRampChanged: recapture()
    onFontChanged: recapture()
    onCellWChanged: recapture()
    onCellHChanged: recapture()
    Component.onCompleted: recapture()

    Item {
        id: sheet

        readonly property var glyphList: Array.from(root.ramp)
        readonly property int cols: Math.max(1, Math.min(glyphList.length, 16))
        readonly property int rows: Math.max(1, Math.ceil(glyphList.length / cols))

        width: Math.max(1, cols * root.cellW)
        height: Math.max(1, rows * root.cellH)

        Repeater {
            model: sheet.glyphList

            Text {
                required property int index
                required property string modelData

                x: (index % sheet.cols) * root.cellW
                y: Math.floor(index / sheet.cols) * root.cellH
                width: root.cellW
                height: root.cellH
                text: modelData
                // a coverage mask read by the shader, never shown as a colour
                color: Qt.rgba(1, 1, 1, 1)
                font.family: root.font
                font.pixelSize: Math.max(4, Math.floor(Math.min(root.cellH * 0.86, root.cellW / 0.64)))
                font.hintingPreference: Font.PreferNoHinting
                renderType: Text.QtRendering
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
            }
        }
    }

    ShaderEffectSource {
        id: capture

        width: sheet.width
        height: sheet.height
        opacity: 0
        sourceItem: sheet
        live: false
        hideSource: true
        recursive: false
        smooth: true
    }

    // a late font load changes the shapes after the first capture: take it once more
    Timer {
        interval: 400
        running: true
        onTriggered: root.recapture()
    }
}
