pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root

    required property var bot
    required property var attachments
    property bool allowSend: false
    property string placeholderText: I18n.tr("Draft a reply…")
    property string pickingFor: ""
    signal draftEdited(string text)
    signal submitted(string text)
    signal fileAttached(string botId, string url)
    signal fileRemoved(string botId, string url)

    readonly property string botId: bot?.contextId ?? ""
    readonly property real unit: Lithic.scaleOf(root)
    readonly property bool canSend: allowSend && (draft.text.trim().length > 0 || attachments.length > 0)

    spacing: 0

    function takeFocus() {
        draft.takeFocus();
    }

    function clear() {
        draft.clear();
    }

    function send() {
        if (canSend)
            submitted(draft.text);
    }

    Item {
        Layout.fillWidth: true
        implicitHeight: files.implicitHeight > 0 ? files.implicitHeight + LithicTokens.space.s2 * root.unit : 0

        AttachmentStrip {
            id: files
            width: parent.width
            height: implicitHeight
            urls: root.attachments
            removable: true
            onRemoveRequested: url => {
                root.fileRemoved(root.botId, url);
                root.takeFocus();
            }
        }
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s2 * root.unit

        IconPlaque {
            Layout.alignment: Qt.AlignBottom
            Layout.bottomMargin: LithicTokens.space.s1 * root.unit
            kind: "quiet"
            small: true
            glyph: "attach_file"
            accessibleName: I18n.tr("Attach a file")
            enabled: root.botId.length > 0
            onClicked: {
                root.pickingFor = root.botId;
                picker.open();
            }
        }

        ChatDraft {
            id: draft
            Layout.fillWidth: true
            compact: true
            bot: root.bot
            submitOnEnter: root.allowSend
            placeholderText: root.placeholderText
            onDraftEdited: text => root.draftEdited(text)
            onSubmitted: root.send()
        }

        Plaque {
            visible: root.allowSend
            Layout.alignment: Qt.AlignBottom
            Layout.bottomMargin: LithicTokens.space.s1 * root.unit
            text: I18n.tr("Send")
            accessibleName: I18n.tr("Send message")
            glyph: "arrow_upward"
            small: true
            enabled: root.canSend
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
            root.fileAttached(root.pickingFor, url);
        }
        onShowingChanged: {
            if (!showing && root.pickingFor === root.botId)
                Qt.callLater(root.takeFocus);
        }
    }
}
