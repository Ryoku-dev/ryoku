pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons

// Where a message is written. While the bot answers, Enter queues it; on a
// finished task it goes back with the task.
ColumnLayout {
    id: root

    required property var bot
    required property var attachments
    property bool ready: false
    signal draftEdited(string text)
    signal submitted(string text)
    signal fileAttached(string url)
    signal fileRemoved(string url)

    readonly property string chatId: bot?.chatId ?? ""
    readonly property string savedDraft: bot?.draft ?? ""
    readonly property bool busy: bot?.busy ?? false
    readonly property bool sendsBack: !busy && !!bot?.review && attachments.length === 0
    readonly property real unit: Lithic.scaleOf(root)
    // a queued message is text alone, so files keep the draft until the reply ends
    readonly property bool canSend: ready && !(bot?.posting ?? false)
        && (draft.text.trim().length > 0 ? !busy || attachments.length === 0 : attachments.length > 0 && !busy)
    property bool restoring: false

    onChatIdChanged: restore()
    onSavedDraftChanged: restore()

    spacing: LithicTokens.space.s2 * unit

    function takeFocus() {
        if (visible)
            draft.takeFocus();
    }

    function restore() {
        if (draft.text === savedDraft)
            return;
        restoring = true;
        draft.text = savedDraft;
        restoring = false;
    }

    function send() {
        if (canSend)
            submitted(draft.text);
    }

    AttachmentStrip {
        Layout.fillWidth: true
        visible: implicitHeight > 0
        urls: root.attachments
        removable: true
        onRemoveRequested: url => {
            root.fileRemoved(url);
            root.takeFocus();
        }
    }
    Label {
        Layout.fillWidth: true
        visible: root.busy && root.attachments.length > 0
        text: I18n.tr("Files can be sent when this reply ends.")
        typeRole: "caption"
        inkRole: "fg2"
    }
    RowLayout {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s1 * root.unit

        IconPlaque {
            Layout.alignment: Qt.AlignBottom
            Layout.bottomMargin: LithicTokens.space.s1 * root.unit
            kind: "quiet"
            small: true
            glyph: "attach_file"
            accessibleName: I18n.tr("Attach a file")
            enabled: root.chatId.length > 0
            onClicked: picker.open()
        }
        DraftField {
            id: draft
            Layout.fillWidth: true
            Layout.rightMargin: LithicTokens.space.s1 * root.unit
            inset: LithicTokens.space.s2 * root.unit
            minHeight: (LithicTokens.space.s5 + LithicTokens.space.s2) * root.unit
            maxHeight: (LithicTokens.space.s6 + LithicTokens.space.s5) * root.unit
            placeholderText: root.sendsBack ? I18n.tr("What should change?") : root.busy ? I18n.tr("Queue a message…")
                : I18n.tr("Message %1…").arg(root.bot?.name ?? "")
            accessibleName: I18n.tr("Message")
            submitOnEnter: true
            animateHeight: true
            onSubmitted: root.send()
            onEdited: {
                if (!root.restoring && root.bot)
                    root.draftEdited(text);
            }
        }
        Plaque {
            Layout.alignment: Qt.AlignBottom
            Layout.bottomMargin: LithicTokens.space.s1 * root.unit
            small: true
            enabled: root.canSend
            glyph: root.busy ? "schedule_send" : root.sendsBack ? "undo" : "arrow_upward"
            text: root.busy ? I18n.tr("Queue") : root.sendsBack ? I18n.tr("Send back") : I18n.tr("Send")
            onClicked: root.send()
        }
    }

    RyokuUi.PathChooser {
        id: picker
        chooseFiles: true
        title: I18n.tr("Attach a file")
        onAccepted: {
            const url = String(selectedFile);
            currentFolder = url.slice(0, url.lastIndexOf("/") + 1);
            root.fileAttached(url);
        }
        onShowingChanged: if (!showing) Qt.callLater(root.takeFocus)
    }
}
