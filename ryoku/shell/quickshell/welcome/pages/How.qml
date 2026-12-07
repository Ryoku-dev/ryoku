pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// step two: Zeus on the left, and the three parts of the desktop as ruled rows, each with
// the one thing to do about it
Item {
    id: page

    required property var host

    readonly property int side: width >= 1040 ? LithicTokens.space.s6 : LithicTokens.space.s5
    readonly property real heroWidth: Math.round(width * 0.36)
    readonly property real columnX: heroWidth + Math.round(kanji.width / 2) + LithicTokens.space.s5
    readonly property real columnWidth: Math.max(0, Math.min(600, width - columnX - side))
    readonly property color plane: Lithic.planes().pane

    readonly property var parts: [
        {
            title: I18n.tr("Subshells"),
            body: I18n.tr("The bar, panels and quick settings you see. Swap all of it at once."),
            action: I18n.tr("Choose one")
        },
        {
            title: I18n.tr("Settings"),
            body: I18n.tr("Super + , changes anything, live."),
            action: I18n.tr("Open")
        },
        {
            title: I18n.tr("RyoStore"),
            body: I18n.tr("More subshells, bar styles, rices and plugins."),
            action: I18n.tr("Browse")
        }
    ]

    function act(i) {
        if (i === 0)
            page.host.go(2);
        else if (i === 1)
            page.host.run(["ryoku-shell", "hub", "open"]);
        else
            page.host.run(["ryostore", "open", "discover"]);
    }

    function enter() {
        hero.develop();
        head.enter();
        kanji.enter();
        for (var i = 0; i < rows.count; i++) {
            var row = rows.itemAt(i);
            if (row)
                row.rise();
        }
    }

    Tategaki {
        id: kanji
        text: "道"
        x: Math.round(hero.x + hero.width - width / 2)
        anchors.verticalCenter: parent.verticalCenter
    }

    Hero {
        id: hero
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.left: parent.left
        width: page.heroWidth
        figure: "zeus"
        pointer: page.host.pointer
        scan: page.host.scan
    }

    Column {
        id: column
        x: page.columnX
        width: page.columnWidth
        anchors.verticalCenter: parent.verticalCenter
        spacing: LithicTokens.space.s5

        Head {
            id: head
            width: column.width
            number: "02"
            title: I18n.tr("How Ryoku works")
            lead: I18n.tr("Three parts, one desktop.")
        }

        Column {
            id: list
            width: column.width

            Repeater {
                id: rows
                model: page.parts

                delegate: Item {
                    id: row

                    required property var modelData
                    required property int index

                    readonly property bool hovered: hover.hovered

                    function rise() {
                        reveal.play();
                    }

                    width: list.width
                    height: 1 + LithicTokens.space.s3 * 2 + Math.max(words.height, action.height)

                    Reveal {
                        id: reveal
                        item: row
                        order: row.index + 3
                    }

                    HoverHandler {
                        id: hover
                        cursorShape: Qt.PointingHandCursor
                    }

                    TapHandler {
                        onTapped: page.act(row.index)
                    }

                    // the hover wash: a plane up, cut like a row, reaching a step past the text
                    CutRect {
                        anchors.fill: parent
                        anchors.topMargin: 1
                        anchors.leftMargin: -LithicTokens.space.s2
                        anchors.rightMargin: -LithicTokens.space.s2
                        cut: LithicTokens.cut.small
                        fill: Lithic.hoverPlane(page.plane)
                        opacity: row.hovered ? 1 : 0

                        Behavior on opacity {
                            NumberAnimation {
                                duration: Lithic.duration(row.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut)
                                easing.type: Easing.BezierSpline
                                easing.bezierCurve: Lithic.curve
                            }
                        }
                    }

                    Rectangle {
                        width: row.width
                        height: 1
                        color: Lithic.vein
                    }

                    Label {
                        id: ordinal
                        x: 0
                        y: words.y + title.y + title.baselineOffset - baselineOffset
                        typeRole: "monoSm"
                        inkRole: "fg3"
                        text: "0" + (row.index + 1)
                    }

                    Column {
                        id: words
                        x: LithicTokens.space.s5 + LithicTokens.space.s2
                        y: 1 + LithicTokens.space.s3
                        width: Math.max(0, row.width - x - action.width - LithicTokens.space.s4)
                        spacing: LithicTokens.space.s1

                        Label {
                            id: title
                            width: words.width
                            typeRole: "row"
                            font.weight: Font.DemiBold
                            text: row.modelData.title
                        }

                        Label {
                            width: words.width
                            typeRole: "body"
                            inkRole: "fg2"
                            wrapMode: Text.WordWrap
                            maximumLineCount: 2
                            text: row.modelData.body
                        }
                    }

                    Plaque {
                        id: action
                        anchors.right: parent.right
                        y: words.y + Math.round((words.height - height) / 2)
                        kind: "quiet"
                        small: true
                        text: row.modelData.action
                        onClicked: page.act(row.index)
                    }
                }
            }
        }
    }
}
