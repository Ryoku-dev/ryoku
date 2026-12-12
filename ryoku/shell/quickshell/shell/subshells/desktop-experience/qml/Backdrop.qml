pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import QtMultimedia
import shell.services

Item {
    id: root
    required property string source
    required property string video
    Rectangle {
        anchors.fill: parent
        color: Theme.surface
    }
    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            orientation: Gradient.Horizontal
            GradientStop {
                position: 0
                color: Theme.primaryContainer
            }
            GradientStop {
                position: 0.57
                color: Theme.surface
            }
            GradientStop {
                position: 1
                color: Theme.tertiaryContainer
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: Preferences.quality > 0 && (Preferences.get("background") !== 0 || still.status !== Image.Ready)
        sourceComponent: FoldedLight {
            animate: Preferences.get("background") === 2
        }
    }
    Image {
        id: still
        anchors.fill: parent
        source: Preferences.get("background") === 0 ? root.source : ""
        sourceSize.width: Math.ceil(root.width)
        asynchronous: true
        fillMode: Image.PreserveAspectCrop
        opacity: status === Image.Ready ? 1 : 0
        Behavior on opacity {
            NumberAnimation {
                duration: Preferences.ms(400)
            }
        }
        layer.enabled: Preferences.quality > 0 && Preferences.get("blur") > 0 && opacity > 0
        layer.effect: MultiEffect {
            blurEnabled: true
            blur: Preferences.get("blur") / 180
            autoPaddingEnabled: false
        }
    }
    Loader {
        anchors.fill: parent
        active: Preferences.get("background") === 0 && !!root.video && !Preferences.reduced && Preferences.quality === 2
        sourceComponent: Video {
            source: root.video
            muted: true
            loops: MediaPlayer.Infinite
            fillMode: VideoOutput.PreserveAspectCrop
            Component.onCompleted: play()
        }
    }
    Rectangle {
        anchors.fill: parent
        color: Qt.alpha(Theme.surface, still.status === Image.Ready ? (Theme.dark ? 0.48 : 0.63) : 0.09)
    }
}
