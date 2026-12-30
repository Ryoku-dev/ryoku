import QtQuick
import Lithic

// the bar over a page outside the engraved style: the window's own buttons stand in it, and
// the page's name takes its place there once the page has scrolled its large title away
Item {
    id: root

    required property var hub
    property string title: ""
    // the page is scrolled past its own heading
    property bool scrolled: false
    // what the window's own buttons take at the end
    property real endRoom: 96

    implicitHeight: 48

    Label {
        anchors.left: parent.left
        anchors.leftMargin: root.hub.wide ? 28 : 56
        width: Math.min(implicitWidth, root.width - anchors.leftMargin - root.endRoom)
        anchors.verticalCenter: parent.verticalCenter
        anchors.verticalCenterOffset: root.scrolled ? 0 : 6
        opacity: root.scrolled ? 1 : 0
        visible: opacity > 0
        text: root.title
        typeRole: "section"
        ChiselNumberBehavior on opacity { duration: Lithic.style.motion.effects }
        ChiselNumberBehavior on anchors.verticalCenterOffset { duration: Lithic.style.motion.select }
    }
}
