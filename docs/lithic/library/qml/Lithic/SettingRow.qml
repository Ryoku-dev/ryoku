import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property alias title: root.text
    property string detail: ""
    property bool changed: false
    property string unavailable: ""
    property bool highlighted: false
    property bool activatable: false
    property bool stacked: false
    property bool topAligned: false
    property bool first: false
    // the foot of its group: found from the rows beside it, or said by a host that wraps each row
    property bool last: {
        const rows = parent ? parent.children : [];
        let after = false;
        for (let index = 0; index < rows.length; ++index) {
            if (rows[index] === root)
                after = true;
            else if (after && rows[index].lithicRow === true && rows[index].visible)
                return false;
        }
        return true;
    }
    // what Lithic.inRow looks for: the controls inside draw their row size
    readonly property bool lithicRow: true
    readonly property bool _ruled: root._s.look.rows === "ruled"
    // the slab this row stands in: its rows run over the slab's inset, so their words keep in
    // line with everything else in it
    property Item _slab: null
    // where it stands in a run of rows, set by the slab
    property bool _heads: true
    property bool _foots: true
    readonly property real _bleed: _ruled || !_slab ? 0 : _slab.rowGroup ? _slab.inset : LithicTokens.space.s2
    // the plane reaches past the row's sides (into a row group's inset, or Lithic's hover margin),
    // so that strip takes the press too: it lit up and did nothing
    readonly property real _reach: _ruled ? LithicTokens.space.s2 : _bleed
    containmentMask: QtObject {
        function contains(point: point): bool {
            return point.x >= -root._reach && point.x < root.width + root._reach
                && point.y >= 0 && point.y < root.height;
        }
    }
    readonly property real _side: _ruled || _slab ? 0 : root._s.size.rowInset
    readonly property real _foot: _ruled ? 0 : root._s.size.rowPadding
    property color plane: Lithic.slab
    property string previewState: ""
    default property alias control: controlHost.data

    signal resetRequested()
    signal activated()

    readonly property bool _available: unavailable.length === 0
    readonly property real _gap: first ? 0 : _slab && _heads && !_ruled ? LithicTokens.space.s3 : root._s.size.settingsRowGap
    readonly property bool _hoverActive: (activatable || stacked) && _available && (hovered || previewState === "hover")
    readonly property bool _pressActive: activatable && _available && (down || previewState === "pressed")
    // A stacked group's keyboard ring encloses its child controls too.
    readonly property bool _focusActive: (focusPolicy !== Qt.NoFocus && (visualFocus || previewState === "focus"))
        || (stacked && _focusWithin && Window.activeFocusItem
            && (Window.activeFocusItem.focusReason === Qt.TabFocusReason
                || Window.activeFocusItem.focusReason === Qt.BacktabFocusReason))
        || (stacked && previewState === "focus")
    readonly property bool _focusWithin: {
        let item = Window.activeFocusItem;
        while (item) {
            if (item === root)
                return true;
            item = item.parent;
        }
        return false;
    }
    readonly property bool _resetShown: hovered || _focusWithin
                                        || previewState === "hover" || previewState === "focus"
    readonly property real _resetSlot: changed ? root._s.size.iconPlaqueSmall + LithicTokens.space.s2 : 0
    // a control that would leave the words a sliver (a long language's choices)
    // goes under them instead, as a stacked row's does
    readonly property bool _under: stacked || (width > 0 && controlHost.implicitWidth > 0
        && width - _side * 2 - _resetSlot - controlHost.implicitWidth
            - (_ruled ? LithicTokens.space.s4 : root._s.size.rowControlGap) < 180 * Lithic.scaleOf(root))
    readonly property real _textWidth: Math.max(0, width - _side * 2 - (_under ? 0
        : _resetSlot + controlHost.width + (controlHost.width > 0 ? (_ruled ? LithicTokens.space.s4 : root._s.size.rowControlGap) : 0)))
    readonly property real _copyHeight: Math.max(copy.implicitHeight,
        changed && _under ? root._s.size.iconPlaqueSmall : 0)
    readonly property real _rowMin: _ruled ? root._s.size.factsRowHeight : root._s.size.rowHeight
    readonly property real _boxHeight: _under
        ? Math.max(_rowMin, _copyHeight + LithicTokens.space.s3 + controlHost.height + _foot * 2)
        : Math.max(_rowMin, copy.implicitHeight + _foot * 2, controlHost.height + (_ruled ? 0 : LithicTokens.space.s2 * 2),
                   changed ? root._s.size.iconPlaqueSmall : 0)
    // ink over whatever the row lies on: the same tone as mixing it into `plane`, and still
    // right on a dialog or a toned slab
    readonly property color _hoverFill: Lithic.alpha(Lithic.fg, Lithic.style.alpha.hoverPlane)
    property real _spot: 0

    hoverEnabled: true
    focusPolicy: activatable ? Qt.StrongFocus : Qt.NoFocus
    implicitWidth: root._s.size.settingsMediumMax
    implicitHeight: _gap + _boxHeight
    leftPadding: 0
    rightPadding: 0
    topPadding: _gap
    bottomPadding: 0

    Accessible.role: activatable ? Accessible.Button : Accessible.Grouping
    Accessible.name: text
    Accessible.description: _available ? detail : unavailable

    onClicked: {
        if (activatable && _available)
            activated();
    }
    // only a row that acts takes Return; a key from a field inside the row goes on to the host
    Keys.onReturnPressed: event => root._returnPressed(event)
    Keys.onEnterPressed: event => root._returnPressed(event)
    function _returnPressed(event) {
        if (activeFocus && activatable && _available)
            activated();
        else
            event.accepted = false;
    }

    // the search spotlight shows once and fades; reduced motion holds it until the host clears it
    onHighlightedChanged: {
        spotFade.stop();
        if (!highlighted) {
            if (Lithic.reduceMotion)
                _spot = 0;
            return;
        }
        _spot = 1;
        if (!Lithic.reduceMotion)
            spotFade.start();
    }
    Component.onCompleted: {
        _findSlab();
        if (highlighted)
            highlightedChanged();
    }
    Component.onDestruction: if (_slab) _slab._leave(root)
    onVisibleChanged: if (_slab) _slab.scheduleArrange()
    // a column seats its rows after it says how tall it is
    onYChanged: if (_slab) _slab.scheduleArrange()
    function _findSlab() {
        for (let item = parent; item; item = item.parent)
            if (item.lithicSlab === true) {
                _slab = item;
                item._enter(root);
                return;
            }
    }

    // a reset hides its own button and a hidden item keeps the keys, so they move on to the row's control
    onChangedChanged: if (!changed && resetPlaque.activeFocus) _leaveReset()
    function _leaveReset() {
        const reason = resetPlaque.visualFocus ? Qt.TabFocusReason : Qt.OtherFocusReason;
        const next = resetPlaque.nextItemInFocusChain(true);
        const target = next && _within(next, controlHost) ? next
            : focusPolicy !== Qt.NoFocus ? root : next;
        if (!target || target === resetPlaque)
            return;
        target.forceActiveFocus(reason);
        if (target.focusReason !== undefined)
            target.focusReason = reason;
    }
    function _within(item, ancestor) {
        for (let it = item; it; it = it.parent) {
            if (it === ancestor)
                return true;
        }
        return false;
    }

    NumberAnimation {
        id: spotFade
        target: root
        property: "_spot"
        from: 1
        to: 0
        duration: Lithic.style.motion.highlight
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
    }

    HoverHandler { enabled: root.activatable; cursorShape: Qt.PointingHandCursor }

    background: Item {
        Rectangle {
            visible: !root.first && root._ruled
            x: 0
            y: Math.floor((root._gap - root._s.size.hairline) / 2)
            width: root.width
            height: root._s.size.hairline
            color: Lithic.vein
        }

        RowPlane {
            visible: !root._ruled
            x: -root._bleed
            y: root._gap
            width: root.width + root._bleed * 2
            height: root._boxHeight
            bare: !!root._slab && !root._slab.rowGroup
            first: root._slab ? root._heads : root.first
            last: root._slab ? root._foots : root.last
            acts: root.activatable
            hovered: root._hoverActive
            held: root._pressActive
            focused: root._focusActive
            pressSource: root.activatable ? root : null
        }

        // the search spotlight, over whatever the row lies on
        CutRect {
            visible: !root._ruled && opacity > 0
            opacity: root.previewState === "highlight" ? 1 : root._spot
            x: -root._bleed
            y: root._gap
            width: root.width + root._bleed * 2
            height: root._boxHeight
            part: "row"
            fill: Lithic.alpha(Lithic.sel, 0.16)
        }

        CutRect {
            id: rowPlane
            visible: root._ruled
            x: -LithicTokens.space.s2
            y: root._gap - LithicTokens.space.s1
            width: root.width + LithicTokens.space.s2 * 2
            height: root._boxHeight + LithicTokens.space.s1 * 2
            cut: LithicTokens.cut.small
            fill: root._pressActive ? Lithic.pressRow(root._hoverFill)
                : root._hoverActive ? root._hoverFill
                : Lithic.alpha(root._hoverFill, root.previewState === "highlight" ? 1 : root._spot)

            ChiselColorBehavior on fill {
                enabled: !spotFade.running
                duration: root._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
            }

            FocusRing {
                x: -outset
                y: -outset
                width: rowPlane.width + outset * 2
                height: rowPlane.height + outset * 2
                keyboardFocusVisible: root._focusActive && root._ruled
                cut: rowPlane.cut
            }
        }
    }

    contentItem: Item {
        implicitHeight: root._boxHeight

        Column {
            id: copy
            // an edge mirrors with the layout, x does not: right to left the words lay on the control
            anchors.left: parent.left
            anchors.leftMargin: root._side
            y: root._under || root.topAligned ? root._foot : (parent.height - implicitHeight) / 2
            width: root._textWidth
            spacing: root._s.size.settingsDetailGap

            // the changed tag sits beside a title that fits on one line with it, else on its own line below.
            // Material marks it with a dot instead, which always fits beside the first line
            Item {
                readonly property bool _dot: root._s.look.changed === "dot"
                readonly property bool _tagInline: _dot || titleLabel.implicitWidth + LithicTokens.space.s3
                                                   + changedMark.implicitWidth <= width
                anchors.left: parent.left
                width: Math.max(0, parent.width - (root._under ? root._resetSlot : 0))
                height: Math.max(titleLabel.height + (root.changed && !_tagInline ? changedMark.height : 0),
                                 root._under && root.changed ? root._s.size.iconPlaqueSmall : 0)

                Label {
                    id: titleLabel
                    anchors.left: parent.left
                    horizontalAlignment: Text.AlignLeft
                    width: Math.min(implicitWidth, parent.width
                                    - (root.changed && parent._dot ? changedDot.width + LithicTokens.space.s2 : 0))
                    text: root.text
                    typeRole: "row"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                Notch {
                    id: changedDot
                    visible: root.changed && parent._dot
                    anchors.left: parent.left
                    anchors.leftMargin: titleLabel.contentWidth + LithicTokens.space.s2
                    y: Math.round((titleLabel.implicitHeight / Math.max(1, titleLabel.lineCount) - height) / 2)
                    fill: Lithic.sel
                    Accessible.role: Accessible.StaticText
                    Accessible.name: Lithic.tr("Changed")
                }

                Label {
                    id: changedMark
                    visible: root.changed && !parent._dot
                    anchors.left: parent.left
                    anchors.leftMargin: parent._tagInline ? titleLabel.contentWidth + LithicTokens.space.s3 : 0
                    y: parent._tagInline ? titleLabel.baselineOffset - baselineOffset : titleLabel.height
                    text: Lithic.tr("Changed")
                    typeRole: "detail"
                    inkRole: "fg3"
                    elide: Text.ElideNone
                }
            }

            Label {
                width: parent.width
                visible: text.length > 0
                horizontalAlignment: Text.AlignLeft
                text: root._available ? root.detail : root.unavailable
                typeRole: "detail"
                inkRole: root._available ? "fg2" : "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }

        IconPlaque {
            id: resetPlaque
            visible: root.changed
            anchors.right: root._under ? parent.right : controlHost.left
            anchors.rightMargin: root._under ? root._side : controlHost.width > 0 ? LithicTokens.space.s2 : 0
            y: root._under || root.topAligned ? root._foot : (parent.height - height) / 2
            small: true
            kind: "quiet"
            glyph: "restart_alt"
            accessibleName: Lithic.tr("Reset %1").arg(root.text)
            enabled: root._available
            opacity: (root._resetShown ? 1 : 0) * (enabled ? 1 : Lithic.disabledOpacity)
            onClicked: root.resetRequested()

            ChiselNumberBehavior on opacity {
                duration: root._resetShown ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
            }
        }

        Row {
            id: controlHost
            // x, not anchors: swapping left and right holds both for a moment, and the row
            // then keeps the full width for good. x does not mirror by itself, so say it
            x: root._under || LayoutMirroring.enabled ? root._side : parent.width - root._side - width
            width: root._under ? parent.width - root._side * 2 : implicitWidth
            y: root._under ? root._foot + root._copyHeight + LithicTokens.space.s3
                : root.topAligned ? root._foot : (parent.height - height) / 2
            spacing: LithicTokens.space.s2
            enabled: root._available
        }
    }
}
