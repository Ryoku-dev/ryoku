import QtQuick
import QtQuick.Templates as T

T.TextField {
    id: root

    property string label: ""
    property string helpText: ""
    property string errorText: ""
    property bool secret: false
    property bool revealed: false
    property bool mono: false
    property string previewState: ""
    readonly property var _s: Lithic.styleOf(root)
    // a setting row titles its field itself and wants it denser
    readonly property bool _inRow: label.length === 0 && Lithic.inRow(root)
    readonly property real _boxHeight: _inRow ? _s.size.textFieldHeightRow : _s.size.textFieldHeight
    readonly property real _inset: _inRow ? _s.size.textFieldInsetRow : _s.size.textFieldInset

    readonly property string _supportText: errorText.length > 0 ? errorText : helpText
    readonly property real _labelHeight: label.length > 0 ? fieldLabel.implicitHeight + root._s.size.textFieldLabelGap : 0
    readonly property real _helpHeight: _supportText.length > 0 ? root._s.size.textFieldHelpGap + helpLabel.implicitHeight : 0
    readonly property bool _hoverActive: enabled && (hovered || previewState === "hover")
    readonly property bool _pressActive: enabled && previewState === "pressed"
    readonly property bool _focusActive: enabled && (activeFocus || previewState === "focus")

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitWidth: root._s.size.textFieldDefaultWidth
    implicitHeight: _labelHeight + root._boxHeight + _helpHeight
    leftPadding: root._inset
    rightPadding: secret
                  ? root._s.size.textFieldSecretAction + root._s.size.textFieldSecretInset * 2
                  : root._inset
    topPadding: _labelHeight
    bottomPadding: _helpHeight
    verticalAlignment: TextInput.AlignVCenter
    color: Lithic.fg
    placeholderTextColor: _s.look.engraved ? Lithic.fg3 : Lithic.fg2
    selectionColor: Lithic.sel
    selectedTextColor: Lithic.onSel
    font.family: mono ? Lithic.typeStyle("mono", _s).family : Lithic.typeStyle("body", _s).family
    font.pixelSize: mono ? Lithic.typeStyle("mono", _s).pixelSize : Lithic.typeStyle("body", _s).pixelSize
    font.weight: mono ? Lithic.typeStyle("mono", _s).weight : Lithic.typeStyle("body", _s).weight
    echoMode: secret && !revealed ? TextInput.Password : TextInput.Normal
    passwordCharacter: "\u2022"
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.EditableText
    Accessible.name: label.length > 0 ? label : placeholderText
    Accessible.description: _supportText

    background: Item {
        FieldSurface {
            y: root._labelHeight
            width: parent.width
            height: root._boxHeight
            hovered: root._hoverActive
            pressed: root._pressActive
            focused: root._focusActive
            invalid: root.errorText.length > 0
        }
    }

    // the template draws no placeholder of its own
    Label {
        x: root.leftPadding
        y: root._labelHeight + (root._boxHeight - height) / 2
        width: Math.max(0, root.width - root.leftPadding - root.rightPadding)
        visible: root.text.length === 0 && root.preeditText.length === 0 && root.placeholderText.length > 0
        text: root.placeholderText
        // a hint is words, even in a field that holds literal data
        typeRole: "body"
        ink: root.placeholderTextColor
        Accessible.ignored: true
    }

    Label {
        id: fieldLabel
        visible: root.label.length > 0
        x: 0
        y: 0
        text: root.label
        typeRole: "detail"
        ink: root.errorText.length > 0 && root._s.look.layer ? Lithic.jasper
             : root._focusActive ? Lithic.paint("fieldLabelFocus", root._s) : Lithic.paint("fieldLabel", root._s)
    }

    // help and errors wrap, so a message with a path in it is never cut short
    Label {
        id: helpLabel
        visible: root._supportText.length > 0
        x: root._s.size.textFieldHelpInset
        y: root._labelHeight + root._boxHeight + root._s.size.textFieldHelpGap
        width: root.width - x * 2
        text: root._supportText
        typeRole: "caption"
        ink: root.errorText.length > 0 ? Lithic.jasper : root._s.look.engraved ? Lithic.fg3 : Lithic.fg2
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    IconPlaque {
        id: reveal
        anchors.right: parent.right
        anchors.rightMargin: root._s.size.textFieldSecretInset
        y: root._labelHeight + (root._boxHeight - height) / 2
        visible: root.secret
        small: true
        kind: "quiet"
        glyph: root.revealed ? "visibility_off" : "visibility"
        accessibleName: root.revealed ? Lithic.tr("Hide value") : Lithic.tr("Show value")
        onClicked: {
            root.revealed = !root.revealed;
            root.forceActiveFocus();
        }
    }
}
