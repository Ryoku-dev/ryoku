import QtQuick
import Quickshell
import shell.services

Scope {
    id: root

    // Set once Ryoku's own desktop layers have drawn their first frame. A store
    // desktop's files compile on the same loader thread Ryoku's own surfaces
    // load through, so starting it earlier holds their first frame back for as
    // long as it takes to compile. Latched: a screen added later never unloads it.
    property bool desktopPainted: false
    property bool started: false
    onDesktopPaintedChanged: if (root.desktopPainted) root.started = true
    Component.onCompleted: if (root.desktopPainted) root.started = true

    Variants {
        model: Quickshell.screens
        delegate: Item {
            id: host
            required property var modelData
            readonly property bool primary: Quickshell.screens.length > 0
                && Quickshell.screens[0].name === modelData.name
            readonly property bool selected: root.started
                && !!Shells.subshellItem && String(Shells.subshellEntry) !== ""
                && (Shells.subshellItem.frameHost !== "primary" || host.primary)
            width: 0
            height: 0
            function load() {
                if (!surface) return;
                if (host.selected)
                    surface.setSource(Shells.subshellEntry, { modelData: host.modelData });
                else
                    surface.source = "";
            }
            onSelectedChanged: load()
            Component.onCompleted: load()
            Connections {
                target: Shells
                function onSubshellEntryChanged() { host.load(); }
            }

            Loader {
                id: surface
                active: host.selected
                // The store desktop compiles and builds off the main thread, so a
                // heavy one never stalls what Ryoku has already drawn.
                asynchronous: true
                onStatusChanged: if (status === Loader.Error) {
                    const failed = Shells.subshell;
                    console.warn("Subshell extras failed to load:", failed);
                    Qt.callLater(Shells.markSubshellBroken, failed);
                }
            }
        }
    }
}
