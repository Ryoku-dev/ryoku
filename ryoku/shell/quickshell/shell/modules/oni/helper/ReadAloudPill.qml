pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// Reading the selection: the voice (its list), play or pause, where it is,
// the speed, ×. A grip shows at its left while the pointer is on it. Space
// plays or pauses, −/+ change the speed by a quarter, Esc stops and closes.
Item {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string voiceName: ""
    property string phase: "idle"         // idle | starting | reading | done | error
    property int sentence: 0
    property real speed: 1
    property string error: ""
    property bool ring: false
    property string cursor: ""
    property bool voiceOpen: false
    readonly property bool playing: root.phase === "starting" || root.phase === "reading"
    readonly property bool hovered: hover.hovered || gripArea.containsMouse || gripArea.pressed
    signal playPause()
    signal setSpeed(real speed)
    signal voices()
    signal close()
    signal dragBy(real dx, real dy)
    signal dragDone()

    width: pill.width
    height: pill.height

    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Escape) { root.close(); return true; }
        if (k === Qt.Key_Space) { root.playPause(); return true; }
        if (k === Qt.Key_Minus) { root.setSpeed(Math.max(0.5, root.speed - 0.25)); return true; }
        if (k === Qt.Key_Plus || k === Qt.Key_Equal) { root.setSpeed(Math.min(2, root.speed + 0.25)); return true; }
        return false;
    }
    Keys.onPressed: event => event.accepted = root.key(event)

    HoverHandler { id: hover }
    Bubble {
        id: pill
        cutSize: Look.cutPill
        height: Math.round(44 * root.s)
        width: row.width + Math.round(10 * root.s)
        Row {
            id: row
            x: Math.round(5 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(4 * root.s)
            Item {
                width: Math.round(34 * root.s)
                height: width
                Avatar { anchors.centerIn: parent; letter: (root.voiceName || "?").charAt(0).toUpperCase(); tint: Lithic.jade; box: 28 }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.voices()
                }
                // the voice is talking: three short bars on its corner, still when it is not
                Row {
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.margins: -1
                    spacing: 1.5
                    visible: root.playing
                    Repeater {
                        model: [6, 10, 7]
                        Rectangle {
                            id: bar
                            required property int modelData
                            required property int index
                            anchors.bottom: parent.bottom
                            width: 2.5 * root.s
                            height: bar.modelData * root.s
                            color: Lithic.sel
                            radius: Look.lithic ? 0 : 1
                            SequentialAnimation on height {
                                running: root.phase === "reading" && !Look.still
                                loops: Animation.Infinite
                                NumberAnimation { to: (4 + bar.index * 3) * root.s; duration: 180 + bar.index * 70; easing.type: Easing.InOutSine }
                                NumberAnimation { to: bar.modelData * root.s; duration: 220 + bar.index * 50; easing.type: Easing.InOutSine }
                            }
                        }
                    }
                }
            }
            IconButton {
                anchors.verticalCenter: parent.verticalCenter
                tier: "tonal"
                glyph: root.playing ? "pause" : "play_arrow"
                glyphSize: 20
                box: 34
                chosen: true
                cutSize: Look.cutRound
                label: root.playing ? I18n.tr("Pause") : I18n.tr("Read again")
                lit: root.ring && root.cursor === "play"
                focusShown: root.ring && root.cursor === "play"
                onClicked: root.playPause()
            }
            Item {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(96 * root.s)
                height: Math.round(34 * root.s)
                Text2 { y: Math.round(3 * root.s); width: parent.width - at.width - Math.round(4 * root.s); text: root.voiceName; px: 12; w: Font.Medium }
                Text2 {
                    id: at
                    anchors.right: parent.right
                    y: Math.round(3 * root.s)
                    text: root.phase === "error" ? I18n.tr("Stopped") : root.phase === "done" ? I18n.tr("Done")
                        : root.phase === "starting" ? I18n.tr("Starting") : root.sentence > 0 ? I18n.tr("Sentence %1").arg(root.sentence) : ""
                    px: 11
                    color: root.phase === "error" ? Lithic.jasper : Lithic.fg3
                }
                // a blade that fills sentence by sentence; with no total, it shows motion, not a share
                Shape {
                    y: Math.round(23 * root.s)
                    width: parent.width
                    height: Math.round(4 * root.s)
                    cutSize: 1.5
                    fill: Lithic.alpha(Lithic.fg, 0.12)
                    Shape {
                        width: parent.width * (root.phase === "done" ? 1 : root.sentence > 0 ? 1 - 1 / (1 + root.sentence * 0.35) : 0)
                        height: parent.height
                        cutSize: 1.5
                        fill: root.phase === "error" ? Lithic.jasper : Lithic.sel
                        Behavior on width { NumberAnimation { duration: Look.dur(Look.sizeMs); easing.type: Easing.OutCubic } }
                    }
                }
            }
            Chip {
                anchors.verticalCenter: parent.verticalCenter
                text: (root.speed % 1 === 0 ? root.speed.toFixed(1) : String(root.speed)) + "×"
                tier: "quiet"
                h: 30
                px: 12
                lit: root.ring && root.cursor === "speed"
                focusShown: root.ring && root.cursor === "speed"
                onClicked: root.setSpeed(root.speed >= 2 ? 0.75 : root.speed + 0.25)
            }
            Item {
                width: Math.round(7 * root.s)
                height: Math.round(34 * root.s)
                Rule { vertical: true; anchors.centerIn: parent; height: Math.round(16 * root.s) }
            }
            IconButton {
                anchors.verticalCenter: parent.verticalCenter
                glyph: "close"
                tier: "danger"
                glyphSize: 17
                label: I18n.tr("Stop reading")
                lit: root.ring && root.cursor === "close"
                focusShown: root.ring && root.cursor === "close"
                onClicked: root.close()
            }
        }
    }
    // drag grip, outside the left edge, while the pointer is on the pill
    Shape {
        visible: root.hovered
        x: -Math.round(26 * root.s)
        anchors.verticalCenter: pill.verticalCenter
        width: Math.round(20 * root.s)
        height: Math.round(30 * root.s)
        cutSize: Look.cutToken
        fill: Look.bubble
        strokeColor: Look.bubbleStroke
        strokeWidth: Look.bubbleStrokeWidth
        Symbol { anchors.centerIn: parent; name: "drag_indicator"; size: 16; ink: Lithic.fg3 }
        MouseArea {
            id: gripArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor
            property point from
            onPressed: mouse => from = mapToGlobal(mouse.x, mouse.y)
            onPositionChanged: mouse => {
                if (!pressed) return;
                const g = mapToGlobal(mouse.x, mouse.y);
                root.dragBy(g.x - from.x, g.y - from.y);
                from = g;
            }
            onReleased: root.dragDone()
        }
    }
}
