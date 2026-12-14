import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// names the column of switches at the rows' right edge
Item {
    width: parent ? parent.width : 0
    height: head.implicitHeight + LithicTokens.space.s2

    Label {
        id: head
        anchors.right: parent.right
        anchors.top: parent.top
        text: I18n.tr("In app search")
        typeRole: "caption"
        inkRole: "fg3"
        stamp: true
    }
}
