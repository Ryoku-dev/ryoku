pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../../ask/look"

// Tools: install apps and compress media sitting in the Stash or Downloads,
// through the same stash helpers the file-manager right-click menu uses. Enter
// installs or compresses the selected file; Ctrl+Enter compresses a video to
// fit Discord's free upload limit.
Item {
    id: root

    required property real s
    property bool active: false
    property string query: ""
    property var args: ({})
    property var memory: null
    property var source: null
    property real maximumHeight: height
    property int selectedIndex: 0
    property string openedTool: ""

    readonly property var items: source ? source.items : []
    readonly property int revision: source ? source.revision : 0
    readonly property bool busy: source ? source.busy : false
    readonly property var rows: {
        const observed = root.revision;
        const q = root.query.toLowerCase();
        return root.items.filter(item => !q || item.title.toLowerCase().includes(q) || item.subtitle.toLowerCase().includes(q));
    }
    readonly property var entry: root.rows.length ? root.rows[Math.min(root.selectedIndex, root.rows.length - 1)] : null
    readonly property string title: I18n.tr("Tools")
    readonly property string placeholder: I18n.tr("Filter tools")
    readonly property string status: root.busy ? (source ? source.note : "") : root.items.length ? I18n.tr("Enter installs or compresses the selected file") : I18n.tr("Drop an app or a video into Downloads or the Stash, then reopen Tools")
    readonly property var primaryAction: root.entry ? ({ label: root.entry.kind === "install" ? I18n.tr("Install") : I18n.tr("Compress"), glyph: root.entry.kind === "install" ? "system-software-install" : "compress", hint: "Enter" }) : null
    readonly property var secondaryAction: root.entry && root.entry.kind === "compress" ? ({ label: I18n.tr("Compress for Discord"), glyph: "smart_display", hint: "Ctrl+Enter" }) : null
    readonly property string actionNote: root.entry && root.entry.kind === "install" ? I18n.tr("Installing a system package asks for your password.") : root.entry && root.entry.kind === "compress" ? I18n.tr("Compress writes a smaller .min copy beside the original; Discord fits it under 10 MB.") : ""

    signal closeRequested()
    signal hud(string text)
    signal alert(string text)
    signal queryRequested(string text)

    function move(delta) {
        root.selectedIndex = Math.max(0, Math.min(root.rows.length - 1, root.selectedIndex + delta));
        list.positionViewAtIndex(root.selectedIndex, ListView.Contain);
    }
    function page(delta) { root.move(delta * Math.max(1, Math.floor(list.height / (34 * root.s)) - 1)); }
    function jumpSection(delta) {
        const here = root.rows[root.selectedIndex];
        let next = root.selectedIndex + delta;
        while (here && next >= 0 && next < root.rows.length && root.rows[next].group === here.group)
            next += delta;
        root.move(next - root.selectedIndex);
    }
    function handleEscape() { return false; }
    function activate() { if (root.entry && !root.busy) source.run(root.entry.id, false); }
    function activateSecondary() { if (root.entry && root.entry.kind === "compress" && !root.busy) source.run(root.entry.id, true); }
    function act(id) {}
    function selectArgs() {
        if (!root.args.tool || root.openedTool === root.args.tool)
            return;
        const index = root.rows.findIndex(row => row.id === root.args.tool);
        if (index >= 0) { root.openedTool = root.args.tool; root.selectedIndex = index; list.positionViewAtIndex(index, ListView.Contain); }
    }

    onArgsChanged: { root.openedTool = ""; root.selectArgs(); }
    onRowsChanged: { root.selectedIndex = Math.min(root.selectedIndex, Math.max(0, root.rows.length - 1)); root.selectArgs(); }
    onQueryChanged: root.selectedIndex = 0

    Connections {
        target: root.source
        function onRan(text) { root.hud(text); }
    }

    Shape { anchors.fill: list; visible: Look.boxed; s: root.s; fill: Look.card; cutSize: Look.cutCard }
    ListView {
        id: list
        x: 10 * root.s; y: 10 * root.s
        width: Math.floor((parent.width - 30 * root.s) * 0.51); height: parent.height - 20 * root.s
        clip: true; model: root.rows; currentIndex: root.selectedIndex
        boundsBehavior: Flickable.StopAtBounds
        section.property: "group"; section.criteria: ViewSection.FullString; section.labelPositioning: ViewSection.InlineLabels | ViewSection.CurrentLabelAtStart
        section.delegate: Shape {
            required property string section
            width: list.width; height: 30 * root.s; s: root.s; cutSize: Look.boxed ? Look.cutCard : 0; fill: Look.boxed ? Look.card : Look.frame
            Text { anchors.left: parent.left; anchors.leftMargin: 12 * root.s; anchors.verticalCenter: parent.verticalCenter; text: section; color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(12 * root.s); font.weight: Font.Medium }
        }
        delegate: Item {
            id: row
            required property var modelData
            required property int index
            width: list.width; height: 34 * root.s
            Shape { anchors.fill: parent; s: root.s; fill: row.index === root.selectedIndex ? Look.plate : hover.hovered ? Look.hover : "transparent"; part: "row"; Behavior on fill { ColorAnimation { duration: Look.dur(Look.plateMs) } } }
            Symbol { id: glyph; x: 12 * root.s; anchors.verticalCenter: parent.verticalCenter; s: root.s; size: 14; name: row.modelData.kind === "install" ? "system-software-install" : "compress"; ink: Lithic.fg3 }
            Text { x: glyph.x + 24 * root.s; width: trail.x - glyph.x - 32 * root.s; anchors.verticalCenter: parent.verticalCenter; text: row.modelData.title; elide: Text.ElideRight; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(13.5 * root.s) }
            Text { id: trail; anchors.right: parent.right; anchors.rightMargin: 12 * root.s; width: Math.min(implicitWidth, parent.width * 0.4); anchors.verticalCenter: parent.verticalCenter; text: row.modelData.subtitle; elide: Text.ElideRight; color: Lithic.fg3; font.family: Look.mono; font.pixelSize: Math.round(10.5 * root.s) }
            HoverHandler { id: hover }
            TapHandler { onTapped: root.selectedIndex = row.index; onDoubleTapped: root.activate() }
        }
        ScrollBar.vertical: ScrollBar { policy: ScrollBar.AsNeeded }
    }
    Text {
        visible: root.rows.length === 0; x: list.x + 16 * root.s; y: list.y + 30 * root.s; width: list.width - 32 * root.s
        text: root.query ? I18n.tr("No file matches") : I18n.tr("Nothing to install or compress yet. Drop an AppImage, package, video or image into Downloads or the Stash."); wrapMode: Text.Wrap; color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(14 * root.s)
    }
    Flickable {
        id: detail
        x: list.x + list.width + 10 * root.s; y: 10 * root.s
        width: parent.width - x - 10 * root.s; height: parent.height - 20 * root.s
        contentHeight: pane.height; clip: true; boundsBehavior: Flickable.StopAtBounds
        Shape {
            id: pane
            width: detail.width; height: content.height + 44 * root.s; visible: root.entry !== null
            s: root.s; cutSize: Look.cutCard; fill: Look.card; strokeColor: Look.cardStroke; strokeWidth: 1
            Column {
                id: content
                x: 22 * root.s; y: 22 * root.s; width: parent.width - 44 * root.s; spacing: 16 * root.s
                Text { width: parent.width; text: root.entry ? root.entry.title : ""; wrapMode: Text.Wrap; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(19 * root.s); font.weight: Font.DemiBold }
                Text { width: parent.width; text: root.entry ? root.entry.subtitle : ""; color: Lithic.fg2; font.family: Look.sans; font.pixelSize: Math.round(12.5 * root.s); wrapMode: Text.Wrap }
                Shape {
                    width: parent.width; height: pathText.implicitHeight + 28 * root.s; s: root.s; fill: Lithic.ground; strokeColor: Lithic.vein; strokeWidth: 1
                    Text { id: pathText; x: 14 * root.s; y: 14 * root.s; width: parent.width - 28 * root.s; text: root.entry ? root.entry.path : ""; wrapMode: Text.WrapAnywhere; color: Lithic.fg; font.family: Look.mono; font.pixelSize: Math.round(12 * root.s) }
                }
                Text { width: parent.width; text: root.actionNote; wrapMode: Text.Wrap; color: Lithic.fg; font.family: Look.sans; font.pixelSize: Math.round(14 * root.s); lineHeight: 1.4 }
                Flow {
                    width: parent.width; spacing: 8 * root.s
                    Repeater {
                        model: root.entry ? (root.entry.kind === "install" ? [I18n.tr("Needs password")] : [I18n.tr("Keeps the original"), I18n.tr("Discord: under 10 MB")]) : []
                        Chip { required property var modelData; s: root.s; tier: Look.lithic ? "quiet" : "line"; text: modelData }
                    }
                }
            }
        }
    }
}
