import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// The switch shows whether the firmware enforces Secure Boot. Turning it on signs
// the boot files and adds this machine's keys (`ryoku secureboot enable`); the
// firmware itself is the only place that turns enforcement on or off.
Column {
    id: root

    readonly property bool topAligned: true
    property var st: null
    property bool busy: false
    property string note: ""
    property bool noteBad: false
    readonly property bool windowActive: Window.active
    spacing: LithicTokens.space.s1

    function refresh() {
        Changes.run(["ryoku", "secureboot", "state"], function(ok, out) {
            try {
                root.st = ok ? JSON.parse(out) : null;
            } catch (e) {
                root.st = null;
            }
            if (!root.st)
                root.say(I18n.tr("Status unavailable"), true);
            else if (root.st.on)
                root.say("", false);
            else if (root.st.blocked)
                root.say(root.st.blocked, true);
            else if (root.st.prepared)
                root.say(I18n.tr("Signed and ready. Restart into the firmware settings and turn Secure Boot on."), false);
        }, { timeout: 4000 });
    }

    function say(text, bad) {
        root.note = text;
        root.noteBad = bad;
    }

    function change(on) {
        if (root.busy || !root.st)
            return;
        if (!on) {
            // the seal stays until enforcement is off, or it would guard nothing
            root.say(I18n.tr("Turn Secure Boot off in the firmware settings."), false);
            control.checked = true;
            return;
        }
        root.busy = true;
        root.say(I18n.tr("Signing the boot files"), false);
        Changes.run(["pkexec", "ryoku", "secureboot", "enable", "--yes"], function(ok, out, err) {
            root.busy = false;
            root.refresh();
            if (!ok)
                root.say((err || out).trim().replace(/^ryoku:\s*/gm, "") || I18n.tr("Change failed"), true);
        }, { timeout: 300000 });
    }

    Component.onCompleted: refresh()
    onWindowActiveChanged: if (windowActive && root.visible && !root.busy) refresh()

    Toggle {
        id: control
        anchors.right: parent.right
        visible: root.st !== null
        enabled: !root.busy && !(root.st && root.st.blocked)
        Accessible.name: I18n.tr("Secure Boot")
        Binding { target: control; property: "checked"; value: root.st !== null && root.st.on; when: !root.busy }
        onToggled: root.change(checked)
    }

    Label {
        anchors.right: parent.right
        horizontalAlignment: Text.AlignRight
        visible: root.note !== ""
        text: root.note
        typeRole: "detail"
        inkRole: root.noteBad ? "jasper" : "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        width: Math.min(implicitWidth, Lithic.style.size.settingsControlMax)
    }

    Plaque {
        anchors.right: parent.right
        visible: root.st !== null && !root.st.on && !root.busy && (root.st.prepared || root.noteBad || root.note !== "")
        kind: "quiet"
        small: true
        glyph: "restart_alt"
        text: I18n.tr("Restart into firmware settings")
        onClicked: Changes.run(["systemctl", "reboot", "--firmware-setup"])
    }
}
