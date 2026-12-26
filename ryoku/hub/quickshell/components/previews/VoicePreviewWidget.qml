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
    property int maxShown: 4

    readonly property bool vertical: (layoutMode === "grid" || layoutMode === "pills") && vw.host.rawVertical
    readonly property string align: !vertical ? "center" : vw.host.rawAlign
    readonly property bool namesOn: pinned ? vw.host.showNames : true
    readonly property real alpha: pinned ? vw.host.bgOpacity : 1
    readonly property bool controlsOn: pinned ? vw.host.showControls : true
    readonly property int spkIdx: vw.host.activeSpeakerIndex(users)
    readonly property int shownN: Math.min(maxShown, users.length)

    width: Math.min(maxWidth,
        layoutMode === "strip" ? 410
        : (vertical && (layoutMode === "grid" || layoutMode === "pills") ? 236 : 344))
    height: layoutMode === "strip" && pinned
        ? Math.max(52, Math.round(avatarPx * 0.78) + 22)
        : bodyCol.implicitHeight + 20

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

        CutRect {
            id: stBadge
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: 28; height: 28
            part: "card"
            fill: Lithic.jade
            Glyph { anchors.centerIn: parent; name: "headset_mic"; size: 15; ink: Lithic.inkOn(Lithic.jade) }
        }

        Row {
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
                    sz: Math.max(24, Math.round(vw.avatarPx * 0.76))
                    opacity: vw.host.dimQuiet && !talking && vw.shownN > 1 ? vw.host.dimOpacity : 1
                }
            }

            CutRect {
                visible: vw.namesOn && vw.shownN > 0
                anchors.verticalCenter: parent.verticalCenter
                width: stSpkRow.implicitWidth + 18
                height: 28
                part: "chip"
                fill: Lithic.alpha(Lithic.jade, 0.2)
                strokeColor: Lithic.alpha(Lithic.jade, 0.6)
                strokeWidth: 1

                Row {
                    id: stSpkRow
                    anchors.centerIn: parent
                    spacing: 4
                    Flake { anchors.verticalCenter: parent.verticalCenter; tone: "alive" }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: vw.shownN > 0 ? vw.host.trimName(vw.users[vw.spkIdx].nick) : ""
                        typeRole: "caption"
                        lineHeightMode: Text.ProportionalHeight
                        lineHeight: 1.0
                        font.weight: Font.DemiBold
                        ink: Lithic.fg
                    }
                }
            }
        }

        Row {
            id: stCtrls
            visible: vw.controlsOn
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: 4

            CutRect {
                width: 22; height: 22; part: "chip"
                fill: vw.host.effectiveMuted ? Lithic.jasper : Lithic.field
                Glyph { anchors.centerIn: parent; name: vw.host.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: vw.host.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
            }
            CutRect {
                width: 22; height: 22; part: "chip"
                fill: vw.host.effectiveDeafened ? Lithic.jasper : Lithic.field
                Glyph { anchors.centerIn: parent; name: vw.host.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: vw.host.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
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

        Item {
            width: parent.width
            height: 30

            CutRect {
                id: hdIcon
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: 28; height: 28
                part: "card"
                fill: Lithic.jade
                Glyph { anchors.centerIn: parent; name: "headset_mic"; size: 15; ink: Lithic.inkOn(Lithic.jade) }
            }

            Column {
                anchors.left: hdIcon.right
                anchors.leftMargin: 8
                anchors.right: hdBtns.visible ? hdBtns.left : parent.right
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
                    text: I18n.tr("%1 participants").arg(vw.users.length)
                    typeRole: "caption"
                    inkRole: "fg2"
                }
            }

            Row {
                id: hdBtns
                visible: vw.controlsOn
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: 4
                CutRect {
                    width: 22; height: 22; part: "chip"
                    fill: vw.host.effectiveMuted ? Lithic.jasper : Lithic.field
                    Glyph { anchors.centerIn: parent; name: vw.host.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: vw.host.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                }
                CutRect {
                    width: 22; height: 22; part: "chip"
                    fill: vw.host.effectiveDeafened ? Lithic.jasper : Lithic.field
                    Glyph { anchors.centerIn: parent; name: vw.host.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: vw.host.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                }
            }
        }

        Grid {
            visible: vw.layoutMode === "grid"
            x: vw.align === "left" ? 0
                : (vw.align === "right" ? Math.max(0, parent.width - implicitWidth)
                : Math.max(0, Math.round((parent.width - implicitWidth) / 2)))
            columns: vw.vertical ? 1 : Math.max(1, vw.shownN)
            spacing: 8

            Repeater {
                model: vw.layoutMode === "grid" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    readonly property bool sideName: vw.vertical && vw.namesOn
                    readonly property bool nameLeft: sideName && vw.align === "right"
                    width: sideName ? vw.avatarPx + 96 : Math.max(vw.avatarPx + 12, 72)
                    height: sideName ? vw.avatarPx : vw.avatarPx + (vw.namesOn ? 16 : 0)
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    VoicePreviewFace {
                        id: gf
                        x: sideName ? (nameLeft ? parent.width - width : 0) : Math.round((parent.width - width) / 2)
                        person: p; sz: vw.avatarPx
                    }
                    Label {
                        visible: vw.namesOn
                        x: sideName ? (nameLeft ? 0 : gf.width + 6) : 0
                        y: sideName ? Math.round((vw.avatarPx - implicitHeight) / 2) : gf.height + 2
                        width: sideName ? parent.width - gf.width - 6 : parent.width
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

        Grid {
            visible: vw.layoutMode === "pills"
            width: parent.width
            columns: vw.vertical ? 1 : Math.min(2, Math.max(1, vw.shownN))
            spacing: 6

            Repeater {
                model: vw.layoutMode === "pills" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    readonly property bool rightAl: vw.vertical && vw.align === "right"
                    width: (parent.width - (parent.columns - 1) * 6) / parent.columns
                    height: Math.max(30, Math.round(vw.avatarPx * 0.72) + 10)
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    CutRect {
                        anchors.fill: parent
                        part: "chip"
                        fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, 0.18) : Tone.card
                        strokeColor: p.speaking ? Lithic.jade : Tone.line
                        strokeWidth: 1
                    }
                    VoicePreviewFace {
                        id: pf
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? parent.width - width - 10 : 10
                        person: p; sz: Math.max(24, Math.round(vw.avatarPx * 0.72))
                        showRing: false; showBadge: false
                    }
                    Label {
                        visible: vw.namesOn
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? 24 : pf.x + pf.width + 7
                        width: Math.max(0, parent.width - pf.width - 42)
                        text: vw.host.trimName(p.nick)
                        elide: Text.ElideRight
                        typeRole: "caption"
                        font.weight: p.speaking ? Font.Bold : Font.Normal
                        ink: p.speaking ? Lithic.fg : Lithic.fg2
                        horizontalAlignment: rightAl ? Text.AlignRight : Text.AlignLeft
                    }
                    Glyph {
                        visible: p.mute || p.deaf
                        anchors.verticalCenter: parent.verticalCenter
                        x: rightAl ? 7 : parent.width - 20
                        name: p.deaf ? "headset_off" : "mic_off"
                        size: 12; ink: Lithic.jasper
                    }
                }
            }
        }

        Row {
            visible: vw.layoutMode === "strip" && !vw.pinned
            spacing: 6
            Repeater {
                model: vw.layoutMode === "strip" && !vw.pinned ? vw.shownN : 0
                delegate: VoicePreviewFace {
                    required property int index
                    readonly property var p: vw.users[index]
                    person: p; sz: Math.max(26, Math.round(vw.avatarPx * 0.78))
                    opacity: vw.host.dimQuiet && !talking && vw.shownN > 1 ? vw.host.dimOpacity : 1
                }
            }
        }

        Column {
            visible: vw.layoutMode === "spotlight" && vw.shownN > 0
            width: parent.width
            spacing: 6

            CutRect {
                id: spotHero
                readonly property var hero: vw.shownN > 0 ? vw.users[vw.spkIdx] : null
                width: parent.width
                height: Math.max(58, Math.round(vw.avatarPx * 1.04) + 16)
                part: "card"
                fill: hero && hero.speaking ? Lithic.mix(Tone.card, Lithic.jade, 0.16) : Tone.card
                strokeColor: hero && hero.speaking ? Lithic.jade : Tone.line
                strokeWidth: 1

                Row {
                    anchors.fill: parent
                    anchors.margins: 8
                    spacing: 10
                    VoicePreviewFace {
                        anchors.verticalCenter: parent.verticalCenter
                        person: spotHero.hero
                        sz: Math.round(vw.avatarPx * 0.94)
                    }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 2
                        Label {
                            text: spotHero.hero ? vw.host.trimName(spotHero.hero.nick) : ""
                            typeRole: "label"; font.weight: Font.Bold; ink: Lithic.fg
                        }
                        Row {
                            spacing: 4
                            Flake { anchors.verticalCenter: parent.verticalCenter; tone: spotHero.hero && spotHero.hero.speaking ? "alive" : "idle" }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                text: spotHero.hero && spotHero.hero.speaking ? I18n.tr("Speaking") : I18n.tr("Listening")
                                typeRole: "caption"
                                ink: spotHero.hero && spotHero.hero.speaking ? Lithic.jade : Lithic.fg3
                            }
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
                        width: visible ? Math.max(32, vw.namesOn ? 64 : 32) : 0
                        spacing: 2
                        opacity: vw.host.dimQuiet && !p.speaking ? vw.host.dimOpacity : 1
                        VoicePreviewFace { anchors.horizontalCenter: parent.horizontalCenter; person: p; sz: 28 }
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
            visible: vw.layoutMode === "roster"
            width: parent.width
            spacing: 4

            Repeater {
                model: vw.layoutMode === "roster" ? vw.shownN : 0
                delegate: Item {
                    required property int index
                    readonly property var p: vw.users[index]
                    width: parent.width
                    height: 38
                    opacity: vw.host.dimQuiet && !p.speaking && vw.shownN > 1 ? vw.host.dimOpacity : 1

                    CutRect {
                        anchors.fill: parent
                        part: "card"
                        fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, 0.15) : Tone.card
                        strokeColor: p.speaking ? Lithic.alpha(Lithic.jade, 0.7) : Tone.line
                        strokeWidth: 1
                    }
                    VoicePreviewFace {
                        id: rf
                        anchors.left: parent.left; anchors.leftMargin: 6
                        anchors.verticalCenter: parent.verticalCenter
                        person: p; sz: 28; showBadge: false
                    }
                    Label {
                        visible: vw.namesOn
                        anchors.left: rf.right; anchors.leftMargin: 8
                        anchors.right: rt.left; anchors.rightMargin: 6
                        anchors.verticalCenter: parent.verticalCenter
                        text: vw.host.trimName(p.nick)
                        elide: Text.ElideRight
                        typeRole: "caption"
                        font.weight: p.speaking ? Font.DemiBold : Font.Normal
                        ink: p.speaking ? Lithic.fg : Lithic.fg2
                    }
                    Row {
                        id: rt
                        anchors.right: parent.right; anchors.rightMargin: 8
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 4
                        Flake {
                            visible: p.speaking
                            anchors.verticalCenter: parent.verticalCenter
                            tone: "alive"
                        }
                        Glyph { visible: p.mute; name: "mic_off"; size: 12; ink: Lithic.jasper }
                        Glyph { visible: p.deaf; name: "headset_off"; size: 12; ink: Lithic.jasper }
                    }
                }
            }
        }
    }
}

