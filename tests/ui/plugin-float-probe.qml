import QtQuick
import Quickshell
import shell.services
import "modules/bar" as Bar

// Drives PluginFloatHost through the ShellState surface bus, as
// `ryoku-shell plugin <id>` does. Each step waits for discover.sh to answer.
ShellRoot {
    Bar.PluginFloatHost { id: host }

    property int step: 0
    function fail(why) {
        console.log("PLUGIN-FLOAT-FAIL " + why);
        Qt.quit();
    }

    Timer {
        interval: 1200
        running: true
        repeat: true
        onTriggered: {
            switch (step++) {
            case 0:
                ShellState.requestSurface("plugin:fixture", "", undefined);
                break;
            case 1:
                if (host.openId !== "fixture")
                    return fail("the command did not open the plugin: " + host.openId);
                if (!host.service.item || host.service.item.marker !== "service-up")
                    return fail("the plugin's service never loaded");
                if (!host.service.item.shown || host.service.item.budget <= 0)
                    return fail("the plugin's content never came up: " + host.service.item.budget);
                ShellState.requestSurface("plugin:fixture", "", undefined);
                if (host.open)
                    return fail("asking again left it open");
                ShellState.requestSurface("plugin:off", "", undefined);
                ShellState.requestSurface("plugin:missing", "", undefined);
                break;
            case 2:
                if (host.open)
                    return fail("a disabled or unknown plugin opened: " + host.openId);
                ShellState.surfaceHosts = 1;
                ShellState.requestSurface("plugin:fixture", "", undefined);
                break;
            case 3:
                if (host.open)
                    return fail("opened beside a mounted frame host");
                ShellState.surfaceHosts = 0;
                ShellState.requestSurface("plugin:fixture", "", undefined);
                break;
            case 4:
                if (!host.open)
                    return fail("did not reopen");
                ShellState.closeSurface("", "");
                if (host.open)
                    return fail("close all menus left it open");
                console.log("PLUGIN-FLOAT-PASS");
                Qt.quit();
            }
        }
    }
}
