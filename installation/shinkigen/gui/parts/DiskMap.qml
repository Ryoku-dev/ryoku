pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the chosen disk's space as a survey: a caption with the device, then two capacity bars
// 30u tall across the map. "Now" is what is on it (the bridge's partitions as dot-hatched
// segments, free space as sparse dots); "After" is what the install leaves (for the whole
// disk an EFI partition, Ryoku and its swap; alongside, everything kept and Ryoku with its
// swap in the free space). Each segment carries its words inside on a tight ground when
// they fit, and answers the pointer with its full reading on the caption line. The After
// bar draws itself in segment by segment whenever it changes; a scale runs under both
Item {
    id: root

    // a facts.disks entry
    property var disk: null
    // "whole" | "alongside"
    property string strategy: "whole"
    property bool encrypt: false
    // the erase was held: what is on it now reads in jasper
    property bool erased: false
    // alongside on a disk an earlier Ryoku install left partitions on: those are freed
    // (and, once the hold is done, read in jasper now); everything else is kept
    property bool reclaim: false
    // the layout's sizes, in bytes (the page resolves them from the answers and the bridge)
    property real espBytes: 1073741824
    property real swapBytes: 0
    property real unit: 1

    readonly property bool usable: root.disk !== null && root.disk.tooSmall !== true
    readonly property real total: root.disk ? Math.max(1, Number(root.disk.sizeBytes) || 0) : 1
    readonly property var parts: root.disk && root.disk.parts && root.disk.parts.length !== undefined
        ? Array.from(root.disk.parts) : []
    readonly property string dev: root.disk ? String(root.disk.dev || "").replace("/dev/", "") : ""

    // the reading of the segment under the pointer
    property string hoverText: ""

    readonly property real _label: Math.round(56 * root.unit)
    readonly property real _bar: Math.round(30 * root.unit)
    readonly property real _gap: Math.round(8 * root.unit)
    readonly property real _head: Math.round(18 * root.unit)
    readonly property real _scale: Math.round(22 * root.unit)
    readonly property real _font: Math.max(8, Math.round(10 * root.unit))

    implicitHeight: root._head + Math.round(8 * root.unit) + root._bar * 2 + root._gap + root._scale
    opacity: root.usable ? 1 : 0.45

    function bytes(n) {
        const v = Number(n) || 0;
        if (v >= 1e12)
            return (v / 1e12).toFixed(v >= 1e13 ? 0 : 1) + " TB";
        if (v >= 1e9)
            return (v >= 1e10 ? Math.round(v / 1e9) : (v / 1e9).toFixed(1)) + " GB";
        return Math.max(0, Math.round(v / 1e6)) + " MB";
    }

    // a reading's width as the segment's Text draws it: the face is monospaced, so one
    // advance measured on a laid out Text, times the length
    function _measure(text) {
        return Math.ceil(String(text).length * sample.implicitWidth / 10);
    }

    function _partSeg(p) {
        const name = String(p.name || "").replace("/dev/", "");
        const fs = String(p.fstype || "");
        const label = String(p.label || "");
        const size = Number(p.sizeBytes) || 0;
        const words = [label, fs].filter(s => s.length > 0);
        return {
            bytes: size,
            kind: "part",
            text: (words.length > 0 ? words.join("  ") : name) + "  " + root.bytes(size),
            short: words.length > 0 ? words[0] : name,
            detail: [name, fs, label, root.bytes(size)].filter(s => s.length > 0).join("  ").toUpperCase()
        };
    }

    function _freeSeg(n) {
        return {
            bytes: n, kind: "free", text: T.tr("Free") + "  " + root.bytes(n), short: T.tr("Free"),
            detail: (T.tr("Free space") + "  " + root.bytes(n)).toUpperCase()
        };
    }

    // a partition an earlier Ryoku install left behind, by its label
    function _leftover(p) {
        return /^ryoku(boot)?$/i.test(String(p && p.label || ""));
    }

    readonly property real _used: {
        let s = 0;
        for (const p of root.parts)
            s += Number(p.sizeBytes) || 0;
        return s;
    }
    readonly property real _free: Math.max(0, root.total - root._used)

    readonly property var nowSegs: {
        const out = root.parts.map(p => root._partSeg(p));
        // free space worth drawing: more than half a percent of the disk and 64 MB
        if (root._free > Math.max(root.total * 0.005, 64e6))
            out.push(root._freeSeg(root._free));
        if (out.length === 0)
            out.push(root._freeSeg(root.total));
        for (let i = 0; i < out.length; i++)
            if (out[i].kind === "part" && root.erased && (!root.reclaim || root._leftover(root.parts[i])))
                out[i].kind = "erased";
        return out;
    }

    readonly property var afterSegs: {
        if (!root.usable)
            return root.nowSegs.map(s => Object.assign({}, s, { kind: s.kind === "free" ? "free" : "kept" }));
        const lock = root.encrypt ? "  " + T.tr("encrypted") : "";
        // Ryoku's room: the root filesystem, with its swapfile drawn as its own segment
        const ryoku = room => {
            const swap = Math.max(0, Math.min(root.swapBytes, room * 0.5));
            const out = [{
                bytes: room - swap, kind: "ryoku", text: "Ryoku  btrfs" + lock + "  " + root.bytes(room - swap),
                short: "Ryoku",
                detail: ("Ryoku  btrfs" + (root.encrypt ? "  luks" : "") + "  " + root.bytes(room - swap)).toUpperCase()
            }];
            if (swap > 0)
                out.push({
                    bytes: swap, kind: "swap", text: T.tr("Swap") + "  " + root.bytes(swap), short: T.tr("Swap"),
                    detail: (T.tr("Swapfile") + "  " + root.bytes(swap)).toUpperCase()
                });
            return out;
        };
        if (root.strategy === "alongside") {
            const along = root.disk.alongside || {};
            const room = Math.min(Number(along.freeBytes) || 0, root._free);
            let out = root.parts.map(p => root.reclaim && root._leftover(p)
                ? { bytes: Number(p.sizeBytes) || 0, kind: "free", text: T.tr("Freed") + "  " + root.bytes(p.sizeBytes),
                    short: T.tr("Freed"), detail: (T.tr("Freed") + "  " + root._partSeg(p).detail).toUpperCase() }
                : Object.assign(root._partSeg(p), { kind: "kept" }));
            if (room > 0)
                out = out.concat(ryoku(room));
            if (root._free - room > Math.max(root.total * 0.005, 64e6))
                out.push(root._freeSeg(root._free - room));
            return out;
        }
        const esp = Math.max(0, root.espBytes);
        const efi = { bytes: esp, kind: "efi", text: "EFI  vfat  " + root.bytes(esp), short: "EFI",
            detail: ("EFI  vfat  " + root.bytes(esp)).toUpperCase() };
        return [efi].concat(ryoku(Math.max(0, root.total - esp)));
    }

    // the After bar draws itself again only when what it shows changes
    readonly property string _afterKey: root.afterSegs.map(s => s.kind + ":" + Math.round(s.bytes / 1e6)).join(",")
    property real build: 0
    on_AfterKeyChanged: root.rebuild()
    Component.onCompleted: root.build = root.afterSegs.length

    // a change of this number draws the After bar in again (the page bumps it on enter)
    property int replay: 0
    onReplayChanged: root.rebuild()

    function rebuild() {
        building.stop();
        if (Lithic.reduceMotion || Look.lite) {
            root.build = root.afterSegs.length;
            return;
        }
        building.to = root.afterSegs.length;
        building.duration = 260 * root.afterSegs.length;
        root.build = 0;
        building.start();
    }

    NumberAnimation {
        id: building
        target: root
        property: "build"
        from: 0
        easing.type: Easing.Linear
    }

    Text {
        id: sample
        visible: false
        text: "MMMMMMMMMM"
        font.family: Lithic.font.mono
        font.pixelSize: root._font
    }

    // ───────────── the caption ─────────────

    Item {
        id: head
        width: root.width
        height: root._head

        Text {
            id: caption
            anchors.verticalCenter: parent.verticalCenter
            text: (T.tr("Space on %1").arg(root.dev) + "  " + (root.disk ? String(root.disk.sizeLabel || root.bytes(root.total)) : ""))
                .toUpperCase()
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: root._font
            font.letterSpacing: 0.6 * root.unit
        }
        Text {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, root.width - caption.width - Math.round(24 * root.unit))
            horizontalAlignment: Text.AlignRight
            elide: Text.ElideLeft
            text: root.hoverText.length > 0 ? root.hoverText
                : !root.usable ? T.tr("Too small for Ryoku").toUpperCase()
                : root.erased ? (root.reclaim ? T.tr("Freed on install") : T.tr("Erased on install")).toUpperCase()
                : ""
            color: root.hoverText.length > 0 ? Lithic.sel : root.erased ? Lithic.jasper : Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: root._font
        }
    }

    Bar {
        y: root._head + Math.round(8 * root.unit)
        tag: T.tr("Now").toUpperCase()
        segs: root.nowSegs
        grown: 1e6
    }
    Bar {
        y: root._head + Math.round(8 * root.unit) + root._bar + root._gap
        tag: T.tr("After").toUpperCase()
        segs: root.afterSegs
        grown: root.build
    }

    // the scale: quarter ticks on whole pixels under the bars, each with what it reaches
    Item {
        id: ruler
        x: root._label
        y: root._head + Math.round(8 * root.unit) + root._bar * 2 + root._gap
        width: root.width - root._label
        height: root._scale

        Repeater {
            model: 5

            Item {
                id: tick
                required property int index
                readonly property real at: Math.round(tick.index / 4 * (ruler.width - 1))

                Rectangle {
                    x: tick.at
                    width: 1
                    height: Math.round((tick.index % 2 === 0 ? 5 : 3) * root.unit)
                    color: Lithic.edge
                }
                Text {
                    y: Math.round(7 * root.unit)
                    x: tick.index === 0 ? tick.at : tick.index === 4 ? tick.at - width + 1 : Math.round(tick.at - width / 2)
                    text: tick.index === 0 ? "0" : root.bytes(root.total * tick.index / 4)
                    color: Lithic.fg3
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.max(7, Math.round(9 * root.unit))
                }
            }
        }
    }

    // one capacity bar: its tag in the label column, then the segments across the rest
    component Bar: Item {
        id: bar

        property string tag: ""
        property var segs: []
        // how many segments have drawn in (fractional while one draws)
        property real grown: 0

        readonly property real span: root.width - root._label
        // each segment's x and full width from the running byte total, so the two bars'
        // shared partitions share their seams; a small one is pushed open to `least` and
        // its neighbours give way after it
        readonly property var geo: {
            const out = [];
            const n = bar.segs.length;
            if (n === 0 || bar.span <= 0)
                return out;
            const least = Math.round(10 * root.unit);
            const span = Math.round(bar.span);
            let sum = 0;
            for (const s of bar.segs)
                sum += Math.max(0, s.bytes);
            sum = Math.max(1, sum);
            let cum = 0, prev = 0;
            for (let i = 0; i < n; i++) {
                cum += Math.max(0, bar.segs[i].bytes);
                let x1 = i === n - 1 ? span : Math.round(cum / sum * span);
                x1 = Math.max(x1, prev + least);
                x1 = Math.min(x1, span - (n - 1 - i) * least);
                out.push({ x: prev, w: Math.max(0, x1 - prev) });
                prev = x1;
            }
            return out;
        }
        function grow(i) {
            const t = Math.max(0, Math.min(1, bar.grown - i));
            return 1 - Math.pow(1 - t, 3);
        }

        width: root.width
        height: root._bar

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: bar.tag
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.max(7, Math.round(9 * root.unit))
            font.letterSpacing: 0.6 * root.unit
        }

        // the hatch: every segment's dots, drawn as far as it has grown
        Canvas {
            id: hatch
            x: root._label
            width: bar.span
            height: bar.height
            readonly property var paintKey: [bar.geo, bar.segs, bar.grown, Lithic.fg, Lithic.sel, Lithic.gold, Lithic.jasper]
            onPaintKeyChanged: hatch.requestPaint()
            onPaint: {
                const ctx = hatch.getContext("2d");
                ctx.clearRect(0, 0, hatch.width, hatch.height);
                const u = root.unit;
                const r = Math.max(0.8, 1.0 * u);
                for (let i = 0; i < bar.geo.length; i++) {
                    const g = bar.geo[i];
                    const s = bar.segs[i];
                    const w = g.w * bar.grow(i);
                    if (w <= 0)
                        continue;
                    let tone = Lithic.fg, a = 0.5, pitch = 4 * u;
                    if (s.kind === "free") {
                        tone = Lithic.fg3; a = 0.3; pitch = 6 * u;
                    } else if (s.kind === "efi") {
                        tone = Lithic.gold; a = 0.9; pitch = 3 * u;
                    } else if (s.kind === "ryoku") {
                        tone = Lithic.sel; a = 0.95; pitch = 3 * u;
                    } else if (s.kind === "swap") {
                        tone = Lithic.sel; a = 0.5; pitch = 5 * u;
                    } else if (s.kind === "erased") {
                        tone = Lithic.jasper; a = 0.7; pitch = 4 * u;
                    } else if (s.kind === "kept") {
                        tone = Lithic.fg2; a = 0.45; pitch = 4 * u;
                    }
                    ctx.fillStyle = Lithic.alpha(tone, a);
                    ctx.beginPath();
                    const p = Math.max(2, pitch);
                    // the dots sit on the bar's own grid, so neighbours line up
                    for (let y = p / 2 + 1; y < hatch.height - 1; y += p)
                        for (let x = Math.ceil((g.x + 2) / p) * p - p / 2; x < g.x + w - 1; x += p) {
                            ctx.moveTo(x + r, y);
                            ctx.arc(x, y, r, 0, Math.PI * 2);
                        }
                    ctx.fill();
                }
            }
        }

        // the frame, on whole pixels
        Rectangle {
            x: root._label
            width: bar.span
            height: bar.height
            color: "transparent"
            border.width: 1
            border.color: Lithic.vein
        }

        Repeater {
            model: bar.segs.length

            Item {
                id: seg
                required property int index
                readonly property var g: bar.geo[seg.index] || { x: 0, w: 0 }
                readonly property var s: bar.segs[seg.index] || {}
                readonly property real shown: bar.grow(seg.index)
                readonly property bool lit: segHover.hovered
                // its words when they fit inside, else the short name, else none
                readonly property string words: {
                    const room = seg.g.w - Math.round(16 * root.unit);
                    const full = String(seg.s.text || "");
                    const brief = String(seg.s.short || "");
                    if (root._measure(full) <= room)
                        return full;
                    if (root._measure(brief) <= room)
                        return brief;
                    return "";
                }

                x: root._label + seg.g.x
                width: Math.round(seg.g.w * seg.shown)
                height: bar.height

                onLitChanged: {
                    if (seg.lit)
                        root.hoverText = String(seg.s.detail || "");
                    else if (root.hoverText === String(seg.s.detail || ""))
                        root.hoverText = "";
                }

                Magnet {
                    id: segHover
                    label: String(seg.s.detail || "")
                    cursorShape: Qt.ArrowCursor
                }

                // the seam on the left of every segment but the first
                Rectangle {
                    visible: seg.index > 0
                    width: 1
                    height: parent.height
                    color: Lithic.vein
                }
                // the lit segment's frame
                Rectangle {
                    anchors.fill: parent
                    visible: seg.lit
                    color: "transparent"
                    border.width: 1
                    border.color: Lithic.sel
                }

                // its words on a tight ground
                Rectangle {
                    visible: seg.words.length > 0 && seg.shown > 0.85
                    x: Math.round(6 * root.unit)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(segText.implicitWidth + 8 * root.unit)
                    height: Math.round(16 * root.unit)
                    color: Lithic.ground
                    opacity: Math.min(1, (seg.shown - 0.85) / 0.15)

                    Text {
                        id: segText
                        anchors.centerIn: parent
                        text: seg.words
                        color: seg.lit ? Lithic.sel
                            : seg.s.kind === "ryoku" || seg.s.kind === "swap" ? Lithic.sel
                            : seg.s.kind === "efi" ? Lithic.gold
                            : seg.s.kind === "erased" ? Lithic.jasper : Lithic.fg
                        font.family: Lithic.font.mono
                        font.pixelSize: root._font
                    }
                }
            }
        }
    }
}
