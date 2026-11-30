import QtQuick
import QtQuick.Layouts
import QtQuick.Controls
import Qt5Compat.GraphicalEffects
import Quickshell
import Quickshell.Services.Mpris
import stage
import stage.services
import stage.modules.common
import stage.modules.common.widgets
import stage.modules.common.functions
import stage.modules.common.models
import stage.modules.ii.background.widgets
AbstractBackgroundWidget {
    id: root

    configEntryName: "media_cd"

    readonly property real contentScale: (Config.options.background.widgets.media_cd.widgetSize ?? 100) / 100.0
    implicitWidth: 240 * contentScale
    implicitHeight: 240 * contentScale

    readonly property color cardBgColor: useDynamicColors ? blendedColors.colPrimaryContainer : WidgetColorScheme.cardBgColor
    readonly property color textColorOnBg: useDynamicColors ? blendedColors.colOnPrimaryContainer : WidgetColorScheme.textColorOnBg
    readonly property color subtextColorOnBg: useDynamicColors ? ColorUtils.transparentize(blendedColors.colOnPrimaryContainer, 0.6) : WidgetColorScheme.subtextColorOnBg
    readonly property color accentColor: useDynamicColors ? blendedColors.colPrimary : WidgetColorScheme.accentColor

    // ── Dynamic album colors (same pattern as MediaWidget) ──
    readonly property bool useDynamicColors: (Config.options.background.widgets.media_cd.dynamicAlbumColors ?? false) && root.effectiveArtSource !== ""

    ColorQuantizer {
        id: colorQuantizer
        source: root.effectiveArtSource
        depth: 0
        rescaleSize: 1
    }

    readonly property color artDominantColor: {
        if (!root.useDynamicColors) return WidgetColorScheme.colors.colPrimary;
        let raw = colorQuantizer?.colors[0] ?? WidgetColorScheme.colors.colPrimary;
        let mixed = ColorUtils.mix(raw, WidgetColorScheme.colors.colPrimaryContainer, 0.8);
        return mixed || WidgetColorScheme.m3colors.m3secondaryContainer;
    }

    property QtObject blendedColors: AdaptedMaterialScheme {
        color: root.artDominantColor
    }

    readonly property MprisPlayer player: MprisController.activePlayer
    readonly property bool isPlaying: MprisController.isPlaying
    readonly property var activeTrack: MprisController.activeTrack
    // MprisController only hands out a local cover, so the Image loads it as is.
    readonly property string effectiveArtSource: MprisController.artUrl

    readonly property string songTitle: activeTrack ? activeTrack.title : Translation.tr("Wonderwall")
    readonly property string artistName: activeTrack ? activeTrack.artist : Translation.tr("Oasis")

    readonly property real position: player ? (player.position ?? 0) : 163
    readonly property real length: player ? MprisController.trackLengthOf(player) : 258

    function formatTime(seconds) {
        if (isNaN(seconds) || seconds < 0) return "0:00";
        let m = Math.floor(seconds / 60);
        let s = Math.floor(seconds % 60);
        return m + ":" + (s < 10 ? "0" : "") + s;
    }

    Timer {
        running: root.isPlaying && root.live
        interval: 1000
        repeat: true
        onTriggered: {
            if (root.player) root.player.positionChanged();
        }
    }

    StyledRectangularShadow {
        id: bgShadow
        target: bgRect
        visible: Config.options.background.widgets.media_cd.enableShadows ?? true
    }

    // Main Card background
    Rectangle {
        id: bgRect
        anchors.fill: parent
        color: WidgetColorScheme.tintBackground(root.cardBgColor)
        radius: Appearance.rounding.windowRounding
        clip: true

        layer.enabled: Config.options.background.widgets.media_cd.enableInnerShadow ?? true
        layer.effect: InnerShadow {
            color: Qt.rgba(0, 0, 0, 0.15)
            radius: 8.0
            samples: 16
            horizontalOffset: 0
            verticalOffset: 1
            spread: 0.0
        }

        Item {
            anchors.fill: parent

            // 1. Album Art Circle Container (Anchored to top, height: 100)
            Item {
                id: topCircleContainer
                anchors.top: parent.top
                anchors.horizontalCenter: parent.horizontalCenter
                width: 176
                height: 100
                clip: true

                Item {
                    id: circleMaskArea
                    width: 176
                    height: 176
                    anchors.top: parent.top
                    anchors.topMargin: -86 // Exposes bottom 100px arc inside topCircleContainer
                    anchors.horizontalCenter: parent.horizontalCenter

                    Image {
                        id: coverArtImage
                        anchors.fill: parent
                        source: root.effectiveArtSource
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        cache: false
                        visible: false
                    }

                    Rectangle {
                        id: maskCircle
                        anchors.fill: parent
                        radius: width / 2
                        color: "black"
                        visible: false
                    }

                    OpacityMask {
                        anchors.fill: parent
                        source: coverArtImage
                        maskSource: maskCircle
                    }
                }
            }

            // This is outside the clipped album-art viewport so its lower fade is not cut off.
            DropShadow {
                id: albumArtShadow
                source: circleMaskArea
                x: topCircleContainer.x + circleMaskArea.x
                y: topCircleContainer.y + circleMaskArea.y
                width: circleMaskArea.width
                height: circleMaskArea.height
                radius: 20
                samples: 24
                color: Qt.rgba(0, 0, 0, 0.18)
                verticalOffset: 4
                horizontalOffset: 0
                transparentBorder: true
                z: -1
                visible: Config.options.background.widgets.media_cd.enableShadows ?? true
            }

            // 2. Bottom Content Layout (Anchored strictly to topCircleContainer.bottom)
            ColumnLayout {
                anchors.top: topCircleContainer.bottom
                anchors.topMargin: 4
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 10
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.leftMargin: 12
                anchors.rightMargin: 12
                spacing: 3

                // Author Name (Reduced opacity subtext)
                StyledText {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignHCenter
                    text: root.artistName
                    font.pixelSize: Appearance.font.pixelSize.normal
                    font.family: Appearance.font.family.title
                    color: root.subtextColorOnBg
                    horizontalAlignment: Text.AlignHCenter
                    elide: Text.ElideRight
                    maximumLineCount: 1
                }

                // Song Name
                StyledText {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignHCenter
                    text: root.songTitle
                    font.pixelSize: Appearance.font.pixelSize.large
                    font.family: Appearance.font.family.title
                    font.weight: Font.DemiBold
                    color: root.textColorOnBg
                    horizontalAlignment: Text.AlignHCenter
                    elide: Text.ElideRight
                    maximumLineCount: 1
                }

                Item { Layout.preferredHeight: 1 }

                // Line Progress Slider
                Item {
                    id: progressTrack
                    Layout.alignment: Qt.AlignHCenter
                    implicitWidth: 60
                    implicitHeight: 3

                    Rectangle {
                        anchors.fill: parent
                        color: Qt.rgba(root.subtextColorOnBg.r, root.subtextColorOnBg.g, root.subtextColorOnBg.b, 0.2)
                        radius: 1.5
                    }

                    Rectangle {
                        height: parent.height
                        width: parent.width * (root.length > 0 ? Math.min(1.0, Math.max(0.0, root.position / root.length)) : 0.63)
                        color: root.accentColor
                        radius: 1.5
                    }
                }

                Item { Layout.preferredHeight: 1 }

                // Time Display: 2:43 / 4:18 (Current time bold, Total time reduced opacity)
                RowLayout {
                    Layout.alignment: Qt.AlignHCenter
                    spacing: 4

                    StyledText {
                        text: root.formatTime(root.position)
                        font.pixelSize: Appearance.font.pixelSize.normal
                        font.weight: Font.Bold
                        color: root.textColorOnBg
                    }

                    StyledText {
                        text: "/"
                        font.pixelSize: Appearance.font.pixelSize.normal
                        color: root.subtextColorOnBg
                    }

                    StyledText {
                        text: root.formatTime(root.length)
                        font.pixelSize: Appearance.font.pixelSize.normal
                        color: root.subtextColorOnBg
                    }
                }
            }
        }
    }
}
