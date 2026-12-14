pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as QQC
import Lithic
import "../ask/look"

QQC.AbstractButton {
    id: root

    property real s: 1
    property bool on: false
    property string detail: ""
    property string glyph: ""
    property bool small: false
    signal toggleRequested(bool value)

    readonly property bool labelled: root.text.length > 0

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitHeight: root.labelled ? Math.max(Math.round(44 * root.s), copy.implicitHeight + Math.round(12 * root.s))
        : track.height
    implicitWidth: root.labelled ? Math.round(240 * root.s) : track.width
    opacity: root.enabled ? 1 : Lithic.disabledOpacity
    Accessible.role: Accessible.CheckBox
    Accessible.name: root.text
    Accessible.description: root.detail
    Accessible.checkable: true
    Accessible.checked: root.on
    onClicked: root.toggleRequested(!root.on)

    background: Item {}

    contentItem: Item {
        Symbol {
            id: icon
            visible: root.labelled && root.glyph.length > 0
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            s: root.s
            name: root.glyph
            size: 20
            ink: Lithic.fg2
        }

        Column {
            id: copy
            visible: root.labelled
            anchors.left: icon.visible ? icon.right : parent.left
            anchors.leftMargin: icon.visible ? Math.round(12 * root.s) : 0
            anchors.right: track.left
            anchors.rightMargin: Math.round(12 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(2 * root.s)

            Text {
                width: parent.width
                text: root.text
                color: Lithic.fg
                font.family: QsLook.sans
                font.pixelSize: Math.round(14 * root.s)
                font.weight: Font.Medium
                elide: Text.ElideRight
                renderType: Text.NativeRendering
            }
            Text {
                width: parent.width
                visible: root.detail.length > 0
                text: root.detail
                color: Lithic.fg2
                font.family: QsLook.sans
                font.pixelSize: Math.round(12 * root.s)
                elide: Text.ElideRight
                renderType: Text.NativeRendering
            }
        }

        Item {
            id: track
            // Lithic's panel draws its switch smaller than its pages do
            readonly property real k: root.s * (QsLook.lithic ? (root.small ? 0.68 : 0.8) : 1)
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(knob.implicitWidth * track.k)
            height: Math.round(knob.implicitHeight * track.k)

            Toggle {
                id: knob
                anchors.centerIn: parent
                scale: track.k
                focusPolicy: Qt.NoFocus
                checked: root.on
                previewState: root.down ? "pressed" : root.visualFocus ? "focus" : root.hovered ? "hover" : ""
                Accessible.ignored: true
                onClicked: {
                    checked = Qt.binding(() => root.on);
                    root.toggleRequested(!root.on);
                }
            }
        }
    }

    HoverHandler {
        enabled: root.enabled
        cursorShape: Qt.PointingHandCursor
    }
}
