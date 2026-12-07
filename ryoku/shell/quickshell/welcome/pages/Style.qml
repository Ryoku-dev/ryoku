pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// the four looks every Ryoku app wears, each tile a small window of real controls drawn in its
// look. Choosing one writes theme.design and this window re-dresses in it at once, so every
// tile is itself drawn in the look in use; one liquid plate marks the desktop's choice
Item {
    id: root

    required property var host

    readonly property var styles: [
        { id: "lithic", name: I18n.tr("Lithic"), line: I18n.tr("Cut corners, hairlines, one colour for the action.") },
        { id: "material", name: I18n.tr("Material"), line: I18n.tr("Pill buttons and soft tonal cards.") },
        { id: "adwaita", name: I18n.tr("Adwaita"), line: I18n.tr("GNOME's rounded cards and soft buttons.") },
        { id: "fluent", name: I18n.tr("Fluent"), line: I18n.tr("Small corners, layered outlined surfaces.") }
    ]
    readonly property var planes: Lithic.planes()
    readonly property int markedIndex: root.styles.findIndex(s => s.id === root.host.design)

    function enter() {
        hero.develop();
        tategaki.enter();
        head.enter();
        colourRise.play();
        markRise.play();
        for (let i = 0; i < tiles.count; i++) {
            const tile = tiles.itemAt(i);
            if (tile)
                tile.rise.play();
        }
    }

    // the page's kanji stands faint behind the figure's shoulder
    Tategaki {
        id: tategaki
        x: Math.max(0, hero.width - tategaki.width + 12)
        y: 0
        size: 110
        text: "形"
    }

    Hero {
        id: hero
        x: 0
        y: 0
        width: Math.round(root.width * 0.22)
        height: root.height
        figure: "hercules"
        pointer: root.host.pointer
        scan: root.host.scan
    }

    Item {
        id: side
        x: hero.width + 40
        y: 0
        width: Math.max(0, root.width - side.x)
        height: root.height

        Head {
            id: head
            x: 0
            y: 0
            // the colour choice stands at the head's right, so the lead wraps short of it
            width: Math.max(0, side.width - colourPick.width - 32)
            number: "04"
            title: I18n.tr("Pick a style")
            lead: I18n.tr("Four looks for every Ryoku app, in Ryoku's colours or your wallpaper's.")
        }

        // where the colours come from, beside the looks: Ryoku's own or the wallpaper's
        Column {
            id: colourPick
            anchors.right: parent.right
            y: Math.max(0, head.y + head.height - colourPick.height)
            width: colourChoice.implicitWidth
            spacing: 8

            Label {
                text: I18n.tr("Colours")
                typeRole: "mono"
                inkRole: "fg3"
            }

            Segmented {
                id: colourChoice
                width: colourPick.width
                accessibleName: I18n.tr("Colours")
                model: [I18n.tr("Ryoku"), I18n.tr("Wallpaper")]
                onActivated: index => root.host.chooseColours(index === 1 ? "wallpaper" : "ryoku")
            }

            // the selection follows the setting, also when a notice's Undo puts it back
            Binding {
                target: colourChoice
                property: "currentIndex"
                value: root.host.colours === "wallpaper" ? 1 : 0
            }
        }

        Reveal {
            id: colourRise
            item: colourPick
            order: 2
        }

        Item {
            id: grid

            // the plate stands this far outside the tile it marks
            readonly property real pad: 6
            readonly property real gap: 16
            readonly property real tileWidth: Math.max(0, (grid.width - grid.pad * 2 - grid.gap) / 2)
            readonly property real tileHeight: Math.max(0, (grid.height - grid.pad * 2 - grid.gap) / 2)

            x: 0
            y: head.height + 24
            width: side.width
            height: Math.max(0, side.height - grid.y)

            // it glides along the row like liquid; a change of row settles on the chisel curve
            LiquidMark {
                id: mark
                visible: root.markedIndex >= 0
                key: root.host.design
                vertical: false
                targetX: root.markedIndex >= 0 ? (root.markedIndex % 2) * (grid.tileWidth + grid.gap) : 0
                targetY: root.markedIndex >= 0 ? Math.floor(root.markedIndex / 2) * (grid.tileHeight + grid.gap) : 0
                targetWidth: root.markedIndex >= 0 ? grid.tileWidth + grid.pad * 2 : 0
                targetHeight: grid.tileHeight + grid.pad * 2
                cut: LithicTokens.cut.large
                fill: Lithic.container
                strokeColor: Lithic.sel
                strokeWidth: 1.5
                Behavior on targetY {
                    enabled: mark.visible
                    NumberAnimation {
                        duration: Lithic.duration(LithicTokens.motion.glide)
                        easing.type: Easing.BezierSpline
                        easing.bezierCurve: Lithic.curve
                    }
                }
            }

            Reveal {
                id: markRise
                item: mark
                order: 3
            }

            Repeater {
                id: tiles
                model: root.styles

                delegate: T.AbstractButton {
                    id: tile

                    required property int index
                    required property var modelData
                    readonly property string styleId: tile.modelData.id
                    readonly property bool inUse: root.host.design === tile.styleId
                    readonly property bool lit: cover.containsMouse || tile.visualFocus
                    readonly property real inner: 12
                    readonly property real textHeight: nameRow.height + 2 + lineLabel.height
                    readonly property Reveal rise: Reveal {
                        item: tile
                        order: 3 + tile.index
                    }

                    function choose() {
                        if (!tile.inUse)
                            root.host.chooseDesign(tile.styleId);
                    }

                    x: grid.pad + (tile.index % 2) * (grid.tileWidth + grid.gap)
                    y: grid.pad + Math.floor(tile.index / 2) * (grid.tileHeight + grid.gap)
                    width: grid.tileWidth
                    height: grid.tileHeight
                    padding: 0
                    // the pointer is the cover's, so the sample controls under it never react
                    hoverEnabled: false
                    focusPolicy: Qt.StrongFocus
                    text: tile.modelData.name
                    Accessible.role: Accessible.RadioButton
                    Accessible.name: tile.modelData.name
                    Accessible.description: tile.modelData.line
                    Accessible.checked: tile.inUse
                    onClicked: tile.choose()
                    Keys.onReturnPressed: tile.choose()
                    Keys.onEnterPressed: tile.choose()

                    background: null

                    contentItem: Item {
                        FocusRing {
                            x: -outset
                            y: -outset
                            width: tile.width + outset * 2
                            height: tile.height + outset * 2
                            cut: LithicTokens.cut.large
                            keyboardFocusVisible: tile.visualFocus
                        }

                        CutRect {
                            id: face
                            width: tile.width
                            height: tile.height
                            cut: LithicTokens.cut.large
                            fill: tile.lit ? Lithic.hoverPlane(root.planes.card) : root.planes.card
                            strokeWidth: 1
                            strokeColor: Qt.colorEqual(root.planes.cardStroke, "transparent") ? Lithic.alpha(Lithic.vein, 0.6) : root.planes.cardStroke
                            Behavior on fill {
                                ColorAnimation {
                                    duration: Lithic.duration(tile.lit ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut)
                                    easing.type: Easing.OutCubic
                                }
                            }

                            // a small window drawn in this look: real controls on its own planes
                            DesignScope {
                                id: sample

                                readonly property var r: {
                                    Lithic.source;
                                    Lithic.mode;
                                    Lithic.contrast;
                                    Lithic.tint;
                                    return Lithic.rolesFor(sample.lithicDesign);
                                }
                                readonly property var p: Lithic.planes(sample.lithicDesign, sample.r)
                                // the controls draw smaller in a short tile, never below readable
                                property real lithicScale: Math.max(0.62, Math.min(0.86, sample.height / 150))

                                lithicDesign: tile.styleId
                                x: tile.inner
                                y: tile.inner
                                width: Math.max(0, face.width - tile.inner * 2)
                                height: Math.max(0, face.height - tile.inner * 2 - 10 - tile.textHeight)

                                CutRect {
                                    id: frame
                                    anchors.fill: parent
                                    cut: LithicTokens.cut.mid
                                    fill: sample.p.side
                                    strokeWidth: 1
                                    strokeColor: Lithic.alpha(sample.r.fg, 0.1)

                                    // a sidebar of three quiet lines, the first one chosen
                                    Column {
                                        id: rail
                                        x: 10
                                        y: 12
                                        width: Math.round(frame.width * 0.16)
                                        spacing: 7
                                        Repeater {
                                            model: 3
                                            delegate: CutRect {
                                                required property int index
                                                width: rail.width * (index === 0 ? 1 : 0.7)
                                                height: 6
                                                cut: LithicTokens.cut.token
                                                fill: index === 0 ? Lithic.alpha(sample.r.fg, 0.4) : Lithic.alpha(sample.r.fg, 0.14)
                                            }
                                        }
                                    }

                                    CutRect {
                                        id: pane
                                        x: rail.x + rail.width + 10
                                        y: 6
                                        width: Math.max(0, frame.width - pane.x - 6)
                                        height: Math.max(0, frame.height - 12)
                                        cut: LithicTokens.cut.mid
                                        fill: sample.p.pane
                                        strokeWidth: 1
                                        strokeColor: sample.p.paneStroke

                                        // a stamp, so the sample never reads as a setting
                                        CutRect {
                                            id: chip
                                            anchors.right: parent.right
                                            anchors.rightMargin: 8
                                            y: 6
                                            width: chipLabel.implicitWidth + 10
                                            height: chipLabel.implicitHeight + 4
                                            cut: LithicTokens.cut.token
                                            fill: "transparent"
                                            strokeWidth: 1
                                            strokeColor: Lithic.alpha(Lithic.fg3, 0.6)
                                            Label {
                                                id: chipLabel
                                                anchors.centerIn: parent
                                                text: I18n.tr("Example")
                                                typeRole: "monoSm"
                                                inkRole: "fg3"
                                            }
                                        }

                                        CutRect {
                                            id: card
                                            x: 8
                                            y: chip.y + chip.height + 6
                                            width: Math.max(0, pane.width - 16)
                                            height: Math.max(0, pane.height - card.y - 8)
                                            cut: LithicTokens.cut.mid
                                            fill: sample.p.card
                                            strokeWidth: 1
                                            strokeColor: sample.p.cardStroke

                                            Toggle {
                                                x: 10
                                                y: card.height * 0.28 - height / 2
                                                checked: true
                                                hoverEnabled: false
                                                focusPolicy: Qt.NoFocus
                                            }

                                            Segmented {
                                                anchors.right: parent.right
                                                anchors.rightMargin: 8
                                                y: card.height * 0.28 - height / 2
                                                model: [I18n.tr("One"), I18n.tr("Two")]
                                                currentIndex: 0
                                                hoverEnabled: false
                                                focusPolicy: Qt.NoFocus
                                            }

                                            Slider {
                                                x: 10
                                                y: card.height * 0.72 - height / 2
                                                width: Math.max(40, card.width - save.width - 36)
                                                from: 0
                                                to: 10
                                                value: 6
                                                hoverEnabled: false
                                                focusPolicy: Qt.NoFocus
                                            }

                                            Plaque {
                                                id: save
                                                anchors.right: parent.right
                                                anchors.rightMargin: 8
                                                y: card.height * 0.72 - height / 2
                                                kind: "gold"
                                                small: true
                                                text: I18n.tr("Save")
                                                hoverEnabled: false
                                                focusPolicy: Qt.NoFocus
                                            }
                                        }
                                    }
                                }
                            }

                            Item {
                                id: nameRow
                                x: tile.inner
                                y: sample.y + sample.height + 10
                                width: face.width - tile.inner * 2
                                height: nameLabel.height

                                Label {
                                    id: nameLabel
                                    width: Math.max(0, nameRow.width - (inUseClaim.visible ? inUseClaim.width + 12 : 0))
                                    text: tile.modelData.name
                                    typeRole: "title"
                                    font.pixelSize: 18
                                    font.weight: Font.DemiBold
                                    lineHeight: 24
                                }

                                Claim {
                                    id: inUseClaim
                                    anchors.right: parent.right
                                    anchors.verticalCenter: nameLabel.verticalCenter
                                    visible: tile.inUse
                                    tone: "alive"
                                    text: I18n.tr("In use")
                                }
                            }

                            Label {
                                id: lineLabel
                                x: tile.inner
                                anchors.top: nameRow.bottom
                                anchors.topMargin: 2
                                width: face.width - tile.inner * 2
                                text: tile.modelData.line
                                typeRole: "caption"
                                inkRole: "fg2"
                            }
                        }

                        // the whole tile answers the pointer; the sample controls only show
                        MouseArea {
                            id: cover
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: tile.inUse ? Qt.ArrowCursor : Qt.PointingHandCursor
                            onClicked: tile.choose()
                        }
                    }
                }
            }
        }
    }
}
