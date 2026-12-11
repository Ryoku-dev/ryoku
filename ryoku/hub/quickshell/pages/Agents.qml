import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/agents"
import "../schema/agents.js" as Schema

Item {
    id: root
    required property var hub
    property bool drafting: false
    property var draftEditor: null

    function focusRow(rowId) {
        page.focusRow(rowId);
    }
    function startDraft() {
        root.drafting = true;
        page.focusRow("bot-draft");
        Qt.callLater(() => root.draftEditor && root.draftEditor.focusName());
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "agents"
        schema: Schema
        stateLine: I18n.tr("Frontend only. No agent engine connected, no bots running.")
        bodies: ({
            bots: botsBody,
            controller: controllerBody,
            knowledge: knowledgeBody,
            permissions: permissionsBody,
            connections: connectionsBody,
            activity: activityBody
        })
    }

    Component {
        id: botsBody
        Slab {
            width: parent ? parent.width : 0
            fill: Tone.card
            Column {
                width: parent.width
                spacing: LithicTokens.space.s3
                Empty {
                    width: parent.width
                    visible: !root.drafting
                    glyph: "smart_toy"
                    title: I18n.tr("No bots created")
                    body: I18n.tr("Start with a purpose and the access it would need. You can draft settings here without installing or running anything.")
                    actions: [{ text: I18n.tr("Draft a bot"), glyph: "add", kind: "gold" }]
                    onActionTriggered: root.startDraft()
                }
                Loader {
                    id: editorLoader
                    onLoaded: root.draftEditor = item
                    width: parent.width
                    active: true
                    visible: root.drafting
                    sourceComponent: AgentDraftEditor {
                        onDiscardRequested: root.hub.confirm({
                            title: I18n.tr("Discard this draft?"),
                            text: I18n.tr("Its name, purpose and requested permissions will be cleared. No created bot is affected."),
                            actionText: I18n.tr("Discard draft"),
                            destructive: true
                        }, () => {
                            editorLoader.item.clear();
                            root.drafting = false;
                        }, null)
                    }
                }
            }
        }
    }

    Component {
        id: controllerBody
        Slab {
            width: parent ? parent.width : 0
            fill: Tone.card
            Column {
                width: parent.width
                spacing: LithicTokens.space.s3
                Claim { text: I18n.tr("Controller · not connected"); tone: "idle" }
                Label {
                    width: parent.width
                    text: I18n.tr("One place to coordinate bots, review tasks and handle approval requests. The Controller has no runtime or administrative access in this frontend.")
                    typeRole: "body"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    Plaque {
                        text: I18n.tr("Open Bots in Kit")
                        glyph: "chat_bubble"
                        kind: "line"
                        small: true
                        onClicked: Bus.ipc("shell", "openSurface", ["", "cheatsheet#bots"])
                    }
                    Plaque {
                        text: I18n.tr("Draft bot settings")
                        kind: "quiet"
                        small: true
                        onClicked: root.startDraft()
                    }
                }
                Disclosure {
                    width: parent.width
                    text: I18n.tr("Runtime administration")
                    Column {
                        width: parent.width
                        spacing: LithicTokens.space.s3
                        Label {
                            width: parent.width
                            text: I18n.tr("Create, start, stop and delete need an agent engine and a real bot. These controls are unavailable; there are no bots, tasks or pending approvals to manage.")
                            typeRole: "detail"
                            inkRole: "fg2"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                        Flow {
                            width: parent.width
                            spacing: LithicTokens.space.s2
                            Plaque { text: I18n.tr("Start bot"); kind: "quiet"; small: true; enabled: false }
                            Plaque { text: I18n.tr("Stop bot"); kind: "quiet"; small: true; enabled: false }
                            Plaque { text: I18n.tr("Delete bot"); kind: "quiet"; small: true; enabled: false }
                        }
                    }
                }
            }
        }
    }

    Component {
        id: knowledgeBody
        Slab {
            width: parent ? parent.width : 0
            fill: Tone.card
            Column {
                width: parent.width
                Repeater {
                    model: Schema.knowledge
                    delegate: SettingRow {
                        required property var modelData
                        required property int index
                        width: parent.width
                        first: index === 0
                        title: I18n.tr(modelData.label)
                        detail: I18n.tr(modelData.detail)
                        Label { text: I18n.tr("Planned"); typeRole: "caption"; inkRole: "fg3" }
                    }
                }
            }
        }
    }

    Component {
        id: permissionsBody
        Slab {
            width: parent ? parent.width : 0
            fill: Tone.card
            Column {
                width: parent.width
                spacing: LithicTokens.space.s3
                Claim { text: I18n.tr("No access granted"); tone: "idle" }
                Label {
                    width: parent.width
                    text: I18n.tr("A draft describes requested access, never grants it. Files, commands, network access and secrets must each have an explicit scope before a future engine can use them.")
                    typeRole: "body"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    text: I18n.tr("The Controller stays within permissions you grant. It cannot grant itself rights, bypass approvals or acquire root access because bots are system-wide.")
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Plaque {
                    text: I18n.tr("Explore a permission draft")
                    glyph: "tune"
                    kind: "quiet"
                    small: true
                    onClicked: root.startDraft()
                }
            }
        }
    }

    Component {
        id: connectionsBody
        Column {
            width: parent ? parent.width : 0
            spacing: LithicTokens.space.s3
            Flow {
                id: connectionCards
                width: parent.width
                spacing: LithicTokens.space.s3
                readonly property real cardWidth: width >= 620 ? (width - spacing) / 2 : width
                AgentResource {
                    width: connectionCards.cardWidth
                    title: I18n.tr("Local vault")
                    glyph: "encrypted"
                    status: I18n.tr("Infisical · candidate")
                    body: I18n.tr("A candidate for local secrets, still requiring validation. No integration installed or configured here; no credentials read or stored.")
                    actionText: I18n.tr("Configure vault")
                }
                AgentResource {
                    width: connectionCards.cardWidth
                    title: I18n.tr("Cloud connections")
                    glyph: "cloud_off"
                    status: I18n.tr("Composio · planned")
                    body: I18n.tr("A planned route to cloud services, still unvalidated. No service accounts connected; sign-in and connection controls need a backend.")
                    actionText: I18n.tr("Connect a service")
                }
            }
            Label {
                width: parent.width
                text: I18n.tr("Local secrets and cloud account permissions are separate. Neither is available to agents in this frontend.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }

    Component {
        id: activityBody
        Slab {
            width: parent ? parent.width : 0
            fill: Tone.card
            Empty {
                width: parent.width
                glyph: "history"
                title: I18n.tr("No agent activity")
                body: I18n.tr("No engine is connected, so there are no action records. Future activity will separate requests, approval decisions and outcomes, with verification shown explicitly. Draft edits are not execution history.")
            }
        }
    }
}
