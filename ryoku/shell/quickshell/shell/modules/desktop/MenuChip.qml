pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Plaque {
    id: chip

    property string label: ""
    property bool selected: false
    property real minWidth: 0
    readonly property color contentColor: chip.ink
    default property alias content: hold.data

    small: true
    kind: chip.selected ? "on" : "tonal"
    text: I18n.tr(chip.label)
    implicitWidth: Math.max(chip.minWidth, lbl.implicitWidth + chip.leftPadding + chip.rightPadding)
    leftPadding: Lithic.sp.s2
    rightPadding: Lithic.sp.s2

    contentItem: Item {
        id: hold

        Label {
            id: lbl
            anchors.fill: parent
            verticalAlignment: Text.AlignVCenter
            horizontalAlignment: Text.AlignHCenter
            text: chip.text
            typeRole: "group"
            ink: chip.ink
            maximumLineCount: 1
        }
    }
}
