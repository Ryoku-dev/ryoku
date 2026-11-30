pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "../visualizer/Singletons" as VizCfg

// The visualizers on this desktop as a shelf: a card per instance drawn in its
// own look, the one being edited in gold, and a card that adds another. The
// switch shows or hides them all.
Item {
    id: shelf

    property var provider: null

    signal chose(string instanceId)
    signal added()
    signal shownToggled()

    readonly property var cfg: VizCfg.Config
    readonly property bool full: shelf.cfg.count >= shelf.cfg.maxVisualizers
    readonly property int columns: shelf.width >= 330 ? 3 : 2
    readonly property real cardWidth: (shelf.width - grid.columnSpacing * (shelf.columns - 1)) / shelf.columns

    implicitHeight: column.implicitHeight

    Column {
        id: column
        width: parent.width
        spacing: LithicTokens.space.s3

        Item {
            width: parent.width
            height: 32
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: LithicTokens.space.s2
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("On the desktop")
                    color: Lithic.fg
                    font.family: Lithic.font.sans
                    font.pixelSize: 14
                    font.weight: Font.DemiBold
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("%1 of %2").arg(shelf.cfg.count).arg(shelf.cfg.maxVisualizers)
                    color: Lithic.fg3
                    font.family: Lithic.font.mono
                    font.pixelSize: 12
                }
            }
            Row {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: LithicTokens.space.s2
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: shelf.cfg.enabled ? I18n.tr("Shown") : I18n.tr("Hidden")
                    color: Lithic.fg2
                    font.family: Lithic.font.sans
                    font.pixelSize: 12
                }
                Toggle {
                    anchors.verticalCenter: parent.verticalCenter
                    checked: shelf.cfg.enabled
                    onToggled: shelf.shownToggled()
                }
            }
        }

        Grid {
            id: grid
            width: parent.width
            columns: shelf.columns
            columnSpacing: LithicTokens.space.s2
            rowSpacing: LithicTokens.space.s2
            opacity: shelf.cfg.enabled ? 1 : 0.55
            ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }

            Repeater {
                model: shelf.cfg.count

                Item {
                    id: card
                    required property int index
                    readonly property string instanceId: shelf.cfg.idAt(card.index)
                    readonly property var entry: shelf.cfg.dataAt(card.index) || ({})
                    readonly property string look: String(card.entry.style || "bars")
                    readonly property bool current: shelf.cfg.active === card.index
                    readonly property bool hovered: cardHover.hovered
                    readonly property var planes: Lithic.planes()

                    width: shelf.cardWidth
                    height: 92
                    Accessible.role: Accessible.Button
                    Accessible.name: I18n.tr("Visualizer %1").arg(shelf.cfg.labelAt(card.index))

                    CutRect {
                        id: plate
                        width: parent.width
                        height: parent.height
                        y: card.hovered && !cardTap.pressed ? -2 : 0
                        scale: cardTap.pressed ? 0.97 : 1
                        cut: LithicTokens.cut.small
                        fill: card.current ? Lithic.alpha(Lithic.gold, 0.13)
                            : card.hovered ? Lithic.hoverPlane(card.planes.card, 1) : card.planes.card
                        strokeWidth: card.current ? 1.5 : 1
                        strokeColor: card.current ? Lithic.gold
                            : card.planes.cardStroke !== "transparent" ? card.planes.cardStroke : Lithic.alpha(Lithic.fg, 0.08)
                        ChiselNumberBehavior on y { duration: LithicTokens.motion.hoverIn }
                        ChiselNumberBehavior on scale { duration: LithicTokens.motion.press }
                        ChiselColorBehavior on fill { duration: LithicTokens.motion.hoverIn }

                        // The look's own silhouette, inked in the reader's colours.
                        Canvas {
                            id: art
                            visible: false
                            x: LithicTokens.space.s3
                            y: LithicTokens.space.s3
                            width: parent.width - LithicTokens.space.s3 * 2
                            height: 38
                            onPaint: {
                                const c = getContext("2d");
                                c.reset();
                                VizStyles.draw(c, card.look, width, height, 1, 0.5);
                            }
                            Component.onCompleted: requestPaint()
                            Connections {
                                target: card
                                function onLookChanged() { art.requestPaint() }
                            }
                        }
                        MultiEffect {
                            source: art
                            x: art.x
                            y: art.y
                            width: art.width
                            height: art.height
                            colorization: 1
                            colorizationColor: card.current ? Lithic.gold : Lithic.fg
                        }

                        Row {
                            x: LithicTokens.space.s3
                            anchors.bottom: parent.bottom
                            anchors.bottomMargin: LithicTokens.space.s3
                            spacing: LithicTokens.space.s2
                            CutRect {
                                anchors.verticalCenter: parent.verticalCenter
                                width: 22
                                height: 20
                                cut: LithicTokens.cut.token
                                fill: card.current ? Lithic.gold : Lithic.alpha(Lithic.fg, 0.09)
                                Text {
                                    anchors.centerIn: parent
                                    text: shelf.cfg.labelAt(card.index)
                                    color: card.current ? Lithic.onGold : Lithic.fg
                                    font.family: Lithic.font.mono
                                    font.pixelSize: 11
                                    font.weight: Font.Bold
                                }
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                width: card.width - 22 - LithicTokens.space.s3 * 2 - LithicTokens.space.s2
                                text: card.look.charAt(0).toUpperCase() + card.look.slice(1)
                                color: card.current ? Lithic.fg : Lithic.fg2
                                elide: Text.ElideRight
                                font.family: Lithic.font.sans
                                font.pixelSize: 12
                                font.weight: Font.DemiBold
                            }
                        }

                        // Take this one off the desktop; one Ctrl+Z brings it back.
                        Item {
                            anchors.right: parent.right
                            anchors.top: parent.top
                            anchors.margins: LithicTokens.space.s1
                            width: 24
                            height: 24
                            visible: !!shelf.provider
                            opacity: card.hovered ? 1 : 0
                            ChiselNumberBehavior on opacity { duration: LithicTokens.motion.hoverIn }
                            CutRect {
                                anchors.fill: parent
                                cut: LithicTokens.cut.token
                                fill: removeHover.hovered ? Lithic.alpha(Lithic.jasper, 0.2) : "transparent"
                            }
                            Glyph {
                                anchors.centerIn: parent
                                name: "close"
                                size: 15
                                ink: removeHover.hovered ? Lithic.jasper : Lithic.fg2
                            }
                            HoverHandler {
                                id: removeHover
                                cursorShape: Qt.PointingHandCursor
                            }
                            TapHandler {
                                onTapped: shelf.provider.takeOff("visualizer:" + card.instanceId)
                            }
                        }
                    }

                    HoverHandler {
                        id: cardHover
                        cursorShape: Qt.PointingHandCursor
                    }
                    TapHandler {
                        id: cardTap
                        onTapped: shelf.chose(card.instanceId)
                    }
                }
            }

            // Another visualizer, or word that the desktop holds as many as it can.
            Item {
                id: addCard
                readonly property bool hovered: addHover.hovered && !shelf.full
                width: shelf.cardWidth
                height: 92
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Add a visualizer")

                CutRect {
                    width: parent.width
                    height: parent.height
                    y: addCard.hovered && !addTap.pressed ? -2 : 0
                    scale: addTap.pressed ? 0.97 : 1
                    cut: LithicTokens.cut.small
                    fill: addCard.hovered ? Lithic.alpha(Lithic.gold, 0.1) : "transparent"
                    strokeWidth: 1
                    strokeColor: addCard.hovered ? Lithic.gold : Lithic.alpha(Lithic.fg, 0.22)
                    opacity: shelf.full ? Lithic.disabledOpacity : 1
                    ChiselNumberBehavior on y { duration: LithicTokens.motion.hoverIn }
                    ChiselNumberBehavior on scale { duration: LithicTokens.motion.press }
                    ChiselColorBehavior on fill { duration: LithicTokens.motion.hoverIn }

                    Column {
                        anchors.centerIn: parent
                        spacing: LithicTokens.space.s1
                        Glyph {
                            anchors.horizontalCenter: parent.horizontalCenter
                            name: "add"
                            size: 22
                            ink: addCard.hovered ? Lithic.gold : Lithic.fg2
                            rotation: addCard.hovered ? 90 : 0
                            Behavior on rotation {
                                NumberAnimation { duration: Lithic.duration(LithicTokens.motion.select); easing.type: Easing.OutCubic }
                            }
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: shelf.full ? I18n.tr("Four is the most") : I18n.tr("Add a visualizer")
                            color: addCard.hovered ? Lithic.fg : Lithic.fg2
                            font.family: Lithic.font.sans
                            font.pixelSize: 12
                            font.weight: Font.DemiBold
                        }
                    }
                }
                HoverHandler {
                    id: addHover
                    cursorShape: shelf.full ? Qt.ArrowCursor : Qt.PointingHandCursor
                }
                TapHandler {
                    id: addTap
                    enabled: !shelf.full
                    onTapped: shelf.added()
                }
            }
        }
    }
}
