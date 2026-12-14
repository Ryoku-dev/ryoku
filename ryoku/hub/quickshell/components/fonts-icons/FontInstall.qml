import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// installs row.pkg from the AUR in a terminal; done once the font list has row.family
Plaque {
    id: root

    property var row: ({})
    property var hub: null
    property var store: null
    property bool working: false
    readonly property bool installed: !!root.store && root.store.fonts.some(f => f.value === root.row.family)

    function activate() {
        if (root.installed || root.working || !root.hub)
            return;
        root.hub.confirm({
            title: I18n.tr("Install %1?").arg(I18n.tr(root.row.label)),
            text: I18n.tr("The package is %1, from the AUR. People outside Ryoku and Arch Linux keep it up. A terminal window opens to build it and asks for your password.").arg(root.row.pkg),
            actionText: I18n.tr("Install")
        }, () => {
            root.working = true;
            root.hub.runInTerminal("ryoku-pkg-aur-add " + root.hub.shq(root.row.pkg), "dev.ryoku.fonts", () => {
                root.working = false;
                root.store.readFonts();
            });
        });
    }

    kind: "quiet"
    small: true
    enabled: !root.installed && !root.working
    glyph: root.installed ? "check" : "download"
    text: root.installed ? I18n.tr("Installed") : root.working ? I18n.tr("Installing") : I18n.tr("Install")
    accessibleName: root.text + ", " + I18n.tr(root.row.label || "")
    onClicked: root.activate()
}
