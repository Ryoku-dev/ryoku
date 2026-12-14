pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "markdown.js" as Markdown

// A reply set as light Markdown: prose by Qt, code on a plane of its own.
Column {
    id: root

    property string text: ""
    readonly property real unit: Lithic.scaleOf(root)

    spacing: LithicTokens.space.s2 * unit

    Repeater {
        model: ScriptModel {
            values: Markdown.blocks(root.text)
            objectProp: "id"
        }

        delegate: Item {
            id: block
            required property var modelData
            readonly property real pad: LithicTokens.space.s3 * root.unit

            width: root.width
            height: modelData.code ? code.implicitHeight + 2 * pad : prose.implicitHeight

            Label {
                id: prose
                visible: !block.modelData.code
                width: parent.width
                text: visible ? block.modelData.text : ""
                textFormat: Text.MarkdownText
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                lineHeightMode: Text.ProportionalHeight
                lineHeight: 1.15
                linkColor: Lithic.sel
                onLinkActivated: link => {
                    if (/^(https?|mailto):/i.test(link))
                        Spawn.runApp(["xdg-open", link], { label: "browser" });
                }

                HoverHandler { cursorShape: prose.hoveredLink ? Qt.PointingHandCursor : Qt.ArrowCursor }
            }
            CutRect {
                anchors.fill: parent
                visible: block.modelData.code
                part: "card"
                fill: Lithic.field
                strokeColor: Lithic.paint("cardStroke")
                strokeWidth: LithicTokens.size.hairline

                Flickable {
                    anchors.fill: parent
                    anchors.leftMargin: block.pad
                    anchors.rightMargin: copy.width + LithicTokens.space.s2 * root.unit
                    contentWidth: code.implicitWidth
                    flickableDirection: Flickable.HorizontalFlick
                    boundsBehavior: Flickable.StopAtBounds
                    interactive: contentWidth > width
                    clip: true

                    Label {
                        id: code
                        y: block.pad
                        text: block.modelData.code ? block.modelData.text : ""
                        typeRole: "detail"
                        inkRole: "fg"
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.round(12 * root.unit)
                        elide: Text.ElideNone
                    }
                }
                IconPlaque {
                    id: copy
                    anchors.top: parent.top
                    anchors.right: parent.right
                    anchors.margins: LithicTokens.space.s1 * root.unit
                    small: true
                    kind: "quiet"
                    glyph: "content_copy"
                    accessibleName: I18n.tr("Copy code")
                    onClicked: {
                        Quickshell.clipboardText = block.modelData.text;
                        glyph = "check";
                        said.restart();
                    }
                    Timer {
                        id: said
                        interval: 1500
                        onTriggered: copy.glyph = "content_copy"
                    }
                }
            }
        }
    }
}
