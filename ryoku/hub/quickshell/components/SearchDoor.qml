import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons

// the search as it stands on Home in a narrow window: it looks like the field at rest and
// draws the sidebar out, where the field itself takes the keys
T.AbstractButton {
    id: root

    // narrower than this it would cut its own words
    readonly property real leastWidth: words.x + words.implicitWidth + LithicTokens.space.s2 + hint.width + Lithic.style.size.textFieldInset

    implicitWidth: Lithic.style.size.searchWidth
    implicitHeight: Lithic.style.size.searchHeight
    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    text: I18n.tr("Search settings")
    Accessible.role: Accessible.Button
    Accessible.name: root.text
    Keys.onReturnPressed: root.click()
    Keys.onEnterPressed: root.click()

    // the field's own surface: its fill, its edge hairline, the keyboard's hairline
    background: CutRect {
        part: "search"
        pressSource: root
        fill: root.hovered ? Lithic.mix(Lithic.paint("search"), Lithic.fg, Lithic.style.alpha.hoverPlane) : Lithic.paint("search")
        strokeColor: root.visualFocus ? Lithic.fg2 : Lithic.paint("searchStroke")
        strokeWidth: Lithic.style.size.hairline
        ChiselColorBehavior on fill {
            duration: root.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
        }
    }

    contentItem: Item {
        Glyph {
            x: Lithic.style.size.searchIconInset
            anchors.verticalCenter: parent.verticalCenter
            width: Lithic.style.size.searchIcon
            height: width
            name: "search"
            ink: Lithic.fg2
            size: Lithic.style.size.searchIcon
        }
        Label {
            id: words
            x: Lithic.style.size.searchLeading
            width: Math.max(0, hint.x - x - LithicTokens.space.s2)
            anchors.verticalCenter: parent.verticalCenter
            text: root.text
            typeRole: "body"
            inkRole: "fg3"
        }
        Label {
            id: hint
            anchors.right: parent.right
            anchors.rightMargin: Lithic.style.size.textFieldInset
            anchors.verticalCenter: parent.verticalCenter
            text: "/"
            typeRole: "monoSm"
            inkRole: "fg3"
        }
    }
}
