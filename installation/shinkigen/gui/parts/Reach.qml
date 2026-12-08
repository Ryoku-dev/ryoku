pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import QtQuick.Effects
import Quickshell.Io
import Lithic
import "../core"

// two hands reaching for Ryoku: a human hand from above and a cyborg hand from below, white
// ink engravings (art/hands) drawn as a 1-bit ordered dither (shaders/handdither), their
// fingertips on one vertical axis with the 力 mark between them. A wave of sel leaves the
// mark and climbs both arms while the install runs. `progress` closes the gap, chased slowly
// so a step never jumps; at 1 the fingertips meet the mark and, once, it shines: a bloom at
// the contact, a ring and rays, the mark gone gold, warm light on both fingertips, then an
// afterglow that stays. Dust drifts along the axis into the mark (out of it, gold, after the
// touch) and the hands breathe while ambient.
// The install's six steps read in a column at the right margin, 06 at the top: each label
// on a straight leader to its tick on a step scale that fills from 01 up as the install
// goes. `mood`: "run", "fail" (the hands draw back a little and dim, the mark jasper, no
// wave), "cancel" (they withdraw). `settled` starts touched with the afterglow and no burst
// (Done). Reduced motion snaps the hands per step, holds the dither still and stops the
// wave. A light machine (`Look.lite`: software rendering or a virtual machine) draws the
// plain engravings still: the hands stand at `progress` (which the page moves once a second
// there), no dither, no wave, no dust, no breath, no masks, and a static glow at the touch
Item {
    id: root

    // where the mark's centre line sits: the middle of this band (item coordinates)
    property real bandTop: 0
    property real bandBottom: root.height
    property real unit: 1
    property bool ambient: false
    // the page is on screen: only then does anything move
    property bool live: true
    // 0..1, the install's progress
    property real progress: 0
    // each step's share of `progress` (any scale), so the step scale and the per-step snap
    // read the same honest measure
    property var weights: [1, 1, 1, 1, 1, 1]
    property string mood: "run"
    property bool settled: false
    // the step column
    property bool showSteps: true
    property var labels: []
    property var states: []
    property real labelWidth: Math.round(176 * root.unit)

    readonly property bool touched: root._glow > 0
    // the burst is playing
    readonly property bool shining: burst.running
    // the burst is over (or was never needed): the page may move on
    signal shone()

    readonly property bool soft: GraphicsInfo.api === GraphicsInfo.Software
    readonly property bool lite: root.soft || Look.lite === true
    // reduced motion moves the hands a whole step at a time
    readonly property bool motion: !Lithic.reduceMotion
    // everything that moves on its own: the glide, dust, breath, the burst, the masked fade
    readonly property bool rich: root.motion && !root.lite

    // ───────────── the art ─────────────

    readonly property string _dir: Look.guiDir + "/art/hands"
    property var _meta: ({})
    readonly property var _human: root._meta.human || { width: 377, height: 1061, tip: [112, 1052] }
    readonly property var _cyborg: root._meta.cyborg || { width: 591, height: 1096, tip: [298, 8] }

    FileView {
        id: metaFile
        path: root._dir + "/hands.json"
        blockLoading: true
        printErrors: false
    }

    Component.onCompleted: {
        try {
            root._meta = JSON.parse(metaFile.text() || "{}");
        } catch (e) {
            console.warn("Reach: hands.json unreadable:", e);
        }
        if (root.settled) {
            root.shown = 1;
            root._glow = 1;
        } else if (!root.rich) {
            root.shown = root.target;
        }
    }

    // ───────────── geometry ─────────────

    readonly property real _band: Math.max(1, root.bandBottom - root.bandTop)
    // the ink scale: both hands drawn at one scale, set by the band
    readonly property real s: root._band / 1378
    readonly property real cy: Math.round((root.bandTop + root.bandBottom) / 2)
    readonly property real markH: Math.round(72 * root.unit)
    readonly property real markW: Math.round(root.markH * 556 / 482)
    // the step column on the right, the scale just left of it
    readonly property real labelX: Math.round(root.width - root.labelWidth)
    readonly property real scaleX: Math.round(root.labelX - 40 * root.unit)
    // the axis: both hands' extent (left of the tips and right of them) centred in the room
    // left of the scale
    readonly property real _left: Math.max(root._human.tip[0], root._cyborg.tip[0]) * root.s
    readonly property real _right: Math.max(root._human.width - root._human.tip[0], root._cyborg.width - root._cyborg.tip[0]) * root.s
    // (the same with or without the step column, so Done stands where Installing left off)
    readonly property real axisX: Math.round((root.scaleX - 40 * root.unit - root._left - root._right) / 2 + root._left)
    // fingertip distance from the centre: far at 0, on the mark's edge at 1
    readonly property real reachFar: root._band * 0.25
    readonly property real reachNear: Math.round(root.markH / 2 + 6 * root.unit)

    // ───────────── motion ─────────────

    // where each step starts along `progress`, 0 to 1
    readonly property var _starts: {
        const w = root.weights.length > 0 ? root.weights : [1];
        const total = w.reduce((a, b) => a + b, 0) || 1;
        const out = [0];
        let sum = 0;
        for (let k = 0; k < w.length; k++) {
            sum += w[k];
            out.push(sum / total);
        }
        return out;
    }
    // progress as steps: 2.5 is halfway through the third
    function _steps(p) {
        const st = root._starts;
        const n = st.length - 1;
        if (p >= 1)
            return n;
        for (let k = 0; k < n; k++) {
            if (p < st[k + 1])
                return k + Math.max(0, p - st[k]) / Math.max(1e-6, st[k + 1] - st[k]);
        }
        return n;
    }

    // where the hands head: a failure draws back a little, a cancel withdraws
    readonly property real target: {
        let p = Math.max(0, Math.min(1, root.progress));
        // reduced motion: one snap per step, never a creep
        if (!root.motion)
            p = root._starts[Math.floor(root._steps(p) + 1e-6)];
        if (root.settled)
            return 1;
        if (root.mood === "cancel")
            return -0.12;
        if (root.mood === "fail")
            return Math.max(-0.05, p - 0.12);
        return p;
    }
    // where they are: chased toward the target, slowly
    property real shown: 0
    property real t: 0
    // 0 before the touch, then the burst's clock to 1, held at 1 as afterglow
    property real _glow: 0
    readonly property real gap: root.reachNear + (root.reachFar - root.reachNear) * (1 - root.shown)
    readonly property real breath: root.rich && root.ambient ? Math.sin(root.t * 0.55) : 0
    readonly property real humanTipY: root.cy - root.gap + root.breath * 3 * root.unit
    readonly property real cyborgTipY: root.cy + root.gap - Math.sin(root.t * 0.55 + 1.2) * (root.rich && root.ambient ? 3 * root.unit : 0)

    // without the glide (reduced motion, a light machine) the hands stand where the target
    // is: the page moves it once a second there, so one redraw carries the whole change
    onTargetChanged: {
        if (!root.rich)
            root.shown = root.target;
    }
    onRichChanged: {
        if (!root.rich)
            root.shown = root.target;
    }

    FrameAnimation {
        id: clock
        running: root.live && root.rich
            && (Math.abs(root.target - root.shown) > 0.0004 || root.ambient || burst.running)
        onTriggered: {
            const dt = Math.min(0.1, clock.frameTime);
            root.t += dt;
            const d = root.target - root.shown;
            // a slow chase: a step's jump in progress becomes a long glide
            root.shown = Math.abs(d) < 0.0004 ? root.target : root.shown + d * (1 - Math.exp(-dt / 1.1));
            root._maybeTouch();
        }
    }

    // the touch: once the fingertips are on the mark while the install is complete
    function _maybeTouch() {
        if (root._glow > 0 || root.mood !== "run" || root.target < 1 || root.shown < 0.996)
            return;
        if (!root.rich) {
            root._glow = 1;
            root.shone();
            return;
        }
        burst.start();
    }

    onShownChanged: {
        if (!root.rich)
            root._maybeTouch();
    }
    onMoodChanged: {
        if (root.mood !== "run" && !root.settled) {
            burst.stop();
            root._glow = 0;
        }
    }

    NumberAnimation {
        id: burst
        target: root
        property: "_glow"
        from: 0.0001
        to: 1
        duration: 1700
        easing.type: Easing.Linear
        onFinished: root.shone()
    }

    // a burst phase: 0 before a, 1 after b, smooth between
    function _seg(a, b) {
        const x = Math.max(0, Math.min(1, (root._glow - a) / (b - a)));
        return x * x * (3 - 2 * x);
    }

    // the afterglow's slow breath
    readonly property real _after: root._glow >= 1 ? 1 + (root.rich && root.ambient ? 0.08 * Math.sin(root.t * 0.8) : 0) : 0
    readonly property color _ink: root.mood === "fail" ? Lithic.jasper
        : root.mood === "cancel" ? Lithic.fg2
        : root.touched ? Lithic.gold : Lithic.fg
    readonly property real _handOpacity: root.mood === "fail" ? 0.62 : root.mood === "cancel" ? 0.5 : 1

    // ───────────── the hands ─────────────

    // both hands in one layer, faded into the screen's top and bottom edges
    Item {
        id: ink
        anchors.fill: parent
        opacity: root._handOpacity
        layer.enabled: !root.lite
        layer.effect: MultiEffect {
            maskEnabled: true
            maskSource: fade
            // threshold 0.5 with full spread maps the mask's alpha 0..1 straight to 0..1
            maskThresholdMin: 0.5
            maskSpreadAtMin: 1
        }
        Behavior on opacity {
            NumberAnimation { duration: Lithic.duration(700) }
        }

        // the engravings: the dither's sources, drawn plain only on a light machine
        Image {
            id: humanArt
            visible: root.lite
            source: "file://" + root._dir + "/human.webp"
            width: Math.round(root._human.width * root.s)
            height: Math.round(root._human.height * root.s)
            x: Math.round(root.axisX - root._human.tip[0] * root.s)
            y: Math.round(root.humanTipY - root._human.tip[1] * root.s)
            sourceSize: Qt.size(Math.round(humanArt.width * 1.5), Math.round(humanArt.height * 1.5))
            fillMode: Image.Stretch
            smooth: true
            mipmap: root.lite
            asynchronous: true
        }

        Image {
            id: cyborgArt
            visible: root.lite
            source: "file://" + root._dir + "/cyborg.webp"
            width: Math.round(root._cyborg.width * root.s)
            height: Math.round(root._cyborg.height * root.s)
            x: Math.round(root.axisX - root._cyborg.tip[0] * root.s)
            y: Math.round(root.cyborgTipY - root._cyborg.tip[1] * root.s)
            sourceSize: Qt.size(Math.round(cyborgArt.width * 1.5), Math.round(cyborgArt.height * 1.5))
            fillMode: Image.Stretch
            smooth: true
            mipmap: root.lite
            asynchronous: true
        }

        ShaderEffect {
            anchors.fill: parent
            visible: !root.lite
            readonly property size size: Qt.size(width, height)
            readonly property rect humanRect: Qt.rect(humanArt.x, humanArt.y, humanArt.width, humanArt.height)
            readonly property rect cyborgRect: Qt.rect(cyborgArt.x, cyborgArt.y, cyborgArt.width, cyborgArt.height)
            readonly property point mark: Qt.point(root.axisX, root.cy)
            readonly property real reach: Math.max(1, root.cy, root.height - root.cy)
            // 3 px at the art's design scale, never under 2
            readonly property real cell: Math.max(2, Math.round(3 * root.s / 0.62))
            readonly property real time: root.t
            readonly property real wave: root.motion && root.mood === "run" ? (root.touched ? 0.6 : 1) : 0
            readonly property real shimmer: root.motion ? 1 : 0
            readonly property color ink: root._ink
            readonly property color sel: Lithic.sel
            readonly property var human: humanArt
            readonly property var cyborg: cyborgArt
            fragmentShader: Qt.resolvedUrl("../shaders/handdither.frag.qsb")
        }
    }

    // the edge fade: clear at the screen's top and bottom (the arms come out of the dark and
    // stay clear of the frame's HUD line and rod), whole across the band. A light machine
    // lays ground over the arms' ends instead of masking a layer every frame
    Column {
        visible: root.lite
        x: Math.round(root.axisX - root._left - 8 * root.unit)
        width: Math.round(root._left + root._right + 16 * root.unit)

        Rectangle {
            width: parent.width
            height: Math.max(1, Math.round(root.bandTop * 1.1))
            gradient: Gradient {
                GradientStop { position: 0.0; color: Lithic.ground }
                GradientStop { position: Math.min(0.95, 24 * root.unit / Math.max(1, root.bandTop * 1.1)); color: Lithic.ground }
                GradientStop { position: 1.0; color: Lithic.alpha(Lithic.ground, 0) }
            }
        }
        Item {
            width: 1
            height: Math.max(0, Math.round(root.bandBottom - 48 * root.unit) - Math.round(root.bandTop * 1.1))
        }
        Rectangle {
            id: fadeFoot
            readonly property real h: Math.max(1, root.height - Math.round(root.bandBottom - 48 * root.unit))
            width: parent.width
            height: h
            gradient: Gradient {
                GradientStop { position: 0.0; color: Lithic.alpha(Lithic.ground, 0) }
                GradientStop { position: Math.max(0.05, 1 - 56 * root.unit / fadeFoot.h); color: Lithic.ground }
                GradientStop { position: 1.0; color: Lithic.ground }
            }
        }
    }

    Item {
        id: fade
        anchors.fill: parent
        visible: false
        layer.enabled: true

        readonly property real h: Math.max(1, root.height)

        Rectangle {
            anchors.fill: parent
            gradient: Gradient {
                GradientStop { position: 0.0; color: "transparent" }
                GradientStop { position: Math.max(0.005, 24 * root.unit / fade.h); color: "transparent" }
                GradientStop { position: Math.max(0.01, root.bandTop * 1.1 / fade.h); color: "white" }
                GradientStop { position: Math.min(0.97, (root.bandBottom - 48 * root.unit) / fade.h); color: "white" }
                GradientStop { position: Math.min(0.985, (root.height - 56 * root.unit) / fade.h); color: "transparent" }
                GradientStop { position: 1.0; color: "transparent" }
            }
        }
    }

    // ───────────── between the fingertips ─────────────

    // the hairline that joins them, fading toward the mark
    Rectangle {
        x: root.axisX
        y: Math.round(root.humanTipY + 6 * root.unit)
        width: 1
        height: Math.max(0, Math.round(root.cyborgTipY - root.humanTipY - 12 * root.unit))
        visible: height > root.markH && !root.touched
        gradient: Gradient {
            GradientStop { position: 0.0; color: Lithic.alpha(Lithic.fg, 0.32) }
            GradientStop { position: 0.5; color: Lithic.alpha(Lithic.fg, 0.04) }
            GradientStop { position: 1.0; color: Lithic.alpha(Lithic.fg, 0.32) }
        }
    }

    // dust: drifting down from the human fingertip and up from the cyborg's into the mark;
    // after the touch it leaves the mark, gold, along the axis
    Repeater {
        model: root.rich ? 64 : 0

        Rectangle {
            id: mote
            required property int index
            readonly property real r1: root._hash(mote.index * 3 + 1)
            readonly property real r2: root._hash(mote.index * 3 + 2)
            readonly property real r3: root._hash(mote.index * 3 + 3)
            readonly property bool fromTop: mote.index % 2 === 0
            readonly property real f: (root.t * (0.05 + 0.06 * mote.r1) + mote.r2) % 1
            readonly property real side: (mote.r3 - 0.5) * 2
            readonly property bool out: root.touched
            readonly property real startY: mote.fromTop ? root.humanTipY + 4 * root.unit : root.cyborgTipY - 4 * root.unit
            readonly property real endY: mote.fromTop ? root.cy - root.markH * 0.32 : root.cy + root.markH * 0.32
            readonly property real farY: mote.fromTop ? root.cy - 280 * root.unit * (0.5 + mote.r1) : root.cy + 280 * root.unit * (0.5 + mote.r1)
            readonly property real along: mote.out ? root.cy + (mote.farY - root.cy) * mote.f : mote.startY + (mote.endY - mote.startY) * mote.f
            readonly property real spread: (mote.out ? mote.f : 1 - mote.f) * (12 + 46 * mote.r1 * mote.r1) * root.unit

            width: Math.max(2, Math.round((2 + 3 * mote.r3 * mote.r3) * root.unit))
            height: mote.width
            radius: mote.width / 2
            x: Math.round(root.axisX + mote.side * mote.spread + Math.sin(root.t * 1.3 + mote.r2 * 6.28) * 2 * root.unit - mote.width / 2)
            y: Math.round(mote.along - mote.height / 2)
            color: mote.out ? Lithic.gold : Lithic.mix(Lithic.fg2, Lithic.sel, Math.pow(mote.f, 3))
            opacity: (root.ambient ? 1 : 0) * Math.sin(Math.PI * mote.f) * (mote.out ? 0.85 : 0.75)
                * (root.mood === "run" ? 1 : 0.3)
            visible: mote.opacity > 0.01 && (mote.out || Math.abs(mote.endY - mote.startY) > 8 * root.unit)
        }
    }

    function _hash(n) {
        const x = Math.sin(n * 12.9898 + 4.1414) * 43758.5453;
        return x - Math.floor(x);
    }

    // ───────────── the light ─────────────

    // the bloom: a gold well of light behind the mark; it flashes at the touch and stays
    Glow {
        cx: root.axisX
        cy: root.cy
        radius: Math.round(root.markH * (1.2 + 2.6 * root._seg(0, 0.18)))
        tone: Lithic.gold
        strength: !root.rich
            ? (root.touched ? 0.55 : 0)
            : Math.max(0.95 * root._seg(0, 0.1) * (1 - root._seg(0.25, 0.9)),
                0.5 * root._seg(0.3, 1) * (root._glow >= 1 ? root._after : 1))
    }

    // the white-hot instant of contact, gone before the ring has run out
    Glow {
        cx: root.axisX
        cy: root.cy
        radius: Math.round(root.markH * (0.7 + 0.9 * root._seg(0, 0.12)))
        tone: Lithic.mix(Lithic.gold, Lithic.fg, 0.7)
        strength: root.rich ? root._seg(0, 0.05) * (1 - root._seg(0.12, 0.45)) : 0
    }

    // a soft warm core that outlives the flash
    Glow {
        cx: root.axisX
        cy: root.cy
        radius: Math.round(root.markH * 1.05)
        tone: Lithic.mix(Lithic.gold, Lithic.fg, 0.35)
        strength: root.touched ? (!root.rich ? 0.45 : 0.6 * root._seg(0, 0.12) * (root._glow >= 1 ? root._after : 1)) : 0
    }

    // warm rim light on both fingertips
    Glow {
        cx: root.axisX
        cy: Math.round(root.humanTipY)
        radius: Math.round(root.markH * 0.8)
        tone: Lithic.gold
        strength: root.touched ? (root.rich ? 0.55 * root._seg(0.02, 0.2) * (1 - 0.4 * root._seg(0.35, 1)) : 0.33) : 0
    }
    Glow {
        cx: root.axisX
        cy: Math.round(root.cyborgTipY)
        radius: Math.round(root.markH * 0.8)
        tone: Lithic.gold
        strength: root.touched ? (root.rich ? 0.55 * root._seg(0.02, 0.2) * (1 - 0.4 * root._seg(0.35, 1)) : 0.33) : 0
    }

    // the shockwave: two thin rings that run out from the contact
    Repeater {
        model: root.rich ? 2 : 0

        Rectangle {
            id: ring
            required property int index
            readonly property real k: root._seg(0.02 + ring.index * 0.1, 0.62 + ring.index * 0.12)
            readonly property real d: Math.round(root.markH * (0.6 + (6.4 - ring.index * 2) * ring.k))
            visible: root._glow > 0 && root._glow < 1 && ring.k > 0 && ring.k < 1
            x: Math.round(root.axisX - ring.d / 2)
            y: Math.round(root.cy - ring.d / 2)
            width: ring.d
            height: ring.d
            radius: ring.d / 2
            color: "transparent"
            border.width: Math.max(1, Math.round((3.2 - ring.index * 1.4) * root.unit * (1 - ring.k) + 1))
            border.color: ring.index === 0 ? Lithic.gold : Lithic.mix(Lithic.gold, Lithic.fg, 0.5)
            opacity: (1 - ring.k) * (ring.index === 0 ? 0.9 : 0.55)
        }
    }

    // rays: thin spokes of light that shoot out and fade
    Repeater {
        model: root.rich ? 18 : 0

        Item {
            id: ray
            required property int index
            readonly property real r: root._hash(ray.index + 40)
            readonly property real k: root._seg(0.03 + ray.r * 0.04, 0.5 + ray.r * 0.15)
            readonly property real len: Math.round(root.markH * (2.2 + 4 * ray.r) * ray.k)
            visible: root._glow > 0 && root._glow < 1 && ray.k > 0 && ray.k < 1
            x: root.axisX
            y: root.cy
            rotation: ray.index * (360 / 18) + (ray.r - 0.5) * 12

            Rectangle {
                x: Math.round(root.markH * 0.55 * ray.k)
                y: -height / 2
                width: ray.len
                height: Math.max(1, Math.round((ray.index % 3 === 0 ? 2.5 : 1.5) * root.unit))
                opacity: Math.sin(Math.PI * ray.k)
                gradient: Gradient {
                    orientation: Gradient.Horizontal
                    GradientStop { position: 0.0; color: Lithic.alpha(Lithic.gold, 0.9) }
                    GradientStop { position: 1.0; color: Lithic.alpha(Lithic.gold, 0) }
                }
            }
        }
    }

    // ───────────── the mark ─────────────

    RyokuMark {
        id: mark
        width: root.markW
        height: root.markH
        x: Math.round(root.axisX - root.markW / 2)
        y: Math.round(root.cy - root.markH / 2)
        ink: root._ink
        accent: root.mood === "fail" ? Lithic.jasper : root.touched ? Lithic.mix(Lithic.gold, Lithic.fg, 0.6) : Lithic.sel
        // the flash lifts it a touch
        scale: 1 + 0.08 * Math.sin(Math.PI * root._seg(0, 0.3)) * (root._glow < 1 ? 1 : 0)
        Behavior on ink {
            ColorAnimation { duration: Lithic.duration(420) }
        }
    }

    // ───────────── the steps ─────────────

    // the rows: 06 at the top down to 01, spread around the mark's line; each step owns the
    // stretch of scale half a row either side of its tick
    readonly property real _rowGap: Math.min(Math.round(64 * root.unit), Math.floor(root._band * 0.6 / 6))
    readonly property real _rowTop: root.cy - root._rowGap * 2.5
    readonly property real _rowBottom: root.cy + root._rowGap * 2.5

    Item {
        id: steps
        anchors.fill: parent
        visible: root.showSteps && root.labels.length > 0

        // the scale: a hairline through all six stretches, filling from 01 up with the
        // progress measured in steps, so the fill crosses a tick halfway through its step
        Rectangle {
            x: root.scaleX
            y: Math.round(root._rowTop - root._rowGap / 2)
            width: 1
            height: Math.round(root._rowGap * root.labels.length)
            color: Lithic.vein
        }
        Rectangle {
            x: root.scaleX - 1
            width: 3
            height: Math.round(root._rowGap * root._steps(Math.max(0, Math.min(1, root.shown))))
            y: Math.round(root._rowBottom + root._rowGap / 2 - height)
            color: root.mood === "fail" ? Lithic.jasper : root.mood === "cancel" ? Lithic.fg2 : root.touched ? Lithic.gold : Lithic.sel
        }

        Repeater {
            model: root.labels.length

            Item {
                id: row
                required property int index
                readonly property string phase: root.states[row.index] || "wait"
                readonly property color tone: row.phase === "fail" ? Lithic.jasper
                    : row.phase === "run" ? Lithic.sel
                    : row.phase === "done" ? Lithic.fg2 : Lithic.fg3
                readonly property real ry: Math.round(root._rowBottom - row.index * root._rowGap)

                // the tick on the scale
                Rectangle {
                    x: root.scaleX - Math.round(4 * root.unit)
                    y: row.ry
                    width: Math.round(9 * root.unit)
                    height: 1
                    color: row.phase === "wait" ? Lithic.vein : row.tone
                }
                // the leader: straight to the label
                Rectangle {
                    x: root.scaleX + Math.round(8 * root.unit)
                    y: row.ry
                    width: Math.max(0, root.labelX - Math.round(10 * root.unit) - x)
                    height: 1
                    color: row.phase === "run" || row.phase === "fail" ? Lithic.alpha(row.tone, 0.8) : Lithic.alpha(Lithic.fg2, 0.35)
                }
                // the running step's beacon
                Rectangle {
                    visible: row.phase === "run"
                    x: root.scaleX - Math.round(3 * root.unit)
                    y: row.ry - Math.round(3 * root.unit)
                    width: Math.round(7 * root.unit)
                    height: width
                    color: Lithic.sel
                    opacity: root.rich && root.ambient ? 0.55 + 0.45 * Math.sin(root.t * 3.2) : 1
                }

                Row {
                    x: root.labelX
                    y: Math.round(row.ry - height / 2)
                    spacing: Math.round(10 * root.unit)

                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: (row.index < 9 ? "0" : "") + (row.index + 1) + "  " + (root.labels[row.index] || "")
                        typeRole: "mono"
                        ink: row.phase === "wait" ? Lithic.fg2 : Lithic.fg
                        font.pixelSize: Math.max(8, Math.round(10 * root.unit))
                    }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.phase === "run" ? T.tr("running") : row.phase === "done" ? T.tr("done")
                            : row.phase === "fail" ? T.tr("failed") : T.tr("waiting")
                        typeRole: "mono"
                        ink: row.tone
                        font.pixelSize: Math.max(7, Math.round(9 * root.unit))
                    }
                }
            }
        }
    }

    // a radial pool of light, drawn as a gradient-filled square that fades to clear at its edge
    component Glow: Shape {
        id: glow

        property real cx: 0
        property real cy: 0
        property real radius: 10
        property color tone: Lithic.gold
        property real strength: 0

        visible: glow.strength > 0.004 && glow.radius > 0
        x: Math.round(glow.cx - glow.radius)
        y: Math.round(glow.cy - glow.radius)
        width: glow.radius * 2
        height: glow.radius * 2
        opacity: Math.min(1, glow.strength)
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            strokeColor: "transparent"
            fillGradient: RadialGradient {
                centerX: glow.radius
                centerY: glow.radius
                centerRadius: glow.radius
                focalX: glow.radius
                focalY: glow.radius
                GradientStop { position: 0.0; color: Lithic.alpha(glow.tone, 0.95) }
                GradientStop { position: 0.22; color: Lithic.alpha(glow.tone, 0.55) }
                GradientStop { position: 0.55; color: Lithic.alpha(glow.tone, 0.16) }
                GradientStop { position: 1.0; color: Lithic.alpha(glow.tone, 0) }
            }
            PathRectangle {
                x: 0
                y: 0
                width: glow.radius * 2
                height: glow.radius * 2
            }
        }
    }
}
