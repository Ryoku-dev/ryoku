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
    required property real blurAmount
    required property bool glow

    Item {
        id: wallpaper
        anchors.fill: parent
        clip: true
        layer.enabled: !Perf.blurDisabled && Preferences.quality > 0 && root.blurAmount > 0 && (still.status===Image.Ready || clipVideo.active)
        layer.textureSize: Qt.size(Math.max(1,Math.round(width/2)),Math.max(1,Math.round(height/2)))
        layer.effect: MultiEffect {
            blurEnabled: true
            blurMax: 32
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
            sourceSize: ["Cover", "Contain", "Fill"].includes(root.fit)
                ? Qt.size(Math.max(1, Math.ceil(width)), Math.max(1, Math.ceil(height))) : Qt.size(-1,-1)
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
            active: root.glow
            sourceComponent: Rectangle {
                gradient: Gradient {
                    GradientStop { position: 0; color: "#66335b" }
                    GradientStop { position: 1; color: "#12102c" }
                }
                Loader {
                    anchors.fill: parent
                    active: Preferences.quality > 0 && GraphicsInfo.api !== GraphicsInfo.Software
                    sourceComponent: FoldedLight {
                        base: "#170f32"
                        accent: "#7541db"
                        light: "#ffadad"
                        animate: Preferences.quality === 2
                    }
                }
            }
        }
        Loader {
            id:clipVideo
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
