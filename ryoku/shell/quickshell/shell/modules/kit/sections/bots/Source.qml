pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../lib/search.js" as Search
import "bots.js" as Bots

// The tab's side of the Ryoni engine: one snapshot in, one request at a time
// out. It reads only while Kit is open.
Item {
    id: root

    property var memory: null
    property var downloads: null
    property bool active: false
    property bool current: false
    property bool searching: false
    property bool connected: false
    property bool missing: false
    property string failure: ""
    property var snapshot: null
    property string snapshotText: ""
    // unsent text and files by conversation, until the engine has saved them
    property var edits: ({})
    property var requests: []
    // {botId: threadId}: a conversation opened here in place of the bot's own
    property var openThreads: ({})
    property int revision: 0

    readonly property var workspace: snapshot?.workspace ?? null
    readonly property var needs: Bots.needs(workspace, snapshot?.conversationApprovals)
    readonly property var turns: Bots.running(workspace, snapshot?.active)
    readonly property var upcoming: Bots.upcoming(workspace)
    readonly property var fleet: Bots.fleet(workspace, needs, turns, upcoming)
    readonly property alias chats: coding.chats
    readonly property bool wanted: current || searching
    readonly property var figure: ({
        text: failure ? I18n.tr("Offline") : needs.length === 1 ? I18n.tr("1 needs you") : needs.length > 1 ? I18n.tr("%1 need you").arg(needs.length)
            : turns.length > 0 ? I18n.tr("%1 working").arg(turns.length) : "",
        value: -1, tone: needs.length > 0 ? "wait" : turns.length > 0 ? "busy" : ""
    })
    readonly property var lit: null
    readonly property string asked: needs.map(item => item.id).join()
    readonly property alias settling: settle.running

    signal told(string text)
    signal refused(string text)

    function seen() {}

    function refresh() {
        if (!reader.running)
            reader.running = true;
    }

    function receive(text) {
        // a quiet engine answers the same text each time; nothing then needs drawing again
        if (text === snapshotText)
            return;
        const value = JSON.parse(text);
        if (!value?.workspace)
            return;
        if (!snapshot || value.revision >= snapshot.revision) {
            snapshot = value;
            snapshotText = text;
            revision++;
        }
        connected = true;
        missing = false;
    }

    function threadFor(id) {
        const own = (workspace?.threads ?? []).filter(thread => thread.botId === id);
        return own.find(thread => thread.id === openThreads[id]) ?? own.find(thread => thread.id === workspace.selectedThreads?.[id]) ?? own[0];
    }

    function openThread(botId, threadId) {
        openThreads = Object.assign({}, openThreads, { [botId]: threadId });
    }

    // a bot as its page and chat show it
    function profileFor(id) {
        const row = fleet.find(item => item.id === id);
        if (!row)
            return null;
        const bot = workspace.bots.find(item => item.id === id), thread = threadFor(id);
        const chatId = thread?.id ?? id, edit = edits[chatId];
        return Object.assign({}, row, {
            contextId: id, chatId: chatId, threadId: thread?.id ?? "", threadTitle: thread?.title ?? "", messages: thread?.messages ?? [],
            away: !!thread && thread.id === openThreads[id] && workspace.selectedThreads?.[id] !== thread.id,
            controller: id === Bots.CONTROLLER, storage: (bot.capabilities ?? []).includes("storage"),
            tasks: Bots.tasks(workspace, id), last: Bots.lastRun(workspace, id), queued: thread?.queued ?? [],
            // only a result opened to be read is answered; the bot's chat stays a chat
            review: needs.find(item => (item.kind === "review" || item.kind === "question") && !!thread && thread.id === openThreads[id] && item.threadId === thread.id)?.task ?? null,
            draft: edit?.text ?? thread?.draft ?? "", files: edit?.files ?? thread?.files ?? [],
            busy: turns.some(turn => turn.threadId === thread?.id) || posting("send", chatId),
            posting: posting("send", chatId) || posting("bot-queue", chatId) || requests.some(request => request.op === "run" && request.note)
        });
    }

    function resultOf(run) {
        return Bots.result(workspace, run);
    }

    function posting(op, chatId) {
        return requests.some(request => request.op === op && (request.threadId ?? request.botId) === chatId);
    }

    // a button's own request is on its way
    function pending(id) {
        return requests.some(request => [request.approvalId, request.runId, request.taskId, request.id].includes(id));
    }

    function rememberDraft(bot, text, files) {
        if (!bot)
            return;
        const change = { op: "draft", background: true, botId: bot.contextId, threadId: bot.threadId || undefined, text: text, files: files ?? bot.files };
        edits = Object.assign({}, edits, { [bot.chatId]: change });
        debounce.restart();
    }

    function flushDrafts() {
        debounce.stop();
        if (!connected)
            return;
        for (const change of Object.values(edits)) {
            if (!requests.includes(change))
                request(change);
        }
    }

    function send(bot, text) {
        if (!bot || !connected)
            return;
        // Save the draft first so a busy reply or a failed send keeps the user's text.
        flushDrafts();
        const to = { botId: bot.contextId, threadId: bot.threadId || undefined };
        if (bot.busy)
            request(Object.assign({ op: "bot-queue", action: "add", text: text }, to));
        else if (bot.review && bot.files.length === 0)
            request({ op: "run", taskId: bot.review.id, note: text });
        else
            request(Object.assign({ op: "send", text: text, files: bot.files }, to));
    }

    function fileUrl(file) {
        return "file:///ryoni/" + encodeURIComponent(file.id) + "/" + encodeURIComponent(file.name);
    }

    function attach(bot, url) {
        if (!bot || !url.startsWith("file:///"))
            return;
        const path = decodeURIComponent(url.slice("file://".length));
        const name = path.slice(path.lastIndexOf("/") + 1);
        if (!name || bot.files.some(file => file.path === path))
            return;
        rememberDraft(bot, bot.draft, [...bot.files, { id: "attachment-" + Date.now(), name: name, size: 0, path: path }]);
    }

    function remove(bot, url) {
        if (bot)
            rememberDraft(bot, bot.draft, bot.files.filter(file => fileUrl(file) !== url));
    }

    function request(value) {
        requests = [...requests, value];
        Qt.callLater(root.writeNext);
    }

    function writeNext() {
        if (!writer.running && requests.length)
            writer.running = true;
    }

    function settle(request, result) {
        const key = request.threadId ?? request.botId;
        const next = Object.assign({}, edits);
        if (next[key] === request) {
            delete next[key];
            edits = next;
        }
        // the engine clears a draft it sent; a queued message or a note leaves it to us
        if (request.op === "bot-queue" && request.action === "add" || request.op === "run" && request.note) {
            const bot = profileFor(request.botId ?? workspace.tasks.find(task => task.id === request.taskId)?.botId);
            if (bot?.draft === (request.text ?? request.note))
                rememberDraft(bot, "");
        }
        if (result.botTurnBusy)
            refused(I18n.tr("This bot is already busy. Try again when it finishes."));
        else if (request.op === "bot-work" && request.action === "add")
            told(request.start ? I18n.tr("Task started") : I18n.tr("Task created"));
    }

    // Ryoni words its own refusals for people, in one short line. Anything else is not for them.
    function refusal(text) {
        const line = String(text || "").trim();
        return line === "Unknown Ryoni operation." ? I18n.tr("Update Ryoni to do this from Kit.")
            : /^[A-Z][^\n{}]{6,150}[.!?]$/.test(line) ? line : I18n.tr("Ryoni could not do that. Try again.");
    }

    onActiveChanged: if (active) refresh()
    onWantedChanged: if (wanted) refresh()
    onCurrentChanged: if (!current) flushDrafts()

    Timer {
        interval: root.current && root.connected ? 1250 : 10000
        running: root.active
        repeat: true
        onTriggered: root.refresh()
    }
    // Answering one thing moves the next under the pointer. A double click must not answer that too.
    onAskedChanged: settle.restart()
    Timer { id: settle; interval: 450 }
    Timer { id: debounce; interval: 210; onTriggered: root.flushDrafts() }

    Process {
        id: reader
        // get starts the engine. For the rail's figure alone, ask only one that already runs.
        command: ["sh", "-c", "command -v ryoku-ryoni-engine >/dev/null || exit 127; [ \"$1\" = start ] || ls \"$XDG_RUNTIME_DIR\"/ryoni-*/engine.sock >/dev/null 2>&1 || exit 75; exec ryoku-ryoni-engine get",
            "sh", root.wanted ? "start" : "look"]
        environment: Spawn.env
        stdout: StdioCollector { id: reading }
        onExited: code => {
            if (code === 0) {
                root.receive(reading.text);
                root.failure = "";
                return;
            }
            if (code === 75 && root.wanted)
                Qt.callLater(root.refresh);
            if (code === 75)
                return;
            root.connected = false;
            root.missing = code === 127;
            root.failure = root.missing ? "" : I18n.tr("Ryoni is not answering. Trying again.");
            if (root.missing) {
                root.snapshot = null;
                root.snapshotText = "";
            }
        }
    }

    Process {
        id: writer
        command: ["sh", "-c", "exec ryoku-ryoni-engine rpc"]
        environment: Spawn.env
        stdout: StdioCollector { id: reply }
        stderr: StdioCollector { id: complaint }
        stdinEnabled: true
        onStarted: {
            write(JSON.stringify(root.requests[0]));
            stdinEnabled = false;
        }
        onExited: code => {
            const request = root.requests[0];
            root.requests = root.requests.slice(1);
            stdinEnabled = true;
            Qt.callLater(root.writeNext);
            if (code === 0) {
                root.receive(reply.text);
                root.settle(request, JSON.parse(reply.text));
            } else {
                root.refused(root.refusal(complaint.text));
            }
        }
    }

    CodingChats {
        id: coding
        wanted: root.wanted && root.connected
        hidden: root.workspace?.hiddenOmpProjects ?? []
        onChatsChanged: root.revision++
    }

    function searchAll(query) {
        if (!workspace)
            return [];
        const nameOf = id => fleet.find(bot => bot.id === id)?.name ?? "";
        const offer = [{ id: "new-chat", glyph: "add_comment", title: I18n.tr("New chat in Ryoni"), texts: [I18n.tr("Ask a bot")], open: { args: { launch: "ryoni://view/new-chat" } } }];
        const rows = fleet.map(bot => ({ id: bot.id, glyph: "smart_toy", title: bot.name, subtitle: bot.job || bot.purpose,
            trail: Words.states[bot.state], texts: [I18n.tr("Bots"), I18n.tr("Chat"), bot.purpose], open: { page: bot.id } }))
            .concat((workspace.tasks ?? []).filter(task => task.status !== "canceled").map(task => ({ id: "task-" + task.id, glyph: "assignment", title: task.title,
                subtitle: nameOf(task.botId), texts: [I18n.tr("Tasks"), task.detail], open: { page: task.botId } })))
            .concat(chats.slice(0, 60).map(chat => ({ id: "chat-" + chat.id, glyph: "code", title: chat.title, subtitle: chat.project,
                texts: [I18n.tr("Coding chats")], open: { args: { launch: "ryoni://chat/" + chat.id } } })));
        return Search.listRows(offer.concat(rows), query, row => row);
    }
}
