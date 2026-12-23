import QtQuick

Plaque {
    id: root

    property string notchTone: ""

    readonly property real _side: (small ? _s.size.iconPlaqueSmall : _s.size.iconPlaque) * root._scale

    part: "iconButton"
    text: ""
    leftPadding: 0
    rightPadding: 0
    implicitWidth: root._side
    implicitHeight: implicitWidth
    Accessible.name: accessibleName.length > 0 ? accessibleName : glyph

    contentItem: Item {
        readonly property real icon: (root.small ? root._s.size.iconPlaqueIconSmall : root._s.size.iconPlaqueIcon) * root._scale

        implicitWidth: icon
        implicitHeight: icon

        Working {
            anchors.centerIn: parent
            visible: root.busy
            active: root.busy
            size: parent.icon
            ink: root.ink
            body: Lithic.hoverInk(root.ink)
        }

        Glyph {
            anchors.centerIn: parent
            visible: !root.busy
            width: parent.icon
            height: width
            name: root.glyph
            ink: root.ink
            size: root.small ? root._s.size.iconPlaqueIconSmall : root._s.size.iconPlaqueIcon
            scale: root._pressActive ? root._s.size.iconPressRatio : root._hoverActive ? root._s.size.iconHoverRatio : 1
            ChiselNumberBehavior on scale { mark: true }
        }
    }

    Notch {
        visible: root.notchTone.length > 0
        fill: Lithic.stone(root.notchTone)
        // a badge sits on the glyph, a notch in the corner of the plate
        glyphSize: root.small ? root._s.size.iconPlaqueIconSmall : root._s.size.iconPlaqueIcon
    }
}
