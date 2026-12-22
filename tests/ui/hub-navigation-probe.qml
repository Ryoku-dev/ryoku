import QtQuick
import Quickshell
import "Singletons"
import "registry/registry.js" as Registry

// A page created during incubation can still be loading when setSource returns.
ShellRoot {
    LazyLoader {
        activeAsync: true
        FloatingWindow {
            id: win
            implicitWidth: 1280
            implicitHeight: 800
            Hub { id: hub; anchors.fill: parent }

            // RYOKU_HUB_START=binder: a cold start on the binder, which is Home's own sheet
            readonly property bool cold: Quickshell.env("RYOKU_HUB_START") === "binder"
            Component.onCompleted: {
                if (win.cold) {
                    win.step = 6;
                    return;
                }
                hub.navigate("style", "", true);
                hub.navigate("window-style", "corner-radius", true);
            }

            property int step: 0
            property int attempts: 0
            Timer {
                running: true
                repeat: true
                interval: 100
                onTriggered: {
                    const page = hub.outlined;
                    if (++win.attempts > 100) {
                        console.log("HUB-NAV-FAIL", win.step, hub.pageId, page, hub.outline);
                        Qt.quit();
                        return;
                    }
                    switch (win.step) {
                    case 0:
                        if (!page || page.pageId !== "window-style" || !page.visible || page.width <= 0)
                            return;
                        // A failed command followed by an invalid response must not enable edits.
                        if (!Changes.desktopReadFailed || Changes.desktopReady || page.rowItems["corner-radius"]
                                || !page.rowItems["panel-glass"]?.settingRow.unavailable)
                            return;
                        Changes.reloadDesktop();
                        break;
                    case 1:
                        // No daemon or shell.json. Desktop rows still have their own values.
                        if (page?.rowItems["corner-radius"]?.rowControl.value !== 9 || page.highlightId !== "corner-radius")
                            return;
                        Settings.apply({theme: {effects: {glass: false}}});
                        break;
                    case 2:
                        if (page?.rowItems["panel-glass"]?.rowControl.value !== false || page.rowItems["panel-glass"].settingRow.unavailable)
                            return;
                        hub.navigate("style", "", true);
                        break;
                    case 3:
                        if (!page || page.pageId !== "style" || !page.rowItems.contrast)
                            return;
                        Registry.pages.keyboard.file = "MissingPage";
                        hub.navigate("keyboard", "", true);
                        break;
                    case 4:
                        const error = win.findError(hub);
                        if (!error)
                            return;
                        Registry.pages.keyboard.file = "Keyboard";
                        error.actionTriggered(0);
                        break;
                    case 5:
                        if (!page || page.pageId !== "keyboard" || !page.visible || !page.layout.length || win.findError(hub))
                            return;
                        // Home was never loaded here, so the binder has to wait for it
                        hub.navigate("binder");
                        break;
                    case 6:
                        if (hub.pageId !== "" || !win.findBinder(hub.overlayItem))
                            return;
                        console.log("HUB-NAV-PASS");
                        Qt.quit();
                        return;
                    }
                    win.step++;
                }
            }

            function findBinder(item) {
                return Array.from(item.children).some(child => (child.opened === true && child.pendingSealed !== undefined) || win.findBinder(child));
            }
            function findError(item) {
                if (!item.visible)
                    return null;
                if (item.actionTriggered && item.actions && item.actions[0]?.glyph === "refresh")
                    return item;
                for (const child of item.children) {
                    const found = win.findError(child);
                    if (found)
                        return found;
                }
                return null;
            }
        }
    }
}
