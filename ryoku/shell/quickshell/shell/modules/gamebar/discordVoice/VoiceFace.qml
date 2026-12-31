pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Lithic
import "../look"

Item {
    id: face

    property var participant: null
    property real faceSize: 32
    property bool showBadge: true
    property bool ring: true
    property int nameChars: 12

    readonly property real s: Lithic.scaleOf(face)
    readonly property string uid: participant && participant.id ? String(participant.id) : ""
    readonly property string computed: DiscordVoice.avatarUrl(participant, 128)
    readonly property bool speaking: participant && participant.speaking === true
    readonly property bool muted: participant && participant.mute === true
    readonly property bool deafened: participant && participant.deaf === true
    readonly property string initial: {
        if (!participant)
            return "?";
        const full = participant.nick || participant.username || "?";
        return full.length > 0 ? full.charAt(0).toUpperCase() : "?";
    }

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
        anchors.margins: -Math.max(2, Math.round(2.5 * face.s))
        visible: face.ring && face.speaking
        fill: "transparent"
        strokeColor: GameBarTone.jade
        strokeWidth: Math.max(2, Math.round(2 * face.s))
        cut: LithicTokens.cut.small + 2
    }

    GameBarPlate {
        anchors.fill: parent
        cut: LithicTokens.cut.small
        source: face.stableUrl
        placeholder: face.initial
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
            size: Math.max(8, Math.round(face.faceSize * 0.22 / face.s))
            ink: GameBarTone.dangerInk
        }
    }
}
