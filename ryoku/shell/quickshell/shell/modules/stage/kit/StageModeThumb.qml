import QtQuick
import QtQuick.Effects
import Lithic

// What one scene mode does to this wallpaper, drawn from its real pictures:
// Plain flat, Depth with a lit edge around the cut, Parallax with the cut
// drifting off its ghost, Spatial tilted over its depth map. While `animate`
// is on (the card is chosen or hovered) the miniature moves the way the mode
// does; it holds still under reduced motion.
StageClip {
    id: thumb

    property string mode: "off"
    property string wallUrl: ""
    property string subjectUrl: ""
    property string backgroundUrl: ""
    property string depthUrl: ""
    property bool animate: false

    readonly property bool moving: thumb.animate && thumb.visible && !Lithic.reduceMotion
    readonly property size decode: Qt.size(Math.max(64, thumb.width * 2), Math.max(36, thumb.height * 2))
    property real drift: 0
    property real swing: 0

    cut: LithicTokens.cut.small

    SequentialAnimation on drift {
        running: thumb.moving && thumb.mode === "parallax"
        loops: Animation.Infinite
        NumberAnimation { to: 1; duration: 1800; easing.type: Easing.InOutSine }
        NumberAnimation { to: -1; duration: 3600; easing.type: Easing.InOutSine }
        NumberAnimation { to: 0; duration: 1800; easing.type: Easing.InOutSine }
    }
    SequentialAnimation on swing {
        running: thumb.moving && thumb.mode === "spatial"
        loops: Animation.Infinite
        NumberAnimation { to: 1; duration: 2200; easing.type: Easing.InOutSine }
        NumberAnimation { to: -1; duration: 4400; easing.type: Easing.InOutSine }
        NumberAnimation { to: 0; duration: 2200; easing.type: Easing.InOutSine }
    }

    component Picture: Image {
        anchors.fill: parent
        fillMode: Image.PreserveAspectCrop
        sourceSize: thumb.decode
        asynchronous: true
        smooth: true
        mipmap: true
    }

    Rectangle {
        anchors.fill: parent
        color: Lithic.stone4
    }

    Item {
        id: world
        anchors.fill: parent
        transform: Rotation {
            origin.x: world.width / 2
            origin.y: world.height / 2
            axis { x: 0.35; y: 1; z: 0 }
            angle: thumb.mode === "spatial" ? 10 + thumb.swing * 6 : 0
        }

        Picture {
            source: thumb.mode === "parallax" && thumb.backgroundUrl !== ""
                ? thumb.backgroundUrl : thumb.wallUrl
        }
        Rectangle {
            anchors.fill: parent
            color: "black"
            opacity: thumb.mode === "depth" ? 0.42 : thumb.mode === "parallax" ? 0.22 : 0
        }

        Picture {
            id: depthMap
            visible: false
            source: thumb.mode === "spatial" ? thumb.depthUrl : ""
        }
        MultiEffect {
            visible: thumb.mode === "spatial" && thumb.depthUrl !== ""
            anchors.fill: parent
            source: depthMap
            colorization: 1
            colorizationColor: Lithic.gold
            opacity: 0.7
        }
        Repeater {
            model: thumb.mode === "spatial" ? 7 : 0
            Rectangle {
                required property int index
                y: world.height * (index + 1) / 8
                width: world.width
                height: 1
                color: Lithic.alpha(Lithic.gold, 0.28)
            }
        }
        Repeater {
            model: thumb.mode === "spatial" ? 11 : 0
            Rectangle {
                required property int index
                x: world.width * (index + 1) / 12
                width: 1
                height: world.height
                color: Lithic.alpha(Lithic.gold, 0.2)
            }
        }

        // The cut, with what each cut mode does to it.
        Picture {
            id: rimSource
            visible: false
            source: thumb.mode === "depth" ? thumb.subjectUrl : ""
        }
        MultiEffect {
            visible: thumb.mode === "depth" && thumb.subjectUrl !== ""
            anchors.fill: parent
            source: rimSource
            colorization: 1
            colorizationColor: Lithic.gold
            brightness: 1
            blurEnabled: true
            blur: 0.45
            blurMax: 12
            transform: Scale {
                origin.x: world.width / 2
                origin.y: world.height / 2
                xScale: 1.035
                yScale: 1.035
            }
        }
        Picture {
            visible: thumb.mode === "parallax" && thumb.subjectUrl !== ""
            source: visible ? thumb.subjectUrl : ""
            opacity: 0.3
        }
        Picture {
            visible: (thumb.mode === "depth" || thumb.mode === "parallax") && thumb.subjectUrl !== ""
            source: visible ? thumb.subjectUrl : ""
            transform: Translate {
                x: thumb.mode === "parallax" ? -thumb.width * (0.035 + 0.025 * thumb.drift) : 0
            }
        }
        Row {
            visible: thumb.mode === "parallax"
            x: thumb.width * 0.36 + thumb.width * 0.02 * thumb.drift
            y: thumb.height * 0.48
            spacing: 3
            Repeater {
                model: 3
                Rectangle {
                    required property int index
                    width: 14 - index * 3
                    height: 2
                    color: Lithic.gold
                    opacity: 1 - index * 0.28
                }
            }
        }
        // A mode whose cut is not made yet still says what it will do.
        Glyph {
            visible: (thumb.mode === "depth" || thumb.mode === "parallax") && thumb.subjectUrl === ""
            anchors.centerIn: parent
            name: "person"
            size: Math.min(thumb.height * 0.55, 48)
            ink: Lithic.alpha(Lithic.gold, 0.85)
        }
    }
}
