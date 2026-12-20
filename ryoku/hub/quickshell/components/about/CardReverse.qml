pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// The reverse belongs to the reader. Artwork and animation continue underneath,
// while the opaque plate keeps all of it away from the code.
Rectangle {
    id: root
    required property var host
    required property Item sticker
    readonly property color metal: host.sticker && host.sticker.color || host.accent
    readonly property color light: Qt.tint(metal, Qt.rgba(1, 1, 1, .56))
    readonly property color dark: Qt.tint(metal, Qt.rgba(0, 0, 0, .9))
    clip: true
    gradient: Gradient {
        GradientStop { position: 0; color: Qt.tint(root.metal, Qt.rgba(0, 0, 0, .73)) }
        GradientStop { position: .55; color: root.dark }
        GradientStop { position: 1; color: Qt.tint(root.metal, Qt.rgba(0, 0, 0, .79)) }
    }
    // Engrave once per palette change. The sticker can move without repainting the field.
    Canvas {
        id: plate
        anchors.fill: parent
        property color line: root.light
        onLineChanged: requestPaint()
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.translate(width / 2, height / 2);
            ctx.strokeStyle = line;
            ctx.globalAlpha = .25;
            ctx.lineWidth = 1;
            for (var j = 0; j < 54; j++) {
                ctx.rotate(Math.PI / 54);
                ctx.beginPath();
                ctx.moveTo(0, -390);
                ctx.bezierCurveTo(72, -315, 192, -75, 192, 0);
                ctx.bezierCurveTo(192, 75, 72, 315, 0, 390);
                ctx.stroke();
            }
            for (var i = 0; i < 120; i++) {
                ctx.rotate(Math.PI / 60);
                ctx.lineWidth = i % 5 === 0 ? 2 : 1;
                ctx.beginPath();
                ctx.moveTo(0, -210);
                ctx.lineTo(0, i % 5 === 0 ? -259 : -232);
                ctx.stroke();
            }
        }
    }
    Repeater {
        model: [385, 410, 415, 475, 531]
        delegate: Rectangle {
            required property int modelData
            anchors.centerIn: parent
            width: modelData
            height: width
            radius: width / 2
            color: "transparent"
            border.color: root.light
            opacity: modelData === 410 ? .82 : .34
            border.width: 1
        }
    }
    Repeater {
        model: 2
        delegate: CutRect {
            required property int index
            anchors.fill: parent
            anchors.margins: 19 + index * 6
            fill: "transparent"
            cut: 24 - index * 3
            strokeColor: index ? root.metal : root.light
            strokeWidth: index ? 1 : 2
        }
    }
    Item {
        x: root.sticker.x + root.sticker.width / 2 - width / 2
        y: root.sticker.y + root.sticker.width / 2 - height / 2
        width: root.sticker.width + 42
        height: width
        visible: !!root.host.sticker && root.host.sticker.finish === "orbit"
        Rectangle {
            anchors.centerIn: parent
            width: parent.width - 16
            height: width
            radius: width / 2
            color: root.dark
            border.width: 2
            border.color: root.metal
        }
        Repeater {
            model: 8
            delegate: Item {
                required property int index
                anchors.fill: parent
                rotation: index * 45
                Rectangle {
                    anchors.horizontalCenter: parent.horizontalCenter
                    width: 10
                    height: 10
                    y: 3
                    rotation: 45
                    color: root.light
                    antialiasing: true
                }
            }
        }
    }
    RyokuMark {
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.height * .089
        width: 70
        height: 60
        ink: root.light
        accent: root.metal
    }
}
