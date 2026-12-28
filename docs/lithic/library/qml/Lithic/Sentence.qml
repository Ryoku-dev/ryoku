import QtQuick

Item {
    id: root

    property var spans: []
    property string typeRole: "body"

    readonly property real naturalWidth: {
        var total = 0;
        for (var i = 0; i < spanRepeater.count; ++i) {
            var item = spanRepeater.itemAt(i);
            if (item)
                total += item.implicitWidth;
        }
        return total;
    }
    readonly property real naturalHeight: {
        var maximum = 0;
        for (var i = 0; i < spanRepeater.count; ++i) {
            var item = spanRepeater.itemAt(i);
            if (item)
                maximum = Math.max(maximum, item.implicitHeight);
        }
        return maximum;
    }

    // A mono span is smaller than the text around it; every span sits on the
    // tallest one's baseline, as text does on the web and in Gio.
    readonly property real _baseline: {
        var maximum = 0;
        for (var i = 0; i < spanRepeater.count; ++i) {
            var item = spanRepeater.itemAt(i);
            if (item)
                maximum = Math.max(maximum, item.spanBaseline);
        }
        return maximum;
    }
    readonly property real _lineHeight: {
        var maximum = 0;
        for (var i = 0; i < spanRepeater.count; ++i) {
            var item = spanRepeater.itemAt(i);
            if (item)
                maximum = Math.max(maximum, _baseline - item.spanBaseline + item.spanHeight);
        }
        return maximum;
    }

    // Mono codes and product names never decide the direction: the sentence runs
    // right to left only when its other words hold more RTL than Latin letters.
    readonly property bool _rightToLeft: {
        var joined = "";
        for (var i = 0; i < spans.length; ++i)
            if (!spans[i].mono && !spans[i].name)
                joined += spans[i].text || "";
        var rtl = (joined.match(/[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufefc]/g) || []).length;
        var latin = (joined.match(/[A-Za-z\u00c0-\u024f]/g) || []).length;
        return rtl > latin;
    }
    readonly property real _room: width > 0 ? width : naturalWidth

    implicitWidth: naturalWidth
    implicitHeight: Math.max(naturalHeight, spanFlow.implicitHeight)

    Flow {
        id: spanFlow
        LayoutMirroring.enabled: root.LayoutMirroring.enabled && root._rightToLeft
        width: root.LayoutMirroring.enabled && !root._rightToLeft
               ? Math.min(root._room, root.naturalWidth)
               : root._room
        x: root.width > 0 ? root.width - width : 0
        spacing: 0

        Repeater {
            id: spanRepeater
            model: root.spans
            delegate: Item {
                id: spanBox
                required property var modelData
                readonly property real spanBaseline: span.baselineOffset
                readonly property real spanHeight: span.implicitHeight

                implicitWidth: span.implicitWidth
                implicitHeight: root._lineHeight

                Label {
                    id: span
                    y: root._baseline - span.baselineOffset
                    text: spanBox.modelData.text || ""
                    typeRole: spanBox.modelData.mono ? "mono" : root.typeRole
                    inkRole: "fg"
                }
            }
        }
    }
}
