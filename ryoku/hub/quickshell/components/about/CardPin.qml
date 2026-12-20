pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../badge"

// A mount for an issued seal. The editor's empty mount never draws a role or a code.
Item {
    id: root
    required property var host
    readonly property var settings: host.sticker || ({})
    readonly property bool sample: !host.pinBadge
    readonly property bool halo: settings.pinStyle === "halo"
    readonly property bool crest: settings.pinStyle === "crest"
    readonly property var badgeSpec: host.portableScene
        ? {accent: host.portableScene.pinAccent || ""} : host.designSpec ? host.designSpec.badge : null
    readonly property color trim: badgeSpec && badgeSpec.accent || host.accent
    readonly property color light: Qt.tint(trim, Qt.rgba(1, 1, 1, .67))
    readonly property color dark: Qt.tint(trim, Qt.rgba(0, 0, 0, .91))
    readonly property real innerSize: width * (crest ? .68 : halo ? .78 : 1)
    readonly property real phase: Lithic.reduceMotion ? 0 : host.liveHost ? host.liveHost.time / Math.max(1, host.liveHost.loop) : host.clock / 8

    function centreOn(card) {
        var side = root.innerSize * .27;
        return root.mapToItem(card, Qt.rect((width - side) / 2, (height - side) / 2, side, side));
    }

    Rectangle {
        visible: root.crest || root.halo
        anchors.centerIn: parent
        width: root.width * (root.crest ? .72 : .97)
        height: width
        radius: width * (root.crest ? .1 : .5)
        rotation: root.crest ? 45 : 0
        antialiasing: true
        color: root.dark
        border.color: root.light
        border.width: 1
        Rectangle {
            anchors.fill: parent
            anchors.margins: 3
            radius: parent.radius
            border.width: 2
            border.color: root.trim
            color: "transparent"
        }
    }
    Item {
        anchors.fill: parent
        rotation: root.halo ? root.phase * 360 : 0
        Repeater {
            model: root.halo ? 16 : root.crest ? 4 : 0
            delegate: Item {
                id: jewel
                required property int index
                anchors.fill: parent
                rotation: index * (root.halo ? 22.5 : 90)
                Rectangle {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: root.width * .029
                    width: root.width * (root.crest || jewel.index % 4 === 0 ? .056 : .025)
                    height: width
                    rotation: 45
                    antialiasing: true
                    color: root.crest || jewel.index % 4 === 0 ? root.light : root.trim
                }
            }
        }
    }
    Loader {
        active: !root.sample
        anchors.centerIn: parent
        sourceComponent: Emblem {
            size: root.innerSize
            role: root.host.pinBadge ? root.host.pinBadge.role : ""
            spec: root.badgeSpec
            mark: root.host.liveEmblem ? root.host.liveDesign.emblem : null
            live: root.host.moving || !!(root.host.liveHost && root.host.liveHost.playing)
        }
    }
    Rectangle {
        visible: root.sample
        anchors.centerIn: parent
        width: root.innerSize
        height: width
        radius: width / 2
        color: root.dark
        border.width: 2
        border.color: root.trim
        RyokuMark {
            visible: !root.host.liveEmblem
            anchors.centerIn: parent
            width: root.innerSize * .4
            height: width
            ink: root.light
            accent: root.trim
        }
        ShaderEffectSource {
            visible: root.sample && root.host.liveEmblem
            sourceItem: visible ? root.host.liveDesign.emblem : null
            anchors.centerIn: parent
            width: root.innerSize * .27
            height: width
            smooth: true
        }
        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            y: parent.height * .72
            width: parent.width * .7
            height: parent.height * .15
            text: I18n.tr("Preview")
            textFormat: Text.PlainText
            horizontalAlignment: Text.AlignHCenter
            color: root.light
            font.family: Lithic.font.mono
            font.pixelSize: parent.height * .12
            fontSizeMode: Text.Fit
            minimumPixelSize: 5
        }
    }
}
