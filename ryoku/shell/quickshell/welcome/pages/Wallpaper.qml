pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Templates as T
import Qt.labs.folderlistmodel
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// six wallpapers. A click hangs one at once, and with it the desktop's colours; one liquid plate marks the wallpaper that is up
Item {
    id: root

    required property var host

    // Ryoku's own picture comes with the tour, so it is here for an account older than it; the
    // others ship with an install and give five more palettes. What is missing is made up from
    // the reader's own pictures. The Wallpapers page can turn a picture into a webp, so
    // names are compared without their ending
    readonly property string shipped: Quickshell.shellDir + "/art/farnese-atlas.webp"
    readonly property var picks: ["farnese-atlas", "wallhaven-211xrg", "wallhaven-jeej1q",
        "wallhaven-jeew7y", "wallhaven-yqg6r7", "wallhaven-yqv2wx"]
    readonly property var paths: {
        const own = [];
        for (let i = 0; i < files.count; i++)
            own.push(files.get(i, "filePath"));
        const first = root.picks.map(name => own.find(path => root.stem(path) === name) || "");
        first[0] = first[0] || root.shipped;
        const rest = own.filter(path => !first.includes(path));
        return first.filter(path => path !== "").concat(rest).slice(0, 6);
    }
    readonly property int markedIndex: root.paths.indexOf(root.host.wallpaper)

    function stem(path) {
        return path.replace(/^.*\//, "").replace(/\.[^.]*$/, "");
    }

    function enter() {
        head.enter();
        tategaki.enter();
        colourRise.play();
        markRise.play();
        for (let i = 0; i < tiles.count; i++) {
            const tile = tiles.itemAt(i);
            if (tile)
                tile.rise.play();
        }
    }

    FolderListModel {
        id: files
        folder: "file://" + Quickshell.env("HOME") + "/Pictures/Wallpapers"
        nameFilters: ["*.jpg", "*.jpeg", "*.png", "*.webp"]
        showDirs: false
        sortField: FolderListModel.Name
    }

    Head {
        id: head
        x: 0
        y: 0
        width: Math.max(0, colourPick.x - 32)
        number: "03"
        title: I18n.tr("Pick a wallpaper")
        lead: I18n.tr("Your desktop takes its colours from it. Super + W has the rest.")
    }

    Tategaki {
        id: tategaki
        anchors.right: parent.right
        anchors.rightMargin: 8
        y: 0
        size: 104
        text: "景"
    }

    // where the colours come from: Ryoku's own or the picture chosen here
    Column {
        id: colourPick
        anchors.right: tategaki.left
        anchors.rightMargin: 40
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
        readonly property real tileWidth: Math.max(0, (grid.width - grid.pad * 2 - grid.gap * 2) / 3)
        readonly property real tileHeight: Math.max(0, (grid.height - grid.pad * 2 - grid.gap) / 2)

        x: 0
        y: Math.max(head.height, tategaki.height * 0.75) + 24
        width: root.width
        height: Math.max(0, root.height - grid.y)

        LiquidMark {
            id: mark
            visible: root.markedIndex >= 0
            key: root.host.wallpaper
            vertical: false
            targetX: Math.max(0, root.markedIndex % 3) * (grid.tileWidth + grid.gap)
            targetY: Math.max(0, Math.floor(root.markedIndex / 3)) * (grid.tileHeight + grid.gap)
            targetWidth: root.markedIndex >= 0 ? grid.tileWidth + grid.pad * 2 : 0
            targetHeight: grid.tileHeight + grid.pad * 2
            cut: LithicTokens.cut.large
            fill: Lithic.container
            strokeColor: Lithic.sel
            strokeWidth: 1.5
            Behavior on targetY {
                enabled: mark.visible
                NumberAnimation {
                    duration: Lithic.duration(LithicTokens.motion.navigate)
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
            model: root.paths

            delegate: T.AbstractButton {
                id: tile

                required property int index
                required property string modelData
                readonly property bool inUse: tile.index === root.markedIndex
                readonly property Reveal rise: Reveal {
                    item: tile
                    order: 3 + tile.index
                }

                x: grid.pad + (tile.index % 3) * (grid.tileWidth + grid.gap)
                y: grid.pad + Math.floor(tile.index / 3) * (grid.tileHeight + grid.gap)
                width: grid.tileWidth
                height: grid.tileHeight
                padding: 0
                hoverEnabled: true
                focusPolicy: Qt.StrongFocus
                text: I18n.tr("Wallpaper %1").arg(tile.index + 1)
                Accessible.role: Accessible.RadioButton
                Accessible.name: tile.text
                Accessible.checked: tile.inUse
                onClicked: root.host.chooseWallpaper(tile.modelData)
                Keys.onReturnPressed: tile.click()
                Keys.onEnterPressed: tile.click()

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

                    CutClip {
                        anchors.fill: parent
                        cut: LithicTokens.cut.large
                        behind: tile.inUse ? Lithic.container : Lithic.ground

                        Hatch {
                            anchors.fill: parent
                            visible: picture.status !== Image.Ready
                            color: Lithic.vein
                        }

                        Image {
                            id: picture
                            anchors.fill: parent
                            source: "file://" + tile.modelData
                            sourceSize.width: 768
                            fillMode: Image.PreserveAspectCrop
                            asynchronous: true
                            smooth: true
                            mipmap: true
                            opacity: picture.status === Image.Ready ? 1 : 0
                            Behavior on opacity {
                                NumberAnimation {
                                    duration: Lithic.duration(LithicTokens.motion.navigate)
                                    easing.type: Easing.OutCubic
                                }
                            }
                        }
                    }

                    CutRect {
                        anchors.fill: parent
                        cut: LithicTokens.cut.large
                        fill: "transparent"
                        strokeWidth: 1
                        strokeColor: tile.hovered || tile.visualFocus ? Lithic.fg2 : Lithic.vein
                        Behavior on strokeColor {
                            ColorAnimation {
                                duration: Lithic.duration(tile.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut)
                                easing.type: Easing.OutCubic
                            }
                        }
                    }
                }
            }
        }
    }
}
