import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root

    property string label: ""
    property var options: []
    property int currentIndex: -1
    property Item overlayParent: null
    property string previewState: ""
    readonly property var _s: Lithic.styleOf(root)
    readonly property bool _inRow: label.length === 0 && Lithic.inRow(root)
    readonly property real _boxHeight: _inRow ? _s.size.pickerHeightRow : _s.size.pickerHeight
    readonly property real _inset: _inRow ? _s.size.textFieldInsetRow : _s.size.pickerInset
    readonly property real _arrow: _inRow ? Math.min(20, _s.size.pickerArrow) : _s.size.pickerArrow
    property bool previewOpen: false
    readonly property bool opened: previewOpen || popover.opened
    readonly property string value: optionLabel(currentIndex)

    signal activated(int index)

    implicitWidth: Math.max(root._s.size.pickerWidthMin, contentItem.implicitWidth)
    implicitHeight: root._boxHeight
                    + (label.length > 0
                       ? Lithic.typeStyle("detail", _s).lineHeight + LithicTokens.space.s1 : 0)
    activeFocusOnTab: true
    opacity: enabled ? 1 : Lithic.disabledOpacity
    Accessible.role: Accessible.ComboBox
    Accessible.name: label
    Accessible.description: value

    function optionLabel(index) {
        if (index < 0 || index >= options.length)
            return ""
        const option = options[index]
        return typeof option === "string" ? option : option.label || ""
    }

    function menuItems() {
        const result = []
        for (let index = 0; index < options.length; ++index) {
            const option = options[index]
            const entry = typeof option === "string" ? { label: option } : option
            result.push(Object.assign({}, entry, { checked: index === currentIndex }))
        }
        return result
    }

    function open() {
        if (enabled)
            popover.open()
    }

    function close() {
        popover.close()
    }

    function toggle() {
        if (enabled)
            popover.toggle()
    }

    background: null

    contentItem: Item {
        implicitWidth: root._s.size.pickerWidthMin
        implicitHeight: root.implicitHeight

        Label {
            visible: root.label.length > 0
            x: 0
            y: 0
            text: root.label
            typeRole: "detail"
            ink: Lithic.paint("fieldLabel", root._s)
        }

        FieldSurface {
            id: field
            x: 0
            y: root.label.length > 0
               ? Lithic.typeStyle("detail", _s).lineHeight + LithicTokens.space.s1 : 0
            width: parent.width
            height: root._boxHeight
            hovered: hover.hovered || root.previewState === "hover"
            focused: root._s.look.layer && (popover.opened || root.visualFocus || root.previewState === "focus")

            FocusRing {
                x: -outset
                y: -outset
                width: parent.width + outset * 2
                height: parent.height + outset * 2
                keyboardFocusVisible: !root._s.look.layer && (root.visualFocus || root.previewState === "focus")
                part: "field"
            }

            Label {
                anchors.left: parent.left
                anchors.leftMargin: root._inset
                anchors.right: arrow.left
                anchors.rightMargin: root._s.size.pickerArrowGap
                anchors.verticalCenter: parent.verticalCenter
                text: root.value
                typeRole: "body"
                inkRole: "fg"
                elide: Text.ElideRight
            }

            Glyph {
                id: arrow
                anchors.right: parent.right
                anchors.rightMargin: root._inset
                anchors.verticalCenter: parent.verticalCenter
                name: root._s.look.layer ? "expand_more" : popover.opened ? "expand_less" : "expand_more"
                rotation: root._s.look.layer && popover.opened ? 180 : 0
                ChiselNumberBehavior on rotation { duration: Lithic.style.motion.spatialFast }
                size: root._arrow
                ink: Lithic.fg2
            }
        }
    }

    HoverHandler { id: hover; enabled: root.enabled; cursorShape: Qt.PointingHandCursor }
    TapHandler {
        enabled: root.enabled
        onTapped: {
            root._openedFromKeys = false
            root.forceActiveFocus()
            root.toggle()
        }
    }
    property bool _openedFromKeys: false
    function _toggleFromKeys() {
        _openedFromKeys = true
        toggle()
    }
    Keys.onSpacePressed: _toggleFromKeys()
    Keys.onReturnPressed: _toggleFromKeys()
    Keys.onDownPressed: {
        _openedFromKeys = true
        open()
    }
    // a closed picker lets Escape go on, so the dialog or page holding it can close
    Keys.onEscapePressed: event => {
        if (popover.opened)
            close()
        else
            event.accepted = false
    }

    Popover {
        id: popover
        toggleItem: root
        dismissOnly: true
        parent: root.overlayParent ? root.overlayParent : root.parent
        anchorItem: field
        opener: root
        previewEmbedded: root.previewOpen
        // the picker, not the popover, hands focus to the menu: on the current choice,
        // with the keyboard mark only when the keys opened it
        menuFocus: false
        keysOpened: root._openedFromKeys
        onAboutToShow: Qt.callLater(function() {
            if (popover.visible && !popover.opened)
                menu.focusItem(root.currentIndex, root._openedFromKeys)
        })
        onOpened: menu.focusItem(root.currentIndex, root._openedFromKeys)

        Menu {
            id: menu
            anchorWidth: root.width
            menuWidth: Math.max(root.width, root._s.size.menuWidthMin)
            items: root.menuItems()
            onTriggered: index => {
                root.currentIndex = index
                root.activated(index)
                popover.close()
            }
        }
    }

}
