pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the world as time zones: one dot per zone at its latitude and longitude (equirectangular,
// 80N to 60S, the stations further south held on the bottom edge), framed by survey
// brackets with a graticule of ticks. The chosen zone stands in sel under four brackets
// with a crosshair through it and its name and offset on an orthogonal leader; `marked`
// zones (search hits) glow, `peek` (a row under the pointer) wears a ring. The pointer is
// read from Pointer: dots swell near it and the nearest one within reach becomes a small
// control (bracketed by the reticle, a click picks it). play() sweeps the dots in west to east
Item {
    id: root

    // [{id, lat, lon, offset}]
    property var zones: []
    property string chosen: ""
    // shown beside the chosen zone's name, e.g. "UTC-5"
    property string chosenOffset: ""
    // a quieter look for a chosen place that is only a guess (detect automatically)
    property bool guessed: false
    property string chosenLabel: ""
    property var marked: []
    property string peek: ""
    property real unit: 1
    property bool ambient: false
    property real sweep: 1

    signal picked(string id)

    readonly property real latTop: 80
    readonly property real latBottom: -60
    readonly property real inset: Math.round(28 * root.unit)
    // the projection: degrees to px, the map's box centred in the frame
    readonly property real scale: Math.max(0.01, Math.min((root.width - root.inset * 2) / 360,
        (root.height - root.inset * 2) / (root.latTop - root.latBottom)))
    readonly property real mapW: 360 * root.scale
    readonly property real mapH: (root.latTop - root.latBottom) * root.scale
    readonly property real mapX: Math.round((root.width - root.mapW) / 2)
    readonly property real mapY: Math.round((root.height - root.mapH) / 2)

    readonly property var _index: {
        const out = {};
        const list = root.zones || [];
        for (let i = 0; i < list.length; i++)
            out[list[i].id] = i;
        return out;
    }
    readonly property var _marks: {
        const out = {};
        for (const id of (root.marked || []))
            out[id] = true;
        return out;
    }
    readonly property int chosenIndex: root._index[root.chosen] !== undefined ? root._index[root.chosen] : -1
    readonly property int peekIndex: root._index[root.peek] !== undefined ? root._index[root.peek] : -1
    readonly property point chosenAt: root.chosenIndex >= 0 ? root.at(root.zones[root.chosenIndex]) : Qt.point(-1, -1)

    readonly property point _pointer: {
        void Pointer.x;
        void Pointer.y;
        return Pointer.inside && root.visible ? root.mapFromItem(null, Pointer.x, Pointer.y) : Qt.point(-1e4, -1e4);
    }
    // the dot within reach of the pointer
    readonly property int nearest: {
        const p = root._pointer;
        if (p.x < 0 || p.y < 0 || p.x > root.width || p.y > root.height)
            return -1;
        const reach = 12 * root.unit;
        let best = -1;
        let bestD = reach * reach;
        const list = root.zones || [];
        for (let i = 0; i < list.length; i++) {
            const q = root.at(list[i]);
            const d = (q.x - p.x) * (q.x - p.x) + (q.y - p.y) * (q.y - p.y);
            if (d < bestD) {
                bestD = d;
                best = i;
            }
        }
        return best;
    }

    function at(z) {
        if (!z)
            return Qt.point(-1, -1);
        const lat = Math.max(root.latBottom, Math.min(root.latTop, Number(z.lat) || 0));
        const lon = Math.max(-180, Math.min(180, Number(z.lon) || 0));
        return Qt.point(root.mapX + Math.round((lon + 180) * root.scale),
            root.mapY + Math.round((root.latTop - lat) * root.scale));
    }

    function play() {
        sweeping.stop();
        // reduced motion, or the lite film on slow graphics: every dot at once
        if (Lithic.reduceMotion || Look.lite) {
            root.sweep = 1;
            return;
        }
        root.sweep = 0;
        sweeping.start();
    }

    NumberAnimation {
        id: sweeping
        target: root
        property: "sweep"
        from: 0
        to: 1
        duration: 1100
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
    }

    // ───────────── frame and graticule ─────────────

    Brackets {
        anchors.fill: parent
        arm: Math.round(16 * root.unit)
        line: Math.max(1, Math.round(1.25 * root.unit))
        color: Lithic.fg2
    }

    // the equator and the prime meridian, faint
    Rectangle {
        x: root.mapX
        y: root.mapY + Math.round(root.latTop * root.scale)
        width: root.mapW
        height: 1
        color: Lithic.alpha(Lithic.vein, 0.7)
    }
    Rectangle {
        x: root.mapX + Math.round(180 * root.scale)
        y: root.mapY
        width: 1
        height: root.mapH
        color: Lithic.alpha(Lithic.vein, 0.7)
    }

    // longitude ticks along the top and bottom edges, every 30 degrees
    Repeater {
        model: 13

        Item {
            id: lonTick
            required property int index
            readonly property int deg: -180 + lonTick.index * 30
            x: root.mapX + Math.round(lonTick.index * 30 * root.scale)
            width: 1
            height: root.height

            Rectangle {
                y: 0
                width: 1
                height: Math.round((lonTick.deg % 90 === 0 ? 8 : 5) * root.unit)
                color: Lithic.fg3
            }
            Rectangle {
                y: root.height - height
                width: 1
                height: Math.round((lonTick.deg % 90 === 0 ? 8 : 5) * root.unit)
                color: Lithic.fg3
            }
            Text {
                visible: lonTick.deg % 90 === 0
                x: lonTick.index === 0 ? Math.round(4 * root.unit)
                    : lonTick.index === 12 ? -width - Math.round(4 * root.unit) : -Math.round(width / 2)
                y: root.height - height - Math.round(10 * root.unit)
                text: lonTick.deg === 0 ? "0" : Math.abs(lonTick.deg) + (lonTick.deg < 0 ? "W" : "E")
                color: Lithic.fg3
                font.family: Lithic.font.mono
                font.pixelSize: Math.round(9 * root.unit)
                renderType: Text.NativeRendering
            }
        }
    }

    // latitude ticks along the left and right edges, every 20 degrees
    Repeater {
        model: 8

        Item {
            id: latTick
            required property int index
            readonly property int deg: 80 - latTick.index * 20
            y: root.mapY + Math.round(latTick.index * 20 * root.scale)
            width: root.width
            height: 1

            Rectangle {
                x: 0
                width: Math.round((latTick.deg === 0 ? 8 : 5) * root.unit)
                height: 1
                color: Lithic.fg3
            }
            Rectangle {
                x: root.width - width
                width: Math.round((latTick.deg === 0 ? 8 : 5) * root.unit)
                height: 1
                color: Lithic.fg3
            }
            Text {
                visible: latTick.deg % 40 === 0 || latTick.deg === -60
                x: Math.round(10 * root.unit)
                y: -Math.round(height / 2)
                text: latTick.deg === 0 ? "0" : Math.abs(latTick.deg) + (latTick.deg < 0 ? "S" : "N")
                color: Lithic.fg3
                font.family: Lithic.font.mono
                font.pixelSize: Math.round(9 * root.unit)
                renderType: Text.NativeRendering
            }
        }
    }

    // ───────────── the chosen zone's crosshair (under the dots) ─────────────

    Rectangle {
        id: crossH
        visible: root.chosenIndex >= 0
        x: 0
        y: root.chosenAt.y
        width: root.width
        height: 1
        color: Lithic.alpha(root.guessed ? Lithic.fg3 : Lithic.sel, 0.28)
        Behavior on y {
            enabled: !Lithic.reduceMotion
            NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1] }
        }
    }
    Rectangle {
        id: crossV
        visible: root.chosenIndex >= 0
        x: root.chosenAt.x
        y: 0
        width: 1
        height: root.height
        color: Lithic.alpha(root.guessed ? Lithic.fg3 : Lithic.sel, 0.28)
        Behavior on x {
            enabled: !Lithic.reduceMotion
            NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1] }
        }
    }

    // ───────────── the dots ─────────────

    Repeater {
        id: dots
        model: root.zones

        Rectangle {
            id: dot
            required property int index
            required property var modelData
            readonly property point p: root.at(dot.modelData)
            readonly property bool isChosen: dot.index === root.chosenIndex
            readonly property bool isMarked: root._marks[dot.modelData.id] === true
            // west to east, with a little scatter
            readonly property real lonN: (Number(dot.modelData.lon) + 180) / 360
            readonly property real grow: Math.max(0, Math.min(1,
                (root.sweep * 1.35 - dot.lonN - ((dot.index * 37) % 17) / 17 * 0.25) / 0.2))
            readonly property real near: {
                const q = root._pointer;
                const d = Math.sqrt((q.x - dot.p.x) * (q.x - dot.p.x) + (q.y - dot.p.y) * (q.y - dot.p.y));
                return Math.max(0, 1 - d / (56 * root.unit));
            }
            readonly property real size: (dot.isChosen ? 6 : dot.isMarked ? 5 : 3.5 + 2.5 * dot.near) * root.unit

            x: Math.round(dot.p.x - dot.size / 2)
            y: Math.round(dot.p.y - dot.size / 2)
            width: Math.max(2, Math.round(dot.size))
            height: width
            radius: width / 2
            scale: dot.grow
            color: dot.isChosen ? (root.guessed ? Lithic.fg : Lithic.sel)
                : dot.isMarked ? Lithic.sel
                : dot.index === root.nearest ? Lithic.fg
                : Lithic.alpha(Lithic.fg2, 0.8 + 0.2 * dot.near)
        }
    }

    // ───────────── the peeked zone (a row under the pointer) ─────────────

    Rectangle {
        visible: root.peekIndex >= 0 && root.peekIndex !== root.chosenIndex
        readonly property point p: root.peekIndex >= 0 ? root.at(root.zones[root.peekIndex]) : Qt.point(0, 0)
        readonly property real d: Math.round(16 * root.unit)
        x: Math.round(p.x - d / 2)
        y: Math.round(p.y - d / 2)
        width: d
        height: d
        radius: d / 2
        color: "transparent"
        border.width: 1
        border.color: Lithic.sel
    }

    // ───────────── the chosen zone: brackets, leader, name ─────────────

    Item {
        id: lock
        visible: root.chosenIndex >= 0
        readonly property real box: Math.round(18 * root.unit)
        readonly property real len: Math.round(5 * root.unit)
        readonly property real stroke: Math.max(1, Math.round(1.25 * root.unit))
        readonly property color tone: root.guessed ? Lithic.fg2 : Lithic.sel
        // the name on the right of the dot, unless that would leave the frame
        readonly property bool flip: root.chosenAt.x + lock.box / 2 + tag.width + Math.round(20 * root.unit) > root.width - root.inset / 2
        x: root.chosenAt.x - Math.round(lock.box / 2)
        y: root.chosenAt.y - Math.round(lock.box / 2)
        width: lock.box
        height: lock.box
        Behavior on x {
            enabled: !Lithic.reduceMotion
            NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1] }
        }
        Behavior on y {
            enabled: !Lithic.reduceMotion
            NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1] }
        }

        Brackets {
            anchors.fill: parent
            arm: lock.len
            line: lock.stroke
            color: lock.tone
        }

        // the leader: straight out of the bracket to the name
        Rectangle {
            x: lock.flip ? -leaderLen : lock.box
            y: Math.round(lock.box / 2)
            readonly property real leaderLen: Math.round(14 * root.unit)
            width: leaderLen
            height: 1
            color: lock.tone
        }

        Rectangle {
            id: tag
            x: lock.flip ? -Math.round(14 * root.unit) - tag.width : lock.box + Math.round(14 * root.unit)
            y: Math.round(lock.box / 2 - Math.round(10 * root.unit))
            width: tagRow.implicitWidth + Math.round(12 * root.unit)
            height: Math.round(20 * root.unit)
            color: Lithic.alpha(Lithic.ground, 0.88)
            border.width: 1
            border.color: Lithic.alpha(lock.tone, 0.6)

            Row {
                id: tagRow
                anchors.centerIn: parent
                spacing: Math.round(10 * root.unit)

                Text {
                    text: root.chosenLabel.length > 0 ? root.chosenLabel : root.chosen
                    color: Lithic.fg
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.round(10 * root.unit)
                    renderType: Text.NativeRendering
                }
                Text {
                    visible: root.chosenOffset.length > 0
                    text: root.chosenOffset
                    color: root.guessed ? Lithic.fg2 : Lithic.sel
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.round(10 * root.unit)
                    renderType: Text.NativeRendering
                }
            }
        }
    }

    // a chosen zone with no place on the map (UTC, an offset, an old alias): its name stands
    // in the frame's top right instead
    Rectangle {
        visible: root.chosenIndex < 0 && root.chosen.length > 0
        x: root.width - root.inset - width
        y: root.mapY + Math.round(6 * root.unit)
        width: offMap.implicitWidth + Math.round(12 * root.unit)
        height: Math.round(20 * root.unit)
        color: Lithic.alpha(Lithic.ground, 0.88)
        border.width: 1
        border.color: Lithic.alpha(root.guessed ? Lithic.fg2 : Lithic.sel, 0.6)

        Row {
            id: offMap
            anchors.centerIn: parent
            spacing: Math.round(10 * root.unit)

            Text {
                text: root.chosenLabel.length > 0 ? root.chosenLabel : root.chosen
                color: Lithic.fg
                font.family: Lithic.font.mono
                font.pixelSize: Math.round(10 * root.unit)
                renderType: Text.NativeRendering
            }
            Text {
                visible: root.chosenOffset.length > 0
                text: root.chosenOffset
                color: root.guessed ? Lithic.fg2 : Lithic.sel
                font.family: Lithic.font.mono
                font.pixelSize: Math.round(10 * root.unit)
                renderType: Text.NativeRendering
            }
        }
    }

    // ───────────── the dot under the pointer, as a control ─────────────

    Item {
        id: hot
        visible: root.nearest >= 0
        readonly property var zone: root.nearest >= 0 ? root.zones[root.nearest] : null
        readonly property point p: hot.zone ? root.at(hot.zone) : Qt.point(-100, -100)
        readonly property real box: Math.round(24 * root.unit)
        x: hot.p.x - Math.round(hot.box / 2)
        y: hot.p.y - Math.round(hot.box / 2)
        width: hot.box
        height: hot.box

        Magnet {
            enabled: hot.visible
            label: hot.zone ? String(hot.zone.id).replace(/_/g, " ") + "  " + String(hot.zone.offset || "") : ""
        }
        TapHandler {
            onTapped: {
                if (hot.zone)
                    root.picked(String(hot.zone.id));
            }
        }
    }
}
