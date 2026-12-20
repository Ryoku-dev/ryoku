pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "AssistantTools.js" as Tools

Item {
    id: root
    required property var project
    required property var library
    required property var canvas
    property Item overlayParent: null
    property bool active: visible
    property alias session: chat
    property bool details: false
    property bool original: false
    readonly property var previewProject: chat.proposal && !original && chat.baseline === project.data ? preview : null
    QtObject {
        id: preview
        readonly property var data: Tools.preview(chat.proposal?.data)
        readonly property string dir: root.project?.dir || ""
        readonly property bool hidesCode: !!chat.proposal?.data.face || !!chat.proposal?.data.layers.some(l => l.kind === "qml")
    }
    readonly property var scopes: ["card", "selection", "ask"]
    readonly property var prompts: chat.scope === "selection" ? [
        [I18n.tr("Add motion"), I18n.tr("Animate my selection with a gentle staggered drift. Keep the rest still."), "aurora"],
        [I18n.tr("Rig parts"), I18n.tr("Rig the selected pieces to the first selected layer. Use a pivot and subtle puppet motion."), "puppet"]
    ] : chat.scope === "ask" ? [
        [I18n.tr("Critique layout"), I18n.tr("What would improve the hierarchy and movement in this layout?"), "crest"],
        [I18n.tr("Explain depth"), I18n.tr("How could I stage these layers for parallax?"), "pond"]
    ] : [
        [I18n.tr("Jellyfish"), I18n.tr("Set the tidepool jellyfish scene at night with gentle movement and a soft glass finish."), "tidepool"],
        [I18n.tr("Dragon"), I18n.tr("Set a dragon scene with an ember glow, light wind and a slow reveal. Keep the sticker on the back."), "dragon"],
        [I18n.tr("Foil"), I18n.tr("Give this design a subtle holographic rim. Keep the artwork and lettering intact."), "aurora"]
    ]

    function send() {
        if (chat.send(draft.text)) {
            draft.clear();
            root.details = false;
            transcript.follow = true;
        }
    }

    AssistantSession {
        id: chat
        project: root.project
        library: root.library
        canvas: root.canvas
        active: root.active
        onProjectIdChanged: if (draft) draft.clear()
        onProposalChanged: root.original = false
    }

    component Copy: Label {
        typeRole: "detail"
        textFormat: Text.PlainText
        elide: Text.ElideNone
        wrapMode: Text.Wrap
        inkRole: "fg2"
    }

    Column {
        id: header
        width: parent.width
        spacing: LithicTokens.space.s2
        Row {
            width: parent.width
            spacing: LithicTokens.space.s2
            Glyph {
                name: "auto_awesome"
                ink: Lithic.sel
                size: 20
                anchors.verticalCenter: parent.verticalCenter
            }
            Label {
                width: parent.width - x - reset.width - reload.width - 2 * parent.spacing
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Ryoni")
                typeRole: "section"
            }
            IconPlaque {
                id: reset
                kind: "quiet"
                small: true
                glyph: "add_comment"
                accessibleName: I18n.tr("New conversation")
                enabled: !chat.busy && chat.history.length > 0
                onClicked: { chat.reset(); draft.clear(); }
                Tooltip { anchorItem: reset; text: reset.accessibleName }
            }
            IconPlaque {
                id: reload
                kind: "quiet"
                small: true
                glyph: "refresh"
                accessibleName: I18n.tr("Refresh Ryoni models")
                enabled: !chat.busy && !chat.loading
                busy: chat.loading
                onClicked: chat.refresh()
                Tooltip { anchorItem: reload; text: reload.accessibleName }
            }
        }
        Picker {
            width: parent.width
            enabled: chat.models.length > 0 && !chat.busy && !chat.loading
            overlayParent: root.overlayParent || root
            Accessible.name: I18n.tr("Ryoni model")
            options: chat.models.length ? chat.models.map(m => m.label)
                : [chat.loading ? I18n.tr("Checking Ryoni models…") : I18n.tr("No models available")]
            Binding on currentIndex { value: chat.models.length ? chat.models.indexOf(chat.model) : 0 }
            onActivated: index => {
                const key = chat.models[index].key;
                if (key !== chat.modelKey) {
                    chat.reset();
                    chat.modelKey = key;
                }
            }
        }
        Segmented {
            width: parent.width
            enabled: !chat.busy && !chat.proposal
            model: [I18n.tr("Card"), I18n.tr("Selection"), I18n.tr("Ask")]
            accessibleName: I18n.tr("What Ryoni can edit")
            Binding on currentIndex { value: root.scopes.indexOf(chat.scope) }
            onActivated: index => chat.scope = root.scopes[index]
        }
    }

    Flickable {
        id: transcript
        anchors.top: header.bottom
        anchors.bottom: composer.top
        anchors.topMargin: LithicTokens.space.s3
        anchors.bottomMargin: LithicTokens.space.s3
        width: parent.width
        contentHeight: messages.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        property bool follow: true
        onMovementEnded: follow = atYEnd
        onContentHeightChanged: if (follow && !moving) contentY = Math.max(0, contentHeight - height)
        Column {
            id: messages
            width: transcript.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s3
            Column {
                visible: !chat.history.length
                width: parent.width
                spacing: LithicTokens.space.s3
                Copy {
                    width: parent.width
                    typeRole: "group"
                    inkRole: "fg"
                    text: chat.scope === "ask" ? I18n.tr("Ask about your design")
                        : chat.scope === "selection" ? I18n.tr("Refine selected layers") : I18n.tr("What would you like to change?")
                }
                Copy {
                    width: parent.width
                    text: chat.scope === "ask" ? I18n.tr("Get ideas and instructions without editing your card.")
                        : I18n.tr("Ryoni can compose scenes, draw paths, set up rigs and animate layers. Review each suggestion before applying it.")
                }
                Row {
                    id: examples
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    Repeater {
                        model: root.prompts
                        delegate: Column {
                            id: example
                            required property var modelData
                            width: Math.floor((examples.width + examples.spacing) / root.prompts.length - examples.spacing)
                            spacing: LithicTokens.space.s1
                            function use() {
                                draft.text = modelData[1];
                                draft.forceActiveFocus();
                                draft.cursorPosition = draft.length;
                            }
                            Image {
                                width: parent.width
                                height: Math.round(width * .72)
                                source: parent.visible ? Qt.resolvedUrl("../templates/" + example.modelData[2] + ".png") : ""
                                fillMode: Image.PreserveAspectCrop
                                clip: true
                                sourceSize.width: 320
                                asynchronous: true
                                TapHandler { onTapped: example.use() }
                                HoverHandler { cursorShape: Qt.PointingHandCursor }
                            }
                            Plaque {
                                width: parent.width
                                text: example.modelData[0]
                                kind: "quiet"
                                small: true
                                onClicked: example.use()
                            }
                        }
                    }
                }
            }
            Repeater {
                model: chat.history
                delegate: Column {
                    required property var modelData
                    width: messages.width
                    spacing: LithicTokens.space.s1
                    Label {
                        typeRole: "label"
                        text: parent.modelData.role === "user" ? I18n.tr("You") : I18n.tr("Ryoni")
                        ink: parent.modelData.role === "user" ? Lithic.fg2 : Lithic.sel
                    }
                    Copy {
                        width: parent.width
                        typeRole: "body"
                        inkRole: "fg"
                        text: parent.modelData.text
                    }
                }
            }
            Copy {
                visible: chat.busy
                width: parent.width
                text: chat.state === "validate" ? I18n.tr("Checking the proposed design…")
                    : chat.answer || I18n.tr("Ryoni is working…")
            }
            Copy {
                visible: chat.error !== ""
                width: parent.width
                text: chat.error
                ink: Lithic.jasper
            }
            Plaque {
                visible: !!chat.retry && !chat.busy && !chat.proposal
                kind: "line"
                small: true
                glyph: "edit"
                text: I18n.tr("Edit request")
                onClicked: { draft.text = chat.retry; draft.forceActiveFocus(); }
            }
            Column {
                width: parent.width
                visible: !!chat.proposal
                spacing: LithicTokens.space.s2
                Plaque {
                    text: root.details ? I18n.tr("Hide edits") : I18n.tr("Review edits (%1)").replace("%1", chat.proposal?.edits.length || 0)
                    glyph: root.details ? "expand_less" : "expand_more"
                    kind: "quiet"
                    small: true
                    onClicked: {
                        transcript.follow = root.details;
                        root.details = !root.details;
                    }
                }
                Copy {
                    width: parent.width
                    visible: root.details
                    typeRole: "monoSm"
                    text: visible && chat.proposal ? JSON.stringify(chat.proposal.edits, null, 2) : ""
                }
            }
            Plaque {
                visible: !!chat.applied && chat.applied === root.project.data && root.project.canUndo && !chat.busy && !chat.proposal
                kind: "line"
                glyph: "undo"
                small: true
                text: I18n.tr("Undo changes")
                onClicked: { root.project.undo(); chat.applied = null; }
            }
        }
    }
    ScrollRail {
        anchors.top: transcript.top
        anchors.right: transcript.right
        anchors.bottom: transcript.bottom
        flickable: transcript
    }

    Column {
        id: composer
        width: parent.width
        anchors.bottom: parent.bottom
        spacing: LithicTokens.space.s2
        Segmented {
            visible: !!chat.proposal
            width: parent.width
            accessibleName: I18n.tr("Compare the proposed card")
            model: [I18n.tr("Original"), I18n.tr("Preview")]
            Binding on currentIndex { value: root.original ? 0 : 1 }
            onActivated: index => root.original = index === 0
        }
        Copy {
            typeRole: "caption"
            width: parent.width
            text: chat.proposal && chat.baseline !== root.project.data ? I18n.tr("The design changed. Discard these edits and ask again.")
                : chat.proposal && preview.hidesCode ? I18n.tr("Custom QML is hidden in this preview. It stays in your project.")
                : chat.proposal ? I18n.tr("Apply these edits to the open card as one undoable change.")
                : !chat.projectId ? I18n.tr("Open a design to start a conversation.")
                : chat.scope === "selection" && !root.project?.selected?.length ? I18n.tr("Select layers in Design to edit them here.")
                : draft.length > 4000 ? I18n.tr("Shorten your request to 4,000 characters.")
                : I18n.tr("Your model receives this chat and layout settings. Artwork and saved text stay local.")
        }
        Row {
            visible: !!chat.proposal
            spacing: LithicTokens.space.s2
            Plaque {
                kind: "gold"
                text: I18n.tr("Apply edits")
                enabled: chat.baseline === root.project.data && !root.project.busy
                glyph: "check"
                onClicked: chat.apply()
            }
            Plaque {
                kind: "quiet"
                text: I18n.tr("Discard")
                onClicked: { chat.proposal = null; chat.retry = ""; }
            }
        }
        CutRect {
            width: parent.width
            visible: !chat.proposal
            height: Math.max(submit.height, Math.min(root.height * .17, draft.contentHeight)) + 2 * LithicTokens.space.s2
            part: "field"
            fill: Lithic.field
            strokeColor: draft.length > 4000 ? Lithic.jasper : draft.activeFocus ? Lithic.sel : Lithic.edge
            strokeWidth: Lithic.style.size.hairline
            Flickable {
                id: input
                anchors.fill: parent
                anchors.margins: LithicTokens.space.s2
                anchors.rightMargin: submit.width + 2 * LithicTokens.space.s2
                clip: true
                contentHeight: draft.contentHeight
                boundsBehavior: Flickable.StopAtBounds
                Label {
                    visible: draft.length === 0
                    width: input.width
                    text: I18n.tr("Ask Ryoni…")
                    inkRole: "fg3"
                    typeRole: "body"
                }
                TextEdit {
                    id: draft
                    width: input.width
                    height: Math.max(input.height, contentHeight)
                    wrapMode: TextEdit.Wrap
                    textFormat: TextEdit.PlainText
                    selectByMouse: true
                    activeFocusOnTab: true
                    color: Lithic.fg
                    selectionColor: Lithic.sel
                    selectedTextColor: Lithic.onSel
                    font.family: Lithic.type.body.family
                    font.pixelSize: Lithic.type.body.pixelSize
                    Accessible.name: I18n.tr("Message Ryoni")
                    Accessible.role: Accessible.EditableText
                    onCursorRectangleChanged: {
                        const r = cursorRectangle;
                        if (r.y < input.contentY)
                            input.contentY = r.y;
                        else if (r.y + r.height > input.contentY + input.height)
                            input.contentY = r.y + r.height - input.height;
                    }
                    Keys.onPressed: event => {
                        if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && !(event.modifiers & Qt.ShiftModifier)) {
                            event.accepted = true;
                            root.send();
                        }
                    }
                }
            }
            IconPlaque {
                id: submit
                anchors.right: parent.right
                anchors.rightMargin: LithicTokens.space.s2
                anchors.verticalCenter: parent.verticalCenter
                kind: chat.busy ? "line" : "gold"
                glyph: chat.busy ? "stop" : "arrow_upward"
                enabled: chat.busy || (chat.ready && !!draft.text.trim() && draft.length <= 4000)
                accessibleName: chat.busy ? I18n.tr("Stop reply") : I18n.tr("Send message")
                onClicked: chat.busy ? chat.stop() : root.send()
                Tooltip { anchorItem: submit; text: submit.accessibleName }
            }
        }
    }
}
