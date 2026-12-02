import QtQuick
import Lithic

AnimatedImage {
    id: root
    property bool live: false
    // seconds into the motion for a shared moving card's frame, or -1: it holds the frame shown
    // then, at ten frames a second, instead of playing
    property real at: -1
    readonly property bool moves: root.frameCount > 1
    sourceSize.width: Math.max(1, Math.ceil(root.width * 2))
    sourceSize.height: Math.max(1, Math.ceil(root.height * 2))
    playing: root.at < 0 && root.live && root.visible && !Lithic.reduceMotion
    onPlayingChanged: if (!playing) currentFrame = 0
    Binding {
        when: root.at >= 0 && root.frameCount > 1
        target: root
        property: "currentFrame"
        value: Math.floor(root.at * 10) % Math.max(1, root.frameCount)
    }
    fillMode: Image.PreserveAspectCrop
    asynchronous: true
    cache: false
    smooth: true
    mipmap: true
    readonly property bool ready: !source.toString() || status === Image.Ready
}
