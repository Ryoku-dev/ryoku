import QtQuick
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons

// one launcher entry of a person's own: its name, what it runs and its icon
Column {
    id: editor

    property var item: ({})
    readonly property bool valid: name.text.trim().length > 0 && command.text.trim().length > 0

    function value() {
        return Object.assign({}, editor.item, { name: name.text.trim(), command: command.text.trim(),
                                                icon: icon.path.trim(), terminal: terminal.checked });
    }

    spacing: LithicTokens.space.s3

    TextField {
        id: name
        width: parent.width
        label: I18n.tr("Name")
        helpText: I18n.tr("How the launcher lists it")
        text: editor.item.name || ""
    }

    TextField {
        id: command
        width: parent.width
        label: I18n.tr("Command")
        helpText: I18n.tr("A program, a script's path, or xdg-open with a web address")
        mono: true
        text: editor.item.command || ""
    }

    PathField {
        id: icon
        width: parent.width
        kind: "file"
        label: I18n.tr("Icon")
        placeholder: I18n.tr("A picture, or an icon name such as firefox")
        path: editor.item.icon || ""
        onEdited: p => icon.path = p
        onChooseRequested: pictures.open()
    }

    Row {
        spacing: LithicTokens.space.s3
        Toggle {
            id: terminal
            anchors.verticalCenter: parent.verticalCenter
            checked: editor.item.terminal === true
            Accessible.name: I18n.tr("Run in a terminal")
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: I18n.tr("Run in a terminal")
            typeRole: "body"
        }
    }

    RyokuUi.FileDialogHost {
        id: pictures
        title: I18n.tr("Icon")
        nameFilters: [I18n.tr("Pictures") + " (*.png *.svg *.webp *.jpg *.jpeg)"]
        onAccepted: icon.path = decodeURIComponent(String(pictures.selectedFile).replace(/^file:\/\//, ""))
    }
}
