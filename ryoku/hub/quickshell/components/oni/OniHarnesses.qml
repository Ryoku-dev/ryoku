pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Column {
    id: root
    required property var host
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s2

    readonly property bool oniEnabled: Settings.ready && Settings.get("oni.on") === true
    readonly property string selectedHarness: String(Settings.get("oni.harness") || "")
    property bool selecting: false
    property string selectionError: ""
    property var harnesses: []
    property bool loaded: false
    property bool busy: false
    property string error: ""
    property string operation: ""
    property bool refreshPending: false
    property bool statusFresh: false
    property bool preserveErrorOnList: false

    function selectionDetail() {
        if (!Settings.ready)
            return I18n.tr("Waiting for settings…");
        if (!root.selectedHarness)
            return I18n.tr("No harness selected. Connect an installed harness, then select it below.");
        if (!root.statusFresh)
            return I18n.tr("Selected: %1. Refresh the harness list to check its connection.").replace("%1", root.selectedHarness);
        for (var i = 0; i < root.harnesses.length; i++) {
            var harness = root.harnesses[i];
            if (String(harness.id) === root.selectedHarness) {
                var name = String(harness.name || harness.id);
                if (harness.installed && harness.connected)
                    return I18n.tr("%1 powers the Alt+Space assistant.").replace("%1", name);
                return I18n.tr("%1 is selected but unavailable. Install or reconnect it, or select another connected harness below.").replace("%1", name);
            }
        }
        return I18n.tr("%1 is selected but was not found. Select a connected harness below.").replace("%1", root.selectedHarness);
    }
    function selectHarness(id) {
        if (!root.visible || root.selecting || !Settings.ready || !root.statusFresh)
            return;
        root.selectionError = "";
        root.selecting = true;
        Settings.patch("oni.harness", id, function(ok, why) {
            root.selecting = false;
            if (!ok)
                root.selectionError = String(why || I18n.tr("Could not save the selected harness. Try again."));
        });
    }

    function refresh() {
        if (!root.visible)
            return;
        if (root.busy) {
            root.refreshPending = true;
            return;
        }
        root.refreshPending = false;
        root.run(["ryoku-oni", "harness", "list"], "list");
    }
    function change(id, connected) {
        if (!root.visible || root.busy)
            return;
        root.error = "";
        root.statusFresh = false;
        root.run(["ryoku-oni", "harness", connected ? "disconnect" : "connect", id], "change");
    }
    function run(command, operation) {
        root.busy = true;
        root.operation = operation;
        var p = worker.createObject(root, { command: command, operation: operation });
        p.running = true;
    }
    function finished(operation, out, err, ok) {
        root.busy = false;
        root.operation = "";
        if (!ok) {
            var message = String(err || "").trim() || I18n.tr("Could not contact Oni. Try again.");
            root.error = operation === "list" && root.preserveErrorOnList && root.error !== ""
                    ? root.error + "\n" + message : message;
            if (operation === "list")
                root.statusFresh = false;
        } else if (operation === "list") {
            try {
                var result = JSON.parse(out);
                if (!result || !Array.isArray(result.harnesses))
                    throw new Error("invalid response");
                root.harnesses = (result.harnesses || []).slice().sort(function (a, b) {
                    return (b.recommended === true ? 1 : 0) - (a.recommended === true ? 1 : 0);
                });
                root.loaded = true;
                root.statusFresh = true;
                if (!root.preserveErrorOnList)
                    root.error = "";
            } catch (e) {
                var invalid = I18n.tr("Oni returned an invalid harness list.");
                root.error = root.preserveErrorOnList && root.error !== ""
                        ? root.error + "\n" + invalid : invalid;
                root.statusFresh = false;
            }
        }
        if (operation === "change") {
            root.preserveErrorOnList = !ok;
            root.refreshPending = true;
        } else {
            root.preserveErrorOnList = false;
        }
        if (root.refreshPending && root.visible)
            Qt.callLater(root.refresh);
    }
    onVisibleChanged: if (visible) root.refresh()
    Connections {
        target: root.host
        function onRefreshHarnesses() { root.refresh(); }
    }
    Component.onCompleted: root.refresh()

    property Component worker: Component {
        Process {
            id: proc
            property string operation: ""
            property bool started: false
            property bool finishedOnce: false
            stdout: StdioCollector { id: output }
            stderr: StdioCollector { id: errors }
            onStarted: { started = true; deadline.start(); }
            function finish(ok) {
                if (finishedOnce) return;
                finishedOnce = true;
                deadline.stop();
                root.finished(operation, output.text, errors.text, ok);
                destroy();
            }
            onExited: (code, status) => finish(code === 0)
            onRunningChanged: if (!running && !started) finish(false)
            property Timer deadline: Timer {
                interval: 30000
                onTriggered: { proc.running = false; proc.finish(false); }
            }
        }
    }

    Label {
        width: parent.width
        text: I18n.tr("Connect the harnesses you use. Each keeps its own models, credentials and routing; Oni adds Ryoku integration only when you choose to connect it.")
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: !root.oniEnabled
        text: Settings.ready ? I18n.tr("Oni is off. You can manage connections, but Oni tasks cannot run until it is enabled.") : I18n.tr("Waiting for settings…")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: root.error !== ""
        text: root.error
        textFormat: Text.PlainText
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    SettingRow {
        width: parent.width
        title: I18n.tr("Alt+Space assistant")
        detail: root.selectionDetail()
    }
    Label {
        width: parent.width
        visible: root.selectionError !== ""
        text: root.selectionError
        textFormat: Text.PlainText
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    SettingRow {
        width: parent.width
        title: I18n.tr("Harnesses")
        detail: root.busy && !root.loaded ? I18n.tr("Checking installed harnesses…") :
                !root.loaded ? I18n.tr("Harness status is unavailable.") :
                !root.statusFresh ? I18n.tr("Showing the last known status; refresh to try again.") :
                root.harnesses.length === 0 ? I18n.tr("No harnesses were found.") : I18n.tr("Connect an installed harness, then choose which one powers the assistant.")
        Plaque {
            small: true
            kind: "line"
            text: I18n.tr("Refresh")
            enabled: !root.busy
            onClicked: root.refresh()
        }
    }
    Repeater {
        model: root.harnesses
        delegate: SettingRow {
            id: row
            required property var modelData
            width: root.width
            title: String(modelData.name || modelData.id || "") + (modelData.recommended === true ? " · " + I18n.tr("Recommended") : "")
            detail: (modelData.status === "connected" ? I18n.tr("Connected") :
                     modelData.status === "needs_action" ? I18n.tr("Action needed") :
                     modelData.status === "available" ? I18n.tr("Available") :
                     modelData.status === "missing" ? I18n.tr("Not installed") :
                     modelData.status === "unsupported" ? I18n.tr("Unsupported") :
                     modelData.status === "conflict" ? I18n.tr("Conflict · Existing integration files need your attention before they can be changed.") :
                     modelData.status === "update" ? I18n.tr("Update available · Disconnect and reconnect to install the current Ryoku integration.") :
                     I18n.tr("Status unavailable")) +
                    (modelData.detail ? " · " + String(modelData.detail) : "")
            Row {
                spacing: LithicTokens.space.s2
                Plaque {
                    small: true
                    kind: "line"
                    text: root.selectedHarness === String(row.modelData.id) ? I18n.tr("Selected") : I18n.tr("Select")
                    enabled: Settings.ready && !root.busy && !root.selecting && root.statusFresh &&
                             row.modelData.installed === true && row.modelData.connected === true &&
                             root.selectedHarness !== String(row.modelData.id)
                    onClicked: root.selectHarness(String(row.modelData.id))
                }
                Plaque {
                    small: true
                    kind: "line"
                    text: row.modelData.status === "connected" || row.modelData.status === "update" || row.modelData.status === "needs_action"
                          ? I18n.tr("Disconnect") : I18n.tr("Connect")
                    enabled: !root.busy && !root.selecting && root.statusFresh &&
                             (row.modelData.status === "connected" || row.modelData.status === "available" || row.modelData.status === "update" || row.modelData.status === "needs_action")
                    onClicked: root.change(String(row.modelData.id), row.modelData.status === "connected" || row.modelData.status === "update" || row.modelData.status === "needs_action")
                }
            }
        }
    }

    OniModel {
        width: parent.width
    }

    OniSetup {
        width: parent.width
    }
}
