import QtQuick
import QtQuick.Effects
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Popup {
    id: root

    property Item anchorItem: null
    property Item opener: null
    property Item toggleItem: null
    property string previewState: ""
    property bool previewEmbedded: false
    property string placementSide: "vertical"
    property point placementPosition: Qt.point(0, 0)
    property bool openAbove: false
    // hands focus to a menu inside on open; a host that focuses the menu itself
    // (a Picker on its current choice) turns it off
    property bool menuFocus: true
    // a host whose opener can take a key without showing the mark (a Picker focused by a
    // click, then opened with Down) says the keys opened it, so focus comes back marked
    property bool keysOpened: false
    property bool _markOpener: false
    readonly property bool lithicPopoverMarker: true
    readonly property var _s: Lithic.style
    // Lithic unfolds from its anchor's edge under a mask; the others fade in while they grow
    readonly property bool _unfolds: _s.look.open === "unfold"

    property string _edge: "bottom"
    property real _reveal: 0
    property real _bend: 1
    property real _p: 1
    property real _fromReveal: 0
    property real _toReveal: 1
    property real _fromBend: 1
    property int _span: 0
    readonly property var _openEase: Spatial.curve(Lithic.style.motion.curveOpen)
    readonly property var _closeEase: Spatial.curve(Lithic.style.motion.curveClose)
    readonly property bool _moving: visible && !previewEmbedded && _unfolds && _reveal < 1

    function _turn(open) {
        const to = open ? 1 : 0
        const midFlight = _reveal > 0 && _reveal < 1
        _fromReveal = _reveal
        _fromBend = midFlight ? _bend : (open ? 1 : -1)
        _toReveal = to
        _p = 0
        _span = Math.round(Lithic.duration(open ? Lithic.style.motion.dropdownIn : Lithic.style.motion.dropdownOut)
                           * Math.sqrt(Math.abs(to - _fromReveal)))
        _step()
    }
    function _step() {
        const opening = _toReveal > _fromReveal
        const eased = (opening ? _openEase : _closeEase)(_p)
        _reveal = _fromReveal + (_toReveal - _fromReveal) * eased
        _bend = Spatial.bendAt(eased, _fromBend, opening ? 1 : -1)
    }
    on_PChanged: _step()

    // A dropdown's outside press only closes it, as each style's own menus do; without this it
    // also landed on whatever was under the pointer. A field that keeps typing leaves it off.
    property bool dismissOnly: false

    padding: 0
    modal: dismissOnly && !previewEmbedded
    dim: false
    focus: true
    // Let the button handle a second tap. Otherwise the outside press closes
    // this popup before the button gets its release and opens it again. A
    // dismissOnly popover blocks the press and closes on the release: closed
    // on the press with no exit motion (Adwaita, reduced motion), Qt lets the
    // press through to the item under it.
    closePolicy: T.Popup.CloseOnEscape | (modal ? T.Popup.CloseOnReleaseOutside
        : T.Popup.CloseOnPressOutside | (toggleItem ? T.Popup.CloseOnPressOutsideParent : 0))
    Binding {
        target: root
        property: "parent"
        when: !!root.toggleItem && !root.previewEmbedded
        value: root.toggleItem
    }

    function toggle() {
        if (visible && _toReveal === 1)
            close()
        else
            open()
    }

    implicitWidth: liveContent.implicitWidth
    implicitHeight: liveContent.implicitHeight
    property var _placement: null
    width: _placement ? _placement.width : implicitWidth
    height: _placement ? _placement.height : implicitHeight

    function calculatePlacement() {
        if (!anchorItem || !parent)
            return null
        const window = liveContent.Window.window
        const viewport = !previewEmbedded && window ? window.contentItem : parent
        const origin = viewport.mapToItem(parent, 0, 0)
        const point = anchorItem.mapToItem(parent, 0, 0)
        const gap = root._s.size.popoverAnchorGap
        const margin = LithicTokens.size.popoverAnchorGap
        const leftEdge = origin.x + margin
        const rightEdge = origin.x + viewport.width - margin
        const topEdge = origin.y + margin
        const bottomEdge = origin.y + viewport.height - margin
        const placedWidth = Math.min(implicitWidth, Math.max(0, rightEdge - leftEdge))
        const clampX = x => Math.max(leftEdge, Math.min(x, rightEdge - placedWidth))
        if (placementSide === "right") {
            const right = point.x + anchorItem.width + gap
            const rightRoom = Math.max(0, rightEdge - right)
            const leftRoom = Math.max(0, point.x - gap - leftEdge)
            const placedLeft = implicitWidth > rightRoom
                               && (implicitWidth <= leftRoom || leftRoom > rightRoom)
            const sideWidth = Math.min(implicitWidth, placedLeft ? leftRoom : rightRoom)
            const placedX = placedLeft ? point.x - gap - sideWidth : right
            const placedHeight = Math.min(implicitHeight, Math.max(0, bottomEdge - topEdge))
            return {
                x: placedX,
                y: Math.max(topEdge, Math.min(point.y + (anchorItem.height - placedHeight) / 2,
                                             bottomEdge - placedHeight)),
                width: sideWidth,
                height: placedHeight,
                above: false,
                edge: placedLeft ? "left" : "right"
            }
        }
        const below = point.y + anchorItem.height + gap
        const belowRoom = Math.max(0, bottomEdge - below)
        const aboveRoom = Math.max(0, point.y - gap - topEdge)
        const placedAbove = implicitHeight > belowRoom
                            && (implicitHeight <= aboveRoom || aboveRoom > belowRoom)
        const placedHeight = Math.min(implicitHeight, placedAbove ? aboveRoom : belowRoom)
        return {
            x: clampX(point.x),
            y: placedAbove ? point.y - gap - placedHeight : below,
            width: placedWidth,
            height: placedHeight,
            above: placedAbove,
            edge: placedAbove ? "top" : "bottom"
        }
    }

    function placeAtAnchor() {
        const placement = calculatePlacement()
        if (!placement)
            return
        _placement = placement
        openAbove = placement.above
        _edge = placement.edge
        placementPosition = Qt.point(placement.x, placement.y)
        x = placement.x
        y = placement.y
    }

    function closeOtherPopovers() {
        if (!parent)
            return
        const siblings = parent.data
        for (let index = 0; index < siblings.length; ++index) {
            const other = siblings[index]
            if (other !== root && "lithicPopoverMarker" in other
                    && other.lithicPopoverMarker && other.opened)
                other.close()
        }
    }

    onAboutToShow: {
        closeOtherPopovers()
        placeAtAnchor()
        _markOpener = keysOpened || (opener !== null && opener.visualFocus === true)
        _turn(true)
    }
    onAboutToHide: _turn(false)
    onOpened: {
        placeAtAnchor()
        if (menuFocus)
            _focusMenu()
    }

    // A menu inside the popover takes focus on its first enabled item, so the
    // arrows and Return reach it; focus already elsewhere in the content stays where
    // it is. Only a popover the keys opened shows the keyboard ring there; the opener
    // has lost focus to the popup by now, so the mark comes from before it opened.
    function _focusMenu() {
        const menu = _findMenu(liveContent)
        const window = liveContent.Window.window
        for (let item = window ? window.activeFocusItem : null; item; item = item.parent) {
            if (item === menu)
                break
            if (item === liveContent)
                return
        }
        if (menu) {
            const current = Array.isArray(menu.items)
                            ? menu.items.findIndex(entry => entry.checked && !entry.disabled && !entry.divider) : -1
            menu.focusItem(current, _markOpener)
        }
    }

    function _findMenu(item) {
        for (let index = 0; index < item.children.length; ++index) {
            const child = item.children[index]
            if (typeof child.focusItem === "function" && typeof child.moveFocus === "function")
                return child
            const nested = _findMenu(child)
            if (nested)
                return nested
        }
        return null
    }
    // focus goes back to the opener, marked when the keys opened the popover; the popup has
    // usually restored it already with an unmarked reason, so the reason is set as well
    onClosed: {
        if (!opener || !opener.enabled)
            return
        // A second control may already have taken focus during the exit.
        const window = opener.Window.window
        const active = window ? window.activeFocusItem : null
        if (active && active !== window.contentItem && active !== toggleItem && !opener.activeFocus)
            return
        const reason = _markOpener ? Qt.TabFocusReason : Qt.OtherFocusReason
        opener.forceActiveFocus(reason)
        if (opener.focusReason !== undefined)
            opener.focusReason = reason
    }
    onWidthChanged: {
        if (visible || previewEmbedded)
            Qt.callLater(placeAtAnchor)
    }
    onHeightChanged: {
        if (visible || previewEmbedded)
            Qt.callLater(placeAtAnchor)
    }
    onPreviewEmbeddedChanged: {
        if (previewEmbedded)
            Qt.callLater(placeAtAnchor)
    }
    onPlacementSideChanged: placeAtAnchor()
    onImplicitWidthChanged: {
        if (visible || previewEmbedded)
            placeAtAnchor()
    }
    onImplicitHeightChanged: {
        if (visible || previewEmbedded)
            placeAtAnchor()
    }

    background: Item {
        SpatialShape {
            id: unfoldShape
            width: root.width
            height: root.height
            visible: root._moving
            fill: "white"
            path: root._moving
                  ? Spatial.dropdown(width, height, root._reveal, root._bend,
                                     LithicTokens.cut.overlay * Lithic.scaleOf(unfoldShape),
                                     _s.size.dropdownCrest, root._edge)
                  : ""
        }
        ShaderEffectSource {
            id: unfoldMask
            sourceItem: unfoldShape
            hideSource: true
            live: root._moving
            visible: false
        }
    }

    contentItem: Item {
        id: liveContent
        implicitWidth: children.length > 0 ? children[0].implicitWidth : 0
        implicitHeight: children.length > 0 ? children[0].implicitHeight : 0
        enabled: root.previewEmbedded || root.opened
        // Qt's software renderer draws no shader effect, so a host on it gets the content unmasked
        layer.enabled: root._moving && GraphicsInfo.api !== GraphicsInfo.Software
        layer.effect: MultiEffect {
            maskEnabled: true
            maskSource: unfoldMask
            maskThresholdMin: 0.5
            maskSpreadAtMin: 1
        }
    }

    Binding {
        target: liveContent.children.length > 0 ? liveContent.children[0] : null
        property: "height"
        value: liveContent.height
        when: root.visible || root.previewEmbedded
        restoreMode: Binding.RestoreBindingOrValue
    }

    Binding {
        target: liveContent.children.length > 0 ? liveContent.children[0] : null
        property: "width"
        value: liveContent.width
        when: root.visible || root.previewEmbedded
        restoreMode: Binding.RestoreBindingOrValue
    }

    // in the parent only for an embedded preview: a hidden item left in the window's overlay keeps
    // the overlay shown, and it then takes every press in the window
    Item {
        id: previewHost
        parent: root.previewEmbedded && root.parent ? root.parent : null
        visible: root.previewEmbedded
        x: root.placementPosition.x
        y: root.placementPosition.y
        width: root.width
        height: root.height
        z: 100
    }

    StateGroup {
        states: State {
        name: "preview"
        when: root.previewEmbedded
        ParentChange {
            target: liveContent
            parent: previewHost
            x: 0
            y: 0
            width: previewHost.width
            height: previewHost.height
        }
        PropertyChanges {
            target: liveContent
            visible: true
            enabled: true
        }
    }
        }

    // it grows from the corner or the side that meets its anchor
    transformOrigin: placementSide === "right" ? (_edge === "left" ? T.Popup.Right : T.Popup.Left)
        : openAbove ? T.Popup.BottomLeft : T.Popup.TopLeft

    component Grown: NumberAnimation {
        target: root
        property: "scale"
        duration: root._unfolds ? 0 : Lithic.duration(Lithic.style.motion.menuIn)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curveMark
    }
    component Faded: NumberAnimation {
        target: root
        property: "opacity"
        duration: root._unfolds ? 0 : Lithic.duration(Lithic.style.motion.menuOut)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curveTint
    }

    enter: Transition {
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "_p"
                from: 0
                to: 1
                duration: root._unfolds ? root._span : 0
            }
            Grown { from: root._unfolds || Lithic.reduceMotion ? 1 : root._s.size.openScaleRatio; to: 1 }
            Faded { from: root._unfolds ? 1 : 0; to: 1 }
        }
    }

    // the exit keeps the popover whole for the mask, or fades and shrinks it
    exit: Transition {
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "_p"
                from: 0
                to: 1
                duration: root._unfolds ? root._span : 0
            }
            Grown { to: root._unfolds || Lithic.reduceMotion ? 1 : root._s.size.openScaleRatio; easing.bezierCurve: Lithic.curveTint; duration: root._unfolds ? 0 : Lithic.duration(Lithic.style.motion.menuOut) }
            Faded { to: root._unfolds ? 1 : 0 }
        }
    }

    Component.onCompleted: {
        if (previewEmbedded)
            Qt.callLater(placeAtAnchor)
    }

    Connections {
        target: root.anchorItem
        ignoreUnknownSignals: true
        function onXChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
        function onYChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
        function onWidthChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
        function onHeightChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
    }

    Connections {
        target: root.parent
        ignoreUnknownSignals: true
        function onWidthChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
        function onHeightChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
    }

    Connections {
        target: liveContent.Window.window
        ignoreUnknownSignals: true
        function onWidthChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
        function onHeightChanged() { if (root.visible || root.previewEmbedded) root.placeAtAnchor() }
    }
}
