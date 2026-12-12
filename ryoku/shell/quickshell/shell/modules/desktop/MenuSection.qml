import QtQuick
import Lithic
import shell.modules.desktop.Singletons
import Ryoku.Ui.Singletons as Ui

// The rule yields all available width to the section name before collapsing,
// so translated labels stay readable in a narrow docked inspector.
Item {
    id: sec

    readonly property bool ryoSection: true

    property string label: ""
    property string gloss: ""

    width: parent ? parent.width : 0
    implicitHeight: sec.label.length > 0 ? 26 : 13

    readonly property bool ruled: Lithic.design === "lithic"

    Text {
        id: gl
        visible: sec.ruled && Ui.UiPreferences.showJapaneseGloss && sec.gloss.length > 0 && sec.label.length > 0
        anchors.verticalCenter: parent.verticalCenter
        text: sec.gloss
        color: Lithic.fg3
        font.family: Theme.fontJp
        font.pixelSize: Theme.fMicro
    }

    Label {
        id: cap
        x: gl.visible ? gl.width + Theme.s2 : 0
        width: Math.min(implicitWidth, Math.max(0, sec.width - x))
        anchors.verticalCenter: parent.verticalCenter
        text: sec.ruled ? sec.label.toUpperCase() : sec.label
        typeRole: sec.ruled ? "group" : "label"
        inkRole: sec.ruled ? "fg2" : "fg"
        font.letterSpacing: sec.ruled ? Theme.trackMark : 0
        maximumLineCount: 1
    }

    Rectangle {
        visible: sec.ruled || sec.label.length === 0
        x: sec.label.length > 0 ? cap.x + cap.width + Theme.s2 : 0
        width: Math.max(0, sec.width - x)
        anchors.verticalCenter: parent.verticalCenter
        height: LithicTokens.size.hairline
        color: Lithic.vein
    }
}
