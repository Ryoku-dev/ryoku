import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/shells"
import "../schema/dock.js" as Schema
import "../ShellIndex.js" as ShellIndex
import ".."

Item {
    id: root
    required property var hub
    property var storeDocks: []
    property var storeNames: ({})

    // a stored dock that nothing here provides stays listed for the whole visit,
    // so choosing another one does not rebuild the row under the keyboard
    readonly property string currentDock: String(Changes.value(Schema.row("dock-design").bind) || "ryoku")
    property var strayDocks: []
    onCurrentDockChanged: root.keepStray()
    function keepStray() {
        var id = root.currentDock;
        if (root.strayDocks.indexOf(id) < 0 && !root.knownDocks().some(d => d.value === id))
            root.strayDocks = root.strayDocks.concat([id]);
    }

    function knownDocks() {
        var out = [{ label: "Ryoku", value: "ryoku" }];
        var seen = { ryoku: true };
        ShellIndex.contributions(shells.index, "dock").forEach(d => {
            if (seen[d.id])
                return;
            seen[d.id] = true;
            out.push({ label: d.name === d.itemName ? d.name : I18n.tr("%1 from %2").arg(d.name).arg(d.itemName), value: d.id });
        });
        root.storeDocks.forEach(d => {
            if (seen[d.id])
                return;
            seen[d.id] = true;
            out.push({ label: d.name, value: d.id });
        });
        return out;
    }

    // every dock that can draw: the two built in, those bar styles bring, and those installed from Ryostore
    readonly property var dockOptions: {
        var out = root.knownDocks();
        root.strayDocks.forEach(id => {
            if (!out.some(d => d.value === id))
                out.push({ label: id === "none" ? I18n.tr("None")
                    : root.storeNames[id] ? I18n.tr("%1 (not installed)").arg(root.storeNames[id])
                    : I18n.tr("A dock that is not installed"), value: id });
        });
        return out;
    }

    readonly property bool dockOn: Changes.value(Schema.row("dock-show").bind) === true

    // the active bar style may draw a dock of its own instead
    readonly property var dockOwner: {
        var item = ShellIndex.item(shells.index, String(Settings.get("barStyle") || shells.index.fallback || ""));
        if (!item || !Array.isArray(item.owns) || item.owns.indexOf("dock") < 0)
            return null;
        var key = String((item.ownsSetting || {}).dock || "");
        return key === "" || Settings.get(key) !== false ? item : null;
    }

    readonly property var schema: ({
        title: Schema.title,
        lead: Schema.lead,
        sections: Schema.sections,
        related: Schema.related,
        rows: Schema.rows.map(r => r.id === "dock-design"
            ? Object.assign({}, r, { options: root.dockOptions }) : r)
    })
    readonly property string stateLine: root.dockOwner
        ? I18n.tr("%1 draws its own dock.").arg(root.dockOwner.name || root.dockOwner.id)
        : root.dockOn ? I18n.tr("The dock is on.") : I18n.tr("The dock is off.")

    function focusRow(rowId) { page.focusRow(rowId); }
    Component.onCompleted: root.keepStray()

    ShellIndexFile { id: shells }
    ShellPreviews { id: media }
    readonly property var currentScreenshots: {
        var shots = media.screenshots("dock", root.currentDock);
        if (shots.length > 0) return shots;
        var dock = root.storeDocks.find(d => d.id === root.currentDock);
        return dock ? dock.screenshots : [];
    }

    Process {
        id: dockCatalogue
        command: ["ryostore", "catalog", "--category", "docks", "--installed"]
        running: true
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    var docks = (JSON.parse(this.text || "{}").items || []).filter(i => i.category === "docks");
                    var names = {};
                    docks.forEach(i => names[String(i.id)] = String(i.name || i.id));
                    root.storeNames = names;
                    root.storeDocks = docks.filter(i => i.installed === true).map(i => ({ id: String(i.id), name: String(i.name || i.id), screenshots: i.screenshots || [] }));
                } catch (e) {
                    root.storeDocks = [];
                }
            }
        }
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "dock"
        schema: root.schema
        stateLine: root.stateLine
        footers: ({ dock: dockFooter })
    }

    Component {
        id: dockFooter
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            ScreenshotGallery {
                id: dockPictures
                width: parent.width
                visible: root.currentScreenshots.length > 0
                images: root.currentScreenshots
                title: root.dockOptions.find(d => d.value === root.currentDock)?.label || root.currentDock
                showCover: false
                onEnlarge: index => dockViewer.view(index)
            }
            PictureDialog {
                id: dockViewer
                parent: root.hub.overlayItem
                heading: dockPictures.title
                images: dockPictures.images
            }
            Label {
                width: parent.width
                visible: !!root.dockOwner
                text: I18n.tr("%1, the bar style in use, draws its own dock, so these settings wait until you use a style without one.").arg(root.dockOwner ? (root.dockOwner.name || root.dockOwner.id) : "")
                typeRole: "detail"
                inkRole: "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            ComponentDesignShelf {
                width: parent.width
                kind: "dock"
                overlayParent: root.hub.overlayItem
            }
        }
    }

}
