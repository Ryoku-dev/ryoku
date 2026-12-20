pragma ComponentBehavior: Bound

import QtQuick

// A portable sprite sheet stays in one texture. Pause freezes the visible
// frame. A still or a card opened with reduced motion needs no running clock.
Item {
    id: root
    property alias source: sheet.source
    readonly property alias status: sheet.status
    property int fillMode: Image.PreserveAspectFit
    property alias mipmap: sheet.mipmap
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
        x: -(root.frame % 8) * root.width
        y: -Math.floor(root.frame / 8) * root.height
        width: root.width * (root.animated ? 8 : 1)
        height: root.height * (root.animated ? 6 : 1)
        // PreserveAspectFit applies to a still only. Each atlas tile is
        // already composed to fit the card, even after integral downsampling.
        fillMode: root.animated ? Image.Stretch : root.fillMode
        cache: !root.animated
    }
}
