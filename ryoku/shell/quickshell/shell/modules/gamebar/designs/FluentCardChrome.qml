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
    readonly property real radius: Lithic.cornerRadius(LithicTokens.cut.mid * root.s, root.width, root.height, "fluent")
    readonly property real btnRadius: Lithic.cornerRadius(LithicTokens.cut.small * root.s, 28 * root.s, 26 * root.s, "fluent")
    readonly property real pad: Math.round(11 * root.s)
    readonly property real headH: Math.round(36 * root.s)
    readonly property real contentTop: root.headH + Math.round(8 * root.s)
    readonly property real contentPad: root.pad

    RectangularShadow {
        anchors.fill: parent
        offset.y: 4 * root.s
        blur: 16 * root.s
        radius: root.radius
        color: GameBarTone.shadow
        opacity: root.card.barOpen ? 0.68 : 0.45
    }

    // Solid WinUI 3 container + specular border
    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: GameBarTone.acrylic
        border.width: 1
        border.color: root.card.dragging || root.card.resizing ? GameBarTone.select : GameBarTone.specular
        antialiasing: true
        Behavior on border.color { ColorAnimation { duration: GameBarTone.dur(83) } }
    }

    // Crisp 1px top inner specular highlight sheen
    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.leftMargin: root.radius
        anchors.rightMargin: root.radius
        anchors.topMargin: 1
        height: 1
        color: Lithic.alpha(GameBarTone.ink, GameBarTone.dark ? 0.14 : 0.28)
    }

    // WinUI 3 title bar
    Item {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: root.headH

        // Signature 3px vertical Fluent accent pill on the left edge
        Rectangle {
            x: Math.round(2 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(3, Math.round(3 * root.s))
            height: Math.round(16 * root.s)
            radius: width / 2
            color: root.card.pinned ? GameBarTone.gold : GameBarTone.select
            opacity: root.card.pinned || root.card.dragging || root.card.barOpen ? 1 : 0.6
        }

        Row {
            anchors.left: parent.left
            anchors.leftMargin: Math.round(12 * root.s)
            anchors.right: flHeadActions.visible ? flHeadActions.left : parent.right
            anchors.rightMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(8 * root.s)
            clip: true

            GameBarGlyph {
                anchors.verticalCenter: parent.verticalCenter
                size: 16
                ink: GameBarTone.ink2
                symbol: root.card.host ? root.card.host.symbolFor(root.card.cardId) : ""
                brand: root.card.iconGlyph
            }

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: root.card.title
                typeRole: "label"
                font.weight: Font.DemiBold
                ink: GameBarTone.ink
            }
        }

        Row {
            id: flHeadActions
            anchors.right: parent.right
            anchors.rightMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(2 * root.s)
            opacity: root.card.barOpen ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(83) } }

            Item {
                width: Math.round(28 * root.s)
                height: Math.round(26 * root.s)
                Rectangle {
                    anchors.fill: parent
                    radius: root.btnRadius
                    color: root.card.pinned ? GameBarTone.hoverWash
                        : (flPin.containsMouse ? GameBarTone.hoverWash : "transparent")
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(83) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "push_pin"
                    size: 15
                    ink: root.card.pinned ? GameBarTone.select : GameBarTone.ink2
                }
                MouseArea {
                    id: flPin
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.togglePinned(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: root.card.pinned ? I18n.tr("Unpin card") : I18n.tr("Pin card")
            }

            Item {
                width: Math.round(28 * root.s)
                height: Math.round(26 * root.s)
                Rectangle {
                    anchors.fill: parent
                    radius: root.btnRadius
                    color: flCls.containsMouse ? GameBarTone.danger : "transparent"
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(83) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "close"
                    size: 15
                    ink: flCls.containsMouse ? GameBarTone.dangerInk : GameBarTone.ink2
                }
                MouseArea {
                    id: flCls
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
            anchors.leftMargin: root.pad
            anchors.rightMargin: root.pad
            anchors.bottom: parent.bottom
            height: 1
            color: Lithic.alpha(GameBarTone.line, 0.55)
        }
    }

    // Resize grip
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
