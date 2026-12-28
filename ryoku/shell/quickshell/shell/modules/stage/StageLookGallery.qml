pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "kit"

// Every visualizer look as a live tile, drawn by the desktop's own renderer.
// The chosen look plays in gold, a pointed-at one plays too, and the rest hold
// a still frame. The grid fills the page: as many columns as fit, never a
// ragged gap on the right.
Item {
    id: gallery

    property string current: ""

    signal chose(string key)

    readonly property var looks: {
        var out = VizStyles.styles.slice();
        var has = false;
        for (var i = 0; i < out.length; i++)
            if (out[i].key === "stars") has = true;
        if (!has)
            out.push({ key: "stars", kind: "field",
                       what: I18n.tr("A night sky of stars that glow with the music, traced constellations and shooting stars") });
        return out;
    }
    readonly property real gap: LithicTokens.space.s2
    readonly property int columns: Math.max(2, Math.floor((gallery.width + gallery.gap) / (124 + gallery.gap)))
    readonly property real tileWidth: (gallery.width - gallery.gap * (gallery.columns - 1)) / gallery.columns

    implicitHeight: column.implicitHeight

    Column {
        id: column
        width: parent.width
        spacing: LithicTokens.space.s3

        Column {
            width: parent.width
            spacing: 2
            Text {
                text: I18n.tr("Look")
                color: Lithic.fg
                font.family: Lithic.font.sans
                font.pixelSize: 14
                font.weight: Font.DemiBold
            }
            Text {
                width: parent.width
                text: {
                    for (var i = 0; i < gallery.looks.length; i++)
                        if (gallery.looks[i].key === gallery.current)
                            return gallery.looks[i].what;
                    return VizStyles.whatOf(gallery.current);
                }
                color: Lithic.fg2
                wrapMode: Text.WordWrap
                font.family: Lithic.font.sans
                font.pixelSize: 12
            }
        }

        Grid {
            width: parent.width
            columns: gallery.columns
            columnSpacing: gallery.gap
            rowSpacing: gallery.gap

            Repeater {
                model: gallery.looks

                Item {
                    id: tile
                    required property var modelData
                    readonly property string key: String(tile.modelData.key)
                    readonly property bool chosen: tile.key === gallery.current
                    readonly property bool hovered: tileHover.hovered
                    readonly property var planes: Lithic.planes()

                    width: gallery.tileWidth
                    height: 98
                    Accessible.role: Accessible.RadioButton
                    Accessible.name: tile.key
                    Accessible.checked: tile.chosen

                    CutRect {
                        width: parent.width
                        height: parent.height
                        y: tile.hovered && !tileTap.pressed ? -2 : 0
                        scale: tileTap.pressed ? 0.97 : 1
                        cut: LithicTokens.cut.small
                        fill: tile.chosen ? Lithic.alpha(Lithic.gold, 0.12)
                            : tile.hovered ? Lithic.hoverPlane(tile.planes.card, 1) : tile.planes.card
                        strokeWidth: tile.chosen ? 1.5 : 1
                        strokeColor: tile.chosen ? Lithic.gold
                            : tile.planes.cardStroke !== "transparent" ? tile.planes.cardStroke : Lithic.alpha(Lithic.fg, 0.08)
                        ChiselNumberBehavior on y { duration: Lithic.style.motion.hoverIn }
                        ChiselNumberBehavior on scale { duration: Lithic.style.motion.press }
                        ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }

                        Item {
                            x: LithicTokens.space.s2
                            y: LithicTokens.space.s2
                            width: parent.width - LithicTokens.space.s2 * 2
                            height: 56
                            clip: true
                            StageLookPreview {
                                anchors.fill: parent
                                look: tile.key
                                lit: tile.chosen
                                running: tile.chosen || tile.hovered
                            }
                        }

                        Row {
                            x: LithicTokens.space.s3
                            anchors.bottom: parent.bottom
                            anchors.bottomMargin: LithicTokens.space.s2
                            spacing: LithicTokens.space.s2
                            Text {
                                anchors.baseline: kindText.baseline
                                text: tile.key.charAt(0).toUpperCase() + tile.key.slice(1)
                                color: tile.chosen ? Lithic.fg : Lithic.fg2
                                font.family: Lithic.font.sans
                                font.pixelSize: 12
                                font.weight: Font.DemiBold
                            }
                            Text {
                                id: kindText
                                text: String(tile.modelData.kind)
                                color: Lithic.fg3
                                font.family: Lithic.font.mono
                                font.pixelSize: 10
                            }
                        }
                    }

                    HoverHandler {
                        id: tileHover
                        cursorShape: Qt.PointingHandCursor
                    }
                    TapHandler {
                        id: tileTap
                        onTapped: gallery.chose(tile.key)
                    }
                }
            }
        }
    }
}
