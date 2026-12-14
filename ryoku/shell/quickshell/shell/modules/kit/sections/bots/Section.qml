pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons
import "bots.js" as Bots

// The Bots tab: the fleet beside the inbox, a bot's page or its chat. A narrow
// tab shows one of them at a time.
Item {
    id: root

    required property real s
    property bool active: false
    property string query: ""
    property var args: ({})
    property real maximumHeight: height
    property var memory: null
    property var source: null
    property string pageId: Bots.HOME
    property bool showDetail: false
    property bool chatting: false
    property real now: Date.now()

    readonly property real lithicScale: s
    readonly property bool narrow: width < 700 * s
    readonly property bool ready: (source?.fleet.length ?? 0) > 0
    readonly property var bot: source && ready ? source.profileFor(pageId) : null
    readonly property bool listing: ready && (!narrow || !showDetail)
    readonly property bool talking: !!bot && (chatting || bot.controller)
    readonly property real listWidth: Math.round((width < 960 * s ? 248 : 288) * s)

    readonly property string title: I18n.tr("Bots")
    readonly property bool ownsText: true
    readonly property string status: !ready ? "" : source.failure || [source.fleet.length === 1 ? I18n.tr("1 bot") : I18n.tr("%1 bots").arg(source.fleet.length),
        source.turns.length > 0 ? I18n.tr("%1 working").arg(source.turns.length) : ""].filter(Boolean).join(" · ")
    readonly property var actions: !ready ? [] : (bot && !bot.controller ? [
        { id: "task", label: I18n.tr("New task"), glyph: "add_task", hint: "Ctrl+N", section: bot.name },
        { id: "chat", label: talking ? I18n.tr("Overview") : I18n.tr("Chat"), glyph: talking ? "assignment" : "chat_bubble", section: bot.name },
        { id: "pause", label: bot.paused ? I18n.tr("Resume") : I18n.tr("Pause"), glyph: bot.paused ? "play_arrow" : "pause", section: bot.name }
    ] : []).concat([
        { id: "open", label: bot ? I18n.tr("Open bot in Ryoni") : I18n.tr("Open Ryoni"), glyph: "open_in_new", hint: "Ctrl+O", section: I18n.tr("Ryoni") },
        { id: "new-chat", label: I18n.tr("New chat in Ryoni"), glyph: "add_comment", section: I18n.tr("Ryoni") },
        { id: "new-task", label: I18n.tr("New task in Ryoni"), glyph: "assignment_add", section: I18n.tr("Ryoni") }
    ])
    readonly property Component headerComponent: Component {
        BotsHeader {
            readonly property real lithicScale: root.s

            narrow: root.narrow
            listing: root.listing
            ready: root.ready
            listWidth: root.listWidth
            bot: root.narrow && root.listing ? null : root.bot
            chatting: root.talking
            pausing: root.source?.pending(root.bot?.id ?? "") ?? false
            onBackRequested: root.back()
            onChatRequested: on => root.talk(on)
            onPauseRequested: root.act("pause")
            onRyoniRequested: root.act("open")
            onNewChatRequested: root.act("new-chat")
        }
    }

    signal closeRequested()
    signal hud(string text)
    signal alert(string text)

    function openRyoni(command) {
        Spawn.run(["ryoku-ryoni"].concat(command ?? []));
        closeRequested();
    }

    function open(id) {
        pageId = id;
        showDetail = true;
        chatting = false;
        now = Date.now();
        overview.toTop();
    }

    // thread "" is the bot's own chat; a result opens the one it was written in
    function openChat(id, threadId) {
        if (threadId)
            source.openThread(id, threadId);
        pageId = id;
        showDetail = true;
        talk(true);
    }

    function talk(on) {
        chatting = on;
        now = Date.now();
        Qt.callLater(root.takeFocus);
    }

    function back() {
        showDetail = false;
        Qt.callLater(root.takeFocus);
    }

    function act(id) {
        if (id === "open")
            openRyoni(bot ? [bot.contextId, bot.threadId] : ["ryoni://view/inbox"]);
        else if (id === "new-chat" || id === "new-task")
            openRyoni(["ryoni://view/" + id]);
        else if (id === "chat")
            talk(!talking);
        else if (id === "pause" && bot)
            source.request({ op: "bot-work", action: "pause", botId: bot.id, id: bot.id, paused: !bot.paused });
        else if (id === "task" && bot) {
            showDetail = true;
            chatting = false;
            Qt.callLater(overview.add);
        }
    }

    function takeFocus() {
        if (!active)
            return;
        if (!ready)
            empty.takeFocus();
        else if (talking && (!narrow || showDetail))
            chat.takeFocus();
        else if (listing)
            fleet.takeFocus();
        else
            root.forceActiveFocus();
    }

    // the arrows walk the list, or scroll the page where there is no list
    function move(delta) {
        if (listing)
            fleet.step(delta);
        else
            overview.scrollBy(delta * 60 * s);
    }

    function detail() {
        return talking ? chat : bot ? overview : inbox;
    }

    function page(delta) {
        detail().scrollBy(delta * height * 0.8);
    }

    function jumpSection(delta) {
        if (!ready)
            return;
        const talked = talking;
        open(fleet.neighbour(delta));
        chatting = talked;
        Qt.callLater(root.takeFocus);
    }

    function handleEscape() {
        if (overview.adding && bot && !talking) {
            overview.adding = false;
            return true;
        }
        if (!narrow || !showDetail || !ready)
            return false;
        showDetail = false;
        return true;
    }

    // Kit's search sends a Ryoni link here, as it can only open a tab. Kit keeps
    // the last link, which must not open again with the tab.
    property var followed: null
    function follow() {
        if (!active || !args?.launch || args === followed)
            return;
        followed = args;
        openRyoni([args.launch]);
    }

    onActiveChanged: {
        now = Date.now();
        follow();
    }
    onArgsChanged: follow()
    onReadyChanged: Qt.callLater(root.takeFocus)
    onPageIdChanged: if (pageId !== Bots.HOME) showDetail = true

    Connections {
        target: root.source
        function onTold(text) { root.hud(text); }
        function onRefused(text) { root.alert(text); }
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.active && root.visible && root.ready
        onTriggered: root.now = Date.now()
    }

    EmptyPane {
        id: empty
        anchors.fill: parent
        visible: !root.ready
        source: root.source
        onActed: what => {
            if (what === "missing") {
                Spawn.run(["ryoku-shell", "hub", "open", "ryoku-apps"]);
                root.closeRequested();
            } else {
                root.openRyoni(what === "none" ? ["ryoni://view/bots"] : []);
            }
        }
    }

    RowLayout {
        anchors.fill: parent
        visible: root.ready
        spacing: 0

        FleetPane {
            id: fleet
            visible: root.listing
            Layout.fillHeight: true
            Layout.fillWidth: root.narrow
            Layout.preferredWidth: root.narrow ? -1 : root.listWidth
            source: root.source
            current: root.bot?.id ?? Bots.HOME
            marked: !root.narrow
            now: root.now
            gutter: LithicTokens.space.s2 * root.s
            header: root.narrow ? asked : null
            onSelected: id => {
                root.open(id);
                if (root.narrow || root.talking)
                    Qt.callLater(root.takeFocus);
            }
        }
        Rectangle {
            visible: root.listing && !root.narrow
            Layout.fillHeight: true
            Layout.preferredWidth: LithicTokens.size.hairline
            color: Lithic.vein
        }
        Item {
            visible: !root.narrow || root.showDetail
            Layout.fillWidth: true
            Layout.fillHeight: true

            InboxPage {
                id: inbox
                anchors.fill: parent
                visible: !root.bot
                source: root.source
                now: root.now
                onOpenRequested: (botId, threadId) => threadId ? root.openChat(botId, threadId) : root.open(botId)
                onRyoniRequested: command => root.openRyoni(command)
            }
            BotPage {
                id: overview
                anchors.fill: parent
                visible: !!root.bot && !root.talking
                source: root.source
                bot: root.bot
                now: root.now
                onOpenRequested: threadId => root.openChat(root.bot.id, threadId)
                onRyoniRequested: command => root.openRyoni(command)
            }
            ChatPane {
                id: chat
                anchors.fill: parent
                visible: root.talking
                source: root.source
                bot: root.bot
                now: root.now
                onHomeRequested: root.source.openThread(root.bot.id, "")
                onRyoniRequested: command => root.openRyoni(command)
            }
        }
    }

    // a narrow tab opens on its list, so what waits stands over it
    Component {
        id: asked
        Item {
            width: ListView.view?.width ?? 0
            implicitHeight: needs.visible ? needs.implicitHeight + LithicTokens.space.s3 * root.s : 0

            NeedsList {
                id: needs
                width: parent.width
                source: root.source
                rows: root.source?.needs ?? []
                now: root.now
                onOpenRequested: item => root.openChat(item.botId, item.threadId)
                onRyoniRequested: command => root.openRyoni(command)
            }
        }
    }
}
