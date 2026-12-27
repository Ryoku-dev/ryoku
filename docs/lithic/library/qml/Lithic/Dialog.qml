import QtQuick
import QtQuick.Controls as C
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Dialog {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    default property alias bodyData: bodyHost.data
    property real dialogWidth: root._s.size.dialogWidth
    property bool compact: false
    property var actions: []
    property Item opener: null
    property string previewState: ""
    property bool previewEmbedded: false
    property real slideOffset: 0

    signal actionTriggered(int index)

    component DialogPlane: CutRect {
        fill: Lithic.paint("dialog", root._s)
        strokeColor: Lithic.paint("dialogStroke", root._s)
        strokeWidth: root._s.size.hairline
        part: "dialog"
        shadow: "dialog"
    }

    modal: !previewEmbedded
    dim: !previewEmbedded
    focus: true
    padding: compact ? LithicTokens.space.s4 : root._s.size.dialogPadding
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside
    width: parent
           ? Math.min(dialogWidth, Math.max(0, parent.width - root._s.size.dialogMargin * 2))
           : dialogWidth
    height: implicitHeight
    x: parent ? (parent.width - width) / 2 : 0
    // centred while it opens, then the top holds as the body grows, rising only to keep the bottom margin
    y: parent ? Math.max(root._s.size.dialogMargin,
                         Math.min(_holdTop ? _top : (parent.height - height) / 2,
                                  parent.height - height - root._s.size.dialogMargin)) : 0
    property bool _holdTop: false
    property real _top: 0
    implicitHeight: contentColumn.implicitHeight + topPadding + bottomPadding

    // the scrim is drawn with the dialog, so it moves on the dialog's own timeline
    C.Overlay.modal: Item {}

    // grows out of the opener the host names, else the button that had focus
    property Item _source: null
    property rect _sourceRect: Qt.rect(0, 0, 0, 0)
    property real _sourceCut: 0
    property color _sourceFill: "transparent"
    property real _t: 1
    property int _span: 0
    property bool _closing: false
    readonly property var _morphEase: Spatial.curve(Lithic.style.motion.curveMorph)
    readonly property bool _anchored: _source !== null
    readonly property real _m: _anchored ? _morphEase(_t) : 1
    readonly property bool _morphing: _anchored && visible && _t < 1
    readonly property Item _popupItem: contentFrame.parent

    function _isButton(item) {
        return typeof item.clicked === "function" && item.pressed !== undefined;
    }

    function _morphSource(focused) {
        // the other styles open a dialog in its own place
        if (previewEmbedded || Lithic.reduceMotion || _s.look.layer)
            return null;
        const candidates = [opener, focused];
        for (let index = 0; index < candidates.length; ++index) {
            const item = candidates[index];
            if (!item || !item.visible || item.width <= 0 || item.height <= 0)
                continue;
            if (item.width > root._s.size.dialogWidth || item.height > root._s.size.plaqueHeight * 4)
                continue;
            if (item === opener || _isButton(item))
                return item;
        }
        return null;
    }

    function _measureSource() {
        const corner = _source.mapToItem(null, 0, 0);
        _sourceRect = Qt.rect(corner.x, corner.y, _source.width, _source.height);
        _sourceCut = (_source.controlCut !== undefined ? _source.controlCut : _s.corner.button) * Lithic.scaleOf(_source);
        const plate = _source.plate !== undefined ? Qt.color(_source.plate) : Qt.color("transparent");
        _sourceFill = plate.a > 0 ? plate : Lithic.alpha(plane.fill, 0);
    }

    readonly property var _face: {
        if (!_morphing || !_popupItem)
            return null;
        const from = {
            left: _sourceRect.x - _popupItem.x, top: _sourceRect.y - _popupItem.y,
            right: _sourceRect.x + _sourceRect.width - _popupItem.x, bottom: _sourceRect.y + _sourceRect.height - _popupItem.y,
            cut: _sourceCut
        };
        const to = { left: 0, top: 0, right: width, bottom: height, cut: plane._radius(plane.cut) };
        const face = Spatial.morph(from, to, _m, root._s.size.morphBow);
        face.from = from;
        return face;
    }

    // focus goes back to what opened the dialog, marked when the keys opened it; the popup has
    // usually restored it already, so the reason is set as well
    onClosed: {
        _holdTop = false
        _closing = false
        _source = null
        _t = 1
        const back = opener || _returnTo
        const before = _returnTo
        _returnTo = null
        if (!back || !back.enabled || !back.visible || back === contentColumn.Window.contentItem
                || Lithic.keysTaken(back, before))
            return
        const reason = _openedFromKeys ? Qt.TabFocusReason : Qt.OtherFocusReason
        back.forceActiveFocus(reason)
        if (back.focusReason !== undefined)
            back.focusReason = reason
    }
    // open on the content's declared focus, else the first control; focus left by a past open is dropped
    onOpened: {
        _top = parent ? (parent.height - height) / 2 : 0
        _holdTop = true
        if (!previewEmbedded)
            _focusFirstControl()
    }
    // the control that opened it still holds focus here, so its mark says whether the keys did
    onAboutToShow: {
        const opening = contentColumn.Window.activeFocusItem
        // reopened while shutting, so it turns round from where it is
        const reopening = _closing
        _closing = false
        if (!reopening) {
            _openedFromKeys = !!opening && opening.visualFocus === true
            _returnTo = opening
            _source = _morphSource(opening)
            _t = _source ? 0 : 1
        }
        if (_source)
            _measureSource()
        _span = Math.round(Lithic.duration(Lithic.style.motion.morph) * (1 - _t))
    }
    onAboutToHide: {
        _closing = true
        if (_source && _source.visible)
            _measureSource()
        _span = Math.round(Lithic.duration(Lithic.style.motion.morph) * _t)
    }
    property bool _openedFromKeys: false
    property Item _returnTo: null

    property Item _ownFocus: null
    property bool _ownFocusRead: false

    function _focusFirstControl() {
        if (!_ownFocusRead) {
            _ownFocusRead = true
            const focused = contentColumn.Window.activeFocusItem
            for (let item = focused; item; item = item.parent) {
                if (item === contentColumn) {
                    _ownFocus = focused
                    break
                }
            }
        }
        const target = _ownFocus && _ownFocus.visible && _ownFocus.enabled
            ? _ownFocus : _firstTabStop(contentColumn)
        if (!target)
            return
        const reason = _openedFromKeys || (opener && opener.visualFocus) ? Qt.TabFocusReason : Qt.OtherFocusReason
        target.forceActiveFocus(reason)
        // a control that kept the popup's focus from an earlier open is focused already, so its reason is set too
        if (target.focusReason !== undefined)
            target.focusReason = reason
    }

    function _firstTabStop(item) {
        for (let index = 0; index < item.children.length; ++index) {
            const child = item.children[index]
            if (!child.visible || !child.enabled)
                continue
            if (child.activeFocusOnTab)
                return child
            const inner = _firstTabStop(child)
            if (inner)
                return inner
        }
        return null
    }

    // Qt leaves focus on a control that hides, drops it to the popup when one goes away, or hands it
    // to the page under a modal dialog when the focused action is rebuilt away; move it back in
    readonly property Item _activeItem: contentColumn.Window.activeFocusItem
    readonly property bool _focusStranded: opened && !previewEmbedded && _activeItem !== null
        && (_activeItem === _popupItem || (_inside(_activeItem) && !_activeItem.visible)
            || (modal && !_inOverlay(_activeItem)))
    on_FocusStrandedChanged: {
        if (_focusStranded)
            Qt.callLater(_rehomeFocus, _openedFromKeys || _activeItem.visualFocus === true)
    }

    function _inside(item) {
        for (let current = item; current; current = current.parent) {
            if (current === contentColumn)
                return true
        }
        return false
    }

    // what a modal dialog may hold focus in (itself, a menu or dialog it opens) lives in the window's
    // overlay, the popup item's parent while it shows; when that is unknown, focus counts as inside
    function _inOverlay(item) {
        const overlay = _popupItem ? _popupItem.parent : null
        if (!overlay)
            return true
        for (let current = item; current; current = current.parent) {
            if (current === overlay)
                return true
        }
        return false
    }

    function _rehomeFocus(fromKeys) {
        if (!_focusStranded)
            return
        const first = _firstTabStop(contentColumn)
        if (!first)
            return
        const reason = fromKeys ? Qt.TabFocusReason : Qt.OtherFocusReason
        first.forceActiveFocus(reason)
        if (first.focusReason !== undefined)
            first.focusReason = reason
    }

    background: Item {
        id: backgroundItem

        Rectangle {
            visible: root.modal && !root.previewEmbedded && !!root._popupItem && !!root._popupItem.parent
            x: root._popupItem ? -root._popupItem.x : 0
            y: root._popupItem ? -root._popupItem.y : 0
            width: root._popupItem && root._popupItem.parent ? root._popupItem.parent.width : 0
            height: root._popupItem && root._popupItem.parent ? root._popupItem.parent.height : 0
            color: Lithic.scrim
            opacity: root._anchored ? 0.94 * root._m : 1
            // the card grows from a smaller or larger scale, and the scrim scaled with it showed a
            // square dark box inside the window; the inverse scale about the card's centre keeps it whole
            transform: Scale {
                origin.x: root._popupItem ? root._popupItem.x + root._popupItem.width / 2 : 0
                origin.y: root._popupItem ? root._popupItem.y + root._popupItem.height / 2 : 0
                xScale: root.scale > 0 ? 1 / root.scale : 1
                yScale: xScale
            }
        }

        DialogPlane {
            id: plane
            width: parent.width
            height: parent.height
            visible: !root._morphing
            transform: Translate { y: root.slideOffset }
        }

        Loader {
            active: root._morphing
            sourceComponent: Component {
                SpatialShape {
                    readonly property var face: root._face
                    readonly property var box: face
                        ? { left: face.left, top: face.top, right: face.right, bottom: face.bottom }
                        : { left: 0, top: 0, right: 0, bottom: 0 }
                    readonly property real corner: !face ? 0 : plane.rounded
                        ? Lithic.cornerRadius(face.cut, box.right - box.left, box.bottom - box.top, plane._design)
                        : face.cut
                    readonly property var inner: Spatial.inset(box, corner, root._s.size.hairline, plane.rounded)
                    width: root.width
                    height: root.height
                    fill: Lithic.mix(root._sourceFill, plane.fill, root._m)
                    strokeColor: Lithic.alpha(plane.strokeColor, root._m)
                    path: face ? Spatial.outline(box, corner, face.bow, face.soften, plane.rounded) : ""
                    innerPath: face ? Spatial.outline(inner.box, inner.cuts, face.bow, face.soften, plane.rounded) : ""
                }
            }
        }

        // the real opener stays hidden in place until the card comes back into it
        Item {
            // a clip of no height clips nothing in Qt
            visible: root._morphing && height >= 0.5
            x: root._sourceRect.x - (root._popupItem ? root._popupItem.x : 0)
            y: root._sourceRect.y - (root._popupItem ? root._popupItem.y : 0)
            width: root._sourceRect.width
            height: root._sourceRect.height * Spatial.openerShown(root._m)
            clip: true

            ShaderEffectSource {
                width: root._sourceRect.width
                height: root._sourceRect.height
                sourceItem: root._source
                hideSource: root._anchored && root.visible
                live: root._morphing
            }
        }
    }

    contentItem: Item {
        id: contentFrame
        implicitWidth: contentColumn.implicitWidth
        implicitHeight: contentColumn.implicitHeight
        transform: Translate { y: root.slideOffset }

        Item {
            id: faceClip
            readonly property var face: root._face
            x: face ? face.left - root.leftPadding : 0
            y: face ? face.top - root.topPadding : 0
            width: face ? face.right - face.left : contentFrame.width
            height: face ? face.bottom - face.top : contentFrame.height
            clip: root._morphing

            Column {
                id: contentColumn
                x: faceClip.face ? faceClip.face.left - faceClip.x : 0
                y: faceClip.face ? faceClip.face.top - faceClip.y : 0
                width: contentFrame.width
                spacing: 0

                RevealBand {
                    visible: root.title.length > 0
                    width: parent.width
                    active: root._morphing
                    shown: Spatial.revealed(root._m, 0.53)

                    Label {
                        width: parent.width
                        text: root.title
                        typeRole: root.compact || root._s.look.layer ? "section" : "sentence"
                        ink: Lithic.paint("dialogTitle", root._s)
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                    }
                }

                Item {
                    visible: root.title.length > 0
                    width: parent.width
                    height: !visible ? 0 : root.compact ? LithicTokens.space.s2 : root._s.size.dialogTitleGap
                }

                RevealBand {
                    width: parent.width
                    active: root._morphing
                    shown: Spatial.revealed(root._m, 0.63)

                    Item {
                        id: bodyHost
                        width: parent.width
                        implicitWidth: children.length > 0 ? children[0].implicitWidth : 0
                        implicitHeight: children.length > 0 ? children[0].implicitHeight : 0
                    }
                }

                Item {
                    visible: root.actions.length > 0
                    width: parent.width
                    height: !visible ? 0 : root.compact ? LithicTokens.space.s3 : root._s.size.dialogActionsGap
                }

                RevealBand {
                    visible: root.actions.length > 0
                    width: parent.width
                    active: root._morphing
                    shown: Spatial.revealed(root._m, 0.74)

                    Row {
                        id: actionRow
                        width: root.compact || root._s.look.layer ? implicitWidth : parent.width
                        anchors.right: parent.right
                        spacing: root._s.size.dialogActionGap

                        Repeater {
                            model: root.actions
                            delegate: Plaque {
                                required property var modelData
                                required property int index
                                text: modelData.text || ""
                                glyph: modelData.glyph || ""
                                kind: modelData.kind || "quiet"
                                small: root.compact || !!modelData.small
                                busy: !!modelData.busy
                                enabled: modelData.enabled === undefined || !!modelData.enabled
                                previewState: root.previewState
                                onClicked: {
                                    root.actionTriggered(index)
                                    if (modelData.closeOnTrigger === undefined || modelData.closeOnTrigger)
                                        root.close()
                                }
                            }
                        }
                    }
                }

                // Ctrl+Z inside the dialog goes to the host's undo; a text field holding the caret keeps
                // its own undo, because it claims the key before shortcuts are asked
                Shortcut {
                    sequences: [StandardKey.Undo]
                    enabled: root.opened && typeof Lithic.undo === "function"
                    onActivated: Lithic.undo()
                }
            }
        }

        // a moving card takes no clicks, Escape or a press outside still turn it back
        MouseArea {
            anchors.fill: parent
            enabled: root._morphing
            visible: enabled
            hoverEnabled: true
            acceptedButtons: Qt.AllButtons
        }
    }

    // only an embedded preview puts the plane in the parent: a dialog parented to the window's
    // overlay would otherwise leave this hidden item there, and the overlay, shown while it has any
    // child, then takes every press in the window after the dialog closes
    DialogPlane {
        id: previewPlane
        parent: root.previewEmbedded && root.parent ? root.parent : null
        visible: root.previewEmbedded
        x: root.x
        y: root.y
        width: root.width
        height: root.implicitHeight
        z: 100
    }

    StateGroup {
        states: State {
        name: "preview"
        when: root.previewEmbedded
        ParentChange {
            target: contentColumn
            parent: previewPlane
            x: root.leftPadding
            y: root.topPadding
            width: previewPlane.width - root.leftPadding - root.rightPadding
        }
        PropertyChanges {
            target: contentColumn
            visible: true
            enabled: true
        }
    }
        }

    enter: Transition {
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "_t"
                to: 1
                duration: root._anchored ? root._span : 0
            }
            NumberAnimation {
                target: root
                property: "opacity"
                from: root._anchored ? 1 : 0
                to: 1
                duration: root._anchored ? 0 : Lithic.duration(root._s.look.layer ? Lithic.style.motion.effects : Lithic.style.motion.dialogIn)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curveTint
            }
            NumberAnimation {
                target: root
                property: "scale"
                from: Lithic.reduceMotion ? 1 : root._s.size.dialogScaleRatio
                to: 1
                duration: root._s.size.dialogScaleRatio === 1 ? 0 : Lithic.duration(Lithic.style.motion.dialogIn)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curveOpen
            }
            NumberAnimation {
                target: root
                property: "slideOffset"
                from: root._anchored || root._s.look.layer ? 0 : root._s.size.dialogEnterTravel
                to: 0
                duration: root._anchored ? 0 : Lithic.duration(Lithic.style.motion.dialogIn)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
        }
    }

    exit: Transition {
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "_t"
                to: 0
                duration: root._anchored ? root._span : 0
            }
            NumberAnimation {
                target: root
                property: "opacity"
                from: 1
                to: root._anchored ? 1 : 0
                duration: root._anchored ? 0 : Lithic.duration(Lithic.style.motion.dialogOut)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
            NumberAnimation {
                target: root
                property: "slideOffset"
                from: 0
                to: root._anchored || root._s.look.layer ? 0 : root._s.size.dialogExitTravel
                duration: root._anchored ? 0 : Lithic.duration(Lithic.style.motion.dialogOut)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
        }
    }
}
