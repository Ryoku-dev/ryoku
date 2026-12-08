pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// a horizontal tape of names: one row that slides under a fixed centre bracket, a hairline
// under it ticked at every name, the names fading toward the tape's ends. The wheel moves it
// a name a notch, a drag slides it and snaps to the nearest name, a click on a name centres
// it; the page forwards keys through moveBy() and moveTo(). `index` is the name under the
// bracket as the tape slides; settled() fires once it comes to rest. Names: [{label}]
Item {
    id: root

    property var model: []
    property real unit: 1
    property real gap: Math.round(36 * root.unit)
    // where the tape stands, in names (fractional while it slides)
    property real pos: 0
    property int target: 0

    readonly property int count: root.model ? root.model.length : 0
    readonly property int index: root.count > 0 ? Math.max(0, Math.min(root.count - 1, Math.round(root.pos))) : -1
    readonly property bool moving: glide.running || drag.active
    // the bracketed name's width, for the bracket
    readonly property real chosenWidth: {
        void names.width;
        const item = repeater.count > root.index && root.index >= 0 ? repeater.itemAt(root.index) : null;
        return item ? item.width : Math.round(80 * root.unit);
    }

    signal settled(int index)

    implicitHeight: Math.round(34 * root.unit)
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
        glide.duration = Math.round(Math.min(720, 320 + 40 * Math.abs(to - root.pos)));
        glide.start();
    }

    function moveBy(n) {
        root.moveTo(root.target + n, true);
    }

    // the centre of name i on the row
    function _centre(i) {
        const item = repeater.itemAt(i);
        return item ? item.x + item.width / 2 : 0;
    }

    // the row x that puts fractional position p under the bracket
    function _rowX(p) {
        if (root.count === 0)
            return root.width / 2;
        const c = Math.max(0, Math.min(root.count - 1, p));
        const a = Math.floor(c);
        const b = Math.min(root.count - 1, a + 1);
        const t = c - a;
        return root.width / 2 - (root._centre(a) * (1 - t) + root._centre(b) * t);
    }

    // the fractional position whose centre sits at row coordinate x
    function _posAt(x) {
        const n = root.count;
        if (n === 0)
            return 0;
        if (x <= root._centre(0))
            return 0;
        if (x >= root._centre(n - 1))
            return n - 1;
        let lo = 0;
        let hi = n - 1;
        while (hi - lo > 1) {
            const mid = (lo + hi) >> 1;
            if (root._centre(mid) <= x)
                lo = mid;
            else
                hi = mid;
        }
        const a = root._centre(lo);
        const b = root._centre(hi);
        return lo + (b > a ? (x - a) / (b - a) : 0);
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

    // the hairline the names ride on
    Rectangle {
        y: root.height - 1
        width: root.width
        height: 1
        color: Lithic.vein
    }

    Row {
        id: names
        x: {
            void names.width;
            return Math.round(root._rowX(root.pos));
        }
        height: root.height
        spacing: root.gap

        Repeater {
            id: repeater
            model: root.model

            Item {
                id: name
                required property int index
                required property var modelData

                readonly property real centre: names.x + name.x + name.width / 2
                // 0 under the bracket, 1 at the tape's ends
                readonly property real reach: Math.min(1, Math.abs(name.centre - root.width / 2) / Math.max(1, root.width / 2))
                readonly property bool chosen: name.index === root.index

                // the slot always stays in the Row: only its body hides and fades, so the
                // Row's layout never depends on where the tape stands (that loops polish)
                width: Math.ceil(text.implicitWidth)
                height: root.height

                Item {
                    anchors.fill: parent
                    opacity: name.reach < 0.25 ? 1 : Math.max(0, 1 - (name.reach - 0.25) / 0.72)
                    visible: name.centre > -name.width && name.centre < root.width + name.width

                    // beside a name the label would print over its neighbour: above, where the
                    // tape has room
                    Magnet {
                        label: String(name.modelData.label || "")
                        labelSide: "above"
                    }
                    Label {
                        id: text
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.verticalCenterOffset: -Math.round(1 * root.unit)
                        text: String(name.modelData.label || "")
                        typeRole: "body"
                        elide: Text.ElideNone
                        ink: name.chosen ? Lithic.fg : Lithic.fg2
                        font.pixelSize: Math.round(13 * root.unit)
                        font.weight: name.chosen ? Font.Medium : Font.Normal
                    }

                    // its tick on the hairline
                    Rectangle {
                        x: Math.round(name.width / 2)
                        y: root.height - height
                        width: 1
                        height: Math.round((name.chosen ? 7 : 4) * root.unit)
                        color: name.chosen ? Lithic.sel : Lithic.fg3
                    }
                }
            }
        }
    }

    // the fixed centre bracket: it takes the width of the name under it, and opens a
    // little while the tape slides
    Brackets {
        readonly property real w: Math.round(root.chosenWidth + 24 * root.unit)
        x: Math.round(root.width / 2 - w / 2)
        y: 0
        width: w
        height: root.height
        arm: Math.round(8 * root.unit)
        line: Math.max(1, 1.25 * root.unit)
        color: Lithic.sel
        outset: root.moving ? Math.round(3 * root.unit) : 0
        Behavior on width {
            NumberAnimation {
                duration: Lithic.duration(240)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
        Behavior on outset {
            NumberAnimation {
                duration: Lithic.duration(240)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // a click centres the name under it, or the nearest one from a gap. One handler on the
    // tape itself, so a press in a gap is grabbed as well as one on a name (a drag that
    // starts where nothing holds the press never sees its release)
    TapHandler {
        onTapped: point => {
            const x = point.position.x - names.x;
            for (let i = 0; i < repeater.count; i++) {
                const item = repeater.itemAt(i);
                if (item && x >= item.x - root.gap / 2 && x < item.x + item.width + root.gap / 2) {
                    root.moveTo(i, true);
                    return;
                }
            }
            root.moveTo(Math.round(root._posAt(x)), true);
        }
    }

    WheelHandler {
        id: wheel
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        property real acc: 0
        onWheel: event => {
            const raw = Math.abs(event.angleDelta.x) > Math.abs(event.angleDelta.y) ? event.angleDelta.x : event.angleDelta.y;
            const d = raw !== 0 ? raw : (event.pixelDelta.x || event.pixelDelta.y) * 4;
            wheel.acc += d;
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
        yAxis.enabled: false
        property real _from: 0
        onActiveChanged: {
            if (drag.active) {
                glide.stop();
                drag._from = root.width / 2 - names.x;
            } else {
                const slide = -drag.centroid.velocity.x * 0.12;
                root.moveTo(root._posAt(root.width / 2 - names.x + slide), true);
            }
        }
        onTranslationChanged: {
            if (!drag.active || root.count === 0)
                return;
            root.pos = root._posAt(drag._from - drag.translation.x);
            root.target = root.index;
        }
    }
}
