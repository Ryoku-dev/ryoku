pragma Singleton
import QtQuick
import Quickshell
import Ryoku.Ui as RyokuUi

Singleton {
    id: root

    property bool open: false
    property var screen: null

    // every Scene hears this; the focused output answers, or the first bar-on
    // output when the focused one's bar is off and hosts no Scene
    signal quickSettingsRequested()

    function show(target) {
        if (root.open)
            return;
        root.screen = target || (Quickshell.screens.length > 0 ? Quickshell.screens[0] : null);
        root.open = root.screen !== null;
    }

    function close() {
        root.open = false;
        root.screen = null;
    }

    RyokuUi.BusIpcHandler {
        target: "kairos"
        function settings(): void {
            root.show(null);
        }
        function quickSettings(): void {
            root.quickSettingsRequested();
        }
    }
}
