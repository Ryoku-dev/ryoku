pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic
import Ryoku.Ui.Singletons

// A conversation with one bot: its turns, the reply being written, what it
// asks, what is queued, and the field.
Item {
    id: root

    required property var source
    required property var bot
    property real now: 0
    signal homeRequested()
    signal ryoniRequested(var command)

    // a long chat is read in Ryoni; here it opens where it stopped
    readonly property int limit: 40
    readonly property var messages: bot?.messages ?? []
    readonly property var turn: source?.turns.find(turn => turn.threadId === bot?.threadId) ?? null
    readonly property var asks: (source?.needs ?? []).filter(item => item.kind === "approval" && item.threadId === bot?.threadId)
    readonly property real unit: Lithic.scaleOf(root)
    readonly property real gutter: LithicTokens.space.s4 * unit
    readonly property real measure: Math.min(860 * unit, width - 2 * gutter)
    // stay at the end while a reply grows, unless the reader has scrolled up
    property bool following: true

    function takeFocus() {
        composer.takeFocus();
    }

    function scrollBy(distance) {
        thread.contentY = Math.max(0, Math.min(Math.max(0, thread.contentHeight - thread.height), thread.contentY + distance));
    }

    function showLatest() {
        following = true;
        thread.contentY = Math.max(0, thread.contentHeight - thread.height);
    }

    readonly property string chatId: bot?.chatId ?? ""
    readonly property string latest: messages[messages.length - 1]?.id ?? ""
    onChatIdChanged: Qt.callLater(root.showLatest)
    onLatestChanged: Qt.callLater(root.showLatest)
    onVisibleChanged: if (visible) Qt.callLater(root.showLatest)

    LiveTurn {
        id: turnState
        threadId: root.bot?.threadId ?? ""
        live: root.visible && !!root.turn
        onFinished: root.source.refresh()
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        RowLayout {
            Layout.alignment: Qt.AlignHCenter
            Layout.fillWidth: false
            Layout.preferredWidth: root.measure
            Layout.topMargin: LithicTokens.space.s2 * root.unit
            visible: !!root.bot && (root.bot.away || !!root.bot.review)
            spacing: LithicTokens.space.s2 * root.unit

            Glyph {
                name: root.bot?.review ? "rate_review" : "assignment"
                size: 18
                ink: root.bot?.review ? Lithic.amber : Lithic.fg2
            }
            Label {
                Layout.fillWidth: true
                text: root.bot?.review?.title ?? root.bot?.threadTitle ?? ""
                typeRole: "label"
            }
            Plaque {
                visible: !!root.bot?.review
                enabled: !root.source?.pending(root.bot?.review?.id ?? "")
                small: true
                kind: "tonal"
                glyph: "check"
                text: I18n.tr("Done")
                onClicked: root.source.request({ op: "bot-work", action: "status", taskId: root.bot.review.id, status: "done" })
            }
            IconPlaque {
                small: true
                kind: "quiet"
                glyph: "close"
                accessibleName: I18n.tr("Back to the main chat")
                onClicked: root.homeRequested()
            }
        }

        Item {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: 0

            Flickable {
                id: thread
                anchors.fill: parent
                contentWidth: width
                contentHeight: turns.implicitHeight + 2 * turns.y
                boundsBehavior: Flickable.StopAtBounds
                clip: true
                onContentYChanged: root.following = contentY >= contentHeight - height - 24 * root.unit
                onContentHeightChanged: if (root.following) Qt.callLater(root.showLatest)
                onHeightChanged: if (root.following) Qt.callLater(root.showLatest)

                ColumnLayout {
                    id: turns
                    x: Math.round((thread.width - width) / 2)
                    y: LithicTokens.space.s4 * root.unit
                    width: root.measure
                    spacing: LithicTokens.space.s4 * root.unit

                    Plaque {
                        Layout.alignment: Qt.AlignHCenter
                        visible: root.messages.length > root.limit
                        small: true
                        kind: "quiet"
                        glyph: "open_in_new"
                        text: I18n.tr("Earlier messages are in Ryoni")
                        onClicked: root.ryoniRequested([root.bot.contextId, root.bot.threadId])
                    }
                    Repeater {
                        model: ScriptModel {
                            values: root.messages.slice(-root.limit)
                            objectProp: "id"
                        }
                        delegate: ChatMessage {
                            required property var modelData

                            Layout.fillWidth: true
                            bot: root.bot
                            role: modelData.role
                            text: modelData.text
                            files: modelData.files ?? []
                            failed: modelData.failed ?? false
                            stamp: modelData.at ? Words.when(modelData.at) : ""
                        }
                    }
                    ChatMessage {
                        Layout.fillWidth: true
                        visible: text.length > 0
                        bot: root.bot
                        text: turnState.state.stream ?? ""
                    }
                    RowLayout {
                        Layout.fillWidth: true
                        visible: root.bot?.busy ?? false
                        spacing: LithicTokens.space.s2 * root.unit

                        Working {
                            Layout.leftMargin: Math.round(6 * root.unit)
                            active: visible
                            size: Math.round(16 * root.unit)
                            ink: Lithic.lapis
                            body: Lithic.alpha(Lithic.lapis, 0.3)
                        }
                        Label {
                            Layout.fillWidth: true
                            Layout.leftMargin: LithicTokens.space.s2 * root.unit
                            text: [root.asks.length > 0 ? I18n.tr("Waiting for your answer") : I18n.tr("Working"), root.turn ? Words.clock(root.turn.at, root.now) : ""].filter(Boolean).join(" · ")
                            typeRole: "detail"
                            numeric: true
                            Accessible.role: Accessible.StatusBar
                        }
                        Plaque {
                            visible: !!root.turn
                            small: true
                            kind: "tonal"
                            glyph: "stop"
                            text: I18n.tr("Stop")
                            onClicked: root.source.request({ op: "bot-cancel", threadId: root.bot.threadId })
                        }
                    }
                    NeedsList {
                        solo: true
                        source: root.source
                        rows: root.asks
                        now: root.now
                        onRyoniRequested: command => root.ryoniRequested(command)
                    }
                }
            }
            Column {
                anchors.centerIn: parent
                width: root.measure
                visible: root.messages.length === 0 && !(root.bot?.busy ?? false)
                spacing: LithicTokens.space.s2 * root.unit

                BotPortrait {
                    anchors.horizontalCenter: parent.horizontalCenter
                    character: root.bot?.portrait ?? "crown"
                    size: 88
                }
                Label {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    text: root.bot?.purpose ?? ""
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                }
            }
            ScrollRail {
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                anchors.right: parent.right
                width: implicitWidth
                flickable: thread
            }
        }

        QueueList {
            Layout.alignment: Qt.AlignHCenter
            Layout.fillWidth: false
            Layout.preferredWidth: root.measure
            Layout.topMargin: LithicTokens.space.s2 * root.unit
            queued: root.bot?.queued ?? []
            busy: root.bot?.busy ?? false
            onRemoved: id => root.source.request({ op: "bot-queue", action: "remove", botId: root.bot.contextId, threadId: root.bot.threadId, id: id })
            onSendRequested: root.source.request({ op: "bot-queue", action: "send", botId: root.bot.contextId, threadId: root.bot.threadId })
        }
        ChatComposer {
            id: composer
            Layout.alignment: Qt.AlignHCenter
            Layout.fillWidth: false
            Layout.preferredWidth: root.measure
            Layout.topMargin: LithicTokens.space.s2 * root.unit
            Layout.bottomMargin: LithicTokens.space.s3 * root.unit
            bot: root.bot
            attachments: (root.bot?.files ?? []).map(file => root.source.fileUrl(file))
            ready: root.source?.connected ?? false
            onSubmitted: text => root.source.send(root.bot, text)
            onDraftEdited: text => root.source.rememberDraft(root.bot, text)
            onFileAttached: url => root.source.attach(root.bot, url)
            onFileRemoved: url => root.source.remove(root.bot, url)
        }
    }
}
