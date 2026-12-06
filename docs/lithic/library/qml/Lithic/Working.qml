import QtQuick
import "spatial.js" as Spatial

Item {
    id: root

    property bool active: false
    property real size: LithicTokens.size.iconPlaqueIcon
    // a plaque passes its own ink
    property color body: Lithic.field
    property color ink: Lithic.sel
    property real _phase: 0

    implicitWidth: size
    implicitHeight: size

    // the seal exists only while it shows, so an idle control carries none
    Loader {
        anchors.centerIn: parent
        width: root.size
        height: root.size
        active: root.visible
        sourceComponent: Component {
            Item {
                readonly property var seal: root._turning ? Spatial.seal(root._phase, width) : Spatial.stillSeal(width)

                rotation: seal.turn

                SpatialShape {
                    anchors.fill: parent
                    fill: root.body
                    path: parent.seal.outline
                }

                SpatialShape {
                    anchors.fill: parent
                    fill: root.ink
                    path: parent.seal.lobe
                }
            }
        }
    }

    readonly property bool _turning: active && visible && !Lithic.reduceMotion

    NumberAnimation on _phase {
        from: 0
        to: 1
        duration: LithicTokens.motion.seal
        loops: Animation.Infinite
        running: root._turning
    }
}
