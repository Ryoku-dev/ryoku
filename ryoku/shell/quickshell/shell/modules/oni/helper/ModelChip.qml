import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// Who answers: the model's mark, its name when there is room, and a ▾ that
// opens the grouped list. One choice for every action started from the helper.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string name: ""
    property string letter: ""
    property bool oni: true
    property bool compact: false
    property bool open: false
    property bool lit: false
    property bool focusShown: false
    property real h: 32
    readonly property bool hovered: area.containsMouse || root.lit
    signal clicked()

    // a long name gives up whole words from its end, never half of one; the
    // whole name shows on hover and in the list the chip opens
    property real room: 190
    FontMetrics { id: metrics; font.family: Look.sans; font.pixelSize: Math.round(13 * root.s); font.weight: Font.Medium }
    readonly property string shortName: {
        const limit = root.room * root.s;
        if (metrics.advanceWidth(root.name) <= limit) return root.name;
        const words = root.name.split(/\s+/);
        for (let n = words.length - 1; n > 0; n--) {
            const t = words.slice(0, n).join(" ") + "…";
            if (metrics.advanceWidth(t) <= limit) return t;
        }
        return words[0];
    }
    readonly property bool shortened: root.shortName !== root.name

    cutSize: Look.cutRound
    height: Math.round(root.h * root.s)
    width: row.implicitWidth + Math.round((root.compact ? 12 : 18) * root.s)
    readonly property color rest: Look.lithic ? "transparent" : Look.well
    fill: root.open ? Look.cursorRow : root.hovered ? (Look.lithic ? Look.hover : Lithic.hoverFill(Look.well)) : root.rest
    strokeColor: Look.lithic ? Lithic.vein : "transparent"
    strokeWidth: Look.lithic ? 1 : 0
    Behavior on fill { ColorAnimation { duration: Look.dur(root.hovered ? Look.hoverInMs : Look.hoverOutMs) } }

    Accessible.role: Accessible.ButtonMenu
    Accessible.name: I18n.tr("Model: %1").arg(root.name)
    Accessible.onPressAction: root.clicked()

    Row {
        id: row
        anchors.centerIn: parent
        spacing: Math.round(6 * root.s)
        Avatar { anchors.verticalCenter: parent.verticalCenter; oni: root.oni; letter: root.letter; box: 20 }
        Text2 {
            id: label
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.compact
            text: root.shortName
            elide: Text.ElideNone
            px: 13
            w: Font.Medium
            color: root.open ? Look.cursorInk : Lithic.fg
        }
        Symbol { anchors.verticalCenter: parent.verticalCenter; name: root.open ? "expand_less" : "expand_more"; size: 16; ink: Lithic.fg3 }
    }
    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
        onContainsMouseChanged: if (containsMouse && root.shortened && !root.compact && !root.open) tipDelay.restart(); else { tipDelay.stop(); tip.visible = false; }
    }
    Timer { id: tipDelay; interval: Look.tipDelay; onTriggered: tip.visible = true }
    Tip {
        id: tip
        visible: false
        z: 5
        y: root.height + Math.round(6 * root.s)
        text: root.name
    }
    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: root.focusShown
        cut: root.cutSize
    }
}
