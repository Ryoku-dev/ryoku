pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import "../../../components"
import Ryoku.Ui.Singletons
import Lithic
import "../look"
import "../discordVoice"
import "../discordVoice/layout.js" as VoiceLayout

GameBarCard {
    id: card

    title: I18n.tr("Voice")
    ordinal: "06"
    gloss: "通話"
    resizable: true
    property int visibleAvatars: 8
    property int miniVisibleAvatars: 8

    readonly property var voice: DiscordVoice
    readonly property string voiceLayout: VoiceLayout.normalizeLayout(Config.gamebar.voiceLayout)
    readonly property int avatarLimit: Math.max(1, Math.min(8, Config.gamebar.voiceAvatars || 8))
    readonly property bool dimOthers: Config.gamebar.voiceDim !== false
    readonly property real dimOpacity: Math.max(0.2, Math.min(1, Config.gamebar.voiceDimOpacity || 0.5))
    readonly property bool vertical: VoiceLayout.layoutUsesVertical(card.voiceLayout)
        && Config.gamebar.voiceVertical !== false
    readonly property string align: !card.vertical ? "center"
        : ["left", "right"].indexOf(Config.gamebar.voiceAlign) >= 0
            ? Config.gamebar.voiceAlign : "left"
    readonly property string namePosition: !card.vertical ? "below"
        : card.align === "right" ? "left" : "right"
    readonly property int nameGap: VoiceLayout.NAME_GAP
    readonly property int nameChars: typeof Config.gamebar.voiceNameChars === "number"
        ? Math.max(4, Math.min(32, Config.gamebar.voiceNameChars)) : 12
    readonly property real avatarLogical: VoiceLayout.avatar(Config.gamebar.voiceAvatarSize)

    readonly property bool miniNames: Config.gamebar.voiceNames !== false
    readonly property bool miniControls: Config.gamebar.voiceControls !== false
    readonly property real miniBgOpacity: {
        const value = Config.gamebar.voiceBgOpacity;
        return typeof value === "number" ? Math.max(0, Math.min(1, value)) : 0.72;
    }
    readonly property real miniPad: VoiceLayout.PAD * card.s
    readonly property real miniGap: VoiceLayout.SPACE * card.s
    readonly property real miniHeaderHeight: VoiceLayout.HEADER * card.s
    readonly property int openShownCount: Math.min(card.avatarLimit, card.visibleAvatars, card.voice.participantCount)
    readonly property int miniShownCount: Math.min(card.avatarLimit, card.miniVisibleAvatars, card.voice.participantCount)

    readonly property string miniSubtitle: {
        if (card.voice.inVoice) {
            const n = card.voice.participantCount;
            return n === 1 ? I18n.tr("1 participant")
                : I18n.tr("%1 participants").arg(n);
        }
        if (card.voice.status === "authenticated")
            return I18n.tr("Not in a call");
        return card.subtitle;
    }

    readonly property string headline: {
        if (card.voice.inVoice)
            return card.voice.channel.name || I18n.tr("Voice channel");
        switch (card.voice.status) {
        case "auth_required": return I18n.tr("Discord voice");
        case "authorizing": return I18n.tr("Waiting for Discord");
        case "unavailable": return I18n.tr("Discord unavailable");
        case "disconnected": return I18n.tr("Reconnecting");
        case "stopped": return I18n.tr("Bridge stopped");
        case "authenticated": return I18n.tr("No voice channel");
        default: return I18n.tr("Connecting");
        }
    }

    readonly property string subtitle: {
        if (card.voice.inVoice) {
            const n = card.voice.participantCount;
            const line = n === 1 ? I18n.tr("1 person in voice") : I18n.tr("%1 people in voice").arg(n);
            return card.voice.backendLabel.length > 0
                ? line + " · " + card.voice.backendLabel : line;
        }
        if (card.voice.errorMessage === "Discord is not running")
            return I18n.tr("Discord is not running");
        if (card.voice.errorMessage.indexOf("does not support Discord voice") >= 0)
            return I18n.tr("This client does not support Discord voice authorization. Vesktop needs the Ryoku voice companion; use Install voice companion in the Voice widget.");
        if (card.voice.errorMessage.length > 0)
            return card.voice.errorMessage;
        if (card.voice.status === "authenticated")
            return I18n.tr("Join a channel to see who is talking");
        return card.voice.backendLabel.length > 0
            ? I18n.tr("via %1").arg(card.voice.backendLabel)
            : I18n.tr("Discord voice overlay");
    }

    readonly property string emptyMessage: {
        switch (card.voice.status) {
        case "auth_required":
            return card.voice.companionNeeded
                ? I18n.tr("Vesktop needs its voice companion before Ryoku can read the call.")
                : I18n.tr("Allow Ryoku to read and control your Discord voice state.");
        case "authorizing": return I18n.tr("Confirm the request in Discord.");
        case "unavailable": return I18n.tr("Discord's voice socket is not reachable. Retry in a moment.");
        case "disconnected": return I18n.tr("Discord went away. Reconnecting in a moment.");
        case "stopped": return I18n.tr("The bridge stopped. Retry to start it again.");
        case "authenticated": return I18n.tr("Join a voice channel to see who is talking.");
        default: return I18n.tr("Connecting to Discord.");
        }
    }

    Item {
        anchors.fill: parent
        visible: !card.minimal

        CutRect {
            id: header
            anchors.top: parent.top
            anchors.left: parent.left
            anchors.right: parent.right
            height: Math.round(50 * card.s)
            part: "card"
            fill: card.voice.inVoice
                ? Lithic.mix(GameBarTone.card, GameBarTone.jade, GameBarTone.dark ? 0.12 : 0.08)
                : GameBarTone.card
            strokeColor: card.voice.inVoice
                ? Lithic.alpha(GameBarTone.jade, 0.55) : GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Item {
                anchors.fill: parent
                anchors.margins: Math.round(7 * card.s)

                CutRect {
                    id: glyphTile
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(34 * card.s)
                    height: width
                    part: "button"
                    fill: card.voice.inVoice ? GameBarTone.jade : GameBarTone.field
                    strokeColor: card.voice.inVoice ? "transparent" : GameBarTone.line
                    strokeWidth: card.voice.inVoice ? 0 : LithicTokens.size.hairline

                    GameBarGlyph {
                        anchors.centerIn: parent
                        brand: "discord"
                        size: 17
                        ink: card.voice.inVoice ? Lithic.inkOn(GameBarTone.jade) : GameBarTone.ink2
                    }
                }

                Column {
                    anchors.left: glyphTile.right
                    anchors.leftMargin: card.space2
                    anchors.right: liveBadge.left
                    anchors.rightMargin: card.space2
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1 * card.s

                    Label {
                        width: parent.width
                        text: card.headline
                        elide: Text.ElideRight
                        typeRole: "row"
                        font.weight: Font.DemiBold
                        ink: GameBarTone.ink
                    }
                    Label {
                        width: parent.width
                        text: card.subtitle
                        elide: Text.ElideRight
                        typeRole: "caption"
                        inkRole: "fg2"
                    }
                }

                CutRect {
                    id: liveBadge
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    width: badgeRow.implicitWidth + Math.round(12 * card.s)
                    height: Math.round(22 * card.s)
                    part: "chip"
                    fill: card.voice.inVoice ? Lithic.alpha(GameBarTone.jade, 0.18) : GameBarTone.field

                    Row {
                        id: badgeRow
                        anchors.centerIn: parent
                        spacing: Math.round(5 * card.s)

                        Flake {
                            anchors.verticalCenter: parent.verticalCenter
                            tone: card.voice.inVoice ? "alive"
                                : (card.voice.status === "authorizing" ? "becoming"
                                : (card.voice.status === "unavailable" || card.voice.status === "stopped" ? "failed" : "idle"))
                        }

                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: card.voice.inVoice ? String(card.voice.participantCount) : I18n.tr("Off")
                            typeRole: "monoSm"
                            ink: card.voice.inVoice ? GameBarTone.jade : GameBarTone.ink3
                            numeric: true
                        }
                    }
                }
            }
        }

        Item {
            id: stage
            anchors.top: header.bottom
            anchors.topMargin: card.space2
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: footer.top
            anchors.bottomMargin: footer.visible ? card.space2 : 0
            clip: true

            Flickable {
                id: stageFlick
                anchors.fill: parent
                visible: card.voice.participantCount > 0
                contentWidth: width
                contentHeight: Math.max(height, openRoster.implicitHeight)
                boundsBehavior: Flickable.StopAtBounds
                interactive: contentHeight > height
                clip: true

                VoiceRoster {
                    id: openRoster
                    width: stageFlick.width - (stageRail.visible ? Math.round(8 * card.s) : 0)
                    height: Math.max(stageFlick.height, implicitHeight)
                    layoutMode: card.voiceLayout
                    shownCount: card.openShownCount
                    avatarLogical: card.avatarLogical
                    showNames: true
                    vertical: card.vertical
                    align: card.align
                    namePosition: card.namePosition
                    nameGap: card.nameGap
                    nameChars: card.nameChars
                    dimOthers: card.dimOthers
                    dimOpacity: card.dimOpacity
                    compact: false
                }
            }

            ScrollRail {
                id: stageRail
                flickable: stageFlick
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.bottom: parent.bottom
            }

            Column {
                anchors.centerIn: parent
                width: parent.width
                spacing: card.space2
                visible: card.voice.participantCount === 0

                Label {
                    width: parent.width
                    text: card.emptyMessage
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.WordWrap
                    horizontalAlignment: Text.AlignHCenter
                }

                Row {
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: card.space2
                    visible: card.voice.status !== "authenticated"

                    Plaque {
                        small: true
                        kind: card.voice.status === "auth_required" || card.voice.status === "authorizing" ? "gold" : "line"
                        text: card.voice.status === "authorizing"
                            ? I18n.tr("Waiting for Discord")
                            : (card.voice.status === "auth_required"
                                ? I18n.tr("Authorize Discord")
                                : I18n.tr("Retry"))
                        enabled: card.voice.status !== "authorizing"
                        onClicked: {
                            if (card.voice.status === "auth_required")
                                card.voice.authorize();
                            else
                                card.voice.connect();
                        }
                    }

                    Plaque {
                        visible: card.voice.status === "authorizing"
                        small: true
                        kind: "quiet"
                        text: I18n.tr("Cancel")
                        onClicked: card.voice.cancelAuthorize()
                    }
                }

                Item {
                    width: parent.width
                    height: visible ? companionPlaque.implicitHeight : 0
                    visible: card.voice.companionNeeded && !card.voice.installerBusy

                    Plaque {
                        id: companionPlaque
                        anchors.horizontalCenter: parent.horizontalCenter
                        small: true
                        kind: "quiet"
                        text: I18n.tr("Install voice companion")
                        onClicked: card.voice.installCompanion()
                    }
                }

                Label {
                    width: parent.width
                    visible: card.voice.installerBusy || card.voice.installerState === "failed"
                    text: card.voice.installerBusy ? card.voice.installerLine
                        : I18n.tr("The companion install did not finish")
                    typeRole: "caption"
                    inkRole: "fg3"
                    wrapMode: Text.WordWrap
                    horizontalAlignment: Text.AlignHCenter
                }
            }
        }

        CutRect {
            id: footer
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: visible ? Math.round(42 * card.s) : 0
            visible: card.voice.authenticated && card.voice.status !== "authorizing"
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Item {
                anchors.fill: parent
                anchors.leftMargin: Math.round(6 * card.s)
                anchors.rightMargin: Math.round(20 * card.s)

                Row {
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(6 * card.s)

                    IconPlaque {
                        small: true
                        kind: card.voice.muted ? "dangerLine" : "quiet"
                        glyph: card.voice.muted ? "mic_off" : "mic"
                        Accessible.name: I18n.tr("Microphone")
                        onClicked: card.voice.setMuted(!card.voice.muted)
                    }

                    IconPlaque {
                        small: true
                        kind: card.voice.deafened ? "dangerLine" : "quiet"
                        glyph: card.voice.deafened ? "headset_off" : "headphones"
                        Accessible.name: I18n.tr("Headphones")
                        onClicked: card.voice.setDeafened(!card.voice.deafened)
                    }
                }

                Claim {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    tone: card.voice.deafened || card.voice.muted ? "failed" : "alive"
                    text: card.voice.deafened ? I18n.tr("Deafened")
                        : (card.voice.muted ? I18n.tr("Muted") : I18n.tr("Mic live"))
                }
            }
        }
    }

    Item {
        id: mini
        anchors.fill: parent
        visible: card.minimal

        CutRect {
            anchors.fill: parent
            visible: card.miniBgOpacity > 0.01
            part: "pane"
            fill: Lithic.alpha(GameBarTone.pane, card.miniBgOpacity)
            strokeColor: card.miniBgOpacity > 0.08 ? GameBarTone.paneStroke : "transparent"
            strokeWidth: card.miniBgOpacity > 0.08 ? LithicTokens.size.hairline : 0
        }

        Item {
            visible: card.voiceLayout === "strip"
            anchors.fill: parent
            anchors.margins: card.miniPad

            CutRect {
                id: stripBadge
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(34 * card.s)
                height: width
                part: "card"
                fill: card.voice.inVoice ? GameBarTone.jade
                    : Lithic.alpha(GameBarTone.card, Math.max(0.65, card.miniBgOpacity))
                strokeColor: card.voice.inVoice ? "transparent" : GameBarTone.cardStroke
                strokeWidth: card.voice.inVoice ? 0 : LithicTokens.size.hairline

                GameBarGlyph {
                    anchors.centerIn: parent
                    brand: "discord"
                    size: 16
                    ink: card.voice.inVoice ? Lithic.inkOn(GameBarTone.jade) : GameBarTone.ink2
                }
            }

            Row {
                id: stripCtrls
                readonly property bool active: card.miniControls && card.voice.authenticated
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(4 * card.s)
                visible: active
                width: active ? implicitWidth : 0

                CutRect {
                    width: Math.round(26 * card.s)
                    height: width
                    part: "chip"
                    fill: card.voice.muted ? GameBarTone.danger : Lithic.alpha(GameBarTone.field, 0.78)
                    Glyph {
                        anchors.centerIn: parent
                        name: card.voice.muted ? "mic_off" : "mic"
                        size: 13
                        ink: card.voice.muted ? GameBarTone.dangerInk : GameBarTone.ink2
                    }
                }
                CutRect {
                    width: Math.round(26 * card.s)
                    height: width
                    part: "chip"
                    fill: card.voice.deafened ? GameBarTone.danger : Lithic.alpha(GameBarTone.field, 0.78)
                    Glyph {
                        anchors.centerIn: parent
                        name: card.voice.deafened ? "headset_off" : "headphones"
                        size: 13
                        ink: card.voice.deafened ? GameBarTone.dangerInk : GameBarTone.ink2
                    }
                }
            }

            VoiceRoster {
                visible: card.miniShownCount > 0
                anchors.left: stripBadge.right
                anchors.leftMargin: Math.round(10 * card.s)
                anchors.right: stripCtrls.left
                anchors.rightMargin: stripCtrls.active ? Math.round(10 * card.s) : 0
                anchors.verticalCenter: parent.verticalCenter
                height: parent.height
                layoutMode: "strip"
                shownCount: card.miniShownCount
                avatarLogical: card.avatarLogical
                showNames: card.miniNames
                nameChars: card.nameChars
                dimOthers: card.dimOthers
                dimOpacity: card.dimOpacity
                compact: true
                bgOpacity: card.miniBgOpacity
            }

            Label {
                visible: card.miniShownCount === 0
                anchors.left: stripBadge.right
                anchors.leftMargin: Math.round(10 * card.s)
                anchors.right: stripCtrls.left
                anchors.rightMargin: Math.round(8 * card.s)
                anchors.verticalCenter: parent.verticalCenter
                text: card.headline + " · " + card.miniSubtitle
                elide: Text.ElideRight
                typeRole: "caption"
                ink: GameBarTone.ink2
            }
        }

        Column {
            visible: card.voiceLayout !== "strip"
            anchors.fill: parent
            anchors.margins: card.miniPad
            spacing: card.miniGap

            Item {
                id: miniHeader
                width: parent.width
                height: card.miniHeaderHeight

                CutRect {
                    id: miniTile
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(36 * card.s)
                    height: width
                    part: "card"
                    fill: card.voice.inVoice ? GameBarTone.jade
                        : Lithic.alpha(GameBarTone.card, Math.max(0.65, card.miniBgOpacity))
                    strokeColor: card.voice.inVoice ? "transparent" : GameBarTone.cardStroke
                    strokeWidth: card.voice.inVoice ? 0 : LithicTokens.size.hairline

                    GameBarGlyph {
                        anchors.centerIn: parent
                        brand: "discord"
                        size: 18
                        ink: card.voice.inVoice ? Lithic.inkOn(GameBarTone.jade) : GameBarTone.ink2
                    }
                }

                Row {
                    id: miniButtons
                    readonly property bool active: card.miniControls && card.voice.authenticated
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(4 * card.s)
                    visible: active
                    width: active ? implicitWidth : 0

                    CutRect {
                        width: Math.round(26 * card.s)
                        height: width
                        part: "chip"
                        fill: card.voice.muted ? GameBarTone.danger : Lithic.alpha(GameBarTone.field, 0.75)
                        Glyph {
                            anchors.centerIn: parent
                            name: card.voice.muted ? "mic_off" : "mic"
                            size: 14
                            ink: card.voice.muted ? GameBarTone.dangerInk : GameBarTone.ink2
                        }
                    }

                    CutRect {
                        width: Math.round(26 * card.s)
                        height: width
                        part: "chip"
                        fill: card.voice.deafened ? GameBarTone.danger : Lithic.alpha(GameBarTone.field, 0.75)
                        Glyph {
                            anchors.centerIn: parent
                            name: card.voice.deafened ? "headset_off" : "headphones"
                            size: 14
                            ink: card.voice.deafened ? GameBarTone.dangerInk : GameBarTone.ink2
                        }
                    }
                }

                Column {
                    anchors.left: miniTile.right
                    anchors.leftMargin: Math.round(10 * card.s)
                    anchors.right: miniButtons.left
                    anchors.rightMargin: Math.round(8 * card.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 0

                    Label {
                        width: parent.width
                        text: card.headline
                        elide: Text.ElideRight
                        typeRole: "label"
                        font.weight: Font.DemiBold
                        ink: GameBarTone.ink
                    }
                    Label {
                        width: parent.width
                        text: card.miniSubtitle
                        elide: Text.ElideRight
                        typeRole: "caption"
                        inkRole: "fg2"
                    }
                }
            }

            VoiceRoster {
                width: parent.width
                height: implicitHeight
                visible: card.miniShownCount > 0
                layoutMode: card.voiceLayout
                shownCount: card.miniShownCount
                avatarLogical: card.avatarLogical
                showNames: card.miniNames
                vertical: card.vertical
                align: card.align
                namePosition: card.namePosition
                nameGap: card.nameGap
                nameChars: card.nameChars
                dimOthers: card.dimOthers
                dimOpacity: card.dimOpacity
                compact: true
                bgOpacity: card.miniBgOpacity
            }
        }
    }
}
