pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import stage
import "Singletons" as StageCfg
import "kit"

// The stage strip under the card: the desktop's layers in order, nearest on
// the left. Every placed widget is a chip in the layer it sits in; a click
// selects it on the card, and dragging it across the subject sends it behind
// or brings it in front. Effects and layer order share the same footprint.
Item {
    id: strip

    required property var provider

    readonly property var scene: strip.provider ? strip.provider.scene : null
    readonly property var backend: StageCfg.StageBackend
    readonly property string wall: strip.scene ? strip.scene.wall : ""
    readonly property string mode: strip.scene ? strip.scene.mode : "off"
    readonly property bool cutMode: strip.mode === "depth" || strip.mode === "parallax"
    readonly property bool spatial: strip.mode === "spatial"
    readonly property var planes: Lithic.planes()
    readonly property var rows: strip.provider ? strip.provider.placedRows : []
    readonly property var placed: strip.provider ? strip.provider.placedIds : []
    readonly property var frontIds: strip.cutMode
        ? strip.placed.filter(id => strip.provider.isFront(id)) : []
    readonly property var behindIds: strip.placed.filter(id => !strip.cutMode || !strip.provider.isFront(id))
    function spatialBand(band) {
        if (!strip.spatial)
            return [];
        return strip.rows.filter(row => {
            const depth = strip.provider.wallDepth(row.id);
            return band === "near" ? depth >= 0.66 : band === "far" ? depth < 0.33 : depth >= 0.33 && depth < 0.66;
        }).map(row => row.id);
    }

    function openScene(tab) {
        StageCfg.StageSession.sceneTab = tab || "";
        StageCfg.StageSession.openSection("depth");
    }

    readonly property bool canChoose: !!strip.scene && strip.wall !== "" && !strip.scene.video
    readonly property bool preferEffects: GlobalStates.editDrawerSection === "depth"
        || (strip.placed.length === 0 && !strip.cutMode && !strip.spatial)
    property bool showLayers: false
    readonly property bool showEffects: strip.canChoose && strip.preferEffects && !strip.showLayers
    onPreferEffectsChanged: strip.showLayers = false
    onModeChanged: strip.showLayers = false

    // ── Dragging a chip between layers ──
    property string dragId: ""
    property point dragPoint: Qt.point(0, 0)
    readonly property string dropTarget: strip.dragId === "" ? "" : strip.layerAt(strip.dragPoint)
    function layerAt(point) {
        for (const card of [frontCard, behindCard]) {
            const p = card.mapFromItem(strip, point.x, point.y);
            if (card.visible && p.x >= 0 && p.y >= 0 && p.x <= card.width && p.y <= card.height)
                return card.zone;
        }
        return "";
    }
    function finishDrag() {
        const id = strip.dragId;
        const target = strip.dropTarget;
        strip.dragId = "";
        if (id === "" || target === "" || !strip.provider)
            return;
        strip.provider.setFront([id], target === "front");
    }

    CutRect {
        anchors.fill: parent
        cut: LithicTokens.cut.mid
        fill: strip.planes.pane
        strokeWidth: 1
        strokeColor: strip.planes.paneStroke !== undefined && strip.planes.paneStroke !== null
            ? strip.planes.paneStroke : Lithic.vein
    }

    component Chip: Item {
        id: chip
        required property string modelData
        readonly property string wid: chip.modelData
        readonly property bool selected: StageCfg.StageSession.contains(chip.wid)
        readonly property bool liftable: !!strip.provider && strip.provider.canLift(chip.wid)
        readonly property bool hovered: chipHover.hovered
        // Lithic tints what is picked and keeps the accent for the main action
        readonly property bool quiet: Lithic.design === "lithic"
        // Folded into its layer's "+N"; kept in place so the flow stays put.
        property bool folded: false
        width: chipRow.implicitWidth + LithicTokens.space.s3
        height: 22
        opacity: chip.folded ? 0 : strip.dragId === chip.wid ? 0.35 : 1
        enabled: !chip.folded

        CutRect {
            anchors.fill: parent
            cut: LithicTokens.cut.token
            fill: chip.selected ? (chip.quiet ? Lithic.paint("rowOn") : Lithic.gold)
                : chip.hovered ? Lithic.hoverPlane(Lithic.field, 1) : Lithic.field
            strokeWidth: chip.selected ? 0 : 1
            strokeColor: Lithic.edge
            ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
        }
        Row {
            id: chipRow
            anchors.centerIn: parent
            spacing: 3
            Glyph {
                anchors.verticalCenter: parent.verticalCenter
                name: strip.provider.glyphFor(chip.wid)
                size: 13
                ink: chip.selected ? (chip.quiet ? Lithic.paint("rowOnInk") : Lithic.onGold) : Lithic.fg2
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, 118)
                elide: Text.ElideRight
                text: strip.provider.labelFor(chip.wid)
                color: chip.selected ? (chip.quiet ? Lithic.paint("rowOnInk") : Lithic.onGold) : Lithic.fg
                font.family: Lithic.font.sans
                font.pixelSize: 11
                font.weight: Font.DemiBold
            }
        }
        HoverHandler {
            id: chipHover
            cursorShape: chip.liftable ? Qt.OpenHandCursor : Qt.PointingHandCursor
        }
        TapHandler {
            onTapped: StageCfg.StageSession.select(chip.wid)
            onDoubleTapped: strip.provider.openSettings(chip.wid)
        }
        DragHandler {
            target: null
            enabled: chip.liftable
            onActiveChanged: {
                if (active) {
                    strip.dragId = chip.wid;
                    StageCfg.StageSession.select(chip.wid);
                } else {
                    strip.finishDrag();
                }
            }
            onCentroidChanged: if (active)
                strip.dragPoint = chip.mapToItem(strip, centroid.position.x, centroid.position.y)
        }
    }

    // A layer's chips in the room its card has. Chips that would spill past it
    // fold into a "+N" that opens X-ray, where every widget has its plate.
    component ChipFlow: Item {
        id: chipFlow
        property var ids: []
        property int hidden: 0
        property real lastRowY: 0
        width: parent ? parent.width : 0
        height: parent ? parent.height : 0
        // A chip that does not fit whole is hidden; when any are, chips on the
        // last row that the pill would cover fold away too, and the pill takes
        // their place on that row.
        function recount() {
            const room = chipFlow.height;
            const pill = moreText.implicitWidth + LithicTokens.space.s3 + LithicTokens.space.s1;
            let lastRow = 0;
            const items = [];
            for (let i = 0; i < chipRepeater.count; ++i) {
                const item = chipRepeater.itemAt(i);
                if (!item)
                    continue;
                items.push(item);
                if (item.y + item.height <= room)
                    lastRow = Math.max(lastRow, item.y);
            }
            let n = 0;
            for (const item of items) {
                const out = item.y + item.height > room;
                if (out)
                    ++n;
                item.folded = out;
            }
            if (n > 0)
                for (const item of items)
                    if (!item.folded && item.y === lastRow && item.x + item.width > chipFlow.width - pill) {
                        item.folded = true;
                        ++n;
                    }
            chipFlow.lastRowY = lastRow;
            chipFlow.hidden = n;
        }
        onHeightChanged: Qt.callLater(chipFlow.recount)
        Flow {
            id: flow
            width: parent.width
            spacing: LithicTokens.space.s1
            onPositioningComplete: Qt.callLater(chipFlow.recount)
            Repeater {
                id: chipRepeater
                model: chipFlow.ids
                Chip {}
            }
        }
        CutRect {
            visible: chipFlow.hidden > 0
            anchors.right: parent.right
            y: chipFlow.lastRowY
            width: moreText.implicitWidth + LithicTokens.space.s3
            height: 22
            cut: LithicTokens.cut.token
            fill: moreHover.hovered ? Lithic.gold : Lithic.stone4
            strokeWidth: 1
            strokeColor: Lithic.gold
            ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
            Text {
                id: moreText
                anchors.centerIn: parent
                text: I18n.tr("+%1 more").arg(chipFlow.hidden)
                color: moreHover.hovered ? Lithic.onGold : Lithic.gold
                font.family: Lithic.font.sans
                font.pixelSize: 11
                font.weight: Font.DemiBold
            }
            HoverHandler {
                id: moreHover
                cursorShape: Qt.PointingHandCursor
            }
            TapHandler {
                onTapped: strip.provider.setXray(true)
            }
        }
    }

    component LayerCard: CutRect {
        id: layerCard
        property string zone: ""
        property string title: ""
        property string note: ""
        property bool lit: false
        default property alias body: cardBody.data
        readonly property bool dropHere: strip.dropTarget !== "" && strip.dropTarget === layerCard.zone
        height: parent ? parent.height : 0
        cut: LithicTokens.cut.small
        fill: layerCard.dropHere ? Lithic.alpha(Lithic.gold, 0.16)
            : layerCard.lit ? Lithic.mix(strip.planes.card, Lithic.gold, 0.08) : strip.planes.card
        strokeWidth: layerCard.dropHere || layerCard.lit ? 1.5 : 1
        strokeColor: layerCard.dropHere || layerCard.lit ? Lithic.gold
            : (strip.planes.cardStroke !== undefined && strip.planes.cardStroke !== null
                ? strip.planes.cardStroke : Lithic.vein)
        ChiselColorBehavior on fill { duration: Lithic.style.motion.select }

        Row {
            id: cardHead
            x: LithicTokens.space.s2
            y: LithicTokens.space.s2
            spacing: LithicTokens.space.s2
            Label {
                anchors.verticalCenter: parent.verticalCenter
                typeRole: "label"
                text: layerCard.title
            }
            Label {
                visible: text !== ""
                anchors.verticalCenter: parent.verticalCenter
                typeRole: "caption"
                inkRole: "fg3"
                text: layerCard.note
            }
        }
        Item {
            id: cardBody
            x: LithicTokens.space.s2
            y: cardHead.y + cardHead.height + LithicTokens.space.s1
            width: layerCard.width - LithicTokens.space.s2 * 2
            height: layerCard.height - y - LithicTokens.space.s2
            clip: true
        }
    }

    component Picture: StageClip {
        id: picture
        property string url: ""
        property bool tint: false
        cut: LithicTokens.cut.token
        Rectangle {
            anchors.fill: parent
            color: Lithic.stone4
        }
        Image {
            id: pictureImage
            anchors.fill: parent
            source: picture.url
            fillMode: Image.PreserveAspectCrop
            sourceSize: Qt.size(Math.max(64, picture.width * 2), Math.max(36, picture.height * 2))
            asynchronous: true
            mipmap: true
            visible: !picture.tint
        }
    }

    // The inspector takes these controls back on narrow screens and in Layers.
    Binding {
        target: strip.scene
        property: "quickControls"
        value: strip.showEffects && strip.visible && !!effects.item?.wide
    }

    Loader {
        id: effects
        anchors.fill: parent
        anchors.margins: LithicTokens.space.s2
        active: strip.showEffects
        sourceComponent: Component {
            StageEffectStrip {
                scene: strip.scene
                onSelected: mode => {
                    strip.openScene("");
                    strip.scene.setMode(mode);
                }
                onLayersRequested: {
                    if (strip.cutMode)
                        strip.openScene("layers");
                    strip.showLayers = true;
                }
            }
        }
    }

    Row {
        id: layers
        visible: !strip.showEffects
        anchors.fill: parent
        anchors.margins: LithicTokens.space.s2
        spacing: LithicTokens.space.s2

        Column {
            id: stageColumn
            width: Math.max(effectsButton.implicitWidth, stageChip.implicitWidth)
            anchors.verticalCenter: parent.verticalCenter
            spacing: LithicTokens.space.s2
            StageChip {
                id: stageChip
                anchors.horizontalCenter: parent.horizontalCenter
                visible: text !== ""
                text: strip.scene ? strip.scene.status.text : ""
                tone: strip.scene ? strip.scene.status.tone : "plain"
                glyph: strip.scene ? strip.scene.status.glyph : ""
                solid: !!strip.scene && strip.scene.live
            }
            Plaque {
                id: effectsButton
                small: true
                kind: "line"
                glyph: strip.canChoose ? "auto_awesome" : "wallpaper"
                text: strip.canChoose ? I18n.tr("Effects") : I18n.tr("Wallpaper")
                onClicked: {
                    strip.showLayers = false;
                    if (strip.canChoose) strip.openScene("");
                    else StageCfg.StageSession.openSection("wallpaper");
                }
            }
        }

        // Nearest: what sits over the cut, or the near band in Spatial.
        LayerCard {
            id: frontCard
            visible: strip.cutMode || strip.spatial
            zone: "front"
            width: Math.max(0, (layers.width - stageColumn.width - subjectCard.width - backdropCard.width
                - (addCard.visible ? addCard.width + layers.spacing : 0) - layers.spacing * 4) / 2)
            title: strip.spatial ? I18n.tr("Near") : I18n.tr("In front")
            note: strip.dragId !== "" && !strip.spatial ? I18n.tr("drop here") : ""
            ChipFlow {
                ids: strip.spatial ? strip.spatialBand("near") : strip.frontIds
            }
            Label {
                visible: (strip.spatial ? strip.spatialBand("near") : strip.frontIds).length === 0
                typeRole: "caption"
                inkRole: "fg3"
                width: parent.width
                wrapMode: Text.WordWrap
                text: strip.spatial ? I18n.tr("Nothing near yet") : I18n.tr("Drag a widget here to bring it over the subject")
            }
        }

        // The cut or depth map.
        LayerCard {
            id: subjectCard
            visible: strip.cutMode || strip.spatial
            width: layers.width < 900 ? 136 : 176
            lit: true
            zone: "subject"
            title: strip.spatial ? I18n.tr("Depth map") : I18n.tr("Subject")
            Picture {
                visible: strip.scene && (strip.scene.cutReady || (strip.spatial && strip.backend.hasDepthFor(strip.wall)))
                width: parent.width
                height: parent.height
                url: strip.spatial ? strip.backend.depthUrlFor(strip.wall) : strip.backend.layerUrlFor(strip.wall, 0)
            }
            Column {
                visible: !!strip.scene && !(strip.scene.cutReady || (strip.spatial && strip.backend.hasDepthFor(strip.wall)))
                width: parent.width
                spacing: LithicTokens.space.s1
                Label {
                    width: parent.width
                    typeRole: "caption"
                    inkRole: "fg2"
                    maximumLineCount: 1
                    elide: Text.ElideRight
                    text: strip.scene ? strip.scene.headline : ""
                }
                Plaque {
                    kind: "gold"
                    small: true
                    glyph: "auto_awesome"
                    text: I18n.tr("Scene")
                    onClicked: strip.openScene("")
                }
            }
            TapHandler {
                enabled: !!strip.scene && strip.scene.cutReady
                onTapped: strip.openScene("")
            }
        }

        // Behind the cut, or the middle band in Spatial, or every widget on a
        // flat wallpaper.
        LayerCard {
            id: behindCard
            zone: "behind"
            width: strip.cutMode || strip.spatial ? frontCard.width
                : layers.width - stageColumn.width - backdropCard.width - layers.spacing * 2
            title: strip.cutMode ? I18n.tr("Behind it") : strip.spatial ? I18n.tr("Middle") : I18n.tr("Widgets")
            note: strip.dragId !== "" && strip.cutMode ? I18n.tr("drop here") : ""
            ChipFlow {
                ids: strip.spatial ? strip.spatialBand("middle") : strip.behindIds
            }
        }

        // The farthest plane: the filled backdrop, the original picture, or
        // the far band riding the 3D mesh.
        LayerCard {
            id: backdropCard
            width: layers.width < 900 ? 108 : 150
            zone: "backdrop"
            title: strip.spatial ? I18n.tr("Far") : I18n.tr("Backdrop")
            note: strip.mode === "parallax" && strip.backend.backgroundFor(strip.wall) !== "" ? I18n.tr("filled") : ""
            Picture {
                width: parent.width
                height: parent.height
                visible: !strip.spatial
                url: strip.mode === "parallax" && strip.backend.backgroundUrlFor(strip.wall) !== ""
                    ? strip.backend.backgroundUrlFor(strip.wall)
                    : strip.wall === "" ? "" : "file://" + strip.wall
            }
            ChipFlow {
                visible: strip.spatial
                ids: strip.spatialBand("far")
            }
        }

        // More layers for the cut modes.
        LayerCard {
            id: addCard
            visible: strip.cutMode && layers.width >= 850
            width: 150
            zone: "add"
            // Lifts more of the picture above the widgets: each row starts that
            // cut on the Scene page's Layers tab.
            title: I18n.tr("More cut-outs")
            Column {
                width: parent.width
                spacing: 1
                Repeater {
                    model: [
                        { glyph: "crop_free", text: I18n.tr("Box an area"), action: "area" },
                        { glyph: "content_cut", text: I18n.tr("From a picture"), action: "picture" },
                        { glyph: "image", text: I18n.tr("From a PNG"), action: "png" }
                    ]
                    Item {
                        id: addRow
                        required property var modelData
                        width: parent.width
                        height: 18
                        CutRect {
                            anchors.fill: parent
                            anchors.leftMargin: -3
                            anchors.rightMargin: -3
                            cut: LithicTokens.cut.token
                            fill: addTap.pressed ? Lithic.alpha(Lithic.gold, 0.24)
                                : addHover.hovered ? Lithic.alpha(Lithic.gold, 0.12) : "transparent"
                            ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
                        }
                        Row {
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: LithicTokens.space.s1
                            Glyph {
                                anchors.verticalCenter: parent.verticalCenter
                                name: addRow.modelData.glyph
                                size: 14
                                ink: addHover.hovered ? Lithic.gold : Lithic.fg2
                            }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                typeRole: "caption"
                                inkRole: addHover.hovered ? "gold" : "fg2"
                                text: addRow.modelData.text
                            }
                        }
                        HoverHandler {
                            id: addHover
                            cursorShape: Qt.PointingHandCursor
                        }
                        TapHandler {
                            id: addTap
                            onTapped: {
                                StageCfg.StageSession.layerAction = addRow.modelData.action;
                                strip.openScene("layers");
                            }
                        }
                    }
                }
            }
        }
    }

    // The chip being carried, following the pointer.
    CutRect {
        visible: strip.dragId !== ""
        x: strip.dragPoint.x - width / 2
        y: strip.dragPoint.y - height / 2
        width: ghostText.implicitWidth + LithicTokens.space.s4
        height: 28
        z: 10
        cut: LithicTokens.cut.token
        fill: Lithic.gold
        Text {
            id: ghostText
            anchors.centerIn: parent
            text: strip.provider.labelFor(strip.dragId)
            color: Lithic.onGold
            font.family: Lithic.font.sans
            font.pixelSize: 12
            font.weight: Font.DemiBold
        }
    }
}
