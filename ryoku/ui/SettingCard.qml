import QtQuick
import QtQuick.Templates as T
import Lithic as L
import Ryoku.Ui.Singletons

// A titled group of setting rows on one slab. Collapsible: the header folds the
// group away, and says in a few words what a folded group holds.
Item {
    id: card

    property string title: ""
    property string kana: ""          // optional section seal beside the title
    property bool collapsible: true
    property bool expanded: true
    property string summary: ""

    default property alias content: body.data

    readonly property var _s: L.Lithic.styleOf(card)

    implicitHeight: header.height + fold.height
    height: implicitHeight

    T.AbstractButton {
        id: header
        width: parent.width
        height: Math.max(heading.implicitHeight, mark.visible ? mark.height : 0) + card._s.size.slabTitleGap
        enabled: card.collapsible
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        text: heading.text
        onClicked: card.expanded = !card.expanded

        Accessible.role: card.collapsible ? Accessible.Button : Accessible.Heading
        Accessible.name: text
        // The expanded accessibility state only exists on Qt 6.12; Void ships
        // 6.11, where a direct binding stops the component loading. A Binding
        // only warns when the property is missing.
        Binding {
            target: header.Accessible
            property: "expanded"
            value: card.expanded
        }

        background: L.FocusRing { keyboardFocusVisible: header.visualFocus; part: "row" }
        contentItem: Item {
            L.Label {
                id: heading
                x: card._s.size.sectionInset
                text: Tokens.sentence(card.title)
                typeRole: card._s.look.layer ? "group" : "title"
                ink: card._s.look.layer ? L.Lithic.paint("section", card._s) : L.Lithic.fg
            }
            L.Label {
                visible: card._s.look.engraved && UiPreferences.showJapaneseGloss && text !== ""
                anchors { left: heading.right; leftMargin: L.LithicTokens.space.s2; baseline: heading.baseline }
                text: card.kana
                typeRole: "detail"
                inkRole: "fg3"
            }
            L.Label {
                visible: !card.expanded && text !== ""
                anchors { right: mark.left; rightMargin: L.LithicTokens.space.s2; baseline: heading.baseline }
                text: card.summary
                typeRole: "detail"
            }
            L.Glyph {
                id: mark
                visible: card.collapsible
                anchors { right: parent.right; rightMargin: card._s.size.sectionInset; verticalCenter: heading.verticalCenter }
                size: card._s.size.plaqueIcon
                width: size
                height: size
                name: "expand_more"
                ink: header.hovered ? L.Lithic.fg : L.Lithic.fg2
                rotation: card.expanded ? 180 : 0
                L.ChiselNumberBehavior on rotation { duration: L.Lithic.style.motion.unfold }
            }
        }
    }

    Item {
        id: fold
        anchors.top: header.bottom
        width: parent.width
        height: card.expanded ? slab.implicitHeight : 0
        // clipped only while it folds, so a shadow or a focus ring stays whole at rest
        clip: height < slab.implicitHeight - 0.5
        enabled: card.expanded
        opacity: card.expanded ? 1 : 0
        visible: height > 0
        L.ChiselNumberBehavior on height { duration: L.Lithic.style.motion.unfold }
        L.ChiselNumberBehavior on opacity { duration: L.Lithic.style.motion.unfold }

        L.Slab {
            id: slab
            width: parent.width
            group: true
            Column {
                id: body
                width: parent.width
            }
        }
    }
}
