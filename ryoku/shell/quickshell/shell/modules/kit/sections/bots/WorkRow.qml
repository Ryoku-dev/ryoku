pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import Lithic

// One piece of work or news: a face or a glyph, what it is, and what can be
// done about it. In a tight column the buttons move under the words.
Controls.AbstractButton {
    id: root

    property string portrait: ""
    property string glyph: ""
    property color tone: Lithic.fg2
    property bool busy: false
    property string title: ""
    property string meta: ""
    property color metaInk: Lithic.fg2
    property string detail: ""
    // a command is set as one and shown whole: the owner answers for it
    property bool command: false
    property bool dim: false
    property bool first: true
    property bool last: true
    property bool opens: false
    default property alias actions: tools.data

    readonly property var look: Lithic.style.look
    readonly property var sizes: Lithic.style.size
    readonly property real unit: Lithic.scaleOf(root)
    readonly property bool tight: tools.implicitWidth > 0 && width < 460 * unit

    Layout.fillWidth: true
    implicitHeight: Math.max(sizes.rowHeight * unit, contentItem.implicitHeight + topPadding + bottomPadding)
    leftPadding: (look.rows === "ruled" ? LithicTokens.space.s3 : sizes.rowInset) * unit
    rightPadding: leftPadding
    topPadding: (look.rows === "ruled" ? LithicTokens.space.s2 + 2 : Math.max(sizes.rowPadding, 10)) * unit
    bottomPadding: topPadding
    focusPolicy: opens ? Qt.StrongFocus : Qt.NoFocus
    hoverEnabled: opens
    Accessible.role: opens ? Accessible.Button : Accessible.Grouping
    Accessible.name: title
    Accessible.description: [meta, detail].filter(Boolean).join(". ")
    Keys.onReturnPressed: event => event.accepted = press()
    Keys.onEnterPressed: event => event.accepted = press()

    function press() {
        if (opens && activeFocus)
            click();
        return opens && activeFocus;
    }

    background: RowPlane {
        first: root.first
        last: root.last
        acts: root.opens
        hovered: root.hovered
        held: root.pressed
        focused: root.visualFocus

        Rectangle {
            visible: root.look.rows === "ruled" && !root.first
            width: parent.width
            height: LithicTokens.size.hairline
            color: Lithic.paint("rowLine")
        }
    }

    contentItem: GridLayout {
        columnSpacing: LithicTokens.space.s3 * root.unit
        rowSpacing: LithicTokens.space.s2 * root.unit
        opacity: root.dim ? 0.6 : 1

        Item {
            id: face
            Layout.row: 0
            Layout.column: 0
            Layout.alignment: words.lineCount > 1 || root.detail ? Qt.AlignTop : Qt.AlignVCenter
            visible: root.portrait.length > 0 || root.glyph.length > 0 || root.busy
            implicitWidth: Math.round(30 * root.unit)
            implicitHeight: implicitWidth

            BotPortrait {
                visible: root.portrait.length > 0
                character: root.portrait || "crown"
                size: 30
            }
            Glyph {
                anchors.centerIn: parent
                visible: !root.portrait && !root.busy
                name: root.glyph
                size: 20
                ink: root.tone
            }
            Working {
                anchors.centerIn: parent
                visible: !root.portrait && root.busy
                active: visible
                size: Math.round(16 * root.unit)
                ink: Lithic.lapis
                body: Lithic.alpha(Lithic.lapis, 0.3)
            }
        }

        ColumnLayout {
            Layout.row: 0
            Layout.column: 1
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            spacing: Math.round(2 * root.unit)

            Label {
                id: words
                Layout.fillWidth: true
                text: root.title
                typeRole: "label"
                wrapMode: Text.Wrap
                maximumLineCount: 2
            }
            Label {
                Layout.fillWidth: true
                visible: text.length > 0
                text: root.meta
                typeRole: "caption"
                ink: root.metaInk
                numeric: true
            }
            Label {
                Layout.fillWidth: true
                Layout.topMargin: root.command ? Math.round(4 * root.unit) : 0
                visible: text.length > 0
                text: root.detail
                typeRole: "caption"
                inkRole: root.command ? "fg" : "fg2"
                font.family: root.command ? Lithic.font.mono : token.family
                wrapMode: root.command ? Text.WrapAnywhere : Text.Wrap
                maximumLineCount: root.command ? 400 : 2
            }
        }

        Row {
            id: tools
            Layout.row: root.tight ? 1 : 0
            Layout.column: root.tight ? 1 : 2
            Layout.alignment: root.tight ? Qt.AlignRight : Qt.AlignVCenter
            Layout.leftMargin: implicitWidth > 0 ? 0 : -parent.columnSpacing
            spacing: LithicTokens.space.s1 * root.unit
        }
    }
}
