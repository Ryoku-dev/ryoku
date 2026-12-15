import QtQuick
import QtQuick.Templates as T

T.ToolTip {
    id: root

    property Item anchorItem: null
    property bool previewOpen: false
    property string previewState: ""
    property bool openAbove: false
    property point placementPosition: Qt.point(0, 0)
    property real slideOffset: 0
    // the style of the scope the tooltip explains; its slide reads the look from it
    readonly property var _s: Lithic.styleOf(root.anchorItem)

    component TooltipPlane: CutRect {
        fill: Lithic.paint("tooltip")
        strokeColor: Lithic.paint("tooltipStroke")
        strokeWidth: LithicTokens.size.hairline
        part: "tooltip"
        shadow: "tooltip"
    }

    parent: anchorItem ? anchorItem.parent : null
    visible: !previewOpen && hover.hovered
    delay: Lithic.duration(Lithic.style.motion.tooltipDelay)
    timeout: -1
    padding: 0
    leftPadding: Lithic.style.size.tooltipPaddingHorizontal
    rightPadding: Lithic.style.size.tooltipPaddingHorizontal
    topPadding: Lithic.style.size.tooltipPaddingVertical
    bottomPadding: Lithic.style.size.tooltipPaddingVertical
    implicitWidth: Math.min(Lithic.style.size.tooltipWidthMax,
                            contentItem.implicitWidth + leftPadding + rightPadding)
    implicitHeight: contentItem.implicitHeight + topPadding + bottomPadding
    closePolicy: T.Popup.NoAutoClose
    enabled: false

    function calculatePlacement() {
        if (!anchorItem || !parent || width <= 0 || height <= 0)
            return null
        const point = anchorItem.mapToItem(parent, 0, 0)
        const gap = Lithic.style.size.tooltipAnchorGap
        const below = point.y + anchorItem.height + gap
        const above = point.y - height - gap
        const placedAbove = below + height > parent.height && above >= 0
        return {
            x: Math.max(0, Math.min(point.x + (anchorItem.width - width) / 2,
                                    parent.width - width)),
            y: placedAbove ? above : Math.max(0, Math.min(below, parent.height - height)),
            above: placedAbove
        }
    }

    function placeAtAnchor() {
        const placement = calculatePlacement()
        if (!placement)
            return
        openAbove = placement.above
        placementPosition = Qt.point(placement.x, placement.y)
        x = placement.x
        y = placement.y
    }

    onAboutToShow: placeAtAnchor()
    onOpened: placeAtAnchor()
    onWidthChanged: {
        if (visible || previewOpen)
            placeAtAnchor()
    }
    onHeightChanged: {
        if (visible || previewOpen)
            placeAtAnchor()
    }
    onPreviewOpenChanged: {
        if (previewOpen)
            Qt.callLater(placeAtAnchor)
    }

    background: TooltipPlane {
        transform: Translate { y: root.slideOffset }
    }

    contentItem: Label {
        text: root.text
        typeRole: "caption"
        ink: Lithic.paint("tooltipInk")
        wrapMode: Text.Wrap
        transform: Translate { y: root.slideOffset }
    }

    TooltipPlane {
        id: previewPlane
        visible: root.previewOpen
        x: root.placementPosition.x
        y: root.placementPosition.y
        width: root.width
        height: root.height
        z: 100

        Label {
            x: root.leftPadding
            y: root.topPadding
            width: parent.width - root.leftPadding - root.rightPadding
            height: parent.height - root.topPadding - root.bottomPadding
            text: root.text
            typeRole: "caption"
            ink: Lithic.paint("tooltipInk")
            wrapMode: Text.Wrap
        }
    }

    Component.onCompleted: {
        root.followParent()
        if (previewOpen)
            Qt.callLater(placeAtAnchor)
    }

    HoverHandler {
        id: hover
        parent: root.anchorItem
        enabled: !!root.anchorItem && !root.previewOpen
    }

    enter: Transition {
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "opacity"
                from: 0
                to: 1
                duration: Lithic.duration(Lithic.style.motion.tooltipIn)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
            NumberAnimation {
                target: root
                property: "slideOffset"
                from: root._s.look.layer ? 0
                    : root.openAbove ? -Lithic.style.size.tooltipTravel : Lithic.style.size.tooltipTravel
                to: 0
                duration: Lithic.duration(Lithic.style.motion.tooltipIn)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
        }
    }

    Connections {
        target: root.anchorItem
        ignoreUnknownSignals: true
        function onXChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
        function onYChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
        function onWidthChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
        function onHeightChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
    }

    // set, not bound: while a window tears down, a binding on root.parent evaluates to
    // undefined whatever it guards with, and neither property takes undefined
    onParentChanged: root.followParent()
    function followParent() {
        const p = root.parent || null;
        previewPlane.parent = p;
        parentWatch.target = p;
    }

    Connections {
        id: parentWatch
        target: null
        ignoreUnknownSignals: true
        function onWidthChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
        function onHeightChanged() { if (root.visible || root.previewOpen) root.placeAtAnchor() }
    }
}
