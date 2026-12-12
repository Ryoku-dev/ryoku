pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root

    required property var bot
    required property var attachments
    required property bool ready
    signal submitted(string text)
    signal draftEdited(string text)
    signal fileAttached(string botId, string url)
    signal fileRemoved(string botId, string url)

    readonly property string botId: bot?.contextId ?? ""
    readonly property var messages: bot?.messages ?? []
    readonly property string latest: messages.length ? messages[messages.length - 1].id : ""
    readonly property real unit: Lithic.scaleOf(root)

    spacing: LithicTokens.space.s2 * unit

    function takeFocus() {
        composer.takeFocus();
    }

    function showLatest() {
        thread.contentY = Math.max(0, thread.contentHeight - thread.height);
    }

    onBotIdChanged: Qt.callLater(root.showLatest)
    onLatestChanged: Qt.callLater(root.showLatest)
    onVisibleChanged: if (visible) Qt.callLater(root.showLatest)

    Label {
        visible: root.bot?.busy ?? false
        Layout.fillWidth: true
        text: I18n.tr("Replying…")
        typeRole: "detail"
    }

    Item {
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumHeight: 0

        Flickable {
            id: thread
            anchors.fill: parent
            contentWidth: width
            contentHeight: turns.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            clip: true

            ColumnLayout {
                id: turns
                width: Math.max(0, thread.width - LithicTokens.space.s2 * root.unit)
                spacing: LithicTokens.space.s3 * root.unit

                Repeater {
                    model: root.messages
                    delegate: ChatMessage {
                        required property int index
                        required property var modelData
                        Layout.fillWidth: true
                        outgoing: modelData.role === "user"
                        message: [modelData.text, ...(modelData.files ?? []).map(file => file.name)].filter(Boolean).join("\n")
                        botName: root.bot?.name ?? ""
                    }
                }
            }
        }

        ScrollRail {
            anchors.top: thread.top
            anchors.bottom: thread.bottom
            anchors.right: thread.right
            width: implicitWidth
            flickable: thread
        }
    }

    ChatComposer {
        id: composer
        Layout.fillWidth: true
        bot: root.bot
        attachments: root.attachments
        allowSend: root.ready && !(root.bot?.busy ?? false)
        placeholderText: I18n.tr("Message…")
        onSubmitted: text => root.submitted(text)
        onDraftEdited: text => root.draftEdited(text)
        onFileAttached: (botId, url) => root.fileAttached(botId, url)
        onFileRemoved: (botId, url) => root.fileRemoved(botId, url)
    }
}
