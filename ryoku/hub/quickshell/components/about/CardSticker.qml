pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// Keep an opaque, scannable base under the foil, including on software renderers.
Rectangle {
    id: root
    required property var host
    required property var settings
    readonly property var levels: host.exportLegacySticker ? host.code?.levels : null
    readonly property int unit: settings.large ? 4 : 3
    readonly property int side: 37 * unit
    readonly property bool orbit: decorated && settings.finish === "orbit"
    width: orbit ? 49 * unit : side + 12
    height: width + (settings.details ? 43 : 0)
    readonly property color trim: settings.color || host.accent
    readonly property bool plain: settings.finish === "plain"
    readonly property bool decorated: !plain && GraphicsInfo.api !== GraphicsInfo.Software
    readonly property color lettering: plain ? host.ink : Qt.tint(trim, Qt.rgba(1, 1, 1, 0.78))
    color: orbit ? "transparent" : backing
    readonly property color backing: plain ? host.plate : Qt.rgba(0.035 + trim.r * 0.065, 0.035 + trim.g * 0.065, 0.055 + trim.b * 0.065, 1)
    radius: plain ? 0 : 7
    border.width: orbit ? 0 : plain ? 2 : 1
    border.color: trim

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
                var levels = root.levels;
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
    ShaderEffect {
        x: root.orbit ? 0 : paper.x
        y: x
        width: root.orbit ? root.width : paper.width
        height: width
        property real orbit: root.orbit ? 1 : 0
        visible: root.decorated
        property var source: ShaderEffectSource {
            sourceItem: root.decorated ? paper : null
            hideSource: root.orbit
            textureSize: Qt.size(148, 148)
            smooth: false
        }
        property color tint: root.trim
        property real prism: root.settings.finish === "prism" ? 1 : 0
        property real sweep: {
            var h = root.host;
            var phase = h.liveHost ? h.liveHost.time / Math.max(1, h.liveHost.loop) : 0;
            return 0.57 - 0.76 * Math.sin(phase * 2 * Math.PI) + h.tilt.x * 0.23 - h.tilt.y * 0.16;
        }
        fragmentShader: Qt.resolvedUrl("../../shaders/sticker.frag.qsb")
    }
    // Legacy exports fit the mark above the data. Live cards use a central seal.
    CutRect {
        visible: !root.levels || root.orbit
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.levels ? 0 : (root.width - height) / 2
        width: (root.levels ? 12 : 25) * root.unit
        height: root.levels ? 6 * root.unit : width
        cut: (root.levels ? 1.4 : 5) * root.unit
        fill: root.backing
        strokeColor: root.lettering
        strokeWidth: 1
        RyokuMark {
            anchors.centerIn: parent
            width: (root.levels ? 5 : 16) * root.unit
            height: width
            ink: root.lettering
            accent: root.trim
        }
    }
    Repeater {
        model: root.plain || root.orbit ? 0 : 4
        delegate: Rectangle {
            required property int index
            x: index % 2 ? root.width - 7 : 2
            y: index < 2 ? 2 : root.height - 7
            width: 5
            height: 5
            rotation: 45
            color: root.trim
            antialiasing: true
            Rectangle {
                anchors.centerIn: parent
                width: 2
                height: 2
                color: root.color
            }
        }
    }
    Rectangle {
        visible: root.orbit && !!root.settings.details
        y: root.width - 3
        width: root.width
        height: root.height - y
        radius: 9
        color: root.backing
        border.color: root.trim
    }
    Item {
        visible: !!root.settings.details && !root.plain
        x: root.width - 17
        y: root.width + 7
        Repeater {
            model: 4
            delegate: Rectangle {
                required property int index
                width: 5
                height: 5
                x: [0, 5, 0, -5][index] - 2.5
                y: [-5, 0, 5, 0][index] - 2.5
                rotation: 45
                antialiasing: true
                color: index === 0 ? root.lettering : root.trim
            }
        }
    }
    Text {
        visible: !!root.settings.details
        x: 9
        y: root.width - 4
        width: root.width - 36
        text: root.host.name
        textFormat: Text.PlainText
        color: root.lettering
        renderType: Text.CurveRendering
        font.pixelSize: 17
        font.bold: true
        elide: Text.ElideRight
    }
    Text {
        visible: !!root.settings.details
        x: 9
        y: root.width + 18
        width: root.width - 18
        text: root.host.threads + "T · " + root.host.ramGb + " GB · " + root.host.refresh + " Hz"
        color: root.lettering
        renderType: Text.CurveRendering
        font.pixelSize: 11
        fontSizeMode: Text.HorizontalFit
        minimumPixelSize: 8
    }
}
