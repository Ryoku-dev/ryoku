pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Widgets
import Lithic
import "../../Singletons"

Item {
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
        id: faceTile
        anchors.fill: parent
        cut: face.sz <= 30 ? LithicTokens.cut.token : LithicTokens.cut.small
        fill: Lithic.mix(face.person ? face.person.hue : Lithic.lapis, Tone.pane, Lithic.dark ? 0.35 : 0.25)
        strokeColor: Lithic.alpha(face.person ? face.person.hue : Lithic.lapis, 0.55)
        strokeWidth: 1

        Label {
            visible: faceImg.status !== Image.Ready
            anchors.centerIn: parent
            text: face.person ? face.person.tag : "?"
            typeRole: "caption"
            font.pixelSize: Math.max(8, Math.round(face.sz * 0.28))
            lineHeightMode: Text.ProportionalHeight
            lineHeight: 0.9
            font.weight: Font.Bold
            ink: Lithic.inkOn(faceTile.fill)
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
