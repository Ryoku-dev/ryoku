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
    readonly property real s: Math.min(root.deck.s, root.width > 0 ? Math.max(0.55, (root.width - 64) / 860) : root.deck.s)
    readonly property real pad: Math.round(12 * root.s)
    readonly property real cardRadius: Lithic.cornerRadius(LithicTokens.cut.large * root.s, card.width, card.height, "adwaita")
    readonly property real tileRadius: Lithic.cornerRadius(LithicTokens.cut.mid * root.s, 68 * root.s, 54 * root.s, "adwaita")
    readonly property real gap: Math.round(10 * root.s)

    readonly property real topReserve: Math.round(20 * root.s)
    readonly property real bottomReserve: card.height + Math.round(38 * root.s)

    property real appear: 0
    Behavior on appear {
        NumberAnimation {
            duration: GameBarTone.dur(200)
            easing.type: Easing.OutQuad
        }
    }
    Component.onCompleted: root.appear = Qt.binding(() => root.deck.shown ? 1 : 0)

    Item {
        id: card
        readonly property real lithicScale: root.s
        readonly property real restY: root.height - height - Math.round(28 * root.s)
        width: Math.min(root.width - Math.round(48 * root.s),
            Math.ceil(Math.max(tilesRow.implicitWidth, lowerRow.implicitWidth) + root.pad * 2))
        height: Math.ceil(tilesRow.implicitHeight + root.gap + lowerBar.height + root.pad * 2)
        x: Math.round((root.width - width) / 2)
        y: card.restY + Math.round(16 * root.s) * (1 - root.appear)
        opacity: root.appear
        enabled: root.deck.shown

        MouseArea { anchors.fill: parent; hoverEnabled: true }

        RectangularShadow {
            anchors.fill: parent
            offset.y: 4 * root.s
            blur: 18 * root.s
            radius: root.cardRadius
            color: GameBarTone.shadow
            opacity: 0.72
        }

        Rectangle {
            anchors.fill: parent
            radius: root.cardRadius
            color: GameBarTone.overlay
            border.width: Math.max(1, Math.round(root.s))
            border.color: GameBarTone.line
            antialiasing: true
        }

        // Upper tier: GNOME big rounded icon + label toggle tiles
        Row {
            id: tilesRow
            anchors.horizontalCenter: parent.horizontalCenter
            y: root.pad
            spacing: Math.round(4 * root.s)

            Repeater {
                model: root.deck.cards
                delegate: Item {
                    id: tile
                    required property var modelData
                    readonly property bool on: root.deck.activeIds.indexOf(tile.modelData.id) !== -1
                    readonly property bool pinned: GameBarStore.isPinned(tile.modelData.id)

                    width: Math.max(Math.round(68 * root.s), Math.ceil(tileLbl.implicitWidth + 14 * root.s))
                    height: Math.round(54 * root.s)

                    Rectangle {
                        anchors.fill: parent
                        radius: root.tileRadius
                        color: tile.on
                            ? (tileArea.containsMouse ? Lithic.alpha(GameBarTone.ink, 0.22) : Lithic.alpha(GameBarTone.ink, 0.16))
                            : (tileArea.pressed ? GameBarTone.pressWash
                            : (tileArea.containsMouse ? GameBarTone.hoverWash : "transparent"))
                        Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                    }

                    // Pinned dot
                    Rectangle {
                        visible: tile.pinned
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: Math.round(6 * root.s)
                        width: Math.round(5 * root.s)
                        height: width
                        radius: width / 2
                        color: GameBarTone.select
                    }

                    Column {
                        anchors.centerIn: parent
                        spacing: Math.round(4 * root.s)

                        GameBarGlyph {
                            anchors.horizontalCenter: parent.horizontalCenter
                            symbol: tile.modelData.glyph ? "" : tile.modelData.symbol
                            brand: tile.modelData.glyph || ""
                            size: 19
                            ink: tile.on ? GameBarTone.ink : GameBarTone.ink2
                        }

                        Label {
                            id: tileLbl
                            anchors.horizontalCenter: parent.horizontalCenter
                            horizontalAlignment: Text.AlignHCenter
                            text: tile.modelData.label
                            typeRole: "caption"
                            font.pixelSize: Math.round(11 * root.s)
                            font.weight: tile.on ? Font.Bold : Font.Normal
                            ink: tile.on ? GameBarTone.ink : GameBarTone.ink2
                        }
                    }

                    MouseArea {
                        id: tileArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.picked(tile.modelData.id)
                    }

                    Accessible.role: Accessible.Button
                    Accessible.name: tile.modelData.label
                }
            }
        }

        // Lower tier: linked group on left, GNOME shutter ring in center, vitals on right
        Item {
            id: lowerBar
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: root.pad
            anchors.rightMargin: root.pad
            y: tilesRow.y + tilesRow.height + root.gap
            height: Math.round(46 * root.s)

            // Hidden width probe for card sizing
            Row {
                id: lowerRow
                visible: false
                spacing: Math.round(28 * root.s)
                Item { width: leftGrp.implicitWidth; height: 1 }
                Item { width: shutter.width; height: 1 }
                Item { width: rightGrp.implicitWidth; height: 1 }
            }

            // Left: linked layout buttons + snap + settings
            Row {
                id: leftGrp
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(8 * root.s)

                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.max(1, Math.round(root.s))

                    Repeater {
                        model: [
                            { id: "wings", label: I18n.tr("Wings") },
                            { id: "grid", label: I18n.tr("Grid") },
                            { id: "focus", label: I18n.tr("Focus") }
                        ]
                        delegate: Item {
                            required property var modelData
                            required property int index
                            readonly property bool cur: root.deck.arrangement === modelData.id
                            readonly property real r: Lithic.cornerRadius(LithicTokens.cut.small * root.s, width, height, "adwaita")
                            width: Math.ceil(lnkLbl.implicitWidth + 18 * root.s)
                            height: Math.round(30 * root.s)

                            Rectangle {
                                anchors.fill: parent
                                color: cur ? Lithic.alpha(GameBarTone.ink, 0.18)
                                    : (lnkArea.containsMouse ? Lithic.alpha(GameBarTone.ink, 0.11) : Lithic.alpha(GameBarTone.ink, 0.06))
                                topLeftRadius: index === 0 ? r : 0
                                bottomLeftRadius: index === 0 ? r : 0
                                topRightRadius: index === 2 ? r : 0
                                bottomRightRadius: index === 2 ? r : 0
                                Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                            }
                            Label {
                                id: lnkLbl
                                anchors.centerIn: parent
                                text: modelData.label
                                typeRole: "caption"
                                font.weight: cur ? Font.DemiBold : Font.Normal
                                ink: GameBarTone.ink
                            }
                            MouseArea {
                                id: lnkArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.deck.arrangeRequested(modelData.id)
                            }
                        }
                    }
                }

                Rectangle {
                    visible: root.deck.canUndoLayout
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(30 * root.s)
                    height: width
                    radius: width / 2
                    color: adUndoArea.containsMouse ? GameBarTone.hoverWash : Lithic.alpha(GameBarTone.ink, 0.08)
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                    Glyph { anchors.centerIn: parent; name: "undo"; size: 16; ink: GameBarTone.ink }
                    MouseArea {
                        id: adUndoArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.undoRequested()
                    }
                    Accessible.role: Accessible.Button
                    Accessible.name: I18n.tr("Restore previous card layout")
                }

                Rectangle {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(30 * root.s)
                    height: width
                    radius: width / 2
                    color: root.deck.snapping ? Lithic.alpha(GameBarTone.ink, 0.16)
                        : (adSnapArea.containsMouse ? GameBarTone.hoverWash : "transparent")
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                    Glyph { anchors.centerIn: parent; name: "grid_on"; size: 16; ink: GameBarTone.ink }
                    MouseArea {
                        id: adSnapArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.snapToggled()
                    }
                }

                Rectangle {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(30 * root.s)
                    height: width
                    radius: width / 2
                    color: adSetArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                    Glyph { anchors.centerIn: parent; name: "tune"; size: 16; ink: GameBarTone.ink }
                    MouseArea {
                        id: adSetArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.settingsRequested()
                    }
                }
            }

            // Center: iconic GNOME double-ring Shutter button (Game Mode / Stop Recording)
            Item {
                id: shutter
                anchors.centerIn: parent
                width: Math.round(44 * root.s)
                height: width
                readonly property bool rec: Recorder.anyActive || Recorder.countingDown

                Rectangle {
                    anchors.fill: parent
                    radius: width / 2
                    color: "transparent"
                    border.width: Math.round(2.5 * root.s)
                    border.color: GameBarTone.ink
                    antialiasing: true
                }
                Rectangle {
                    anchors.centerIn: parent
                    width: Math.round(34 * root.s) * (shutterArea.pressed ? 0.9 : 1)
                    height: width
                    radius: width / 2
                    color: shutter.rec ? GameBarTone.danger
                        : (Flags.gameMode ? GameBarTone.jade
                        : (shutterArea.containsMouse ? Lithic.mix(GameBarTone.ink, GameBarTone.overlay, 0.14) : GameBarTone.ink))
                    antialiasing: true
                    Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
                    Behavior on width { NumberAnimation { duration: GameBarTone.dur(100); easing.type: Easing.OutQuad } }

                    Glyph {
                        anchors.centerIn: parent
                        name: shutter.rec ? "stop" : "sports_esports"
                        size: 18
                        ink: shutter.rec ? GameBarTone.dangerInk
                            : (Flags.gameMode ? Lithic.inkOn(GameBarTone.jade) : Lithic.inkOn(GameBarTone.ink))
                    }
                }
                MouseArea {
                    id: shutterArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        if (shutter.rec)
                            Recorder.stop();
                        else
                            Toggles.toggleGame();
                    }
                }
                Accessible.role: Accessible.Button
                Accessible.name: shutter.rec ? I18n.tr("Stop recording") : I18n.tr("Game mode")
            }

            // Right: calm vitals, clock, unpin
            Row {
                id: rightGrp
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(10 * root.s)

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("CPU %1%").arg(Math.round(Sysinfo.monitor.cpuPercent))
                    typeRole: "caption"
                    inkRole: "fg2"
                    numeric: true
                }

                Label {
                    visible: StatsFeed.graphics.gpuAvailable
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("GPU %1%").arg(Math.round(StatsFeed.graphics.gpuPercent))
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

                Rectangle {
                    visible: root.deck.pinnedCount > 0
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.ceil(adUnpinLbl.implicitWidth + 14 * root.s)
                    height: Math.round(28 * root.s)
                    radius: height / 2
                    color: adUnpinArea.containsMouse ? Lithic.alpha(GameBarTone.ink, 0.14) : Lithic.alpha(GameBarTone.ink, 0.08)
                    Label {
                        id: adUnpinLbl
                        anchors.centerIn: parent
                        text: I18n.tr("Unpin (%1)").arg(root.deck.pinnedCount)
                        typeRole: "caption"
                        ink: GameBarTone.ink
                    }
                    MouseArea {
                        id: adUnpinArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.unpinRequested()
                    }
                }
            }
        }

        // Iconic GNOME circular Close Orb riding half-outside the top-right corner!
        Item {
            x: card.width - width / 2 - Math.round(4 * root.s)
            y: -height / 2 + Math.round(4 * root.s)
            width: Math.round(32 * root.s)
            height: width

            Rectangle {
                anchors.fill: parent
                radius: width / 2
                color: closeOrbArea.pressed ? Lithic.mix(GameBarTone.stone3, GameBarTone.ink, 0.2)
                    : (closeOrbArea.containsMouse ? Lithic.mix(GameBarTone.stone3, GameBarTone.ink, 0.12) : GameBarTone.stone3)
                border.width: Math.max(1, Math.round(root.s))
                border.color: GameBarTone.line
                antialiasing: true
                Behavior on color { ColorAnimation { duration: GameBarTone.dur(100) } }
            }
            Glyph {
                anchors.centerIn: parent
                name: "close"
                size: 15
                ink: GameBarTone.ink
            }
            MouseArea {
                id: closeOrbArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.deck.closeRequested()
            }
            Accessible.role: Accessible.Button
            Accessible.name: I18n.tr("Close game bar")
        }
    }
}
