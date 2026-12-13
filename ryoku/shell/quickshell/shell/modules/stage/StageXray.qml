pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import stage
import "Singletons" as StageCfg
import "../visualizer/Singletons" as VizCfg
import "kit"

// X-ray: the card opens into the planes the desktop is stacked from, in the
// order they really draw - the backdrop, cut layers behind the widgets, the
// widgets, the cut, the widgets lifted over it. One morph value takes the
// flat card apart and folds it back, each plane a beat after the one behind
// it; the stack leans toward the pointer and a hovered plane rises.
//
// Widgets are plates on their plane. Dragging one onto another plane sends it
// behind the cut or brings it in front; in Spatial every plate floats over the
// depth-tinted picture at its own depth, and dragging it up or down moves it.
Item {
    id: xray

    required property var provider
    property bool shown: false

    readonly property var scene: xray.provider ? xray.provider.scene : null
    readonly property var backend: StageCfg.StageBackend
    readonly property string wall: xray.scene ? xray.scene.wall : ""
    readonly property string mode: xray.scene ? xray.scene.mode : "off"
    readonly property bool cutMode: xray.mode === "depth" || xray.mode === "parallax"
    readonly property bool spatial: xray.mode === "spatial"
    readonly property real screenWidth: xray.provider ? Math.max(1, xray.provider.screenSize.width) : 1920
    readonly property real k: xray.width / xray.screenWidth
    readonly property var planesStyle: Lithic.planes()

    // ── The morph ──
    // One linear clock runs forward to open and backward to close, and the
    // easing is applied to it here, so folding back is the opening played in
    // reverse, frame for frame.
    property real progress: 0
    readonly property real morph: xray.ease(xray.progress)
    onShownChanged: {
        morphAnim.stop();
        morphAnim.to = xray.shown ? 1 : 0;
        morphAnim.duration = Lithic.duration(720 * Math.abs(morphAnim.to - xray.progress));
        morphAnim.start();
    }
    NumberAnimation {
        id: morphAnim
        target: xray
        property: "progress"
        easing.type: Easing.Linear
    }
    // Lithic's motion curve (a cubic bezier from 0,0 to 1,1), solved for x.
    function ease(t) {
        const c = Lithic.curve;
        const x1 = c[0], y1 = c[1], x2 = c[2], y2 = c[3];
        const bez = (s, a, b) => 3 * a * s * (1 - s) * (1 - s) + 3 * b * s * s * (1 - s) + s * s * s;
        if (t <= 0)
            return 0;
        if (t >= 1)
            return 1;
        let lo = 0, hi = 1, s = t;
        for (let i = 0; i < 24; ++i) {
            s = (lo + hi) / 2;
            if (bez(s, x1, x2) < t)
                lo = s;
            else
                hi = s;
        }
        return bez(s, y1, y2);
    }
    // A plane arrives a beat after the one behind it, and leaves in reverse.
    function stagger(index, count) {
        const lag = count > 1 ? 0.32 * index / (count - 1) : 0;
        return Math.max(0, Math.min(1, (xray.morph - lag) / (1 - 0.32)));
    }

    // ── The lean toward the pointer ──
    property real leanX: 0
    property real leanY: 0
    Behavior on leanX { NumberAnimation { duration: Lithic.duration(420); easing.type: Easing.OutCubic } }
    Behavior on leanY { NumberAnimation { duration: Lithic.duration(420); easing.type: Easing.OutCubic } }
    HoverHandler {
        id: stageHover
        onPointChanged: {
            if (Lithic.reduceMotion || xray.width <= 0 || xray.height <= 0)
                return;
            xray.leanX = Math.max(-1, Math.min(1, (point.position.x / xray.width) * 2 - 1));
            xray.leanY = Math.max(-1, Math.min(1, (point.position.y / xray.height) * 2 - 1));
        }
        onHoveredChanged: if (!hovered) {
            xray.leanX = 0;
            xray.leanY = 0;
        }
    }

    // ── The planes, back to front ──
    readonly property var layerFronts: {
        const out = [];
        const count = xray.cutMode ? xray.backend.layerCountFor(xray.wall) : 0;
        for (let i = 0; i < count; ++i)
            if (xray.backend.layerEnabled(xray.wall, i))
                out.push({ index: i, front: xray.backend.layerFront(xray.wall, i) });
        return out;
    }
    readonly property var placed: xray.provider ? xray.provider.placedRows.map(row => row.id) : []
    readonly property var visualizerIds: {
        const out = [];
        if (VizCfg.Config.enabled)
            for (let i = 0; i < VizCfg.Config.count; ++i)
                out.push("visualizer:" + VizCfg.Config.idAt(i));
        return out;
    }
    readonly property var stack: {
        const planes = [];
        const backUrl = xray.mode === "parallax" && xray.backend.backgroundUrlFor(xray.wall) !== ""
            ? xray.backend.backgroundUrlFor(xray.wall) : (xray.wall === "" ? "" : "file://" + xray.wall);
        planes.push({ key: "backdrop", kind: "picture", url: backUrl,
            title: xray.spatial ? I18n.tr("The picture, in 3D") : I18n.tr("Backdrop"),
            note: xray.mode === "parallax" && xray.backend.backgroundFor(xray.wall) !== ""
                ? I18n.tr("filled behind the subject") : "" });
        if (xray.spatial) {
            // Each widget floats at its own depth over the picture.
            for (const id of xray.placed)
                planes.push({ key: "float:" + id, kind: "float", ids: [id], depth: xray.provider.wallDepth(id) });
            for (const id of xray.visualizerIds)
                planes.push({ key: "float:" + id, kind: "float", ids: [id], depth: 0 });
            return planes;
        }
        const behindLayers = xray.layerFronts.filter(layer => !layer.front).map(layer => layer.index);
        const frontLayers = xray.layerFronts.filter(layer => layer.front).map(layer => layer.index);
        if (behindLayers.length > 0)
            planes.push({ key: "layersBehind", kind: "layers", indices: behindLayers,
                title: I18n.tr("Layers"), note: I18n.tr("behind the widgets") });
        const ids = xray.provider ? xray.provider.placedIds : [];
        const lifted = xray.cutMode ? ids.filter(id => xray.provider.isFront(id)) : [];
        planes.push({ key: "widgets", kind: "widgets",
            ids: ids.filter(id => lifted.indexOf(id) < 0),
            title: xray.cutMode ? I18n.tr("Behind it") : I18n.tr("Widgets"),
            note: xray.cutMode ? I18n.tr("widgets behind the subject") : "" });
        planes.push({ key: "cut", kind: frontLayers.length > 0 ? "layers" : "missing", indices: frontLayers,
            title: I18n.tr("Subject"),
            note: frontLayers.length > 0 ? xray.backend.layerLabel(xray.wall, frontLayers[0]) : "" });
        if (xray.cutMode)
            planes.push({ key: "lifted", kind: "widgets", ids: lifted,
                title: I18n.tr("In front"), note: I18n.tr("drop a widget here to lift it") });
        return planes;
    }
    // How far the stack shrinks, and how far apart its planes stand, so the
    // whole fan fits the card whatever the number of planes.
    readonly property real shrinkTo: xray.spatial ? 0.7 : 0.44
    // Undoes the shrink for type and plates, so they read at their real size.
    readonly property real counter: 1 / Math.max(0.3, 1 - (1 - xray.shrinkTo) * xray.morph)
    readonly property real step: {
        const count = xray.stack.length;
        if (xray.spatial || count < 2)
            return 0;
        const plane = xray.width * xray.shrinkTo * Math.cos(34 * Math.PI / 180);
        return Math.max(0, Math.min(xray.width * 0.17, (xray.width * 0.84 - plane) / (count - 1)));
    }

    // The plane's matrix, about the card's centre: its step along the fan,
    // perspective, the stack's turn toward the viewer, its own depth, and the
    // shrink to fit. The perspective row writes depth into w only, so nothing
    // is ever clipped against the renderer's depth range.
    function planeMatrix(index, count, lift) {
        const t = xray.stagger(index, count);
        const offset = index - (count - 1) / 2;
        // Back planes on the left, the nearest on the right; each turned to
        // show its face and set a little lower than the one behind it.
        const yaw = (34 + xray.leanX * 8) * t * Math.PI / 180;
        const pitch = (-6 - xray.leanY * 6) * t * Math.PI / 180;
        const depth = xray.spatial
            ? (index === 0 ? -xray.height * 0.08 : lift)
            : offset * 70 + lift;
        const z = depth * t;
        const s = 1 - (1 - xray.shrinkTo) * xray.morph;
        const cx = xray.width / 2;
        const cy = xray.height / 2;
        const dx = xray.spatial ? 0 : (offset * xray.step + xray.width * 0.04) * t;
        const dy = xray.spatial ? xray.height * 0.06 * xray.morph : offset * xray.height * 0.035 * t;
        const cyaw = Math.cos(yaw), syaw = Math.sin(yaw);
        const cp = Math.cos(pitch), sp = Math.sin(pitch);
        const toCentre = Qt.matrix4x4(1, 0, 0, cx + dx, 0, 1, 0, cy + dy, 0, 0, 1, 0, 0, 0, 0, 1);
        const perspective = Qt.matrix4x4(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, -1 / 1700, 1);
        const turnY = Qt.matrix4x4(cyaw, 0, syaw, 0, 0, 1, 0, 0, -syaw, 0, cyaw, 0, 0, 0, 0, 1);
        const turnX = Qt.matrix4x4(1, 0, 0, 0, 0, cp, -sp, 0, 0, sp, cp, 0, 0, 0, 0, 1);
        const along = Qt.matrix4x4(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, z, 0, 0, 0, 1);
        const shrink = Qt.matrix4x4(s, 0, 0, 0, 0, s, 0, 0, 0, 0, s, 0, 0, 0, 0, 1);
        const fromCentre = Qt.matrix4x4(1, 0, 0, -cx, 0, 1, 0, -cy, 0, 0, 1, 0, 0, 0, 0, 1);
        return toCentre.times(perspective).times(turnY).times(turnX).times(along).times(shrink).times(fromCentre);
    }

    // ── Dragging a plate ──
    property string dragId: ""
    property point dragPoint: Qt.point(0, 0)
    property real dragStartY: 0
    property real dragStartDepth: 0.5
    property string hoverPlane: ""
    readonly property string dropPlane: xray.dragId === "" || xray.spatial ? "" : xray.planeAt(xray.dragPoint)
    function planeAt(point) {
        for (let i = planeRepeater.count - 1; i >= 0; --i) {
            const plane = planeRepeater.itemAt(i);
            if (!plane || !plane.acceptsWidgets)
                continue;
            const p = plane.mapFromItem(xray, point.x, point.y);
            if (p.x >= 0 && p.y >= 0 && p.x <= plane.width && p.y <= plane.height)
                return plane.key;
        }
        return "";
    }
    function beginDrag(id, point) {
        xray.dragId = id;
        xray.dragPoint = point;
        xray.dragStartY = point.y;
        xray.dragStartDepth = xray.provider ? xray.provider.wallDepth(id) : 0.5;
        StageCfg.StageSession.select(id);
    }
    function moveDrag(point) {
        xray.dragPoint = point;
        if (xray.spatial && xray.provider)
            xray.provider.setWallDepth(xray.dragId,
                xray.dragStartDepth + (xray.dragStartY - point.y) / Math.max(120, xray.height * 0.45));
    }
    function endDrag() {
        const id = xray.dragId;
        const target = xray.dropPlane;
        xray.dragId = "";
        if (!xray.provider || id === "")
            return;
        if (xray.spatial) {
            xray.provider.finishWallDepth();
            return;
        }
        if (target === "lifted")
            xray.provider.setFront([id], true);
        else if (target === "widgets")
            xray.provider.setFront([id], false);
    }

    function rectFor(id) {
        const rect = xray.provider ? xray.provider.rects["" + id] : null;
        return rect ? rect : null;
    }

    // ── The stage the planes stand on ──
    StageClip {
        anchors.fill: parent
        cut: LithicTokens.cut.large
        opacity: xray.morph
        Rectangle {
            anchors.fill: parent
            color: Lithic.ground
        }
        Rectangle {
            anchors.fill: parent
            gradient: Gradient {
                GradientStop { position: 0; color: Lithic.alpha(Lithic.gold, 0.07) }
                GradientStop { position: 0.55; color: "transparent" }
                GradientStop { position: 1; color: Lithic.alpha(Lithic.fg, 0.05) }
            }
        }
        // A pool of light under the stack.
        Rectangle {
            id: pool
            visible: false
            width: parent.width * 0.7
            height: parent.height * 0.3
            radius: height / 2
            color: Lithic.gold
        }
        MultiEffect {
            source: pool
            x: parent.width * 0.15
            y: parent.height * 0.62
            width: pool.width
            height: pool.height
            blurEnabled: true
            blur: 1
            blurMax: 64
            opacity: 0.1
        }
        TapHandler {
            onTapped: StageCfg.StageSession.deselect()
        }
    }

    Repeater {
        id: planeRepeater
        model: xray.stack

        Item {
            id: plane
            required property var modelData
            required property int index
            readonly property string key: String(plane.modelData.key)
            readonly property bool acceptsWidgets: plane.key === "widgets" || plane.key === "lifted"
            readonly property bool hovered: planeHover.hovered
            readonly property bool dropHere: xray.dropPlane === plane.key
            readonly property bool isFloat: plane.modelData.kind === "float"
            readonly property bool isCut: plane.key === "cut"
            readonly property real liftTarget: plane.isFloat
                ? (Number(plane.modelData.depth) - 0.5) * xray.height * 0.9 + xray.height * 0.15
                : (plane.hovered || plane.dropHere) && xray.dragId === "" ? 34 : plane.dropHere ? 26 : 0
            property real lift: plane.liftTarget
            Behavior on lift {
                enabled: xray.dragId === "" || !plane.isFloat
                NumberAnimation { duration: Lithic.duration(260); easing.type: Easing.OutCubic }
            }

            width: xray.width
            height: xray.height
            z: plane.index
            opacity: Math.min(1, xray.stagger(plane.index, xray.stack.length) * 1.6)
                * (xray.hoverPlane !== "" && xray.hoverPlane !== plane.key && !plane.isFloat ? 0.72 : 1)
            transform: Matrix4x4 {
                matrix: xray.planeMatrix(plane.index, xray.stack.length, plane.lift)
            }

            // The plane's body: a picture, the cut, or a sheet of glass.
            StageClip {
                visible: !plane.isFloat
                anchors.fill: parent
                cut: LithicTokens.cut.mid

                Rectangle {
                    anchors.fill: parent
                    visible: plane.modelData.kind === "widgets" || plane.modelData.kind === "missing"
                    color: plane.dropHere ? Lithic.alpha(Lithic.gold, 0.18) : Lithic.alpha(Lithic.fg, 0.06)
                }
                Image {
                    anchors.fill: parent
                    visible: plane.modelData.kind === "picture"
                    source: visible ? plane.modelData.url : ""
                    fillMode: Image.PreserveAspectCrop
                    sourceSize: Qt.size(Math.max(64, xray.width * 1.4), Math.max(36, xray.height * 1.4))
                    asynchronous: true
                    mipmap: true
                }
                Image {
                    id: depthMap
                    anchors.fill: parent
                    visible: false
                    source: plane.index === 0 && xray.spatial ? xray.backend.depthUrlFor(xray.wall) : ""
                    fillMode: Image.PreserveAspectCrop
                    sourceSize: Qt.size(Math.max(64, xray.width), Math.max(36, xray.height))
                    asynchronous: true
                }
                MultiEffect {
                    anchors.fill: parent
                    visible: plane.index === 0 && xray.spatial && depthMap.source !== ""
                    source: depthMap
                    colorization: 1
                    colorizationColor: Lithic.gold
                    opacity: 0.62
                }
                Repeater {
                    model: plane.modelData.kind === "layers" ? plane.modelData.indices : []
                    Image {
                        required property int modelData
                        anchors.fill: parent
                        source: xray.backend.layerUrlFor(xray.wall, modelData)
                        fillMode: Image.PreserveAspectCrop
                        sourceSize: Qt.size(Math.max(64, xray.width * 1.4), Math.max(36, xray.height * 1.4))
                        asynchronous: true
                        mipmap: true
                    }
                }
                // A one-time light sweep across the cut as the stack opens.
                Rectangle {
                    visible: plane.isCut && plane.modelData.kind === "layers"
                    width: parent.width * 0.18
                    height: parent.height * 1.6
                    rotation: 18
                    y: -parent.height * 0.3
                    x: -width + (parent.width + width * 2) * Math.max(0, Math.min(1, (xray.morph - 0.55) / 0.45))
                    opacity: 0.55 * Math.max(0, 1 - Math.abs(xray.morph - 0.78) / 0.22)
                    gradient: Gradient {
                        orientation: Gradient.Horizontal
                        GradientStop { position: 0; color: "transparent" }
                        GradientStop { position: 0.5; color: Lithic.alpha(Lithic.gold, 0.8) }
                        GradientStop { position: 1; color: "transparent" }
                    }
                }
                // No cut yet: what the plane would hold, and the way to it.
                Column {
                    visible: plane.modelData.kind === "missing"
                    anchors.centerIn: parent
                    spacing: LithicTokens.space.s2
                    Glyph {
                        anchors.horizontalCenter: parent.horizontalCenter
                        name: "person"
                        size: 64
                        ink: Lithic.alpha(Lithic.gold, 0.8)
                    }
                    Label {
                        anchors.horizontalCenter: parent.horizontalCenter
                        typeRole: "title"
                        text: xray.mode === "off" ? I18n.tr("No subject cut out") : xray.scene ? xray.scene.headline : ""
                    }
                    Plaque {
                        anchors.horizontalCenter: parent.horizontalCenter
                        kind: "gold"
                        glyph: "auto_awesome"
                        text: xray.mode === "off" ? I18n.tr("Give it depth") : I18n.tr("Open Scene")
                        onClicked: {
                            xray.provider.setXray(false);
                            StageCfg.StageSession.openSection("depth");
                        }
                    }
                }
            }
            // Lithic's cut shape antialiases in its shader, which a projective
            // transform defeats; every shape on a plane is drawn flat into a
            // layer first, and the layer is what turns.
            CutRect {
                visible: !plane.isFloat
                anchors.fill: parent
                layer.enabled: true
                layer.smooth: true
                cut: LithicTokens.cut.mid
                fill: "transparent"
                strokeWidth: (plane.isCut || plane.dropHere ? 3 : plane.hovered ? 2.5 : 1.5) * xray.counter
                strokeColor: plane.isCut || plane.dropHere ? Lithic.gold
                    : plane.hovered ? Lithic.alpha(Lithic.fg, 0.8) : Lithic.alpha(Lithic.fg, 0.45)
                ChiselColorBehavior on strokeColor { duration: LithicTokens.motion.hoverIn }
            }

            // The plane's name, riding its corner (above the plates): the top
            // one, except over a spatial picture, whose widgets float near its top.
            Row {
                visible: !plane.isFloat
                z: 2
                x: LithicTokens.space.s4
                transformOrigin: xray.spatial ? Item.BottomLeft : Item.TopLeft
                scale: xray.counter
                y: xray.spatial ? plane.height - height - LithicTokens.space.s4 : LithicTokens.space.s4
                spacing: LithicTokens.space.s2
                layer.enabled: true
                layer.smooth: true
                CutRect {
                    width: ordinal.implicitWidth + LithicTokens.space.s3
                    height: 40
                    cut: LithicTokens.cut.token
                    fill: plane.isCut ? Lithic.gold : Lithic.alpha(Lithic.ground, 0.86)
                    Text {
                        id: ordinal
                        anchors.centerIn: parent
                        text: String(plane.index + 1).padStart(2, "0")
                        color: plane.isCut ? Lithic.onGold : Lithic.fg2
                        font.family: Lithic.font.mono
                        font.pixelSize: 20
                        font.weight: Font.Bold
                    }
                }
                CutRect {
                    width: tagText.implicitWidth + LithicTokens.space.s4
                    height: 40
                    cut: LithicTokens.cut.token
                    fill: Lithic.alpha(Lithic.ground, 0.86)
                    Text {
                        id: tagText
                        anchors.centerIn: parent
                        text: String(plane.modelData.title || "")
                            + (plane.modelData.note && (plane.hovered || plane.dropHere) ? "  ·  " + plane.modelData.note : "")
                        color: Lithic.fg
                        font.family: Lithic.font.sans
                        font.pixelSize: 21
                        font.weight: Font.DemiBold
                    }
                }
            }

            HoverHandler {
                id: planeHover
                enabled: !plane.isFloat
                onHoveredChanged: {
                    if (hovered)
                        xray.hoverPlane = plane.key;
                    else if (xray.hoverPlane === plane.key)
                        xray.hoverPlane = "";
                }
            }

            // The widgets this plane holds, where they sit on the desktop.
            Repeater {
                model: plane.modelData.kind === "widgets" || plane.isFloat ? plane.modelData.ids : []

                Item {
                    id: plate
                    required property string modelData
                    readonly property var rect: xray.rectFor(plate.modelData)
                    readonly property bool selected: StageCfg.StageSession.contains(plate.modelData)
                    readonly property bool movable: xray.spatial
                        ? plate.modelData.indexOf("visualizer") !== 0
                        : !!xray.provider && xray.provider.canLift(plate.modelData)
                    visible: plate.rect !== null
                    // Kept on its plane, even for a box that runs off the screen.
                    x: plate.rect ? Math.max(0, Math.min(plane.width - plate.width, plate.rect.x * xray.k)) : 0
                    y: plate.rect ? Math.max(0, Math.min(plane.height - plate.height, plate.rect.y * xray.k)) : 0
                    width: plate.rect ? Math.max(110 * xray.counter, plate.rect.width * xray.k) : 0
                    height: plate.rect ? Math.max(70 * xray.counter, plate.rect.height * xray.k) : 0
                    opacity: xray.dragId === plate.modelData && !xray.spatial ? 0.35 : 1
                    scale: plateTap.pressed ? 0.97 : plateHover.hovered ? 1.03 : 1
                    Behavior on scale { NumberAnimation { duration: Lithic.duration(LithicTokens.motion.hoverIn); easing.type: Easing.OutCubic } }

                    // The floating plate's shadow on the picture below.
                    Rectangle {
                        visible: plane.isFloat
                        anchors.horizontalCenter: parent.horizontalCenter
                        y: parent.height + plane.lift * 0.55 + 6
                        width: parent.width * 0.8
                        height: Math.max(6, parent.height * 0.14)
                        radius: height / 2
                        color: Qt.rgba(0, 0, 0, 0.35)
                    }
                    Rectangle {
                        visible: plane.isFloat
                        anchors.horizontalCenter: parent.horizontalCenter
                        y: parent.height
                        width: 2
                        height: plane.lift * 0.55 + 6
                        color: Lithic.alpha(Lithic.gold, 0.6)
                    }

                    CutRect {
                        anchors.fill: parent
                        layer.enabled: true
                        layer.smooth: true
                        cut: LithicTokens.cut.small
                        fill: plate.selected ? Lithic.alpha(Lithic.gold, 0.32)
                            : Lithic.alpha(Lithic.fg, plane.isFloat ? 0.2 : 0.13)
                        strokeWidth: (plate.selected ? 3 : 1.5) * xray.counter
                        strokeColor: plate.selected ? Lithic.gold : Lithic.alpha(Lithic.fg, 0.55)
                        ChiselColorBehavior on fill { duration: LithicTokens.motion.hoverIn }
                    }
                    // The name wraps to two lines and then elides, inside the plate.
                    Column {
                        anchors.centerIn: parent
                        width: parent.width - 16 * xray.counter
                        spacing: 2
                        Glyph {
                            anchors.horizontalCenter: parent.horizontalCenter
                            name: xray.provider.glyphFor(plate.modelData)
                            size: Math.max(16, Math.min(30 * xray.counter, plate.height * 0.34))
                            ink: plate.selected ? Lithic.gold : Lithic.fg
                        }
                        Text {
                            visible: plate.height > 46 * xray.counter
                            width: parent.width
                            horizontalAlignment: Text.AlignHCenter
                            wrapMode: Text.Wrap
                            maximumLineCount: 2
                            elide: Text.ElideRight
                            text: xray.provider.labelFor(plate.modelData)
                                + (plane.isFloat ? "  " + Number(xray.provider.wallDepth(plate.modelData)).toFixed(2) : "")
                            color: Lithic.fg
                            font.family: Lithic.font.sans
                            font.pixelSize: 13 * xray.counter
                            font.weight: Font.DemiBold
                        }
                    }

                    HoverHandler {
                        id: plateHover
                        cursorShape: plate.movable ? (xray.spatial ? Qt.SizeVerCursor : Qt.OpenHandCursor) : Qt.PointingHandCursor
                    }
                    TapHandler {
                        id: plateTap
                        onTapped: StageCfg.StageSession.select(plate.modelData)
                    }
                    DragHandler {
                        target: null
                        enabled: plate.movable
                        onActiveChanged: {
                            if (active)
                                xray.beginDrag(plate.modelData, plate.mapToItem(xray, centroid.position.x, centroid.position.y));
                            else
                                xray.endDrag();
                        }
                        onCentroidChanged: if (active)
                            xray.moveDrag(plate.mapToItem(xray, centroid.position.x, centroid.position.y))
                    }
                }
            }
        }
    }

    // The plate being carried between planes.
    CutRect {
        visible: xray.dragId !== "" && !xray.spatial
        x: xray.dragPoint.x - width / 2
        y: xray.dragPoint.y - height / 2
        width: carried.implicitWidth + LithicTokens.space.s4
        height: 34
        z: 1000
        cut: LithicTokens.cut.small
        fill: Lithic.gold
        Row {
            id: carried
            anchors.centerIn: parent
            spacing: LithicTokens.space.s1
            Glyph {
                anchors.verticalCenter: parent.verticalCenter
                name: xray.provider.glyphFor(xray.dragId)
                size: 18
                ink: Lithic.onGold
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: xray.provider.labelFor(xray.dragId)
                    + (xray.dropPlane === "lifted" ? "  →  " + I18n.tr("in front")
                        : xray.dropPlane === "widgets" ? "  →  " + I18n.tr("behind") : "")
                color: Lithic.onGold
                font.family: Lithic.font.sans
                font.pixelSize: 13
                font.weight: Font.DemiBold
            }
        }
    }

    // What X-ray is and how to leave it.
    Row {
        x: LithicTokens.space.s4
        y: xray.height - height - LithicTokens.space.s4
        z: 1001
        spacing: LithicTokens.space.s2
        opacity: Math.max(0, xray.morph * 2 - 1)
        StageChip {
            anchors.verticalCenter: parent.verticalCenter
            glyph: "view_in_ar"
            text: I18n.tr("X-ray")
            tone: "gold"
            solid: true
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            typeRole: "detail"
            text: xray.spatial ? I18n.tr("Drag a widget up or down to change its depth.")
                : xray.cutMode ? I18n.tr("Drag a widget onto another layer to send it behind or bring it in front.")
                : I18n.tr("A flat wallpaper has one layer. Give it depth to tuck widgets behind its subject.")
        }
    }
    Plaque {
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: LithicTokens.space.s4
        z: 1001
        opacity: Math.max(0, xray.morph * 2 - 1)
        kind: "line"
        small: true
        glyph: "close_fullscreen"
        text: I18n.tr("Back to the desktop")
        onClicked: xray.provider.setXray(false)
    }
}
