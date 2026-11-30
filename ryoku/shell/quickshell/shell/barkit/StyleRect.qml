import QtQuick
import QtQuick.Effects
import Lithic
import shell.services as Services

// Rectangle's public vocabulary keeps existing children in their own parent.
// Shared styles interpret radii as logical cuts; original designs retain them.
Item {
    id: root

    property color color: "transparent"
    property real radius: 0
    property real cut: radius
    property real topLeftRadius: cut
    property real topRightRadius: cut
    property real bottomLeftRadius: cut
    property real bottomRightRadius: cut
    property string design: ""
    readonly property string resolvedDesign: root.design !== "" ? root.design
        : root._scope && root._scope.lithicDesign !== "" ? root._scope.lithicDesign
        : Services.Theme.useSubshellDesign ? "native" : ""
    property Item _scope: null
    onParentChanged: root._scope = Lithic.designScope(root)
    Component.onCompleted: root._scope = Lithic.designScope(root)
    property bool clipContent: false
    property Gradient gradient: null
    component Border: QtObject {
        property real width: 1
        property color color: "transparent"
    }
    property Border border: Border {}

    layer.enabled: root.clipContent
    layer.effect: MultiEffect {
        maskEnabled: true
        maskSource: contentMaskLoader.item ? contentMaskLoader.item.texture : null
        maskThresholdMin: 0.5
        maskSpreadAtMin: 1
    }

    Loader {
        id: contentMaskLoader
        anchors.fill: parent
        active: root.clipContent
        sourceComponent: Item {
            property alias texture: contentTexture
            CutRect {
                id: contentMask
                anchors.fill: parent
                fill: "white"
                design: root.resolvedDesign
                cutTopLeft: root.topLeftRadius
                cutTopRight: root.topRightRadius
                cutBottomLeft: root.bottomLeftRadius
                cutBottomRight: root.bottomRightRadius
            }
            ShaderEffectSource {
                id: contentTexture
                sourceItem: contentMask
                hideSource: true
                live: true
                visible: false
            }
        }
    }

    Loader {
        anchors.fill: parent
        z: -2
        active: root.gradient !== null
        sourceComponent: Item {
            Rectangle {
                anchors.fill: parent
                gradient: root.gradient
                layer.enabled: true
                layer.effect: MultiEffect {
                    maskEnabled: true
                    maskSource: gradientTexture
                    maskThresholdMin: 0.5
                    maskSpreadAtMin: 1
                }
            }
            CutRect {
                id: gradientMask
                anchors.fill: parent
                fill: "white"
                design: root.resolvedDesign
                cutTopLeft: root.topLeftRadius
                cutTopRight: root.topRightRadius
                cutBottomLeft: root.bottomLeftRadius
                cutBottomRight: root.bottomRightRadius
            }
            ShaderEffectSource {
                id: gradientTexture
                sourceItem: gradientMask
                hideSource: true
                live: true
                visible: false
            }
        }
    }

    CutRect {
        anchors.fill: parent
        z: -1
        fill: root.gradient === null ? root.color : "transparent"
        strokeWidth: root.border.width
        strokeColor: root.border.color
        design: root.resolvedDesign
        cutTopLeft: root.topLeftRadius
        cutTopRight: root.topRightRadius
        cutBottomLeft: root.bottomLeftRadius
        cutBottomRight: root.bottomRightRadius
    }
}
