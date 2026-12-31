pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import "../../../components"
import Lithic
import "../look"
import "layout.js" as VoiceLayout

// keeps the last good avatar url around when speaking updates fire
Item {
    id: root

    required property var participant

    property real avatarSize: 46
    property bool showName: true
    property string namePosition: "below"
    property real nameGap: 1
    property int nameChars: 12
    property bool dimOthers: true
    property real dimOpacity: 0.5

    readonly property bool active: root.participant && root.participant.speaking === true
    readonly property bool muted: root.participant && root.participant.mute === true
    readonly property bool deafened: root.participant && root.participant.deaf === true
    readonly property string displayName: {
        if (!root.participant)
            return "";
        const full = root.participant.nick || root.participant.username || "?";
        if (full.length <= root.nameChars)
            return full;
        return full.slice(0, root.nameChars) + "...";
    }
    readonly property real _scale: Lithic.scaleOf(root)
    readonly property string initial: root.displayName.length > 0
        ? root.displayName.charAt(0).toUpperCase() : "?"
    readonly property bool beside: root.showName && VoiceLayout.beside(root.namePosition)
    readonly property real gap: root.nameGap * root._scale
    readonly property bool nameOnLeft: root.beside && root.namePosition === "left"
    readonly property real nameWidth: (VoiceLayout.nameWidth(root.nameChars)
        - (root.nameOnLeft ? root.nameGap : 0)) * root._scale

    readonly property string userId: root.participant && root.participant.id ? String(root.participant.id) : ""
    readonly property string computedAvatar: DiscordVoice.avatarUrl(root.participant, 128)
    // sticky url so speaking updates don't flash the letter placeholder
    property string _lastUserId: ""
    property url stableAvatar: ""
    function syncAvatar() {
        if (root.userId !== root._lastUserId) {
            root._lastUserId = root.userId;
            root.stableAvatar = root.computedAvatar;
            return;
        }
        if (root.computedAvatar.length > 0 && String(root.stableAvatar) !== root.computedAvatar)
            root.stableAvatar = root.computedAvatar;
    }
    onUserIdChanged: root.syncAvatar()
    onComputedAvatarChanged: root.syncAvatar()
    Component.onCompleted: root.syncAvatar()

    implicitWidth: root.beside ? root.avatarSize + root.nameWidth + (root.nameOnLeft ? 0 : root.gap)
        : root.showName ? Math.max(root.avatarSize, 58 * root._scale) : root.avatarSize
    implicitHeight: root.beside ? root.avatarSize
        : root.avatarSize + (root.showName
            ? Math.round(Lithic.type.caption.lineHeight * root._scale) + root.gap : 0)
    opacity: root.dimOthers && !root.active && DiscordVoice.participantCount > 1
        ? root.dimOpacity : 1

    Behavior on opacity {
        NumberAnimation { duration: GameBarTone.dur(140) }
    }

    Item {
        id: plate
        x: root.beside ? (root.nameOnLeft ? root.nameWidth + root.gap : 0)
            : Math.round((root.width - root.avatarSize) / 2)
        y: 0
        width: root.avatarSize
        height: root.avatarSize
        scale: root.active && !GameBarTone.reduceMotion ? 1.04 : 1

        Behavior on scale {
            NumberAnimation {
                duration: GameBarTone.dur(200)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: GameBarTone.material ? GameBarTone.springFast : Lithic.curveMark
            }
        }

        CutRect {
            anchors.fill: parent
            anchors.margins: -Math.round(3 * root._scale)
            visible: root.active
            fill: "transparent"
            strokeColor: GameBarTone.jade
            strokeWidth: Math.max(2, Math.round(2 * root._scale))
            cut: LithicTokens.cut.small + 3
        }

        GameBarPlate {
            anchors.fill: parent
            cut: LithicTokens.cut.small
            source: root.stableAvatar
            placeholder: root.initial
            decodeSize: 128
        }

        CutRect {
            visible: root.muted || root.deafened
            width: Math.round(16 * root._scale)
            height: width
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            fill: GameBarTone.danger
            cut: LithicTokens.cut.token

            Glyph {
                anchors.centerIn: parent
                name: root.deafened ? "headset_off" : "mic_off"
                size: 10
                ink: GameBarTone.dangerInk
            }
        }
    }

    Label {
        id: label
        x: root.beside ? (root.namePosition === "left" ? 0 : root.avatarSize + root.gap) : 0
        y: root.beside ? Math.round((root.avatarSize - label.implicitHeight) / 2)
            : plate.y + plate.height + root.gap
        width: root.beside ? root.nameWidth : root.width
        visible: root.showName
        text: root.displayName
        elide: Text.ElideRight
        typeRole: "caption"
        font.weight: root.active ? Font.DemiBold : Font.Normal
        ink: root.active ? GameBarTone.ink : GameBarTone.ink2
        horizontalAlignment: root.beside
            ? (root.namePosition === "left" ? Text.AlignRight : Text.AlignLeft)
            : Text.AlignHCenter
    }
}
