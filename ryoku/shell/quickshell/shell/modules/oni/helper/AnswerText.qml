pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"
import "answer.js" as Answer

// The answer, 14/21 with paragraphs 10 apart: bold, italic, `code`, bullets,
// headings and fenced code. While it writes, a steady ▍ in the accent stands
// after the last word (it never blinks, so nothing draws at rest).
Column {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string text: ""
    property bool caret: false
    signal link(string url)
    readonly property var parts: Answer.blocks(root.text, Look.mono, Lithic.fg)
    readonly property string caretHtml: "<span style=\"color:" + Lithic.sel + "\">\u258d</span>"
    spacing: Math.round(10 * root.s)

    // an integer model, so a streamed delta updates the blocks in place
    // instead of building them again
    Repeater {
        model: Math.max(root.parts.length, root.caret ? 1 : 0)
        delegate: Loader {
            id: block
            required property int index
            readonly property var part: block.index < root.parts.length ? root.parts[block.index] : ({ kind: "text", html: "" })
            readonly property bool last: block.index === Math.max(root.parts.length, 1) - 1
            width: root.width
            sourceComponent: block.part.kind === "code" ? code : prose
            Component {
                id: prose
                Text {
                    width: block.width
                    text: block.part.html + (root.caret && block.last ? (block.part.html ? " " : "") + root.caretHtml : "")
                    textFormat: Text.RichText
                    wrapMode: Text.Wrap
                    color: Lithic.fg
                    linkColor: Lithic.sel
                    font.family: Look.sans
                    font.pixelSize: Math.round(14 * root.s)
                    lineHeightMode: Text.FixedHeight
                    lineHeight: Math.round(21 * root.s)
                    renderType: Text.NativeRendering
                    onLinkActivated: url => root.link(url)
                    HoverHandler { enabled: parent.hoveredLink !== ""; cursorShape: Qt.PointingHandCursor }
                }
            }
            Component {
                id: code
                Shape {
                    width: block.width
                    height: mono.implicitHeight + Math.round(16 * root.s)
                    cutSize: Look.cutToken
                    fill: Look.lithic ? Lithic.alpha(Lithic.ground, 0.6) : Lithic.alpha(Lithic.fg, Look.dark ? 0.07 : 0.05)
                    strokeColor: Look.lithic ? Lithic.vein : "transparent"
                    strokeWidth: Look.lithic ? 1 : 0
                    Text {
                        id: mono
                        x: Math.round(10 * root.s)
                        y: Math.round(8 * root.s)
                        width: parent.width - Math.round(20 * root.s)
                        text: "<pre style=\"white-space:pre-wrap;margin:0;font-family:'" + Look.mono + "'\">" + block.part.html + (root.caret && block.last ? root.caretHtml : "") + "</pre>"
                        textFormat: Text.RichText
                        wrapMode: Text.WrapAnywhere
                        color: Lithic.fg
                        font.family: Look.mono
                        font.pixelSize: Math.round(12 * root.s)
                        renderType: Text.NativeRendering
                    }
                }
            }
        }
    }
}
