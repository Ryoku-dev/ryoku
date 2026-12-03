pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "../look"
import "../../oni" as Oni

Item {
    id: root

    required property real s
    property bool active: false
    property string query: ""
    property var args: ({})
    property real maximumHeight: 480 * s
    property var frame: ({ state: "idle" })
    readonly property bool oniEnabled: ShellSettings.get("oni.on", false) === true
    property bool started: false
    readonly property string machineState: String(frame.state || "idle")
    readonly property bool busy: machineState === "thinking" || machineState === "running" || machineState === "approval"
    readonly property bool inputReadOnly: busy
    readonly property string title: I18n.tr("Oni")
    readonly property string placeholder: I18n.tr("Ask about your system")
    readonly property real preferredWidth: 0
    readonly property string status: machineState === "running" ? I18n.tr("Running command…") : machineState === "thinking" ? I18n.tr("Thinking…") : ""
    readonly property var primaryAction: !oniEnabled || machineState === "approval" ? null : !busy && query.trim().length > 0 ? { label: I18n.tr("Ask Oni") } : null
    readonly property var secondaryAction: busy ? { label: I18n.tr("Cancel"), hint: "Ctrl+Enter" } : null
    readonly property var actions: []

    signal popRequested()
    signal alert(string text)

    implicitHeight: Math.min(maximumHeight, content.implicitHeight + 24 * s)

    function maybeStart() {
        if (root.active && root.oniEnabled && root.args && root.args.autoSubmit && !root.started && root.query.trim()) {
            root.started = true;
            root.ask();
        }
    }
    function ask() {
        if (!root.oniEnabled || root.busy || !root.query.trim()) return;
        Bus.call("oni.machine.start", { text: root.query.trim() }, (ok, value, error) => {
            if (!ok && root.active) root.frame = { state: "error", text: String(error || I18n.tr("Could not start Oni.")) };
        });
    }
    function activate() {
        if (root.machineState === "approval") {
            if (!commandScroller.atYEnd) return;
            Bus.call("oni.machine.approve", { id: root.frame.id }, (ok, value, error) => {
                if (!ok && root.active) root.frame = { state: "error", text: String(error || I18n.tr("The action expired.")) };
            });
        } else root.ask();
    }
    function activateSecondary() { if (root.busy) Bus.call("oni.machine.cancel", {}); }
    function handleEscape() {
        if (!root.busy) return false;
        Bus.call("oni.machine.cancel", {});
        return true;
    }
    function move(delta) {
        if (root.machineState === "approval") root.scrollCommand(delta * 32 * root.s);
    }
    function jumpSection(delta) { root.move(delta); }
    function page(delta) {
        if (root.machineState === "approval") root.scrollCommand(delta * commandScroller.height);
    }
    function scrollCommand(distance) {
        commandScroller.contentY = Math.max(0, Math.min(commandScroller.contentHeight - commandScroller.height, commandScroller.contentY + distance));
    }
    function act(id) {}

    onActiveChanged: {
        if (active) Qt.callLater(root.maybeStart);
        else Bus.call("oni.machine.cancel", {});
    }
    onQueryChanged: Qt.callLater(root.maybeStart)
    onArgsChanged: Qt.callLater(root.maybeStart)
    onOniEnabledChanged: if (!oniEnabled && active) root.popRequested()
    Component.onDestruction: if (active) Bus.call("oni.machine.cancel", {})

    BusTopic {
        topic: "oni_machine"
        active: root.active
        onUpdated: if (root.active && data) {
            if (data.id !== root.frame.id) commandScroller.contentY = 0;
            root.frame = data;
        }
    }

    Column {
        id: content
        x: 16 * root.s
        y: 12 * root.s
        width: Math.max(0, parent.width - 32 * root.s)
        spacing: 10 * root.s

        Label {
            width: parent.width
            visible: root.machineState !== "approval"
            text: I18n.tr("Questions and command output are sent to Oni's AI service. Output can include private file names or system information.")
            typeRole: "detail"; inkRole: "fg2"; wrapMode: Text.WrapAtWordBoundaryOrAnywhere; elide: Text.ElideNone
        }
        Label {
            width: parent.width
            visible: root.machineState === "thinking" || root.machineState === "running"
            text: root.status
            typeRole: "detail"; inkRole: "fg2"
        }
        Flickable {
            visible: !!root.frame.text && (root.machineState === "done" || root.machineState === "approval" || root.machineState === "error")
            width: parent.width
            height: visible ? Math.min(answer.implicitHeight, root.machineState === "approval" ? Math.min(54 * root.s, root.maximumHeight * 0.13) : Math.max(70 * root.s, root.maximumHeight * 0.45)) : 0
            contentWidth: width; contentHeight: answer.implicitHeight; clip: true
            Oni.OniAnswer { id: answer; width: parent.width; content: String(root.frame.text || "") }
        }
        Label {
            visible: root.machineState === "approval"
            width: parent.width
            text: I18n.tr("Command to run")
            typeRole: "label"; wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        }
        Shape {
            id: commandCard
            visible: root.machineState === "approval"
            width: parent.width
            height: visible ? commandScroller.height + 24 * root.s : 0
            s: root.s
            cutSize: Look.cutCard
            fill: Look.lithic ? Lithic.stone3 : Look.card
            strokeColor: Look.lithic ? Lithic.vein : Look.cardStroke
            strokeWidth: Qt.colorEqual(strokeColor, "transparent") ? 0 : 1
            Flickable {
                id: commandScroller
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                anchors.leftMargin: 14 * root.s
                anchors.rightMargin: 14 * root.s
                height: Math.min(commandText.implicitHeight, Math.max(60 * root.s, root.maximumHeight * 0.3))
                contentWidth: width; contentHeight: commandText.implicitHeight; clip: true
                Text {
                    id: commandText
                    width: parent.width
                    text: String(root.frame.command || "")
                    textFormat: Text.PlainText
                    color: Lithic.fg
                    font.family: Look.mono
                    font.pixelSize: Math.round(14 * root.s)
                    wrapMode: Text.WrapAtWordBoundaryOrAnywhere
                    lineHeight: 1.3
                    renderType: Text.NativeRendering
                }
            }
        }
        Label {
            visible: root.machineState === "approval" && commandScroller.contentHeight > commandScroller.height
            width: parent.width
            text: commandScroller.atYEnd ? I18n.tr("End of command.") : I18n.tr("Scroll or use the arrow keys to review the entire command.")
            typeRole: "detail"; inkRole: "fg2"; wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        }
        Label {
            visible: root.machineState === "approval"
            width: parent.width
            text: I18n.tr("Command output is sent to Oni's AI service and may contain private information.")
            typeRole: "detail"; inkRole: "fg2"; wrapMode: Text.WrapAtWordBoundaryOrAnywhere; elide: Text.ElideNone
        }
        Row {
            visible: root.busy
            spacing: 10 * root.s
            Plaque {
                text: I18n.tr("Cancel"); small: true; kind: "quiet"
                onClicked: root.activateSecondary()
            }
            Plaque {
                visible: root.machineState === "approval"
                text: I18n.tr("Run command"); small: true; kind: "gold"; glyph: "play_arrow"
                enabled: root.oniEnabled && commandScroller.atYEnd
                onClicked: root.activate()
            }
        }
    }
}
