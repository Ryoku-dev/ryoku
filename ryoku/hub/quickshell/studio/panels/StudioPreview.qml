pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components/about"
import "../editor" as Editor

// One stage for a template, the live editing session, or the design worn on Home.
// Keeping the loader cold off screen also releases the world's render targets.
Item {
    id: root
    property var project: null
    property var library: null
    property bool current: false
    property bool playing: true
    property bool back: false
    readonly property var card: player.item?.card ?? null
    readonly property bool interactive: !!root.card?.worldShown
    readonly property bool playingNow: root.playing && root.visible && !Lithic.reduceMotion
    readonly property real ratio: Math.max(0, Math.min(width / 630, (height - controls.height - LithicTokens.space.s3) / 880))

    onVisibleChanged: if (!visible) root.back = false
    function restart() {
        root.back = false;
        root.playing = true;
        if (player.item) {
            player.item.time = 0;
            player.item.card.replayScene();
        }
    }
    Loader {
        id: player
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.top: parent.top
        anchors.topMargin: Math.max(0, (root.height - height - controls.height - LithicTokens.space.s3) / 2)
        width: 630 * root.ratio
        height: 880 * root.ratio
        active: root.visible && (root.current || !!root.project?.data)
        sourceComponent: Item {
            id: shown
            property alias card: face
            property real time: 0
            FrameAnimation {
                running: !root.current && root.playingNow && !root.back && !!drawing.item?.moves
                onTriggered: shown.time = (shown.time + Math.min(frameTime, .1)) % Math.max(1, drawing.item.loop)
            }
            Loader {
                id: drawing
                active: !root.current
                sourceComponent: Editor.LiveDesign {
                    project: root.project
                    library: root.library
                    time: shown.time
                    playing: root.playingNow && !root.back
                }
            }
            CutClip {
                anchors.fill: parent
                part: frame.visible ? "card" : ""
                behind: Tone.engraved ? Tone.pane : Lithic.ground
                TradingCard {
                    id: face
                    scale: root.ratio
                    transformOrigin: Item.TopLeft
                    wearsLive: root.current
                    live: root.current && !Lithic.reduceMotion
                    flipped: root.back
                    scenePaused: !root.playing
                    sceneInteractive: root.playingNow
                    Binding on liveDesign {
                        when: !root.current
                        value: drawing.item?.design ?? null
                        restoreMode: Binding.RestoreBindingOrValue
                    }
                    foil: hover.hovered && root.playingNow
                        ? Qt.vector2d(2 * hover.point.position.x / width - 1, 2 * hover.point.position.y / height - 1)
                        : Qt.vector2d(0, 0)
                    HoverHandler { id: hover }
                }
            }
            CutRect {
                id: frame
                anchors.fill: parent
                visible: !!face.sticker
                part: "card"
                strokeColor: Lithic.mix(Lithic.edge, Lithic.gold, .45)
                strokeWidth: Lithic.style.size.hairline
            }
        }
    }
    Row {
        id: controls
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.top: player.bottom
        anchors.topMargin: LithicTokens.space.s3
        spacing: LithicTokens.space.s2
        visible: !!root.card
        Plaque {
            visible: !Lithic.reduceMotion
            small: true
            kind: "quiet"
            glyph: root.playing ? "pause" : "play_arrow"
            text: root.playing ? I18n.tr("Pause") : I18n.tr("Play")
            onClicked: root.playing = !root.playing
        }
        Plaque {
            small: true
            visible: !Lithic.reduceMotion && (root.interactive || !root.current)
            kind: "quiet"
            glyph: "replay"
            text: I18n.tr("Replay")
            onClicked: root.restart()
        }
        Plaque {
            small: true
            visible: !!root.card?.sticker
            kind: "quiet"
            glyph: "flip"
            text: root.back ? I18n.tr("Front") : I18n.tr("Back")
            onClicked: root.back = !root.back
        }
    }
}
