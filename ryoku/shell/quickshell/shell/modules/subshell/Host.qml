import QtQuick
import Quickshell
import shell.services

Scope {
    Variants {
        model: Quickshell.screens
        delegate: Item {
            id: host
            required property var modelData
            readonly property bool primary: Quickshell.screens.length > 0
                && Quickshell.screens[0].name === modelData.name
            readonly property bool selected: !!Shells.subshellItem && String(Shells.subshellEntry) !== ""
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
                onStatusChanged: if (status === Loader.Error) {
                    const failed = Shells.subshell;
                    console.warn("Subshell extras failed to load:", failed);
                    Qt.callLater(Shells.markSubshellBroken, failed);
                }
            }
        }
    }
}
