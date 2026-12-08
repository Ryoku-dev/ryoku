pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Lithic
import "../core"
import "leaders.js" as Leaders

// survey callouts on a piece of art: small corner brackets on each blob and a strictly
// orthogonal leader from each to a label column beside the art (horizontal, vertical in
// the gutter, horizontal into its label, square corners, never crossing). Labels keep
// their blobs' order top to bottom, at least `labelGap` apart: the tag in mono with its
// coordinates beside it. lock() drops the brackets 22 ms apart, draws each leader in
// 300 ms and decodes its label once. The pointer near a blob or its label lights both in
// the accent; it is read from Pointer, so this item takes no hover from the art under it
Item {
    id: root

    // [{x, y, w, h, tag}] in 0..1 of `area`
    property var blobs: []
    // where the art paints in this item
    property rect area: Qt.rect(0, 0, root.width, root.height)
    // the side the labels stand on, and the x of the label edge that faces the art
    property string side: "right"
    property real column: root.side === "left" ? 0 : root.width
    property real unit: 1
    property bool active: false
    property bool ambient: false
    property color ink: Lithic.fg2
    property color accent: Lithic.sel
    property real labelGap: 18 * root.unit

    readonly property bool locked: root._locked

    signal lockedIn()

    property bool _locked: false
    property string _lockKey: ""
    readonly property bool _right: root.side !== "left"
    readonly property int _count: root.blobs ? root.blobs.length : 0
    readonly property real _bracket: Math.round(7 * root.unit)

    // every leader's geometry, from the blobs, the art and the column
    readonly property var _geo: {
        const n = root._count;
        const a = root.area;
        const out = [];
        if (n === 0)
            return out;
        const ys = [];
        let outer = root._right ? a.x + a.width : a.x;
        for (let i = 0; i < n; i++) {
            const b = root.blobs[i];
            const r = Qt.rect(a.x + b.x * a.width, a.y + b.y * a.height, b.w * a.width, b.h * a.height);
            const ax = root._right ? r.x + r.width : r.x;
            const ay = r.y + r.height / 2;
            outer = root._right ? Math.max(outer, ax) : Math.min(outer, ax);
            ys.push(ay);
            out.push({ r: r, ax: ax, ay: ay, tag: b.tag || "", cx: b.x + b.w / 2, cy: b.y + b.h / 2 });
        }
        const rows = Leaders.spread(ys, root.labelGap, root.labelGap / 2, root.height - root.labelGap / 2);
        const ranks = Leaders.ranks(ys, rows);
        const end = root._right ? root.column - 4 * root.unit : root.column + 4 * root.unit;
        const g0 = root._right ? outer + 10 * root.unit : outer - 10 * root.unit;
        const room = Math.max(0, Math.abs(end - g0) - 4 * root.unit);
        const step = Math.min(5 * root.unit, room / Math.max(1, n));
        for (let i = 0; i < n; i++) {
            const ex = root._right ? g0 + ranks[i] * step : g0 - ranks[i] * step;
            out[i].row = rows[i];
            out[i].pts = Leaders.corners(out[i].ax, out[i].ay, ex, end, rows[i]);
        }
        return out;
    }

    readonly property point _pointer: {
        void Pointer.x;
        void Pointer.y;
        return Pointer.inside ? root.mapFromItem(null, Pointer.x, Pointer.y) : Qt.point(-1e4, -1e4);
    }

    opacity: root.active ? 1 : 0
    visible: opacity > 0
    Behavior on opacity {
        NumberAnimation {
            duration: Lithic.duration(root.active ? 420 : 230)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: root.active ? [0.16, 1, 0.3, 1, 1, 1] : [0.7, 0, 0.84, 0, 1, 1]
        }
    }

    onActiveChanged: {
        if (!root.active) {
            root._locked = false;
            root._lockKey = "";
            for (let i = 0; i < marks.count; i++) {
                const m = marks.itemAt(i);
                if (m)
                    m.reset();
            }
        }
    }
    onBlobsChanged: {
        if (root._locked)
            Qt.callLater(root.lock);
    }

    function _keyOf(list) {
        let key = "";
        const n = list ? list.length : 0;
        for (let i = 0; i < n; i++) {
            const b = list[i];
            key += b.x + "," + b.y + "," + b.w + "," + b.h + "," + b.tag + ";";
        }
        return key;
    }

    // once per set of blobs: locking the same ones again changes nothing
    function lock() {
        const key = root._keyOf(root.blobs);
        if (root._locked && key === root._lockKey)
            return;
        root._locked = true;
        root._lockKey = key;
        for (let i = 0; i < marks.count; i++) {
            const m = marks.itemAt(i);
            if (m)
                m.play(i * 22);
        }
        if (Lithic.reduceMotion || Look.lite)
            root.lockedIn();
        else
            settled.restart();
    }

    Timer {
        id: settled
        interval: Math.max(0, root._count - 1) * 22 + 300 + 300 + 100
        onTriggered: root.lockedIn()
    }

    Repeater {
        id: marks
        model: root._count

        Item {
            id: mark

            required property int index
            readonly property var g: root._geo[mark.index] || null
            // 0 out, 1 landed
            property real land: 0
            // 0..1 of the leader drawn
            property real lead: 0
            property bool labelled: false
            readonly property bool hot: {
                if (!mark.g || !root._locked)
                    return false;
                const p = root._pointer;
                const pad = 6 * root.unit;
                const r = mark.g.r;
                if (p.x >= r.x - pad && p.x <= r.x + r.width + pad && p.y >= r.y - pad && p.y <= r.y + r.height + pad)
                    return true;
                return p.x >= label.x && p.x <= label.x + label.width
                    && p.y >= label.y - 3 * root.unit && p.y <= label.y + label.height + 3 * root.unit;
            }
            readonly property color tone: mark.hot ? root.accent : root.ink

            anchors.fill: parent

            function reset() {
                drop.stop();
                mark.land = 0;
                mark.lead = 0;
                mark.labelled = false;
            }

            function play(delay) {
                drop.stop();
                if (Lithic.reduceMotion || Look.lite) {
                    mark.land = 1;
                    mark.lead = 1;
                    mark.labelled = true;
                    tagText.play();
                    return;
                }
                mark.land = 0;
                mark.lead = 0;
                mark.labelled = false;
                wait.duration = delay;
                drop.start();
            }

            SequentialAnimation {
                id: drop
                PauseAnimation {
                    id: wait
                    duration: 0
                }
                NumberAnimation {
                    target: mark
                    property: "land"
                    from: 0
                    to: 1
                    duration: 300
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
                }
                NumberAnimation {
                    target: mark
                    property: "lead"
                    from: 0
                    to: 1
                    duration: 300
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
                }
                ScriptAction {
                    script: {
                        mark.labelled = true;
                        tagText.play();
                    }
                }
            }

            // the brackets close on the blob from a little wider
            Shape {
                id: bracketShape
                readonly property real spread: (1 - mark.land) * 12 * root.unit
                visible: mark.g !== null && root._locked && mark.land > 0
                opacity: Math.min(1, mark.land * 1.4)
                x: mark.g ? Math.round(mark.g.r.x - spread) : 0
                y: mark.g ? Math.round(mark.g.r.y - spread) : 0
                width: mark.g ? Math.round(mark.g.r.width + spread * 2) : 0
                height: mark.g ? Math.round(mark.g.r.height + spread * 2) : 0
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    id: corners
                    readonly property real s: Math.min(root._bracket, bracketShape.width / 2, bracketShape.height / 2)
                    readonly property real w: bracketShape.width - 1
                    readonly property real h: bracketShape.height - 1
                    strokeColor: mark.tone
                    strokeWidth: Math.max(1, 1.25 * root.unit)
                    fillColor: "transparent"
                    capStyle: ShapePath.FlatCap
                    joinStyle: ShapePath.MiterJoin
                    PathMultiline {
                        paths: {
                            const c = corners, o = 0.5;
                            return [
                                [Qt.point(o, c.s), Qt.point(o, o), Qt.point(c.s, o)],
                                [Qt.point(c.w - c.s, o), Qt.point(c.w + o, o), Qt.point(c.w + o, c.s)],
                                [Qt.point(c.w + o, c.h - c.s), Qt.point(c.w + o, c.h + o), Qt.point(c.w - c.s, c.h + o)],
                                [Qt.point(c.s, c.h + o), Qt.point(o, c.h + o), Qt.point(o, c.h - c.s)]
                            ];
                        }
                    }
                }
            }

            // the leader
            Shape {
                anchors.fill: parent
                visible: mark.g !== null && mark.lead > 0
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    strokeColor: mark.hot ? root.accent : Lithic.alpha(root.ink, 0.7)
                    strokeWidth: 1
                    fillColor: "transparent"
                    capStyle: ShapePath.FlatCap
                    joinStyle: ShapePath.MiterJoin
                    PathPolyline {
                        path: mark.g ? Leaders.partial(mark.g.pts, mark.lead).map(p => Qt.point(p.x, p.y)) : []
                    }
                }
            }

            Row {
                id: label
                spacing: 6 * root.unit
                x: root._right ? Math.round(root.column) : Math.round(root.column - label.width)
                y: mark.g ? Math.round(mark.g.row - label.height / 2) : 0
                layoutDirection: root._right ? Qt.LeftToRight : Qt.RightToLeft
                opacity: mark.labelled ? 1 : 0
                Behavior on opacity {
                    NumberAnimation {
                        duration: Lithic.duration(200)
                    }
                }

                Scramble {
                    id: tagText
                    autoPlay: false
                    mono: true
                    typeRole: "mono"
                    color: mark.hot ? root.accent : Lithic.fg
                    accent: root.accent
                    font.pixelSize: Math.max(7, Math.round(10 * root.unit))
                    text: mark.g ? mark.g.tag : ""
                    anchors.verticalCenter: parent.verticalCenter
                }

                Label {
                    text: mark.g ? "X" + mark.g.cx.toFixed(2) + " Y" + mark.g.cy.toFixed(2) : ""
                    typeRole: "monoSm"
                    ink: mark.hot ? root.accent : Lithic.fg3
                    font.pixelSize: Math.max(7, Math.round(9 * root.unit))
                    anchors.verticalCenter: parent.verticalCenter
                }
            }
        }
    }
}
