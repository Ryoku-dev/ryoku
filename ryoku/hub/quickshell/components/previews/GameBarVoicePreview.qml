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

        VoicePreviewWidget {
            id: mainLive
            host: root
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: 16
            layoutMode: root.voiceLayout
            pinned: root.previewPinned
            maxShown: root.maxPeople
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

                    VoicePreviewWidget {
                        id: miniLive
                        host: root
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
