pragma ComponentBehavior: Bound

import QtQuick

// The trim takes the project's colours. The paper, ink and two-cell margin
// stay opaque even with a low-contrast palette or a moving layer underneath.
Rectangle {
    id: root
    required property var host
    required property var settings
    readonly property int unit: settings.large ? 4 : 3
    readonly property int side: 37 * unit
    width: side + 12
    height: width + (settings.details ? 43 : 0)
    color: host.plate
    border.width: 2
    border.color: settings.color || host.accent

    Rectangle {
        id: paper
        x: 6
        y: 6
        width: root.side
        height: width
        color: Qt.rgba(1, 1, 1, 1)
        readonly property color ink: Qt.rgba(0, 0, 0, 1)
        Rectangle {
            anchors.fill: parent
            anchors.margins: 2 * root.unit
            border.width: root.unit
            border.color: paper.ink
            color: "transparent"
        }
        // One rectangle per run of ink. The 29-square field holds the
        // native tick levels, high bit first, matching cardsticker.go.
        Repeater {
            model: {
                var levels = root.host.code ? root.host.code.levels : null;
                var runs = [];
                if (!levels || levels.length !== 3)
                    return runs;
                for (var y = 0; y < 29; ++y) {
                    var start = -1;
                    for (var x = 0; x <= 29; ++x) {
                        var bit = y * 29 + x;
                        var tick = bit >> 1;
                        var level = tick < 414 ? levels[Math.floor(tick / 138)][tick % 138] : 0;
                        var dark = x < 29 && (!!(level & (2 >> (bit % 2))) !== (bit % 2 === 1));
                        if (dark && start < 0)
                            start = x;
                        if (!dark && start >= 0) {
                            runs.push({ x: start, y: y, length: x - start });
                            start = -1;
                        }
                    }
                }
                return runs;
            }
            delegate: Rectangle {
                required property var modelData
                x: (4 + modelData.x) * root.unit
                y: (4 + modelData.y) * root.unit
                width: modelData.length * root.unit
                height: root.unit
                color: paper.ink
            }
        }
    }
    Text {
        visible: root.settings.details
        x: 6
        y: root.side + 8
        width: root.side
        text: root.host.name
        textFormat: Text.PlainText
        color: root.host.ink
        font.pixelSize: 17
        font.bold: true
        elide: Text.ElideRight
    }
    Text {
        visible: root.settings.details
        x: 6
        y: root.side + 30
        width: root.side
        text: root.host.threads + "T · " + root.host.ramGb + " GB · " + root.host.refresh + " Hz"
        color: root.host.ink
        font.pixelSize: 11
        fontSizeMode: Text.HorizontalFit
        minimumPixelSize: 8
    }
}
