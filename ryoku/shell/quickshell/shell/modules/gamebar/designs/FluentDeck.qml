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

    required property Item deck
    readonly property real s: Math.min(root.deck.s, root.width > 0 ? Math.max(0.55, (root.width - 48) / 880) : root.deck.s)
    readonly property real bw: Math.round(36 * root.s)
    readonly property real bh: Math.round(34 * root.s)
    readonly property real cardRadius: Lithic.cornerRadius(LithicTokens.cut.mid * root.s, barCard.width, barCard.height, "fluent")
    readonly property real btnRadius: Lithic.cornerRadius(LithicTokens.cut.small * root.s, root.bw, root.bh, "fluent")

    readonly property real topReserve: barCard.height + Math.round(24 * root.s)
    readonly property real bottomReserve: Math.round(16 * root.s)

    property real enter: 0
    Behavior on enter {
        id: enterMotion
        NumberAnimation {
            duration: GameBarTone.dur(enterMotion.targetValue > 0.5 ? 240 : 140)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: enterMotion.targetValue > 0.5 ? GameBarTone.fluentIn : GameBarTone.fluentOut
        }
    }
    Component.onCompleted: root.enter = Qt.binding(() => root.deck.shown ? 1 : 0)

    Item {
        id: barCard
        readonly property real lithicScale: root.s
        readonly property real restY: Math.round(14 * root.s)
        width: Math.min(root.width - Math.round(32 * root.s), Math.ceil(barRow.implicitWidth + 16 * root.s))
        height: Math.round(48 * root.s)
        x: Math.round((root.width - width) / 2)
        y: barCard.restY - Math.round(12 * root.s) * (1 - root.enter)
        opacity: root.enter
        enabled: root.deck.shown

        MouseArea { anchors.fill: parent; hoverEnabled: true }

        RectangularShadow {
            anchors.fill: parent
            offset.y: 4 * root.s
            blur: 16 * root.s
            radius: root.cardRadius
            color: GameBarTone.shadow
            opacity: 0.72
        }

        // Acrylic body + 1px specular border
        Rectangle {
            anchors.fill: parent
            radius: root.cardRadius
            color: GameBarTone.acrylic
            border.width: 1
            border.color: GameBarTone.specular
            antialiasing: true
        }

        // Crisp 1px top specular highlight sheen (WinUI 3 signature)
        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.leftMargin: Math.round(8 * root.s)
            anchors.rightMargin: Math.round(8 * root.s)
            anchors.topMargin: 1
            height: 1
            color: Lithic.alpha(GameBarTone.ink, GameBarTone.dark ? 0.14 : 0.28)
        }

        Row {
            id: barRow
            anchors.centerIn: parent
            spacing: Math.round(6 * root.s)

            // Widget button bank with gliding Fluent accent pill
            Item {
                id: widgetBank
                anchors.verticalCenter: parent.verticalCenter
                width: widgetRow.implicitWidth
                height: root.bh
                property Item focusBtn: null

                Row {
                    id: widgetRow
                    spacing: Math.round(2 * root.s)

                    Repeater {
                        model: root.deck.cards
                        delegate: Item {
                            id: fBtn
                            required property var modelData
                            readonly property bool on: root.deck.activeIds.indexOf(fBtn.modelData.id) !== -1
                            readonly property bool pinned: GameBarStore.isPinned(fBtn.modelData.id)

                            width: root.bw
                            height: root.bh

                            Rectangle {
                                anchors.fill: parent
                                radius: root.btnRadius
                                color: fBtn.on ? GameBarTone.hoverWash
                                    : (fArea.pressed ? GameBarTone.pressWash
                                    : (fArea.containsMouse ? GameBarTone.hoverWash : "transparent"))
                                border.width: fBtn.on ? 1 : 0
                                border.color: Lithic.alpha(GameBarTone.ink, 0.08)
                                Behavior on color { ColorAnimation { duration: GameBarTone.dur(83) } }
                            }

                            // Active top subtle dot or bottom indicator
                            Rectangle {
                                visible: fBtn.on && widgetBank.focusBtn !== fBtn
                                anchors.horizontalCenter: parent.horizontalCenter
                                anchors.bottom: parent.bottom
                                anchors.bottomMargin: Math.round(2 * root.s)
                                width: Math.round(8 * root.s)
                                height: Math.max(2, Math.round(2 * root.s))
                                radius: height / 2
                                color: Lithic.alpha(GameBarTone.select, 0.65)
                            }

                            Rectangle {
                                visible: fBtn.pinned
                                anchors.right: parent.right
                                anchors.top: parent.top
                                anchors.margins: Math.round(4 * root.s)
                                width: Math.round(4 * root.s)
                                height: width
                                radius: width / 2
                                color: GameBarTone.gold
                            }

                            GameBarGlyph {
                                anchors.centerIn: parent
                                symbol: fBtn.modelData.glyph ? "" : fBtn.modelData.symbol
                                brand: fBtn.modelData.glyph || ""
                                size: 17
                                ink: fBtn.on ? GameBarTone.ink : GameBarTone.ink2
                            }

                            MouseArea {
                                id: fArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onEntered: widgetBank.focusBtn = fBtn
                                onExited: if (widgetBank.focusBtn === fBtn) widgetBank.focusBtn = null
                                onClicked: root.deck.picked(fBtn.modelData.id)
                            }

                            Accessible.role: Accessible.Button
                            Accessible.name: fBtn.modelData.label
                        }
                    }
                }

                FluentIndicator { at: widgetBank.focusBtn }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 1
                height: Math.round(22 * root.s)
                color: GameBarTone.line
            }

            // Arrangement group with its own gliding Fluent accent pill
            Item {
                id: arrBank
                anchors.verticalCenter: parent.verticalCenter
                width: arrRow.implicitWidth
                height: root.bh
                property Item currentBtn: null

                Row {
                    id: arrRow
                    spacing: Math.round(2 * root.s)

                    Repeater {
                        model: [
                            { id: "wings", label: I18n.tr("Wings") },
                            { id: "grid", label: I18n.tr("Grid") },
                            { id: "focus", label: I18n.tr("Focus") }
                        ]
                        delegate: Item {
                            id: aBtn
                            required property var modelData
                            readonly property bool cur: root.deck.arrangement === modelData.id
                            width: Math.ceil(aLbl.implicitWidth + 16 * root.s)
                            height: root.bh

                            onCurChanged: if (cur) arrBank.currentBtn = aBtn
                            Component.onCompleted: if (cur) arrBank.currentBtn = aBtn

                            Rectangle {
                                anchors.fill: parent
                                radius: root.btnRadius
                                color: cur ? GameBarTone.hoverWash
                                    : (aArea.containsMouse ? GameBarTone.hoverWash : "transparent")
                                Behavior on color { ColorAnimation { duration: GameBarTone.dur(83) } }
                            }

                            Label {
                                id: aLbl
                                anchors.centerIn: parent
                                text: modelData.label
                                typeRole: "caption"
                                font.weight: cur ? Font.DemiBold : Font.Normal
                                ink: cur ? GameBarTone.ink : GameBarTone.ink2
                            }

                            MouseArea {
                                id: aArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.deck.arrangeRequested(modelData.id)
                            }
                        }
                    }
                }

                FluentIndicator { at: arrBank.currentBtn }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 1
                height: Math.round(22 * root.s)
                color: GameBarTone.line
            }

            // Vitals + clock
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(8 * root.s)

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("CPU %1%").arg(Math.round(Sysinfo.monitor.cpuPercent))
                    typeRole: "caption"
                    inkRole: "fg2"
                    numeric: true
                }

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.deck.clock
                    typeRole: "label"
                    font.weight: Font.DemiBold
                    ink: GameBarTone.ink
                    numeric: true
                }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 1
                height: Math.round(22 * root.s)
                color: GameBarTone.line
            }

            // Snap, Unpin, Settings, Close
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(2 * root.s)

                Item {
                    visible: root.deck.canUndoLayout
                    width: root.bw; height: root.bh
                    Rectangle {
                        anchors.fill: parent; radius: root.btnRadius
                        color: flUndo.containsMouse ? GameBarTone.hoverWash : "transparent"
                    }
                    Glyph { anchors.centerIn: parent; name: "undo"; size: 17; ink: GameBarTone.goldInk }
                    MouseArea { id: flUndo; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deck.undoRequested() }
                    Accessible.role: Accessible.Button
                    Accessible.name: I18n.tr("Restore previous card layout")
                }

                Item {
                    width: root.bw; height: root.bh
                    Rectangle {
                        anchors.fill: parent; radius: root.btnRadius
                        color: root.deck.snapping ? GameBarTone.hoverWash
                            : (flSnap.containsMouse ? GameBarTone.hoverWash : "transparent")
                    }
                    Glyph {
                        anchors.centerIn: parent; name: "grid_on"; size: 17
                        ink: root.deck.snapping ? GameBarTone.select : GameBarTone.ink2
                    }
                    MouseArea { id: flSnap; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deck.snapToggled() }
                }

                Item {
                    visible: root.deck.pinnedCount > 0
                    width: root.bw; height: root.bh
                    Rectangle {
                        anchors.fill: parent; radius: root.btnRadius
                        color: flUnpin.containsMouse ? GameBarTone.hoverWash : "transparent"
                    }
                    Glyph { anchors.centerIn: parent; name: "keep_off"; size: 17; ink: GameBarTone.goldInk }
                    MouseArea { id: flUnpin; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deck.unpinRequested() }
                }

                Item {
                    width: root.bw; height: root.bh
                    Rectangle {
                        anchors.fill: parent; radius: root.btnRadius
                        color: flSet.containsMouse ? GameBarTone.hoverWash : "transparent"
                    }
                    Glyph { anchors.centerIn: parent; name: "tune"; size: 17; ink: GameBarTone.ink2 }
                    MouseArea { id: flSet; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deck.settingsRequested() }
                }

                Item {
                    width: root.bw; height: root.bh
                    Rectangle {
                        anchors.fill: parent; radius: root.btnRadius
                        color: flClose.containsMouse ? GameBarTone.danger : "transparent"
                        Behavior on color { ColorAnimation { duration: GameBarTone.dur(83) } }
                    }
                    Glyph {
                        anchors.centerIn: parent; name: "close"; size: 16
                        ink: flClose.containsMouse ? GameBarTone.dangerInk : GameBarTone.ink2
                    }
                    MouseArea { id: flClose; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deck.closeRequested() }
                }
            }
        }
    }
}
