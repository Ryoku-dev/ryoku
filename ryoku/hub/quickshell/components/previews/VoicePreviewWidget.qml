pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Item {
    required property var host
    id: vw
    property string layoutMode: "grid"
    property bool pinned: true
    property var users: vw.host.activeUsers
    property real avatarPx: vw.host.avSize
    property real maxWidth: 360
    property int maxShown: 8

    readonly property bool vertical: (layoutMode === "grid" || layoutMode === "pills") && vw.host.rawVertical
    readonly property string align: !vertical ? "center" : vw.host.rawAlign
    readonly property bool namesOn: pinned ? vw.host.showNames : true
    readonly property real alpha: pinned ? vw.host.bgOpacity : 1
    readonly property bool controlsOn: pinned ? vw.host.showControls : true
    readonly property int spkIdx: vw.host.activeSpeakerIndex(users)
    readonly property int shownN: Math.min(maxShown, users.length)
    readonly property var activePerson: vw.shownN > 0 ? vw.users[vw.spkIdx] : null
    readonly property bool activeTalking: vw.activePerson !== null && vw.activePerson.speaking === true

    readonly property real nameW: Math.max(56, Math.min(210, vw.host.nameChars * 6))
    readonly property real av: Math.max(24, Math.min(72, vw.avatarPx))

    // mirrored from discordVoice/layout.js since hub cant import it directly
    readonly property real gridGap: vw.pinned ? 9 : 6
    readonly property real gridCell: {
        if (!vw.namesOn)
            return vw.av + 8;
        if (vw.vertical)
            return Math.max(vw.av + vw.nameW + 1, 76);
        return Math.max(vw.av, vw.nameW, 76);
    }

    readonly property real pillAv: Math.max(24, Math.min(44, Math.round(vw.av * 0.66)))
    readonly property real pillH: vw.pillAv + 12
    readonly property real pillWBase: vw.namesOn ? Math.max(132, vw.pillAv + vw.nameW + 46) : (vw.pillAv + 40)

    readonly property real stripAv: Math.max(26, Math.min(46, Math.round(vw.av * 0.7)))
    readonly property real heroAv: Math.min(72, Math.round(vw.av * 1.12))
    readonly property real railAv: Math.max(26, Math.min(40, Math.round(vw.av * 0.62)))
    readonly property real rosterH: Math.max(38, Math.min(54, Math.round(vw.av * 0.72) + 10))
    readonly property real rosterAv: Math.max(24, vw.rosterH - 12)

    readonly property int stripBadgeW: vw.pinned ? 42 : 0
    readonly property int stripCtrlsW: vw.pinned && vw.controlsOn ? 58 : 0
    readonly property int stripSpeakerEstW: vw.namesOn && vw.shownN > 0 ? Math.min(148, vw.nameW + 28) : 0
    readonly property int stripContentW: (vw.shownN > 0 ? vw.shownN * (vw.stripAv + 6) - 6 : 96)
        + (vw.stripSpeakerEstW > 0 ? 8 + vw.stripSpeakerEstW : 0)

    width: {
        const cap = Math.max(220, vw.maxWidth);
        if (vw.layoutMode === "strip" && vw.pinned)
            return Math.min(cap, Math.max(240, vw.stripBadgeW + vw.stripContentW + vw.stripCtrlsW + 22));
        if (vw.layoutMode === "strip")
            return Math.min(cap, Math.max(280, vw.stripContentW + 28));
        if (vw.layoutMode === "pills") {
            const cols = vw.vertical ? 1 : Math.max(1, Math.min(4, vw.shownN,
                Math.floor((cap - 24 + 6) / (vw.pillWBase + 6))));
            const need = cols * vw.pillWBase + Math.max(0, cols - 1) * 6 + 24;
            return Math.min(cap, Math.max(vw.vertical ? 210 : 280, need));
        }
        if (vw.layoutMode === "spotlight")
            return Math.min(cap, Math.max(280, Math.min(420, vw.heroAv + vw.nameW + 152)));
        if (vw.layoutMode === "roster")
            return Math.min(cap, Math.max(270, Math.min(390, Math.round(vw.av * 0.72) + vw.nameW + 150)));
        const cols = vw.vertical ? 1 : Math.max(1, Math.min(8, vw.shownN,
            Math.floor((cap - 24 + vw.gridGap) / (vw.gridCell + vw.gridGap))));
        const need = cols * vw.gridCell + Math.max(0, cols - 1) * vw.gridGap + 24;
        return Math.min(cap, Math.max(vw.vertical ? 220 : 320, need));
    }

    height: vw.layoutMode === "strip" && vw.pinned
        ? Math.max(54, vw.stripAv + 24)
        : bodyCol.implicitHeight + 20

    readonly property real innerW: Math.max(1, vw.width - 20)
    readonly property int gridCols: {
        if (vw.shownN <= 0 || vw.vertical)
            return 1;
        return Math.max(1, Math.min(8, vw.shownN,
            Math.floor((vw.innerW + vw.gridGap) / (vw.gridCell + vw.gridGap))));
    }
    readonly property int pillCols: {
        if (vw.shownN <= 0 || vw.vertical)
            return 1;
        return Math.max(1, Math.min(4, vw.shownN,
            Math.floor((vw.innerW + 6) / (vw.pillWBase + 6))));
    }
    readonly property real pillW: {
        if (vw.vertical)
            return Math.min(vw.innerW, vw.pillWBase);
        return Math.max(Math.min(vw.innerW, vw.pillWBase),
            (vw.innerW - (vw.pillCols - 1) * 6) / vw.pillCols);
    }

    CutRect {
        anchors.fill: parent
        visible: vw.alpha > 0.01
        part: "pane"
        fill: Lithic.alpha(Tone.pane, vw.alpha)
        strokeColor: vw.alpha > 0.08 ? Tone.line : "transparent"
        strokeWidth: vw.alpha > 0.08 ? 1 : 0
    }

    Item {
        visible: vw.layoutMode === "strip" && vw.pinned
        anchors.fill: parent
        anchors.margins: 10
        clip: true

        CutRect {
            id: stBadge
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: 30; height: 30
            part: "card"
            fill: Lithic.jade
            Glyph { anchors.centerIn: parent; name: "headset_mic"; size: 15; ink: Lithic.inkOn(Lithic.jade) }
        }

        Row {
            id: stCtrls
            visible: vw.controlsOn
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: 4

            CutRect {
                width: 24; height: 24; part: "chip"
                fill: vw.host.effectiveMuted ? Lithic.jasper : Lithic.field
                Glyph { anchors.centerIn: parent; name: vw.host.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: vw.host.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
            }
            CutRect {
                width: 24; height: 24; part: "chip"
                fill: vw.host.effectiveDeafened ? Lithic.jasper : Lithic.field
                Glyph { anchors.centerIn: parent; name: vw.host.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: vw.host.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
            }
        }

        Row {
            id: stMainRow
            anchors.left: stBadge.right
            anchors.leftMargin: 8
            anchors.right: stCtrls.visible ? stCtrls.left : parent.right
            anchors.rightMargin: stCtrls.visible ? 8 : 0
            anchors.verticalCenter: parent.verticalCenter
            spacing: 6
            clip: true

            Repeater {
                model: vw.layoutMode === "strip" && vw.pinned ? vw.shownN : 0
                delegate: VoicePreviewFace {
                    required property int index
                    readonly property var p: vw.users[index]
                    person: p
                    sz: vw.stripAv
                    opacity: vw.host.dimQuiet && !talking && vw.shownN > 1 ? vw.host.dimOpacity : 1
                }
            }

            CutRect {
                id: stSpeakerChip
                visible: vw.namesOn && vw.shownN > 0
                readonly property real maxChipW: Math.max(56,
                    stMainRow.width - vw.shownN * (vw.stripAv + 6))
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(stSpeakerChip.maxChipW,
                    Math.ceil(stSpkLbl.implicitWidth + stSpkDot.width + 19))
                height: 24
                part: "chip"
                fill: vw.activeTalking ? Lithic.alpha(Lithic.jade, 0.22) : Lithic.field
                strokeColor: vw.activeTalking ? Lithic.alpha(Lithic.jade, 0.65) : Tone.line
                strokeWidth: 1
                clip: true

                Row {
                    anchors.centerIn: parent
                    spacing: 5
                    Flake {
                        id: stSpkDot
                        anchors.verticalCenter: parent.verticalCenter
                        tone: vw.activeTalking ? "alive" : "idle"
                    }
                    Label {
                        id: stSpkLbl
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth,
                            Math.max(0, stSpeakerChip.width - stSpkDot.width - 19))
                        text: vw.activePerson ? vw.host.trimName(vw.activePerson.nick) : ""
                        typeRole: "caption"
                        lineHeightMode: Text.ProportionalHeight
                        lineHeight: 1.0
                        font.weight: vw.activeTalking ? Font.DemiBold : Font.Normal
                        ink: vw.activeTalking ? Lithic.fg : Lithic.fg2
                        elide: Text.ElideRight
                    }
                }
            }
        }
    }

    Column {
        id: bodyCol
        visible: !(vw.layoutMode === "strip" && vw.pinned)
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 10
        spacing: 8

        CutRect {
            width: parent.width
            height: vw.pinned ? 36 : 46
            part: vw.pinned ? "pane" : "card"
            fill: vw.pinned ? "transparent" : Lithic.mix(Tone.card, Lithic.jade, Lithic.dark ? 0.12 : 0.08)
            strokeColor: vw.pinned ? "transparent" : Lithic.alpha(Lithic.jade, 0.55)
            strokeWidth: vw.pinned ? 0 : 1

            Item {
                anchors.fill: parent
                anchors.margins: vw.pinned ? 0 : 7

                CutRect {
                    id: hdIcon
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: vw.pinned ? 32 : 30
                    height: width
                    part: "card"
                    fill: Lithic.jade
                    Glyph { anchors.centerIn: parent; name: "headset_mic"; size: 15; ink: Lithic.inkOn(Lithic.jade) }
                }

                Column {
                    anchors.left: hdIcon.right
                    anchors.leftMargin: 8
                    anchors.right: vw.pinned ? (hdBtns.visible ? hdBtns.left : parent.right) : hdCountChip.left
                    anchors.rightMargin: 6
                    anchors.verticalCenter: parent.verticalCenter
                    Label {
                        width: parent.width
                        text: vw.host.channelName
                        typeRole: "label"
                        font.weight: Font.DemiBold
                        elide: Text.ElideRight
                        ink: Lithic.fg
                    }
                    Label {
                        width: parent.width
                        text: vw.users.length === 1 ? I18n.tr("1 participant")
                            : I18n.tr("%1 participants").arg(vw.users.length)
                        typeRole: "caption"
                        inkRole: "fg2"
                        elide: Text.ElideRight
                    }
                }

                Row {
                    id: hdBtns
                    visible: vw.pinned && vw.controlsOn
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 4
                    CutRect {
                        width: 24; height: 24; part: "chip"
                        fill: vw.host.effectiveMuted ? Lithic.jasper : Lithic.field
                        Glyph { anchors.centerIn: parent; name: vw.host.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: vw.host.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                    }
                    CutRect {
                        width: 24; height: 24; part: "chip"
                        fill: vw.host.effectiveDeafened ? Lithic.jasper : Lithic.field
                        Glyph { anchors.centerIn: parent; name: vw.host.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: vw.host.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                    }
                }

                CutRect {
                    id: hdCountChip
                    visible: !vw.pinned
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    width: hdCountRow.implicitWidth + 12
                    height: 22
                    part: "chip"
                    fill: Lithic.alpha(Lithic.jade, 0.18)

                    Row {
                        id: hdCountRow
                        anchors.centerIn: parent
                        spacing: 5
                        Flake { anchors.verticalCenter: parent.verticalCenter; tone: "alive" }
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: String(vw.users.length)
                            typeRole: "monoSm"
                            ink: Lithic.jade
                            numeric: true
                        }
                    }
                }
            }
        }

        Grid {
            visible: vw.layoutMode === "grid" && vw.shownN > 0
            x: vw.align === "left" ? 0
                : (vw.align === "right" ? Math.max(0, parent.width - implicitWidth)
                : Math.max(0, Math.round((parent.width - implicitWidth) / 2)))
            columns: vw.gridCols
            rowSpacing: vw.gridGap
            columnSpacing: vw.gridGap

            Repeater {
                model: vw.layoutMode === "grid" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    readonly property bool sideName: vw.vertical && vw.namesOn
                    readonly property bool nameLeft: sideName && vw.align === "right"
                    width: vw.gridCell
                    height: sideName ? vw.av : vw.av + (vw.namesOn ? 17 : 0)
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    VoicePreviewFace {
                        id: gf
                        x: sideName ? (nameLeft ? parent.width - width : 0) : Math.round((parent.width - width) / 2)
                        person: p; sz: vw.av
                    }
                    Label {
                        visible: vw.namesOn
                        x: sideName ? (nameLeft ? 0 : gf.width + 6) : 0
                        y: sideName ? Math.round((vw.av - implicitHeight) / 2) : gf.height + 2
                        width: sideName ? Math.max(0, parent.width - gf.width - 6) : parent.width
                        text: vw.host.trimName(p.nick)
                        elide: Text.ElideRight
                        typeRole: "caption"
                        font.weight: p.speaking ? Font.DemiBold : Font.Normal
                        ink: p.speaking ? Lithic.fg : Lithic.fg2
                        horizontalAlignment: sideName
                            ? (nameLeft ? Text.AlignRight : Text.AlignLeft) : Text.AlignHCenter
                    }
                }
            }
        }

        // no speaking bar/dot here on purpose, leave them out
        Grid {
            visible: vw.layoutMode === "pills" && vw.shownN > 0
            x: vw.vertical && vw.align === "right" ? Math.max(0, parent.width - implicitWidth)
                : (vw.vertical && vw.align === "center" ? Math.max(0, Math.round((parent.width - implicitWidth) / 2)) : 0)
            columns: vw.pillCols
            spacing: 6

            Repeater {
                model: vw.layoutMode === "pills" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    readonly property bool rightAl: vw.vertical && vw.align === "right"
                    width: vw.pillW
                    height: vw.pillH
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    CutRect {
                        anchors.fill: parent
                        part: "chip"
                        fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, Lithic.dark ? 0.22 : 0.14) : Tone.card
                        strokeColor: p.speaking ? Lithic.jade : Tone.line
                        strokeWidth: p.speaking ? 1.5 : 1
                    }
                    VoicePreviewFace {
                        id: pf
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? parent.width - width - 10 : 10
                        person: p; sz: vw.pillAv
                        showRing: false; showBadge: false
                    }
                    Label {
                        visible: vw.namesOn
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? 28 : pf.x + pf.width + 8
                        width: Math.max(0, parent.width - pf.width - 46)
                        text: vw.host.trimName(p.nick)
                        elide: Text.ElideRight
                        typeRole: "caption"
                        font.weight: p.speaking ? Font.Bold : Font.Medium
                        ink: p.speaking ? Lithic.fg : Lithic.fg2
                        horizontalAlignment: rightAl ? Text.AlignRight : Text.AlignLeft
                    }
                    Glyph {
                        visible: p.mute || p.deaf
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? 8 : parent.width - 20
                        name: p.deaf ? "headset_off" : "mic_off"
                        size: 13; ink: Lithic.jasper
                    }
                }
            }
        }

        Flow {
            visible: vw.layoutMode === "strip" && !vw.pinned && vw.shownN > 0
            width: parent.width
            spacing: 6

            Repeater {
                model: vw.layoutMode === "strip" && !vw.pinned ? vw.shownN : 0
                delegate: VoicePreviewFace {
                    required property int index
                    readonly property var p: vw.users[index]
                    person: p; sz: vw.stripAv
                    opacity: vw.host.dimQuiet && !talking && vw.shownN > 1 ? vw.host.dimOpacity : 1
                }
            }

            CutRect {
                id: openStripChip
                visible: vw.namesOn && vw.shownN > 0
                height: 24
                width: Math.min(vw.innerW, Math.ceil(openStripLbl.implicitWidth + openStripDot.width + 19))
                part: "chip"
                fill: vw.activeTalking ? Lithic.alpha(Lithic.jade, 0.22) : Lithic.field
                strokeColor: vw.activeTalking ? Lithic.alpha(Lithic.jade, 0.65) : Tone.line
                strokeWidth: 1
                clip: true

                Row {
                    anchors.centerIn: parent
                    spacing: 5
                    Flake {
                        id: openStripDot
                        anchors.verticalCenter: parent.verticalCenter
                        tone: vw.activeTalking ? "alive" : "idle"
                    }
                    Label {
                        id: openStripLbl
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, Math.max(0, openStripChip.width - openStripDot.width - 19))
                        text: vw.activePerson ? vw.host.trimName(vw.activePerson.nick) : ""
                        typeRole: "caption"
                        font.weight: vw.activeTalking ? Font.DemiBold : Font.Normal
                        ink: vw.activeTalking ? Lithic.fg : Lithic.fg2
                        elide: Text.ElideRight
                    }
                }
            }
        }

        Column {
            visible: vw.layoutMode === "spotlight" && vw.shownN > 0
            width: parent.width
            spacing: 8

            CutRect {
                id: spotHero
                readonly property var hero: vw.activePerson
                readonly property bool speaking: hero !== null && hero.speaking === true
                readonly property bool muted: hero !== null && hero.mute === true
                readonly property bool deafened: hero !== null && hero.deaf === true
                width: parent.width
                height: Math.max(64, vw.heroAv + 16)
                part: "card"
                fill: spotHero.speaking ? Lithic.mix(Tone.card, Lithic.jade, Lithic.dark ? 0.18 : 0.10) : Tone.card
                strokeColor: spotHero.speaking ? Lithic.jade : Tone.line
                strokeWidth: spotHero.speaking ? 1.5 : 1

                Item {
                    anchors.fill: parent
                    anchors.margins: 8

                    VoicePreviewFace {
                        id: spotHeroFace
                        anchors.left: parent.left
                        anchors.verticalCenter: parent.verticalCenter
                        person: spotHero.hero
                        sz: vw.heroAv
                    }

                    Column {
                        anchors.left: spotHeroFace.right
                        anchors.leftMargin: 10
                        anchors.right: spotHeroStatus.visible ? spotHeroStatus.left : parent.right
                        anchors.rightMargin: 8
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 2

                        Label {
                            visible: vw.namesOn
                            width: parent.width
                            text: spotHero.hero ? vw.host.trimName(spotHero.hero.nick) : ""
                            elide: Text.ElideRight
                            typeRole: "row"
                            font.weight: Font.Bold
                            ink: Lithic.fg
                        }
                        Row {
                            spacing: 5
                            Flake {
                                anchors.verticalCenter: parent.verticalCenter
                                tone: spotHero.speaking ? "alive"
                                    : (spotHero.muted || spotHero.deafened ? "failed" : "idle")
                            }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                text: spotHero.speaking ? I18n.tr("Speaking")
                                    : (spotHero.deafened ? I18n.tr("Deafened")
                                    : (spotHero.muted ? I18n.tr("Muted") : I18n.tr("Listening")))
                                typeRole: "caption"
                                ink: spotHero.speaking ? Lithic.jade : Lithic.fg3
                            }
                        }
                    }

                    CutRect {
                        id: spotHeroStatus
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        visible: spotHero.speaking || spotHero.muted || spotHero.deafened
                        width: 26
                        height: width
                        part: "chip"
                        fill: spotHero.muted || spotHero.deafened
                            ? Lithic.jasper : Lithic.alpha(Lithic.jade, 0.22)

                        Glyph {
                            anchors.centerIn: parent
                            name: spotHero.deafened ? "headset_off"
                                : (spotHero.muted ? "mic_off" : "graphic_eq")
                            size: 14
                            ink: spotHero.muted || spotHero.deafened ? Lithic.inkOn(Lithic.jasper) : Lithic.jade
                        }
                    }
                }
            }

            Flow {
                visible: vw.shownN > 1
                width: parent.width
                spacing: 6
                Repeater {
                    model: vw.layoutMode === "spotlight" ? vw.shownN : 0
                    delegate: Column {
                        required property int index
                        readonly property var p: vw.users[index]
                        visible: index !== vw.spkIdx
                        width: visible ? Math.max(vw.railAv, vw.namesOn ? 64 : vw.railAv) : 0
                        spacing: 2
                        opacity: vw.host.dimQuiet && !p.speaking ? vw.host.dimOpacity : 1
                        VoicePreviewFace { anchors.horizontalCenter: parent.horizontalCenter; person: p; sz: vw.railAv }
                        Label {
                            visible: vw.namesOn
                            width: parent.width
                            text: vw.host.trimName(p.nick)
                            elide: Text.ElideRight
                            horizontalAlignment: Text.AlignHCenter
                            typeRole: "monoSm"
                            inkRole: "fg3"
                        }
                    }
                }
            }
        }

        Column {
            visible: vw.layoutMode === "roster" && vw.shownN > 0
            width: parent.width
            spacing: 5

            Repeater {
                model: vw.layoutMode === "roster" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    width: parent.width
                    height: vw.rosterH
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    CutRect {
                        anchors.fill: parent
                        part: "card"
                        fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, Lithic.dark ? 0.16 : 0.10) : Tone.card
                        strokeColor: p.speaking ? Lithic.alpha(Lithic.jade, 0.72) : Tone.line
                        strokeWidth: 1
                    }
                    Item {
                        anchors.fill: parent
                        anchors.leftMargin: 8
                        anchors.rightMargin: 8

                        VoicePreviewFace {
                            id: rf
                            anchors.left: parent.left
                            anchors.verticalCenter: parent.verticalCenter
                            person: p; sz: vw.rosterAv; showBadge: false
                        }
                        Label {
                            visible: vw.namesOn
                            anchors.left: rf.right; anchors.leftMargin: 9
                            anchors.right: rt.left; anchors.rightMargin: 8
                            anchors.verticalCenter: parent.verticalCenter
                            text: vw.host.trimName(p.nick)
                            elide: Text.ElideRight
                            typeRole: "label"
                            font.weight: p.speaking ? Font.DemiBold : Font.Normal
                            ink: p.speaking ? Lithic.fg : Lithic.fg2
                        }
                        Row {
                            id: rt
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 5
                            CutRect {
                                visible: p.speaking
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.ceil(rLiveLbl.implicitWidth + 14)
                                height: Math.max(20, Math.ceil(rLiveLbl.implicitHeight + 6))
                                cut: LithicTokens.cut.token
                                fill: Lithic.alpha(Lithic.jade, 0.22)
                                Label {
                                    id: rLiveLbl
                                    anchors.centerIn: parent
                                    text: I18n.tr("Live")
                                    typeRole: "monoSm"
                                    lineHeightMode: Text.ProportionalHeight
                                    lineHeight: 1.0
                                    font.capitalization: Font.AllUppercase
                                    ink: Lithic.jade
                                }
                            }
                            Glyph { visible: p.mute; anchors.verticalCenter: parent.verticalCenter; name: "mic_off"; size: 14; ink: Lithic.jasper }
                            Glyph { visible: p.deaf; anchors.verticalCenter: parent.verticalCenter; name: "headset_off"; size: 14; ink: Lithic.jasper }
                        }
                    }
                }
            }
        }

        CutRect {
            visible: !vw.pinned
            width: parent.width
            height: 36
            part: "card"
            fill: Tone.card
            strokeColor: Tone.line
            strokeWidth: 1

            Item {
                anchors.fill: parent
                anchors.leftMargin: 6
                anchors.rightMargin: 10

                Row {
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6

                    CutRect {
                        width: 24; height: 24; part: "chip"
                        fill: vw.host.effectiveMuted ? Lithic.jasper : Lithic.field
                        Glyph {
                            anchors.centerIn: parent
                            name: vw.host.effectiveMuted ? "mic_off" : "mic"
                            size: 13
                            ink: vw.host.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2
                        }
                    }
                    CutRect {
                        width: 24; height: 24; part: "chip"
                        fill: vw.host.effectiveDeafened ? Lithic.jasper : Lithic.field
                        Glyph {
                            anchors.centerIn: parent
                            name: vw.host.effectiveDeafened ? "headset_off" : "headphones"
                            size: 13
                            ink: vw.host.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2
                        }
                    }
                }

                Claim {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    tone: vw.host.effectiveDeafened || vw.host.effectiveMuted ? "failed" : "alive"
                    text: vw.host.effectiveDeafened ? I18n.tr("Deafened")
                        : (vw.host.effectiveMuted ? I18n.tr("Muted") : I18n.tr("Mic live"))
                }
            }
        }
    }
}
