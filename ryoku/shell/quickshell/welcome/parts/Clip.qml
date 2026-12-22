import QtQuick
import QtMultimedia
import Lithic

// a short silent recording that repeats. It shows only once it has a picture, over the still
// the page keeps underneath
VideoOutput {
    id: root

    property alias source: media.source
    property bool playing: false
    property bool _seen: false

    fillMode: VideoOutput.PreserveAspectCrop
    opacity: root._seen ? 1 : 0

    function _follow() {
        root.playing ? media.play() : media.pause();
    }

    onPlayingChanged: root._follow()

    Behavior on opacity {
        NumberAnimation {
            duration: Lithic.duration(LithicTokens.motion.navigate)
            easing.type: Easing.OutCubic
        }
    }

    MediaPlayer {
        id: media
        videoOutput: root
        loops: MediaPlayer.Infinite
        onSourceChanged: root._follow()
        onPositionChanged: if (media.position > 0) root._seen = true
    }
}
