import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Column {
    id: form

    property bool checking: false
    property string message: ""
    spacing: LithicTokens.space.s3

    function save() {
        if (!add.enabled)
            return;
        form.checking = true;
        form.message = "";
        Changes.run(["ryoku-cmd-radio", "add", name.text.trim(), stream.text.trim()], function(ok, out, err, code) {
            form.checking = false;
            if (ok) {
                form.message = I18n.tr("Saved %1 (%2). Type @ in the launcher to listen.").arg(name.text.trim()).arg(out.trim());
                name.clear();
                stream.clear();
            } else if (code === 2) {
                form.message = I18n.tr("Enter a name and an HTTP or HTTPS stream URL without vertical bars.");
            } else if (code === 3) {
                form.message = I18n.tr("This station is already listed.");
            } else if (code === 4) {
                form.message = I18n.tr("Could not play this stream. Check the address and try again.");
            } else {
                form.message = I18n.tr("Could not save the station. Check your settings folder and try again.");
            }
        }, { timeout: 15000 });
    }

    TextField {
        id: name
        width: parent.width
        enabled: !form.checking
        label: I18n.tr("Name")
        onAccepted: stream.forceActiveFocus()
    }
    TextField {
        id: stream
        width: parent.width
        enabled: !form.checking
        label: I18n.tr("Stream URL")
        helpText: I18n.tr("Paste a direct audio link. We’ll check it before saving.")
        onAccepted: form.save()
    }
    Plaque {
        id: add
        enabled: !form.checking && name.text.trim() !== "" && stream.text.trim() !== ""
        text: form.checking ? I18n.tr("Checking stream…") : I18n.tr("Add station")
        onClicked: form.save()
    }
    Label {
        width: parent.width
        visible: text !== ""
        text: form.message
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
