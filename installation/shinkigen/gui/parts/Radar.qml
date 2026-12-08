pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Lithic
import "../core"

// the networks around as a radar: three dot-matrix rings, a hairline cross with its four
// bearings, and every network a blip. A blip stands at radius (1 - signal / 100) of the
// rings (strong ones near the middle) and at a bearing hashed from its name, so the same
// network always stands in the same place; small corner brackets hold it and its name
// stands beside it in mono, joined by a square leader when it had to step aside. A line
// sweeps while `sweeping` (faster while `scanning`), and each blip swells as it passes.
// The centre holds `centreLabel` when the machine is online without Wi-Fi. Hovering a blip
// says so through hoverChanged; `hot` lights one, `picked` locks one in the accent
Item {
    id: root

    // [{ssid, signal, secure, connected}]
    property var networks: []
    property string hot: ""
    property string picked: ""
    // the wired link in the middle, or "" for none
    property string centreLabel: ""
    property bool sweeping: false
    property bool scanning: false
    property real unit: 1
    // the readout under the rings
    property string readout: ""

    signal hoverChanged(string ssid, bool on)
    signal activated(string ssid)
    signal backgroundTapped()

    readonly property real radius: Math.min(root.width, root.height) / 2
    readonly property real cx: root.width / 2
    readonly property real cy: root.height / 2
    // bearing of the sweep, degrees clockwise from north
    property real angle: 0
    // the blip under the pointer, so a tap on it is not a tap on the empty radar
    property string _under: ""
    // how far a name may stand outside the rings' square, each side
    property real overhang: 0

    readonly property real _box: Math.round(16 * root.unit)
    readonly property real _font: Math.max(7, Math.round(10 * root.unit))

    // where a network's blip stands, in this item
    function blipPoint(ssid) {
        const list = root._layout;
        for (let i = 0; i < list.length; i++)
            if (list[i].ssid === ssid)
                return Qt.point(list[i].x, list[i].y);
        return Qt.point(root.cx, root.cy);
    }

    function _hash(text) {
        let h = 2166136261;
        const s = String(text);
        for (let i = 0; i < s.length; i++) {
            h ^= s.charCodeAt(i);
            h = Math.imul(h, 16777619) >>> 0;
        }
        return h >>> 0;
    }

    function _bearing(ssid) {
        return (root._hash(ssid) % 3600) / 10;
    }

    // every blip's place and its label's. First the blips, the strongest first, each turned
    // a few degrees off its bearing when it would sit on another; then the labels, each on
    // the outer side of its blip, stepping to the other side or down until it is clear
    readonly property var _layout: {
        const out = [];
        const nets = Array.isArray(root.networks) ? root.networks.slice() : [];
        const R = root.radius;
        if (R <= 0)
            return out;
        nets.sort((a, b) => (b.signal || 0) - (a.signal || 0));
        const taken = [];
        // the centre and its own label are taken first
        if (root.centreLabel.length > 0) {
            const w = root._measure(root.centreLabel);
            taken.push({ x: root.cx - root._box, y: root.cy - root._box, w: root._box * 2, h: root._box * 2 });
            taken.push({ x: root.cx + root._box + 6 * root.unit, y: root.cy - 8 * root.unit, w: w, h: 16 * root.unit });
        }
        const lh = Math.round(14 * root.unit);
        const gap = Math.round(6 * root.unit);
        const pad = 4 * root.unit;
        const overlaps = r => taken.some(t => r.x < t.x + t.w + pad && t.x < r.x + r.w + pad
            && r.y < t.y + t.h + pad / 2 && t.y < r.y + r.h + pad / 2);
        const half = root._box / 2;
        const blips = [];
        for (const n of nets) {
            const ssid = String(n.ssid || "");
            const s = Math.max(0, Math.min(100, Number(n.signal) || 0));
            const r = Math.max(0.12, 1 - s / 100) * (R - root._box);
            const home = root._bearing(ssid);
            let b = home, x = 0, y = 0;
            for (let k = 0; k < 24; k++) {
                // home, then one step either way, two steps ...; a step is about 1.6 boxes of arc
                const turn = (k === 0 ? 0 : Math.ceil(k / 2) * (k % 2 === 1 ? 1 : -1))
                    * Math.max(4, (root._box * 1.6) / Math.max(1, r) * 180 / Math.PI);
                b = ((home + turn) % 360 + 360) % 360;
                const rad = b * Math.PI / 180;
                x = Math.round(root.cx + Math.sin(rad) * r);
                y = Math.round(root.cy - Math.cos(rad) * r);
                const box = { x: x - half, y: y - half, w: root._box, h: root._box };
                if (!overlaps(box))
                    break;
            }
            taken.push({ x: x - half, y: y - half, w: root._box, h: root._box });
            blips.push({ ssid: ssid, x: x, y: y, bearing: b, secure: n.secure === true,
                connected: n.connected === true, signal: s });
        }
        for (const m of blips) {
            const x = m.x, y = m.y;
            const w = root._measure(m.ssid);
            const outward = x >= root.cx ? 1 : -1;
            let placed = null;
            for (let step = 0; step < 7 && !placed; step++) {
                const dy = step === 0 ? 0 : Math.ceil(step / 2) * (lh + 2 * root.unit) * (step % 2 === 1 ? 1 : -1);
                for (const side of [outward, -outward]) {
                    let lx = side > 0 ? x + half + gap : x - half - gap - w;
                    // a stepped label needs room for its leader's elbow
                    if (dy !== 0)
                        lx += side * gap;
                    const rect = { x: lx, y: y + dy - lh / 2, w: w, h: lh };
                    if (lx < -root.overhang || lx + w > root.width + root.overhang)
                        continue;
                    if (!overlaps(rect)) {
                        placed = { lx: lx, ly: y + dy, side: side };
                        taken.push(rect);
                        break;
                    }
                }
            }
            if (!placed) {
                const lx = outward > 0 ? x + half + gap : x - half - gap - w;
                placed = { lx: Math.max(-root.overhang, Math.min(root.width + root.overhang - w, lx)), ly: y, side: outward };
            }
            out.push(Object.assign(m, { lx: Math.round(placed.lx), ly: Math.round(placed.ly), side: placed.side, w: w }));
        }
        return out;
    }

    // a name's width as its Text draws it: the face is monospaced, so one advance measured
    // on a laid out Text, times the length (FontMetrics resolves a narrower instance)
    function _measure(text) {
        return Math.ceil(String(text).length * sample.implicitWidth / 10);
    }
    Text {
        id: sample
        visible: false
        text: "MMMMMMMMMM"
        font.family: Lithic.font.mono
        font.pixelSize: root._font
        font.hintingPreference: Font.PreferNoHinting
        renderType: Text.QtRendering
    }

    // the sweep's clock: a quarter turn a second, a half turn while scanning
    FrameAnimation {
        running: root.sweeping && root.visible && !Lithic.reduceMotion
        onTriggered: root.angle = (root.angle + Math.min(0.1, frameTime) * (root.scanning ? 180 : 72)) % 360
    }

    // a tap on the empty radar closes what is open
    TapHandler {
        onTapped: {
            if (root._under.length === 0)
                root.backgroundTapped();
        }
    }

    // ───────────── the instrument ─────────────

    // three rings of dots, drawn once per size and ink
    Canvas {
        id: rings
        anchors.fill: parent
        readonly property color ink: Lithic.fg
        readonly property real pitch: Math.max(4, 7 * root.unit)
        onInkChanged: rings.requestPaint()
        onWidthChanged: rings.requestPaint()
        onHeightChanged: rings.requestPaint()
        onPaint: {
            const ctx = rings.getContext("2d");
            ctx.clearRect(0, 0, rings.width, rings.height);
            const R = root.radius - root._box / 2;
            const dot = Math.max(0.8, 1.1 * root.unit);
            for (let k = 1; k <= 3; k++) {
                const r = R * k / 3;
                const n = Math.max(12, Math.round(2 * Math.PI * r / rings.pitch));
                ctx.fillStyle = Lithic.alpha(rings.ink, k === 3 ? 0.42 : 0.26);
                ctx.beginPath();
                for (let i = 0; i < n; i++) {
                    const a = i / n * Math.PI * 2;
                    const x = root.cx + Math.cos(a) * r, y = root.cy + Math.sin(a) * r;
                    ctx.moveTo(x + dot, y);
                    ctx.arc(x, y, dot, 0, Math.PI * 2);
                }
                ctx.fill();
            }
            // a faint dot grid inside the outer ring
            ctx.fillStyle = Lithic.alpha(rings.ink, 0.07);
            const g = rings.pitch * 3;
            ctx.beginPath();
            for (let y = root.cy - Math.floor(R / g) * g; y <= root.cy + R; y += g)
                for (let x = root.cx - Math.floor(R / g) * g; x <= root.cx + R; x += g) {
                    const dx = x - root.cx, dy = y - root.cy;
                    if (dx * dx + dy * dy < R * R * 0.98) {
                        ctx.moveTo(x + dot * 0.8, y);
                        ctx.arc(x, y, dot * 0.8, 0, Math.PI * 2);
                    }
                }
            ctx.fill();
        }
    }

    // the cross, on whole pixels
    Rectangle {
        x: Math.round(root.cx - root.radius + root._box / 2)
        y: Math.round(root.cy)
        width: Math.round((root.radius - root._box / 2) * 2)
        height: 1
        color: Lithic.vein
    }
    Rectangle {
        x: Math.round(root.cx)
        y: Math.round(root.cy - root.radius + root._box / 2)
        width: 1
        height: Math.round((root.radius - root._box / 2) * 2)
        color: Lithic.vein
    }

    // bearings at the cross's four ends, and the rings' signal levels up the north arm
    Repeater {
        model: [
            { t: "000", x: 0, y: -1 }, { t: "090", x: 1, y: 0 }, { t: "180", x: 0, y: 1 }, { t: "270", x: -1, y: 0 }
        ]
        Text {
            required property var modelData
            readonly property real reach: root.radius - root._box / 2 + Math.round(8 * root.unit)
            x: Math.round(root.cx + modelData.x * reach - (modelData.x === 0 ? width / 2 : modelData.x < 0 ? width : 0))
            y: Math.round(root.cy + modelData.y * reach - (modelData.y === 0 ? height / 2 : modelData.y < 0 ? height : 0))
            text: modelData.t
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.max(7, Math.round(9 * root.unit))
        }
    }
    Repeater {
        model: [1, 2]
        Text {
            required property int modelData
            readonly property real r: (root.radius - root._box / 2) * modelData / 3
            x: Math.round(root.cx + 5 * root.unit)
            y: Math.round(root.cy - r - height - 2 * root.unit)
            // signal at this ring, the radius being 1 - signal
            text: (100 - Math.round(modelData * 100 / 3)) + "%"
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.max(7, Math.round(9 * root.unit))
        }
    }

    // the sweep: a fading wedge behind a hairline
    Item {
        id: sweep
        visible: root.sweeping
        x: root.cx - width / 2
        y: root.cy - height / 2
        width: (root.radius - root._box / 2) * 2
        height: width
        rotation: root.angle

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                strokeColor: "transparent"
                fillGradient: ConicalGradient {
                    centerX: sweep.width / 2
                    centerY: sweep.height / 2
                    // the line points north; the wedge trails it anticlockwise
                    angle: 90
                    GradientStop { position: 0.0; color: Lithic.alpha(Lithic.sel, root.scanning ? 0.26 : 0.16) }
                    GradientStop { position: 0.14; color: Lithic.alpha(Lithic.sel, 0) }
                    GradientStop { position: 1.0; color: Lithic.alpha(Lithic.sel, 0) }
                }
                PathAngleArc {
                    centerX: sweep.width / 2
                    centerY: sweep.height / 2
                    radiusX: sweep.width / 2
                    radiusY: sweep.height / 2
                    startAngle: 0
                    sweepAngle: 360
                }
            }
        }
        Rectangle {
            x: Math.round(sweep.width / 2)
            y: 0
            width: 1
            height: Math.round(sweep.height / 2)
            color: Lithic.alpha(Lithic.sel, 0.8)
        }
    }

    // the wired link at the centre, locked
    Item {
        id: centre
        visible: root.centreLabel.length > 0
        x: Math.round(root.cx - root._box)
        y: Math.round(root.cy - root._box)
        width: root._box * 2
        height: root._box * 2

        Brackets {
            anchors.fill: parent
            color: Lithic.sel
            arm: Math.round(6 * root.unit)
        }
        Rectangle {
            anchors.centerIn: parent
            width: Math.round(8 * root.unit)
            height: width
            radius: width / 2
            color: Lithic.sel
        }
        Text {
            x: centre.width + Math.round(6 * root.unit)
            anchors.verticalCenter: parent.verticalCenter
            text: root.centreLabel
            color: Lithic.sel
            font.family: Lithic.font.mono
            font.pixelSize: root._font
            font.hintingPreference: Font.PreferNoHinting
            renderType: Text.QtRendering
        }
    }

    // ───────────── the blips ─────────────

    Repeater {
        model: root._layout

        Item {
            id: blip
            required property var modelData
            readonly property bool lit: root.hot === blip.modelData.ssid || blip.hovering
            readonly property bool hovering: hit.hovered || tag.hovered
            onHoveringChanged: {
                if (blip.hovering)
                    root._under = blip.modelData.ssid;
                else if (root._under === blip.modelData.ssid)
                    root._under = "";
                root.hoverChanged(blip.modelData.ssid, blip.hovering);
            }
            readonly property bool locked: root.picked === blip.modelData.ssid || blip.modelData.connected
            // how long ago the sweep passed it, as a swell that fades over a third of a turn
            readonly property real since: ((root.angle - blip.modelData.bearing) % 360 + 360) % 360
            readonly property real swell: root.sweeping ? Math.max(0, 1 - blip.since / 120) : 0
            readonly property color tone: blip.lit || blip.locked ? Lithic.sel : Lithic.fg2

            anchors.fill: parent

            // the leader from a label that stepped aside: out, along, in; square corners
            Shape {
                anchors.fill: parent
                visible: blip.modelData.ly !== blip.modelData.y && root.picked !== blip.modelData.ssid
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    strokeColor: blip.lit ? Lithic.sel : Lithic.alpha(Lithic.fg2, 0.6)
                    strokeWidth: 1
                    fillColor: "transparent"
                    capStyle: ShapePath.FlatCap
                    joinStyle: ShapePath.MiterJoin
                    PathPolyline {
                        path: {
                            const m = blip.modelData;
                            const s = m.side;
                            const x0 = m.x + s * root._box / 2 + 0.5;
                            const ex = m.x + s * (root._box / 2 + Math.round(6 * root.unit)) + 0.5;
                            const x1 = s > 0 ? m.lx - 2 * root.unit : m.lx + m.w + 2 * root.unit;
                            return [Qt.point(x0, m.y + 0.5), Qt.point(ex, m.y + 0.5), Qt.point(ex, m.ly + 0.5),
                                Qt.point(x1, m.ly + 0.5)];
                        }
                    }
                }
            }

            Item {
                id: mark
                x: blip.modelData.x - width / 2
                y: blip.modelData.y - height / 2
                width: root._box
                height: root._box

                Brackets {
                    anchors.fill: parent
                    color: blip.tone
                    arm: Math.round((blip.locked ? 6 : 4) * root.unit)
                    opacity: blip.lit || blip.locked ? 1 : 0.8
                }
                Rectangle {
                    anchors.centerIn: parent
                    readonly property real base: (blip.lit || blip.locked ? 6 : 4) * root.unit
                    width: Math.round(base * (1 + 0.6 * blip.swell))
                    height: width
                    radius: width / 2
                    color: blip.lit || blip.locked ? Lithic.sel : Lithic.fg
                    opacity: 0.7 + 0.3 * Math.max(blip.swell, blip.lit ? 1 : 0)
                    Behavior on width {
                        enabled: !root.sweeping
                        NumberAnimation { duration: Lithic.duration(200) }
                    }
                }
            }

            // the blip itself is the control: a little larger than its brackets
            Item {
                id: hitBox
                x: mark.x - Math.round(6 * root.unit)
                y: mark.y - Math.round(6 * root.unit)
                width: mark.width + Math.round(12 * root.unit)
                height: mark.height + Math.round(12 * root.unit)

                Magnet {
                    id: hit
                    label: blip.modelData.ssid
                }
                TapHandler {
                    onTapped: root.activated(blip.modelData.ssid)
                }
            }

            // its name, which answers the pointer too
            Item {
                id: label
                x: blip.modelData.lx
                y: Math.round(blip.modelData.ly - height / 2)
                width: blip.modelData.w
                // the join card names the picked one; its label steps out of the way
                opacity: root.picked === blip.modelData.ssid ? 0 : 1
                Behavior on opacity { NumberAnimation { duration: Lithic.duration(180) } }
                height: Math.round(14 * root.unit)

                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: blip.modelData.ssid
                    color: blip.lit || blip.locked ? Lithic.sel : Lithic.fg2
                    font.family: Lithic.font.mono
                    font.pixelSize: root._font
                    font.hintingPreference: Font.PreferNoHinting
                    renderType: Text.QtRendering
                }

                HoverHandler {
                    id: tag
                    cursorShape: Qt.PointingHandCursor
                }
                TapHandler {
                    onTapped: root.activated(blip.modelData.ssid)
                }
            }
        }
    }

    // the readout under the rings, left of the south bearing
    Text {
        x: Math.round(root.cx - root.radius)
        y: Math.round(root.height - height)
        text: root.readout
        color: Lithic.fg3
        font.family: Lithic.font.mono
        font.pixelSize: Math.max(7, Math.round(9 * root.unit))
        font.letterSpacing: 0.6 * root.unit
    }
}
