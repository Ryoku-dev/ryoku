pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the identity card on the Account chapter, 600 x 370u: a cut card plate with the release
// in its header ("Ryoku 2 Hyperion" and the 力 mark), a photo slot holding the holder's
// initials as a dot matrix, the fields the page lays into `content` beside it, and at the
// bottom a machine strip like a passport's: two lines of mono cells on one grid, padded
// with "<" and closed by a check digit, every cell flashing in sel as its character changes
Item {
    id: root

    property real unit: 1
    property string product: Look.product
    property string initials: ""
    // the strip's two lines before padding; characters outside A-Z 0-9 < become <
    property string line1: ""
    property string line2: ""
    // the readout at the header's right
    property string serial: ""
    // a stamp after the product name (the holder's role), and whether it is the accent one
    property string tag: ""
    property bool tagAccent: true
    // 0..1, the monogram's dots
    property real monogramReveal: 1
    property bool ambient: false

    default property alias content: body.data
    readonly property real pad: Math.round(24 * root.unit)
    readonly property rect bodyRect: Qt.rect(body.x, body.y, body.width, body.height)

    // the strip's grid: one cell per character, as many as fit at a mono advance and a third
    readonly property real cell: Math.max(1, Math.ceil(advance.advanceWidth * 1.34))
    readonly property int columns: Math.max(10, Math.floor((root.width - root.pad * 2) / root.cell))
    readonly property real stripX: Math.round((root.width - root.columns * root.cell) / 2)
    readonly property string strip1: root._pad(root._clean(root.line1), root.columns)
    readonly property string strip2: {
        const body = root._pad(root._clean(root.line2), root.columns - 1);
        return body + root._check(root.strip1 + body);
    }

    implicitWidth: Math.round(600 * root.unit)
    implicitHeight: Math.round(370 * root.unit)

    function _clean(s) {
        return String(s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").toUpperCase()
            .replace(/[^A-Z0-9<]/g, "<");
    }

    function _pad(s, n) {
        let out = s.slice(0, n);
        while (out.length < n)
            out += "<";
        return out;
    }

    // the MRZ check digit: weights 7 3 1, letters A=10, < = 0
    function _check(s) {
        const w = [7, 3, 1];
        let sum = 0;
        for (let i = 0; i < s.length; i++) {
            const c = s.charCodeAt(i);
            const v = c >= 48 && c <= 57 ? c - 48 : c >= 65 && c <= 90 ? c - 55 : 0;
            sum += v * w[i % 3];
        }
        return String(sum % 10);
    }

    TextMetrics {
        id: advance
        font.family: Lithic.font.mono
        font.pixelSize: Math.round(13 * root.unit)
        text: "M"
    }

    CutRect {
        anchors.fill: parent
        cut: Math.round(18 * root.unit)
        fill: Lithic.planes().card
        strokeWidth: 1
        strokeColor: Lithic.vein
    }

    // ───────────── the header ─────────────

    RyokuMark {
        id: mark
        x: root.pad
        y: Math.round(22 * root.unit)
        width: Math.round(20 * root.unit)
        height: Math.round(18 * root.unit)
        ink: Lithic.fg
        accent: Lithic.sel
    }

    Text {
        id: productText
        anchors.left: mark.right
        anchors.leftMargin: Math.round(10 * root.unit)
        anchors.verticalCenter: mark.verticalCenter
        text: root.product
        color: Lithic.fg
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * root.unit)
        font.weight: Font.Medium
        renderType: Text.NativeRendering
    }

    Rectangle {
        visible: root.tag.length > 0
        anchors.left: productText.right
        anchors.leftMargin: Math.round(14 * root.unit)
        anchors.verticalCenter: mark.verticalCenter
        width: tagText.implicitWidth + Math.round(10 * root.unit)
        height: Math.round(16 * root.unit)
        color: "transparent"
        border.width: 1
        border.color: root.tagAccent ? Lithic.alpha(Lithic.sel, 0.7) : Lithic.vein

        Text {
            id: tagText
            anchors.centerIn: parent
            text: root.tag
            color: root.tagAccent ? Lithic.sel : Lithic.fg2
            font.family: Lithic.font.mono
            font.pixelSize: Math.round(9 * root.unit)
            font.letterSpacing: Math.round(1 * root.unit)
            renderType: Text.NativeRendering
        }
    }

    Text {
        anchors.right: parent.right
        anchors.rightMargin: root.pad
        anchors.verticalCenter: mark.verticalCenter
        text: root.serial
        color: Lithic.fg3
        font.family: Lithic.font.mono
        font.pixelSize: Math.round(9 * root.unit)
        font.letterSpacing: Math.round(1 * root.unit)
        renderType: Text.NativeRendering
    }

    Rectangle {
        x: root.pad
        y: Math.round(56 * root.unit)
        width: root.width - root.pad * 2
        height: 1
        color: Lithic.vein
    }

    // ───────────── the photo slot ─────────────

    Item {
        id: slot
        x: root.pad
        y: Math.round(76 * root.unit)
        width: Math.round(128 * root.unit)
        height: Math.round(160 * root.unit)

        Rectangle {
            anchors.fill: parent
            color: Lithic.alpha(Lithic.ground, 0.55)
        }

        Brackets {
            anchors.fill: parent
            arm: Math.round(12 * root.unit)
            line: Math.max(1, Math.round(1.25 * root.unit))
            color: Lithic.fg2
        }

        DotText {
            id: monogram
            anchors.centerIn: parent
            anchors.verticalCenterOffset: -Math.round(6 * root.unit)
            text: root.initials.length > 0 ? root.initials : "力"
            pixelSize: Math.round((root.initials.length > 1 ? 58 : 72) * root.unit)
            pitch: Math.max(2, Math.round(3.5 * root.unit))
            ink: root.initials.length > 0 ? Lithic.fg : Lithic.fg3
            accent: Lithic.sel
            reveal: root.monogramReveal
            ambient: root.ambient
            autoPlay: true
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(10 * root.unit)
            text: "RYK " + Look.version
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.round(9 * root.unit)
            font.letterSpacing: Math.round(1 * root.unit)
            renderType: Text.NativeRendering
        }
    }

    // the page's fields
    Item {
        id: body
        x: slot.x + slot.width + root.pad
        y: slot.y
        width: root.width - body.x - root.pad
        height: slot.height
    }

    // ───────────── the machine strip ─────────────

    Rectangle {
        x: root.pad
        y: Math.round(266 * root.unit)
        width: root.width - root.pad * 2
        height: 1
        color: Lithic.vein
    }

    Repeater {
        model: [root.strip1, root.strip2]

        Item {
            id: line
            required property int index
            required property string modelData
            x: root.stripX
            y: Math.round((286 + line.index * 26) * root.unit)
            width: root.columns * root.cell
            height: Math.round(18 * root.unit)

            Repeater {
                model: root.columns

                Text {
                    id: glyph
                    required property int index
                    readonly property string ch: line.modelData.charAt(glyph.index)
                    property real flash: 0
                    x: glyph.index * root.cell
                    width: root.cell
                    height: line.height
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                    text: glyph.ch
                    color: glyph.flash > 0 ? Qt.tint(glyph.ch === "<" ? Lithic.fg3 : Lithic.fg2,
                        Lithic.alpha(Lithic.sel, glyph.flash)) : glyph.ch === "<" ? Lithic.fg3 : Lithic.fg2
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.round(13 * root.unit)
                    renderType: Text.NativeRendering
                    onChChanged: {
                        if (Lithic.reduceMotion)
                            return;
                        flashOut.stop();
                        glyph.flash = 1;
                        flashOut.start();
                    }

                    NumberAnimation {
                        id: flashOut
                        target: glyph
                        property: "flash"
                        to: 0
                        duration: 520
                        easing.type: Easing.OutCubic
                    }
                }
            }
        }
    }
}
