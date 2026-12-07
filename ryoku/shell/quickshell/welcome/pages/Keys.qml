pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// 5 of 6: the ten shortcuts worth knowing. Every row is a real control: it presses its chord
// and runs the same command the keys would
Item {
    id: page

    required property var host

    readonly property var plane: Lithic.planes().pane
    readonly property var rows: [
        { keys: ["Super", "Space"], label: I18n.tr("Launcher"), command: ["ryoku-shell", "launcher"] },
        { keys: ["Alt", "Space"], label: I18n.tr("Search the web"), command: ["ryoku-shell", "ask"] },
        { keys: ["Super", "Enter"], label: I18n.tr("Terminal"), command: ["ryoku-app", "terminal"] },
        { keys: ["Super", "K"], label: I18n.tr("Every shortcut"), command: ["ryoku-shell", "cheatsheet"] },
        { keys: ["Super", ","], label: I18n.tr("Settings"), command: ["ryoku-shell", "hub", "open"] },
        { keys: ["Super", "."], label: I18n.tr("Subshell settings"), command: ["ryoku-shell", "subshell-settings"] },
        { keys: ["Super", "Esc"], label: I18n.tr("Quick settings"), command: ["ryoku-shell", "quicksettings"] },
        { keys: ["Super", "W"], label: I18n.tr("Wallpaper"), command: ["ryogami", "wallpaper", "ui"] },
        { keys: ["Super", "Shift", "S"], label: I18n.tr("Capture"), command: ["sh", "-c", "env QML_IMPORT_PATH=\"$HOME/.local/lib/qt6/qml\" QML2_IMPORT_PATH=\"$HOME/.local/lib/qt6/qml\" ryoku-cmd-ryoshot"] },
        { keys: ["Super", "L"], label: I18n.tr("Lock"), command: ["ryoku-shell", "lock"] }
    ]

    function enter() {
        hero.develop();
        head.enter();
        tategaki.enter();
        for (let i = 0; i < list.count; i++) {
            const row = list.itemAt(i);
            if (row)
                row.rise();
        }
    }

    Hero {
        id: hero
        x: 0
        y: 0
        width: Math.round(page.width * 0.3)
        height: page.height
        figure: "rikishi"
        depth: 14
        pointer: page.host.pointer
        scan: page.host.scan
    }

    Item {
        id: right
        anchors.left: hero.right
        anchors.leftMargin: 32
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        Tategaki {
            id: tategaki
            anchors.right: parent.right
            anchors.top: parent.top
            text: "鍵"
            size: 120
        }

        Item {
            id: block
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            height: head.height + 28 + grid.height

            Head {
                id: head
                anchors.left: parent.left
                anchors.top: parent.top
                number: "05"
                title: I18n.tr("The keys that matter")
                lead: I18n.tr("Click one to try it.")
            }

            Grid {
                id: grid
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: head.bottom
                anchors.topMargin: 28
                columns: 2
                spacing: 8

                readonly property real cell: Math.floor((width - spacing) / 2)

                Repeater {
                    id: list
                    model: page.rows

                    delegate: CutRect {
                        id: row

                        required property var modelData
                        required property int index

                        readonly property bool hovered: hover.hovered
                        readonly property bool down: tap.pressed

                        function rise() {
                            reveal.play();
                        }

                        width: grid.cell
                        height: 56
                        cut: LithicTokens.cut.small
                        fill: row.down ? Lithic.pressRow(page.plane)
                            : row.hovered ? Lithic.hoverPlane(page.plane) : "transparent"
                        ChiselColorBehavior on fill {
                            duration: row.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut
                        }

                        Reveal {
                            id: reveal
                            item: row
                            order: row.index
                        }

                        Chord {
                            id: chord
                            x: LithicTokens.space.s3
                            anchors.verticalCenter: parent.verticalCenter
                            keys: row.modelData.keys
                            lit: row.hovered
                        }

                        Label {
                            anchors.left: chord.right
                            anchors.leftMargin: LithicTokens.space.s3
                            anchors.right: parent.right
                            anchors.rightMargin: LithicTokens.space.s3
                            anchors.verticalCenter: parent.verticalCenter
                            text: row.modelData.label
                            typeRole: "row"
                            inkRole: "fg"
                            elide: Text.ElideRight
                        }

                        HoverHandler {
                            id: hover
                            cursorShape: Qt.PointingHandCursor
                        }

                        TapHandler {
                            id: tap
                            onTapped: {
                                chord.pulse();
                                page.host.run(row.modelData.command);
                            }
                        }
                    }
                }
            }
        }
    }
}
