pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../../ask/look"

// Tools: two clear pages, Install and Compress, over the files waiting in the
// Stash and Downloads. The selected file gets a preview and a plain account of
// what will happen; running a job turns the pane into a live progress card so
// the install or compress is watched without leaving the tab.
Item {
    id: root

    required property real s
    property bool active: false
    property string query: ""
    property var args: ({})
    property var memory: null
    property var source: null
    property real maximumHeight: height
    property string pageId: "install"
    property int selectedIndex: 0
    property string openedTool: ""

    readonly property var items: source ? source.items : []
    readonly property int revision: source ? source.revision : 0
    readonly property bool busy: source ? source.busy : false
    readonly property string note: source ? source.note : ""
    readonly property var progress: source ? source.progress : []
    readonly property string previewPath: source ? source.previewPath : ""
    readonly property bool previewBusy: source ? source.previewBusy : false
    readonly property var rows: {
        const observed = root.revision;
        const q = root.query.toLowerCase();
        const kind = root.pageId === "compress" ? "compress" : "install";
        return root.items.filter(item => item.kind === kind && (!q || item.title.toLowerCase().includes(q) || item.subtitle.toLowerCase().includes(q)));
    }
    readonly property var entry: root.rows.length ? root.rows[Math.min(root.selectedIndex, root.rows.length - 1)] : null
    readonly property bool isVideo: root.entry ? /\.(mp4|mkv|mov|webm|avi|m4v)$/i.test(root.entry.path) : false
    readonly property string title: I18n.tr("Tools")
    readonly property string placeholder: root.pageId === "compress" ? I18n.tr("Filter media") : I18n.tr("Filter installers")
    readonly property var pages: [
        { id: "install", label: I18n.tr("Install"), count: source ? source.installCount : 0 },
        { id: "compress", label: I18n.tr("Compress"), count: source ? source.compressCount : 0 }
    ]
    readonly property string status: root.busy ? root.note : root.rows.length ? (root.pageId === "compress" ? I18n.tr("Enter compresses; Ctrl+Enter fits Discord") : I18n.tr("Enter installs the selected app")) : (root.pageId === "compress" ? I18n.tr("Drop a video or image into Downloads or the Stash") : I18n.tr("Drop an AppImage or package into Downloads or the Stash"))
    readonly property var primaryAction: root.entry && !root.busy ? ({ label: root.pageId === "compress" ? I18n.tr("Compress") : I18n.tr("Install"), glyph: root.pageId === "compress" ? "compress" : "install_desktop", hint: "Enter" }) : null
    readonly property var secondaryAction: root.entry && root.pageId === "compress" && root.isVideo && !root.busy ? ({ label: I18n.tr("Compress for Discord"), glyph: "smart_display", hint: "Ctrl+Enter" }) : null
    readonly property string actionNote: root.pageId === "compress" ? I18n.tr("Writes a smaller .min copy beside the original. Discord targets under 10 MB.") : I18n.tr("Adds the app to your launcher. System packages ask for your password.")
    readonly property var actions: [
        { id: "browse", label: I18n.tr("Browse files…"), glyph: "folder_open", section: "" },
        { id: "refresh", label: I18n.tr("Refresh list"), glyph: "refresh", section: "" }
    ]

    signal closeRequested()
    signal hud(string text)
    signal alert(string text)
    signal queryRequested(string text)

    function move(delta) {
        root.selectedIndex = Math.max(0, Math.min(root.rows.length - 1, root.selectedIndex + delta));
        list.positionViewAtIndex(root.selectedIndex, ListView.Contain);
    }
    function page(delta) { root.move(delta * Math.max(1, Math.floor(list.height / (40 * root.s)) - 1)); }
    function jumpSection(delta) { root.move(delta); }
    function handleEscape() { return false; }
    function activate() { if (root.entry && !root.busy) source.run(root.entry.id, false); }
    function activateSecondary() { if (root.entry && root.pageId === "compress" && root.isVideo && !root.busy) source.run(root.entry.id, true); }
    function act(id) {
        if (!root.source)
            return;
        if (id === "browse")
            root.source.browse(root.pageId);
        else if (id === "refresh")
            root.source.scan();
    }
    function selectArgs() {
        if (!root.args.tool || root.openedTool === root.args.tool)
            return;
        const index = root.rows.findIndex(row => row.id === root.args.tool);
        if (index >= 0) { root.openedTool = root.args.tool; root.selectedIndex = index; list.positionViewAtIndex(index, ListView.Contain); }
    }

    onArgsChanged: { root.openedTool = ""; root.selectArgs(); }
    onRowsChanged: { root.selectedIndex = Math.min(root.selectedIndex, Math.max(0, root.rows.length - 1)); root.selectArgs(); }
    onQueryChanged: root.selectedIndex = 0
    onPageIdChanged: { root.selectedIndex = 0; if (root.memory) root.memory.set("tools.page", root.pageId); }
    onEntryChanged: if (root.source) root.source.previewFor(root.entry)
    Component.onCompleted: { if (root.memory) root.pageId = root.memory.get("tools.page", "install") === "compress" ? "compress" : "install"; }

    Connections {
        target: root.source
        function onRan(text) { root.hud(text); }
        function onPicked(id, kind) {
            root.pageId = kind === "compress" ? "compress" : "install";
            Qt.callLater(function() {
                const index = root.rows.findIndex(row => row.id === id);
                if (index >= 0) { root.selectedIndex = index; list.positionViewAtIndex(index, ListView.Contain); }
            });
        }
    }

    // the file list
    Shape { anchors.fill: list; visible: Look.boxed; s: root.s; fill: Look.card; cutSize: Look.cutCard }
    ListView {
        id: list
        x: 10 * root.s; y: 10 * root.s
        width: Math.floor((parent.width - 30 * root.s) * 0.46); height: parent.height - 20 * root.s
        clip: true; model: root.rows; currentIndex: root.selectedIndex
        boundsBehavior: Flickable.StopAtBounds
        delegate: Item {
            id: row
            required property var modelData
            required property int index
            width: list.width; height: 40 * root.s
            Shape { anchors.fill: parent; s: root.s; fill: row.index === root.selectedIndex ? Look.plate : hover.hovered ? Look.hover : "transparent"; part: "row"; Behavior on fill { ColorAnimation { duration: Look.dur(Look.plateMs) } } }
            Symbol { id: glyph; x: 12 * root.s; anchors.verticalCenter: parent.verticalCenter; s: root.s; size: 15; name: row.modelData.kind === "install" ? "install_desktop" : (/\.(mp4|mkv|mov|webm|avi|m4v)$/i.test(row.modelData.path) ? "movie" : "image"); ink: Lithic.fg3 }
            Text { x: glyph.x + 26 * root.s; width: trail.x - glyph.x - 34 * root.s; anchors.verticalCenter: parent.verticalCenter; text: row.modelData.title; elide: Text.ElideRight; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(13.5 * root.s) }
            Text { id: trail; anchors.right: parent.right; anchors.rightMargin: 12 * root.s; anchors.verticalCenter: parent.verticalCenter; text: root.source ? root.source.human(row.modelData.size) : ""; color: Lithic.fg3; font.family: Look.mono; font.pixelSize: Math.round(10.5 * root.s) }
            HoverHandler { id: hover }
            TapHandler { onTapped: root.selectedIndex = row.index; onDoubleTapped: root.activate() }
        }
        ScrollBar.vertical: ScrollBar { policy: ScrollBar.AsNeeded }
    }
    Text {
        visible: root.rows.length === 0 && !root.busy; x: list.x + 16 * root.s; y: list.y + 24 * root.s; width: list.width - 32 * root.s
        text: root.query ? I18n.tr("No file matches") : root.status; wrapMode: Text.Wrap; color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(13.5 * root.s); lineHeight: 1.4
    }

    // the preview / progress pane
    Flickable {
        id: detail
        x: list.x + list.width + 10 * root.s; y: 10 * root.s
        width: parent.width - x - 10 * root.s; height: parent.height - 20 * root.s
        contentHeight: pane.height; clip: true; boundsBehavior: Flickable.StopAtBounds
        Shape {
            id: pane
            width: detail.width; height: content.height + 36 * root.s
            s: root.s; cutSize: Look.cutCard; fill: Look.card; strokeColor: Look.cardStroke; strokeWidth: 1
            Column {
                id: content
                x: 18 * root.s; y: 18 * root.s; width: parent.width - 36 * root.s; spacing: 14 * root.s

                // auto-detect cue plus manual browse and refresh, always in reach
                Row {
                    width: parent.width; spacing: 8 * root.s
                    Text { anchors.verticalCenter: parent.verticalCenter; width: parent.width - browseBtn.width - refreshBtn.width - 16 * root.s; text: I18n.tr("Auto-detected from Downloads and the Stash"); color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(11.5 * root.s); elide: Text.ElideRight }
                    Shape {
                        id: browseBtn; anchors.verticalCenter: parent.verticalCenter; height: 28 * root.s; width: browseLabel.implicitWidth + 24 * root.s; s: root.s; part: "button"; fill: browseHover.hovered ? Look.hover : Look.plate
                        Text { id: browseLabel; anchors.centerIn: parent; text: I18n.tr("Browse…"); color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(12 * root.s) }
                        HoverHandler { id: browseHover }
                        TapHandler { onTapped: root.act("browse") }
                    }
                    Shape {
                        id: refreshBtn; anchors.verticalCenter: parent.verticalCenter; height: 28 * root.s; width: 28 * root.s; s: root.s; part: "button"; fill: refreshHover.hovered ? Look.hover : Look.plate
                        Symbol { anchors.centerIn: parent; s: root.s; size: 14; name: "refresh"; ink: Lithic.fg }
                        HoverHandler { id: refreshHover }
                        TapHandler { onTapped: root.act("refresh") }
                    }
                }

                // preview art: the image itself, a grabbed video frame, an app icon, or a type glyph
                Shape {
                    width: parent.width; height: 170 * root.s; s: root.s; fill: Lithic.ground; strokeColor: Lithic.vein; strokeWidth: 1
                    visible: root.entry !== null
                    Image {
                        anchors.fill: parent; anchors.margins: 8 * root.s
                        visible: root.previewPath !== ""
                        source: root.previewPath ? "file://" + root.previewPath : ""
                        fillMode: Image.PreserveAspectFit; asynchronous: true; smooth: true
                    }
                    Symbol {
                        anchors.centerIn: parent; s: root.s; size: 56
                        visible: root.previewPath === ""
                        name: root.entry ? (root.entry.kind === "install" ? "install_desktop" : (root.isVideo ? "movie" : "image")) : "image"
                        ink: Lithic.fg3
                    }
                    Text {
                        anchors.centerIn: parent; visible: root.previewBusy && root.previewPath === ""
                        text: I18n.tr("Making preview…"); color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(12 * root.s)
                    }
                }

                Text { width: parent.width; visible: root.entry !== null; text: root.entry ? root.entry.title : ""; wrapMode: Text.Wrap; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(18 * root.s); font.weight: Font.DemiBold }
                Text { width: parent.width; visible: root.entry !== null && !root.busy; text: root.entry ? root.entry.subtitle : ""; color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(12.5 * root.s) }
                Text { width: parent.width; visible: root.entry !== null && !root.busy; text: root.entry ? root.entry.path : ""; wrapMode: Text.WrapAnywhere; color: Lithic.fg3; font.family: Look.mono; font.pixelSize: Math.round(11 * root.s) }

                // live progress card, shown automatically while a job runs
                Shape {
                    width: parent.width; visible: root.busy; s: root.s; fill: Lithic.ground; strokeColor: Lithic.vein; strokeWidth: 1
                    height: progCol.height + 24 * root.s
                    Column {
                        id: progCol
                        x: 14 * root.s; y: 12 * root.s; width: parent.width - 28 * root.s; spacing: 8 * root.s
                        Row {
                            spacing: 10 * root.s
                            Working { active: root.busy; size: Math.round(16 * root.s) }
                            Text { anchors.verticalCenter: parent.verticalCenter; text: root.note; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(13 * root.s); width: progCol.width - 26 * root.s; elide: Text.ElideRight }
                        }
                        Repeater {
                            model: root.progress
                            Text { required property var modelData; width: progCol.width; text: modelData; color: Lithic.fg2; font.family: Look.mono; font.pixelSize: Math.round(10.5 * root.s); elide: Text.ElideRight }
                        }
                    }
                }

                Text { width: parent.width; visible: root.entry !== null && !root.busy; text: root.actionNote; wrapMode: Text.Wrap; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(13.5 * root.s); lineHeight: 1.4 }
                Flow {
                    width: parent.width; spacing: 8 * root.s; visible: root.entry !== null && !root.busy
                    Repeater {
                        model: root.entry ? (root.pageId === "install" ? [I18n.tr("Adds to launcher"), I18n.tr("System packages need password")] : [I18n.tr("Keeps the original")].concat(root.isVideo ? [I18n.tr("Discord: under 10 MB")] : [])) : []
                        Chip { required property var modelData; s: root.s; tier: Look.lithic ? "quiet" : "line"; text: modelData }
                    }
                }
            }
        }
    }
}
