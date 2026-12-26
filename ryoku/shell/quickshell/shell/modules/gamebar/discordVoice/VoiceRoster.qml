pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"
import "layout.js" as VoiceLayout

// renders all 5 voice layouts (grid, pills, strip, spotlight, roster)
Item {
    id: root

    property string layoutMode: "grid"
    property int shownCount: 0
    property real avatarLogical: 52
    property bool showNames: true
    property bool vertical: false
    property string align: "left"
    property string namePosition: "below"
    property int nameGap: 1
    property int nameChars: 12
    property bool dimOthers: true
    property real dimOpacity: 0.5
    property bool compact: false
    property real bgOpacity: 0.72

    readonly property real s: Lithic.scaleOf(root)
    readonly property string mode: VoiceLayout.normalizeLayout(root.layoutMode)

    readonly property int speakerIndex: {
        DiscordVoice.participantRevision;
        for (let i = 0; i < root.shownCount; i++) {
            const p = DiscordVoice.participantAt(i);
            if (p && p.speaking === true)
                return i;
        }
        return 0;
    }

    function shortName(p) {
        if (!p)
            return "";
        const full = p.nick || p.username || "?";
        if (full.length <= root.nameChars)
            return full;
        return full.slice(0, root.nameChars) + "...";
    }

    function initialOf(p) {
        const name = root.shortName(p);
        return name.length > 0 ? name.charAt(0).toUpperCase() : "?";
    }

    component VoiceFace: Item {
        id: face
        property var participant: null
        property real faceSize: 32
        property bool showBadge: true
        property bool ring: true

        readonly property string uid: participant && participant.id ? String(participant.id) : ""
        readonly property string computed: DiscordVoice.avatarUrl(participant, 128)
        readonly property bool speaking: participant && participant.speaking === true
        readonly property bool muted: participant && participant.mute === true
        readonly property bool deafened: participant && participant.deaf === true

        property string _lastUid: ""
        property url stableUrl: ""
        function sync() {
            if (uid !== _lastUid) {
                _lastUid = uid;
                stableUrl = computed;
                return;
            }
            if (computed.length > 0 && String(stableUrl) !== computed)
                stableUrl = computed;
        }
        onUidChanged: sync()
        onComputedChanged: sync()
        Component.onCompleted: sync()

        width: faceSize
        height: faceSize

        CutRect {
            anchors.fill: parent
            anchors.margins: -Math.max(2, Math.round(2.5 * root.s))
            visible: face.ring && face.speaking
            fill: "transparent"
            strokeColor: GameBarTone.jade
            strokeWidth: Math.max(2, Math.round(2 * root.s))
            cut: LithicTokens.cut.small + 2
        }

        GameBarPlate {
            anchors.fill: parent
            cut: LithicTokens.cut.small
            source: face.stableUrl
            placeholder: root.initialOf(face.participant)
            decodeSize: 128
        }

        CutRect {
            visible: face.showBadge && (face.muted || face.deafened)
            width: Math.max(12, Math.round(face.faceSize * 0.36))
            height: width
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            fill: GameBarTone.danger
            cut: LithicTokens.cut.token

            Glyph {
                anchors.centerIn: parent
                name: face.deafened ? "headset_off" : "mic_off"
                size: Math.max(8, Math.round(face.faceSize * 0.22 / root.s))
                ink: GameBarTone.dangerInk
            }
        }
    }

    readonly property real gridGap: Math.round((root.compact ? VoiceLayout.SPACE : 6) * root.s)
    readonly property real gridCell: VoiceLayout.cell(root.avatarLogical, root.showNames,
        root.namePosition, root.nameGap, root.nameChars) * root.s
    readonly property int gridCols: {
        if (root.shownCount <= 0 || root.vertical)
            return 1;
        const innerW = Math.max(root.gridCell, root.width);
        const fit = Math.floor((innerW + root.gridGap) / (root.gridCell + root.gridGap));
        return Math.max(1, Math.min(8, root.shownCount, fit));
    }

    Grid {
        id: gridView
        visible: root.mode === "grid" && root.shownCount > 0
        x: root.align === "left" ? 0
            : root.align === "right" ? Math.max(0, root.width - implicitWidth)
            : Math.max(0, Math.round((root.width - implicitWidth) / 2))
        y: root.compact ? 0 : Math.max(0, Math.round((root.height - implicitHeight) / 2))
        columns: root.gridCols
        rowSpacing: root.gridGap
        columnSpacing: root.gridGap

        Repeater {
            model: root.mode === "grid" ? root.shownCount : 0
            delegate: ParticipantAvatar {
                required property int index
                participant: (DiscordVoice.participantRevision, DiscordVoice.participantAt(index))
                width: root.gridCell
                avatarSize: root.avatarLogical * root.s
                showName: root.showNames
                namePosition: root.namePosition
                nameGap: root.nameGap
                nameChars: root.nameChars
                dimOthers: root.dimOthers
                dimOpacity: root.dimOpacity
            }
        }
    }

    readonly property real pillAv: VoiceLayout.pillAvatar(root.avatarLogical) * root.s
    readonly property real pillH: VoiceLayout.pillHeight(root.avatarLogical) * root.s
    readonly property real pillGap: Math.round(6 * root.s)
    readonly property int pillCols: {
        if (root.shownCount <= 0 || root.vertical)
            return 1;
        const pw = VoiceLayout.pillWidth(root.avatarLogical, root.showNames, root.nameChars) * root.s;
        const fit = Math.floor((Math.max(pw, root.width) + root.pillGap) / (pw + root.pillGap));
        return Math.max(1, Math.min(4, root.shownCount, fit));
    }
    readonly property real pillW: root.vertical
        ? Math.min(root.width, VoiceLayout.pillWidth(root.avatarLogical, root.showNames, root.nameChars) * root.s)
        : Math.max(Math.round(80 * root.s), (root.width - (root.pillCols - 1) * root.pillGap) / root.pillCols)

    Grid {
        id: pillsView
        visible: root.mode === "pills" && root.shownCount > 0
        x: root.vertical && root.align === "right" ? Math.max(0, root.width - implicitWidth)
            : (root.vertical && root.align === "center" ? Math.max(0, Math.round((root.width - implicitWidth) / 2)) : 0)
        y: 0
        columns: root.pillCols
        spacing: root.pillGap

        Repeater {
            model: root.mode === "pills" ? root.shownCount : 0
            delegate: Item {
                id: pill
                required property int index
                readonly property var person: (DiscordVoice.participantRevision, DiscordVoice.participantAt(index))
                readonly property bool speaking: person && person.speaking === true
                readonly property bool muted: person && person.mute === true
                readonly property bool deafened: person && person.deaf === true
                readonly property bool rightAligned: root.vertical && root.align === "right"

                width: root.pillW
                height: root.pillH
                opacity: root.dimOthers && !pill.speaking && DiscordVoice.participantCount > 1
                    ? root.dimOpacity : 1
                Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }

                CutRect {
                    anchors.fill: parent
                    part: "chip"
                    fill: pill.speaking
                        ? Lithic.mix(GameBarTone.card, GameBarTone.jade, GameBarTone.dark ? 0.22 : 0.14)
                        : (root.compact ? Lithic.alpha(GameBarTone.card, Math.max(0.72, root.bgOpacity)) : GameBarTone.card)
                    strokeColor: pill.speaking ? GameBarTone.jade : GameBarTone.cardStroke
                    strokeWidth: pill.speaking ? Math.max(1, Math.round(1.5 * root.s)) : LithicTokens.size.hairline
                }

                Rectangle {
                    visible: pill.speaking
                    width: Math.max(3, Math.round(3 * root.s))
                    height: parent.height - Math.round(12 * root.s)
                    anchors.verticalCenter: parent.verticalCenter
                    x: pill.rightAligned ? parent.width - width - Math.round(4 * root.s) : Math.round(4 * root.s)
                    radius: width / 2
                    color: GameBarTone.jade
                }

                VoiceFace {
                    id: pFace
                    participant: pill.person
                    faceSize: root.pillAv
                    showBadge: false
                    ring: false
                    anchors.verticalCenter: parent.verticalCenter
                    x: pill.rightAligned
                        ? parent.width - width - Math.round(10 * root.s)
                        : Math.round(10 * root.s)
                }

                Label {
                    visible: root.showNames
                    anchors.verticalCenter: parent.verticalCenter
                    x: pill.rightAligned ? Math.round(30 * root.s) : pFace.x + pFace.width + Math.round(8 * root.s)
                    width: Math.max(0, pill.width - root.pillAv - Math.round(48 * root.s))
                    text: root.shortName(pill.person)
                    elide: Text.ElideRight
                    typeRole: "caption"
                    font.weight: pill.speaking ? Font.Bold : Font.Medium
                    ink: pill.speaking ? GameBarTone.ink : GameBarTone.ink2
                    horizontalAlignment: pill.rightAligned ? Text.AlignRight : Text.AlignLeft
                }

                Item {
                    anchors.verticalCenter: parent.verticalCenter
                    x: pill.rightAligned ? Math.round(8 * root.s) : parent.width - width - Math.round(8 * root.s)
                    width: Math.round(18 * root.s)
                    height: width

                    Glyph {
                        anchors.centerIn: parent
                        visible: pill.muted || pill.deafened
                        name: pill.deafened ? "headset_off" : "mic_off"
                        size: 13
                        ink: GameBarTone.danger
                    }

                    Flake {
                        anchors.centerIn: parent
                        visible: !(pill.muted || pill.deafened) && pill.speaking
                        tone: "alive"
                    }
                }
            }
        }
    }

    readonly property real stripAv: VoiceLayout.stripAvatar(root.avatarLogical) * root.s
    Item {
        id: stripView
        visible: root.mode === "strip" && root.shownCount > 0
        width: parent.width
        height: Math.max(Math.round(38 * root.s), root.stripAv + Math.round(10 * root.s))
        anchors.verticalCenter: root.compact ? undefined : parent.verticalCenter

        Row {
            id: stripRow
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(6 * root.s)

            Repeater {
                model: root.mode === "strip" ? root.shownCount : 0
                delegate: Item {
                    id: sItem
                    required property int index
                    readonly property var person: (DiscordVoice.participantRevision, DiscordVoice.participantAt(index))
                    readonly property bool speaking: person && person.speaking === true
                    width: root.stripAv
                    height: root.stripAv
                    opacity: root.dimOthers && !sItem.speaking && DiscordVoice.participantCount > 1
                        ? root.dimOpacity : 1
                    Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }

                    VoiceFace {
                        anchors.fill: parent
                        participant: sItem.person
                        faceSize: root.stripAv
                    }
                }
            }

            CutRect {
                visible: root.showNames && root.shownCount > 0
                readonly property var activePerson: (DiscordVoice.participantRevision, DiscordVoice.participantAt(root.speakerIndex))
                readonly property bool isTalking: activePerson && activePerson.speaking === true
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(Math.max(Math.round(60 * root.s), stripView.width - (root.shownCount * (root.stripAv + Math.round(6 * root.s)))),
                    Math.ceil(stripSpeakerRow.implicitWidth + 14 * root.s))
                height: Math.round(24 * root.s)
                part: "chip"
                fill: isTalking ? Lithic.alpha(GameBarTone.jade, 0.22) : GameBarTone.field
                strokeColor: isTalking ? Lithic.alpha(GameBarTone.jade, 0.65) : GameBarTone.line
                strokeWidth: LithicTokens.size.hairline
                clip: true

                Row {
                    id: stripSpeakerRow
                    anchors.centerIn: parent
                    spacing: Math.round(5 * root.s)

                    Flake {
                        anchors.verticalCenter: parent.verticalCenter
                        tone: parent.parent.isTalking ? "alive" : "idle"
                    }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.shortName(parent.parent.activePerson)
                        typeRole: "caption"
                        font.weight: parent.parent.isTalking ? Font.DemiBold : Font.Normal
                        ink: parent.parent.isTalking ? GameBarTone.ink : GameBarTone.ink2
                        elide: Text.ElideRight
                    }
                }
            }
        }
    }

    readonly property real heroAv: Math.min(Math.round(72 * root.s), Math.round(root.avatarLogical * 1.12 * root.s))
    readonly property real railAv: Math.max(Math.round(26 * root.s), Math.min(Math.round(40 * root.s), Math.round(root.avatarLogical * 0.62 * root.s)))

    Column {
        id: spotlightView
        visible: root.mode === "spotlight" && root.shownCount > 0
        width: parent.width
        spacing: Math.round(8 * root.s)

        CutRect {
            id: heroCard
            readonly property var hero: (DiscordVoice.participantRevision, DiscordVoice.participantAt(root.speakerIndex))
            readonly property bool speaking: hero && hero.speaking === true
            readonly property bool muted: hero && hero.mute === true
            readonly property bool deafened: hero && hero.deaf === true

            width: parent.width
            height: Math.max(Math.round(64 * root.s), root.heroAv + Math.round(16 * root.s))
            part: "card"
            fill: speaking
                ? Lithic.mix(GameBarTone.card, GameBarTone.jade, GameBarTone.dark ? 0.18 : 0.10)
                : (root.compact ? Lithic.alpha(GameBarTone.card, Math.max(0.76, root.bgOpacity)) : GameBarTone.card)
            strokeColor: speaking ? GameBarTone.jade : GameBarTone.cardStroke
            strokeWidth: speaking ? Math.max(1, Math.round(1.5 * root.s)) : LithicTokens.size.hairline

            Item {
                anchors.fill: parent
                anchors.margins: Math.round(8 * root.s)

                VoiceFace {
                    id: heroFace
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    participant: heroCard.hero
                    faceSize: root.heroAv
                }

                Column {
                    anchors.left: heroFace.right
                    anchors.leftMargin: Math.round(10 * root.s)
                    anchors.right: heroStatus.left
                    anchors.rightMargin: Math.round(8 * root.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(2 * root.s)

                    Label {
                        width: parent.width
                        text: root.shortName(heroCard.hero)
                        elide: Text.ElideRight
                        typeRole: "row"
                        font.weight: Font.Bold
                        ink: GameBarTone.ink
                    }

                    Row {
                        spacing: Math.round(5 * root.s)
                        Flake {
                            anchors.verticalCenter: parent.verticalCenter
                            tone: heroCard.speaking ? "alive"
                                : (heroCard.muted || heroCard.deafened ? "failed" : "idle")
                        }
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: heroCard.speaking ? I18n.tr("Speaking")
                                : (heroCard.deafened ? I18n.tr("Deafened")
                                : (heroCard.muted ? I18n.tr("Muted") : I18n.tr("Listening")))
                            typeRole: "caption"
                            ink: heroCard.speaking ? GameBarTone.jade : GameBarTone.ink3
                        }
                    }
                }

                CutRect {
                    id: heroStatus
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    visible: heroCard.speaking || heroCard.muted || heroCard.deafened
                    width: Math.round(26 * root.s)
                    height: width
                    part: "chip"
                    fill: heroCard.muted || heroCard.deafened
                        ? GameBarTone.danger : Lithic.alpha(GameBarTone.jade, 0.22)

                    Glyph {
                        anchors.centerIn: parent
                        name: heroCard.deafened ? "headset_off"
                            : (heroCard.muted ? "mic_off" : "graphic_eq")
                        size: 14
                        ink: heroCard.muted || heroCard.deafened ? GameBarTone.dangerInk : GameBarTone.jade
                    }
                }
            }
        }

        Flow {
            visible: root.shownCount > 1
            width: parent.width
            spacing: Math.round(6 * root.s)

            Repeater {
                model: root.mode === "spotlight" ? root.shownCount : 0
                delegate: Item {
                    id: railItem
                    required property int index
                    readonly property var person: (DiscordVoice.participantRevision, DiscordVoice.participantAt(index))
                    readonly property bool isHero: index === root.speakerIndex
                    readonly property bool speaking: person && person.speaking === true

                    visible: !isHero
                    width: visible ? Math.max(root.railAv, root.showNames ? Math.round(48 * root.s) : root.railAv) : 0
                    height: visible ? root.railAv + (root.showNames ? Math.round(16 * root.s) : 0) : 0
                    opacity: root.dimOthers && !railItem.speaking ? root.dimOpacity : 1
                    Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }

                    VoiceFace {
                        id: rFace
                        anchors.horizontalCenter: parent.horizontalCenter
                        participant: railItem.person
                        faceSize: root.railAv
                    }

                    Label {
                        visible: root.showNames
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: rFace.bottom
                        anchors.topMargin: Math.round(2 * root.s)
                        text: root.shortName(railItem.person)
                        elide: Text.ElideRight
                        horizontalAlignment: Text.AlignHCenter
                        typeRole: "monoSm"
                        ink: railItem.speaking ? GameBarTone.ink : GameBarTone.ink3
                    }
                }
            }
        }
    }

    readonly property real rosterH: VoiceLayout.rosterRowHeight(root.avatarLogical) * root.s
    readonly property real rosterAv: Math.max(Math.round(24 * root.s), root.rosterH - Math.round(12 * root.s))

    Column {
        id: rosterView
        visible: root.mode === "roster" && root.shownCount > 0
        width: parent.width
        spacing: Math.round(5 * root.s)

        Repeater {
            model: root.mode === "roster" ? root.shownCount : 0
            delegate: Item {
                id: rRow
                required property int index
                readonly property var person: (DiscordVoice.participantRevision, DiscordVoice.participantAt(index))
                readonly property bool speaking: person && person.speaking === true
                readonly property bool muted: person && person.mute === true
                readonly property bool deafened: person && person.deaf === true

                width: parent.width
                height: root.rosterH
                opacity: root.dimOthers && !rRow.speaking && DiscordVoice.participantCount > 1
                    ? root.dimOpacity : 1
                Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }

                CutRect {
                    anchors.fill: parent
                    part: "card"
                    fill: rRow.speaking
                        ? Lithic.mix(GameBarTone.card, GameBarTone.jade, GameBarTone.dark ? 0.16 : 0.10)
                        : (root.compact ? Lithic.alpha(GameBarTone.card, Math.max(0.72, root.bgOpacity)) : GameBarTone.card)
                    strokeColor: rRow.speaking ? Lithic.alpha(GameBarTone.jade, 0.72) : GameBarTone.cardStroke
                    strokeWidth: LithicTokens.size.hairline
                }

                Item {
                    anchors.fill: parent
                    anchors.leftMargin: Math.round(8 * root.s)
                    anchors.rightMargin: Math.round(8 * root.s)

                    VoiceFace {
                        id: rowFace
                        anchors.left: parent.left
                        anchors.verticalCenter: parent.verticalCenter
                        participant: rRow.person
                        faceSize: root.rosterAv
                        showBadge: false
                    }

                    Label {
                        anchors.left: rowFace.right
                        anchors.leftMargin: Math.round(9 * root.s)
                        anchors.right: rowRight.left
                        anchors.rightMargin: Math.round(8 * root.s)
                        anchors.verticalCenter: parent.verticalCenter
                        visible: root.showNames
                        text: root.shortName(rRow.person)
                        elide: Text.ElideRight
                        typeRole: "label"
                        font.weight: rRow.speaking ? Font.DemiBold : Font.Normal
                        ink: rRow.speaking ? GameBarTone.ink : GameBarTone.ink2
                    }

                    Row {
                        id: rowRight
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(5 * root.s)

                        CutRect {
                            visible: rRow.speaking
                            anchors.verticalCenter: parent.verticalCenter
                            width: liveLbl.implicitWidth + Math.round(10 * root.s)
                            height: Math.round(18 * root.s)
                            part: "chip"
                            fill: Lithic.alpha(GameBarTone.jade, 0.22)

                            Label {
                                id: liveLbl
                                anchors.centerIn: parent
                                text: I18n.tr("Live")
                                typeRole: "monoSm"
                                font.capitalization: Font.AllUppercase
                                ink: GameBarTone.jade
                            }
                        }

                        Glyph {
                            visible: rRow.muted
                            anchors.verticalCenter: parent.verticalCenter
                            name: "mic_off"
                            size: 14
                            ink: GameBarTone.danger
                        }

                        Glyph {
                            visible: rRow.deafened
                            anchors.verticalCenter: parent.verticalCenter
                            name: "headset_off"
                            size: 14
                            ink: GameBarTone.danger
                        }
                    }
                }
            }
        }
    }

    implicitHeight: {
        if (root.shownCount <= 0)
            return 0;
        if (root.mode === "grid")
            return gridView.implicitHeight;
        if (root.mode === "pills")
            return pillsView.implicitHeight;
        if (root.mode === "strip")
            return stripView.height;
        if (root.mode === "spotlight")
            return spotlightView.implicitHeight;
        return rosterView.implicitHeight;
    }
}
