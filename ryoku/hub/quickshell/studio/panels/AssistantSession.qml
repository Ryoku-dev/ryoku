pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Studio.js" as Studio
import "AssistantTools.js" as Tools

QtObject {
    id: chat
    required property var project
    required property var library
    required property var canvas
    property bool active: false
    readonly property string projectId: project?.projectId || ""
    property string scope: "card"
    property var models: []
    property string modelKey: ""
    readonly property var model: models.find(m => m.key === modelKey)
    property var schema: null
    property bool loading: false
    property bool loaded: false
    property string error: ""
    property var history: []
    property string stream: ""
    readonly property string answer: stream.split("```")[0].trim()
    property string state: ""
    readonly property bool busy: state !== ""
    property var proposal: null
    property var baseline: null
    property var selected: []
    property var applied: null
    property string input: ""
    property bool complete: false
    property int turn: 0
    property string retry: ""
    readonly property bool ready: !!model && !!schema && !loading && !busy && !proposal && projectId !== "" && !!project.data && !project.busy
        && (scope !== "selection" || project.selected.length > 0)

    onActiveChanged: if (active && !loaded && !loading) refresh()
    Component.onCompleted: if (active && !loaded && !loading) refresh()
    onProjectIdChanged: reset()

    function request(argv, value, done) {
        const p = project.writer.createObject(chat, {command: argv, input: JSON.stringify(value)});
        p.finished.connect(function(ok, out, err) {
            p.destroy();
            let data = null;
            try { data = JSON.parse(out); } catch (_) {}
            done(ok && data ? data : null, err);
        });
        p.running = true;
    }
    function refresh() {
        if (loading || busy)
            return;
        loading = true;
        error = "";
        Changes.run(["ryoku-hub", "studio", "schema"], function(ok, out) {
            try { chat.schema = ok ? JSON.parse(out) : null; } catch (_) { chat.schema = null; }
            if (!chat.schema?.project || !chat.schema.layer) {
                chat.loading = false;
                chat.error = I18n.tr("Could not load the Studio tools. Update Ryoku and try again.");
                return;
            }
            const command = ["ryoku-ryoni-engine", "rpc"];
            chat.request(command, {op: "harnesses", refresh: chat.loaded}, function(status) {
                const finish = function(omp) {
                    chat.loading = false;
                    chat.loaded = true;
                    chat.models = Tools.choices(status || {}, omp);
                    if (!chat.models.length)
                        chat.error = !status ? I18n.tr("Could not reach Ryoni. Install or update Ryoni, then refresh.")
                            : I18n.tr("Connect a model in Ryoni settings, then refresh.");
                    if (!chat.modelKey)
                        chat.modelKey = (chat.models.find(m => m.preferred) || chat.models.find(m => m.harness === status?.defaultHarness) || chat.models[0])?.key || "";
                    else if (!chat.model && chat.models.length)
                        chat.error = I18n.tr("Your model is unavailable. Choose another to start a new conversation.");
                };
                if (!status?.harnesses?.some(h => h.id === "omp" && h.enabled && h.installed && !h.problem)) {
                    finish([]);
                    return;
                }
                chat.request(command, {op: "providers"}, accounts => {
                    const providers = (accounts?.providers || []).filter(p => p.connected && p.modelCount > 0).map(p => p.id);
                    if (!providers.length) {
                        finish([]);
                        return;
                    }
                    chat.request(command, {op: "omp-model-picker", harness: "omp", query: "", limit: 100},
                        data => finish((data?.ompModelPicker?.rows || []).filter(m => providers.includes(m.provider))));
                });
            });
        }, {timeout: 10000});
    }
    function reset() {
        stop();
        history = [];
        retry = "";
        error = "";
        proposal = null;
        applied = null;
        baseline = null;
    }
    function stop() {
        ++turn;
        if (process.running)
            process.signal(15);
        state = "";
        input = "";
        stream = "";
        timeout.stop();
    }
    function fail(reason) {
        stop();
        error = reason;
    }
    function send(text) {
        text = text.trim();
        if (!ready || !text || text.length > 4000 || process.running)
            return false;
        ++turn;
        baseline = project.data;
        selected = project.selected.slice();
        const guide = Tools.skill(schema, baseline, selected, library, text, scope);
        const messages = [{role: "system", content: guide}].concat(history.slice(-12).map(m => ({role: m.role, content: m.text})));
        messages.push({role: "user", content: text});
        history = history.slice(-59).concat([{role: "user", text: text}]);
        input = JSON.stringify({harness: model.harness, provider: model.provider, model: model.model, messages: messages});
        stream = "";
        error = "";
        retry = text;
        complete = false;
        state = "reply";
        timeout.restart();
        process.stdinEnabled = true;
        process.running = true;
        return true;
    }
    function receive(line) {
        if (state !== "reply")
            return;
        let frame;
        try { frame = JSON.parse(line); } catch (_) { frame = null; }
        if (!frame || frame.error || complete)
            fail(frame?.error ? String(frame.error).slice(0, 400) : I18n.tr("Ryoni returned an unreadable reply. Update Ryoni and try again."));
        else if (frame.done === true)
            complete = true;
        else if (typeof frame.delta === "string" && stream.length + frame.delta.length <= 65536)
            stream += frame.delta;
        else
            fail(I18n.tr("The reply was incomplete or too long. Ask for a smaller change."));
    }
    function finished(ok) {
        if (state !== "reply")
            return;
        timeout.stop();
        if (!ok || !complete || !stream.trim()) {
            fail(I18n.tr("Ryoni could not finish this reply. Check your connection and model."));
            return;
        }
        let result;
        try { result = Tools.parse(stream); }
        catch (_) { fail(I18n.tr("The proposed edits were incomplete. Ask for a simpler change.")); return; }
        stream = "";
        history = history.concat([{role: "assistant", text: result.text || I18n.tr("Review the proposed changes.")}]);
        if (!result.edits.length) {
            state = "";
            retry = "";
            return;
        }
        if (baseline !== project.data) {
            fail(I18n.tr("The design changed during the reply. Send your request again."));
            return;
        }
        let candidate;
        try { candidate = Tools.propose(project, library, schema, result.edits, Studio, scope, selected); }
        catch (_) { fail(I18n.tr("These edits exceed the chosen scope or use unavailable tools. Nothing changed.")); return; }
        state = "validate";
        const sequence = turn;
        request(["ryoku-hub", "studio", "validate", projectId], candidate.data, data => {
            if (sequence !== chat.turn)
                return;
            if (!data || data.version !== 1 || !Array.isArray(data.layers)) {
                chat.fail(I18n.tr("Studio could not validate these edits. Nothing changed. Try a smaller change."));
                return;
            }
            chat.state = "";
            chat.proposal = {data: data, edits: result.edits, select: candidate.select};
        });
    }
    function apply() {
        if (!proposal || busy)
            return;
        if (baseline !== project.data || project.busy) {
            proposal = null;
            fail(I18n.tr("The design changed. Send your request again to keep your latest edits."));
            return;
        }
        const edit = proposal;
        proposal = null;
        retry = "";
        project.commit(edit.data, "");
        project.select(edit.select ? [edit.select] : selected);
        project.previewBack = false;
        if (canvas)
            canvas.focusPlane = "";
        applied = project.data;
        const sequence = turn;
        project.flush(ok => {
            if (sequence === chat.turn && !ok)
                chat.error = chat.project.error || I18n.tr("Studio could not save the changes. Use Undo or retry saving.");
        });
    }

    property Timer timeout: Timer {
        interval: 300000
        onTriggered: chat.fail(I18n.tr("Ryoni timed out. Try a shorter request."))
    }
    property Process process: Process {
        id: sender
        command: ["ryoku-ryoni-engine", "oni-helper"]
        stdout: SplitParser {
            splitMarker: "\n"
            onRead: data => { if (data.trim()) chat.receive(data); }
        }
        onStarted: {
            sender.write(chat.input);
            chat.input = "";
            sender.stdinEnabled = false;
        }
        onExited: code => chat.finished(code === 0)
        onRunningChanged: {
            if (!sender.running && chat.state === "reply")
                Qt.callLater(() => { if (!sender.running && chat.state === "reply") chat.finished(false); });
        }
    }
}
