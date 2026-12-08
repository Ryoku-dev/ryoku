pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// One fenced block of code: set into the page a tone deeper than it, its
// language over it and one Copy that turns into a tick once it has copied.
// The code keeps its own lines; a line longer than the block wraps.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string lang: ""
    property string code: ""
    property string html: ""
    property bool copied: false
    property bool focusShown: false
    signal copy(string text)

    cutSize: Look.cutRow
    implicitHeight: head.height + mono.implicitHeight + Math.round(20 * root.s)
    height: implicitHeight
    fill: Look.codeWell
    strokeColor: Look.codeWellStroke
    strokeWidth: Qt.colorEqual(Look.codeWellStroke, "transparent") ? 0 : 1

    function press() {
        root.copy(root.code);
        root.copied = true;
        settle.restart();
    }
    Timer {
        id: settle
        interval: 1600
        onTriggered: root.copied = false
    }

    Shape {
        id: head
        width: parent.width
        height: Math.round(32 * root.s)
        cutSize: root.cutSize
        cutBottomLeft: 0
        cutBottomRight: 0
        fill: Look.codeHead
        Symbol {
            id: kind
            x: Math.round(11 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            name: "code"
            size: 15
            ink: Lithic.fg3
        }
        Micro {
            anchors.left: kind.right
            anchors.leftMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, copyButton.x - x - Math.round(8 * root.s))
            text: root.lang !== "" ? root.lang : I18n.tr("Code")
            color: Lithic.fg2
        }
        Shape {
            id: copyButton
            anchors.right: parent.right
            anchors.rightMargin: Math.round(4 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            height: Math.round(26 * root.s)
            width: copyRow.implicitWidth + Math.round(16 * root.s)
            cutSize: Look.cutRow
            readonly property bool hovered: copyArea.containsMouse || root.focusShown
            fill: copyArea.pressed ? Look.press : copyButton.hovered ? Look.hover : "transparent"
            Behavior on fill { ColorAnimation { duration: Look.dur(copyButton.hovered ? Look.hoverInMs : Look.hoverOutMs) } }
            Accessible.role: Accessible.Button
            Accessible.name: root.copied ? I18n.tr("Copied") : I18n.tr("Copy the code")
            Accessible.onPressAction: root.press()
            Row {
                id: copyRow
                anchors.centerIn: parent
                spacing: Math.round(5 * root.s)
                Symbol {
                    anchors.verticalCenter: parent.verticalCenter
                    name: root.copied ? "check" : "content_copy"
                    size: 15
                    ink: root.copied ? Look.doneInk : (copyButton.hovered ? Lithic.fg : Lithic.fg2)
                }
                Text2 {
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.copied ? I18n.tr("Copied") : I18n.tr("Copy")
                    px: 12
                    w: Font.Medium
                    color: root.copied ? Look.doneInk : (copyButton.hovered ? Lithic.fg : Lithic.fg2)
                }
            }
            MouseArea {
                id: copyArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.press()
            }
            FocusRing {
                anchors.fill: parent
                anchors.margins: -outset
                keyboardFocusVisible: root.focusShown
                cut: Look.cutRow
            }
        }
    }
    Text {
        id: mono
        x: Math.round(12 * root.s)
        y: head.height + Math.round(10 * root.s)
        width: parent.width - Math.round(24 * root.s)
        text: "<pre style=\"white-space:pre-wrap;margin:0;font-family:'" + Look.mono + "'\">" + root.html + "</pre>"
        textFormat: Text.RichText
        wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        color: Look.codeInk
        font.family: Look.mono
        font.pixelSize: Math.round(12 * root.s)
        lineHeightMode: Text.FixedHeight
        lineHeight: Math.round(19 * root.s)
        renderType: Text.NativeRendering
    }
}
