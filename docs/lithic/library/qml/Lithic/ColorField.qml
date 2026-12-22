import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property color color: Lithic.gold
    property string label: ""
    property bool allowAlpha: false
    property var swatches: []
    property Item overlayParent: null
    property string accessibleName: label.length > 0 ? label : Lithic.tr("Colour")
    property string previewState: ""
    property bool previewOpen: false
    readonly property bool opened: previewOpen || popover.opened
    readonly property string hex: formatHex(color)
    readonly property string invalidText: Lithic.tr("Use a colour like #ce5e32")

    signal picked(color c)

    readonly property real _labelHeight: label.length > 0 ? Lithic.typeStyle("detail", root._s).lineHeight + LithicTokens.space.s1 : 0
    readonly property real _disclosureSlot: root._s.size.textFieldSecretAction + root._s.size.textFieldSecretInset * 2

    implicitWidth: root._s.size.textFieldHeight + LithicTokens.space.s2 + root._s.size.pickerWidthMin
    implicitHeight: _labelHeight + hexField.implicitHeight

    Accessible.role: Accessible.Grouping
    Accessible.name: accessibleName
    Accessible.description: hex
    // the field holds focus itself, so Ctrl+Z reaches whoever holds it; a typed
    // character opens the hex with that character, and a click into the hex edits it
    focusPolicy: Qt.StrongFocus
    Keys.onPressed: event => {
        if (hexField.activeFocus || event.text.length !== 1 || event.text.charCodeAt(0) <= 32
                || (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)))
            return
        hexField.forceActiveFocus(Qt.OtherFocusReason)
        hexField.text = event.text
        event.accepted = true
    }

    function _channel(value) {
        const text = Math.round(Math.max(0, Math.min(1, value)) * 255).toString(16);
        return text.length < 2 ? "0" + text : text;
    }

    // CSS order, so a pasted #rrggbbaa means what it means on the web
    function formatHex(value) {
        const c = Qt.color(value);
        const base = "#" + _channel(c.r) + _channel(c.g) + _channel(c.b);
        return allowAlpha && c.a < 1 ? base + _channel(c.a) : base;
    }

    function parseHex(text) {
        let value = String(text || "").trim();
        if (value.charAt(0) === "#")
            value = value.slice(1);
        if (!/^[0-9a-fA-F]+$/.test(value))
            return null;
        if (value.length === 3 || (allowAlpha && value.length === 4))
            value = value.split("").map(digit => digit + digit).join("");
        if (value.length !== 6 && !(allowAlpha && value.length === 8))
            return null;
        const channel = index => parseInt(value.substr(index * 2, 2), 16) / 255;
        return Qt.rgba(channel(0), channel(1), channel(2), value.length === 8 ? channel(3) : 1);
    }

    function choose(value) {
        const next = Qt.color(value);
        const changed = !Qt.colorEqual(next, color);
        color = next;
        hexField.text = hex;
        hexField.errorText = "";
        popoverHex.text = hex;
        popoverHex.errorText = "";
        if (changed)
            picked(next);
    }

    function commit(field) {
        if (field.text === hex) {
            field.errorText = "";
            return true;
        }
        const value = parseHex(field.text);
        if (value === null) {
            field.errorText = invalidText;
            return false;
        }
        choose(value);
        return true;
    }

    // clearing the hex's focus hands it back to the field, with the keyboard mark
    function _leaveHex() {
        root.forceActiveFocus(Qt.TabFocusReason);
    }

    property bool _pickedFromKeys: false

    function open() {
        if (enabled)
            popover.open();
    }

    function close() {
        popover.close();
    }

    function toggle() {
        if (enabled)
            popover.toggle();
    }

    onHexChanged: {
        if (!hexField.activeFocus) {
            hexField.text = hex;
            hexField.errorText = "";
        }
        if (!popoverHex.activeFocus) {
            popoverHex.text = hex;
            popoverHex.errorText = "";
        }
    }
    onColorChanged: alphaSlider.value = Math.round(Qt.color(color).a * 100)
    // the error preview shows a half typed value, as a reader leaves it
    Component.onCompleted: {
        if (previewState === "error") {
            hexField.text = hex.slice(0, hex.length - 1);
            hexField.errorText = invalidText;
        }
    }

    background: null

    // the hex field and its plaque dim themselves; the label and plate follow
    contentItem: Item {
        Label {
            visible: root.label.length > 0
            x: 0
            y: 0
            text: root.label
            typeRole: "detail"
            opacity: root.enabled ? 1 : Lithic.disabledOpacity
        }

        ColorSwatch {
            id: plate
            x: 0
            y: root._labelHeight
            width: hexField.height
            height: width
            color: root.color
            opacity: root.enabled ? 1 : Lithic.disabledOpacity
        }

        TextField {
            id: hexField
            x: plate.width + LithicTokens.space.s2
            y: root._labelHeight
            width: parent.width - x
            mono: true
            text: root.hex
            rightPadding: root._disclosureSlot
            // the field's own focus shows on the hex, as a stepper's does on its value
            previewState: root.previewState === "focus" ? ""
                        : root.visualFocus ? "focus" : root.previewState
            focusPolicy: Qt.ClickFocus
            activeFocusOnTab: false
            Accessible.name: Lithic.tr("%1 hex").arg(root.accessibleName)
            onActiveFocusChanged: if (!activeFocus) root.commit(hexField)
            // Return commits a valid hex and refuses any other, keeping the stored colour
            Keys.onReturnPressed: { if (root.commit(hexField)) root._leaveHex() }
            Keys.onEnterPressed: { if (root.commit(hexField)) root._leaveHex() }
            // Escape drops an edit and its error; with nothing typed it goes on, so a dialog can close
            Keys.onEscapePressed: event => {
                const edited = hexField.text !== root.hex || hexField.errorText.length > 0
                hexField.text = root.hex
                hexField.errorText = ""
                root._leaveHex()
                event.accepted = edited
            }
        }

        // beside the hex rather than inside it, so keys on it never reach the text input;
        // it still fades with the hex when the field is off, as it did inside it
        Item {
            x: hexField.x
            y: hexField.y
            width: hexField.width
            height: hexField.height
            opacity: hexField.opacity

            IconPlaque {
                id: disclosure
                anchors.right: parent.right
                anchors.rightMargin: root._s.size.textFieldSecretInset
                y: root._s.size.textFieldSecretInset
                small: true
                kind: "quiet"
                glyph: root.opened ? "expand_less" : "expand_more"
                accessibleName: root.opened ? Lithic.tr("Hide colours") : Lithic.tr("Show colours")
                previewState: root.previewState === "focus" ? "focus" : ""
                onClicked: root.toggle()
            }
        }
    }

    Popover {
        id: popover
        toggleItem: disclosure
        parent: root.overlayParent ? root.overlayParent : root.parent
        anchorItem: hexField
        // a pick hands focus back to the field, not the disclosure, so the app's undo hears Ctrl+Z
        opener: root
        previewEmbedded: root.previewOpen
        // a pick from the keys keeps the keyboard mark on the field
        onClosed: if (root._pickedFromKeys) root.focusReason = Qt.TabFocusReason
        onOpened: {
            root._pickedFromKeys = false;
            const row = swatchRepeater.count > 0 ? swatchRepeater.itemAt(Math.max(0, panel.currentSwatch)) : null;
            if (row)
                row.forceActiveFocus(Qt.TabFocusReason);
            else
                popoverHex.forceActiveFocus(Qt.TabFocusReason);
        }

        CutRect {
            id: panel

            readonly property int currentSwatch: {
                for (let index = 0; index < root.swatches.length; ++index) {
                    if (Qt.colorEqual(root.swatches[index].color, root.color))
                        return index;
                }
                return -1;
            }

            implicitWidth: root._s.size.settingsControlMax
            implicitHeight: panelColumn.implicitHeight
            fill: Lithic.paint("menu", root._s)
            strokeColor: Lithic.paint("menuStroke", root._s)
            strokeWidth: root._s.size.hairline
            part: "menu"
            shadow: "menu"

            Column {
                id: panelColumn
                width: parent.width
                topPadding: root._s.size.menuPaddingVertical

                Repeater {
                    id: swatchRepeater
                    model: root.swatches

                    delegate: T.AbstractButton {
                        id: swatchRow

                        required property var modelData
                        required property int index
                        readonly property bool isCurrent: index === panel.currentSwatch

                        width: panelColumn.width
                        height: root._s.size.menuItem
                        hoverEnabled: true
                        focusPolicy: Qt.StrongFocus
                        text: modelData.label || ""
                        Accessible.role: Accessible.RadioButton
                        Accessible.name: text
                        Accessible.checked: isCurrent

                        onClicked: {
                            root.choose(modelData.color);
                            popover.close();
                        }
                        Keys.onReturnPressed: { root._pickedFromKeys = true; clicked() }
                        Keys.onEnterPressed: { root._pickedFromKeys = true; clicked() }
                        Keys.onDownPressed: nextItemInFocusChain(true).forceActiveFocus(Qt.TabFocusReason)
                        Keys.onUpPressed: nextItemInFocusChain(false).forceActiveFocus(Qt.BacktabFocusReason)

                        HoverHandler { cursorShape: Qt.PointingHandCursor }

                        // inset inside the menu's cut, so nothing square sits behind a cut control
                        background: Item {
                            CutRect {
                                id: swatchPlane
                                anchors.fill: parent
                                anchors.leftMargin: LithicTokens.space.s1
                                anchors.rightMargin: LithicTokens.space.s1
                                fill: swatchRow.down ? Lithic.pressRow(panel.fill)
                                    : swatchRow.hovered ? Lithic.hoverPlane(panel.fill) : "transparent"
                                part: "menuItem"
                                pressSource: swatchRow
                                ChiselColorBehavior on fill {
                                    duration: swatchRow.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                                }
                            }
                            FocusRing {
                                x: swatchPlane.x - outset
                                y: -outset
                                width: swatchPlane.width + outset * 2
                                height: parent.height + outset * 2
                                keyboardFocusVisible: swatchRow.visualFocus
                                part: "menuItem"
                            }
                        }

                        contentItem: Item {
                            ColorSwatch {
                                id: rowSwatch
                                x: root._s.size.menuInset
                                anchors.verticalCenter: parent.verticalCenter
                                width: root._s.size.menuIcon
                                height: root._s.size.menuIcon
                                color: swatchRow.modelData.color
                            }
                            Label {
                                anchors.left: rowSwatch.right
                                anchors.leftMargin: root._s.size.menuIconGap
                                anchors.right: check.left
                                anchors.rightMargin: root._s.size.menuShortcutGap
                                anchors.verticalCenter: parent.verticalCenter
                                text: swatchRow.text
                                typeRole: "label"
                            }
                            Glyph {
                                id: check
                                anchors.right: parent.right
                                anchors.rightMargin: root._s.size.menuInset
                                anchors.verticalCenter: parent.verticalCenter
                                visible: swatchRow.isCurrent
                                name: "check"
                                size: root._s.size.menuIcon
                                ink: Lithic.fg2
                            }
                        }
                    }
                }

                Item {
                    visible: root.swatches.length > 0
                    width: parent.width
                    height: root._s.size.menuPaddingVertical * 2 + root._s.size.hairline

                    Rectangle {
                        x: root._s.size.menuDividerInset
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - root._s.size.menuDividerInset * 2
                        height: root._s.size.hairline
                        color: Lithic.vein
                    }
                }

                Column {
                    width: parent.width
                    leftPadding: LithicTokens.space.s3
                    rightPadding: LithicTokens.space.s3
                    bottomPadding: LithicTokens.space.s3
                    topPadding: root.swatches.length > 0 ? 0 : LithicTokens.space.s3
                    spacing: LithicTokens.space.s3

                    TextField {
                        id: popoverHex
                        width: parent.width - parent.leftPadding - parent.rightPadding
                        label: Lithic.tr("Hex")
                        mono: true
                        text: root.hex
                        onEditingFinished: root.commit(popoverHex)
                    }

                    Column {
                        visible: root.allowAlpha
                        width: parent.width - parent.leftPadding - parent.rightPadding
                        spacing: LithicTokens.space.s1

                        Label {
                            text: Lithic.tr("Opacity")
                            typeRole: "detail"
                        }

                        Item {
                            width: parent.width
                            height: alphaSlider.implicitHeight

                            Slider {
                                id: alphaSlider
                                anchors.left: parent.left
                                anchors.right: alphaValue.left
                                anchors.rightMargin: LithicTokens.space.s3
                                from: 0
                                to: 100
                                stepSize: 1
                                value: Math.round(Qt.color(root.color).a * 100)
                                accessibleName: Lithic.tr("Opacity")
                                onMoved: {
                                    const c = Qt.color(root.color);
                                    root.choose(Qt.rgba(c.r, c.g, c.b, value / 100));
                                }
                            }

                            Label {
                                id: alphaValue
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                text: Math.round(alphaSlider.value) + "%"
                                typeRole: "body"
                                numeric: true
                            }
                        }
                    }
                }
            }
        }
    }
}
