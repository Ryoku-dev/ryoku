import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    required property string kind
    required property Item overlayParent
    spacing: LithicTokens.space.s3

    ComponentCatalog { id: choices; kind: root.kind }
    property string detailId: ""
    function act(id, action) {
        if (action === "use") choices.use(id);
        else if (action === "install" || action === "update") choices.install(id, action);
    }

    Label {
        width: parent.width
        text: root.kind === "dock" ? I18n.tr("Docks from subshells") : I18n.tr("Launchers from subshells")
        typeRole: "title"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        text: I18n.tr("Install a package to get its designs, then choose a component independently. Your other desktop choices stay as they are.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    ShellGallery {
        width: parent.width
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
