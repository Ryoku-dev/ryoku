pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root
    required property real s
    required property var source
    property string contextId: ""
    property bool loading: false
    readonly property real lithicScale: s
    signal revealRequested(var item)
    spacing: LithicTokens.space.s3 * s

    function loadDraft() {
        loading = true;
        composer.text = source ? String(source.contexts.get(source.selectedIndex).draft) : "";
        loading = false;
        composerScroll.contentY = 0;
    }
    function takeFocus() { composer.forceActiveFocus(); }
    onContextIdChanged: Qt.callLater(root.loadDraft)
    onSourceChanged: Qt.callLater(root.loadDraft)
    Component.onCompleted: loadDraft()

    Label { Layout.fillWidth: true; text: I18n.tr("Chat draft"); typeRole: "section"; wrapMode: Text.Wrap }
    RowLayout {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s3 * root.s
        Glyph { name: "forum"; ink: Lithic.fg2 }
        Label { Layout.fillWidth: true; text: I18n.tr("No conversation yet"); typeRole: "row"; wrapMode: Text.Wrap }
    }
    Label {
        Layout.fillWidth: true
        text: I18n.tr("Each bot keeps its own unsent draft. No model is connected; no message or credential leaves Kit.")
        typeRole: "detail"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
    CutRect {
        id: composerPlane
        Layout.fillWidth: true
        Layout.preferredHeight: LithicTokens.space.s5 * 4 * root.s
        cut: LithicTokens.cut.mid
        fill: Lithic.field
        strokeColor: composer.activeFocus ? Lithic.fg2 : Lithic.edge
        strokeWidth: LithicTokens.size.hairline
        Flickable {
            id: composerScroll
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s3 * root.s
            clip: true
            contentHeight: composer.height
            boundsBehavior: Flickable.StopAtBounds
            Controls.ScrollBar.vertical: Controls.ScrollBar {}
            TextEdit {
                id: composer
                objectName: "botChatDraft"
                width: composerScroll.width
                height: Math.max(composerScroll.height, contentHeight)
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                font.family: Lithic.type.body.family
                font.pixelSize: Lithic.type.body.pixelSize * root.s
                font.weight: Lithic.type.body.weight
                wrapMode: TextEdit.Wrap
                textFormat: TextEdit.PlainText
                selectByMouse: true
                activeFocusOnTab: true
                Accessible.name: I18n.tr("Unsent message draft")
                Accessible.description: I18n.tr("Sending is unavailable in this demo.")
                onTextChanged: {
                    if (root.source && !root.loading)
                        root.source.setDraft(root.source.selectedIndex, text);
                }
                onActiveFocusChanged: if (activeFocus) root.revealRequested(composerPlane)
                onCursorRectangleChanged: {
                    if (cursorRectangle.y < composerScroll.contentY)
                        composerScroll.contentY = cursorRectangle.y;
                    else if (cursorRectangle.y + cursorRectangle.height > composerScroll.contentY + composerScroll.height)
                        composerScroll.contentY = cursorRectangle.y + cursorRectangle.height - composerScroll.height;
                }
            }
            Label {
                width: parent.width
                visible: composer.text.length === 0
                text: I18n.tr("Write a plan or a question. Nothing will be sent.")
                typeRole: "body"
                ink: Lithic.fg3
                wrapMode: Text.Wrap
                Accessible.ignored: true
            }
        }
    }
    Plaque {
        small: true
        kind: "quiet"
        text: I18n.tr("Send unavailable")
        glyph: "arrow_upward"
        enabled: false
        accessibleName: I18n.tr("Send unavailable: demo only, no model connected")
    }
}
