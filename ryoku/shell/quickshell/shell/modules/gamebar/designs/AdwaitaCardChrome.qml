pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import ".."
import "../look"

Item {
    id: root

    required property Item card
    readonly property real s: root.card.s
    readonly property real radius: Lithic.cornerRadius(LithicTokens.cut.large * root.s, root.width, root.height, "adwaita")
    readonly property real pad: Math.round(12 * root.s)
    readonly property real headH: Math.round(38 * root.s)
    readonly property real contentTop: root.headH + Math.round(10 * root.s)
    readonly property real contentPad: root.pad

    RectangularShadow {
        anchors.fill: parent
        offset.y: 3 * root.s
        blur: 14 * root.s
        radius: root.radius
        color: GameBarTone.shadow
        opacity: root.card.barOpen ? 0.65 : 0.45
    }

    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: root.card.barOpen ? GameBarTone.overlay : Lithic.alpha(GameBarTone.overlay, 0.88)
        border.width: Math.max(1, Math.round(root.s))
        border.color: root.card.dragging || root.card.resizing ? GameBarTone.select : GameBarTone.line
        antialiasing: true
        Behavior on border.color { ColorAnimation { duration: GameBarTone.dur(100) } }
    }

    // GNOME HeaderBar
    Item {
        id: headerBar
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: root.headH

        Row {
            anchors.left: parent.left
            anchors.leftMargin: root.pad
            anchors.right: adHeadActions.visible ? adHeadActions.left : parent.right
            anchors.rightMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(8 * root.s)
            clip: true

            GameBarGlyph {
                anchors.verticalCenter: parent.verticalCenter
                size: 16
                ink: root.card.pinned ? GameBarTone.select : GameBarTone.ink2
                symbol: root.card.host ? root.card.host.symbolFor(root.card.cardId) : ""
                brand: root.card.iconGlyph
            }

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: root.card.title
                typeRole: "label"
                font.weight: Font.Bold
                ink: GameBarTone.ink
            }
        }

        Row {
            id: adHeadActions
            anchors.right: parent.right
            anchors.rightMargin: Math.round(8 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(6 * root.s)
            opacity: root.card.barOpen ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(100) } }

            Rectangle {
                width: Math.round(26 * root.s)
                height: width
                radius: width / 2
                color: root.card.pinned ? Lithic.alpha(GameBarTone.ink, 0.18)
                    : (adPin.containsMouse ? Lithic.alpha(GameBarTone.ink, 0.11) : Lithic.alpha(GameBarTone.ink, 0.06))
                Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                Glyph {
                    anchors.centerIn: parent
                    name: "push_pin"
                    size: 14
                    ink: root.card.pinned ? GameBarTone.select : GameBarTone.ink
                }
                MouseArea {
                    id: adPin
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.togglePinned(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: root.card.pinned ? I18n.tr("Unpin card") : I18n.tr("Pin card")
            }

            Rectangle {
                width: Math.round(26 * root.s)
                height: width
                radius: width / 2
                color: adClose.containsMouse ? Lithic.alpha(GameBarTone.ink, 0.16) : Lithic.alpha(GameBarTone.ink, 0.08)
                Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                Glyph { anchors.centerIn: parent; name: "close"; size: 14; ink: GameBarTone.ink }
                MouseArea {
                    id: adClose
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.closeCard(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Close card")
            }
        }

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: 1
            color: GameBarTone.line
        }
    }

    // Subtle resize indicator
    Glyph {
        visible: root.card.resizable && root.card.barOpen
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(4 * root.s)
        name: "south_east"
        size: 13
        ink: root.card.resizing ? GameBarTone.select : GameBarTone.ink3
        opacity: root.card.resizing ? 1 : 0.45
    }
}
