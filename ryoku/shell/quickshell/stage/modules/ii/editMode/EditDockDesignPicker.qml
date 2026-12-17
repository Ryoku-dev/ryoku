pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic as L
import Ryoku.Ui.Singletons
import stage.modules.common.widgets
import stage.services
import shell.services as ShellServices

StyledFlickable {
    id: root

    property string currentValue: "ryoku"
    signal selected(string value)

    contentHeight: column.implicitHeight
    clip: true

    property var storeDocks: []
    property string updatingId: ""
    property string failedId: ""
    readonly property var contributions: ShellServices.Shells.contributions("dock")
    readonly property var standalone: root.storeDocks.filter(dock =>
        !root.contributions.some(choice => choice.id === dock.id))
    readonly property var installed: root.contributions.map(dock => ({
        id: dock.id,
        name: dock.name || dock.id,
        summary: dock.description || dock.record?.summary || dock.record?.name || ""
    })).concat(root.standalone.filter(dock => dock.installed))
    readonly property var available: root.standalone.filter(dock => !dock.installed)

    // New docks come with subshells in RyoStore. An update replaces an existing view in place.
    function browseStore() {
        Spawn.runApp(["ryostore", "open", "subshells"], { label: "ryostore" });
    }
    function updateDock(id) {
        if (!id || root.updatingId !== "")
            return;
        root.failedId = "";
        root.updatingId = id;
        dockUpdate.command = ["ryostore", "install", "docks", id];
        dockUpdate.running = true;
    }

    Process {
        id: storeCatalog
        command: ["ryostore", "catalog", "--category", "docks"]
        running: true
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const catalog = JSON.parse(this.text || "{}");
                    root.storeDocks = (catalog.items || [])
                        .filter(item => item.category === "docks"
                            && !(item.unavailable === true && item.installed !== true))
                        .map(item => ({
                            id: item.id,
                            name: item.name || item.id,
                            summary: item.summary || "",
                            installed: item.installed === true,
                            updateAvailable: item.updateAvailable === true
                        }));
                } catch (e) {
                    root.storeDocks = [];
                }
            }
        }
    }

    Connections {
        target: ShellServices.DockProducts
        function onRowsChanged() { storeCatalog.running = true; }
    }

    Process {
        id: dockUpdate
        onExited: exitCode => {
            if (exitCode !== 0)
                root.failedId = root.updatingId;
            root.updatingId = "";
            storeCatalog.running = true;
        }
    }

    component DesignGroup: L.Section {
        id: group
        required property var designs
        property bool inStore: false
        visible: group.designs.length > 0
        width: column.width

        L.Slab {
            width: parent.width
            Column {
                width: parent.width
                Repeater {
                    model: group.designs

                    delegate: L.SettingRow {
                        id: choice
                        required property var modelData
                        required property int index
                        readonly property bool chosen: !group.inStore && root.currentValue === modelData.id
                        width: parent.width
                        first: index === 0
                        last: index === group.designs.length - 1
                        title: modelData.name
                        detail: root.failedId === modelData.id
                            ? Translation.tr("Update failed. Try again or open RyoStore.")
                            : modelData.summary
                        activatable: true
                        Accessible.role: group.inStore ? Accessible.Button : Accessible.RadioButton
                        Accessible.checked: chosen
                        onActivated: {
                            if (group.inStore)
                                root.browseStore();
                            else if (!choice.chosen)
                                root.selected(choice.modelData.id);
                        }

                        L.Plaque {
                            visible: !group.inStore && choice.modelData.updateAvailable === true
                            small: true
                            kind: "tonal"
                            busy: root.updatingId === choice.modelData.id
                            enabled: root.updatingId === "" || busy
                            text: busy ? Translation.tr("Updating") : Translation.tr("Update")
                            accessibleName: Translation.tr("Update %1").arg(choice.title)
                            onClicked: root.updateDock(choice.modelData.id)
                        }
                        L.Glyph {
                            anchors.verticalCenter: parent.verticalCenter
                            name: group.inStore ? "open_in_new" : choice.chosen ? "check_circle" : "radio_button_unchecked"
                            ink: choice.chosen ? L.Lithic.gold : L.Lithic.fg3
                            filled: choice.chosen
                        }
                    }
                }
            }
        }
    }

    Column {
        id: column
        width: root.width

        DesignGroup {
            title: Translation.tr("Built in")
            designs: [
                { id: "ryoku", name: Translation.tr("Ryoku"), summary: Translation.tr("Islands, rail and other shapes") },
                { id: "none", name: Translation.tr("None"), summary: Translation.tr("Hide the dock on every monitor") }
            ]
        }
        DesignGroup {
            title: Translation.tr("Installed")
            designs: root.installed
        }
        DesignGroup {
            title: Translation.tr("Install from RyoStore")
            designs: root.available
            inStore: true
        }
        L.Plaque {
            width: parent.width
            kind: "tonal"
            glyph: "storefront"
            text: Translation.tr("Browse RyoStore")
            onClicked: root.browseStore()
        }
    }
}
