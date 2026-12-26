import QtQuick
import Quickshell.Services.Pipewire
import Lithic
import "look"

Item {
    id: root

    property string glyph: "volume_up"
    property string label: ""
    property real value: 0
    property string valueLabel: ""
    property bool muted: false
    property bool available: true
    property var peakNode: null
    property bool peakEnabled: false
    property color sliderPlane: GameBarTone.card

    signal moved(real v)
    signal iconTapped()

    readonly property real _scale: Lithic.scaleOf(root)
    readonly property real peakLevel: root.peakEnabled && !root.muted ? Math.max(0, Math.min(1, vu.peak)) : 0

    implicitHeight: Math.round(42 * root._scale)

    PwNodePeakMonitor {
        id: vu
        node: root.peakNode
        enabled: root.peakEnabled && !!root.peakNode
    }

    Row {
        anchors.fill: parent
        spacing: Math.round(8 * root._scale)

        Item {
            width: Math.round(32 * root._scale)
            height: root.implicitHeight

            IconPlaque {
                anchors.verticalCenter: parent.verticalCenter
                small: true
                kind: root.muted ? "dangerLine" : "quiet"
                glyph: root.muted
                    ? (root.glyph === "mic" ? "mic_off" : "volume_off")
                    : root.glyph
                Accessible.name: root.label
                onClicked: root.iconTapped()
            }
        }

        Column {
            width: parent.width - Math.round(40 * root._scale)
            spacing: Math.round(2 * root._scale)

            Item {
                width: parent.width
                height: Math.round(15 * root._scale)

                Label {
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(0, parent.width - readout.implicitWidth - Math.round(6 * root._scale))
                    text: root.label
                    elide: Text.ElideRight
                    typeRole: "monoSm"
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 0.8
                    ink: root.available ? GameBarTone.ink2 : GameBarTone.ink3
                }

                Label {
                    id: readout
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.valueLabel
                    typeRole: "monoSm"
                    ink: root.muted ? GameBarTone.danger : GameBarTone.ink2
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
                    enabled: root.available
                    value: root.value
                    plane: root.sliderPlane
                    Accessible.name: root.label
                    onMoved: root.moved(value)
                }

                // Live VU peak blade
                Rectangle {
                    anchors.left: parent.left
                    anchors.bottom: parent.bottom
                    height: Math.max(2, Math.round(2 * root._scale))
                    width: root.peakLevel * parent.width
                    visible: root.peakEnabled && !root.muted && root.peakLevel > 0.005
                    color: root.peakLevel >= 0.85 ? GameBarTone.amber : GameBarTone.select
                    opacity: 0.85
                }
            }
        }
    }
}
