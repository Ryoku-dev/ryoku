pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Widgets
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// reads the bridge's runtime snapshot so real call state + cached avatars show up in hub
Column {
    id: root

    width: parent ? parent.width : 540
    spacing: 12

    function val(key, fallback) {
        Changes.revision;
        var v = Changes.value({ store: "settings", key: "gamebar." + key, fallback: fallback });
        return v === undefined || v === null ? fallback : v;
    }

    function pickLayout(id) {
        Changes.set({ store: "settings", key: "gamebar.voiceLayout", fallback: "grid" }, id,
            I18n.tr("Game bar voice layout"));
    }

    property var liveState: null
    readonly property string liveStatePath: {
        var rt = Quickshell.env("XDG_RUNTIME_DIR") || "";
        return rt.length > 0 ? rt + "/ryoku-discord-voice-state.json" : "";
    }

    FileView {
        id: stateFile
        path: root.liveStatePath
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            try {
                var parsed = JSON.parse(text());
                root.liveState = parsed && typeof parsed === "object" ? parsed : null;
            } catch (e) {
                root.liveState = null;
            }
        }
        onLoadFailed: root.liveState = null
    }

    readonly property bool hasLiveCall: root.liveState !== null
        && root.liveState.inVoice === true
        && Array.isArray(root.liveState.users)
        && root.liveState.users.length > 0

    readonly property bool enabled: root.val("enabled", true) === true
    readonly property string voiceLayout: String(root.val("voiceLayout", "grid") || "grid")
    readonly property int maxPeople: Math.max(1, Math.min(8, Number(root.val("voiceAvatars", 8))))
    readonly property bool rawVertical: root.val("voiceVertical", false) === true
    readonly property string rawAlign: root.val("voiceAlign", "left") === "right" ? "right" : "left"
    readonly property int nameChars: Math.max(4, Math.min(32, Number(root.val("voiceNameChars", 12))))
    readonly property bool dimQuiet: root.val("voiceDim", true) === true
    readonly property real dimOpacity: Math.max(0.2, Math.min(1, Number(root.val("voiceDimOpacity", 0.5))))
    readonly property bool showNames: root.val("voiceNames", true) === true
    readonly property real rawAvatar: Math.max(32, Math.min(72, Number(root.val("voiceAvatarSize", 52))))
    readonly property real avSize: Math.round(26 + (root.rawAvatar - 32) * 0.52)
    readonly property real bgOpacity: Math.max(0, Math.min(1, Number(root.val("voiceBgOpacity", 0.72))))
    readonly property bool showControls: root.val("voiceControls", true) === true

    property bool previewPinned: true
    property int speakerIdx: 0
    property bool selfMuted: false
    property bool selfDeafened: false

    readonly property var fallbackRoster: [
        { id: "1", nick: "neur0map", tag: "A", hue: Lithic.jade, avatar_file: "", mute: false, deaf: false, speaking: false },
        { id: "2", nick: "aethctl", tag: "M", hue: Lithic.lapis, avatar_file: "", mute: false, deaf: false, speaking: false },
        { id: "3", nick: "dodo986", tag: "K", hue: Lithic.gold, avatar_file: "", mute: true, deaf: false, speaking: false },
        { id: "4", nick: "fywth", tag: "S", hue: Lithic.terracotta, avatar_file: "", mute: true, deaf: true, speaking: false }
    ]

    readonly property var activeUsers: {
        if (root.hasLiveCall) {
            var hues = [Lithic.jade, Lithic.lapis, Lithic.gold, Lithic.terracotta];
            var out = [];
            var src = root.liveState.users;
            var lim = Math.min(root.maxPeople, src.length);
            for (var i = 0; i < lim; i++) {
                var u = src[i];
                var nm = String(u.nick || u.username || "?");
                out.push({
                    id: String(u.id || i),
                    nick: nm,
                    tag: nm.charAt(0).toUpperCase(),
                    hue: hues[i % hues.length],
                    avatar_file: String(u.avatar_file || ""),
                    mute: u.mute === true,
                    deaf: u.deaf === true,
                    speaking: u.speaking === true
                });
            }
            return out;
        }
        var count = Math.min(root.maxPeople, root.fallbackRoster.length);
        var list = [];
        for (var j = 0; j < count; j++) {
            var f = root.fallbackRoster[j];
            list.push({
                id: f.id,
                nick: f.nick,
                tag: f.tag,
                hue: f.hue,
                avatar_file: "",
                mute: f.mute,
                deaf: f.deaf,
                speaking: j === (root.speakerIdx % count)
            });
        }
        return list;
    }

    readonly property string channelName: root.hasLiveCall && root.liveState.channel && root.liveState.channel.name
        ? String(root.liveState.channel.name) : I18n.tr("Squad comms")
    readonly property bool effectiveMuted: root.hasLiveCall ? root.liveState.mute === true : root.selfMuted
    readonly property bool effectiveDeafened: root.hasLiveCall ? root.liveState.deaf === true : root.selfDeafened

    readonly property var layoutCards: [
        { id: "grid", name: I18n.tr("Grid"), note: I18n.tr("Avatar tiles") },
        { id: "pills", name: I18n.tr("Pills"), note: I18n.tr("Speaker chips") },
        { id: "strip", name: I18n.tr("Strip"), note: I18n.tr("Slim bar") },
        { id: "spotlight", name: I18n.tr("Spotlight"), note: I18n.tr("Active hero") },
        { id: "roster", name: I18n.tr("Roster"), note: I18n.tr("Squad list") }
    ]

    function trimName(full) {
        var s = String(full || "");
        if (s.length <= root.nameChars)
            return s;
        return s.slice(0, root.nameChars) + "...";
    }

    function activeSpeakerIndex(users) {
        for (var i = 0; i < users.length; i++)
            if (users[i].speaking)
                return i;
        return 0;
    }

    component LiveFace: Item {
        id: face
        property var person: null
        property real sz: 34
        property bool showRing: true
        property bool showBadge: true

        readonly property bool talking: person ? person.speaking === true : false
        readonly property bool muted: person ? person.mute === true : false
        readonly property bool deafened: person ? person.deaf === true : false
        readonly property string fileUrl: person ? String(person.avatar_file || "") : ""
        readonly property var _style: Lithic.styleOf(face)
        readonly property real clipR: _style.shape === "round"
            ? Lithic.cornerRadius(LithicTokens.cut.small, width, height, _style.id) : 0

        width: sz
        height: sz

        CutRect {
            anchors.fill: parent
            anchors.margins: -2
            visible: face.showRing && face.talking
            fill: "transparent"
            strokeColor: Lithic.jade
            strokeWidth: 2
            cut: LithicTokens.cut.small + 2
        }

        CutRect {
            anchors.fill: parent
            cut: LithicTokens.cut.small
            fill: Lithic.mix(face.person ? face.person.hue : Lithic.lapis, Tone.pane, Lithic.dark ? 0.35 : 0.25)
            strokeColor: Lithic.alpha(face.person ? face.person.hue : Lithic.lapis, 0.55)
            strokeWidth: 1

            Label {
                visible: faceImg.status !== Image.Ready
                anchors.centerIn: parent
                text: face.person ? face.person.tag : "?"
                typeRole: "caption"
                font.pixelSize: Math.max(7, Math.round(face.sz * 0.25))
                lineHeightMode: Text.ProportionalHeight
                lineHeight: 0.9
                font.weight: Font.Bold
                ink: Lithic.inkOn(parent.fill)
            }
        }

        ClippingRectangle {
            anchors.fill: parent
            visible: faceImg.status === Image.Ready
            color: "transparent"
            radius: face.clipR

            Image {
                id: faceImg
                anchors.fill: parent
                source: face.fileUrl
                sourceSize.width: 128
                sourceSize.height: 128
                asynchronous: true
                cache: true
                smooth: true
                fillMode: Image.PreserveAspectCrop
            }
        }

        CutRect {
            visible: face.showBadge && (face.muted || face.deafened)
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            width: Math.max(12, Math.round(face.sz * 0.36))
            height: width
            cut: LithicTokens.cut.token
            fill: Lithic.jasper

            Glyph {
                anchors.centerIn: parent
                name: face.deafened ? "headset_off" : "mic_off"
                size: 9
                ink: Lithic.inkOn(Lithic.jasper)
            }
        }
    }

    component LiveVoiceWidget: Item {
        id: vw
        property string layoutMode: "grid"
        property bool pinned: true
        property var users: root.activeUsers
        property real avatarPx: root.avSize
        property real maxWidth: 360
        property int maxShown: 4

        readonly property bool vertical: (layoutMode === "grid" || layoutMode === "pills") && root.rawVertical
        readonly property string align: !vertical ? "center" : root.rawAlign
        readonly property bool namesOn: pinned ? root.showNames : true
        readonly property real alpha: pinned ? root.bgOpacity : 1
        readonly property bool controlsOn: pinned ? root.showControls : true
        readonly property int spkIdx: root.activeSpeakerIndex(users)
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
                    delegate: LiveFace {
                        required property int index
                        readonly property var p: vw.users[index]
                        person: p
                        sz: Math.max(24, Math.round(vw.avatarPx * 0.76))
                        opacity: root.dimQuiet && !talking && vw.shownN > 1 ? root.dimOpacity : 1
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
                            text: vw.shownN > 0 ? root.trimName(vw.users[vw.spkIdx].nick) : ""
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
                    fill: root.effectiveMuted ? Lithic.jasper : Lithic.field
                    Glyph { anchors.centerIn: parent; name: root.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: root.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                }
                CutRect {
                    width: 22; height: 22; part: "chip"
                    fill: root.effectiveDeafened ? Lithic.jasper : Lithic.field
                    Glyph { anchors.centerIn: parent; name: root.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: root.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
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
                        text: root.channelName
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
                        fill: root.effectiveMuted ? Lithic.jasper : Lithic.field
                        Glyph { anchors.centerIn: parent; name: root.effectiveMuted ? "mic_off" : "mic"; size: 12; ink: root.effectiveMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
                    }
                    CutRect {
                        width: 22; height: 22; part: "chip"
                        fill: root.effectiveDeafened ? Lithic.jasper : Lithic.field
                        Glyph { anchors.centerIn: parent; name: root.effectiveDeafened ? "headset_off" : "headphones"; size: 12; ink: root.effectiveDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2 }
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
                        opacity: root.dimQuiet && !p.speaking && vw.shownN > 1 ? root.dimOpacity : 1

                        LiveFace {
                            id: gf
                            x: sideName ? (nameLeft ? parent.width - width : 0) : Math.round((parent.width - width) / 2)
                            person: p; sz: vw.avatarPx
                        }
                        Label {
                            visible: vw.namesOn
                            x: sideName ? (nameLeft ? 0 : gf.width + 6) : 0
                            y: sideName ? Math.round((vw.avatarPx - implicitHeight) / 2) : gf.height + 2
                            width: sideName ? parent.width - gf.width - 6 : parent.width
                            text: root.trimName(p.nick)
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
                        opacity: root.dimQuiet && !p.speaking && vw.shownN > 1 ? root.dimOpacity : 1

                        CutRect {
                            anchors.fill: parent
                            part: "chip"
                            fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, 0.18) : Tone.card
                            strokeColor: p.speaking ? Lithic.jade : Tone.line
                            strokeWidth: 1
                        }
                        Rectangle {
                            visible: p.speaking
                            width: 3; height: parent.height - 10
                            anchors.verticalCenter: parent.verticalCenter
                            x: rightAl ? parent.width - 7 : 4
                            radius: 1.5; color: Lithic.jade
                        }
                        LiveFace {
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
                            text: root.trimName(p.nick)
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
                        Flake {
                            visible: !(p.mute || p.deaf) && p.speaking
                            anchors.verticalCenter: parent.verticalCenter
                            x: rightAl ? 9 : parent.width - 16
                            tone: "alive"
                        }
                    }
                }
            }

            Row {
                visible: vw.layoutMode === "strip" && !vw.pinned
                spacing: 6
                Repeater {
                    model: vw.layoutMode === "strip" && !vw.pinned ? vw.shownN : 0
                    delegate: LiveFace {
                        required property int index
                        readonly property var p: vw.users[index]
                        person: p; sz: Math.max(26, Math.round(vw.avatarPx * 0.78))
                        opacity: root.dimQuiet && !talking && vw.shownN > 1 ? root.dimOpacity : 1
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
                        LiveFace {
                            anchors.verticalCenter: parent.verticalCenter
                            person: spotHero.hero
                            sz: Math.round(vw.avatarPx * 0.94)
                        }
                        Column {
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 2
                            Label {
                                text: spotHero.hero ? root.trimName(spotHero.hero.nick) : ""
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

                Row {
                    visible: vw.shownN > 1
                    spacing: 6
                    Repeater {
                        model: vw.layoutMode === "spotlight" ? vw.shownN : 0
                        delegate: Column {
                            required property int index
                            readonly property var p: vw.users[index]
                            visible: index !== vw.spkIdx
                            width: visible ? Math.max(32, vw.namesOn ? 48 : 32) : 0
                            spacing: 2
                            opacity: root.dimQuiet && !p.speaking ? root.dimOpacity : 1
                            LiveFace { anchors.horizontalCenter: parent.horizontalCenter; person: p; sz: 28 }
                            Label {
                                visible: vw.namesOn
                                width: parent.width
                                text: root.trimName(p.nick)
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
                        opacity: root.dimQuiet && !p.speaking && vw.shownN > 1 ? root.dimOpacity : 1

                        CutRect {
                            anchors.fill: parent
                            part: "card"
                            fill: p.speaking ? Lithic.mix(Tone.card, Lithic.jade, 0.15) : Tone.card
                            strokeColor: p.speaking ? Lithic.alpha(Lithic.jade, 0.7) : Tone.line
                            strokeWidth: 1
                        }
                        LiveFace {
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
                            text: root.trimName(p.nick)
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

    MiniDesk {
        id: stage
        width: parent.width
        height: Math.max(220, Math.min(360, mainLive.height + 76))
        opacity: root.enabled ? 1 : 0.5

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            y: parent.height * 0.54
            height: 1
            color: Lithic.alpha(Lithic.fg, 0.08)
        }

        Row {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: 10
            spacing: 6
            z: 5

            CutRect {
                width: modeRow.implicitWidth + 10
                height: 26
                part: "chip"
                fill: Lithic.alpha(Tone.pane, 0.88)
                strokeColor: Tone.line
                strokeWidth: 1

                Row {
                    id: modeRow
                    anchors.centerIn: parent
                    spacing: 4

                    Repeater {
                        model: [
                            { pinned: true, label: I18n.tr("Pinned") },
                            { pinned: false, label: I18n.tr("Open card") }
                        ]
                        delegate: Item {
                            required property var modelData
                            readonly property bool cur: root.previewPinned === modelData.pinned
                            width: mLbl.implicitWidth + 12
                            height: 20

                            CutRect {
                                anchors.fill: parent
                                part: "chip"
                                fill: cur ? Tone.accent : "transparent"
                            }
                            Label {
                                id: mLbl
                                anchors.centerIn: parent
                                text: modelData.label
                                typeRole: "caption"
                                font.weight: cur ? Font.DemiBold : Font.Normal
                                ink: cur ? Lithic.inkOn(Tone.accent) : Lithic.fg2
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.previewPinned = modelData.pinned
                            }
                        }
                    }
                }
            }

            CutRect {
                visible: root.hasLiveCall
                width: liveTagRow.implicitWidth + 14
                height: 26
                part: "chip"
                fill: Lithic.alpha(Lithic.jade, 0.2)
                strokeColor: Lithic.alpha(Lithic.jade, 0.65)
                strokeWidth: 1

                Row {
                    id: liveTagRow
                    anchors.centerIn: parent
                    spacing: 5
                    Flake { anchors.verticalCenter: parent.verticalCenter; tone: "alive" }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Live call")
                        typeRole: "caption"
                        font.weight: Font.DemiBold
                        ink: Lithic.jade
                    }
                }
            }

            CutRect {
                visible: !root.hasLiveCall
                width: spkRow.implicitWidth + 14
                height: 26
                part: "chip"
                fill: spkArea.containsMouse ? Lithic.field : Lithic.alpha(Tone.pane, 0.88)
                strokeColor: Tone.line
                strokeWidth: 1

                Row {
                    id: spkRow
                    anchors.centerIn: parent
                    spacing: 5
                    Flake { anchors.verticalCenter: parent.verticalCenter; tone: "alive" }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Cycle speaker")
                        typeRole: "caption"
                        ink: Lithic.fg
                    }
                }
                MouseArea {
                    id: spkArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.speakerIdx = (root.speakerIdx + 1) % Math.max(1, root.activeUsers.length)
                }
            }

            CutRect {
                visible: !root.hasLiveCall
                width: 26; height: 26
                part: "chip"
                fill: root.selfMuted ? Lithic.jasper : Lithic.alpha(Tone.pane, 0.88)
                strokeColor: root.selfMuted ? "transparent" : Tone.line
                strokeWidth: root.selfMuted ? 0 : 1
                Glyph {
                    anchors.centerIn: parent
                    name: root.selfMuted ? "mic_off" : "mic"
                    size: 14
                    ink: root.selfMuted ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.selfMuted = !root.selfMuted
                }
            }

            CutRect {
                visible: !root.hasLiveCall
                width: 26; height: 26
                part: "chip"
                fill: root.selfDeafened ? Lithic.jasper : Lithic.alpha(Tone.pane, 0.88)
                strokeColor: root.selfDeafened ? "transparent" : Tone.line
                strokeWidth: root.selfDeafened ? 0 : 1
                Glyph {
                    anchors.centerIn: parent
                    name: root.selfDeafened ? "headset_off" : "headphones"
                    size: 14
                    ink: root.selfDeafened ? Lithic.inkOn(Lithic.jasper) : Lithic.fg2
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.selfDeafened = !root.selfDeafened
                }
            }
        }

        LiveVoiceWidget {
            id: mainLive
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: 16
            layoutMode: root.voiceLayout
            pinned: root.previewPinned
            maxWidth: Math.max(220, stage.width - 28)
        }
    }

    Grid {
        id: pickerGrid
        width: parent.width
        columns: 2
        spacing: 10

        Repeater {
            model: root.layoutCards
            delegate: Item {
                id: cardBtn
                required property var modelData
                readonly property bool selected: root.voiceLayout === modelData.id
                width: (pickerGrid.width - (pickerGrid.columns - 1) * pickerGrid.spacing) / pickerGrid.columns
                height: 158

                CutRect {
                    anchors.fill: parent
                    part: "card"
                    fill: cardBtn.selected
                        ? Lithic.mix(Tone.card, Tone.accent, Lithic.dark ? 0.16 : 0.10)
                        : (cardArea.containsMouse ? Lithic.field : Tone.card)
                    strokeColor: cardBtn.selected ? Tone.accent : Tone.line
                    strokeWidth: cardBtn.selected ? 1.5 : 1
                }

                MiniDesk {
                    id: thumbDesk
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.margins: 6
                    height: 108
                    clip: true

                    LiveVoiceWidget {
                        id: miniLive
                        layoutMode: cardBtn.modelData.id
                        pinned: root.previewPinned
                        avatarPx: 34
                        maxWidth: 340
                        maxShown: 3
                        readonly property real fitScale: Math.min(
                            (thumbDesk.width - 12) / Math.max(1, width),
                            (thumbDesk.height - 12) / Math.max(1, height),
                            0.74)
                        anchors.centerIn: parent
                        scale: fitScale
                    }
                }

                Item {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.leftMargin: 10
                    anchors.rightMargin: 10
                    anchors.bottomMargin: 7
                    height: 30

                    Label {
                        anchors.left: parent.left
                        anchors.top: parent.top
                        text: cardBtn.modelData.name
                        typeRole: "caption"
                        font.weight: cardBtn.selected ? Font.Bold : Font.DemiBold
                        ink: cardBtn.selected ? Tone.accent : Lithic.fg
                    }

                    Label {
                        anchors.left: parent.left
                        anchors.bottom: parent.bottom
                        text: cardBtn.modelData.note
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }

                    Flake {
                        visible: cardBtn.selected
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        tone: "alive"
                    }
                }

                MouseArea {
                    id: cardArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.pickLayout(cardBtn.modelData.id)
                }
            }
        }
    }
}
