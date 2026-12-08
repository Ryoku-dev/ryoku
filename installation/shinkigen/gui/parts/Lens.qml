pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the figure renderer: a cutout photograph set as dither, ASCII or dots by lens.frag, with
// a round lens under the pointer that shows it as another mode (usually the photograph).
// The pointer comes from Pointer, so art laid over this lens never steals its hover: the
// lens opens while the pointer is over the painted picture and inside its matte's box,
// and claims the art for the reticle meanwhile. `scan` (0..1) builds it up: rows above
// the scan line show `lensMode`, rows below `mode`. play() resolves it out of nothing, the
// ASCII cells flickering wrong glyphs until each settles; dissolve() takes it back. The
// picture stands in its box at its own aspect, bottom aligned; paintedRect is where it
// landed. Without a shader backend it is the plain photograph, faded by `reveal`
Item {
    id: root

    property url source
    // 0 photo, 1 dither, 2 ascii, 3 dots
    property int mode: 1
    property real unit: 1
    // each mode's own grain: ASCII glyphs large enough to read, dots a little finer, the
    // dither a fine 1-bit grain
    property real cell: root.mode === 2 ? 11 * root.unit
        : root.mode === 1 ? 2.5 * root.unit : 7 * root.unit
    property real reveal: 1
    property real lensRadius: 110 * root.unit
    property int lensMode: 0
    property bool interactive: true
    property bool ambient: false
    // 0..1: rows above show lensMode, rows below mode; 0 off, 1 all lensMode
    property real scan: 0
    // a GlyphAtlas to share; without one the lens keeps its own when it draws ASCII
    property Item atlas: null
    property color ink: Lithic.fg
    property color accent: Lithic.sel
    property int alignment: Image.AlignHCenter
    // tone levels for lens.frag: black point, white point, gamma
    property vector3d levels: Qt.vector3d(0, 1, 1)
    // the ASCII tone ramp, dark to light; the atlas holds it followed by the edge glyphs
    property string ramp: " .:-=+*#%@"
    readonly property string edgeGlyphs: "-/|\\"
    // the matte's box in 0..1 of the picture, measured once it loads
    property rect matteBox: Qt.rect(0, 0, 1, 1)
    // the matte's right edge row by row, top to bottom, in 0..1 of the picture (-1 where a
    // row is empty); measured with matteBox, empty until then
    property var matteRight: []

    readonly property bool ready: picture.status === Image.Ready
    readonly property rect paintedRect: Qt.rect(face.x, face.y, face.width, face.height)
    // the loaded picture, a texture provider for effects laid over the lens
    readonly property Item image: picture
    // the pointer over the matte, in this item's coordinates
    readonly property bool hovered: root._hovered
    readonly property point pointer: root._local
    readonly property bool _soft: GraphicsInfo.api === GraphicsInfo.Software
    readonly property bool _ascii: root.mode === 2 || root.lensMode === 2 && root.lensRadius > 0

    signal resolved()

    property real _scramble: 0
    property bool _pending: false
    property bool _claimed: false
    // where the lens stands: the pointer while over the figure, its last place as it closes
    property point _lensAt: Qt.point(-1e4, -1e4)
    readonly property Item _atlas: root.atlas ? root.atlas : ownAtlas.item
    readonly property point _local: {
        void Pointer.x;
        void Pointer.y;
        return Pointer.inside ? root.mapFromItem(null, Pointer.x, Pointer.y) : Qt.point(-1e4, -1e4);
    }
    readonly property bool _hovered: {
        if (!root.interactive || root._soft || Look.lite || !root.visible || !root.ready || !Pointer.inside)
            return false;
        const p = root._local;
        const m = root.matteBox;
        const x0 = face.x + m.x * face.width, y0 = face.y + m.y * face.height;
        return p.x >= x0 && p.x <= x0 + m.width * face.width && p.y >= y0 && p.y <= y0 + m.height * face.height;
    }

    implicitWidth: 520
    implicitHeight: 900

    on_LocalChanged: {
        if (root._hovered)
            root._lensAt = root._local;
    }
    on_HoveredChanged: {
        if (root._hovered) {
            root._lensAt = root._local;
            root._claimed = true;
            Pointer.claimArt(root);
        } else if (root._claimed) {
            root._claimed = false;
            Pointer.releaseArt(root);
        }
    }
    Component.onDestruction: {
        if (root._claimed)
            Pointer.releaseArt(root);
    }

    function play() {
        dissolving.stop();
        resolving.stop();
        root._pending = false;
        if (Lithic.reduceMotion || Look.lite) {
            root.reveal = 1;
            root.resolved();
            return;
        }
        root.reveal = 0;
        if (picture.status === Image.Ready)
            resolving.start();
        else
            root._pending = true;
    }

    function dissolve() {
        resolving.stop();
        root._pending = false;
        if (Lithic.reduceMotion || Look.lite) {
            dissolving.stop();
            root.reveal = 0;
            return;
        }
        dissolving.start();
    }

    NumberAnimation {
        id: resolving
        target: root
        property: "reveal"
        to: 1
        duration: 520
        easing.type: Easing.OutCubic
        onFinished: root.resolved()
    }

    NumberAnimation {
        id: dissolving
        target: root
        property: "reveal"
        to: 0
        duration: 230
        easing.type: Easing.InCubic
    }

    // the glyph clock runs only while cells still flicker
    FrameAnimation {
        running: root.visible && !root._soft && !Lithic.reduceMotion && !Look.lite && root.reveal < 1
        onTriggered: root._scramble += Math.min(0.1, frameTime)
    }

    Loader {
        id: ownAtlas
        active: !root.atlas && !root._soft && root._ascii
        sourceComponent: GlyphAtlas {
            ramp: root.ramp + root.edgeGlyphs
            // ASCII cells are square: square tiles at twice the cell keep glyphs readable
            font: Lithic.font.mono
            cellW: Math.max(12, Math.round(2 * (root.mode === 2 ? root.cell : 11 * root.unit)))
            cellH: Math.max(12, Math.round(2 * (root.mode === 2 ? root.cell : 11 * root.unit)))
        }
    }

    // a picture from grabToImage() (its url reads "itemgrabber:#n") or another image provider
    function _provided(s) {
        return s.startsWith("itemgrabber:") || s.startsWith("image://");
    }

    // the picture loads once its requested size is set: a file at a height fitting the box,
    // a provided picture at its own size, since the grab provider refuses any request
    function _load() {
        const s = root.source.toString();
        if (s === "" || root._provided(s)) {
            picture.sourceSize = undefined;
        } else {
            const h = Math.min(2048, Math.max(256, Math.round(root.height * 1.5)));
            if (picture.sourceSize.height !== h)
                picture.sourceSize = Qt.size(0, h);
        }
        picture.source = root.source;
    }
    onSourceChanged: root._load()
    onHeightChanged: {
        if (!root._provided(root.source.toString()))
            root._load();
    }
    Component.onCompleted: root._load()

    Image {
        id: picture
        anchors.fill: parent
        asynchronous: true
        cache: true
        smooth: true
        mipmap: true
        fillMode: Image.PreserveAspectFit
        horizontalAlignment: root.alignment
        verticalAlignment: Image.AlignBottom
        // the shader draws it; it shows itself only without one
        visible: root._soft
        opacity: root.reveal

        onStatusChanged: {
            if (picture.status === Image.Ready && root._pending) {
                root._pending = false;
                resolving.start();
            }
        }
    }

    // measures the matte's box once from a small copy, so the lens opens only over the
    // figure and not over the empty margins around it
    Canvas {
        id: probe
        // a provided picture refuses the sized load a Canvas asks for; its matte box stays
        // the whole picture
        readonly property string url: root._provided(root.source.toString()) ? "" : root.source.toString()
        readonly property real aspect: picture.implicitHeight > 0 ? picture.implicitWidth / picture.implicitHeight : 0
        width: probe.aspect > 0 ? Math.max(4, Math.round(64 * probe.aspect)) : 1
        height: probe.aspect > 0 ? 64 : 1
        opacity: 0
        enabled: false
        renderTarget: Canvas.Image

        onUrlChanged: {
            root.matteBox = Qt.rect(0, 0, 1, 1);
            root.matteRight = [];
            if (probe.url !== "")
                probe.loadImage(probe.url);
            probe.requestPaint();
        }
        onWidthChanged: probe.requestPaint()
        onImageLoaded: probe.requestPaint()
        Component.onCompleted: {
            if (probe.url !== "")
                probe.loadImage(probe.url);
        }

        onPaint: {
            if (probe.aspect <= 0 || probe.url === "" || !probe.isImageLoaded(probe.url))
                return;
            const w = probe.width, h = probe.height;
            const ctx = probe.getContext("2d");
            // the canvas draws in logical pixels and reads back in device pixels, at a ratio
            // that differs by platform: fill the drawing area once and measure how wide it
            // reads back, then read the picture over exactly that
            ctx.clearRect(0, 0, w, h);
            ctx.fillStyle = "white";
            ctx.fillRect(0, 0, w, h);
            const probeW = Math.ceil(w * 4), probeH = Math.ceil(h * 4);
            const extent = ctx.getImageData(0, 0, probeW, probeH);
            let W = 0, H = 0;
            while (W < extent.width && extent.data[W * 4 + 3] >= 128)
                W++;
            while (H < extent.height && extent.data[H * extent.width * 4 + 3] >= 128)
                H++;
            ctx.clearRect(0, 0, w, h);
            if (W === 0 || H === 0)
                return;
            ctx.drawImage(probe.url, 0, 0, w, h);
            const img = ctx.getImageData(0, 0, W, H);
            ctx.clearRect(0, 0, w, h);
            const a = img.data;
            W = img.width;
            H = img.height;
            let x0 = W, y0 = H, x1 = -1, y1 = -1;
            const right = [];
            for (let y = 0; y < H; y++) {
                let edge = -1;
                for (let x = 0; x < W; x++)
                    if (a[(y * W + x) * 4 + 3] >= 128) {
                        x0 = Math.min(x0, x);
                        y0 = Math.min(y0, y);
                        x1 = Math.max(x1, x);
                        y1 = Math.max(y1, y);
                        edge = x;
                    }
                right.push(edge < 0 ? -1 : (edge + 1) / W);
            }
            root.matteRight = right;
            root.matteBox = x1 < 0 ? Qt.rect(0, 0, 1, 1)
                : Qt.rect(x0 / W, y0 / H, (x1 + 1 - x0) / W, (y1 + 1 - y0) / H);
        }
    }

    // the rectangle the picture paints in
    Item {
        id: face
        readonly property real _h: picture.horizontalAlignment === Image.AlignLeft ? 0
            : picture.horizontalAlignment === Image.AlignRight ? 1 : 0.5
        x: Math.round((root.width - picture.paintedWidth) * face._h)
        y: Math.round(root.height - picture.paintedHeight)
        width: picture.paintedWidth
        height: picture.paintedHeight
    }

    // the lens grows in over the figure and shrinks away when the pointer leaves
    property real _lens: root._hovered && !Lithic.reduceMotion ? root.lensRadius : 0
    Behavior on _lens {
        id: lensMotion
        NumberAnimation {
            duration: Lithic.duration(lensMotion.targetValue > 0 ? 380 : 220)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: lensMotion.targetValue > 0 ? [0.16, 1, 0.3, 1, 1, 1] : [0.7, 0, 0.84, 0, 1, 1]
        }
    }

    ShaderEffect {
        id: shader
        visible: !root._soft && root.ready && root.reveal > 0
        // the lite film draws the figure once into a texture and repaints it only when a
        // uniform changes, never on another item's frame
        layer.enabled: Look.lite
        x: face.x
        y: face.y
        width: face.width
        height: face.height

        property var source: picture
        property var atlas: root._atlas && root._atlas.texture ? root._atlas.texture : picture
        property size size: Qt.size(shader.width, shader.height)
        property real mode: root.mode
        property real cell: Math.max(1, root.cell)
        property color ink: root.ink
        property color accent: root.accent
        property real reveal: root.reveal
        property real scramble: root._scramble
        property point pointer: root._lens > 0.5
            ? Qt.point(root._lensAt.x - shader.x, root._lensAt.y - shader.y) : Qt.point(-1e4, -1e4)
        property real lensRadius: root._lens
        property real lensMode: root.lensMode
        property size atlasGrid: root._atlas ? root._atlas.grid : Qt.size(1, 1)
        // the tone ramp only; the edge glyphs after it are the shader's own
        property real glyphs: root.ramp.length
        property vector3d levels: root.levels
        // the lite film shows each part settled: no live scan
        property real scan: Look.lite ? 0 : root.scan
        // the shader keeps a clock it does not use here
        property real time: 0

        fragmentShader: Qt.resolvedUrl("../shaders/lens.frag.qsb")
    }
}
