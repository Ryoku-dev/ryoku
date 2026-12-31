pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Capture")
    ordinal: "01"
    gloss: "記録"
    resizable: true

    readonly property bool recLive: Recorder.anyActive || Recorder.countingDown

    readonly property var shotTargets: [
        { id: "region", label: I18n.tr("Region"), code: "AREA", glyph: "crop_free" },
        { id: "window", label: I18n.tr("Window"), code: "WIN", glyph: "select_window" },
        { id: "monitor", label: I18n.tr("Screen"), code: "OUT", glyph: "screenshot_monitor" },
        { id: "all", label: I18n.tr("All"), code: "ALL", glyph: "fullscreen" }
    ]

    Item {
        id: body
        anchors.fill: parent
        readonly property bool wide: width >= Math.round(420 * card.s) && height >= Math.round(150 * card.s)
        readonly property bool showNote: !wide && height >= Math.round(186 * card.s)

        // Focal Record Console
        CutRect {
            id: recConsole
            anchors.left: parent.left
            anchors.top: parent.top
            width: body.wide ? Math.round(parent.width * 0.42) : parent.width
            height: body.wide ? parent.height : Math.round(54 * card.s)
            part: "card"
            fill: card.recLive
                ? Lithic.mix(GameBarTone.card, GameBarTone.danger, GameBarTone.dark ? 0.16 : 0.10)
                : GameBarTone.card
            strokeColor: card.recLive ? Lithic.alpha(GameBarTone.danger, 0.72) : GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            // Horizontal bar layout when narrow
            Item {
                visible: !body.wide
                anchors.fill: parent
                anchors.leftMargin: Math.round(10 * card.s)
                anchors.rightMargin: Math.round(8 * card.s)

                Row {
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(8 * card.s)

                    Flake {
                        anchors.verticalCenter: parent.verticalCenter
                        tone: Recorder.anyActive ? "failed"
                            : (Recorder.countingDown ? "needsYou" : "idle")
                    }

                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 1 * card.s
                        Label {
                            text: Recorder.anyActive ? I18n.tr("Recording")
                                : (Recorder.countingDown ? I18n.tr("Starting") : I18n.tr("Recorder"))
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            ink: Recorder.anyActive ? GameBarTone.danger : GameBarTone.ink3
                        }
                        Label {
                            text: Recorder.countingDown
                                ? I18n.tr("In %1s").arg(Recorder.countdownSec)
                                : (Recorder.anyActive ? Recorder.elapsedText : I18n.tr("Ready"))
                            typeRole: "label"
                            ink: GameBarTone.ink
                            numeric: true
                        }
                    }
                }

                Plaque {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    small: true
                    kind: card.recLive ? "dangerLine" : "gold"
                    glyph: card.recLive ? "stop" : "fiber_manual_record"
                    text: Recorder.countingDown ? I18n.tr("Cancel")
                        : (Recorder.anyActive ? I18n.tr("Stop") : I18n.tr("Record"))
                    onClicked: {
                        if (!card.host) return;
                        if (card.recLive) Recorder.stop();
                        else card.host.startRecording();
                    }
                }
            }

            // Hero vertical studio deck when wide
            Column {
                visible: body.wide
                anchors.centerIn: parent
                width: parent.width - Math.round(16 * card.s)
                spacing: Math.round(8 * card.s)

                Flake {
                    anchors.horizontalCenter: parent.horizontalCenter
                    tone: Recorder.anyActive ? "failed"
                        : (Recorder.countingDown ? "needsYou" : "idle")
                }

                Label {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: Recorder.countingDown
                        ? I18n.tr("In %1s").arg(Recorder.countdownSec)
                        : (Recorder.anyActive ? Recorder.elapsedText : I18n.tr("Ready"))
                    typeRole: "section"
                    ink: card.recLive ? GameBarTone.danger : GameBarTone.ink
                    numeric: true
                }

                Plaque {
                    anchors.horizontalCenter: parent.horizontalCenter
                    kind: card.recLive ? "dangerLine" : "gold"
                    glyph: card.recLive ? "stop" : "fiber_manual_record"
                    text: Recorder.countingDown ? I18n.tr("Cancel")
                        : (Recorder.anyActive ? I18n.tr("Stop") : I18n.tr("Record"))
                    onClicked: {
                        if (!card.host) return;
                        if (card.recLive) Recorder.stop();
                        else card.host.startRecording();
                    }
                }
            }
        }

        // Responsive 2x2 Viewfinder Matrix
        Grid {
            id: targets
            x: body.wide ? recConsole.width + card.space2 : 0
            y: body.wide ? 0 : recConsole.height + card.space2
            width: body.wide ? parent.width - recConsole.width - card.space2 : parent.width
            height: Math.max(0, body.wide ? parent.height
                : parent.height - recConsole.height - card.space2
                    - (body.showNote ? noteLbl.implicitHeight + Math.round(6 * card.s) : 0))
            columns: 2
            spacing: card.space2

            Repeater {
                model: card.shotTargets

                delegate: Item {
                    id: tile
                    required property var modelData

                    readonly property bool hovered: tileArea.containsMouse
                    readonly property bool pressed: tileArea.pressed
                    property real held: pressed ? 1 : 0
                    ChiselNumberBehavior on held { duration: Lithic.style.motion.press }

                    width: (targets.width - targets.spacing) / 2
                    height: Math.max(Math.round(28 * card.s), (targets.height - targets.spacing) / 2)

                    CutRect {
                        anchors.fill: parent
                        part: "card"
                        partTo: "buttonPress"
                        morph: tile.held
                        fill: tile.pressed ? Lithic.mix(GameBarTone.field, GameBarTone.ink, 0.08)
                            : (tile.hovered ? GameBarTone.field : GameBarTone.card)
                        strokeColor: tile.hovered
                            ? Lithic.alpha(GameBarTone.select, 0.55) : GameBarTone.cardStroke
                        strokeWidth: LithicTokens.size.hairline

                        ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
                        ChiselColorBehavior on strokeColor { duration: Lithic.style.motion.hoverIn }
                    }

                    // Viewfinder corner tag (Lithic)
                    Label {
                        visible: GameBarTone.engraved && tile.height >= Math.round(52 * card.s)
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.rightMargin: Math.round(7 * card.s)
                        anchors.topMargin: Math.round(4 * card.s)
                        text: tile.modelData.code
                        typeRole: "monoSm"
                        font.pixelSize: Math.round(8 * card.s)
                        ink: tile.hovered ? GameBarTone.select : GameBarTone.ink3
                    }

                    Column {
                        anchors.centerIn: parent
                        spacing: Math.round(3 * card.s)
                        transform: Translate {
                            y: tile.pressed ? Lithic.pressSink * card.s : 0
                            ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                        }

                        Glyph {
                            anchors.horizontalCenter: parent.horizontalCenter
                            name: tile.modelData.glyph
                            size: tile.height >= Math.round(66 * card.s) ? 22 : 18
                            ink: tile.hovered ? GameBarTone.select : GameBarTone.ink2
                            scale: tile.pressed ? 0.86 : (tile.hovered ? 1.1 : 1)
                            ChiselNumberBehavior on scale { mark: true }
                        }

                        Label {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: tile.modelData.label
                            typeRole: "caption"
                            font.weight: Font.Medium
                            ink: tile.hovered ? GameBarTone.ink : GameBarTone.ink2
                        }
                    }

                    MouseArea {
                        id: tileArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: if (card.host) card.host.shoot(tile.modelData.id)
                    }

                    Accessible.role: Accessible.Button
                    Accessible.name: tile.modelData.label
                }
            }
        }

        Label {
            id: noteLbl
            visible: body.showNote
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            text: I18n.tr("The bar hides while it captures.")
            typeRole: "caption"
            inkRole: "fg3"
            elide: Text.ElideRight
        }
    }
}
