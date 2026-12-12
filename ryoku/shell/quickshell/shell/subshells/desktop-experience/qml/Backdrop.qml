pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import QtMultimedia
import shell.services

Item {
    id: root
    required property string source
    required property string video
    property string fit: "Cover"
    readonly property real blurAmount: Preferences.get("wallpaperBlur") / 100

    Item {
        id: wallpaper
        anchors.fill: parent
        clip: true
        layer.enabled: !Perf.blurDisabled && root.blurAmount > 0
        layer.effect: MultiEffect {
            blurEnabled: true
            blurMax: 64
            blurMultiplier: 1.5
            blur: root.blurAmount
            autoPaddingEnabled: false
        }
        Rectangle {
            anchors.fill: parent
            color: Theme.surface
        }
        Image {
            id: still
            anchors.fill: parent
            source: root.source
            asynchronous: true
            fillMode: {
                switch (root.fit) {
                case "Contain": return Image.PreserveAspectFit;
                case "Fill": return Image.Stretch;
                case "Center": return Image.Pad;
                case "Tile": return Image.Tile;
                case "ScaleDown":
                    return sourceSize.width <= width && sourceSize.height <= height ? Image.Pad : Image.PreserveAspectFit;
                default: return Image.PreserveAspectCrop;
                }
            }
            opacity: status === Image.Ready ? 1 : 0
            Behavior on opacity {
                NumberAnimation { duration: Preferences.ms(180) }
            }
        }
        Loader {
            anchors.fill: parent
            active: !!root.video && !Preferences.reduced && Preferences.quality === 2
            sourceComponent: Video {
                source: root.video
                muted: true
                loops: MediaPlayer.Infinite
                fillMode: root.fit === "Fill" ? VideoOutput.Stretch
                    : ["Contain", "Center", "ScaleDown"].includes(root.fit) ? VideoOutput.PreserveAspectFit
                    : VideoOutput.PreserveAspectCrop
                Component.onCompleted: play()
            }
        }
    }
    Rectangle {
        anchors.fill: parent
        color: "#22000000"
    }
}
