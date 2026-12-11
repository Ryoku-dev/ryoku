pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import QtQuick.Controls as Controls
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
    property string pageId: "controller"
    property bool editingContext: false
    property bool showDetail: false
    property int viewIndex: 0
    property real now: Date.now()
    readonly property real lithicScale: s
    readonly property bool narrow: width < 660 * s
    readonly property bool inspectorVisible: width >= 1080 * s
    readonly property var context: {
        if (!source || source.contexts.count === 0) return null;
        const revision = source.revision;
        return source.contexts.get(source.selectedIndex);
    }
    readonly property string tasksJson: context ? context.tasksJson : "[]"
    readonly property var tasks: {
        const proposed = tasksJson;
        return source ? source.tasksFor(source.selectedIndex) : [];
    }
    readonly property var views: [I18n.tr("Overview"), I18n.tr("Tasks"), I18n.tr("Schedule"), I18n.tr("Chat")]
    readonly property string title: I18n.tr("Bots")
    readonly property string placeholder: I18n.tr("Bots · session drafts")
    readonly property bool ownsText: true
    readonly property string status: I18n.tr("Demo only · no execution or saves outside this Kit session")

    function selectContext(index) {
        if (!source || index < 0 || index >= source.contexts.count) return;
        editingContext = false;
        source.selectedIndex = index;
        pageId = source.contexts.get(index).contextId;
        showDetail = true;
        chat.loadDraft();
        workspaceScroll.contentY = 0;
    }
    function beginEditor(create) {
        showDetail = true;
        editor.begin(create);
        editingContext = true;
        Qt.callLater(root.takeFocus);
    }
    function reveal(item) {
        const y = item.mapToItem(workspaceContent, 0, 0).y;
        const maxY = Math.max(0, workspaceScroll.contentHeight - workspaceScroll.height);
        if (y < workspaceScroll.contentY)
            workspaceScroll.contentY = Math.max(0, y);
        else if (y + item.height > workspaceScroll.contentY + workspaceScroll.height)
            workspaceScroll.contentY = Math.min(maxY, y + item.height - workspaceScroll.height);
    }
    function takeFocus() {
        if (!active) return;
        if (editingContext) editor.takeFocus();
        else if (narrow && !showDetail) fleet.takeFocus();
        else if (viewIndex === 3) chat.takeFocus();
        else if (tabs.visible) tabs.forceActiveFocus();
        else viewPicker.forceActiveFocus();
    }
    function handleEscape() {
        if (viewPicker.opened) {
            viewPicker.close();
            return true;
        }
        if (editingContext) {
            editingContext = false;
            Qt.callLater(root.takeFocus);
            return true;
        }
        if (narrow && showDetail) {
            showDetail = false;
            Qt.callLater(root.takeFocus);
            return true;
        }
        return false;
    }
    onActiveChanged: if (active) now = Date.now()
    onPageIdChanged: {
        if (!source || source.contexts.count === 0) return;
        const index = source.indexOf(pageId);
        if (source.contexts.get(index).contextId !== pageId) return;
        source.selectedIndex = index;
        showDetail = true;
        chat.loadDraft();
    }
    onViewIndexChanged: {
        workspaceScroll.contentY = 0;
        Qt.callLater(root.takeFocus);
    }
    onSourceChanged: Qt.callLater(function() {
        if (root.source) {
            root.pageId = root.source.contexts.get(root.source.selectedIndex).contextId;
            chat.loadDraft();
        }
    })

    Timer {
        interval: 1000
        repeat: true
        running: root.active && root.visible
        onTriggered: root.now = Date.now()
    }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: LithicTokens.space.s4 * root.s
        spacing: LithicTokens.space.s4 * root.s

        RowLayout {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s3 * root.s
            Glyph { name: "science"; ink: Lithic.fg2 }
            ColumnLayout {
                Layout.fillWidth: true
                spacing: LithicTokens.space.s1 * root.s
                Label { Layout.fillWidth: true; text: I18n.tr("DEMO workspace"); typeRole: "row"; wrapMode: Text.Wrap }
                Label {
                    Layout.fillWidth: true
                    text: I18n.tr("Nothing executes. Edits and drafts last only until Kit exits.")
                    typeRole: "caption"
                    ink: Lithic.fg2
                    wrapMode: Text.Wrap
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: 0
            spacing: LithicTokens.space.s4 * root.s

            FleetPane {
                id: fleet
                s: root.s
                source: root.source
                now: root.now
                visible: !root.narrow || !root.showDetail
                Layout.fillHeight: true
                Layout.fillWidth: root.narrow
                Layout.preferredWidth: 192 * root.s
                Layout.minimumWidth: root.narrow ? 0 : 168 * root.s
                onSelected: index => {
                    root.selectContext(index);
                    Qt.callLater(root.takeFocus);
                }
                onCreateRequested: root.beginEditor(true)
            }

            Flickable {
                id: workspaceScroll
                visible: !root.narrow || root.showDetail
                Layout.fillWidth: true
                Layout.fillHeight: true
                Layout.minimumWidth: 0
                contentWidth: width
                contentHeight: workspaceContent.implicitHeight
                boundsBehavior: Flickable.StopAtBounds
                clip: true
                Controls.ScrollBar.vertical: Controls.ScrollBar {}

                ColumnLayout {
                    id: workspaceContent
                    width: workspaceScroll.width
                    spacing: LithicTokens.space.s4 * root.s

                    Plaque {
                        visible: root.narrow
                        small: true
                        kind: "quiet"
                        glyph: "arrow_back"
                        text: I18n.tr("Fleet")
                        onClicked: {
                            root.editingContext = false;
                            root.showDetail = false;
                            Qt.callLater(root.takeFocus);
                        }
                    }
                    BotEditor {
                        id: editor
                        visible: root.editingContext
                        Layout.fillWidth: true
                        s: root.s
                        source: root.source
                        onFinished: contextId => {
                            root.editingContext = false;
                            root.selectContext(root.source.indexOf(contextId));
                            Qt.callLater(root.takeFocus);
                        }
                        onCanceled: {
                            root.editingContext = false;
                            Qt.callLater(root.takeFocus);
                        }
                        onRevealRequested: item => Qt.callLater(root.reveal, item)
                    }
                    BotIdentity {
                        visible: !root.editingContext
                        Layout.fillWidth: true
                        s: root.s
                        context: root.context
                        onEditRequested: root.beginEditor(false)
                    }
                    Segmented {
                        id: tabs
                        visible: !root.editingContext && workspaceScroll.width >= 440 * root.s
                        Layout.fillWidth: true
                        model: root.views
                        currentIndex: root.viewIndex
                        accessibleName: I18n.tr("Bot workspace view")
                        onActivated: index => root.viewIndex = index
                    }
                    Picker {
                        id: viewPicker
                        visible: !root.editingContext && !tabs.visible
                        Layout.fillWidth: true
                        options: root.views
                        currentIndex: root.viewIndex
                        Accessible.name: I18n.tr("Bot workspace view")
                        onActivated: index => root.viewIndex = index
                    }
                    ColumnLayout {
                        visible: !root.editingContext && root.viewIndex === 0
                        Layout.fillWidth: true
                        spacing: LithicTokens.space.s4 * root.s
                        SchedulePreview { Layout.fillWidth: true; s: root.s; source: root.source; context: root.context; now: root.now }
                        Plaque { small: true; kind: "quiet"; text: I18n.tr("Adjust schedule"); glyph: "tune"; onClicked: root.viewIndex = 2 }
                        TaskPreview { Layout.fillWidth: true; s: root.s; tasks: root.tasks; limit: 2 }
                        Plaque { visible: root.tasks.length > 2; small: true; kind: "quiet"; text: I18n.tr("All proposed tasks"); onClicked: root.viewIndex = 1 }
                    }
                    ColumnLayout {
                        visible: !root.editingContext && root.viewIndex === 1
                        Layout.fillWidth: true
                        spacing: LithicTokens.space.s3 * root.s
                        TaskPreview { Layout.fillWidth: true; s: root.s; tasks: root.tasks }
                        Plaque { small: true; kind: "quiet"; text: I18n.tr("Run unavailable"); glyph: "play_arrow"; enabled: false; accessibleName: I18n.tr("Run unavailable: demo proposed tasks cannot execute") }
                    }
                    SchedulePreview {
                        visible: !root.editingContext && root.viewIndex === 2
                        Layout.fillWidth: true
                        s: root.s
                        source: root.source
                        context: root.context
                        now: root.now
                        editable: true
                    }
                    ChatDraft {
                        id: chat
                        visible: !root.editingContext && root.viewIndex === 3
                        Layout.fillWidth: true
                        s: root.s
                        source: root.source
                        contextId: root.context ? root.context.contextId : ""
                        onRevealRequested: item => Qt.callLater(root.reveal, item)
                    }
                    EngineBoundary {
                        visible: !root.inspectorVisible && !root.editingContext
                        Layout.fillWidth: true
                        s: root.s
                    }
                    Item { Layout.fillWidth: true; Layout.preferredHeight: LithicTokens.space.s2 * root.s }
                }
            }
            Flickable {
                id: inspector
                visible: root.inspectorVisible
                Layout.preferredWidth: 224 * root.s
                Layout.fillHeight: true
                contentWidth: width
                contentHeight: boundary.implicitHeight
                boundsBehavior: Flickable.StopAtBounds
                clip: true
                Controls.ScrollBar.vertical: Controls.ScrollBar {}
                EngineBoundary { id: boundary; width: inspector.width; s: root.s }
            }
        }
    }
}
