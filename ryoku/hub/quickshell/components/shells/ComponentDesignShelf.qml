import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// one kind's parts from every subshell, chosen on their own; Ryoku's own is used until one is
Column {
    id: root
    required property string kind
    required property Item overlayParent
    // a page with several shelves passes one ShellCatalog so the catalogue is read once
    property var packages: null
    // a page whose section already names the kind leaves the heading out
    property bool headed: true
    readonly property alias catalog: choices
    spacing: LithicTokens.space.s3

    ComponentCatalog { id: choices; kind: root.kind; shared: root.packages; visible: false }
    property string detailId: ""
    function act(id, action) {
        if (action === "use") choices.use(id);
        else if (action === "install" || action === "update") choices.install(id, action);
        else if (action === "remove") choices.remove(id);
    }

    // a page kept hidden and shown again reads what the store offers now
    property bool created: false
    Component.onCompleted: root.created = true
    onVisibleChanged: if (root.visible && root.created) choices.refresh()

    Label {
        width: parent.width
        visible: root.headed && choices.title !== ""
        text: choices.galleryName
        typeRole: "title"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        text: !choices.bind ? I18n.tr("Install one to add just that part, not the whole subshell. Nothing else on your desktop changes.")
            : I18n.tr("Install one to get just that part, not the whole subshell, then choose it on its own. Your other desktop choices stay as they are.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    // what is in use, and the way back to Ryoku's own
    Row {
        width: parent.width
        visible: !!choices.bind
        spacing: LithicTokens.space.s3
        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - (builtin.visible ? builtin.width + LithicTokens.space.s3 : 0))
            text: choices.activeCard ? I18n.tr("In use: %1 from %2").arg(choices.activeCard.name).arg(choices.activeCard.summary)
                : I18n.tr("In use: Ryoku's own")
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: builtin
            anchors.verticalCenter: parent.verticalCenter
            visible: opacity > 0
            opacity: choices.active !== "" ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            kind: "quiet"
            small: true
            glyph: "undo"
            text: I18n.tr("Use Ryoku's own")
            onClicked: choices.useBuiltin()
        }
    }

    Label {
        width: parent.width
        visible: choices.cards.length === 0 && !choices.loading && choices.catalogError === ""
        text: I18n.tr("No subshell offers one yet. New ones show here as RyoStore adds them.")
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    ShellGallery {
        width: parent.width
        visible: choices.cards.length > 0 || choices.catalogError !== ""
        catalog: choices
        onAct: (itemId, action) => root.act(itemId, action)
        onDetailRequested: itemId => { root.detailId = itemId; details.open(); }
    }
    ShellDetailDialog {
        id: details
        parent: root.overlayParent
        card: choices.card(root.detailId)
        catalog: choices
        onAct: (itemId, action) => root.act(itemId, action)
    }
}
