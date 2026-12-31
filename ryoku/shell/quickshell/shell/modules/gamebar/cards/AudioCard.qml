pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Audio")
    ordinal: "07"
    gloss: "音響"
    resizable: true

    readonly property var sinkAudio: Audio.sink && Audio.sink.audio ? Audio.sink.audio : null
    readonly property var sourceAudio: Audio.source && Audio.source.audio ? Audio.source.audio : null
    readonly property var streams: Audio.streams ? Audio.streams.filter(Audio.alive) : []

    readonly property bool saverIdle: Perf.saver && card.pinned && !GameBarStore.open
    readonly property bool polling: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark && !card.saverIdle

    function glyphFor(node) {
        if (!node)
            return "volume_up";
        switch (Audio.nodeIcon(node)) {
        case "mic": return "mic";
        case "headphones": return "headphones";
        case "monitor": return "desktop_windows";
        default: return "volume_up";
        }
    }

    readonly property real gap: card.space2
    readonly property real rowSpacing: Math.round(4 * card.s)
    readonly property real rowHeight: Math.round(42 * card.s)
    readonly property real masterH: output.implicitHeight + card.gap + input.implicitHeight + Math.round(18 * card.s)
    readonly property real chromeHeight: card.grab * 2 + card.pad * 2 + card.head + Math.round(14 * card.s)
        + card.masterH + card.gap + Math.round(18 * card.s) + card.gap + Math.round(16 * card.s)
    readonly property real allRowsHeight: card.streams.length > 0
        ? card.streams.length * card.rowHeight + (card.streams.length - 1) * card.rowSpacing
        : card.rowHeight
    readonly property real threeRowsHeight: Math.min(card.allRowsHeight,
        3 * card.rowHeight + 2 * card.rowSpacing)
    readonly property real roomHeight: card.host ? card.host.height * 0.78 - card.chromeHeight : 0
    readonly property real listHeight: Math.max(card.threeRowsHeight,
        Math.min(card.allRowsHeight, card.roomHeight))

    preferredHeight: card.chromeHeight + card.listHeight

    Item {
        id: mixerBody
        anchors.fill: parent
        readonly property bool wide: width >= Math.round(450 * card.s)

        // Master output + input bus slab
        CutRect {
            id: masterSlab
            anchors.left: parent.left
            anchors.top: parent.top
            width: mixerBody.wide ? Math.round(parent.width * 0.45) : parent.width
            height: mixerBody.wide ? parent.height : card.masterH
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Column {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.verticalCenter: mixerBody.wide ? parent.verticalCenter : undefined
                anchors.top: mixerBody.wide ? undefined : parent.top
                anchors.margins: Math.round(9 * card.s)
                spacing: card.gap

                Label {
                    visible: mixerBody.wide
                    text: I18n.tr("Master bus")
                    typeRole: "monoSm"
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 1.0
                    inkRole: "fg3"
                }

                GameBarFader {
                    id: output
                    width: parent.width
                    glyph: card.glyphFor(Audio.sink)
                    label: I18n.tr("Output")
                    value: card.sinkAudio ? card.sinkAudio.volume : 0
                    valueLabel: card.sinkAudio
                        ? (card.sinkAudio.muted ? I18n.tr("Off") : Math.round(card.sinkAudio.volume * 100) + "%")
                        : I18n.tr("n/a")
                    muted: card.sinkAudio ? card.sinkAudio.muted : false
                    available: !!card.sinkAudio
                    peakNode: Audio.sink
                    peakEnabled: card.polling && !!Audio.sink
                    sliderPlane: GameBarTone.card
                    onMoved: v => { if (card.sinkAudio) Audio.setNodeVolume(Audio.sink, v); }
                    onIconTapped: { if (card.sinkAudio) card.sinkAudio.muted = !card.sinkAudio.muted; }
                }

                GameBarFader {
                    id: input
                    width: parent.width
                    glyph: "mic"
                    label: I18n.tr("Input")
                    value: card.sourceAudio ? card.sourceAudio.volume : 0
                    valueLabel: card.sourceAudio
                        ? (card.sourceAudio.muted ? I18n.tr("Off") : Math.round(card.sourceAudio.volume * 100) + "%")
                        : I18n.tr("n/a")
                    muted: card.sourceAudio ? card.sourceAudio.muted : false
                    available: !!card.sourceAudio
                    peakNode: Audio.source
                    peakEnabled: card.polling && !!Audio.source
                    sliderPlane: GameBarTone.card
                    onMoved: v => { if (card.sourceAudio) card.sourceAudio.volume = v; }
                    onIconTapped: { if (card.sourceAudio) card.sourceAudio.muted = !card.sourceAudio.muted; }
                }
            }
        }

        // Applications channel bank (right side when wide, bottom when narrow)
        Item {
            x: mixerBody.wide ? masterSlab.width + card.gap : 0
            y: mixerBody.wide ? 0 : masterSlab.height + card.gap
            width: mixerBody.wide ? parent.width - masterSlab.width - card.gap : parent.width
            height: mixerBody.wide ? parent.height : Math.max(0, parent.height - masterSlab.height - card.gap)
            visible: height >= Math.round(36 * card.s)
            clip: true

            Item {
                id: appsHeader
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                height: Math.round(18 * card.s)

                Label {
                    id: appsTitle
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Applications")
                    typeRole: "monoSm"
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 1.0
                    inkRole: "fg3"
                }

                Rectangle {
                    anchors.left: appsTitle.right
                    anchors.leftMargin: Math.round(8 * card.s)
                    anchors.right: appsCount.left
                    anchors.rightMargin: Math.round(8 * card.s)
                    anchors.verticalCenter: parent.verticalCenter
                    height: LithicTokens.size.hairline
                    color: GameBarTone.line
                }

                Label {
                    id: appsCount
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: (card.streams.length < 10 ? "0" : "") + card.streams.length
                    typeRole: "monoSm"
                    inkRole: "fg3"
                    numeric: true
                }
            }

            CutRect {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: appsHeader.bottom
                anchors.topMargin: Math.round(5 * card.s)
                anchors.bottom: parent.bottom
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                ListView {
                    id: apps
                    anchors.fill: parent
                    anchors.margins: Math.round(8 * card.s)
                    clip: true
                    spacing: card.rowSpacing
                    boundsBehavior: Flickable.StopAtBounds
                    interactive: contentHeight > height
                    model: card.streams

                    delegate: GameBarAppRow {
                        required property var modelData
                        width: apps.width - (scrollRail.visible ? Math.round(8 * card.s) : 0)
                        stream: modelData
                        open: card.polling
                        sliderPlane: GameBarTone.card
                    }
                }

                ScrollRail {
                    id: scrollRail
                    flickable: apps
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(3 * card.s)
                    anchors.top: parent.top
                    anchors.bottom: parent.bottom
                    anchors.topMargin: Math.round(8 * card.s)
                    anchors.bottomMargin: Math.round(8 * card.s)
                }

                Label {
                    anchors.centerIn: parent
                    width: parent.width - Math.round(16 * card.s)
                    visible: card.streams.length === 0
                    text: I18n.tr("Nothing playing")
                    typeRole: "detail"
                    inkRole: "fg3"
                    horizontalAlignment: Text.AlignHCenter
                }
            }
        }
    }
}
