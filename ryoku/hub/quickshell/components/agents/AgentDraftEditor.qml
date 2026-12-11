import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    property string botName: ""
    property string purpose: ""
    property string fileScope: ""
    property bool requestFiles: false
    property bool requestCommands: false
    property bool requestNetwork: false
    property int approval: 0
    signal discardRequested()

    spacing: LithicTokens.space.s4
    function focusName() { nameField.forceActiveFocus(Qt.TabFocusReason); }
    function clear() {
        botName = "";
        purpose = "";
        fileScope = "";
        requestFiles = false;
        requestCommands = false;
        requestNetwork = false;
        approval = 0;
    }

    Claim { text: I18n.tr("Local draft · not created"); tone: "idle" }
    Label {
        width: parent.width
        text: I18n.tr("Explore a bot's settings here. This draft lasts only while this page is loaded; nothing is saved, granted or run.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    TextField {
        id: nameField
        objectName: "agentDraftName"
        width: parent.width
        label: I18n.tr("Name")
        placeholderText: I18n.tr("What will you call this bot?")
        maximumLength: 80
        text: root.botName
        onTextEdited: root.botName = text
    }
    TextField {
        objectName: "agentDraftPurpose"
        width: parent.width
        label: I18n.tr("Purpose")
        placeholderText: I18n.tr("Describe the work and what stays out of scope")
        maximumLength: 1000
        text: root.purpose
        onTextEdited: root.purpose = text
    }
    Column {
        width: parent.width
        Label { text: I18n.tr("Requested permissions"); typeRole: "title" }
        SettingRow {
            width: parent.width
            title: I18n.tr("Read selected files")
            detail: I18n.tr("A request in this draft, not access to your files")
            first: true
            Toggle {
                checked: root.requestFiles
                Accessible.name: I18n.tr("Request file reading in draft")
                onToggled: root.requestFiles = checked
            }
        }
        TextField {
            width: parent.width
            visible: root.requestFiles
            label: I18n.tr("Requested file scope")
            placeholderText: I18n.tr("A specific folder or project")
            helpText: I18n.tr("A description only. No path is opened or validated.")
            text: root.fileScope
            onTextEdited: root.fileScope = text
        }
        SettingRow {
            width: parent.width
            title: I18n.tr("Run commands")
            detail: I18n.tr("Would need explicit execution boundaries and your approval")
            Toggle {
                checked: root.requestCommands
                Accessible.name: I18n.tr("Request command execution in draft")
                onToggled: root.requestCommands = checked
            }
        }
        SettingRow {
            width: parent.width
            title: I18n.tr("Use the network")
            detail: I18n.tr("Would need approved destinations and connection scopes")
            Toggle {
                checked: root.requestNetwork
                Accessible.name: I18n.tr("Request network access in draft")
                onToggled: root.requestNetwork = checked
            }
        }
    }
    Column {
        width: parent.width
        spacing: LithicTokens.space.s2
        Label { text: I18n.tr("Approval presentation"); typeRole: "title" }
        Segmented {
            objectName: "agentDraftApproval"
            width: Math.min(parent.width, implicitWidth)
            model: [I18n.tr("Each action"), I18n.tr("Each task")]
            currentIndex: root.approval
            accessibleName: I18n.tr("Draft approval presentation")
            onActivated: index => root.approval = index
        }
        Label {
            width: parent.width
            text: root.approval === 0
                ? I18n.tr("Draft: review the exact action, target and requested access before each action.")
                : I18n.tr("Draft: review a bounded task first. Anything outside it must ask again.")
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }
    Label {
        width: parent.width
        text: I18n.tr("Planned harness: pi.dev. No harness is installed or configured by this interface. Creating a bot needs the agent engine.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Flow {
        width: parent.width
        spacing: LithicTokens.space.s2
        Plaque { text: I18n.tr("Create bot"); kind: "line"; small: true; enabled: false }
        Plaque { text: I18n.tr("Discard draft"); kind: "quiet"; small: true; onClicked: root.discardRequested() }
    }
}
