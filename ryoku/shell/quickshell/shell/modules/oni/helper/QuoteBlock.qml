import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// What was sent, one line until opened: the text the answer is about and where
// it came from. A click or Enter opens it to five lines.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string text: ""
    property string source: ""
    property bool expanded: false
    property bool focusShown: false
    signal toggled()
    cutSize: Look.cutRow
    readonly property real closedH: Math.round(34 * root.s)
    height: root.expanded ? Math.min(Math.round(132 * root.s), body.implicitHeight + Math.round(18 * root.s)) : root.closedH
    fill: area.containsMouse ? Lithic.hoverFill(Look.inset) : Look.inset
    strokeColor: Look.insetStroke
    strokeWidth: Qt.colorEqual(Look.insetStroke, "transparent") ? 0 : 1
    clip: true
    Behavior on height {
        enabled: !Look.still
        NumberAnimation { duration: Look.dur(Look.sizeMs); easing.type: Easing.BezierSpline; easing.bezierCurve: Look.sizeCurve }
    }
    Accessible.role: Accessible.Button
    Accessible.name: I18n.tr("Quoted text: %1").arg(root.text)
    Accessible.onPressAction: root.toggled()
    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.toggled()
    }
    Symbol { x: Math.round(9 * root.s); y: Math.round(8 * root.s); name: "format_quote"; size: 17; ink: Lithic.fg3 }
    Text2 {
        id: body
        x: Math.round(32 * root.s)
        y: root.expanded ? Math.round(9 * root.s) : 0
        height: root.expanded ? implicitHeight : root.closedH
        width: parent.width - x - (src.visible ? src.width + Math.round(12 * root.s) : 0) - Math.round(26 * root.s)
        verticalAlignment: Text.AlignVCenter
        text: root.expanded ? root.text : root.text.replace(/\s+/g, " ")
        px: 13
        color: Lithic.fg2
        wrapMode: root.expanded ? Text.Wrap : Text.NoWrap
        maximumLineCount: root.expanded ? 5 : 1
    }
    Text2 {
        id: src
        anchors.right: chev.left
        anchors.rightMargin: Math.round(4 * root.s)
        height: root.closedH
        verticalAlignment: Text.AlignVCenter
        visible: root.source.length > 0
        width: Math.min(implicitWidth, Math.round(140 * root.s))
        text: root.source
        px: 11
        color: Lithic.fg3
    }
    Symbol { id: chev; anchors.right: parent.right; anchors.rightMargin: Math.round(6 * root.s); y: Math.round(8 * root.s); name: root.expanded ? "expand_less" : "expand_more"; size: 17; ink: Lithic.fg3 }
    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: root.focusShown
        cut: root.cutSize
    }
}
