pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Effects
import Quickshell
import Quickshell.Widgets
import shell.services
import "../../../utils/artcolor.js" as ArtColor

Rectangle {
    id: root
    signal close
    property int mode: 0
    readonly property string cover: Music.coverFor(Media.player)
    required property string owner
    readonly property real diameter: Math.max(80, Math.min(width * 0.7, height * 0.56))
    color: Qt.alpha(ArtColor.plateOf(ArtColor.accentOf(quant.colors, Theme.primary), Theme.surface), 1)
    Behavior on color {
        ColorAnimation {
            duration: Preferences.ms(550)
        }
    }
    Component.onCompleted: Music.hold(owner, true)
    Component.onDestruction: Music.hold(owner, false)
    ColorQuantizer {
        id: quant
        source: root.cover
        depth: 3
        rescaleSize: 48
    }
    Image {
        anchors.fill: parent
        source: root.cover
        sourceSize.width: 960
        asynchronous: true
        fillMode: Image.PreserveAspectCrop
        opacity: root.mode === 2 ? 0.52 : 0.21
        layer.enabled: Preferences.quality > 0 && root.mode !== 2
        layer.effect: MultiEffect {
            blurEnabled: true
            blur: 1
            autoPaddingEnabled: false
        }
        scale: 1.06
        SequentialAnimation on scale {
            running: Media.playing && !Preferences.reduced && Preferences.quality > 0
            loops: Animation.Infinite
            NumberAnimation {
                to: 1.17
                duration: Preferences.ms(12000)
                easing.type: Easing.InOutSine
            }
            NumberAnimation {
                to: 1.06
                duration: Preferences.ms(12000)
                easing.type: Easing.InOutSine
            }
        }
    }
    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            GradientStop {
                position: 0
                color: Qt.alpha(Theme.surface, 0.18)
            }
            GradientStop {
                position: 1
                color: Qt.alpha(Theme.surface, 0.9)
            }
        }
    }
    Column {
        anchors.centerIn: parent
        width: Math.min(parent.width - 40, 580)
        spacing: 12
        Item {
            width: root.diameter
            height: width
            anchors.horizontalCenter: parent.horizontalCenter
            visible: root.mode !== 2 && root.height > 450
            Rectangle {
                anchors.fill: parent
                visible: root.mode === 0
                radius: width / 2
                color: Theme.surfaceContainerLowest
                Repeater {
                    model: Preferences.quality ? 32 : 6
                    delegate: Rectangle {
                        required property int index
                        anchors.centerIn: parent
                        width: parent.width * (0.97 - index * 0.014)
                        height: width
                        radius: width / 2
                        color: "transparent"
                        border.width: 1
                        border.color: Qt.alpha(Theme.onSurface, index % 3 ? 0.06 : 0.13)
                    }
                }
            }
            ClippingRectangle {
                id: sleeve
                anchors.centerIn: parent
                width: parent.width * (root.mode === 0 ? 0.5 : 1)
                height: width
                radius: root.mode === 0 ? width / 2 : Preferences.get("curve")
                color: Theme.primaryContainer
                Behavior on width {
                    NumberAnimation {
                        duration: Preferences.ms(470)
                        easing.type: Easing.OutCubic
                    }
                }
                Behavior on radius {
                    NumberAnimation {
                        duration: Preferences.ms(360)
                    }
                }
                RotationAnimation on rotation {
                    running: root.mode === 0 && !!root.cover && !Preferences.reduced
                    paused: running && !Media.playing
                    from: 0
                    to: 360
                    duration: Math.max(1, Preferences.ms(16000))
                    loops: Animation.Infinite
                }
                onRadiusChanged: if (root.mode !== 0)
                    rotation = 0
                LabelText {
                    anchors.centerIn: parent
                    text: "♫"
                    font.pixelSize: parent.width * 0.28
                    color: Theme.onPrimaryContainer
                }
                Image {
                    anchors.fill: parent
                    id: artwork
                    source: root.cover
                    asynchronous: true
                    sourceSize.width: Math.ceil(root.diameter * 1.5)
                    fillMode: Image.PreserveAspectCrop
                    onStatusChanged: if (status === Image.Ready)
                        reveal.restart()
                    NumberAnimation {
                        id: reveal
                        target: artwork
                        property: "opacity"
                        from: 0
                        to: 1
                        duration: Preferences.ms(440)
                    }
                }
            }
        }
        LabelText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            font.pixelSize: Theme.fontXl
            text: Music.title || "No active player"
        }
        LabelText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: Music.artist
            color: Theme.onSurfaceVariant
        }
        LabelText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: Music.lines[Music.index]?.text || ""
            visible: !!text
            font.pixelSize: Theme.fontLg
        }
        RangeControl {
            width: parent.width
            from: 0
            to: Math.max(1, Music.length)
            value: Music.elapsed
            enabled: !!Media.player?.canSeek
            onPressedChanged: if (!pressed && enabled)
                Music.seek(value)
        }
        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 10
            Chip {
                text: "‹"
                enabled: !!Media.player?.canGoPrevious
                onClicked: Media.player.previous()
            }
            Chip {
                text: Media.playing ? "Pause" : "Play"
                selected: true
                enabled: !!Media.player
                onClicked: Media.toggle()
            }
            Chip {
                text: "›"
                enabled: !!Media.player?.canGoNext
                onClicked: Media.player.next()
            }
        }
    }
    Chip {
        x: 22
        y: 22
        text: ["Vinyl", "Sleeve", "Art"][root.mode]
        onClicked: root.mode = (root.mode + 1) % 3
    }
    Chip {
        anchors.right: parent.right
        anchors.margins: 22
        y: 22
        text: "×"
        onClicked: root.close()
    }
}
