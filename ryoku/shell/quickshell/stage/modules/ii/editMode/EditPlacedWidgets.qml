pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import stage.services
import stage.modules.common

// What is on this desktop already, above the catalogue: a tile per placed
// widget with where it sits in the scene. A tap selects it on the desktop,
// where its bar offers the rest; a double tap opens its settings.
Item {
    id: placed

    property var provider: Config.widgetProvider
    readonly property var ids: placed.provider ? placed.provider.placedIds : []
    readonly property int columns: placed.width >= 300 ? 2 : 1

    implicitHeight: placed.ids.length === 0 ? 0 : column.implicitHeight + LithicTokens.space.s4
    visible: placed.ids.length > 0

    Column {
        id: column
        width: parent.width
        spacing: LithicTokens.space.s2

        Row {
            spacing: LithicTokens.space.s2
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: Translation.tr("On the desktop")
                color: Lithic.fg
                font.family: Lithic.font.sans
                font.pixelSize: 14
                font.weight: Font.DemiBold
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: "" + placed.ids.length
                color: Lithic.fg3
                font.family: Lithic.font.mono
                font.pixelSize: 12
            }
        }

        Grid {
            id: grid
            width: parent.width
            columns: placed.columns
            columnSpacing: LithicTokens.space.s2
            rowSpacing: LithicTokens.space.s2

            Repeater {
                model: placed.ids

                Item {
                    id: tile
                    required property string modelData
                    required property int index
                    readonly property bool selected: placed.provider && placed.provider.selectedId === tile.modelData
                    readonly property bool hovered: tileHover.hovered
                    readonly property string note: placed.provider ? placed.provider.placeNoteFor(tile.modelData) : ""
                    readonly property var planes: Lithic.planes()

                    width: (grid.width - grid.columnSpacing * (placed.columns - 1)) / placed.columns
                    height: 52
                    Accessible.role: Accessible.Button
                    Accessible.name: label.text

                    // Tiles arrive one after another.
                    opacity: 0
                    Component.onCompleted: arrive.start()
                    NumberAnimation {
                        id: arrive
                        target: tile
                        property: "opacity"
                        to: 1
                        duration: Lithic.duration(LithicTokens.motion.select)
                        easing.type: Easing.OutCubic
                    }

                    CutRect {
                        id: plate
                        width: parent.width
                        height: parent.height
                        y: tile.hovered && !tileTap.pressed ? -2 : 0
                        scale: tileTap.pressed ? 0.97 : 1
                        cut: LithicTokens.cut.small
                        fill: tile.selected ? Lithic.alpha(Lithic.gold, 0.14)
                            : tile.hovered ? Lithic.hoverPlane(tile.planes.card, 1) : tile.planes.card
                        strokeWidth: tile.selected ? 1.5 : 1
                        strokeColor: tile.selected ? Lithic.gold
                            : tile.planes.cardStroke !== "transparent" ? tile.planes.cardStroke : Lithic.alpha(Lithic.fg, 0.08)
                        ChiselNumberBehavior on y { duration: LithicTokens.motion.hoverIn }
                        ChiselNumberBehavior on scale { duration: LithicTokens.motion.press }
                        ChiselColorBehavior on fill { duration: LithicTokens.motion.hoverIn }

                        CutRect {
                            id: well
                            x: LithicTokens.space.s2
                            anchors.verticalCenter: parent.verticalCenter
                            width: 34
                            height: 34
                            cut: LithicTokens.cut.token + 1
                            fill: tile.selected ? Lithic.gold : Lithic.alpha(Lithic.fg, 0.07)
                            ChiselColorBehavior on fill { duration: LithicTokens.motion.select }
                            Glyph {
                                anchors.centerIn: parent
                                name: placed.provider ? placed.provider.glyphFor(tile.modelData) : "widgets"
                                size: 18
                                ink: tile.selected ? Lithic.onGold : Lithic.fg
                            }
                        }
                        Column {
                            anchors.left: well.right
                            anchors.leftMargin: LithicTokens.space.s2
                            anchors.right: parent.right
                            anchors.rightMargin: LithicTokens.space.s2
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 1
                            Text {
                                id: label
                                width: parent.width
                                text: placed.provider ? placed.provider.labelFor(tile.modelData) : tile.modelData
                                color: Lithic.fg
                                elide: Text.ElideRight
                                font.family: Lithic.font.sans
                                font.pixelSize: 13
                                font.weight: Font.DemiBold
                            }
                            Text {
                                visible: tile.note !== ""
                                width: parent.width
                                text: tile.note
                                color: placed.provider && placed.provider.isFront(tile.modelData) ? Lithic.gold : Lithic.fg3
                                elide: Text.ElideRight
                                font.family: Lithic.font.sans
                                font.pixelSize: 11
                            }
                        }
                    }

                    HoverHandler {
                        id: tileHover
                        cursorShape: Qt.PointingHandCursor
                    }
                    TapHandler {
                        id: tileTap
                        onTapped: placed.provider.select(tile.modelData)
                        onDoubleTapped: placed.provider.openSettings(tile.modelData)
                    }
                }
            }
        }

        Text {
            width: parent.width
            text: Translation.tr("Click one to select it on the desktop, double-click for its settings.")
            color: Lithic.fg3
            wrapMode: Text.WordWrap
            font.family: Lithic.font.sans
            font.pixelSize: 11
        }
    }
}
