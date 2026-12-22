import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root

    property string kind: "gold"
    property bool small: false
    property string glyph: ""
    property bool busy: false
    property string previewState: ""
    property string accessibleName: text

    readonly property real _scale: Lithic.scaleOf(root)
    readonly property var _s: Lithic.styleOf(root)
    // the part the style files shape it by
    property string part: "button"
    readonly property real controlCut: Lithic.partCorner(part, width / _scale, height / _scale, _s)
    readonly property real sideInset: (small ? _s.size.plaqueInsetSmall : _s.size.plaqueInset) * root._scale
    readonly property real glyphSize: small ? _s.size.plaqueIconSmall : _s.size.plaqueIcon
    readonly property real contentGap: (small ? _s.size.plaqueGapSmall : _s.size.plaqueGap) * root._scale
    readonly property bool _hoverActive: enabled && !busy && (hovered || previewState === "hover")
    readonly property bool _pressActive: enabled && !busy && (pressed || previewState === "pressed")
    readonly property bool _focusActive: enabled && (visualFocus || previewState === "focus")
    property real _held: _pressActive ? 1 : 0
    ChiselNumberBehavior on _held { duration: Lithic.style.motion.press }
    readonly property PlaqueRecipe _recipe: PlaqueRecipe { kind: root.kind; style: root._s; usable: root.enabled; iconOnly: root.part === "iconButton" }
    // an ink of the host's own, for a button on a plane that is not the page's
    property color tint: "transparent"
    readonly property color ink: tint.a > 0 ? tint : _recipe.ink
    // what a dialog it opens grows out of
    readonly property color plate: _recipe.base

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    leftPadding: sideInset
    rightPadding: sideInset
    implicitWidth: Math.max(_s.size.plaqueWidthMin * root._scale, implicitContentWidth + leftPadding + rightPadding)
    implicitHeight: (small ? _s.size.plaqueHeightSmall : _s.size.plaqueHeight) * root._scale
    opacity: _recipe.opacity

    Accessible.role: Accessible.Button
    Accessible.name: accessibleName.length > 0 ? accessibleName : text
    Accessible.description: busy ? Lithic.tr("Busy") : ""

    // Return and Enter press a focused plaque; a busy one swallows them, a hidden one (Qt keeps its focus) passes them on
    Keys.onReturnPressed: event => root._returnPressed(event)
    Keys.onEnterPressed: event => root._returnPressed(event)
    function _returnPressed(event) {
        if (!visible)
            event.accepted = false
        else if (!busy)
            click()
    }
    Keys.onPressed: function(event) {
        if (busy && event.key === Qt.Key_Space)
            event.accepted = true;
    }

    HoverHandler { enabled: !root.busy; cursorShape: Qt.PointingHandCursor }

    background: Item {
        implicitWidth: root.implicitWidth
        implicitHeight: root.implicitHeight

        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root._focusActive
            part: root.part
        }

        CutRect {
            anchors.fill: parent
            fill: root._recipe.fill(root._hoverActive, root._pressActive, root._focusActive)
            strokeColor: root._recipe.stroke
            strokeWidth: root._recipe.strokeWidth
            part: root.part
            partTo: root.part + "Press"
            morph: root._held
            pressSource: root.busy ? null : root
            pressInk: root.ink

            ChiselColorBehavior on fill {
                duration: root._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
            }
        }
    }

    contentItem: Item {
        implicitWidth: contentRow.implicitWidth
        implicitHeight: contentRow.implicitHeight

        Row {
            id: contentRow
            anchors.centerIn: parent
            spacing: (working.visible || glyphItem.visible) && labelItem.visible ? root.contentGap : 0

            transform: Translate {
                y: root._pressActive ? Lithic.pressSink * root._scale : 0
                ChiselNumberBehavior on y {
                    duration: Lithic.style.motion.press
                }
            }

            Working {
                id: working
                visible: root.busy
                active: root.busy
                // the glyph's slot, so a busy plaque keeps its width
                width: root.glyphSize * root._scale
                size: root.glyphSize * root._scale
                ink: root.ink
                body: Lithic.hoverInk(root.ink)
            }

            Glyph {
                id: glyphItem
                width: visible ? root.glyphSize * root._scale : 0
                height: root.glyphSize * root._scale
                visible: !root.busy && root.glyph.length > 0
                name: root.glyph
                ink: root.ink
                size: root.glyphSize
            }

            Label {
                id: labelItem
                visible: root.text.length > 0
                text: root.text
                typeRole: "label"
                ink: root.ink
            }
        }
    }

    MouseArea {
        anchors.fill: parent
        z: 10
        enabled: root.enabled && root.busy
        acceptedButtons: Qt.AllButtons
    }
}
