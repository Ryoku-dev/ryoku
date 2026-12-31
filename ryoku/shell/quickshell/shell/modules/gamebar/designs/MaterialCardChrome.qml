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
    readonly property real radius: Lithic.cornerRadius(LithicTokens.cut.large * root.s, root.width, root.height, "material")
    readonly property real pad: Math.round(12 * root.s)
    readonly property real headH: Math.round(38 * root.s)
    readonly property real contentTop: root.pad + root.headH + Math.round(8 * root.s)
    readonly property real contentPad: root.pad

    RectangularShadow {
        anchors.fill: parent
        offset.y: (root.card.dragging ? 8 : 3) * root.s
        blur: (root.card.dragging ? 26 : 14) * root.s
        radius: root.radius
        color: GameBarTone.shadow
        opacity: root.card.barOpen ? 0.72 : 0.55
        Behavior on blur { NumberAnimation { duration: GameBarTone.dur(220) } }
    }

    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: root.card.barOpen ? GameBarTone.pane : Lithic.alpha(GameBarTone.pane, 0.88)
        border.width: root.card.dragging || root.card.resizing ? Math.max(2, Math.round(2 * root.s)) : 0
        border.color: GameBarTone.select
        antialiasing: true
    }

    // Expressive pill header
    Item {
        x: root.pad
        y: root.pad
        width: parent.width - root.pad * 2
        height: root.headH

        // Morphing squircle/circle icon badge
        Rectangle {
            id: iconBadge
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(34 * root.s)
            height: width
            radius: root.card.pinned ? width / 2
                : Lithic.cornerRadius(LithicTokens.cut.mid * root.s, width, height, "material")
            color: root.card.pinned ? GameBarTone.select : GameBarTone.container
            antialiasing: true
            Behavior on radius { NumberAnimation { duration: GameBarTone.dur(320); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
            Behavior on color { ColorAnimation { duration: GameBarTone.dur(160) } }

            GameBarGlyph {
                anchors.centerIn: parent
                size: 17
                ink: root.card.pinned ? GameBarTone.selectInk : GameBarTone.containerInk
                symbol: root.card.host ? root.card.host.symbolFor(root.card.cardId) : ""
                brand: root.card.iconGlyph
            }
        }

        Label {
            anchors.left: iconBadge.right
            anchors.leftMargin: Math.round(10 * root.s)
            anchors.right: mActions.left
            anchors.rightMargin: Math.round(8 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            text: root.card.title
            elide: Text.ElideRight
            typeRole: "title"
            font.weight: Font.Bold
            ink: GameBarTone.ink
        }

        Row {
            id: mActions
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(4 * root.s)
            opacity: root.card.barOpen ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }

            // Pin button (morphs circle -> squircle when pinned)
            Item {
                width: Math.round(32 * root.s)
                height: width
                Rectangle {
                    anchors.fill: parent
                    radius: root.card.pinned
                        ? Lithic.cornerRadius(LithicTokens.cut.mid * root.s, width, height, "material")
                        : width / 2
                    color: root.card.pinned ? GameBarTone.container
                        : (mPinArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.field)
                    antialiasing: true
                    Behavior on radius { NumberAnimation { duration: GameBarTone.dur(300); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "push_pin"
                    size: 16
                    ink: root.card.pinned ? GameBarTone.containerInk : GameBarTone.ink2
                    scale: mPinArea.pressed ? 0.82 : (mPinArea.containsMouse ? 1.1 : 1)
                    Behavior on scale { NumberAnimation { duration: GameBarTone.dur(260); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                }
                MouseArea {
                    id: mPinArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.togglePinned(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: root.card.pinned ? I18n.tr("Unpin card") : I18n.tr("Pin card")
            }

            // Close circle button
            Item {
                width: Math.round(32 * root.s)
                height: width
                Rectangle {
                    anchors.fill: parent
                    radius: width / 2
                    color: mClsArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.field
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "close"
                    size: 16
                    ink: GameBarTone.ink2
                    scale: mClsArea.pressed ? 0.82 : 1
                    Behavior on scale { NumberAnimation { duration: GameBarTone.dur(240); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                }
                MouseArea {
                    id: mClsArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.closeCard(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Close card")
            }
        }
    }

    // Floating pill coordinate chip while dragging/resizing
    Rectangle {
        visible: root.card.dragging || root.card.resizing
        anchors.left: parent.left
        anchors.bottom: parent.bottom
        anchors.leftMargin: root.pad
        anchors.bottomMargin: Math.round(8 * root.s)
        width: mTag.implicitWidth + Math.round(16 * root.s)
        height: Math.round(22 * root.s)
        radius: height / 2
        color: GameBarTone.select
        z: 10

        Label {
            id: mTag
            anchors.centerIn: parent
            text: root.card.resizing
                ? Math.round(root.card.width / root.s) + " × " + Math.round(root.card.height / root.s)
                : Math.round(root.card.parent ? root.card.parent.x : 0) + ", " + Math.round(root.card.parent ? root.card.parent.y : 0)
            typeRole: "caption"
            font.weight: Font.DemiBold
            ink: GameBarTone.selectInk
            numeric: true
        }
    }

    // Expressive rounded corner resize arc dot
    Rectangle {
        visible: root.card.resizable && root.card.barOpen
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(8 * root.s)
        width: Math.round(7 * root.s)
        height: width
        radius: width / 2
        color: root.card.resizing ? GameBarTone.select : Lithic.alpha(GameBarTone.ink3, 0.55)
    }
}
