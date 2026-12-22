import QtQuick

// One baked plane of a card made by Card Studio, at the size the studio's planes have. A moving
// plane shows the frame for `time`, so a face that reads time draws the same loop it did there.
Item {
    id: root
    property string name: ""
    property string file: ""
    property real time: 0
    property real loop: 2

    readonly property var sizes: ({
        background: Qt.size(1260, 1760), frame: Qt.size(1260, 1760), emblem: Qt.size(512, 512),
        art0: Qt.size(1120, 780), art1: Qt.size(1120, 780), art2: Qt.size(1120, 780), art3: Qt.size(1120, 780)
    })
    width: sizes[name] ? sizes[name].width : 0
    height: sizes[name] ? sizes[name].height : 0

    AnimatedImage {
        anchors.fill: parent
        source: root.file
        playing: false
        paused: true
        fillMode: Image.Stretch
        currentFrame: frameCount > 1 ? Math.min(frameCount - 1, Math.floor((((root.time / root.loop) % 1) + 1) % 1 * frameCount)) : 0
    }
}
