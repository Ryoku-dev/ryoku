pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root

    required property var bot
    property bool compact: false
    property bool submitOnEnter: false
    property string placeholderText: compact ? I18n.tr("Draft a reply…") : I18n.tr("Write a message…")
    property string sessionHint: I18n.tr("Messages stay as drafts while the engine is disconnected.")
    readonly property alias text: draft.text
    signal draftEdited(string text)
    signal submitted(string text)

    readonly property real unit: Lithic.scaleOf(root)
    readonly property string botId: bot?.contextId ?? ""
    property bool restoringDraft: false
    readonly property string savedDraft: bot?.draft ?? ""
    onBotIdChanged: restoreDraft()
    onSavedDraftChanged: restoreDraft()

    function restoreDraft() {
        if (draft.text === savedDraft)
            return;
        restoringDraft = true;
        draft.text = savedDraft;
        restoringDraft = false;
    }

    function takeFocus() {
        if (visible)
            draft.takeFocus();
    }

    function clear() {
        draft.text = "";
    }

    spacing: LithicTokens.space.s2 * unit

    Label {
        visible: !root.compact
        Layout.fillWidth: true
        text: I18n.tr("Draft to %1").arg(root.bot?.name ?? "")
        typeRole: "section"
        wrapMode: Text.Wrap
    }

    DraftField {
        id: draft
        Layout.fillWidth: true
        inset: (root.compact ? LithicTokens.space.s2 : LithicTokens.space.s3) * root.unit
        minHeight: (root.compact ? LithicTokens.space.s5 + LithicTokens.space.s2
            : LithicTokens.space.s6 + LithicTokens.space.s5 + LithicTokens.space.s2) * root.unit
        maxHeight: (root.compact ? LithicTokens.space.s6 + LithicTokens.space.s5
            : LithicTokens.space.s6 * 3) * root.unit
        placeholderText: root.placeholderText
        accessibleName: root.submitOnEnter ? I18n.tr("Message") : I18n.tr("Unsent message")
        submitOnEnter: root.submitOnEnter
        animateHeight: root.compact
        onSubmitted: root.submitted(text)
        onEdited: {
            if (!root.restoringDraft && root.bot)
                root.draftEdited(text);
        }
    }

    Label {
        visible: !root.compact
        Layout.fillWidth: true
        text: root.sessionHint
        typeRole: "detail"
        wrapMode: Text.Wrap
    }
}
