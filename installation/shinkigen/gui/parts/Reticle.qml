import QtQuick
import Lithic
import "../core"

// the surveyor's reticle, over everything, taking no input (the system cursor stays). It
// reads Pointer only:
//   idle      an 18u ring with a 2u centre dot, following the pointer
//   a control claimed through a Magnet: the ring becomes four corner brackets around the
//             control (+4u), its label in mono 9u above the top-left bracket; the rect is
//             re-measured every frame while held, so a panning camera carries it along
//   art (a Lens under the pointer): a ring of the lens's radius with four 6u ticks and an
//             art-relative readout "x 0.482  y 0.311" beside it
// Hidden while the pointer is outside the window
Item {
    id: root

    property real unit: 1

    enabled: false
    visible: Pointer.inside

    // nothing under a panning camera is where it was: the plain ring until it settles
    readonly property Item target: Pointer.moving ? null : Pointer.target
    readonly property Item art: root.target || Pointer.moving ? null : Pointer.art
    readonly property real _outset: 4 * root.unit
    // between the brackets and their label
    readonly property real _gap: Math.round(6 * root.unit)
    readonly property real _ringIdle: Math.round(18 * root.unit)
    readonly property real _lensR: root.art && typeof root.art.lensRadius === "number" && root.art.lensRadius > 0
        ? root.art.lensRadius : 110 * root.unit
    readonly property real _line: Math.max(1, Math.round(1.25 * root.unit))

    // the goal: the target's rect plus the outset, or a ring around the pointer
    property real _gx: 0
    property real _gy: 0
    property real _gw: 0
    property real _gh: 0
    property string _readout: ""

    function _measure() {
        if (root.target && root.target.visible && root.target.width > 0) {
            const p = root.target.mapToItem(root, 0, 0);
            const gx = p.x - root._outset;
            const gy = p.y - root._outset;
            const gw = root.target.width + root._outset * 2;
            const gh = root.target.height + root._outset * 2;
            // the control moved or changed size: keep following it a little longer
            if (gx !== root._gx || gy !== root._gy || gw !== root._gw || gh !== root._gh)
                settle.restart();
            root._gx = gx;
            root._gy = gy;
            root._gw = gw;
            root._gh = gh;
            return;
        }
        const d = root.art ? root._lensR * 2 : root._ringIdle;
        root._gx = Pointer.x - d / 2;
        root._gy = Pointer.y - d / 2;
        root._gw = d;
        root._gh = d;
        if (root.art && root.art.width > 0 && root.art.height > 0) {
            const a = root.art.mapFromItem(null, Pointer.x, Pointer.y);
            root._readout = "x " + Math.max(0, Math.min(1, a.x / root.art.width)).toFixed(3)
                + "  y " + Math.max(0, Math.min(1, a.y / root.art.height)).toFixed(3);
        }
    }

    Connections {
        target: Pointer
        function onXChanged() { root._measure(); }
        function onYChanged() { root._measure(); }
        function onArtChanged() { root._measure(); }
    }
    onTargetChanged: {
        settle.restart();
        root._measure();
    }
    Component.onCompleted: root._measure()

    // a held control may still be moving under a still pointer (a row sliding in, a card
    // growing): follow it each frame until its rect has stood still for 300 ms, then rest.
    // A pan drops the target altogether, and the pointer's own moves re-measure
    Timer {
        id: settle
        interval: 300
    }
    FrameAnimation {
        running: root.visible && root.target !== null && settle.running
        onTriggered: root._measure()
    }

    // the drawn rect chases the goal: briskly when following the pointer, a morph when
    // taking a control (about 360 ms to settle), never overshooting
    readonly property real _rate: root.target ? 14 : 28
    Chase { id: cx; target: root._gx; rate: root._rate }
    Chase { id: cy; target: root._gy; rate: root._rate }
    Chase { id: cw; target: root._gw; rate: root.target || root.art ? 14 : 28 }
    Chase { id: ch; target: root._gh; rate: root.target || root.art ? 14 : 28 }
    // 0 ring, 1 brackets
    Chase { id: bracketing; target: root.target ? 1 : 0; rate: 14 }

    readonly property real _x: Math.round(cx.value)
    readonly property real _y: Math.round(cy.value)
    readonly property real _w: Math.round(cw.value)
    readonly property real _h: Math.round(ch.value)

    // the ring: idle, or the lens's reach over art
    Rectangle {
        x: root._x
        y: root._y
        width: root._w
        height: root._h
        radius: Math.min(width, height) / 2
        color: "transparent"
        border.width: 1
        border.color: root.art ? Lithic.sel : Lithic.fg2
        opacity: 1 - bracketing.value
        visible: opacity > 0.01
    }

    // the centre dot
    Rectangle {
        readonly property real d: Math.max(2, Math.round(2 * root.unit))
        x: Math.round(Pointer.x - d / 2)
        y: Math.round(Pointer.y - d / 2)
        width: d
        height: d
        radius: d / 2
        color: root.art ? Lithic.sel : Lithic.fg2
        opacity: 1 - bracketing.value
        visible: opacity > 0.01
    }

    // the lens's ticks and readout, over art only
    Item {
        id: artMarks
        visible: root.art !== null && bracketing.value < 0.01
        readonly property real tick: Math.round(6 * root.unit)
        readonly property real cxm: root._x + root._w / 2
        readonly property real cym: root._y + root._h / 2

        Rectangle { x: Math.round(artMarks.cxm); y: root._y - artMarks.tick; width: 1; height: artMarks.tick; color: Lithic.sel }
        Rectangle { x: Math.round(artMarks.cxm); y: root._y + root._h; width: 1; height: artMarks.tick; color: Lithic.sel }
        Rectangle { x: root._x - artMarks.tick; y: Math.round(artMarks.cym); width: artMarks.tick; height: 1; color: Lithic.sel }
        Rectangle { x: root._x + root._w; y: Math.round(artMarks.cym); width: artMarks.tick; height: 1; color: Lithic.sel }

        Label {
            x: Math.round(root._x + root._w + artMarks.tick + 6 * root.unit)
            y: Math.round(artMarks.cym - height / 2)
            text: root._readout
            typeRole: "monoSm"
            numeric: true
            ink: Lithic.sel
            font.pixelSize: Math.max(8, Math.round(9 * root.unit))
            elide: Text.ElideNone
        }
    }

    // the brackets around a claimed control
    Item {
        id: brackets
        readonly property real arm: Math.max(4, Math.min(10 * root.unit, root._w / 3, root._h / 3))
        x: root._x
        y: root._y
        width: root._w
        height: root._h
        opacity: bracketing.value
        visible: opacity > 0.01

        // top-left
        Rectangle { x: 0; y: 0; width: brackets.arm; height: root._line; color: Lithic.sel }
        Rectangle { x: 0; y: 0; width: root._line; height: brackets.arm; color: Lithic.sel }
        // top-right
        Rectangle { x: brackets.width - brackets.arm; y: 0; width: brackets.arm; height: root._line; color: Lithic.sel }
        Rectangle { x: brackets.width - root._line; y: 0; width: root._line; height: brackets.arm; color: Lithic.sel }
        // bottom-left
        Rectangle { x: 0; y: brackets.height - root._line; width: brackets.arm; height: root._line; color: Lithic.sel }
        Rectangle { x: 0; y: brackets.height - brackets.arm; width: root._line; height: brackets.arm; color: Lithic.sel }
        // bottom-right
        Rectangle { x: brackets.width - brackets.arm; y: brackets.height - root._line; width: brackets.arm; height: root._line; color: Lithic.sel }
        Rectangle { x: brackets.width - root._line; y: brackets.height - brackets.arm; width: root._line; height: brackets.arm; color: Lithic.sel }

        // the label: beside the brackets (right, vertically centred) for targets under 48u,
        // so it never prints over the row or heading above; above the top-left bracket for
        // taller ones, unless that reaches the HUD band. Beside flips to the left at the
        // screen's right edge. A short target wider than 320u (a full-width row) gets no
        // label in "auto": every side of it is another control, and its own words name it.
        // A tight ground backing keeps the label legible wherever it lands
        Item {
            id: tag
            readonly property string side: {
                const asked = Pointer.targetSide;
                if (asked === "none")
                    return "none";
                if (asked === "right" || asked === "left" || asked === "above")
                    return asked === "above" && root._gy - tag.height - root._gap < 52 * root.unit ? "right" : asked;
                const tall = root._gh - root._outset * 2 >= 48 * root.unit;
                if (tall && root._gy - tag.height - root._gap >= 52 * root.unit)
                    return "above";
                if (!tall && root._gw - root._outset * 2 > 320 * root.unit)
                    return "none";
                return "right";
            }
            // right flips to left when it would leave the screen
            readonly property bool flip: tag.side === "right"
                && root._x + brackets.width + root._gap + tag.width > root.width - 8 * root.unit
            readonly property string place: tag.flip ? "left" : tag.side
            readonly property real pad: Math.round(3 * root.unit)

            visible: root.target !== null && Pointer.targetLabel.length > 0 && tag.side !== "none"
            width: targetLabel.implicitWidth + tag.pad * 2
            height: targetLabel.implicitHeight + tag.pad * 2
            x: tag.place === "right" ? brackets.width + root._gap
                : tag.place === "left" ? -tag.width - root._gap
                : -tag.pad
            y: tag.place === "above" ? -tag.height - root._gap + tag.pad
                : Math.round((brackets.height - tag.height) / 2)

            Rectangle {
                anchors.fill: parent
                color: Lithic.ground
            }
            Label {
                id: targetLabel
                x: tag.pad
                y: tag.pad
                text: Pointer.targetLabel
                typeRole: "monoSm"
                ink: Lithic.sel
                font.pixelSize: Math.max(8, Math.round(9 * root.unit))
                elide: Text.ElideNone
            }
        }
    }
}
