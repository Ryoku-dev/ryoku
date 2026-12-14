import QtQuick
import Lithic

// A bot's character as Ryoni draws it. A paused one steps back.
Item {
    id: root

    property string character: "crown"
    property real size: 32
    property bool paused: false

    implicitWidth: Math.round(size * Lithic.scaleOf(root))
    implicitHeight: implicitWidth

    Image {
        anchors.fill: parent
        source: Qt.resolvedUrl("portraits/" + root.character + ".webp")
        sourceSize: Qt.size(root.implicitWidth * 2, root.implicitHeight * 2)
        mipmap: true
        opacity: root.paused ? Lithic.disabledOpacity : 1
        Accessible.ignored: true
    }
}
