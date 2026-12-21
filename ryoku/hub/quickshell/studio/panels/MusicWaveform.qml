pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// Keep short cuts wide enough to grab on a long track. The Start slider
// navigates the whole song. Freeze this viewport during a drag.
Item {
    id: root
    required property var peaks
    required property int total
    required property int start
    required property int span
    required property int playhead
    required property bool editable
    signal moved(int start, int span)

    implicitHeight: 92
    readonly property int viewSpan: Math.max(1, Math.min(total, Math.max(30000, span * 2)))
    readonly property int viewStart: Math.max(0, Math.min(total - viewSpan, start - (viewSpan - span) / 2))
    readonly property int windowMs: drag.pressed ? drag.windowMs : viewSpan
    readonly property int offset: drag.pressed ? drag.offset : viewStart
    readonly property real leftEdge: (start - offset) * width / windowMs
    readonly property real rightEdge: leftEdge + span * width / windowMs

    CutRect {
        anchors.fill: parent
        part: "field"
        fill: Lithic.field
    }
    CutRect {
        x: root.leftEdge
        width: root.rightEdge - x
        height: parent.height
        part: "field"
        strokeWidth: Lithic.style.size.hairline
        strokeColor: Lithic.gold
        fill: Lithic.mix(Lithic.field, Lithic.gold, .12)
    }
    Canvas {
        id: waveform
        anchors.fill: parent
        readonly property color selected: Lithic.gold
        readonly property color rest: Lithic.fg2
        onSelectedChanged: requestPaint()
        onRestChanged: requestPaint()
        Connections {
            target: root
            function onPeaksChanged() { waveform.requestPaint(); }
            function onLeftEdgeChanged() { waveform.requestPaint(); }
            function onRightEdgeChanged() { waveform.requestPaint(); }
            function onOffsetChanged() { waveform.requestPaint(); }
            function onWindowMsChanged() { waveform.requestPaint(); }
        }
        onPaint: {
            const ctx = getContext("2d");
            ctx.clearRect(0, 0, width, height);
            if (!root.peaks.length || !root.total)
                return;
            const bins = root.peaks.length / root.total;
            const step = Math.max(3, Math.round(width / 160));
            for (let i = step; i < width - step; i += step) {
                const first = Math.floor((root.offset + i * root.windowMs / width) * bins);
                const last = Math.min(root.peaks.length, Math.ceil((root.offset + (i + step) * root.windowMs / width) * bins));
                let level = 0;
                for (let j = first; j < last; ++j)
                    level = Math.max(level, root.peaks[j]);
                const bar = Math.max(2, Math.round(level * (height - 16)));
                ctx.fillStyle = i >= root.leftEdge && i < root.rightEdge ? selected : rest;
                ctx.fillRect(i, (height - bar) / 2, step - 1, bar);
            }
        }
    }
    Repeater {
        model: root.editable ? 2 : 0
        delegate: CutRect {
            required property int index
            x: (index ? root.rightEdge - width : root.leftEdge)
            height: parent.height
            width: 10
            part: "button"
            fill: Lithic.gold
            Rectangle {
                anchors.centerIn: parent
                width: 2
                height: parent.height / 4
                color: Lithic.field
            }
        }
    }
    Rectangle {
        visible: root.playhead >= root.start && root.playhead < root.start + root.span
        x: (root.playhead - root.offset) * parent.width / root.windowMs
        height: parent.height
        width: 2
        color: Lithic.fg
    }
    MouseArea {
        id: drag
        anchors.fill: parent
        enabled: root.editable
        preventStealing: true
        cursorShape: pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor
        property int offset: 0
        property int windowMs: 1
        property real anchor: 0
        property int first: 0
        property int last: 0
        property int edge: 0

        onPressed: mouse => begin(mouse.x)
        onPositionChanged: mouse => slide(mouse.x)
        function begin(x) {
            first = root.start;
            last = first + root.span;
            windowMs = root.viewSpan;
            offset = root.viewStart;
            anchor = x;
            const left = (first - offset) * width / windowMs;
            const right = (last - offset) * width / windowMs;
            const grip = Math.min(16, (right - left) / 3);
            edge = Math.abs(x - left) <= grip ? -1 : Math.abs(x - right) <= grip ? 1 : 0;
            if (!edge && (x < left || x > right)) {
                anchor = (left + right) / 2;
                slide(x);
            }
        }
        function slide(x) {
            const delta = Math.round((x - anchor) * windowMs / width / 100) * 100;
            const a = Math.max(offset, last - 60000, Math.min(last - 5000, first + delta));
            const b = Math.min(offset + windowMs, first + 60000, Math.max(first + 5000, last + delta));
            if (edge < 0)
                root.moved(a, last - a);
            else if (edge > 0)
                root.moved(first, b - first);
            else
                root.moved(Math.max(offset, Math.min(offset + windowMs - (last - first), first + delta)), last - first);
        }
    }
}
