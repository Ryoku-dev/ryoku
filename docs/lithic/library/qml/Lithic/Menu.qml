import QtQuick
import QtQuick.Templates as T
import QtQuick.Effects

T.Control {
    id: root

    readonly property var _s: Lithic.styleOf(root)
    property var items: []
    // a menu under a field is never narrower than the field
    property real anchorWidth: 0
    property real menuWidth: root._s.size.menuWidthMin
    property string previewState: ""
    property int previewIndex: -1
    property int focusedIndex: -1

    signal triggered(int index)

    implicitWidth: Math.max(root._s.size.menuWidthMin, root._s.look.layer ? anchorWidth : 0,
                            Math.min(root._s.size.menuWidthMax, menuWidth))
    readonly property real _itemsHeight: items.reduce((height, entry) =>
        height + (entry.divider ? root._s.size.hairline : root._s.size.menuItem), 0)
        + Math.max(0, items.length - 1) * root._s.size.menuItemGap
    implicitHeight: Math.min(_itemsHeight,
                            root._s.size.menuItem * root._s.size.menuVisibleItemsCount)
                    + topPadding + bottomPadding
    topPadding: root._s.size.menuPaddingVertical
    bottomPadding: root._s.size.menuPaddingVertical
    leftPadding: 0
    rightPadding: 0
    activeFocusOnTab: true
    Accessible.role: Accessible.PopupMenu

    function itemEnabled(index) {
        const entry = items[index]
        return entry && !entry.divider && !entry.disabled
    }

    // moves come from the keys unless a host says otherwise, so they show the keyboard mark
    function moveFocus(step, reason) {
        if (items.length === 0)
            return
        let next = focusedIndex
        for (let attempt = 0; attempt < items.length; ++attempt) {
            next = (next + step + items.length) % items.length
            if (itemEnabled(next)) {
                focusedIndex = next
                _focusAt(next, reason === undefined ? Qt.TabFocusReason : reason)
                return
            }
        }
    }

    function activateFocused() {
        if (itemEnabled(focusedIndex))
            triggered(focusedIndex)
    }

    // a host that opens the menu starts on its current item; only a menu opened
    // from the keys shows the keyboard mark there, as pointer focus never does
    function focusItem(index, fromKeys) {
        if (!itemEnabled(index)) {
            focusedIndex = -1
            moveFocus(1, fromKeys ? Qt.TabFocusReason : Qt.OtherFocusReason)
            return
        }
        focusedIndex = index
        _focusAt(index, fromKeys ? Qt.TabFocusReason : Qt.OtherFocusReason)
    }

    // an item that kept focus from an earlier open is focused already, so its reason is set as well
    function _focusAt(index, reason) {
        list.currentIndex = index
        list.positionViewAtIndex(index, ListView.Contain)
        list.forceLayout()
        const item = list.itemAtIndex(index)
        if (item) {
            item.forceActiveFocus(reason)
            item.focusReason = reason
        }
    }

    function _pageFocus(direction) {
        const step = Math.max(1, Math.floor(list.height / root._s.size.menuItem))
        let next = Math.max(0, Math.min(items.length - 1, focusedIndex + direction * step))
        while (next >= 0 && next < items.length && !itemEnabled(next))
            next += direction
        if (next < 0 || next >= items.length) {
            next = direction > 0 ? items.length - 1 : 0
            while (next >= 0 && next < items.length && !itemEnabled(next))
                next -= direction
        }
        if (itemEnabled(next))
            focusItem(next, true)
    }

    Keys.onDownPressed: moveFocus(1)
    Keys.onUpPressed: moveFocus(-1)
    Keys.onReturnPressed: activateFocused()
    Keys.onEnterPressed: activateFocused()
    Keys.onSpacePressed: activateFocused()
    // Home and End go to the first and last enabled items, as on the web and in Gio
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Home) {
            focusedIndex = -1
            moveFocus(1)
            event.accepted = true
        } else if (event.key === Qt.Key_End) {
            focusedIndex = 0
            moveFocus(-1)
            event.accepted = true
        } else if (event.key === Qt.Key_PageDown || event.key === Qt.Key_PageUp) {
            _pageFocus(event.key === Qt.Key_PageDown ? 1 : -1)
            event.accepted = true
        }
    }
    // a menu that takes focus itself marks its item only when the keys brought it there
    onActiveFocusChanged: {
        if (activeFocus && focusedIndex < 0)
            moveFocus(1, visualFocus ? Qt.TabFocusReason : Qt.OtherFocusReason)
    }

    background: CutRect {
        fill: Lithic.paint("menu", root._s)
        strokeColor: Lithic.paint("menuStroke", root._s)
        strokeWidth: root._s.size.hairline
        part: "menu"
        shadow: "menu"
    }

    contentItem: Item {
        // Qt's software renderer draws no shader effect, so a host on it gets the content unmasked
        layer.enabled: root.visible && GraphicsInfo.api !== GraphicsInfo.Software
        layer.effect: MultiEffect {
            maskEnabled: true
            maskSource: menuMaskTexture
            maskThresholdMin: 0.5
            maskSpreadAtMin: 1
        }

        CutRect {
            id: menuMask
            width: root.width
            height: root.height
            fill: "white"
            part: "menu"
        }

        ShaderEffectSource {
            id: menuMaskTexture
            sourceItem: menuMask
            sourceRect: Qt.rect(root.leftPadding, root.topPadding,
                                root.availableWidth, root.availableHeight)
            hideSource: true
            visible: false
        }

        ListView {
            id: list
            anchors.fill: parent
            clip: true
            spacing: root._s.size.menuItemGap
            model: root.visible ? root.items : []
            currentIndex: root.focusedIndex
            keyNavigationEnabled: false
            boundsBehavior: Flickable.StopAtBounds
            flickableDirection: Flickable.VerticalFlick
            reuseItems: true

            WheelHandler {
                target: null
                onWheel: event => {
                    const delta = event.pixelDelta.y !== 0
                                  ? event.pixelDelta.y
                                  : event.angleDelta.y / 120 * root._s.size.menuItem * 3
                    list.cancelFlick()
                    list.contentY = Math.max(list.originY,
                        Math.min(list.originY + Math.max(0, list.contentHeight - list.height),
                                 list.contentY - delta))
                    event.accepted = true
                }
            }
            delegate: T.MenuItem {
                id: menuItem

                required property var modelData
                required property int index
                readonly property bool divider: !!modelData.divider
                readonly property bool danger: !!modelData.danger
                readonly property string glyphName: modelData.glyph || ""
                readonly property string shortcutText: modelData.shortcut || ""
                readonly property bool isChecked: !!modelData.checked
                // a choice among rows wears the chosen plane; an on/off row (`toggle`) only its
                // tick, or it looks like the row under the pointer
                readonly property bool isChosen: isChecked && !modelData.toggle
                readonly property bool forcedHover: root.previewIndex === index
                                                      && root.previewState === "hover"
                readonly property bool forcedPress: root.previewIndex === index
                                                      && root.previewState === "pressed"

                width: list.width
                height: divider ? root._s.size.hairline : root._s.size.menuItem
                text: divider ? "" : (modelData.label || "")
                enabled: !divider && !modelData.disabled
                hoverEnabled: true
                activeFocusOnTab: enabled
                Accessible.name: text
                Accessible.checkable: isChecked || !!modelData.toggle
                Accessible.checked: isChecked

                onTriggered: root.triggered(index)
                onActiveFocusChanged: {
                    if (activeFocus)
                        root.focusedIndex = index
                }

                HoverHandler { cursorShape: Qt.PointingHandCursor }

                // inset inside the menu's cut, so nothing square sits behind a cut control
                background: Item {
                    visible: !menuItem.divider
                    CutRect {
                        id: rowPlane
                        anchors.fill: parent
                        anchors.leftMargin: root._s.size.menuItemInset
                        anchors.rightMargin: root._s.size.menuItemInset
                        readonly property color plane: Lithic.paint("menu", root._s)
                        readonly property color base: menuItem.isChosen ? Lithic.paint("menuOn", root._s) : plane
                        // the first and last item follow the menu's own corner
                        readonly property bool _first: menuItem.index === 0
                        readonly property bool _last: menuItem.index === root.items.length - 1
                        part: "menuItem"
                        cutTopLeft: _first || menuItem.isChosen ? partCut("menuItemEdge", "") : cut
                        cutTopRight: cutTopLeft
                        cutBottomLeft: _last || menuItem.isChosen ? partCut("menuItemEdge", "") : cut
                        cutBottomRight: cutBottomLeft
                        pressSource: menuItem
                        fill: (menuItem.down && !root._s.look.ripple) || menuItem.forcedPress
                              ? Lithic.pressRow(base, 1)
                              : menuItem.hovered || menuItem.forcedHover
                                ? (menuItem.isChosen ? Lithic.mix(base, Lithic.fg, Lithic.style.alpha.hoverPlane)
                                                      : Lithic.hoverPlane(plane, 1))
                                : menuItem.isChosen ? base : "transparent"
                        ChiselColorBehavior on fill {
                            duration: menuItem.hovered || menuItem.forcedHover
                                      ? Lithic.style.motion.hoverIn
                                      : Lithic.style.motion.hoverOut
                        }
                    }
                    FocusRing {
                        // inside the item where the style says so, for a menu has no room round it
                        readonly property real _out: root._s.look.layer ? 0 : outset
                        x: rowPlane.x - _out
                        y: -_out
                        width: rowPlane.width + _out * 2
                        height: parent.height + _out * 2
                        keyboardFocusVisible: menuItem.visualFocus
                        part: "menuItem"
                    }
                }

                contentItem: Item {
                    visible: !menuItem.divider

                    Glyph {
                        id: itemGlyph
                        visible: menuItem.glyphName.length > 0
                        x: root._s.size.menuInset
                        anchors.verticalCenter: parent.verticalCenter
                        name: menuItem.glyphName
                        size: root._s.size.menuIcon
                        ink: !menuItem.enabled ? Lithic.fg3
                             : menuItem.danger ? Lithic.jasper
                             : menuItem.isChosen ? Lithic.paint("menuOnInk", root._s) : Lithic.fg2
                    }

                    Label {
                        id: itemLabel
                        anchors.left: parent.left
                        anchors.leftMargin: root._s.size.menuInset
                                            + (itemGlyph.visible
                                               ? root._s.size.menuIcon
                                                 + root._s.size.menuIconGap : 0)
                        anchors.right: menuItem.isChecked ? checkGlyph.left : shortcut.left
                        anchors.rightMargin: menuItem.isChecked || menuItem.shortcutText.length > 0
                                             ? root._s.size.menuShortcutGap : 0
                        y: (parent.height - capMetrics.boundingRect.height) / 2
                           - capMetrics.boundingRect.y - baselineOffset
                        text: menuItem.text
                        typeRole: "label"
                        ink: !menuItem.enabled ? Lithic.fg3
                             : menuItem.danger ? Lithic.jasper
                             : menuItem.isChosen ? Lithic.paint("menuOnInk", root._s) : Lithic.fg
                        elide: Text.ElideRight
                    }

                    Label {
                        id: shortcut
                        visible: !menuItem.isChecked
                        anchors.right: parent.right
                        anchors.rightMargin: root._s.size.menuInset
                        anchors.verticalCenter: parent.verticalCenter
                        text: menuItem.shortcutText
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }

                    Glyph {
                        id: checkGlyph
                        visible: menuItem.isChecked
                        anchors.right: parent.right
                        anchors.rightMargin: root._s.size.menuInset
                        anchors.verticalCenter: parent.verticalCenter
                        name: "check"
                        size: root._s.size.menuIcon
                        ink: menuItem.isChosen ? Lithic.paint("menuOnInk", root._s) : Lithic.fg
                    }
                }

                TextMetrics {
                    id: capMetrics
                    font: itemLabel.font
                    text: "H"
                }

                CutRect {
                    visible: menuItem.divider
                    x: root._s.size.menuDividerInset
                    width: parent.width - root._s.size.menuDividerInset * 2
                    height: root._s.size.hairline
                    fill: Lithic.vein
                }
            }
        }

        ScrollRail {
            anchors.right: parent.right
            height: parent.height
            flickable: list
        }
    }
}
