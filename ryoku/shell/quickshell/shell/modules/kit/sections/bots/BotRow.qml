pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import Lithic

Controls.AbstractButton {
    id: root

    required property string name
    required property string glyph
    required property bool selected
    property string detail: ""
    property string description: ""
    readonly property real unit: Lithic.scaleOf(root)

    implicitHeight: (Lithic.style.size.plaqueHeightSmall + LithicTokens.space.s1) * unit
    leftPadding: LithicTokens.space.s2 * unit
    rightPadding: LithicTokens.space.s2 * unit
    focusPolicy: Qt.StrongFocus
    hoverEnabled: true

    Accessible.name: name
    Accessible.description: description
    Accessible.role: Accessible.RadioButton
    Accessible.checked: selected

    Keys.onReturnPressed: root.click()
    Keys.onEnterPressed: root.click()

    background: CutRect {
        cut: LithicTokens.cut.small
        fill: !root.selected && root.hovered ? Lithic.stone4 : "transparent"
        strokeColor: root.visualFocus ? Lithic.edge : "transparent"
        strokeWidth: LithicTokens.size.hairline
    }

    contentItem: RowLayout {
        spacing: LithicTokens.space.s2 * root.unit

        Glyph {
            name: root.glyph
            size: Lithic.style.size.iconPlaqueIconSmall
            ink: root.selected ? Lithic.containerInk : Lithic.fg2
        }

        Label {
            Layout.fillWidth: true
            text: root.name
            typeRole: "label"
            ink: root.selected ? Lithic.containerInk : Lithic.fg
        }

        Label {
            visible: text.length > 0
            text: root.detail
            typeRole: "caption"
            numeric: true
            ink: root.selected ? Lithic.containerInk : Lithic.fg2
        }
    }
}
