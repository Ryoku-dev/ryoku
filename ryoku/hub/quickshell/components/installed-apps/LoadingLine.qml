import QtQuick
import Lithic

// a list or a job still on its way
Row {
    id: loading

    property string text: ""
    property bool active: false

    visible: loading.active
    spacing: LithicTokens.space.s2

    Working {
        anchors.verticalCenter: parent.verticalCenter
        active: loading.active
    }
    Label {
        anchors.verticalCenter: parent.verticalCenter
        text: loading.text
        typeRole: "detail"
    }
}
