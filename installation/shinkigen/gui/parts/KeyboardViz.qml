pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Lithic

// a survey drawing of a keyboard: the function row, the main block and the navigation
// cluster as hairline cut caps (ANSI, or ISO with the extra key beside the left Shift and the
// tall Enter). Character keys start blank, tagged only with their evdev scan code; press()
// lights a cap in the accent for 400 ms and keeps the character it produced as its legend,
// so the drawing learns the layout as you type. Modifier and editing keys carry a fixed mono
// tag. Codes are evdev (a Qt key event's nativeScanCode - 8 on Linux)
Item {
    id: root

    property bool iso: false
    property real unit: 1
    // one key unit: a 58u cap and its gap
    property real pitch: Math.round(66 * root.unit)
    property real gap: Math.round(8 * root.unit)
    // evdev code -> the character it produced
    property var legends: ({})

    readonly property int keyCount: root._keys.length
    readonly property real _cut: Math.max(2, Math.round(4 * root.unit))

    implicitWidth: Math.round(18.25 * root.pitch - root.gap)
    implicitHeight: Math.round(6.5 * root.pitch - root.gap)

    // light a key; a printable character it produced becomes its legend
    function press(code, text) {
        const cap = root._caps[code];
        if (!cap)
            return false;
        cap.flash();
        // a letter stands as a keycap shows it, upper case, whichever case it came in
        const raw = String(text || "");
        const ch = raw.toUpperCase() !== raw.toLowerCase() && raw.length === 1 ? raw.toUpperCase() : raw;
        if (cap.tag.length === 0 && ch.length > 0 && ch.length <= 2 && ch.charCodeAt(0) > 32 && ch.charCodeAt(0) !== 127
                && root.legends[code] !== ch) {
            const next = Object.assign({}, root.legends);
            next[code] = ch;
            root.legends = next;
        }
        return true;
    }

    function reset() {
        root.legends = {};
    }

    property var _caps: ({})

    // [{c: code, x, y, w, h, t: fixed tag, iso: tall Enter}] in key units
    readonly property var _keys: {
        const k = [];
        const add = (c, x, y, w, t) => k.push({ c: c, x: x, y: y, w: w || 1, h: 1, t: t || "" });
        // the function row
        add(1, 0, 0, 1, "ESC");
        for (let i = 0; i < 12; i++) {
            const code = i < 10 ? 59 + i : 87 + (i - 10);
            add(code, 2 + i + Math.floor(i / 4) * 0.5, 0, 1, "F" + (i + 1));
        }
        const r1 = 1.5, r2 = 2.5, r3 = 3.5, r4 = 4.5, r5 = 5.5;
        // numbers
        add(41, 0, r1);
        for (let i = 0; i < 10; i++)
            add(2 + i, 1 + i, r1);
        add(12, 11, r1);
        add(13, 12, r1);
        add(14, 13, r1, 2, "BKSP");
        // top letters
        add(15, 0, r2, 1.5, "TAB");
        for (let i = 0; i < 12; i++)
            add(16 + i, 1.5 + i, r2);
        // home row
        add(58, 0, r3, 1.75, "CAPS");
        for (let i = 0; i < 11; i++)
            add(30 + i, 1.75 + i, r3);
        if (root.iso) {
            add(43, 12.75, r3);
            k.push({ c: 28, x: 13.5, y: r2, w: 1.5, h: 2, t: "ENTER", iso: true });
        } else {
            add(43, 13.5, r2, 1.5);
            add(28, 12.75, r3, 2.25, "ENTER");
        }
        // bottom letters
        if (root.iso) {
            add(42, 0, r4, 1.25, "SHIFT");
            add(86, 1.25, r4);
        } else {
            add(42, 0, r4, 2.25, "SHIFT");
        }
        for (let i = 0; i < 10; i++)
            add(44 + i, 2.25 + i, r4);
        add(54, 12.25, r4, 2.75, "SHIFT");
        // modifiers and space
        add(29, 0, r5, 1.25, "CTRL");
        add(125, 1.25, r5, 1.25, "SUPER");
        add(56, 2.5, r5, 1.25, "ALT");
        add(57, 3.75, r5, 6.25);
        add(100, 10, r5, 1.25, "ALTGR");
        add(126, 11.25, r5, 1.25, "SUPER");
        add(127, 12.5, r5, 1.25, "MENU");
        add(97, 13.75, r5, 1.25, "CTRL");
        // navigation
        add(110, 15.25, r1, 1, "INS");
        add(102, 16.25, r1, 1, "HOME");
        add(104, 17.25, r1, 1, "PGUP");
        add(111, 15.25, r2, 1, "DEL");
        add(107, 16.25, r2, 1, "END");
        add(109, 17.25, r2, 1, "PGDN");
        add(103, 16.25, r4, 1, "\u2191");
        add(105, 15.25, r5, 1, "\u2190");
        add(108, 16.25, r5, 1, "\u2193");
        add(106, 17.25, r5, 1, "\u2192");
        return k;
    }

    Repeater {
        model: root._keys

        Item {
            id: cap
            required property var modelData

            readonly property int code: cap.modelData.c
            readonly property string tag: cap.modelData.t
            readonly property bool tall: cap.modelData.iso === true
            readonly property string legend: root.legends[cap.code] || ""
            property bool lit: false
            readonly property color stroke: cap.lit ? Lithic.sel : Lithic.alpha(Lithic.fg3, 0.7)
            readonly property color wash: cap.lit ? Lithic.alpha(Lithic.sel, 0.16) : "transparent"

            x: Math.round(cap.modelData.x * root.pitch)
            y: Math.round(cap.modelData.y * root.pitch)
            width: Math.round(cap.modelData.w * root.pitch - root.gap)
            height: Math.round(cap.modelData.h * root.pitch - root.gap)

            function flash() {
                cap.lit = true;
                dim.restart();
                if (!Lithic.reduceMotion)
                    pop.restart();
            }

            Component.onCompleted: {
                const next = root._caps;
                next[cap.code] = cap;
                root._caps = next;
            }
            Component.onDestruction: {
                if (root._caps[cap.code] === cap)
                    delete root._caps[cap.code];
            }

            Timer {
                id: dim
                interval: 400
                onTriggered: cap.lit = false
            }

            CutRect {
                visible: !cap.tall
                anchors.fill: parent
                cut: root._cut
                strokeWidth: 1
                strokeColor: cap.stroke
                fill: cap.wash
                Behavior on strokeColor { ColorAnimation { duration: cap.lit ? 0 : Lithic.duration(230) } }
                Behavior on fill { ColorAnimation { duration: cap.lit ? 0 : Lithic.duration(230) } }
            }

            // the ISO Enter: an L over two rows, its foot a quarter key in
            Shape {
                visible: cap.tall
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    id: enterPath
                    readonly property real c: root._cut
                    readonly property real h1: Math.round(root.pitch - root.gap)
                    readonly property real xb: Math.round(0.25 * root.pitch)
                    readonly property real w: cap.width - 0.5
                    readonly property real h: cap.height - 0.5
                    strokeWidth: 1
                    strokeColor: cap.stroke
                    fillColor: cap.wash
                    joinStyle: ShapePath.MiterJoin
                    startX: 0.5 + c
                    startY: 0.5
                    PathPolyline {
                        path: {
                            const c = enterPath.c, w = enterPath.w, h = enterPath.h;
                            const xb = enterPath.xb + 0.5, h1 = enterPath.h1 - 0.5;
                            return [Qt.point(0.5 + c, 0.5), Qt.point(w - c, 0.5), Qt.point(w, 0.5 + c),
                                Qt.point(w, h - c), Qt.point(w - c, h), Qt.point(xb + c, h), Qt.point(xb, h - c),
                                Qt.point(xb, h1), Qt.point(0.5 + c, h1), Qt.point(0.5, h1 - c), Qt.point(0.5, 0.5 + c),
                                Qt.point(0.5 + c, 0.5)];
                        }
                    }
                }
            }

            // a fixed tag for keys whose meaning is not a character
            Label {
                visible: cap.tag.length > 0
                x: Math.round(7 * root.unit)
                y: Math.round(6 * root.unit)
                text: cap.tag
                typeRole: "mono"
                ink: cap.lit ? Lithic.sel : Lithic.fg2
                font.pixelSize: Math.max(7, Math.round((cap.tag.length === 1 ? 13 : 9) * root.unit))
                font.letterSpacing: Math.round(6 * root.unit) / 10
                elide: Text.ElideNone
            }

            // the learnt legend
            Label {
                id: legendText
                visible: cap.legend.length > 0
                anchors.centerIn: parent
                anchors.verticalCenterOffset: -Math.round(3 * root.unit)
                text: cap.legend
                typeRole: "mono"
                ink: cap.lit ? Lithic.sel : Lithic.fg
                font.pixelSize: Math.round(17 * root.unit)
                font.weight: Font.Medium
                elide: Text.ElideNone
                transformOrigin: Item.Center
            }

            // its evdev scan code, the survey tag of a blank key
            Label {
                visible: cap.tag.length === 0
                anchors.right: parent.right
                anchors.rightMargin: Math.round(6 * root.unit)
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(4 * root.unit)
                text: String(cap.code)
                typeRole: "mono"
                numeric: true
                ink: cap.lit ? Lithic.sel : Lithic.fg3
                opacity: cap.legend.length > 0 ? 0.5 : 0.8
                font.pixelSize: Math.max(7, Math.round(9 * root.unit))
                elide: Text.ElideNone
            }

            NumberAnimation {
                id: pop
                target: legendText
                property: "scale"
                from: 1.35
                to: 1
                duration: 260
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }
}
