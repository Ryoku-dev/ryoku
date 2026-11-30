import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../ShellIndex.js" as ShellIndex
import ".."

// One subshell's settings: the rows its descriptors declare, drawn with Hub's own row controls,
// and the settings page it draws itself when it brings one. That page is the item's own QML, so
// it loads only while the item is unpacked and this page is on show. It runs in Settings, where
// the desktop's modules are not on the import path: a page that imports them fails to load, says
// so, and the descriptor rows stay.
Item {
    id: root

    required property var hub
    // one schema from ItemSchemas.schemas()
    property var schema: null
    property string pageId: "subshell-settings"
    property string shellRoot: ""
    readonly property alias layout: page.layout
    readonly property real columnX: page.columnX

    function focusRow(rowId) {
        page.focusRow(rowId);
    }

    readonly property string ownSection: root.schema ? root.schema.item + "/own" : ""
    readonly property bool hasOwn: !!root.schema && root.schema.embedded.length > 0

    // the store outlives the page, so Undo works from anywhere
    Component.onCompleted: Changes.ensureStore("items", Qt.resolvedUrl("ItemStore.qml"))

    // what an embedded page reads and writes: its own item's values, through Changes (so Undo works)
    QtObject {
        id: config
        readonly property string item: root.schema ? root.schema.item : ""
        readonly property var values: {
            Changes.revision;
            var store = Changes.stores["items"];
            return store && config.item !== "" ? store.values(config.item) : ({});
        }
        function bind(key) {
            return { store: "items", key: config.item + "/" + String(key) };
        }
        function get(key, fallback) {
            var v = Changes.value(config.bind(key));
            return v === undefined ? fallback : v;
        }
        function set(key, value, label) {
            Changes.set(config.bind(key), value, String(label || key), root.pageId);
        }
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: root.pageId
        schema: root.schema
        bodies: {
            var out = {};
            if (root.hasOwn)
                out[root.ownSection] = ownBody;
            return out;
        }
    }

    Component {
        id: ownBody
        Column {
            spacing: LithicTokens.space.s4

            Repeater {
                model: root.schema ? root.schema.embedded : []
                delegate: Column {
                    id: own
                    required property var modelData
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    readonly property string file: ShellIndex.filePath(root.schema.record, own.modelData.entry, root.shellRoot)
                    // the entry's nested page, as it asked for it with pageRequested
                    property string subpage: ""

                    Label {
                        width: parent.width
                        visible: root.schema.embedded.length > 1
                        text: own.modelData.name
                        typeRole: "row"
                    }
                    Plaque {
                        visible: own.subpage !== ""
                        kind: "quiet"
                        small: true
                        glyph: "arrow_back"
                        text: I18n.tr("Back")
                        onClicked: own.subpage = ""
                    }
                    Label {
                        width: parent.width
                        visible: own.file === "" || entry.status === Loader.Error
                        text: own.file === ""
                            ? I18n.tr("%1 draws this page itself. It shows here once the subshell is in use.").arg(root.schema.itemName)
                            : I18n.tr("This page needs parts of the desktop that Settings does not load, so it cannot show here.")
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Loader {
                        id: entry
                        width: parent.width
                        // the item's code runs only while this page is on show
                        active: own.file !== "" && root.visible
                        source: own.file !== "" ? "file://" + own.file : ""
                        opacity: status === Loader.Ready ? 1 : 0
                        ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
                        onLoaded: {
                            var item = entry.item;
                            if ("config" in item)
                                item.config = config;
                            if (typeof item.pageRequested === "object" || typeof item.pageRequested === "function")
                                item.pageRequested.connect(p => own.subpage = String(p || ""));
                        }
                        Binding {
                            target: entry.item
                            property: "page"
                            value: own.subpage
                            when: entry.item !== null && ("page" in entry.item)
                        }
                    }
                }
            }
        }
    }
}
