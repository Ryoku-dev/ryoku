import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// ‹ n/N ›: every run, regeneration, model or language change is a page; nothing is overwritten
Row {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property int page: 0                  // index
    property int pages: 1
    property bool live: true
    property string cursor: ""            // "prev" | "next"
    property bool ring: false
    signal go(int index)
    visible: root.pages > 1
    spacing: 0
    opacity: root.live ? 1 : Lithic.disabledOpacity
    IconButton {
        box: 26; glyph: "chevron_left"; glyphSize: 18
        label: I18n.tr("Previous answer")
        enabled: root.live && root.page > 0
        lit: root.ring && root.cursor === "prev"
        focusShown: root.ring && root.cursor === "prev"
        onClicked: root.go(root.page - 1)
    }
    Text {
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(34 * root.s)
        horizontalAlignment: Text.AlignHCenter
        text: (root.page + 1) + "/" + root.pages
        color: Lithic.fg2
        font.family: Look.lithic ? Look.mono : Look.sans
        font.pixelSize: Math.round((Look.lithic ? 10 : 12) * root.s)
        font.features: { "tnum": 1 }
        renderType: Text.NativeRendering
    }
    IconButton {
        box: 26; glyph: "chevron_right"; glyphSize: 18
        label: I18n.tr("Next answer")
        enabled: root.live && root.page < root.pages - 1
        lit: root.ring && root.cursor === "next"
        focusShown: root.ring && root.cursor === "next"
        onClicked: root.go(root.page + 1)
    }
}
