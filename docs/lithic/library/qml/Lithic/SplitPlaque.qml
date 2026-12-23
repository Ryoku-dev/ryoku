import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root

    property string kind: "gold"
    property bool small: false
    property string glyph: ""
    property string text: ""
    property bool busy: false
    property bool menuOpen: false
    property string previewState: ""
    property string morePreviewState: ""
    property string accessibleName: text
    property string moreAccessibleName: Lithic.tr("More actions")

    signal mainClicked()
    signal moreClicked()

    readonly property var _s: Lithic.styleOf(root)
    readonly property real controlHeight: small ? _s.size.plaqueHeightSmall : _s.size.plaqueHeight
    readonly property real controlCut: Lithic.partCorner("button", width, height, _s)
    readonly property PlaqueRecipe _recipe: PlaqueRecipe { kind: root.kind; style: root._s; usable: root.enabled }
    readonly property color ink: _recipe.ink

    implicitWidth: mainSegment.implicitWidth + root._s.size.splitPlaqueGap + moreSegment.implicitWidth
    implicitHeight: controlHeight
    opacity: _recipe.opacity

    Accessible.role: Accessible.Grouping
    Accessible.name: accessibleName.length > 0 ? accessibleName : text

    component Segment: T.AbstractButton {
        id: segment

        property bool moreSegment: false
        property string segmentPreviewState: ""
        property string segmentGlyph: ""
        property string segmentText: ""
        property string segmentAccessibleName: segmentText
        property bool segmentBusy: false

        readonly property bool _hoverActive: enabled && (hovered || segmentPreviewState === "hover")
        readonly property bool _pressActive: enabled && (pressed || segmentPreviewState === "pressed")
        readonly property bool _focusActive: enabled && (visualFocus || segmentPreviewState === "focus")
        property real _held: _pressActive ? 1 : 0
        property real _facing: _hoverActive || _pressActive || (moreSegment && root.menuOpen) ? 1 : 0
        ChiselNumberBehavior on _held { duration: Lithic.style.motion.press }
        ChiselNumberBehavior on _facing { duration: Lithic.style.motion.press }

        hoverEnabled: true
        focusPolicy: Qt.StrongFocus
        leftPadding: moreSegment ? 0 : (root.small ? root._s.size.plaqueInsetSmall : root._s.size.plaqueInset)
        rightPadding: leftPadding
        implicitWidth: moreSegment
                       ? root._s.size.splitPlaqueMoreWidth
                       : implicitContentWidth + leftPadding + rightPadding
        implicitHeight: root.controlHeight

        Accessible.role: Accessible.Button
        Accessible.name: segmentAccessibleName

        HoverHandler { cursorShape: Qt.PointingHandCursor }

        background: Item {
            FocusRing {
                x: -outset
                y: -outset
                width: parent.width + outset * 2
                height: parent.height + outset * 2
                keyboardFocusVisible: segment._focusActive
                part: "button"
            }

            CutRect {
                anchors.fill: parent
                fill: root._recipe.fill(segment._hoverActive, segment._pressActive, segment._focusActive)
                strokeColor: root._recipe.stroke
                strokeWidth: root._recipe.strokeWidth
                part: "button"
                pressSource: segment
                pressInk: root.ink
                // the ends are a button's own, the two sides that face each other open up
                // under the pointer, and the menu's half turns round while its menu is open
                readonly property real _outer: partCut("button", "")
                readonly property real _inner: {
                    const rest = partCut("splitInner", "");
                    return rest + (partCut("splitInnerPress", "") - rest) * segment._facing;
                }
                cutTopLeft: segment.moreSegment ? _inner : _end
                cutBottomLeft: cutTopLeft
                cutTopRight: segment.moreSegment ? _end : _inner
                cutBottomRight: cutTopRight
                readonly property real _end: root._s.look.layer ? _outer
                    : _outer + (partCut("buttonPress", "") - _outer) * segment._held

                ChiselColorBehavior on fill {
                    duration: segment._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                }
            }
        }

        contentItem: Item {
            implicitWidth: segmentRow.implicitWidth
            implicitHeight: segmentRow.implicitHeight

            Row {
                id: segmentRow
                anchors.centerIn: parent
                spacing: (working.visible || glyphItem.visible) && labelItem.visible
                         ? (root.small ? root._s.size.plaqueGapSmall : root._s.size.plaqueGap)
                         : 0

                transform: Translate {
                    y: segment._pressActive ? Lithic.pressSink : 0
                    ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                }

                Working {
                    id: working
                    visible: segment.segmentBusy
                    active: segment.segmentBusy
                    // the glyph's slot, so a busy segment keeps its width
                    width: size
                    size: root.small ? root._s.size.plaqueIconSmall : root._s.size.plaqueIcon
                    ink: root.ink
                    body: Lithic.hoverInk(root.ink)
                }

                Glyph {
                    id: glyphItem
                    visible: !segment.segmentBusy && segment.segmentGlyph.length > 0
                    width: visible ? (root.small ? root._s.size.plaqueIconSmall : root._s.size.plaqueIcon) : 0
                    height: width
                    name: segment.segmentGlyph
                    ink: root.ink
                    size: root.small ? root._s.size.plaqueIconSmall : root._s.size.plaqueIcon
                }
                Label {
                    id: labelItem
                    visible: segment.segmentText.length > 0
                    text: segment.segmentText
                    typeRole: "label"
                    ink: root.ink
                }
            }
        }
    }

    contentItem: Row {
        spacing: root._s.size.splitPlaqueGap

        Segment {
            id: mainSegment
            segmentText: root.text
            segmentGlyph: root.glyph
            segmentBusy: root.busy
            segmentPreviewState: root.previewState
            segmentAccessibleName: root.accessibleName
            enabled: root.enabled && !root.busy
            onClicked: root.mainClicked()
        }

        Segment {
            id: moreSegment
            moreSegment: true
            segmentGlyph: root.menuOpen ? "expand_less" : "expand_more"
            segmentPreviewState: root.morePreviewState
            segmentAccessibleName: root.moreAccessibleName
            enabled: root.enabled && !root.busy
            onClicked: root.moreClicked()
        }
    }
}
