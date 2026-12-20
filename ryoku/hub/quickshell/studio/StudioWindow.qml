pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/about"
import "editor" as Editor
import "panels"

// Every section also has a stable address for ryoku-shell studio open.
FocusScope {
    id: root

    readonly property bool classic: Quickshell.env("RYOKU_STUDIO_CLASSIC") === "1"
    readonly property var places: [
        { label: I18n.tr("Create"), glyph: "add", sections: ["create"] },
        { label: I18n.tr("Design"), glyph: "brush", sections: ["design", "resources"] },
        { label: I18n.tr("Assistant"), glyph: "auto_awesome", sections: ["assistant"] },
        { label: I18n.tr("Your card"), glyph: "badge", sections: ["current", "picture", "adjust", "words", "layout"] },
        { label: I18n.tr("Badge"), glyph: "military_tech", sections: ["badge"] },
        { label: I18n.tr("Import"), glyph: "file_open", sections: ["import"] },
        { label: I18n.tr("Share"), glyph: "share", sections: ["share", "submit"] }
    ]
    readonly property var sectionNames: ({
        current: I18n.tr("Current"), picture: I18n.tr("Classic picture"), adjust: I18n.tr("Adjust"), words: I18n.tr("Words"), layout: I18n.tr("Layout"),
        share: I18n.tr("Share"), submit: I18n.tr("Submit")
    })
    readonly property var sections: [].concat(...root.places.map(p => p.sections))
    readonly property var place: root.placeOf(root.section)
    // the section each place was left on
    property var visited: ({})
    readonly property string asked: Quickshell.env("RYOKU_STUDIO_START") || ""
    property string section: root.classic ? "picture" : root.known(root.asked.split("/")[0]) ? root.asked.split("/")[0] : "create"
    // the card editor is built the first time one of its sections shows
    property bool editorWanted: false
    property bool projectsStarted: false
    property bool creating: false
    property string pendingPack: ""
    property var previousSelection: []
    property bool wasPlaying: false
    signal saveFailed()
    // Preview: the card alone, playing, with nothing selected
    property bool previewing: false
    property bool quitting: false
    // Short displays share one side panel across Add, Layers and Edit.
    property int leftTab: 0
    property bool inspecting: false

    // a section, or "section/project id"; an unknown one changes nothing
    function go(where) {
        var parts = String(where || "").split("/");
        if (!root.known(parts[0]) || (root.classic && !root.cardSection(parts[0])))
            return;
        if (!root.classic && /^[0-9a-f]{12}$/.test(parts[1] || "")) {
            if (root.projectsStarted)
                projects.openProject(parts[1]);
            else
                projects.wanted = parts[1];
        }
        root.section = parts[0];
    }
    // The native host owns profile edits only. Keep project navigation
    // in the editor that owns the draft and its unsaved changes.
    function navigate(name) {
        if (root.classic && !["picture", "adjust", "words", "layout", "badge"].includes(name))
            Quickshell.execDetached(["ryoku-shell", "studio", "open", name]);
        else
            root.section = name;
    }
    function placeOf(name) {
        return root.places.find(p => p.sections.indexOf(name) >= 0);
    }
    function known(name) {
        return root.sections.indexOf(name) >= 0;
    }
    function cardSection(name) {
        return ["picture", "adjust", "words", "layout", "badge", "share", "submit"].includes(name);
    }
    function undo() {
        if (publish.baking || projects.switching || root.previewing)
            return;
        if (root.cardSection(root.section))
            Changes.undo("");
        else if (root.editsProject && !root.creating)
            studioProject.undo();
    }
    // the design and every card change are on disk before the process goes
    function requestQuit() {
        if (root.quitting)
            return;
        root.quitting = true;
        root.forceActiveFocus();
        studioProject.flush(function (ok) {
            if (!ok) {
                root.quitting = false;
                root.section = "design";
                root.saveFailed();
                return;
            }
            movie.finish(() => music.finish(() => Changes.flush(() => Qt.quit())));
        });
    }
    function togglePreview() {
        root.previewing = !root.previewing;
    }
    onPreviewingChanged: {
        if (root.previewing) {
            root.previousSelection = studioProject.selected;
            root.wasPlaying = stage.playing;
            studioProject.select([]);
            stage.playing = true;
        } else {
            studioProject.select(root.previousSelection);
            stage.playing = root.wasPlaying;
            if (root.section === "design")
                stage.forceActiveFocus();
        }
    }
    function publishToFriends(pack) {
        root.pendingPack = pack;
        root.section = "submit";
        root.deliverPack();
    }
    function deliverPack() {
        if (root.pendingPack && editorLoader.item && root.section === "submit") {
            editorLoader.item.editor.submitDesign(root.pendingPack);
            root.pendingPack = "";
        }
    }
    function enterSection() {
        root.previewing = false;
        if (root.section !== "resources")
            root.visited[root.placeOf(root.section).label] = root.section;
        if (root.cardSection(root.section))
            root.editorWanted = true;
        else if (root.editsProject && !root.creating)
            root.startProjects();
    }
    function startProjects() {
        if (root.projectsStarted)
            return;
        root.projectsStarted = true;
        projects.start();
    }
    onSectionChanged: if (root.completed) root.enterSection()
    property bool completed: false
    Component.onCompleted: {
        root.completed = true;
        root.go(root.asked);
        root.enterSection();
    }

    Editor.Project {
        id: studioProject
    }
    Editor.Library {
        id: studioLibrary
    }
    Editor.Clipboard {
        id: clipboard
        project: studioProject
        plane: stage.focusPlane
    }

    Shortcut {
        sequences: [StandardKey.Undo]
        enabled: !music.visible && !movie.visible
        onActivated: root.undo()
    }
    Shortcut {
        sequences: [StandardKey.Redo]
        enabled: root.editsProject && !root.previewing && !publish.baking && !projects.switching && !music.visible && !movie.visible
        onActivated: studioProject.redo()
    }
    readonly property bool editsProject: ["design", "resources", "assistant"].includes(root.section)
    readonly property bool editing: root.section === "design" && !studioProject.video && !root.previewing && !publish.baking && !projects.switching && !projects.visible && !music.visible && !movie.visible
    Shortcut {
        sequences: [StandardKey.Copy]
        enabled: root.editing
        onActivated: clipboard.copy()
    }
    Shortcut {
        sequences: [StandardKey.Cut]
        enabled: root.editing
        onActivated: clipboard.cut()
    }
    Shortcut {
        sequences: [StandardKey.Paste]
        enabled: root.editing
        onActivated: clipboard.paste()
    }
    Shortcut {
        sequence: "I"
        enabled: root.editing && stage.activeFocus
        onActivated: pictures.open()
    }
    Shortcut {
        sequence: "Escape"
        enabled: root.previewing
        onActivated: root.previewing = false
    }

    Rail {
        id: rail
        height: parent.height
        width: rail.railWidth
        sizeClass: "expanded"
        showNew: false
        footIndex: rail.destinations.length
        overlayParent: studioHost
        destinations: root.places.map(p => ({ label: p.label, glyph: p.glyph }))
        brandMark: Component {
            RyokuMark {
                ink: Lithic.onSel
                accent: Lithic.jasper
            }
        }
        Binding on currentIndex {
            value: root.places.indexOf(root.place)
        }
        onDestinationTriggered: index => {
            const place = root.places[index];
            if (place.sections[0] === "share" && studioProject.video && (root.editsProject || wear.worn)) {
                root.previewing = false;
                shareOut.open();
                return;
            }
            root.navigate(place.sections[0] === "current" ? "current" : root.visited[place.label] || place.sections[0]);
        }
        onHomeTriggered: root.navigate("create")
    }

    Item {
        id: work
        x: rail.width
        width: parent.width - x
        height: parent.height

        StudioCreate {
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
            visible: root.section === "create"
            projects: projects
            library: studioLibrary
            onBuild: (key, name, play) => root.make(key, name, play, "")
            onChoosePicture: cover.open()
            onOpenProjects: {
                root.section = "design";
                projects.open();
            }
            onImportRequested: root.navigate("import")
        }
        StudioImport {
            id: importPanel
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s4
            visible: root.section === "import"
            hub: studioHost
            project: studioProject
            onArtworkRequested: {
                if (studioProject.projectId) {
                    root.section = "design";
                    pictures.open();
                } else
                    cover.open();
            }
            onProjectImported: id => root.openDesign(id, true)
        }
        Item {
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
            visible: root.section === "assistant"
            StudioPreview {
                width: parent.width - assistant.width - LithicTokens.space.s5
                height: parent.height
                project: assistant.previewProject || studioProject
                library: studioLibrary
            }
            StudioAssistant {
                id: assistant
                anchors.right: parent.right
                width: Math.min(parent.width * .56, 580)
                height: parent.height
                project: studioProject
                library: studioLibrary
                canvas: stage
                overlayParent: studioHost
                active: visible
            }
        }
        StudioCurrent {
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
            anchors.topMargin: cardTabs.y + cardTabs.height + LithicTokens.space.s4
            visible: root.section === "current"
            onEditRequested: { if (Badge.live) root.editWornPicture(""); else root.section = "picture"; }
            onSectionRequested: name => root.navigate(name)
            onShareRequested: {
                if (Badge.live)
                    projects.switchTo(Badge.live.id, () => {
                        root.projectsStarted = true;
                        shareOut.open();
                    });
                else
                    root.section = "share";
            }
        }

        // Design keeps the same editing session when the assistant is open.
        Item {
            id: design
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s4
            visible: root.section === "design"
            enabled: !projects.switching && !publish.baking

            Item {
                id: topBar
                width: parent.width
                height: Lithic.style.size.plaqueHeight

                Row {
                    id: projectTools
                    spacing: LithicTokens.space.s2
                    anchors.verticalCenter: parent.verticalCenter

                    TextField {
                        id: nameField
                        width: Math.max(80, Math.min(260, outputTools.x - projectList.width - undoButton.width - redoButton.width - 4 * projectTools.spacing))
                        anchors.verticalCenter: parent.verticalCenter
                        text: studioProject.data ? studioProject.data.name : ""
                        maximumLength: 24
                        enabled: studioProject.projectId !== "" && !root.previewing
                        Accessible.name: I18n.tr("Design name")
                        onEditingFinished: {
                            var n = text.trim();
                            if (n !== "" && studioProject.data && n !== studioProject.data.name)
                                studioProject.setName(n);
                            // typing dropped the binding; the name shown is the project's again
                            text = Qt.binding(() => studioProject.data ? studioProject.data.name : "");
                        }
                    }
                    Plaque {
                        id: projectList
                        kind: "quiet"
                        glyph: "folder_open"
                        accessibleName: I18n.tr("Designs")
                        text: topBar.width < 820 ? "" : accessibleName
                        onClicked: {
                            root.previewing = false;
                            projects.open();
                        }
                    }
                    IconPlaque {
                        id: undoButton
                        kind: "quiet"
                        glyph: "undo"
                        accessibleName: I18n.tr("Undo")
                        enabled: !root.previewing && studioProject.canUndo
                        onClicked: studioProject.undo()
                    }
                    IconPlaque {
                        id: redoButton
                        kind: "quiet"
                        glyph: "redo"
                        accessibleName: I18n.tr("Redo")
                        enabled: !root.previewing && studioProject.canRedo
                        onClicked: studioProject.redo()
                    }
                }

                Row {
                    id: outputTools
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: LithicTokens.space.s2

                    Plaque {
                        kind: studioProject.video ? "on" : "quiet"
                        glyph: "movie"
                        accessibleName: I18n.tr("Video")
                        text: topBar.width < 940 ? "" : accessibleName
                        enabled: studioProject.projectId !== "" && !projects.switching
                        onClicked: {
                            root.previewing = false;
                            movie.open();
                        }
                    }
                    Plaque {
                        visible: !studioProject.video
                        kind: "quiet"
                        glyph: "music_note"
                        accessibleName: I18n.tr("Music")
                        text: topBar.width < 960 ? "" : accessibleName
                        enabled: studioProject.projectId !== "" && !projects.switching
                        onClicked: {
                            root.previewing = false;
                            music.open();
                        }
                    }
                    Plaque {
                        kind: root.previewing ? "on" : "quiet"
                        glyph: "visibility"
                        accessibleName: I18n.tr("Preview")
                        text: topBar.width < 820 ? "" : accessibleName
                        onClicked: root.togglePreview()
                    }
                    Plaque {
                        kind: "line"
                        glyph: "share"
                        accessibleName: I18n.tr("Share")
                        text: topBar.width < 680 ? "" : accessibleName
                        enabled: studioProject.projectId !== ""
                        onClicked: {
                            root.previewing = false;
                            shareOut.open();
                        }
                    }
                    WearPlaque {
                        id: wear
                        accessibleName: worn ? I18n.tr("On your card") : I18n.tr("Use on my card")
                        text: topBar.width < 615 ? "" : accessibleName
                        project: studioProject
                        host: studioHost
                    }
                }
            }

            Item {
                id: columns
                anchors.top: topBar.bottom
                anchors.topMargin: LithicTokens.space.s3
                anchors.bottom: parent.bottom
                width: parent.width
                readonly property bool compact: width < 1050 || !!studioProject.video
                readonly property bool inspect: compact && root.inspecting
                readonly property real side: root.previewing ? 0 : compact ? Math.min(322, width * .39) : Math.max(276, Math.min(330, width * 0.23))
                Connections {
                    target: studioProject
                    function onSelectedChanged() {
                        if (columns.compact && studioProject.selected.length && !root.previewing)
                            root.inspecting = true;
                    }
                }
                readonly property real gap: root.previewing ? 0 : LithicTokens.space.s3

                Pane {
                    visible: !root.previewing && !!studioProject.video
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3
                    Loader {
                        active: !!studioProject.video
                        anchors.fill: parent
                        sourceComponent: VideoPanel {
                            project: studioProject
                            overlayParent: studioHost
                            onEditRequested: movie.open()
                        }
                    }
                }
                Pane {
                    visible: !root.previewing && !studioProject.video
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3
                    Segmented {
                        id: leftTabs
                        width: parent.width
                        model: [I18n.tr("Add"), I18n.tr("Layers")].concat(columns.compact ? [I18n.tr("Edit")] : [])
                        accessibleName: I18n.tr("Left side")
                        Binding on currentIndex {
                            value: columns.inspect ? 2 : root.leftTab
                        }
                        onActivated: index => {
                            root.inspecting = index === 2;
                            if (!root.inspecting)
                                root.leftTab = index;
                        }
                    }
                    Item {
                        id: compactInspector
                        visible: columns.inspect
                        anchors.fill: parent
                        anchors.topMargin: leftTabs.height + LithicTokens.space.s3
                    }
                    LibraryPanel {
                        visible: !columns.inspect && root.leftTab === 0
                        anchors.fill: parent
                        anchors.topMargin: leftTabs.height + LithicTokens.space.s3
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                        onPictureRequested: pictures.open()
                        onResourcesRequested: root.section = "resources"
                    }
                    LayersPanel {
                        visible: !columns.inspect && root.leftTab === 1
                        anchors.fill: parent
                        anchors.topMargin: leftTabs.height + LithicTokens.space.s3
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                    }
                }

                Pane {
                    kind: "work"
                    x: columns.side + columns.gap
                    width: parent.width - (columns.compact ? 1 : 2) * (columns.side + columns.gap)
                    height: parent.height

                    Editor.Canvas {
                        id: stage
                        anchors.fill: parent
                        previewing: root.previewing || !!studioProject.video
                        project: studioProject
                        library: studioLibrary
                        footRoom: root.previewing ? 0 : tools.height + LithicTokens.space.s3
                        onMenuRequested: at => {
                            var p = stage.mapToItem(studioHost, at.x, at.y);
                            canvasMenu.popup(p.x, p.y);
                        }
                        onFilesDropped: (files, at) => root.takeFiles(files, stage.spotFor(at))
                    }
                    ToolBar {
                        id: tools
                        visible: !root.previewing && !studioProject.video
                        anchors.horizontalCenter: parent.horizontalCenter
                        anchors.bottom: parent.bottom
                        anchors.bottomMargin: LithicTokens.space.s3
                        room: parent.width - 2 * LithicTokens.space.s2
                        canvas: stage
                        project: studioProject
                        overlayParent: studioHost
                        onPictureRequested: pictures.open()
                    }
                    CanvasNotice {
                        visible: !root.previewing && !studioProject.video && text !== ""
                        anchors.top: parent.top
                        anchors.topMargin: LithicTokens.space.s2
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.min(parent.width - 2 * LithicTokens.space.s3, 520)
                        project: studioProject
                        canvas: stage
                    }
                }

                Pane {
                    visible: !root.previewing && !columns.compact
                    x: parent.width - width
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3

                    Item {
                        id: inspector
                        anchors.fill: parent
                    }
                    // Keep one set of controls and selection state across a resize.
                    PropertiesPanel {
                        parent: columns.compact ? compactInspector : inspector
                        anchors.fill: parent
                        visible: studioProject.selected.length > 0
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                    }
                    CardSettingsPanel {
                        parent: columns.compact ? compactInspector : inspector
                        canvas: stage
                        anchors.fill: parent
                        visible: studioProject.selected.length === 0
                        project: studioProject
                        overlayParent: studioHost
                        onQmlRequested: programs.open()
                    }
                }
            }
        }

        // Resources: designs from other sites, pasted into the one being drawn
        Pane {
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s4
            visible: root.section === "resources"
            inset: LithicTokens.space.s4
            Plaque {
                id: backToDesign
                small: true
                kind: "quiet"
                glyph: "arrow_back"
                text: I18n.tr("Back to the design")
                onClicked: root.section = "design"
            }
            ResourcesPanel {
                anchors.fill: parent
                anchors.topMargin: backToDesign.height + LithicTokens.space.s3
                project: studioProject
                library: studioLibrary
                canvas: stage
                overlayParent: studioHost
                onDesignRequested: root.section = "design"
            }
        }

        // the card editor's tabs, hosted: its body fills this item and follows the rail
        Tabs {
            id: cardTabs
            visible: root.section === "current" || (root.cardSection(root.section) && root.place.sections.length > 1)
            x: LithicTokens.space.s5
            y: LithicTokens.space.s4
            model: root.place.sections.map(s => root.sectionNames[s] || s)
            Binding on currentIndex {
                value: root.place.sections.indexOf(root.section)
            }
            onActivated: index => root.navigate(root.place.sections[index])
        }
        Loader {
            id: editorLoader
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
            anchors.topMargin: cardTabs.visible ? cardTabs.y + cardTabs.height + LithicTokens.space.s4 : LithicTokens.space.s5
            active: root.editorWanted
            visible: root.cardSection(root.section)
            onLoaded: root.deliverPack()
            sourceComponent: Component {
                Item {
                    property alias editor: hostedEditor
                    CardEditor {
                        id: hostedEditor
                        hosted: true
                        hostActive: editorLoader.visible
                        hub: studioHost
                        onImportRequested: root.navigate("import")
                        onAddPictureToDesign: path => root.editWornPicture(path)
                        onTakeOffDesign: {
                            const id = Badge.live?.id;
                            if (id)
                                wear.put("", () => studioHost.say(I18n.tr("Design removed from your card."), I18n.tr("Undo"), () => wear.put(id, () => {})));
                        }
                        // the editor moves on by itself too (a new picture opens Adjust)
                        onTabChanged: if (root.cardSection(root.section) && hostedEditor.tab !== root.section) root.section = hostedEditor.tab
                        Binding on tab {
                            value: root.section
                            when: root.cardSection(root.section)
                            restoreMode: Binding.RestoreNone
                        }
                    }
                }
            }
        }
    }

    ProjectsPanel {
        id: projects
        onErrorChanged: if (error) {
            root.creating = false;
            if (!projects.visible && root.section !== "create")
                studioHost.say(error, "", null);
        }
        project: studioProject
        canvas: stage
        host: studioHost
    }
    PublishPanel {
        id: publish
        project: studioProject
        canvas: stage
        onPublishRequested: pack => root.publishToFriends(pack)
    }
    MusicDialog {
        id: music
        project: studioProject
        overlayParent: studioHost
        property bool returnToShare: false
        onClosed: {
            if (music.returnToShare && music.owner === music.design && !root.quitting)
                Qt.callLater(() => shareOut.open());
            music.returnToShare = false;
        }
    }
    VideoDialog {
        id: movie
        project: studioProject
        overlayParent: studioHost
        property bool returnToShare: false
        onClosed: {
            if (movie.returnToShare && movie.owner === movie.design && !root.quitting)
                Qt.callLater(() => shareOut.open());
            movie.returnToShare = false;
        }
    }
    ShareDialog {
        id: shareOut
        project: studioProject
        library: studioLibrary
        host: studioHost
        onVideoRequested: {
            movie.returnToShare = true;
            movie.open();
        }
        onMusicRequested: {
            music.returnToShare = true;
            music.open();
        }
        onReviewRequested: publish.start()
        onProjectRequested: {
            root.section = "import";
            Qt.callLater(() => importPanel.saveProject());
        }
    }
    ImageChooser {
        id: cover
        inspectImages: true
        extraFilters: ["*.svg", "*.ase", "*.aseprite"]
        overlayParent: studioHost
        title: I18n.tr("Start with a picture or GIF")
        currentFolder: "file://" + Paths.picturesDir
        onAccepted: root.make("", I18n.tr("My artwork"), true, String(cover.selectedFile))
    }
    ImageChooser {
        id: pictures
        inspectImages: true
        extraFilters: ["*.svg", "*.ase", "*.aseprite"]
        overlayParent: studioHost
        title: I18n.tr("Choose a picture or GIF for the card")
        currentFolder: "file://" + Paths.picturesDir
        onAccepted: root.takeFiles([String(pictures.selectedFile)], stage.spotFor(null))
    }
    ImageChooser {
        id: programs
        extraFilters: ["*.qml"]
        overlayParent: studioHost
        title: I18n.tr("Choose a QML file of yours")
        currentFolder: "file://" + Quickshell.env("HOME")
        onAccepted: root.takeFiles([String(programs.selectedFile)], stage.spotFor(null))
    }
    function beginEditing(play) {
        root.projectsStarted = true;
        root.creating = false;
        root.section = "design";
        root.inspecting = true;
        stage.focusPlane = "";
        stage.fit();
        stage.time = 0;
        stage.playing = play && !Lithic.reduceMotion;
        stage.forceActiveFocus();
    }
    function openDesign(id, play) {
        projects.switchTo(id, () => root.beginEditing(play));
    }
    function make(key, name, play, path) {
        if (projects.switching || projects.working || publish.baking)
            return;
        root.creating = true;
        projects.create(key ? ["--template", key] : [], () => {
            if (!key)
                studioProject.setCard({ sticker: { enabled: true, finish: "orbit", back: true, x: .5, y: .5 } });
            root.beginEditing(play);
            if (path)
                studioProject.importFile(path, null, { plane: "background" }, true);
        }, name);
    }

    function canAddPicture(project) {
        if (!project.face)
            return true;
        studioHost.say(I18n.tr("This design draws its own face. Choose the standard face before adding a picture."), "", null);
        return false;
    }

    // A second project editor could overwrite the running editor's draft.
    // Make the same locked changes as a CLI caller and let the editor reload.
    function editFromClassic(id, path) {
        const open = () => Quickshell.execDetached(["ryoku-shell", "studio", "open", "design", id]);
        if (!path) {
            open();
            return;
        }
        const fail = (out, err) => studioHost.say(studioProject.explain(I18n.tr("That file could not be added."), out, err), "", null);
        const imported = (ok, out, err) => {
            let asset = "";
            try { asset = JSON.parse(out).asset; } catch (e) {}
            if (!ok || !asset || Badge.live?.id !== id) {
                fail(out, err);
                return;
            }
            Changes.run(["ryoku-hub", "studio", "add", id, "image", "src=" + asset],
                (added, reply, error) => added ? open() : fail(reply, error));
        };
        Changes.run(["ryoku-hub", "studio", "load", id], (ok, out, err) => {
            let project = null;
            try { project = JSON.parse(out); } catch (e) {}
            if (!ok || !project)
                fail(out, err);
            else if (Badge.live?.id === id && root.canAddPicture(project))
                Changes.run(["ryoku-hub", "studio", "import", id, path], imported, { timeout: 120000 });
        });
    }

    // The last open project may be different from the one on Home. Flush
    // that project first, then add the picture as a single undoable layer.
    function editWornPicture(path) {
        const id = Badge.live?.id;
        if (!id || projects.switching || publish.baking)
            return;
        if (root.classic) {
            root.editFromClassic(id, path);
            return;
        }
        root.projectsStarted = true;
        projects.switchTo(id, () => {
            if (Badge.live?.id !== id || studioProject.projectId !== id)
                return;
            root.beginEditing(!path);
            if (path && root.canAddPicture(studioProject.data))
                studioProject.importFile(path);
        });
    }
    function takeFiles(files, spot) {
        if (files.length > 0)
            studioProject.importFile(files[0], answer => { if (answer) root.takeFiles(files.slice(1), spot); }, spot);
    }

    StudioHost {
        id: studioHost
        anchors.fill: parent
        sections: root.sections
        onSectionRequested: name => root.navigate(name)
    }
    CanvasMenu {
        id: canvasMenu
        project: studioProject
        clipboard: clipboard
    }
}
