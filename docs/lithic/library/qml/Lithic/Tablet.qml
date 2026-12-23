import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property alias title: root.text
    property string facts: ""
    property string claim: Lithic.tr("Idle")
    property string proof: ""
    property string tone: "idle"
    property real progress: 0
    property bool selected: false
    property bool compact: false
    property color pane: Lithic.stone1
    property Component mark: null
    property string actionText: ""
    property string actionKind: "line"
    property string actionGlyph: ""
    property bool actionBusy: false
    property string previewState: ""

    signal actionTriggered()
    signal primaryAction()

    readonly property bool stateHovered: enabled
        && (hovered || previewState === "hover")
    readonly property bool statePressed: enabled
        && (down || previewState === "pressed")
    readonly property bool stateFocused: visualFocus || previewState === "focus"
    readonly property bool actionVisible: actionText !== ""
        && (stateHovered || stateFocused)
    readonly property bool _layer: root._s.look.layer
    readonly property color titleInk: Lithic.paint(selected ? "rowOnInk" : "rowInk", root._s)
    readonly property color quietInk: _layer ? (selected ? titleInk : Lithic.fg2) : selected ? Lithic.fg2 : Lithic.fg3
    readonly property color claimInk: selected
        ? titleInk
        : tone === "idle" ? Lithic.fg2 : Lithic.stone(tone)
    // Lithic's chosen tone is a wash, so in a list the mark behind the row carries it alone
    readonly property bool _marked: !_layer && ListView.view !== null && ListView.view.highlightItem !== null
    readonly property color baseFill: selected ? (_marked ? "transparent" : Lithic.paint("rowOn", root._s))
        : _layer ? Lithic.paint("rowPlane", root._s) : Lithic.slab

    implicitWidth: root._s.size.listMedium
    implicitHeight: compact
        ? root._s.size.tabletHeightCompact
        : root._s.size.tabletHeight
    hoverEnabled: enabled
    focusPolicy: Qt.StrongFocus
    opacity: enabled ? 1 : Lithic.disabledOpacity
    Accessible.name: text
    Accessible.description: facts

    // keyboard focus lays the style's focus layer (Material's 0.10, none elsewhere); only
    // the strongest state shows
    readonly property real _focusLayer: stateFocused ? root._s.alpha.focusFill : 0

    HoverHandler { cursorShape: Qt.PointingHandCursor }

    background: CutRect {
        fill: root.statePressed
            ? Lithic.pressRow(root.baseFill)
            : root._focusLayer > (root.stateHovered ? root._s.alpha.hoverPlane : 0) ? Lithic.mix(root.baseFill, Lithic.fg, root._focusLayer)
            : root.stateHovered ? Lithic.hoverPlane(root.baseFill) : root.baseFill
        part: "row"
        pressSource: root
        pressInk: root.titleInk

        ChiselColorBehavior on fill {
            duration: root.stateHovered
                ? Lithic.style.motion.hoverIn
                : Lithic.style.motion.hoverOut
        }
    }

    contentItem: Item {
        Item {
            id: markHost
            x: root._s.size.tabletInsetLeft
            anchors.verticalCenter: parent.verticalCenter
            width: root._s.size.tabletMark
            height: root._s.size.tabletMark

            Loader {
                anchors.fill: parent
                sourceComponent: root.mark
            }
        }

        Column {
            id: copy
            x: markHost.x + markHost.width + root._s.size.tabletMarkGap
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, trailing.x - x - LithicTokens.space.s3)

            Label {
                width: parent.width
                text: root.text
                typeRole: "row"
                ink: root.titleInk
                maximumLineCount: 1
            }
            Label {
                width: parent.width
                text: root.facts
                typeRole: "caption"
                ink: root.quietInk
                maximumLineCount: 1
            }
        }

        Item {
            id: trailing
            anchors.right: parent.right
            anchors.rightMargin: root._s.size.tabletInsetRight
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(root._s.size.tabletTrailingMin,
                            Math.max(claimBlock.implicitWidth, action.implicitWidth))
            height: parent.height

            Column {
                id: claimBlock
                visible: !root.actionVisible
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter

                Label {
                    anchors.right: parent.right
                    text: root.claim
                    typeRole: "label"
                    ink: root.claimInk
                    horizontalAlignment: Text.AlignRight
                }
                Label {
                    anchors.right: parent.right
                    text: root.proof
                    typeRole: "caption"
                    numeric: true
                    ink: root.quietInk
                    horizontalAlignment: Text.AlignRight
                }
            }

            Plaque {
                id: action
                visible: root.actionVisible
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.actionText
                kind: root.actionKind
                glyph: root.actionGlyph
                small: true
                busy: root.actionBusy
                previewState: root.previewState
                onClicked: root.actionTriggered()
            }
        }
    }

    Notch {
        anchors.left: parent.left
        anchors.top: parent.top
        visible: !root._layer || root.tone !== "idle"
        size: LithicTokens.cut.notch
        fill: root.tone === "idle" ? root.pane : Lithic.stone(root.tone)
    }

    // inside the plane's cut corners
    Blade {
        visible: root.tone === "becoming"
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: LithicTokens.cut.mid
        anchors.rightMargin: LithicTokens.cut.mid
        anchors.bottom: parent.bottom
        height: root._s.size.tabletProgress
        fraction: root.progress
        track: "transparent"
        fill: Lithic.lapis
    }

    FocusRing {
        x: -outset
        y: -outset
        width: root.width + outset * 2
        height: root.height + outset * 2
        keyboardFocusVisible: root.stateFocused
        part: "row"
    }

    TapHandler {
        acceptedButtons: Qt.LeftButton
        onDoubleTapped: root.primaryAction()
    }
    // Space selects; Return selects and opens, like a double tap and the web list's Enter
    Keys.onReturnPressed: event => root._open(event)
    Keys.onEnterPressed: event => root._open(event)
    function _open(event) {
        if (!visible) {
            event.accepted = false
            return
        }
        click()
        primaryAction()
    }
}
