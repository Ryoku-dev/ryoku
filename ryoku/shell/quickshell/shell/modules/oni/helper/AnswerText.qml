pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "answer.js" as Answer

// The answer in Markdown, 14/22 with blocks 10 apart: headings, paragraphs,
// lists (numbered, bulleted, tasks), quotes, tables, rules and code blocks
// with their language, a Copy and colour. While it writes, a steady ▍ in the
// accent stands after the last word (it never blinks, so nothing draws at rest).
Column {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string text: ""
    property bool caret: false
    signal link(string url)
    signal copyCode(string text)
    readonly property var ink: ({
        mono: Look.mono, codePx: Math.round(12.5 * root.s), code: Look.codeInk, codeBg: Look.inlineCode,
        link: Look.linkInk, kw: Look.syntax.kw, str: Look.syntax.str, num: Look.syntax.num, com: Look.syntax.com, fn: Look.syntax.fn
    })
    readonly property string caretHtml: "<span style=\"color:" + Lithic.sel + "\">\u258d</span>"
    readonly property var parts: Answer.blocks(root.text, root.ink, root.caret ? root.caretHtml : "")
    spacing: Math.round(10 * root.s)

    component Prose: Text {
        textFormat: Text.RichText
        wrapMode: Text.Wrap
        color: Lithic.fg
        font.family: Look.sans
        font.pixelSize: Math.round(14 * root.s)
        lineHeightMode: Text.FixedHeight
        lineHeight: Math.round(22 * root.s)
        renderType: Text.NativeRendering
        onLinkActivated: url => root.link(url)
        HoverHandler { enabled: parent.hoveredLink !== ""; cursorShape: Qt.PointingHandCursor }
    }

    // an integer model, so a streamed delta updates the blocks in place
    // instead of building them again
    Repeater {
        model: root.parts.length
        delegate: Loader {
            id: block
            required property int index
            readonly property var part: block.index < root.parts.length ? root.parts[block.index] : ({ kind: "text", html: "" })
            width: root.width
            sourceComponent: block.part.kind === "code" ? code
                : block.part.kind === "table" ? table
                : block.part.kind === "list" ? list
                : block.part.kind === "quote" ? quote
                : block.part.kind === "heading" ? heading
                : block.part.kind === "rule" ? rule : prose
            Component {
                id: prose
                Prose { width: block.width; text: block.part.html }
            }
            Component {
                id: heading
                Prose {
                    readonly property int level: Number(block.part.level || 3)
                    width: block.width
                    topPadding: Math.round((block.index > 0 ? 4 : 0) * root.s)
                    text: block.part.html
                    font.pixelSize: Math.round((level === 1 ? 18 : level === 2 ? 16 : 14) * root.s)
                    font.weight: Font.DemiBold
                    lineHeight: Math.round((level === 1 ? 26 : level === 2 ? 24 : 22) * root.s)
                    Accessible.role: Accessible.Heading
                }
            }
            Component {
                id: rule
                Item {
                    width: block.width
                    height: Math.round(9 * root.s)
                    Rule { anchors.verticalCenter: parent.verticalCenter; width: parent.width }
                }
            }
            Component {
                id: quote
                Shape {
                    width: block.width
                    height: quoteText.implicitHeight + Math.round(20 * root.s)
                    cutSize: Look.cutRow
                    fill: Look.inset
                    strokeColor: Look.insetStroke
                    strokeWidth: Qt.colorEqual(Look.insetStroke, "transparent") ? 0 : 1
                    Symbol { x: Math.round(10 * root.s); y: Math.round(10 * root.s); name: "format_quote"; size: 16; ink: Lithic.fg3 }
                    Prose {
                        id: quoteText
                        x: Math.round(34 * root.s)
                        y: Math.round(10 * root.s)
                        width: parent.width - x - Math.round(12 * root.s)
                        text: block.part.html
                        color: Lithic.fg2
                        font.italic: true
                    }
                }
            }
            Component {
                id: list
                Column {
                    width: block.width
                    spacing: Math.round(4 * root.s)
                    Repeater {
                        model: block.part.items
                        delegate: Item {
                            id: item
                            required property var modelData
                            required property int index
                            readonly property real indent: Number(item.modelData.depth || 0) * Math.round(18 * root.s)
                            width: block.width
                            height: itemText.implicitHeight
                            // the mark sits on the first line's middle
                            Item {
                                x: item.indent
                                width: Math.round(22 * root.s)
                                height: Math.round(22 * root.s)
                                // a number keeps the text's own line, so their baselines meet
                                Prose {
                                    visible: item.modelData.check === null && item.modelData.mark !== ""
                                    width: parent.width - Math.round(4 * root.s)
                                    horizontalAlignment: Text.AlignRight
                                    textFormat: Text.PlainText
                                    text: String(item.modelData.mark || "")
                                    color: Lithic.fg2
                                    font.weight: Font.Medium
                                    font.features: { "tnum": 1 }
                                }
                                Shape {
                                    anchors.centerIn: parent
                                    visible: item.modelData.check === null && item.modelData.mark === ""
                                    width: Math.round((item.modelData.depth > 0 ? 4 : 5) * root.s)
                                    height: width
                                    cutSize: Look.lithic ? 0 : 20
                                    fill: item.modelData.depth > 0 ? Lithic.fg3 : Look.bulletInk
                                }
                                Symbol {
                                    anchors.centerIn: parent
                                    visible: item.modelData.check !== null
                                    name: item.modelData.check ? "check_box" : "check_box_outline_blank"
                                    size: 17
                                    chosen: item.modelData.check === true
                                    ink: item.modelData.check ? Look.doneInk : Lithic.fg3
                                }
                            }
                            Prose {
                                id: itemText
                                x: item.indent + Math.round(24 * root.s)
                                width: item.width - x
                                text: String(item.modelData.html)
                            }
                        }
                    }
                }
            }
            Component {
                id: table
                TableBlock {
                    width: block.width
                    head: block.part.head
                    rows: block.part.rows
                    align: block.part.align
                    weights: block.part.weights
                }
            }
            Component {
                id: code
                CodeBlock {
                    width: block.width
                    lang: String(block.part.lang || "")
                    code: String(block.part.code || "")
                    html: String(block.part.html || "")
                    onCopy: text => root.copyCode(text)
                }
            }
        }
    }
}
