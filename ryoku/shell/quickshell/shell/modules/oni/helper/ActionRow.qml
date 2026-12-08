pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// One row of the action menu: glyph, name, an optional value (the language,
// the voice, the tone), a › when it holds a list, and its pin. The pin shows
// on the row under the pointer or keyboard cursor, and always when pinned.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string glyph: ""
    property string text: ""
    property string value: ""
    property bool sub: false
    property bool pinnable: true
    property bool pinned: false
    property bool lastPin: false          // the only pin left cannot be taken off
    property bool lit: false              // the cursor rests here
    property bool expanded: false
    signal entered()
    signal activated()
    signal listOpened()
    signal pinToggled()

    height: Math.round(34 * root.s)
    cutSize: Look.cutRow
    readonly property bool on: root.lit || root.expanded
    fill: root.on ? Look.cursorRow : "transparent"
    readonly property color ink: root.on ? Look.cursorInk : Lithic.fg
    Behavior on fill { ColorAnimation { duration: Look.dur(root.on ? Look.hoverInMs : Look.hoverOutMs) } }

    Accessible.role: Accessible.MenuItem
    Accessible.name: root.value ? root.text + " " + root.value : root.text
    Accessible.onPressAction: root.activated()

    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onContainsMouseChanged: if (containsMouse) root.entered()
        onClicked: root.activated()
    }
    Symbol {
        x: Math.round(10 * root.s)
        anchors.verticalCenter: parent.verticalCenter
        name: root.glyph
        size: 18
        ink: root.on ? root.ink : Lithic.fg2
        chosen: root.on && Look.fillChosen
    }
    Row {
        x: Math.round(40 * root.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(5 * root.s)
        width: root.width - x - trail.width - Math.round(8 * root.s)
        Text2 {
            id: name
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width)
            text: root.text
            px: 14
            color: root.ink
        }
        Text2 {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.value.length > 0
            width: Math.min(implicitWidth, Math.max(0, parent.width - name.width - parent.spacing))
            text: root.value
            px: 14
            color: Lithic.fg3
        }
    }
    Row {
        id: trail
        anchors.right: parent.right
        anchors.rightMargin: Math.round(4 * root.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: 0
        Item {
            visible: root.sub
            width: Math.round(24 * root.s)
            height: Math.round(28 * root.s)
            Symbol { anchors.centerIn: parent; name: "chevron_right"; size: 18; ink: root.on ? root.ink : Lithic.fg3 }
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.listOpened()
            }
        }
        IconButton {
            box: 28
            glyphSize: 16
            glyph: "keep"
            label: root.pinned ? I18n.tr("Unpin") : I18n.tr("Pin to the bar")
            visible: root.pinnable && (root.pinned || root.lit)
            opacity: root.lastPin ? 0.5 : 1
            chosen: root.pinned
            plate: false
            bounce: true
            inkOverride: root.pinned ? Look.pinInk : (hovered ? Lithic.fg : Lithic.fg3)
            onClicked: if (!root.lastPin) root.pinToggled()
        }
        Item {
            visible: !(root.pinnable && (root.pinned || root.lit))
            width: Math.round(28 * root.s)
            height: width
        }
    }
}
