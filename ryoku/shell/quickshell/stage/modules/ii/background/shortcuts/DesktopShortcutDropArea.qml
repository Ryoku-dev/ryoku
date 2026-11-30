pragma ComponentBehavior: Bound

import QtQuick

DropArea {
    id: root
    required property string screenName
    property var iconsLayer: null
    property bool available: true
    enabled: available
    keys: ["application/x-ii-desktop-shortcut", "text/uri-list"]

    function pointFor(event) {
        return root.iconsLayer ? root.iconsLayer.mapFromItem(root, event.x, event.y) : Qt.point(event.x, event.y);
    }
    function updateTarget(event) {
        if (root.iconsLayer) {
            const p = root.pointFor(event);
            root.iconsLayer.dropTargetId = root.iconsLayer.targetAt(p.x, p.y, "");
        }
    }
    onEntered: event => root.updateTarget(event)
    onPositionChanged: event => root.updateTarget(event)
    onExited: { if (iconsLayer) iconsLayer.dropTargetId = ""; }
    onDropped: event => root.handleDrop(event)
    function handleDrop(event) {
        const p = root.pointFor(event);
        const target = root.iconsLayer?.dropTargetId ?? "";
        if (root.iconsLayer)
            root.iconsLayer.dropTargetId = "";
        // The cell centred on the pointer; the store lands it on the
        // nearest free cell of the grid.
        const x = p.x - DesktopShortcuts.cellWidth / 2;
        const y = p.y - DesktopShortcuts.cellHeight / 2;
        if (event.formats.indexOf("application/x-ii-desktop-shortcut") !== -1) {
            try {
                const data = JSON.parse(event.getDataAsString("application/x-ii-desktop-shortcut"));
                const apps = Array.isArray(data.apps) ? data.apps.map(id => DesktopShortcuts.application(id)).filter(app => app !== null) : [];
                const entries = data.type === "group" ? [{ id: "group:" + Date.now(), type: "group", name: data.name || "", apps: apps }] : apps;
                if (entries.length && DesktopShortcuts.add(root.screenName, entries, x, y, target))
                    event.accept(Qt.CopyAction);
            } catch (error) {
                console.warn("[DesktopShortcuts] Invalid shortcut drop:", error);
            }
        } else if (event.hasUrls && DesktopShortcuts.importUrls(root.screenName,
            Array.from(event.urls, url => String(url)), x, y, target)) {
            event.accept(Qt.CopyAction);
        }
    }
}
