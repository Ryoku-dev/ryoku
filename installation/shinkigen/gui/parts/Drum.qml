pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// a vertical drum of names: nine rows in view, the centre one fixed under tracking brackets
// between two hairlines, the others shrinking and fading with their distance from it as if
// set on a turning cylinder. The wheel turns it a row a notch, a drag spins it and snaps,
// a click on a row brings that row to the centre; the page forwards keys through moveBy()
// and moveTo(). `index` is the row under the brackets as the drum turns; settled() fires
// once it comes to rest. Rows: [{label, tag}] (tag: a short mono readout on the right)
Item {
    id: root

    property var model: []
    property real unit: 1
    property real rowHeight: Math.round(34 * root.unit)
    property int rows: 9
    // where the drum stands, in rows (fractional while it turns)
    property real pos: 0
    // the row it is turning to
    property int target: 0

    readonly property int count: root.model ? root.model.length : 0
    readonly property int index: root.count > 0 ? Math.max(0, Math.min(root.count - 1, Math.round(root.pos))) : -1
    readonly property bool moving: glide.running || drag.active

    signal settled(int index)

    implicitHeight: root.rowHeight * root.rows
    clip: true

    function moveTo(i, animate) {
        if (root.count === 0)
            return;
        const to = Math.max(0, Math.min(root.count - 1, Math.round(i)));
        root.target = to;
        glide.stop();
        if (animate === false || Lithic.reduceMotion || Math.abs(to - root.pos) < 0.001) {
            root.pos = to;
            root.settled(to);
            return;
        }
        glide.from = root.pos;
        glide.to = to;
        glide.duration = Math.round(Math.min(640, 300 + 60 * Math.abs(to - root.pos)));
        glide.start();
    }

    function moveBy(n) {
        root.moveTo(root.target + n, true);
    }

    // the y of a row's centre at distance d (in rows) from the centre row: rows draw closer
    // toward the edges, as on a cylinder
    function _offset(d) {
        return root.rowHeight * (d - 0.035 * d * Math.abs(d));
    }

    NumberAnimation {
        id: glide
        target: root
        property: "pos"
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
        onFinished: {
            if (!drag.active)
                root.settled(root.target);
        }
    }

    // the reading window: hairlines over and under the centre row
    readonly property real _windowY: Math.round(root.height / 2 - root.rowHeight / 2)

    Rectangle {
        y: root._windowY
        width: root.width
        height: 1
        color: Lithic.vein
    }
    Rectangle {
        y: root._windowY + root.rowHeight - 1
        width: root.width
        height: 1
        color: Lithic.vein
    }

    Repeater {
        model: root.model

        Item {
            id: row
            required property int index
            required property var modelData

            readonly property real d: row.index - root.pos
            readonly property real ad: Math.abs(row.d)
            readonly property real squeeze: Math.max(0.2, 1 - 0.07 * row.ad)
            readonly property bool chosen: row.index === root.index

            visible: row.ad < root.rows / 2 + 0.3
            x: 0
            // each row is as tall as its share of the drum, so neighbours never overlap and
            // the hover always lands on the row under the pointer
            height: Math.max(1, root.rowHeight * row.squeeze)
            y: Math.round(root.height / 2 + root._offset(row.d) - row.height / 2)
            width: root.width
            opacity: Math.max(0, 1 - 0.17 * row.ad)

            Magnet {
                label: String(row.modelData.label || "")
            }
            // the index and the tag stay on their columns; the name shrinks toward its own
            // left edge, so every row starts on one line
            Label {
                x: Math.round(12 * root.unit)
                anchors.verticalCenter: parent.verticalCenter
                text: (row.index < 9 ? "0" : "") + (row.index + 1)
                typeRole: "mono"
                numeric: true
                inkRole: row.chosen ? "fg2" : "fg3"
                font.pixelSize: Math.max(7, Math.round(10 * root.unit))
            }

            // every name sits on one baseline a little under the row's centre, whatever the
            // script: a fallback font with tall metrics (Arabic, Devanagari) would sink if it
            // were centred by its line box
            Text {
                id: nameText
                x: Math.round(48 * root.unit)
                y: Math.round(row.height / 2 + 0.36 * nameText.font.pixelSize - nameText.baselineOffset)
                width: Math.max(0, row.width - x - tagText.implicitWidth - Math.round(28 * root.unit))
                // set explicitly, so a right-to-left name still starts on the column
                horizontalAlignment: Text.AlignLeft
                text: String(row.modelData.label || "")
                textFormat: Text.PlainText
                elide: Text.ElideRight
                color: row.chosen ? Lithic.fg : Lithic.fg2
                font.family: Lithic.font.sans
                font.pixelSize: Math.round((row.chosen ? 15 : 14) * root.unit)
                font.weight: row.chosen ? Font.Medium : Font.Normal
                renderType: Text.QtRendering
                scale: Math.max(0.6, 1 - 0.05 * row.ad)
                transformOrigin: Item.Left
            }

            Label {
                id: tagText
                anchors.right: parent.right
                anchors.rightMargin: Math.round(12 * root.unit)
                anchors.verticalCenter: parent.verticalCenter
                text: String(row.modelData.tag || "")
                typeRole: "mono"
                inkRole: row.chosen ? "fg2" : "fg3"
                font.pixelSize: Math.max(7, Math.round(9 * root.unit))
                font.letterSpacing: Math.round(10 * root.unit) / 10
            }
        }
    }

    // the tracking brackets on the centre row: they open a little while the drum turns
    // and close on the row it comes to rest on
    Brackets {
        x: 0
        y: root._windowY
        width: root.width
        height: root.rowHeight
        arm: Math.round(8 * root.unit)
        line: Math.max(1, 1.25 * root.unit)
        color: Lithic.sel
        outset: root.moving ? Math.round(4 * root.unit) : 0
        Behavior on outset {
            NumberAnimation {
                duration: Lithic.duration(240)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // a click brings the row under it to the centre. One handler on the drum itself, so a
    // press on an empty end is grabbed as well (a drag that starts where nothing holds the
    // press never sees its release)
    TapHandler {
        onTapped: point => {
            const d = Math.round(root._rowAt(point.position.y));
            root.moveTo(root.target + d, true);
        }
    }

    // the distance in rows from the centre row of a y in the drum: _offset inverted
    function _rowAt(y) {
        const v = (y - root.height / 2) / root.rowHeight;
        // v = d - 0.035 d|d|, solved for d
        const a = 0.035;
        const s = v < 0 ? -1 : 1;
        const disc = 1 - 4 * a * Math.abs(v);
        return disc <= 0 ? s * root.rows / 2 : s * (1 - Math.sqrt(disc)) / (2 * a);
    }

    WheelHandler {
        id: wheel
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        property real acc: 0
        onWheel: event => {
            const dy = event.angleDelta.y !== 0 ? event.angleDelta.y : event.pixelDelta.y * 4;
            wheel.acc += dy;
            const steps = Math.trunc(wheel.acc / 120);
            if (steps !== 0) {
                wheel.acc -= steps * 120;
                root.moveBy(-steps);
            }
        }
    }

    DragHandler {
        id: drag
        target: null
        xAxis.enabled: false
        property real _from: 0
        onActiveChanged: {
            if (drag.active) {
                glide.stop();
                drag._from = root.pos;
            } else {
                // a flick carries on a little before it snaps
                const fling = -drag.centroid.velocity.y / root.rowHeight * 0.12;
                root.moveTo(root.pos + fling, true);
            }
        }
        onTranslationChanged: {
            if (!drag.active || root.count === 0)
                return;
            root.pos = Math.max(-0.4, Math.min(root.count - 0.6, drag._from - drag.translation.y / root.rowHeight));
            root.target = root.index;
        }
    }
}
