pragma ComponentBehavior: Bound

import QtCore
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"
import "../../components/about"

// Received cards never enter the project editor. Only a separately shared
// project can become editable, after the backend has rebuilt it as data.
Item {
    id: root

    required property var hub
    property var project: null
    signal artworkRequested()
    signal projectImported(string id)
    property string job: ""
    property string statusText: ""
    property bool failed: false
    readonly property bool binderOpen: binder.item?.opened ?? false
    readonly property bool available: root.visible && !root.binderOpen && !binder.item?.job
        && !projectFile.showing && !saveFolder.showing && !root.job
    readonly property bool canSave: !!root.project?.data && !!root.project.projectId && !root.project.busy
    readonly property bool wide: width >= 860 && height >= 500
    readonly property bool compact: height < 650
    readonly property real gap: root.compact ? LithicTokens.space.s4 : LithicTokens.space.s5

    function showBinder(action) {
        binder.active = true;
        binder.item.open(action);
    }
    function openBinder() { root.showBinder(""); }
    function openCard() { root.showBinder("file"); }
    function pasteCard() { root.showBinder("paste"); }
    function saveProject() {
        if (!root.available)
            return;
        if (!root.canSave) {
            root.finish(root.project?.busy ? I18n.tr("Wait for the project to finish loading, then save a copy.")
                : I18n.tr("Open a project in Design to save an editable copy."), true);
            return;
        }
        saveFolder.open();
    }

    Loader {
        id: binder
        active: false
        parent: root.hub.overlayItem
        anchors.fill: parent
        sourceComponent: Binder { hub: root.hub }
    }
    Shortcut {
        sequences: [StandardKey.Paste]
        enabled: root.available
        onActivated: root.pasteCard()
    }
    Shortcut {
        sequences: [StandardKey.Open]
        enabled: root.available
        onActivated: root.openCard()
    }

    function finish(message, failed) {
        root.job = "";
        root.failed = failed;
        root.statusText = message;
        if (root.visible)
            Qt.callLater(() => page.contentY = Math.max(0, page.contentHeight - page.height));
        else
            root.hub.say(message, "", null);
    }
    function transfer(path, exporting) {
        if (root.job || exporting && !root.canSave)
            return;
        const id = root.project?.projectId;
        root.statusText = "";
        root.job = exporting ? "export-project" : "import-project";
        const run = ok => {
            if (!ok || exporting && root.project?.projectId !== id) {
                root.finish(I18n.tr("Save the current project before making a copy."), true);
                return;
            }
            const args = ["ryoku-hub", "studio", root.job];
            if (exporting)
                args.push(id);
            args.push(path);
            Changes.run(args, (ok, out, err) => {
                let result = null;
                try { result = JSON.parse(out); } catch (e) {}
                if (!ok || !result || (exporting ? result.path !== path : !/^[0-9a-f]{12}$/.test(result.id || ""))) {
                    root.finish(result?.error || String(err || "").trim() || I18n.tr("The project could not be transferred."), true);
                    return;
                }
                if (exporting) {
                    root.finish(I18n.tr("Editable copy saved to %1").arg(path), false);
                } else {
                    root.job = "";
                    root.projectImported(result.id);
                }
            }, { timeout: 120000 });
        };
        if (exporting)
            root.project.flush(run);
        else
            run(true);
    }
    FolderChooser {
        id: projectFile
        title: I18n.tr("Open a .ryokuproject file")
        overlayParent: root.hub.overlayItem
        chooseFiles: true
        currentFolder: StandardPaths.writableLocation(StandardPaths.DownloadLocation)
        onAccepted: root.transfer(projectFile.localPath(projectFile.selectedFile), false)
    }
    FolderChooser {
        id: saveFolder
        title: I18n.tr("Where should the editable copy go?")
        overlayParent: root.hub.overlayItem
        currentFolder: StandardPaths.writableLocation(StandardPaths.DocumentsLocation)
        onAccepted: {
            const name = (root.project?.data?.name || "Ryoku").replace(/[/\\]/g, "-").replace(/^\.+/, "");
            const stamp = Qt.formatDateTime(new Date(), "yyyyMMdd-HHmmss");
            root.transfer(saveFolder.localPath(saveFolder.selectedFolder) + "/" + name + "-" + stamp + ".ryokuproject", true);
        }
    }

    component Choice: Plaque {
        small: root.compact
        onActiveFocusChanged: {
            if (!activeFocus)
                return;
            const y = mapToItem(page.contentItem, 0, 0).y;
            if (y < page.contentY)
                page.contentY = Math.max(0, y - LithicTokens.space.s2);
            else if (y + height > page.contentY + page.height)
                page.contentY = Math.min(page.contentHeight - page.height, y + height - page.height + LithicTokens.space.s2);
        }
    }
    component Copy: Label {
        width: parent.width
        typeRole: "body"
        inkRole: "fg2"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    component Section: Slab {
        id: block
        inset: root.compact ? LithicTokens.space.s3 : Lithic.style.size.slabInset
        required property string title
        required property string glyph
        required property string detail
        default property alias buttons: actions.data
        width: parent.width
        Column {
            width: parent.width
            spacing: root.compact ? LithicTokens.space.s2 : LithicTokens.space.s3
            Row {
                width: parent.width
                spacing: LithicTokens.space.s2
                Glyph { id: symbol; name: block.glyph; ink: Lithic.sel; size: 24; anchors.verticalCenter: parent.verticalCenter }
                Label {
                    width: parent.width - symbol.width - parent.spacing
                    text: block.title
                    typeRole: "title"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
            Copy { text: block.detail }
            Flow {
                id: actions
                width: parent.width
                spacing: LithicTokens.space.s2
            }
        }
    }

    // Keep the interactive sample outside the scrolling column so dragging a
    // card and scrolling through the import options never compete.
    Row {
        id: columns
        anchors.centerIn: parent
        width: Math.min(1120, Math.max(0, root.width - 2 * root.gap))
        height: Math.max(0, root.height - 2 * root.gap)
        spacing: root.gap
        Column {
            id: sample
            visible: root.wide
            width: visible ? Math.min(parent.width * .37, (parent.height - 60) * 630 / 880) : 0
            anchors.verticalCenter: parent.verticalCenter
            spacing: LithicTokens.space.s3
            Loader {
                id: preview
                width: parent.width
                height: width * 880 / 630
                active: sample.visible && !root.binderOpen
                source: active ? Qt.resolvedUrl("../../components/about/scenes/SceneView.qml") : ""
                onLoaded: {
                    item.settings = { preset: "pond" };
                    item.reducedMotion = Qt.binding(() => Lithic.reduceMotion);
                    item.playing = Qt.binding(() => !Lithic.reduceMotion && hover.hovered);
                    item.interactive = true;
                }
                HoverHandler { id: hover }
            }
            Copy {
                text: preview.item?.fallback ? I18n.tr("Crane Pool · Sample") : I18n.tr("Crane Pool · Drag to explore")
                typeRole: "detail"
                horizontalAlignment: Text.AlignHCenter
            }
        }
        Flickable {
            id: page
            width: parent.width - (sample.visible ? sample.width + parent.spacing : 0)
            height: parent.height
            contentWidth: width
            contentHeight: options.height
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            Column {
                id: options
                width: page.width
                y: Math.max(0, (page.height - height) / 2)
                spacing: root.compact ? LithicTokens.space.s3 : LithicTokens.space.s4
                Section {
                    title: I18n.tr("Play a card")
                    glyph: "collections_bookmark"
                    detail: I18n.tr("Paste a card image to play it in Binder. For custom artwork, open the original PNG or GIF. Older .ryokucard files still work.")
                    Choice {
                        text: I18n.tr("Paste a card")
                        glyph: "content_paste"
                        kind: "gold"
                        enabled: root.available
                        onClicked: root.pasteCard()
                    }
                    Choice {
                        text: I18n.tr("Open a card")
                        glyph: "file_open"
                        kind: "line"
                        enabled: root.available
                        onClicked: root.openCard()
                    }
                    Choice {
                        text: I18n.tr("Binder")
                        glyph: "collections_bookmark"
                        kind: "quiet"
                        enabled: root.available
                        onClicked: root.openBinder()
                    }
                }
                Section {
                    title: I18n.tr("Editable projects")
                    glyph: "layers"
                    detail: I18n.tr("Open a .ryokuproject as a new design. Copies include images, motion and hidden layers up to 32 MB. Projects with QML stay local.")
                    Choice {
                        text: I18n.tr("Open project")
                        glyph: "folder_open"
                        kind: "line"
                        busy: root.job === "import-project"
                        enabled: root.available && !root.project?.busy
                        onClicked: projectFile.open()
                    }
                    Choice {
                        text: I18n.tr("Save editable copy")
                        glyph: "download"
                        kind: "line"
                        busy: root.job === "export-project"
                        enabled: root.available && root.canSave
                        onClicked: root.saveProject()
                    }
                }
                Section {
                    title: I18n.tr("Your artwork")
                    glyph: "image"
                    detail: I18n.tr("Start a new canvas with a picture, GIF, SVG or Aseprite file.")
                    Choice {
                        text: I18n.tr("Add artwork")
                        glyph: "add_photo_alternate"
                        kind: "line"
                        enabled: root.available && !root.project?.busy
                        onClicked: root.artworkRequested()
                    }
                }
                Copy {
                    visible: root.statusText !== ""
                    text: root.statusText
                    ink: root.failed ? Lithic.jasper : Lithic.fg
                }
            }
        }
    }
    ScrollRail {
        flickable: page
        anchors.top: columns.top
        anchors.bottom: columns.bottom
        anchors.left: columns.right
        anchors.leftMargin: LithicTokens.space.s1
    }
}
