import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Column {
    id: root

    readonly property bool topAligned: true
    readonly property bool windowActive: Window.active
    property var st: null
    property bool asking: false
    property bool busy: false
    property string failure: ""
    readonly property bool selected: !!(st && (st.on || st.pending || st.trial))
    spacing: LithicTokens.space.s1

    function refresh() {
        Changes.run(["ryoku", "secureboot", "eac", "state"], function(ok, out) {
            try {
                root.st = ok ? JSON.parse(out) : null;
            } catch (e) {
                root.st = null;
            }
            root.busy = false;
        }, { timeout: 5000 });
    }

    function change(action) {
        if (root.busy || !root.st)
            return;
        root.asking = false;
        root.busy = true;
        root.failure = "";
        var args = ["pkexec", "ryoku", "secureboot", "eac", action];
        if (action === "enable")
            args.push("--yes");
        // Do not interrupt pacman with an authentication or download deadline.
        Changes.run(args, function(ok, out, err) {
            if (!ok)
                root.failure = (err || out).trim().split("\n").pop().replace(/^ryoku:\s*/, "") || I18n.tr("Change failed");
            root.refresh();
        });
    }

    function message() {
        if (root.busy)
            return I18n.tr("Updating boot settings…");
        if (root.failure)
            return root.failure;
        if (!root.st)
            return I18n.tr("Status unavailable");
        if (root.st.pending)
            return I18n.tr("Restart to test once. Return here to keep EAC as the default.");
        if (root.st.trial)
            return I18n.tr("Test boot active. Unless you confirm, the next restart returns to Limine.");
        if (root.st.on)
            return I18n.tr("EAC is the default. Turn off to start Limine on the next boot.");
        if (root.asking)
            return I18n.tr("Install signed CachyOS boot files and trust the CachyOS EAC certificate? The certificate stays trusted when you turn this off. Save your BitLocker recovery key first.");
        return root.st.blocked || "";
    }

    Component.onCompleted: refresh()
    onWindowActiveChanged: if (windowActive && root.visible && !root.busy) refresh()

    Toggle {
        id: control
        anchors.right: parent.right
        enabled: !root.busy && root.st !== null && (root.selected || !root.st.blocked)
        Accessible.name: I18n.tr("Easy Anti-Cheat mode")
        Binding { target: control; property: "checked"; value: root.selected || root.asking; when: !root.busy }
        onToggled: {
            if (root.selected)
                root.change("disable");
            else {
                root.failure = "";
                root.asking = checked;
            }
        }
    }

    Label {
        anchors.right: parent.right
        horizontalAlignment: Text.AlignRight
        text: root.message()
        visible: text !== ""
        typeRole: "detail"
        inkRole: root.failure || !root.st ? "jasper" : "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        width: Math.min(implicitWidth, Lithic.style.size.settingsControlMax)
    }

    Plaque {
        anchors.right: parent.right
        visible: !root.busy && root.st !== null && (root.st.pending || root.st.trial || (root.asking && !root.st.blocked))
        small: true
        kind: "quiet"
        text: root.st && root.st.pending ? I18n.tr("Restart to test")
            : root.st && root.st.trial ? I18n.tr("Keep as default") : I18n.tr("Install and test")
        onClicked: {
            if (root.st.pending)
                Changes.run(["systemctl", "reboot"], function(ok) {
                    if (!ok)
                        root.failure = I18n.tr("Restart failed. The test is still queued.");
                });
            else
                root.change(root.st.trial ? "confirm" : "enable");
        }
    }
}
