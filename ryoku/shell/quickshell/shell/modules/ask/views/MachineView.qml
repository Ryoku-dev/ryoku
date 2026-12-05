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
    readonly property bool busy: machineState === "thinking" || machineState === "approval"
    readonly property bool inputReadOnly: busy
    readonly property bool yieldsKeyboard: machineState === "thinking"
    readonly property bool yieldsPointer: machineState === "thinking"
    readonly property string title: I18n.tr("Oni")
    readonly property string placeholder: I18n.tr("Ask about your system")
    readonly property real preferredWidth: 0
    readonly property string status: busy ? I18n.tr("Working with your selected harness…") : ""
    readonly property var primaryAction: oniEnabled && !busy && query.trim().length > 0 ? { label: I18n.tr("Ask Oni") } : null
    readonly property var secondaryAction: busy ? { label: I18n.tr("Cancel"), hint: "Ctrl+Enter" } : null
    readonly property var actions: []

    signal popRequested()
    signal alert(string text)
    signal queryRequested(string text)

    // recent questions, so they can be revisited and rerun
    property var history: []
    property string lastQuery: ""

    implicitHeight: Math.min(maximumHeight, content.implicitHeight + 24 * s)

    function maybeStart() {
        if (root.active && root.oniEnabled && root.args && root.args.autoSubmit && !root.started && root.query.trim()) {
            root.started = true;
            root.ask();
        }
    }
    function recordHistory(q) {
        const next = [q];
        for (var i = 0; i < root.history.length; i++)
            if (root.history[i] !== q)
                next.push(root.history[i]);
        root.history = next.slice(0, 20);
        ShellSettings.patch("oni.history", root.history);
    }
    function ask(text) {
        const q = String(text !== undefined && text !== null ? text : root.query).trim();
        if (!root.oniEnabled || root.busy || q.length === 0)
            return;
        root.lastQuery = q;
        root.recordHistory(q);
        Bus.call("oni.machine.start", { text: q }, (ok, value, error) => {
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
        else root.scrollAnswer(delta * 32 * root.s);
    }
    function jumpSection(delta) { root.move(delta); }
    function page(delta) {
        if (root.machineState === "approval") root.scrollCommand(delta * commandScroller.height);
        else root.scrollAnswer(delta * answerScroller.height);
    }
    function scrollAnswer(distance) {
        answerScroller.contentY = Math.max(0, Math.min(answerScroller.contentHeight - answerScroller.height, answerScroller.contentY + distance));
    }
    function scrollCommand(distance) {
        commandScroller.contentY = Math.max(0, Math.min(commandScroller.contentHeight - commandScroller.height, commandScroller.contentY + distance));
    }
    function act(id) {}

    onActiveChanged: {
        if (active) {
            root.history = ShellSettings.get("oni.history", []) || [];
            Qt.callLater(root.maybeStart);
        } else {
            Bus.call("oni.machine.cancel", {});
        }
    }
    onQueryChanged: Qt.callLater(root.maybeStart)
    onArgsChanged: Qt.callLater(root.maybeStart)
    onOniEnabledChanged: if (!oniEnabled && active) root.popRequested()
    Component.onDestruction: if (active) Bus.call("oni.machine.cancel", {})

    BusTopic {
        topic: "oni_machine"
        active: root.active
        onUpdated: if (root.active && data) {
            if (data.id !== root.frame.id) {
                answerScroller.contentY = 0;
                commandScroller.contentY = 0;
            }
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
            visible: root.machineState === "thinking"
            text: root.status
            typeRole: "detail"; inkRole: "fg2"
        }

        // rerun the last question
        Item {
            width: parent.width
            height: visible ? Math.round(26 * root.s) : 0
            visible: root.lastQuery.length > 0 && !root.busy
            Row {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Rerun")
                    color: Lithic.fg3
                    font.family: Look.sans
                    font.pixelSize: Math.round(11 * root.s)
                    renderType: Text.NativeRendering
                }
                Item {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(24 * root.s)
                    height: Math.round(24 * root.s)
                    Shape {
                        anchors.fill: parent
                        s: root.s
                        cutSize: Look.cutRow
                        fill: rerunHover.hovered ? Lithic.alpha(Lithic.fg, 0.07) : "transparent"
                    }
                    Symbol {
                        anchors.centerIn: parent
                        s: root.s
                        name: "refresh"
                        size: 15
                        ink: Lithic.fg2
                    }
                    MouseArea {
                        id: rerunHover
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        acceptedButtons: Qt.LeftButton
                        onClicked: root.ask(root.lastQuery)
                    }
                }
            }
        }

        // recent questions, to revisit and rerun
        Column {
            width: parent.width
            visible: root.machineState === "idle" && root.history.length > 0
            spacing: Math.round(4 * root.s)
            Label {
                width: parent.width
                text: I18n.tr("Recent")
                typeRole: "detail"; inkRole: "fg3"
            }
            Repeater {
                model: root.history.slice(0, 6)
                delegate: Item {
                    required property var modelData
                    width: parent.width
                    height: Math.round(30 * root.s)
                    Shape {
                        anchors.fill: parent
                        s: root.s
                        cutSize: Look.cutRow
                        fill: histHover.hovered ? Lithic.alpha(Lithic.fg, 0.05) : "transparent"
                    }
                    Symbol {
                        id: histGlyph
                        anchors.left: parent.left
                        anchors.leftMargin: Math.round(8 * root.s)
                        anchors.verticalCenter: parent.verticalCenter
                        s: root.s
                        name: "history"
                        size: 14
                        ink: Lithic.fg3
                    }
                    Text {
                        anchors.left: histGlyph.right
                        anchors.leftMargin: Math.round(8 * root.s)
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(8 * root.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: String(modelData)
                        elide: Text.ElideRight
                        color: Lithic.fg2
                        font.family: Look.sans
                        font.pixelSize: Math.round(12.5 * root.s)
                        renderType: Text.NativeRendering
                    }
                    MouseArea {
                        id: histHover
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        acceptedButtons: Qt.LeftButton
                        onClicked: {
                            root.queryRequested(String(modelData));
                            root.ask(String(modelData));
                        }
                    }
                }
            }
        }

        Flickable {
            id: answerScroller
            visible: !!root.frame.text && (root.machineState === "done" || root.machineState === "error" || root.machineState === "approval")
            width: parent.width
            height: visible ? Math.min(answer.implicitHeight, root.machineState === "approval" ? 54 * root.s : Math.max(70 * root.s, root.maximumHeight * 0.65)) : 0
            contentWidth: width; contentHeight: answer.implicitHeight; clip: true
            Oni.OniAnswer { id: answer; width: parent.width; content: String(root.frame.text || "") }
            onVisibleChanged: {
                if (visible) {
                    answer.opacity = 0;
                    revealAnim.restart();
                }
            }
            NumberAnimation {
                id: revealAnim
                target: answer
                property: "opacity"
                from: 0
                to: 1
                duration: 200
                easing.type: Easing.OutCubic
            }
        }
        Label {
            visible: root.machineState === "approval"
            width: parent.width
            text: I18n.tr("Command to run")
            typeRole: "label"; wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        }
        Shape {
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
        Plaque {
            visible: root.machineState === "approval"
            text: I18n.tr("Run command"); small: true; kind: "gold"; glyph: "play_arrow"
            enabled: root.oniEnabled && commandScroller.atYEnd
            onClicked: root.activate()
        }
        Plaque {
            visible: root.busy
            text: I18n.tr("Cancel"); small: true; kind: "quiet"
            onClicked: root.activateSecondary()
        }
    }
}
