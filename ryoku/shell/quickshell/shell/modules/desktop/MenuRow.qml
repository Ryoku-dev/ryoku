pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// The row keeps its trailing state readable without letting translated labels
// push through it when a Stage sheet is narrower than a desktop menu.
Item {
    id: row

    property string label: ""
    property string value: ""
    property string icon: ""
    property bool on: false
    property bool accent: false
    property bool closeOnTrigger: true
    signal triggered()

    width: parent ? parent.width : 0
    implicitHeight: 34
    implicitWidth: (glyph.visible ? 9 + glyph.width + 7 : 9)
        + lbl.implicitWidth
        + (val.text.length > 0 ? 13 + val.implicitWidth : 0)
        + 9

    function closeMenu() {
        var p = row.parent;
        while (p) {
            if (p.ryoMenu === true) {
                p.close();
                return;
            }
            p = p.parent;
        }
    }

    readonly property bool selected: row.on || row.accent
    readonly property var planes: Lithic.planes()
    readonly property color secondary: row.selected ? Lithic.paint("rowOnInk")
        : ma.containsMouse ? Lithic.fg : Lithic.fg2

    CutRect {
        anchors.fill: parent
        part: "row"
        readonly property color base: row.selected ? Lithic.paint("rowOn") : row.planes.card
        fill: ma.pressed ? Lithic.pressRow(base) : ma.containsMouse ? Lithic.hoverPlane(base) : base
        strokeWidth: LithicTokens.size.hairline
        strokeColor: row.selected ? "transparent" : row.planes.cardStroke
        Behavior on fill { ColorAnimation { duration: Lithic.motion.hover } }
    }

    Glyph {
        id: glyph
        visible: row.icon.length > 0
        anchors {
            left: parent.left
            leftMargin: 9
            verticalCenter: parent.verticalCenter
        }
        width: visible ? 20 : 0
        horizontalAlignment: Text.AlignHCenter
        name: row.icon
        ink: row.secondary
        size: Lithic.style.size.iconPlaqueIconSmall
    }

    Label {
        id: lbl
        anchors {
            left: parent.left
            leftMargin: glyph.visible ? 9 + glyph.width + 7 : 9
            right: val.text.length > 0 ? val.left : parent.right
            rightMargin: val.text.length > 0 ? 13 : 9
            verticalCenter: parent.verticalCenter
        }
        text: I18n.tr(row.label)
        ink: row.selected ? Lithic.paint("rowOnInk") : Lithic.fg
        typeRole: "label"
        maximumLineCount: 1
    }

    Label {
        id: val
        anchors {
            right: parent.right
            rightMargin: 9
            verticalCenter: parent.verticalCenter
        }
        width: text.length > 0 ? Math.min(implicitWidth, Math.max(0, row.width * 0.38)) : 0
        horizontalAlignment: Text.AlignRight
        text: row.value.length > 0 ? row.value : row.on ? I18n.tr("On") : ""
        ink: row.secondary
        typeRole: "group"
        maximumLineCount: 1
    }

    MouseArea {
        id: ma
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: {
            row.triggered();
            if (row.closeOnTrigger)
                row.closeMenu();
        }
    }
}
