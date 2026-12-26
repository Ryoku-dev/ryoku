pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Widgets
import Quickshell.Services.Pipewire
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import "look"

Row {
    id: root

    property var stream: null
    property bool open: false
    property color sliderPlane: GameBarTone.card

    readonly property var appAudio: root.stream ? root.stream.audio : null
    readonly property bool appMuted: root.appAudio ? root.appAudio.muted : false
    readonly property real peakLevel: root.open && !root.appMuted ? Math.max(0, Math.min(1, vu.peak)) : 0

    readonly property real _scale: Lithic.scaleOf(root)

    height: Math.round(42 * root._scale)
    spacing: Math.round(8 * root._scale)

    PwNodePeakMonitor {
        id: vu
        node: root.stream
        enabled: root.open && !!root.stream
    }

    Item {
        width: Math.round(24 * root._scale)
        height: root.height

        CutRect {
            anchors.centerIn: parent
            width: Math.round(24 * root._scale)
            height: Math.round(24 * root._scale)
            part: "chip"
            fill: root.appMuted ? Lithic.alpha(GameBarTone.danger, 0.14) : GameBarTone.field

            IconImage {
                anchors.centerIn: parent
                width: Math.round(16 * root._scale)
                height: Math.round(16 * root._scale)
                source: Audio.streamIcon(root.stream)
                opacity: root.appMuted ? 0.45 : 1
            }

            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: if (root.appAudio) root.appAudio.muted = !root.appAudio.muted
            }
        }
    }

    Column {
        width: parent.width - Math.round(32 * root._scale)
        spacing: Math.round(2 * root._scale)

        Item {
            width: parent.width
            height: Math.round(15 * root._scale)

            Label {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: Math.max(0, parent.width - level.implicitWidth - Math.round(6 * root._scale))
                text: Audio.streamName(root.stream)
                elide: Text.ElideRight
                typeRole: "caption"
                ink: root.appMuted ? GameBarTone.ink3 : GameBarTone.ink
            }

            Label {
                id: level
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.appAudio
                    ? (root.appMuted ? I18n.tr("Off") : Math.round(root.appAudio.volume * 100) + "%")
                    : ""
                typeRole: "monoSm"
                ink: root.appMuted ? GameBarTone.danger : GameBarTone.ink3
                numeric: true
            }
        }

        Item {
            width: parent.width
            height: Math.round(23 * root._scale)

            Slider {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                height: Math.round(20 * root._scale)
                from: 0
                to: 1
                stepSize: 0.01
                value: root.appAudio ? root.appAudio.volume : 0
                plane: root.sliderPlane
                onMoved: if (root.appAudio) root.appAudio.volume = value
            }

            Rectangle {
                anchors.left: parent.left
                anchors.bottom: parent.bottom
                height: Math.max(2, Math.round(2 * root._scale))
                width: root.peakLevel * parent.width
                visible: root.open && !root.appMuted && root.peakLevel > 0.005
                color: root.peakLevel >= 0.85 ? GameBarTone.amber : GameBarTone.select
                opacity: 0.8
            }
        }
    }
}
