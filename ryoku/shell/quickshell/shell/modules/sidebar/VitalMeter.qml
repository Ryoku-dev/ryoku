pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../ask/look"

Item {
    id: root

    required property real s
    required property string label
    required property string valueText
    property color valueInk: Lithic.fg
    property string detailText: ""
    property color detailInk: Lithic.fg2
    property string tooltipText: ""
    property bool showProgress: false
    property real progressValue: 0
    property real progressMaximum: 100
    property int settle: 0
    property color accent: QsLook.lithic ? Lithic.fg2 : Lithic.sel
    property Component meterContent: null

    readonly property bool tiled: QsLook.material
    readonly property real pad: root.tiled ? Math.round(12 * root.s) : 0
    readonly property real head: QsLook.lithic ? Math.round(8 * root.s) : root.pad
    readonly property real line: Math.round(18 * root.s)
    readonly property real slot: Math.round(14 * root.s)
    readonly property real between: Math.round(8 * root.s)
    readonly property real progressRatio: root.showProgress && isFinite(root.progressValue) && root.progressMaximum > 0
        ? Math.max(0, Math.min(1, root.progressValue / root.progressMaximum)) : 0

    // a name too long to share its line even at its smallest puts the reading under it
    readonly property bool stacked: name.implicitWidth * name.minimumPixelSize / name.font.pixelSize
        + root.between + value.implicitWidth > content.width

    implicitHeight: root.head + root.line * (root.stacked ? 2 : 1) + Math.round(6 * root.s) + root.slot + root.pad
    Accessible.role: Accessible.StaticText
    Accessible.name: root.label + ", " + root.valueText + root.detailText

    Plate {
        visible: root.tiled
        anchors.fill: parent
        s: root.s
    }
    Rectangle {
        visible: QsLook.lithic
        anchors.left: parent.left
        anchors.right: parent.right
        height: Math.max(1, Math.round(root.s))
        color: Lithic.vein
    }

    Item {
        id: content
        anchors.fill: parent
        anchors.leftMargin: root.pad
        anchors.rightMargin: root.pad
        anchors.topMargin: root.head
        anchors.bottomMargin: root.pad

        Micro {
            id: name
            anchors.left: parent.left
            y: (root.line - height) / 2
            width: Math.min(implicitWidth, root.stacked ? parent.width : parent.width - value.implicitWidth - root.between)
            s: root.s
            text: root.label
            // "Erinnerung" beside a long reading steps down before it is cut
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: Math.round(8 * root.s)
        }

        Row {
            id: reading
            anchors.right: parent.right
            y: root.stacked ? root.line : 0
            height: root.line
            width: Math.min(implicitWidth, parent.width)
            clip: true
            layoutDirection: Qt.RightToLeft

            Text {
                // the detail is the extra: it goes when the name needs the room
                visible: root.detailText.length > 0
                    && (root.stacked ? 0 : name.implicitWidth + root.between) + value.implicitWidth + implicitWidth <= content.width
                anchors.verticalCenter: parent.verticalCenter
                text: root.detailText
                color: root.detailInk
                font.family: QsLook.lithic ? QsLook.figures : QsLook.sans
                font.pixelSize: Math.round((QsLook.lithic ? 13 * QsLook.figureScale : 13) * root.s)
                font.features: ({ "tnum": 1 })
                renderType: Text.NativeRendering
                Behavior on color {
                    ColorAnimation { duration: QsLook.dur(QsLook.stateMs * 2) }
                }
            }
            Text {
                id: value
                anchors.verticalCenter: parent.verticalCenter
                text: root.valueText
                width: Math.min(implicitWidth, content.width)
                fontSizeMode: Text.HorizontalFit
                minimumPixelSize: Math.round(9 * root.s)
                color: root.valueInk
                font.family: QsLook.lithic ? QsLook.figures : QsLook.sans
                font.pixelSize: Math.round((QsLook.lithic ? 13 * QsLook.figureScale : 13) * root.s)
                font.weight: QsLook.lithic ? Font.Normal : Font.Medium
                font.features: ({ "tnum": 1 })
                renderType: Text.NativeRendering
                Behavior on color {
                    ColorAnimation { duration: QsLook.dur(QsLook.stateMs * 2) }
                }
            }
        }

        Item {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: root.slot

            Meter {
                visible: root.showProgress && root.meterContent === null
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                s: root.s
                value: root.progressRatio
                ink: root.accent
                settle: root.settle
            }
            Loader {
                anchors.fill: parent
                active: root.visible && root.meterContent !== null
                sourceComponent: root.meterContent
            }
        }
    }

    HoverHandler {
        id: hover
    }
    CornerTip {
        s: root.s
        visible: hover.hovered && root.tooltipText.length > 0
        text: root.tooltipText
    }
}
