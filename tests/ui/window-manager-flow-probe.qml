import QtQuick
import Quickshell
import "Singletons"

ShellRoot {
    id: probe

    // Keep the real page and its controls, with only the system tools stubbed.
    Component.onCompleted: {
        Settings.loaded = true;
        Changes.desktopReady = true;
        ProviderSchema.ready = true;
    }

    property int step: 0
    property string command: ""
    readonly property var page: loader.item

    function expect(ok, why) {
        if (ok)
            return;
        console.log("WM-FLOW-FAILED", why, probe.command);
        tick.stop();
        Qt.quit();
    }

    function control(item, name) {
        if (item.visible && item.accessibleName === name)
            return item;
        for (let child of item.children) {
            const found = control(child, name);
            if (found)
                return found;
        }
        return null;
    }

    FloatingWindow {
        implicitWidth: 1080
        implicitHeight: 820
        Hub {
            id: frame
            anchors.fill: parent
            function runInTerminal(line, windowId, done, closeText) {
                probe.command = line;
            }
        }
        Loader {
            id: loader
            anchors.fill: parent

    // Keep the real page and its controls, with only the system tools stubbed.
    Component.onCompleted: setSource("pages/WindowManager.qml", {hub: frame})
        }
    }

    Timer {
        id: tick
        interval: 140
        repeat: true
        running: true
        onTriggered: {
            if (!page || !page.listed || page.swLoading)
                return;
            if (probe.step === 0) {
                const install = probe.control(page, "Install Sample");
                if (!install)
                    return;
                probe.expect(page.providers.length === 5, "provider list");
                probe.expect(!page.providerRow(page.providers[0]).switchable, "active");
                probe.expect(!page.providerRow(page.providers[4]).switchable, "unavailable");
                probe.expect(probe.control(page, "Switch to Local"), "local session");
                install.clicked();
            } else if (probe.step === 1) {
                probe.expect(page.swUpgrade && page.swAction === "Update and install", "system update must be disclosed");
                probe.expect(!probe.command, "ran before confirmation");
                page.startSwitch();
                probe.expect(probe.command === "ryoku wm use 'sample' --keep-previous --upgrade && ryoku-hub wm pending set 'sample'", "keep current session");
            } else if (probe.step === 5) {
                probe.command = "";
                probe.control(page, "Install Fresh").clicked();
            } else if (probe.step === 6) {
                probe.expect(!page.swUpgrade && page.swAction === "Install and switch", "fresh repository");
                page.startSwitch();
                probe.expect(probe.command === "ryoku wm use 'fresh' --keep-previous && ryoku-hub wm pending set 'fresh'", "ordinary install");
            } else if (probe.step === 10) {
                probe.command = "";
                page.openSwitch(page.providers[4]);
                probe.expect(page.swTarget.name === "fresh" && !probe.command, "unavailable provider opened");
                if (tick.running)
                    console.log("WM-FLOW-PASS");
                Qt.quit();
            }
            probe.step++;
        }
    }
}
