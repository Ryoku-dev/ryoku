pragma ComponentBehavior: Bound

import QtQuick

// A portable sprite sheet stays in one texture. Pause freezes the visible
// frame. A still or a card opened with reduced motion needs no running clock.
Item {
    id: root
    property alias source: sheet.source
    property var parallax: null
    property vector2d tilt: Qt.vector2d(0, 0)
    readonly property int status: parallax && (GraphicsInfo.api === GraphicsInfo.Software || depth.status === ShaderEffect.Error)
        ? Image.Error : sheet.status
    property int fillMode: Image.PreserveAspectFit
    property bool mipmap: false
    property int loopMs: 0
    property bool playing: false
    readonly property bool animated: loopMs >= 1000 && loopMs <= 6000
    readonly property int frame: animated ? Math.min(47, Math.floor(phase * 48)) : 0
    property real phase: 0
    clip: animated

    NumberAnimation on phase {
        from: 0
        to: 1
        duration: Math.max(1, root.loopMs)
        loops: Animation.Infinite
        running: root.animated && root.visible && sheet.status === Image.Ready
        paused: running && !root.playing
    }
    Image {
        id: sheet
        visible: !root.parallax
        mipmap: root.mipmap && !root.parallax
        x: -(root.frame % 8) * root.width
        y: -Math.floor(root.frame / 8) * root.height
        width: root.width * (root.animated ? 8 : 1)
        height: root.height * (root.animated ? 6 : 1)
        // PreserveAspectFit applies to a still only. Each atlas tile is
        // already composed to fit the card, even after integral downsampling.
        fillMode: root.animated ? Image.Stretch : root.fillMode
        cache: !root.animated
    }
    ShaderEffect {
        id: depth
        anchors.fill: parent
        visible: !!root.parallax && GraphicsInfo.api !== GraphicsInfo.Software
        property var source: visible ? sheet : null
        property vector4d camera: Qt.vector4d(root.tilt.x, root.tilt.y, root.parallax?.back || 0, root.parallax?.front || 0)
        property color plate: root.parallax?.plate || "transparent"
        property vector2d options: Qt.vector2d(root.parallax?.blend === "screen" ? 1 : root.parallax?.blend === "add" ? 2 : 0,
            0.5 / Math.max(1, sheet.sourceSize.width))
        fragmentShader: Qt.resolvedUrl("../../shaders/scene-depth.frag.qsb")
    }
}
