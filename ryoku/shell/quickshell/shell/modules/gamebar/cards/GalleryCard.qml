pragma ComponentBehavior: Bound

import QtQuick
import Qt.labs.folderlistmodel
import shell.services
import ".."
import "../../../components"
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Gallery")
    ordinal: "08"
    gloss: "画廊"
    resizable: true

    readonly property string shotsDir: Capture.shotsDir
    readonly property string clipsDir: Paths.recordingsDir

    property string mode: "shots"

    readonly property int gridCols: Math.max(2, Math.min(6,
        Math.floor((sheetFrame.width - Math.round(16 * card.s) + Math.round(8 * card.s)) / Math.round(102 * card.s))))
    readonly property int gridRows: Math.max(1, Math.min(4,
        Math.floor((sheetFrame.height - Math.round(16 * card.s) + Math.round(8 * card.s)) / Math.round(68 * card.s))))
    readonly property int capacity: Math.min(12, card.gridCols * card.gridRows)

    function fileUrl(path) {
        return path ? "file://" + String(path).split("/").map(encodeURIComponent).join("/") : "";
    }

    function pad2(n) {
        return n < 10 ? "0" + n : String(n);
    }

    function stamp(model, row) {
        const value = model.get(row, "fileModified");
        return value ? (typeof value.getTime === "function"
            ? value.getTime() : Date.parse(value) || 0) : 0;
    }

    function newest(model, count, kind) {
        const total = model.count;
        if (total === 0)
            return [];
        const first = stamp(model, 0);
        const last = stamp(model, total - 1);
        const fromEnd = total > 1 && (first === last ? model.sortReversed : last > first);
        const take = Math.min(count, total);
        const out = [];
        for (let i = 0; i < take; i++) {
            const row = fromEnd ? total - 1 - i : i;
            const url = model.get(row, "fileUrl");
            if (!url)
                continue;
            out.push({
                url: "" + url,
                path: "" + model.get(row, "filePath"),
                name: "" + model.get(row, "fileName"),
                kind: kind,
                t: stamp(model, row)
            });
        }
        return out;
    }

    property int revision: 0

    Connections {
        target: shotFiles
        function onDataChanged() { card.revision++ }
        function onRowsInserted() { card.revision++ }
        function onRowsRemoved() { card.revision++ }
        function onModelReset() { card.revision++ }
    }

    Connections {
        target: clipFiles
        function onDataChanged() { card.revision++ }
        function onRowsInserted() { card.revision++ }
        function onRowsRemoved() { card.revision++ }
        function onModelReset() { card.revision++ }
    }

    readonly property var shots: {
        card.revision;
        return card.newest(shotFiles, card.capacity, "shot");
    }
    readonly property var clips: {
        card.revision;
        return card.newest(clipFiles, card.capacity, "clip");
    }
    readonly property var items: card.mode === "clips" ? card.clips : card.shots
    readonly property string folder: card.mode === "clips" ? card.clipsDir : card.shotsDir

    FolderListModel {
        id: shotFiles
        folder: card.fileUrl(card.shotsDir)
        showDirs: false
        nameFilters: ["*.png", "*.jpg", "*.jpeg", "*.webp"]
        sortField: FolderListModel.Time
        sortReversed: false
    }

    FolderListModel {
        id: clipFiles
        folder: card.fileUrl(card.clipsDir)
        showDirs: false
        nameFilters: ["*.mp4", "*.mkv", "*.webm", "*.mov"]
        sortField: FolderListModel.Time
        sortReversed: false
    }

    Item {
        anchors.fill: parent

        Item {
            id: header
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: Math.round(32 * card.s)

            Label {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: card.items.length === 1
                    ? (card.mode === "clips" ? I18n.tr("01 recent clip") : I18n.tr("01 recent shot"))
                    : (card.mode === "clips"
                        ? I18n.tr("%1 recent clips") : I18n.tr("%1 recent shots")).arg(card.pad2(card.items.length))
                typeRole: "monoSm"
                font.capitalization: Font.AllUppercase
                font.letterSpacing: 0.9
                inkRole: "fg2"
                numeric: true
            }

            Plaque {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                small: true
                kind: "quiet"
                glyph: "folder_open"
                text: I18n.tr("Folder")
                onClicked: Spawn.run(["xdg-open", card.folder])
            }
        }

        // Adaptive contact sheet frame
        CutRect {
            id: sheetFrame
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: header.bottom
            anchors.topMargin: Math.round(6 * card.s)
            anchors.bottom: modeSwitch.top
            anchors.bottomMargin: card.space2
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline
            clip: true

            Grid {
                id: grid
                anchors.fill: parent
                anchors.margins: Math.round(8 * card.s)
                columns: card.gridCols
                spacing: Math.round(8 * card.s)

                readonly property real cellW: (width - (columns - 1) * spacing) / columns
                readonly property real cellH: Math.max(Math.round(28 * card.s),
                    (height - (card.gridRows - 1) * spacing) / card.gridRows)

                Repeater {
                    model: card.items

                    delegate: Lift {
                        id: tileLift
                        required property var modelData
                        required property int index

                        width: grid.cellW
                        height: grid.cellH
                        hovered: thumbPointer.containsMouse
                        pressed: thumbPointer.pressed

                        GameBarPlate {
                            anchors.fill: parent
                            cut: GameBarTone.controlCut
                            source: tileLift.modelData.kind === "shot" ? tileLift.modelData.url : ""
                            artZoom: tileLift.zoom
                            decodeSize: 220

                            CutRect {
                                visible: GameBarTone.engraved && tileLift.modelData.kind === "shot"
                                anchors.right: parent.right
                                anchors.bottom: parent.bottom
                                anchors.margins: Math.round(5 * card.s)
                                width: Math.round(20 * card.s)
                                height: Math.round(14 * card.s)
                                part: "badge"
                                fill: Lithic.alpha(GameBarTone.side, 0.85)

                                Label {
                                    anchors.centerIn: parent
                                    text: card.pad2(tileLift.index + 1)
                                    typeRole: "monoSm"
                                    font.pixelSize: Math.round(8 * card.s)
                                    ink: tileLift.hovered ? GameBarTone.select : GameBarTone.ink2
                                    numeric: true
                                }
                            }

                            Glyph {
                                visible: tileLift.modelData.kind === "clip"
                                anchors.centerIn: parent
                                anchors.verticalCenterOffset: -Math.round(5 * card.s)
                                name: "play_arrow"
                                size: 22
                                ink: tileLift.hovered ? GameBarTone.select : GameBarTone.ink2
                            }

                            Label {
                                visible: tileLift.modelData.kind === "clip"
                                anchors.left: parent.left
                                anchors.right: parent.right
                                anchors.bottom: parent.bottom
                                anchors.margins: Math.round(4 * card.s)
                                text: tileLift.modelData.name
                                elide: Text.ElideRight
                                typeRole: "monoSm"
                                inkRole: "fg2"
                                horizontalAlignment: Text.AlignHCenter
                            }

                            MouseArea {
                                id: thumbPointer
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: Spawn.run(["xdg-open", tileLift.modelData.path])
                            }
                        }
                    }
                }
            }

            Label {
                visible: card.items.length === 0
                anchors.centerIn: parent
                width: parent.width - Math.round(16 * card.s)
                text: card.mode === "clips"
                    ? I18n.tr("No recordings yet") : I18n.tr("No screenshots yet")
                typeRole: "detail"
                inkRole: "fg3"
                horizontalAlignment: Text.AlignHCenter
            }
        }

        Segmented {
            id: modeSwitch
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom
            width: Math.min(parent.width, Math.max(Math.round(220 * card.s), implicitWidth))
            model: [I18n.tr("Screenshots"), I18n.tr("Recordings")]
            currentIndex: card.mode === "clips" ? 1 : 0
            onActivated: index => card.mode = index === 1 ? "clips" : "shots"
        }
    }
}
