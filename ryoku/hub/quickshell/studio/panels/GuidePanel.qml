pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "GuideContent.js" as GuideContent

// the design guide, opened from Resources: what a pack may hold, which motion is free,
// what a moving plane costs, and how to stay under the review ceilings
Item {
    id: root

    signal back()

    readonly property var sections: GuideContent.sections(I18n.tr)
    readonly property string skeleton: GuideContent.skeleton()
    property bool copied: false

    Timer {
        id: copiedTimer
        interval: 1800
        onTriggered: root.copied = false
    }

    Flickable {
        id: flick
        anchors.fill: parent
        contentHeight: page.implicitHeight + LithicTokens.space.s4
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Column {
            id: page
            x: Math.max(0, (flick.width - width) / 2)
            width: Math.min(flick.width - LithicTokens.space.s4, 920)
            spacing: LithicTokens.space.s5

            Row {
                width: parent.width
                spacing: LithicTokens.space.s2
                Label {
                    width: parent.width - closeBtn.width - parent.spacing
                    text: I18n.tr("Design guide")
                    typeRole: "section"
                }
                Plaque {
                    id: closeBtn
                    kind: "quiet"
                    glyph: "close"
                    text: I18n.tr("Back")
                    onClicked: root.back()
                }
            }

            Repeater {
                model: root.sections
                delegate: Column {
                    id: sect
                    required property var modelData
                    width: page.width
                    spacing: LithicTokens.space.s3

                    Label {
                        width: parent.width
                        text: sect.modelData.title
                        typeRole: "title"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }

                    Repeater {
                        model: sect.modelData.blocks
                        delegate: Item {
                            id: block
                            required property var modelData
                            width: page.width
                            height: blockChildren.implicitHeight

                            Column {
                                id: blockChildren
                                width: parent.width
                                spacing: LithicTokens.space.s2

                                Label {
                                    visible: block.modelData.kind === "p"
                                    width: parent.width
                                    text: block.modelData.text || ""
                                    typeRole: "body"
                                    wrapMode: Text.Wrap
                                    elide: Text.ElideNone
                                }

                                Row {
                                    visible: block.modelData.kind === "li"
                                    width: parent.width
                                    spacing: LithicTokens.space.s2
                                    Label {
                                        id: bullet
                                        text: "-"
                                        typeRole: "body"
                                        inkRole: "fg3"
                                    }
                                    Label {
                                        width: block.width - bullet.width - parent.spacing
                                        text: block.modelData.text || ""
                                        typeRole: "body"
                                        wrapMode: Text.Wrap
                                        elide: Text.ElideNone
                                    }
                                }

                                Slab {
                                    visible: block.modelData.kind === "note"
                                    width: parent.width
                                    tone: "attention"
                                    Label {
                                        width: parent.width
                                        text: block.modelData.text || ""
                                        typeRole: "detail"
                                        wrapMode: Text.Wrap
                                        elide: Text.ElideNone
                                    }
                                }

                                Column {
                                    id: table
                                    visible: block.modelData.kind === "table"
                                    width: parent.width
                                    spacing: LithicTokens.space.s2
                                    readonly property var cols: block.modelData.cols || []
                                    readonly property real gap: LithicTokens.space.s3
                                    readonly property real total: table.width - (Math.max(1, table.cols.length) - 1) * table.gap
                                    function cellWidth(i) {
                                        return Math.round(table.total * (table.cols[i] !== undefined ? table.cols[i] : 1 / table.cols.length));
                                    }

                                    // the column heads repeat the table's shape row by row
                                    Repeater {
                                        model: (block.modelData.head ? [block.modelData.head] : []).concat(block.modelData.rows || [])
                                        delegate: Column {
                                            id: trow
                                            required property int index
                                            required property var modelData
                                            readonly property bool head: index === 0
                                            width: table.width
                                            spacing: LithicTokens.space.s1

                                            Row {
                                                width: parent.width
                                                spacing: table.gap
                                                Repeater {
                                                    model: trow.modelData
                                                    delegate: Label {
                                                        required property int index
                                                        required property var modelData
                                                        width: table.cellWidth(index)
                                                        text: String(modelData ?? "")
                                                        typeRole: trow.head ? "caption" : "detail"
                                                        inkRole: trow.head ? "fg3" : "fg2"
                                                        wrapMode: Text.Wrap
                                                        elide: Text.ElideNone
                                                    }
                                                }
                                            }
                                            // a hairline under the heads keeps wide tables readable
                                            Rectangle {
                                                visible: trow.head
                                                width: parent.width
                                                height: 1
                                                color: Lithic.edge
                                            }
                                        }
                                    }
                                }

                                Column {
                                    visible: block.modelData.kind === "code"
                                    width: parent.width
                                    spacing: LithicTokens.space.s2

                                    CutRect {
                                        width: parent.width
                                        height: Math.min(420, codeFlick.contentHeight + 2 * LithicTokens.size.textFieldInset)
                                        cut: LithicTokens.cut.mid
                                        fill: Lithic.field
                                        strokeColor: Lithic.edge
                                        strokeWidth: LithicTokens.size.hairline

                                        Flickable {
                                            id: codeFlick
                                            anchors.fill: parent
                                            anchors.margins: LithicTokens.size.textFieldInset
                                            contentWidth: width
                                            contentHeight: code.implicitHeight
                                            boundsBehavior: Flickable.StopAtBounds
                                            clip: true

                                            TextEdit {
                                                id: code
                                                width: codeFlick.width
                                                readOnly: true
                                                selectByMouse: true
                                                textFormat: TextEdit.PlainText
                                                text: root.skeleton
                                                color: Lithic.fg
                                                selectionColor: Lithic.sel
                                                selectedTextColor: Lithic.onSel
                                                font.family: Lithic.type.monoSm.family
                                                font.pixelSize: Lithic.type.monoSm.pixelSize
                                                font.weight: Lithic.type.monoSm.weight
                                            }
                                        }
                                    }

                                    Row {
                                        spacing: LithicTokens.space.s2
                                        Plaque {
                                            kind: "line"
                                            glyph: "content_copy"
                                            text: I18n.tr("Copy the skeleton")
                                            onClicked: {
                                                Quickshell.clipboardText = root.skeleton;
                                                root.copied = true;
                                                copiedTimer.restart();
                                            }
                                        }
                                        Label {
                                            anchors.verticalCenter: parent.verticalCenter
                                            visible: root.copied
                                            text: I18n.tr("Copied")
                                            typeRole: "detail"
                                            inkRole: "fg3"
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    ScrollRail {
        flickable: flick
        anchors.top: flick.top
        anchors.bottom: flick.bottom
        anchors.right: parent.right
    }
}
