pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../lib/search.js" as Search

Item {
    id: root

    property var memory: null
    property var downloads: null
    property bool current: false
    property bool searching: false
    property bool connected: false
    property bool missing: false
    property string failure: ""
    property var snapshot: null
    property var edits: ({})
    property var requests: []
    property string selectedId: ""
    property int selectedIndex: 0
    property alias contexts: botRows
    readonly property var workspace: snapshot?.workspace ?? null
    readonly property var selected: profileFor(selectedId)
    readonly property var figure: ({ text: connected ? "" : I18n.tr("Offline"), value: -1, tone: "" })
    readonly property var lit: null

    ListModel { id: botRows }

    function seen() {}

    function glyph(icon) {
        const names = { bot: "smart_toy", disk: "storage", memory: "memory", radar: "radar", focus: "center_focus_strong",
            shield: "shield", terminal: "terminal", wrench: "build", network: "hub", book: "menu_book", flame: "local_fire_department", compass: "explore" };
        return names[icon] ?? "smart_toy";
    }

    function indexOf(id) {
        for (let i = 0; i < botRows.count; i++)
            if (botRows.get(i).contextId === id)
                return i;
        return 0;
    }

    function threadFor(id) {
        const threads = workspace?.threads ?? [];
        return threads.find(thread => thread.id === workspace.selectedThreads[id] && thread.botId === id)
            ?? threads.find(thread => thread.botId === id);
    }

    function profileFor(id) {
        const bot = workspace?.bots.find(item => item.id === id);
        if (!bot)
            return null;
        const thread = threadFor(id);
        const tasks = workspace.tasks.filter(task => task.botId === id);
        const routines = workspace.routines.filter(routine => routine.botId === id && routine.nextAt && !routine.paused);
        const next = routines.sort((a, b) => a.nextAt - b.nextAt)[0];
        return { contextId: id, name: bot.name, purpose: bot.purpose, glyph: glyph(bot.icon), tasks: tasks,
            storage: bot.capabilities.includes("storage"), threadId: thread?.id ?? "", messages: thread?.messages ?? [],
            draft: edits[id]?.text ?? thread?.draft ?? "", files: edits[id]?.files ?? thread?.files ?? [],
            busy: (snapshot?.active ?? []).includes(thread?.id ?? "") || requests.some(r => r.op === "send" && r.botId === id),
            nextCheckAt: next?.nextAt ?? 0, routineTask: tasks.find(task => task.id === next?.taskId) };
    }

    function syncRows() {
        const bots = workspace?.bots ?? [];
        if (!bots.some(bot => bot.id === selectedId))
            selectedId = bots.find(bot => bot.id === workspace.selectedBot)?.id ?? bots[0]?.id ?? "";
        for (let i = 0; i < bots.length; i++) {
            const bot = profileFor(bots[i].id);
            const row = { contextId: bot.contextId, name: bot.name, purpose: bot.purpose, glyph: bot.glyph,
                scheduleEnabled: bot.nextCheckAt > 0, nextCheckAt: bot.nextCheckAt };
            if (i < botRows.count) botRows.set(i, row);
            else botRows.append(row);
        }
        if (botRows.count > bots.length)
            botRows.remove(bots.length, botRows.count - bots.length);
        selectedIndex = indexOf(selectedId);
    }

    function receive(value) {
        if (!value?.workspace)
            return;
        if (!snapshot || value.revision >= snapshot.revision) {
            snapshot = value;
            syncRows();
        }
        if (!connected)
            failure = "";
        connected = true;
        missing = false;
    }

    function select(id) {
        selectedId = id;
        selectedIndex = indexOf(id);
    }

    function rememberDraft(id, text, files) {
        const bot = profileFor(id);
        if (!bot)
            return;
        const change = { op: "draft", background: true, botId: id, threadId: bot.threadId || undefined, text: text, files: files ?? bot.files };
        edits = Object.assign({}, edits, { [id]: change });
        debounce.restart();
    }

    function flushDrafts() {
        if (!connected)
            return;
        for (const change of Object.values(edits)) {
            if (!requests.includes(change))
                enqueue(change);
        }
    }

    function send(text) {
        const bot = selected;
        if (!bot || bot.busy || !connected)
            return;
        // Save the draft first so a busy reply or a failed send keeps the user's text.
        debounce.stop();
        flushDrafts();
        enqueue({ op: "send", botId: bot.contextId, threadId: bot.threadId || undefined, text: text, files: bot.files });
    }

    function fileUrl(file) {
        return "file:///ryoni/" + encodeURIComponent(file.id) + "/" + encodeURIComponent(file.name);
    }

    function attach(id, url) {
        const bot = profileFor(id);
        if (!bot || !url.startsWith("file:///"))
            return;
        const path = decodeURIComponent(url.slice("file://".length));
        const name = path.slice(path.lastIndexOf("/") + 1);
        if (!name || bot.files.some(file => file.path === path))
            return;
        rememberDraft(id, bot.draft, [...bot.files, { id: "attachment-" + Date.now(), name: name, size: 0, path: path }]);
    }

    function remove(id, url) {
        const bot = profileFor(id);
        if (bot)
            rememberDraft(id, bot.draft, bot.files.filter(file => fileUrl(file) !== url));
    }

    function enqueue(request) {
        requests = [...requests, request];
        if (!writer.running)
            Qt.callLater(root.writeNext);
    }

    function writeNext() {
        if (!writer.running && requests.length)
            writer.running = true;
    }

    onCurrentChanged: {
        if (current && !reader.running)
            reader.running = true;
        if (!current)
            flushDrafts();
    }
    onSearchingChanged: if (searching && !reader.running) reader.running = true

    Timer {
        interval: root.connected ? 1250 : 10000
        running: root.current
        repeat: true
        onTriggered: if (!reader.running) reader.running = true
    }
    Timer { id: debounce; interval: 210; onTriggered: root.flushDrafts() }

    Process {
        id: reader
        command: ["sh", "-c", "command -v ryoku-ryoni-engine >/dev/null || exit 127; exec ryoku-ryoni-engine get"]
        environment: Spawn.env
        stdout: StdioCollector { id: reading }
        onExited: code => {
            if (code === 0) {
                root.receive(JSON.parse(reading.text));
            } else {
                root.connected = false;
                root.missing = code === 127;
                root.failure = root.missing ? "" : I18n.tr("Could not connect to Ryoni.");
                root.snapshot = null;
                root.syncRows();
            }
        }
    }

    Process {
        id: writer
        command: ["sh", "-c", "exec ryoku-ryoni-engine rpc"]
        environment: Spawn.env
        stdout: StdioCollector { id: reply }
        stdinEnabled: true
        onStarted: {
            write(JSON.stringify(root.requests[0]));
            stdinEnabled = false;
        }
        onExited: code => {
            const request = root.requests[0];
            root.requests = root.requests.slice(1);
            const next = Object.assign({}, root.edits);
            if (code === 0) {
                const result = JSON.parse(reply.text);
                root.receive(result);
                root.failure = result.botTurnBusy ? I18n.tr("This bot is already replying. Send your draft when it finishes.") : "";
                if (next[request.botId] === request)
                    delete next[request.botId];
                root.edits = next;
            } else {
                root.failure = I18n.tr("Ryoni could not save the message. Try again.");
            }
            stdinEnabled = true;
            Qt.callLater(root.writeNext);
        }
    }

    function searchAll(query) {
        const entries = (workspace?.bots ?? []).map(bot => ({ id: bot.id, title: bot.name, subtitle: bot.purpose, glyph: glyph(bot.icon) }));
        return Search.listRows(entries, query, function(bot) {
            return { id: bot.id, glyph: bot.glyph, title: bot.title, subtitle: bot.subtitle,
                texts: [I18n.tr("Bots"), I18n.tr("Chat")], open: { page: bot.id } };
        });
    }
}
