import QtQuick
import QtQuick.Templates as T

T.TextField {
    id: root

    property string glyph: "search"
    property string shortcutHint: ""
    property string previewState: ""
    readonly property var _s: Lithic.styleOf(root)
    property string accessibleName: Lithic.tr("Search")

    readonly property bool _hoverActive: enabled && (hovered || previewState === "hover")
    readonly property bool _pressActive: enabled && previewState === "pressed"
    readonly property bool _focusActive: enabled && (activeFocus || previewState === "focus")

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitWidth: root._s.size.searchWidth
    implicitHeight: root._s.size.searchHeight
    readonly property real _trailRoom: text.length > 0
                  ? LithicTokens.size.searchClear + root._s.size.searchClearInset * 2
                  : (shortcutHint.length > 0 ? hintLabel.implicitWidth + root._s.size.searchIconInset : root._s.size.textFieldInset)
    // LayoutMirroring never swaps paddings, so each side takes the room of whoever stands there
    leftPadding: LayoutMirroring.enabled ? _trailRoom : root._s.size.searchLeading
    rightPadding: LayoutMirroring.enabled ? root._s.size.searchLeading : _trailRoom
    verticalAlignment: TextInput.AlignVCenter
    color: Lithic.fg
    placeholderTextColor: _s.look.engraved ? Lithic.fg3 : Lithic.fg2
    selectionColor: Lithic.sel
    selectedTextColor: Lithic.onSel
    font.family: Lithic.typeStyle("body", _s).family
    font.pixelSize: Lithic.typeStyle("body", _s).pixelSize
    font.weight: Lithic.typeStyle("body", _s).weight
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.EditableText
    Accessible.name: accessibleName

    // Escape clears the search; an empty search lets it go on to close what holds it, as on the web
    Keys.onEscapePressed: function(event) {
        if (root.text.length === 0) {
            event.accepted = false;
            return;
        }
        root.clear();
        root.forceActiveFocus();
        event.accepted = true;
    }

    background: FieldSurface {
        part: "search"
        partTo: ""
        hovered: root._hoverActive
        pressed: root._pressActive
        focused: root._focusActive
    }

    Glyph {
        anchors.left: parent.left
        anchors.leftMargin: root._s.size.searchIconInset
        anchors.verticalCenter: parent.verticalCenter
        width: root._s.size.searchIcon
        height: width
        name: root.glyph
        ink: Lithic.fg2
        size: root._s.size.searchIcon
    }

    // the template draws no placeholder of its own
    Label {
        anchors.left: parent.left
        anchors.leftMargin: root._s.size.searchLeading
        width: Math.max(0, root.width - root.leftPadding - root.rightPadding)
        anchors.verticalCenter: parent.verticalCenter
        visible: root.text.length === 0 && root.preeditText.length === 0 && root.placeholderText.length > 0
        text: root.placeholderText
        typeRole: "body"
        ink: root.placeholderTextColor
        Accessible.ignored: true
    }

    Label {
        id: hintLabel
        anchors.right: parent.right
        anchors.rightMargin: root._s.size.textFieldInset
        anchors.verticalCenter: parent.verticalCenter
        visible: root.text.length === 0 && root.shortcutHint.length > 0
        text: root.shortcutHint
        typeRole: "monoSm"
        inkRole: "fg3"
    }

    IconPlaque {
        anchors.right: parent.right
        anchors.rightMargin: root._s.size.searchClearInset
        anchors.verticalCenter: parent.verticalCenter
        visible: root.text.length > 0
        small: true
        kind: "quiet"
        glyph: "close"
        accessibleName: Lithic.tr("Clear search")
        onClicked: {
            root.clear();
            root.forceActiveFocus();
        }
    }
}
