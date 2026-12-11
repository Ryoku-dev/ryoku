pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root
    required property real s
    required property var source
    property bool creating: false
    property string error: ""
    readonly property real lithicScale: s
    signal finished(string contextId)
    signal canceled()
    signal revealRequested(var item)
    spacing: LithicTokens.space.s3 * s

    function begin(create) {
        creating = create;
        error = "";
        const context = source ? source.contexts.get(source.selectedIndex) : null;
        nameField.text = !create && context ? context.name : "";
        purposeField.text = !create && context ? context.purpose : "";
    }
    function takeFocus() { nameField.forceActiveFocus(); }
    function save() {
        if (!nameField.text.trim()) {
            error = I18n.tr("Give this bot a name.");
            nameField.forceActiveFocus();
            return;
        }
        if (creating) {
            finished(source.addContext(nameField.text.trim(), purposeField.text.trim()));
        } else {
            error = source.updateContext(source.selectedIndex, { name: nameField.text.trim(), purpose: purposeField.text.trim() });
            if (!error) finished(source.contexts.get(source.selectedIndex).contextId);
        }
    }

    Label { Layout.fillWidth: true; text: root.creating ? I18n.tr("New local bot") : I18n.tr("Edit bot details"); typeRole: "section"; wrapMode: Text.Wrap }
    TextField {
        id: nameField
        objectName: "botName"
        Layout.fillWidth: true
        label: I18n.tr("Name")
        maximumLength: 80
        errorText: root.error
        onAccepted: purposeField.forceActiveFocus()
        onActiveFocusChanged: if (activeFocus) root.revealRequested(nameField)
    }
    TextField {
        id: purposeField
        objectName: "botPurpose"
        Layout.fillWidth: true
        label: I18n.tr("Purpose")
        maximumLength: 240
        onAccepted: root.save()
        onActiveFocusChanged: if (activeFocus) root.revealRequested(purposeField)
    }
    Label {
        Layout.fillWidth: true
        text: I18n.tr("Changes stay in this Kit session. No bot is activated or saved to disk.")
        typeRole: "detail"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
    Flow {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s2 * root.s
        Plaque { small: true; kind: "tonal"; text: root.creating ? I18n.tr("Add local draft") : I18n.tr("Apply details"); onClicked: root.save() }
        Plaque { small: true; kind: "quiet"; text: I18n.tr("Cancel"); onClicked: root.canceled() }
    }
}
