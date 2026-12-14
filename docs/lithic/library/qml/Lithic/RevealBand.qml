import QtQuick

// lets go of its clip at rest so it cannot crop a focus ring
Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property bool active: false
    property real shown: 1
    default property alias content: frame.data

    implicitWidth: frame.children.length > 0 ? frame.children[0].implicitWidth : 0
    implicitHeight: frame.children.length > 0 ? frame.children[0].implicitHeight : 0

    Item {
        id: aperture
        width: root.width
        height: root.active ? root.height * root.shown : root.height
        clip: root.active
        // a clip of no height clips nothing in Qt
        visible: !root.active || height >= 0.5

        Item {
            id: frame
            width: root.width
            height: root.height
            y: root.active ? root._s.size.dialogExitTravel * (1 - root.shown) : 0
        }
    }
}
