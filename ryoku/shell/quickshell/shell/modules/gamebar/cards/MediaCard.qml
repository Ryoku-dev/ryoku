pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import "../../../components"
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Media")
    ordinal: "05"
    gloss: "音楽"
    resizable: true

    property bool lyricsOpen: false

    readonly property var player: Media.player
    readonly property bool present: Media.present
    readonly property string art: {
        const direct = card.player ? String(card.player.trackArtUrl || "") : "";
        return direct.startsWith("file://") ? direct : Music.coverFor(card.player);
    }
    readonly property string artist: card.player
        ? Theme.joinArtists(card.player.trackArtists, card.player.trackArtist) : ""
    readonly property string sourceName: card.player && card.player.identity
        ? String(card.player.identity) : ""
    readonly property bool activeVisible: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark
    readonly property bool wantsClock: card.lyricsOpen && card.activeVisible
    readonly property bool wantsSpectrum: !card.lyricsOpen && card.activeVisible
        && Media.playing && !GameBarTone.reduceMotion && !(Perf.saver && card.pinned && !GameBarStore.open)
    readonly property real zoom: Math.min(1.6, Math.max(1,
        Math.min(card.width / (344 * card.s), card.height / (264 * card.s))))

    onWantsClockChanged: Music.hold(card, card.wantsClock)
    onWantsSpectrumChanged: AudioBars.setActive(card, card.wantsSpectrum)
    Component.onCompleted: {
        Music.hold(card, card.wantsClock);
        AudioBars.setActive(card, card.wantsSpectrum);
    }
    Component.onDestruction: {
        Music.hold(card, false);
        AudioBars.setActive(card, false);
    }

    Item {
        id: body
        anchors.fill: parent

        // Acoustic stage slab
        CutRect {
            id: nowSlab
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: transportBar.top
            anchors.bottomMargin: card.space2
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline
            opacity: card.lyricsOpen ? 0 : 1
            visible: opacity > 0
            clip: true

            Behavior on opacity {
                NumberAnimation { duration: GameBarTone.dur(180); easing.type: Easing.OutCubic }
            }

            // Subtle ambient cover tint wash behind the stage (zero blur cost)
            Image {
                anchors.fill: parent
                source: card.art
                fillMode: Image.PreserveAspectCrop
                sourceSize.width: 64
                sourceSize.height: 64
                asynchronous: true
                cache: true
                opacity: status === Image.Ready ? (GameBarTone.dark ? 0.14 : 0.10) : 0
                Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(280) } }
            }

            Item {
                anchors.fill: parent
                anchors.margins: Math.round(10 * card.s)

                readonly property bool showSpectrum: height >= Math.round(92 * card.s)
                readonly property real spectrumH: showSpectrum ? Math.round(22 * card.s) : 0
                readonly property real topH: Math.max(Math.round(36 * card.s), height - (showSpectrum ? spectrumH + Math.round(8 * card.s) : 0))
                readonly property real artSz: Math.min(Math.round(128 * card.s),
                    Math.max(Math.round(34 * card.s), topH - Math.round(2 * card.s)),
                    Math.round(width * 0.36))

                Item {
                    id: topRow
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    height: parent.topH

                    Lift {
                        id: artLift
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.parent.artSz
                        height: width
                        hovered: artHover.hovered
                        pressed: false

                        HoverHandler { id: artHover }

                        GameBarPlate {
                            anchors.fill: parent
                            cut: GameBarTone.controlCut
                            source: card.art
                            artZoom: artLift.zoom
                            glyph: "music_note"
                            decodeSize: 256
                        }
                    }

                    Column {
                        anchors.left: artLift.right
                        anchors.leftMargin: card.space3
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(3 * card.s)

                        Row {
                            visible: card.present && (card.sourceName.length > 0 || Media.radio)
                            spacing: Math.round(6 * card.s)

                            Flake {
                                anchors.verticalCenter: parent.verticalCenter
                                tone: Media.playing ? "alive" : "idle"
                            }

                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                text: Media.radio ? I18n.tr("Live broadcast") : card.sourceName
                                typeRole: "monoSm"
                                font.capitalization: Font.AllUppercase
                                font.letterSpacing: 0.9
                                ink: Media.playing ? GameBarTone.select : GameBarTone.ink3
                            }
                        }

                        Label {
                            width: parent.width
                            text: card.present && card.player ? card.player.trackTitle : I18n.tr("Nothing playing")
                            typeRole: "row"
                            font.weight: Font.Bold
                            ink: GameBarTone.ink
                            elide: Text.ElideRight
                            wrapMode: Text.WordWrap
                            maximumLineCount: topRow.height >= Math.round(68 * card.s) ? 2 : 1
                        }

                        Label {
                            width: parent.width
                            text: card.present
                                ? (card.artist.length > 0 ? card.artist : I18n.tr("Unknown artist"))
                                : I18n.tr("Start a track in any player")
                            elide: Text.ElideRight
                            wrapMode: Text.WordWrap
                            maximumLineCount: 1
                            typeRole: "detail"
                            inkRole: "fg2"
                        }
                    }
                }

                // Adaptive 28-bar reactive spectrum
                Item {
                    visible: parent.showSpectrum
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    height: parent.spectrumH

                    Rectangle {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        height: LithicTokens.size.hairline
                        color: GameBarTone.line
                    }

                    Row {
                        anchors.fill: parent
                        anchors.bottomMargin: Math.round(2 * card.s)
                        spacing: Math.max(2, Math.round(3 * card.s))

                        readonly property int barCount: 28
                        readonly property real barW: Math.max(2, (width - (barCount - 1) * spacing) / barCount)

                        Repeater {
                            model: parent.barCount

                            delegate: Item {
                                required property int index
                                width: parent.barW
                                height: parent.height

                                readonly property real sample: {
                                    if (!card.wantsSpectrum || !AudioBars.levels || AudioBars.levels.length === 0)
                                        return 0;
                                    const src = Math.floor(index * AudioBars.levels.length / 28);
                                    return Math.max(0, Math.min(1, Number(AudioBars.levels[src] || 0)));
                                }

                                Rectangle {
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.bottom: parent.bottom
                                    height: Math.max(Math.round(2 * card.s), Math.round(parent.height * parent.sample))
                                    radius: GameBarTone.material ? width / 2
                                        : (GameBarTone.adwaita ? Math.round(2 * card.s) : 0)
                                    color: parent.sample > 0.72 ? GameBarTone.gold
                                        : (parent.sample > 0.04 ? GameBarTone.select : Lithic.alpha(GameBarTone.ink3, 0.35))
                                }
                            }
                        }
                    }
                }
            }
        }

        // Lyrics sheet view
        CutRect {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: transportBar.top
            anchors.bottomMargin: card.space2
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline
            visible: opacity > 0
            opacity: card.lyricsOpen ? 1 : 0

            Behavior on opacity {
                NumberAnimation { duration: GameBarTone.dur(200); easing.type: Easing.OutCubic }
            }

            LyricsSheet {
                anchors.fill: parent
                anchors.margins: Math.round(8 * card.s)
                s: card.s
                ink: GameBarTone.ink
                dim: GameBarTone.ink2
                accent: GameBarTone.lyric
                face: Lithic.font.sans
                base: Math.round(Lithic.type.detail.pixelSize * card.zoom)
                align: Text.AlignHCenter
                glow: false
                emptyText: card.present ? "" : I18n.tr("Nothing playing")
            }
        }

        // Floating transport console
        Item {
            id: transportBar
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: Math.round(40 * card.s)

            Row {
                anchors.centerIn: parent
                spacing: Math.round(8 * card.s)

                IconPlaque {
                    anchors.verticalCenter: parent.verticalCenter
                    small: true
                    kind: "quiet"
                    glyph: "skip_previous"
                    enabled: card.player !== null && card.player.canGoPrevious
                    Accessible.name: I18n.tr("Previous")
                    onClicked: if (card.player) card.player.previous()
                }

                IconPlaque {
                    anchors.verticalCenter: parent.verticalCenter
                    kind: "gold"
                    glyph: Media.playing ? "pause" : "play_arrow"
                    enabled: card.present
                    Accessible.name: Media.playing ? I18n.tr("Pause") : I18n.tr("Play")
                    onClicked: Media.toggle()
                }

                IconPlaque {
                    anchors.verticalCenter: parent.verticalCenter
                    small: true
                    kind: "quiet"
                    glyph: "skip_next"
                    enabled: card.player !== null && card.player.canGoNext
                    Accessible.name: I18n.tr("Next")
                    onClicked: if (card.player) card.player.next()
                }

                IconPlaque {
                    anchors.verticalCenter: parent.verticalCenter
                    small: true
                    kind: card.lyricsOpen ? "on" : "quiet"
                    glyph: "lyrics"
                    Accessible.name: I18n.tr("Lyrics")
                    onClicked: card.lyricsOpen = !card.lyricsOpen
                }
            }
        }
    }
}
