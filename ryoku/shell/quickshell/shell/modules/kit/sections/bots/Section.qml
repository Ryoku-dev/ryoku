pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

Item {
    id: root

    required property real s
    property bool active: false
    property string query: ""
    property var args: ({})
    property real maximumHeight: height
    property var memory: null
    property var source: null
    property string pageId: ""
    property bool showDetail: false
    property bool chatting: false
    property real now: Date.now()
    property Item overviewAction: null

    readonly property real lithicScale: s
    readonly property bool narrow: width < 650 * s
    readonly property bool fleetVisible: !narrow || !showDetail || !bot
    readonly property bool botVisible: !!bot && (!narrow || showDetail)
    readonly property var bot: source?.selected ?? null
    readonly property string title: I18n.tr("Bots")
    readonly property bool ownsText: true
    readonly property string status: source?.failure || (source?.connected || source?.missing ? "" : I18n.tr("Connecting to Ryoni…"))
    readonly property Component headerComponent: Component {
        RowLayout {
            readonly property real lithicScale: root.s

            spacing: LithicTokens.space.s2 * root.s

            IconPlaque {
                visible: root.narrow && root.botVisible
                Layout.leftMargin: LithicTokens.space.s4 * root.s
                small: true
                kind: "quiet"
                glyph: "arrow_back"
                accessibleName: I18n.tr("Back to fleet")
                onClicked: root.openFleet()
            }

            Glyph {
                Layout.leftMargin: root.narrow && root.botVisible ? 0 : LithicTokens.space.s4 * root.s
                name: root.botVisible ? root.bot.glyph : "smart_toy"
                ink: Lithic.fg2
            }

            Label {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                Layout.rightMargin: root.botVisible ? 0 : LithicTokens.space.s4 * root.s
                text: root.botVisible ? root.bot.name : root.title
                typeRole: "section"
                elide: Text.ElideRight
            }

            Plaque {
                id: overview
                visible: root.botVisible
                small: true
                text: I18n.tr("Overview")
                kind: root.chatting ? "quiet" : "tonal"
                Accessible.checkable: true
                Accessible.checked: !root.chatting
                onClicked: root.chatting = false
                Component.onCompleted: root.overviewAction = overview
            }

            Plaque {
                visible: !!root.bot
                Layout.rightMargin: root.narrow && root.botVisible ? 0 : LithicTokens.space.s4 * root.s
                small: true
                text: I18n.tr("Chat")
                glyph: "chat_bubble"
                kind: root.chatting && root.botVisible ? "on" : "gold"
                Accessible.checkable: true
                Accessible.checked: root.chatting && root.botVisible
                onClicked: {
                    if (!root.botVisible)
                        root.selectBot(root.source.selectedIndex);
                    root.chatting = true;
                    Qt.callLater(root.takeFocus);
                }
            }

            IconPlaque {
                visible: root.narrow && root.botVisible && (root.source?.connected ?? false)
                Layout.rightMargin: LithicTokens.space.s4 * root.s
                kind: "quiet"
                small: true
                glyph: "open_in_new"
                accessibleName: I18n.tr("Open bot in Ryoni")
                onClicked: root.openWorkspace()
            }
        }
    }

    signal closeRequested()


    function openWorkspace() {
        if (source?.connected)
            Spawn.run(bot ? ["ryoku-ryoni", bot.contextId, bot.threadId] : ["ryoku-ryoni"]);
        else
            Spawn.run(["ryoku-shell", "hub", "open", "installed-apps"]);
        closeRequested();
    }

    function selectBot(index) {
        if (!source || index < 0 || index >= source.contexts.count)
            return;
        const id = source.contexts.get(index).contextId;
        if (pageId === id)
            showBot(index);
        else
            pageId = id;
    }

    function showBot(index) {
        source.select(source.contexts.get(index).contextId);
        showDetail = true;
        now = Date.now();
        scroll.contentY = 0;
        Qt.callLater(root.takeFocus);
    }

    function openPage() {
        if (!source || !pageId || source.contexts.count === 0)
            return;
        const index = source.indexOf(pageId);
        if (source.contexts.get(index).contextId === pageId)
            showBot(index);
    }

    function openFleet() {
        showDetail = false;
        Qt.callLater(root.takeFocus);
    }

    function takeFocus() {
        if (!active)
            return;
        if (!botVisible)
            fleet.takeFocus();
        else if (chatting)
            chat.takeFocus();
        else
            overviewAction?.forceActiveFocus();
    }

    function handleEscape() {
        if (!narrow || !showDetail || !bot)
            return false;
        showDetail = false;
        return true;
    }

    onActiveChanged: if (active) now = Date.now()
    onPageIdChanged: openPage()
    onSourceChanged: Qt.callLater(root.openPage)
    Connections {
        target: root.source
        function onConnectedChanged() {
            if (root.source.connected)
                root.openPage();
        }
    }
    onChattingChanged: {
        scroll.contentY = 0;
        now = Date.now();
        if (chatting)
            Qt.callLater(root.takeFocus);
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.active && root.visible && (root.fleetVisible || !root.chatting)
        onTriggered: root.now = Date.now()
    }

    RowLayout {
        anchors.fill: parent
        anchors.topMargin: LithicTokens.space.s3 * root.s
        anchors.bottomMargin: LithicTokens.space.s3 * root.s
        anchors.leftMargin: LithicTokens.space.s4 * root.s
        anchors.rightMargin: LithicTokens.space.s4 * root.s
        spacing: LithicTokens.space.s4 * root.s

        FleetPane {
            id: fleet
            visible: root.fleetVisible
            s: root.s
            source: root.source
            now: root.now
            workspaceAvailable: (root.source?.connected ?? false)
            Layout.fillHeight: true
            Layout.fillWidth: root.narrow || !root.bot
            Layout.preferredWidth: root.narrow || !root.bot ? -1 : 212 * root.s
            Layout.minimumWidth: 0
            Layout.maximumWidth: root.narrow || !root.bot ? Number.POSITIVE_INFINITY : 212 * root.s
            onSelected: index => root.selectBot(index)
            onWorkspaceRequested: root.openWorkspace()
        }

        Rectangle {
            visible: !root.narrow && !!root.bot
            Layout.fillHeight: true
            Layout.preferredWidth: LithicTokens.size.hairline
            color: Lithic.planes().paneStroke
        }

        Item {
            visible: root.botVisible
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumWidth: 0

            Flickable {
                id: scroll
                anchors.fill: parent
                visible: !root.chatting
                contentWidth: width
                contentHeight: content.implicitHeight
                boundsBehavior: Flickable.StopAtBounds
                clip: true

                ColumnLayout {
                    id: content
                    width: Math.max(0, scroll.width - LithicTokens.space.s2 * root.s)
                    spacing: LithicTokens.space.s3 * root.s

                    Label {
                        visible: text.length > 0
                        Layout.fillWidth: true
                        text: root.bot?.purpose ?? ""
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                    }

                    SettingRow {
                        visible: !!root.bot?.nextCheckAt
                        Layout.fillWidth: true
                        title: root.bot?.routineTask?.title ?? I18n.tr("Next routine")
                        detail: root.bot?.nextCheckAt ? Qt.formatDateTime(new Date(root.bot.nextCheckAt), "ddd, MMM d · h:mm AP") : ""
                    }

                    Plaque {
                        visible: root.bot?.storage ?? false
                        enabled: (root.source?.connected ?? false) && !(root.bot?.busy ?? false)
                        text: I18n.tr("Review Downloads")
                        glyph: "storage"
                        small: true
                        onClicked: {
                            root.chatting = true;
                            root.source.send(I18n.tr("Review Downloads and tell me what’s taking up space."));
                        }
                    }

                    TaskList {
                        visible: !!root.bot
                        Layout.fillWidth: true
                        tasks: root.bot?.tasks ?? []
                    }
                }
            }

            ScrollRail {
                visible: scroll.visible && overflowing
                anchors.top: scroll.top
                anchors.bottom: scroll.bottom
                anchors.right: scroll.right
                width: implicitWidth
                flickable: scroll
            }

            ChatPane {
                id: chat
                anchors.fill: parent
                visible: root.chatting && root.botVisible
                bot: root.bot
                attachments: (root.bot?.files ?? []).map(file => root.source.fileUrl(file))
                ready: root.source?.connected ?? false
                onDraftEdited: text => root.source.rememberDraft(botId, text)
                onSubmitted: text => root.source.send(text)
                onFileAttached: (id, url) => root.source.attach(id, url)
                onFileRemoved: (id, url) => root.source.remove(id, url)
            }
        }
    }
}
