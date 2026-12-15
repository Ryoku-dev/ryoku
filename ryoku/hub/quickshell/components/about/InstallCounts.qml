import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// Ryostore owns consent. Loading Settings and returning from Ryostore only read it.
Column {
    id: root

    property string saved: ""
    property bool busy: false
    property string failure: ""
    readonly property bool windowActive: Window.active
    spacing: LithicTokens.space.s1

    function refresh(expected, failed) {
        if (root.busy)
            return;
        root.busy = true;
        Changes.run(["ryostore-content", "telemetry", "status"], function(ok, out) {
            var state = ok ? out.trim() : "";
            root.saved = state === "on" || state === "off" ? state : "";
            root.failure = !root.saved ? I18n.tr("Status unavailable")
                : failed || (expected && root.saved !== expected) ? I18n.tr("Change failed") : "";
            root.busy = false;
        }, { timeout: 4000 });
    }

    function change(on) {
        if (root.busy || !root.saved)
            return;
        root.busy = true;
        Changes.run(["ryostore-content", "telemetry", on ? "enable" : "disable"], function(ok) {
            root.busy = false;
            root.refresh(on ? "on" : "off", !ok);
        }, { timeout: 6000 });
    }

    Component.onCompleted: refresh()
    onWindowActiveChanged: if (windowActive && root.visible) refresh()

    Toggle {
        id: control
        visible: root.saved !== ""
        enabled: !root.busy
        Accessible.name: I18n.tr("Share install counts")
        Binding { target: control; property: "checked"; value: root.saved === "on"; when: !root.busy }
        onToggled: root.change(checked)
    }

    Label {
        visible: root.failure !== ""
        text: root.failure
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        width: Math.min(implicitWidth, Lithic.style.size.settingsControlMax)
    }

    Plaque {
        visible: !root.saved && root.failure !== ""
        enabled: !root.busy
        kind: "quiet"
        small: true
        glyph: "refresh"
        text: I18n.tr("Retry")
        onClicked: root.refresh()
    }
}
