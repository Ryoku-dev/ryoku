import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// one line of the navigation tree: a folder (a category) or a leaf (a page). Its place in
// the tree is drawn by the guide the parent folder lays down; the row draws its own branch
// tick, its number (a sheet's index, as ryoku.dev numbers its sections) or mark, its name
// and its kanji gloss, and answers the pointer with a quiet wash and a small lean. Outside
// the engraved style it is that style's own sidebar item: an icon, the name, and a folder's
// chevron at the end
T.AbstractButton {
    id: root

    property int depth: 0
    property string glyph: ""
    // the line's place in the index ("01"), drawn in mono instead of a mark
    property string numeral: ""
    // its Japanese gloss, shown while the desktop's glosses are on
    property string gloss: ""
    property bool folder: false
    property bool expanded: false
    property bool selected: false
    // a folder holding the open page while it is shut
    property bool holdsSelection: false
    property string trailing: ""
    property string trailingGlyph: ""
    // a row outside the tree's travelling mark draws its own while it is the open page
    property bool wash: false
    property bool notch: false
    // Material draws the tree as Android's Settings list: each line a segment of its group,
    // 2 apart, and a category's icon on a circle
    property bool groupFirst: root.depth === 0
    property bool groupLast: root.depth === 0
    // room left under the line before the next group starts
    property real after: 0

    readonly property var _s: Lithic.styleOf(root)
    readonly property bool _engraved: root._s.look.engraved
    readonly property int _edgeGap: root._engraved ? 4 : 8
    readonly property int _textStart: root._edgeGap + root._s.size.navInset + root._s.size.navIcon + root._s.size.navGap
    readonly property color _onFill: Lithic.paint("navOn", root._s)
    readonly property color _onInk: Lithic.paint("navOnInk", root._s)
    readonly property real indent: root._engraved ? root.depth * 22 : 0
    readonly property real edge: root._engraved ? root.indent + 4 : root._edgeGap
    readonly property bool _lit: root.hovered || root.visualFocus
    readonly property color ink: root.selected ? root._onInk : Lithic.paint("navInk", root._s)
    readonly property bool _seg: !root._engraved && root._s.look.rows === "segmented"
    readonly property bool _top: root._seg && root.depth === 0
    readonly property bool _on: root.selected || root.holdsSelection
    // where a segment's words start: past the icon's circle, so a page lines up with its folder
    readonly property real _segText: root._edgeGap + root._s.size.rowInset + root._s.size.navPlaque + root._s.size.rowControlGap

    signal stepped(int direction)
    signal folded(bool open)

    // a long name, as many translations have, takes a second line and the row grows for it
    readonly property real _more: name.lineCount > 1 ? (name.lineCount - 1) * name.lineHeight : 0

    implicitHeight: root._more + (root._engraved ? (root.folder || root.depth === 0 ? 34 : 30)
        : root._top ? root._s.size.navHeightTop + 2 + root.after
        : root._seg ? root._s.size.navHeight + 2 + root.after
        : root._s.size.navHeight)
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: root.folder ? Accessible.ButtonDropDown : Accessible.Button
    Accessible.name: root.text

    Keys.onUpPressed: root.stepped(-1)
    Keys.onDownPressed: root.stepped(1)
    Keys.onRightPressed: if (root.folder && !root.expanded) root.folded(true)
    // Left on a page line goes back up to its folder, shutting it
    Keys.onLeftPressed: if (!root.folder || root.expanded) root.folded(false)
    Keys.onReturnPressed: root.clicked()
    Keys.onEnterPressed: root.clicked()

    // each plane is a CutRect, so a row's corners follow the design: cut for Lithic, a pill
    // for Material, a soft corner for the rest
    background: Item {
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: root.edge
            anchors.rightMargin: root._engraved ? 0 : root._edgeGap
            part: "nav"
            visible: !root._seg
            fill: root._onFill
            opacity: root.wash ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: root.edge
            anchors.rightMargin: root._engraved ? 0 : root._edgeGap
            part: "nav"
            visible: !root._seg
            pressSource: root
            pressInk: root.selected ? root._onInk : Lithic.fg
            fill: root.down ? Tone.press : Tone.hover
            opacity: root._lit || root.down ? 1 : 0
            Behavior on opacity {
                NumberAnimation {
                    duration: root._lit ? Tone.quick : Tone.quick * 2
                    easing.type: Easing.OutCubic
                }
            }
        }
        FocusRing {
            anchors.fill: parent
            anchors.leftMargin: root.edge
            anchors.rightMargin: root._engraved ? 0 : root._edgeGap
            keyboardFocusVisible: root.visualFocus && !root._seg
            part: "nav"
        }
        // the segment itself: its inner corners open under the pointer and round off on the
        // open page, with the style's ripple, layer and ring
        RowPlane {
            visible: root._seg
            anchors.fill: parent
            anchors.leftMargin: root._edgeGap
            anchors.rightMargin: root._edgeGap
            anchors.topMargin: 1
            anchors.bottomMargin: 1 + root.after
            first: root.groupFirst
            last: root.groupLast
            hovered: root._lit
            held: root.down
            selected: root._on
            focused: root.visualFocus
            pressSource: root
        }
        // the short accent bar of a style that marks its chosen line with one
        Rectangle {
            readonly property bool on: root.selected || root.holdsSelection
            visible: root._s.size.navBar > 0 && !root._seg
            anchors.left: parent.left
            anchors.leftMargin: root.edge
            anchors.verticalCenter: parent.verticalCenter
            width: root._s.size.navBar
            height: on ? (root.down ? 10 : 16) : 0
            radius: width / 2
            color: Lithic.sel
            Behavior on height { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        }
        // the branch from the folder's guide to this leaf
        Rectangle {
            visible: root.depth > 0 && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: root.indent - 6
            anchors.verticalCenter: parent.verticalCenter
            width: 8
            height: 1
            color: root.selected ? Tone.accent : Tone.guide
        }
    }

    contentItem: Item {
        id: body
        // the row leans in under the pointer
        property real lean: root._engraved && root._lit && !root.selected ? 2 : 0
        Behavior on lean {
            NumberAnimation { duration: Tone.travel; easing.type: Tone.ease; easing.bezierCurve: Lithic.curveMove }
        }

        // placed by anchors, so a right-to-left language mirrors the whole line
        Glyph {
            id: chevron
            visible: root.folder && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: root.indent + 8
            anchors.verticalCenter: parent.verticalCenter
            name: root.LayoutMirroring.enabled ? "chevron_left" : "chevron_right"
            size: 16
            ink: root._lit ? Lithic.fg : Lithic.fg3
            rotation: root.expanded ? (root.LayoutMirroring.enabled ? -90 : 90) : 0
            ChiselNumberBehavior on rotation { mark: true }
        }

        // the theme's own container, the accent on the open category: a colour of its own for
        // each line ignored the wallpaper and read as a toy
        CutRect {
            id: disc
            visible: root._top && root.glyph !== ""
            anchors.left: parent.left
            anchors.leftMargin: root._edgeGap + root._s.size.rowInset
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: -root.after / 2
            width: root._s.size.navPlaque
            height: width
            cut: width / 2
            fill: root._on ? Lithic.sel : Lithic.container
            ChiselColorBehavior on fill {}

            Glyph {
                anchors.centerIn: parent
                name: root.glyph
                size: root._s.size.navPlaqueIcon
                ink: root._on ? Lithic.onSel : Lithic.containerInk
                filled: root._on
            }
        }

        Glyph {
            id: mark
            visible: root.glyph !== "" && (!root._engraved || root.numeral === "") && !root._seg
            anchors.left: parent.left
            anchors.leftMargin: !root._engraved ? root._edgeGap + root._s.size.navInset
                : (root.folder ? root.indent + 8 + 16 + 6 : root.indent + 6) + body.lean
            anchors.verticalCenter: parent.verticalCenter
            name: root.glyph
            size: !root._engraved ? root._s.size.navIcon : root.folder ? 18 : 17
            // Lithic marks the open page in its sun; a round design inks it as its selection
            ink: !root._engraved ? root.ink : root.selected ? Tone.accent : root.holdsSelection ? Tone.accent : root._lit ? Lithic.fg : Lithic.fg2
            filled: root.selected || root.holdsSelection || (root._engraved && root.folder && root.expanded)
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
            scale: root._engraved && root.down ? 0.86 : 1
            Behavior on scale {
                NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic }
            }
        }

        Label {
            id: number
            visible: root.numeral !== "" && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: (root.folder ? root.indent + 8 + 16 + 4 : root.indent + 6) + body.lean
            anchors.baseline: name.baseline
            text: root.numeral
            typeRole: "monoSm"
            ink: root.selected || root.holdsSelection || (root.folder && root.expanded) ? Tone.accent : root._lit ? Lithic.fg : Lithic.fg3
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
        }

        Label {
            id: name
            anchors.left: number.visible ? number.right : mark.visible ? mark.right : parent.left
            anchors.leftMargin: root._seg ? root._segText
                : !root._engraved ? (mark.visible ? root._s.size.navGap : root._textStart)
                : number.visible || mark.visible ? 10 : root.indent + 8 + body.lean
            anchors.right: glossLabel.visible ? glossLabel.left : tail.left
            anchors.rightMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: root._seg ? -root.after / 2 : 0
            text: root.text
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            // named, or a Latin name follows its own direction and strays from its number when mirrored
            horizontalAlignment: Text.AlignLeft
            typeRole: root._top ? "row" : !root._engraved ? (Lithic.typeStyle("label", root._s).weight > Font.Medium ? "row" : "label") : root.numeral !== "" ? "group" : root.folder ? "label" : "detail"
            ink: root._seg ? (root._on ? root._onInk : Lithic.fg)
                : !root._engraved ? root.ink : root.selected ? root._onInk : root._lit || root.holdsSelection ? Lithic.fg : root.folder ? Lithic.fg : Lithic.fg2
            // Material's emphasized type marks the open page, as Android's two panes do
            font.weight: root._seg ? (root._on ? Font.DemiBold : Font.Normal)
                : !root._engraved ? token.weight : root.selected || root.folder ? Font.DemiBold : Font.Normal
            font.capitalization: root._engraved && root.numeral !== "" ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: root._engraved && root.numeral !== "" ? 1.4 : 0
        }

        // an index line's leader, from its name to its gloss or count
        Rectangle {
            visible: root._engraved && root.numeral !== "" && width > 6
            anchors.verticalCenter: parent.verticalCenter
            // from the name's drawn end; anchors, not x, so it mirrors
            anchors.left: name.right
            anchors.leftMargin: name.contentWidth + 10 - name.width
            anchors.right: glossLabel.visible ? glossLabel.left : tail.left
            anchors.rightMargin: 8
            height: 1
            color: root._lit || root.expanded ? Tone.guideLit : Tone.guide
            Behavior on color {
                ColorAnimation { duration: Tone.quick }
            }
        }

        // the line's Japanese gloss, its seal beside the Latin name
        Label {
            id: glossLabel
            // where the name starts, from its margins: mirrored, name.x depends on this label
            readonly property real nameLeft: (number.visible ? number.anchors.leftMargin + number.width
                : mark.visible ? mark.anchors.leftMargin + mark.width : 0) + name.anchors.leftMargin
            // the seal is ornament: it gives its room up to a name that needs it
            visible: root.gloss !== "" && root._engraved && UiPreferences.showJapaneseGloss
                && name.implicitWidth <= body.width - nameLeft - implicitWidth - tail.width - (tail.width > 0 ? 8 : 0) - 6
            anchors.right: tail.left
            anchors.rightMargin: tail.width > 0 ? 8 : 0
            anchors.verticalCenter: parent.verticalCenter
            text: root.gloss
            typeRole: "caption"
            font.pixelSize: root.folder || root.numeral !== "" ? 12 : 11
            font.letterSpacing: 1
            ink: root.selected || root.holdsSelection || (root.folder && root.expanded) ? Tone.accent : root._lit ? Lithic.fg2 : Lithic.fg3
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
        }

        Item {
            id: tail
            anchors.right: parent.right
            anchors.rightMargin: root._engraved ? 10 : root._edgeGap + 12
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: root._seg ? -root.after / 2 : 0
            width: Math.max(fold.visible ? fold.width : 0, count.visible ? count.implicitWidth : 0, out.visible ? out.width : 0, dot.visible ? dot.width : 0)
            height: parent.height

            Label {
                id: count
                visible: root.trailing.length > 0 && !root.notch && !fold.visible
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.trailing
                typeRole: root._engraved ? "monoSm" : "detail"
                inkRole: "fg3"
                // a shut folder says how much it holds; an open one shows it instead
                opacity: !root.expanded ? 1 : root._lit ? 0.6 : 0
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            }
            // Material's expandable item: the chevron sits in a round holder that fills as it opens
            CutRect {
                visible: fold.visible && root._seg
                anchors.centerIn: fold
                width: root._s.size.iconPlaqueSmall
                height: width
                cut: width / 2
                fill: root.expanded ? Lithic.field : Lithic.alpha(Lithic.field, 0)
                ChiselColorBehavior on fill {}
            }
            Glyph {
                id: fold
                visible: root.folder && !root._engraved
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                name: "expand_more"
                size: Math.min(20, root._s.size.navIcon)
                ink: root._seg ? (root._on ? root._onInk : Lithic.fg2) : root.ink
                rotation: root.expanded ? 180 : 0
                ChiselNumberBehavior on rotation { duration: Lithic.style.motion.select; mark: true }
            }
            Glyph {
                id: out
                visible: root.trailingGlyph.length > 0
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                name: root.trailingGlyph
                size: root._engraved ? 14 : 18
                ink: Lithic.fg3
                opacity: root._lit ? 1 : 0.6
            }
            CutRect {
                id: dot
                visible: root.notch
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                width: 8
                height: 8
                cut: width / 2
                fill: Tone.accent
                SequentialAnimation on scale {
                    running: dot.visible && !Lithic.reduceMotion
                    loops: 3
                    NumberAnimation { from: 1; to: 1.5; duration: 420; easing.type: Easing.OutCubic }
                    NumberAnimation { from: 1.5; to: 1; duration: 520; easing.type: Easing.InOutCubic }
                }
            }
        }
    }
}
