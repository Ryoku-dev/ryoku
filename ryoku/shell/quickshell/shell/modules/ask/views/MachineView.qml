pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "../look"
import "../../oni/helper" as OniHelper
import "../../oni/approval" as Approval
import "../../oni/approval/state" as ApprovalState
import "../../oni/approval/logic.js" as ApprovalLogic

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
    readonly property var primaryAction: oniEnabled && !busy && query.trim().length > 0 ? { label: I18n.tr("Ask Oni") }
        : root.mayAllowOnce ? { label: I18n.tr("Allow once") } : null
    readonly property var secondaryAction: busy ? { label: I18n.tr("Cancel"), hint: "Ctrl+Enter" } : null
    readonly property var actions: root.machineState === "idle" && root.history.length > 0
        ? [{ id: "clear-recent", label: I18n.tr("Clear recent questions"), glyph: "delete_sweep", hint: "", section: "" }] : []

    signal popRequested()
    signal alert(string text)
    signal queryRequested(string text)

    // recent questions, as the daemon keeps them, to revisit and rerun
    property var history: []
    property string lastQuery: ""

    // The approval this bar's run is waiting on. The oni_machine frame names
    // it; what it says in full comes from the oni_approval topic, and the frame's
    // own title and command stand in until that entry has arrived.
    readonly property string approvalId: root.machineState === "approval" ? String(root.frame.approval || "") : ""
    readonly property var approval: ApprovalState.Approvals.find(root.approvalId)
    readonly property var offered: root.approval ? root.approval.options : (root.frame.options || [])
    readonly property string approvalTitle: String((root.approval ? root.approval.title : root.frame.text) || "")
    // a plan's steps are what the reader must go through, so they stand where
    // a tool's command does and its notes are the detail
    readonly property var approvalPlan: root.approval && root.approval.kind === "plan" ? ApprovalLogic.planParts(root.approval) : null
    readonly property string approvalSubject: root.approvalPlan
        ? root.approvalPlan.steps.map(step => step.number + ". " + step.words).join("\n")
        : String((root.approval ? root.approval.subject : root.frame.command) || "")
    readonly property var approvalDetails: root.approvalPlan ? root.approvalPlan.notes : (root.approval && root.approval.detail ? root.approval.detail : [])
    readonly property string approvalAsker: root.approval ? String(root.approval.requester || "").trim() : ""
    readonly property bool approvalRisky: root.approval !== null && root.approval.risk === "high"
    // a command, an agent's request or a plan must be read to its end before it can be allowed
    readonly property bool readThrough: (root.approval !== null && !ApprovalLogic.gated(root.approval.kind)) || commandScroller.atYEnd
    readonly property bool answering: root.approvalId !== "" && ApprovalState.Approvals.sent[root.approvalId] === true
    readonly property bool mayAllowOnce: root.approvalId !== "" && root.readThrough && !root.answering
        && ApprovalLogic.choices(root.offered).indexOf("once") >= 0
    readonly property string approvalError: ApprovalState.Approvals.errorFor(root.approvalId)
    // Enter allows nothing in the first moment an approval is up, so a key
    // already on its way down when it appeared cannot answer it
    property real approvalSince: 0
    onApprovalIdChanged: root.approvalSince = Date.now()

    // While this bar shows an approval, the desktop pop-up leaves it alone.
    readonly property string showing: root.active ? root.approvalId : ""
    property string held: ""
    function syncHold() {
        if (root.held === root.showing)
            return;
        ApprovalState.Approvals.release(root.held);
        ApprovalState.Approvals.hold(root.showing);
        root.held = root.showing;
    }
    onShowingChanged: root.syncHold()

    implicitHeight: Math.min(maximumHeight, content.implicitHeight + 24 * s)

    function maybeStart() {
        if (root.active && root.oniEnabled && root.args && root.args.autoSubmit && !root.started && root.query.trim()) {
            root.started = true;
            root.ask();
        }
    }
    function loadHistory() {
        Bus.call('oni.history', {}, (ok, value) => {
            if (!ok)
                return;
            const entries = value && value.entries ? value.entries : [];
            const next = [];
            for (let i = 0; i < entries.length; i++)
                next.push(String(entries[i]));
            root.history = next;
        });
    }
    function clearHistory() {
        Bus.call("oni.history.clear", {}, (ok, value, error) => {
            if (ok)
                root.history = [];
            else if (root.active)
                root.alert(String(error || I18n.tr("Oni could not clear your recent questions.")));
        });
    }
    function answer(verdict) {
        if (root.approvalId === "" || root.answering || ApprovalLogic.choices(root.offered).indexOf(verdict) < 0)
            return;
        if (verdict !== "deny" && !root.readThrough)
            return;
        ApprovalState.Approvals.answer(root.approvalId, verdict);
    }
    function ask(text) {
        const q = String(text !== undefined && text !== null ? text : root.query).trim();
        if (!root.oniEnabled || root.busy || q.length === 0)
            return;
        root.lastQuery = q;
        Bus.call("oni.machine.start", { text: q }, (ok, value, error) => {
            if (!ok && root.active) root.frame = { state: "error", text: String(error || I18n.tr("Could not start Oni.")) };
        });
    }
    function activate() {
        if (root.machineState === "approval") {
            if (root.mayAllowOnce && Date.now() - root.approvalSince >= 500)
                root.answer("once");
        } else root.ask();
    }
    function activateSecondary() { if (root.busy) Bus.call("oni.machine.cancel", {}); }
    // Escape denies the approval that is up; with none up it stops the run.
    function handleEscape() {
        if (!root.busy) return false;
        if (root.approvalId !== "" && !root.answering && ApprovalLogic.choices(root.offered).indexOf("deny") >= 0)
            root.answer("deny");
        else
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
    function act(id) {
        if (id === "clear-recent")
            root.clearHistory();
    }

    onActiveChanged: {
        if (active) {
            root.loadHistory();
            Qt.callLater(root.maybeStart);
        } else {
            // closing the bar stops its run, so what the run asked is denied
            root.answer("deny");
            Bus.call("oni.machine.cancel", {});
        }
    }
    // the daemon records each question, so the list is read again after a run
    onMachineStateChanged: if (root.active && !root.busy) root.loadHistory()
    onQueryChanged: Qt.callLater(root.maybeStart)
    onArgsChanged: Qt.callLater(root.maybeStart)
    onOniEnabledChanged: if (!oniEnabled && active) root.popRequested()
    Component.onDestruction: {
        ApprovalState.Approvals.release(root.held);
        if (active) Bus.call("oni.machine.cancel", {});
    }

    Approval.Countdown {
        id: approvalClock
        expires: root.approval ? Number(root.approval.expires || 0) : 0
        running: root.active && root.approvalId !== ""
    }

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
                        fill: rerunHover.containsMouse ? Lithic.alpha(Lithic.fg, 0.07) : "transparent"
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
            Item {
                width: parent.width
                height: Math.round(24 * root.s)
                Label {
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Recent")
                    typeRole: "detail"; inkRole: "fg3"
                }
                Item {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    width: clearLabel.implicitWidth + Math.round(16 * root.s)
                    height: Math.round(24 * root.s)
                    Shape {
                        anchors.fill: parent
                        s: root.s
                        cutSize: Look.cutRow
                        fill: clearHover.containsMouse ? Lithic.alpha(Lithic.fg, 0.07) : "transparent"
                    }
                    Text {
                        id: clearLabel
                        anchors.centerIn: parent
                        text: I18n.tr("Clear")
                        color: clearHover.containsMouse ? Lithic.fg : Lithic.fg2
                        font.family: Look.sans
                        font.pixelSize: Math.round(11 * root.s)
                        renderType: Text.NativeRendering
                    }
                    MouseArea {
                        id: clearHover
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        acceptedButtons: Qt.LeftButton
                        onClicked: root.clearHistory()
                    }
                }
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
                        fill: histHover.containsMouse ? Lithic.alpha(Lithic.fg, 0.05) : "transparent"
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
            visible: !!root.frame.text && (root.machineState === "done" || root.machineState === "error")
            width: parent.width
            height: visible ? Math.min(answer.implicitHeight, Math.max(70 * root.s, root.maximumHeight * 0.65)) : 0
            contentWidth: width; contentHeight: answer.implicitHeight; clip: true
            OniHelper.AnswerText { id: answer; width: parent.width; text: String(root.frame.text || ""); onLink: url => Qt.openUrlExternally(url) }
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
            text: root.approvalTitle
            typeRole: "title"; wrapMode: Text.WordWrap; maximumLineCount: 3
        }
        Item {
            visible: root.machineState === "approval" && (asker.text !== "" || approvalClock.text !== "")
            width: parent.width
            height: visible ? Math.round(18 * root.s) : 0
            Label {
                id: asker
                anchors.left: parent.left
                anchors.right: timeLeft.left
                anchors.rightMargin: Math.round(12 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                text: root.approvalAsker !== "" ? I18n.tr("Asked by %1").arg(root.approvalAsker) : ""
                typeRole: "detail"; inkRole: "fg2"
            }
            Label {
                id: timeLeft
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: approvalClock.text
                typeRole: "detail"; numeric: true
                // the last ten seconds take one step of colour and hold it
                ink: approvalClock.closing ? Lithic.amber : Lithic.fg3
            }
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
                    text: ApprovalLogic.plain(root.approvalSubject)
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
        Row {
            visible: root.machineState === "approval" && root.approvalRisky
            width: parent.width
            spacing: Math.round(8 * root.s)
            Flake {
                id: riskFlake
                y: Math.round((riskWords.lineHeight - height) / 2)
                tone: "failed"
            }
            Label {
                id: riskWords
                width: parent.width - riskFlake.width - parent.spacing
                text: I18n.tr("High risk. Read it through before you allow it.")
                typeRole: "detail"; inkRole: "fg"; wrapMode: Text.WordWrap; maximumLineCount: 2
            }
        }
        Column {
            visible: root.machineState === "approval" && root.approvalDetails.length > 0
            width: parent.width
            spacing: Math.round(2 * root.s)
            Repeater {
                model: Math.min(6, root.approvalDetails.length)
                delegate: Label {
                    required property int index
                    width: parent.width
                    text: ApprovalLogic.plain(root.approvalDetails[index])
                    typeRole: "detail"; wrapMode: Text.WordWrap; maximumLineCount: 3
                }
            }
        }
        Approval.ChoiceRow {
            visible: root.machineState === "approval"
            width: parent.width
            enabled: root.oniEnabled && !root.answering
            options: root.offered
            risky: root.approvalRisky
            ready: root.readThrough
            takesFocus: false
            onChosen: verdict => root.answer(verdict)
        }
        Label {
            visible: root.machineState === "approval" && root.approvalError !== ""
            width: parent.width
            text: root.approvalError
            typeRole: "detail"; ink: Lithic.jasper; wrapMode: Text.WordWrap; maximumLineCount: 3
        }
        Plaque {
            visible: root.busy
            text: I18n.tr("Cancel"); small: true; kind: "quiet"
            // the bar's keys belong to its field
            focusPolicy: Qt.NoFocus
            onClicked: root.activateSecondary()
        }
    }
}
