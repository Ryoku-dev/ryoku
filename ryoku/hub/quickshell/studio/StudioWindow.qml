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

// the studio: a rail of four places beside the one on show. Design is the canvas with what can go
// on it at the left and what is chosen at the right; the others are the card editor's tabs,
// grouped. Every section keeps its own name for `ryoku-shell studio open`
FocusScope {
    id: root

    readonly property var places: [
        { label: I18n.tr("Design"), glyph: "brush", sections: ["design", "resources"] },
        { label: I18n.tr("Your card"), glyph: "badge", sections: ["picture", "adjust", "words", "layout"] },
        { label: I18n.tr("Badge"), glyph: "military_tech", sections: ["badge"] },
        { label: I18n.tr("Share"), glyph: "share", sections: ["share", "submit"] }
    ]
    readonly property var sectionNames: ({
        picture: I18n.tr("Picture"), adjust: I18n.tr("Adjust"), words: I18n.tr("Words"), layout: I18n.tr("Layout"),
        share: I18n.tr("Share"), submit: I18n.tr("Submit")
    })
    readonly property var sections: [].concat(...root.places.map(p => p.sections))
    readonly property var place: root.placeOf(root.section)
    // the section each place was left on
    property var visited: ({})
    readonly property string asked: Quickshell.env("RYOKU_STUDIO_START") || ""
    property string section: root.known(root.asked.split("/")[0]) ? root.asked.split("/")[0] : "design"
    // the card editor is built the first time one of its sections shows
    property bool editorWanted: false
    property bool projectsStarted: false
    property string pendingPack: ""
    property var previousSelection: []
    property bool wasPlaying: false
    signal saveFailed()
    // Preview: the card alone, playing, with nothing selected
    property bool previewing: false
    property bool quitting: false
    // the left side: 0 what can be added, 1 the layers
    property int leftTab: 0

    // a section, or "section/project id"; an unknown one changes nothing
    function go(where) {
        var parts = String(where || "").split("/");
        if (root.known(parts[0]))
            root.section = parts[0];
        if (/^[0-9a-f]{12}$/.test(parts[1] || "")) {
            if (root.projectsStarted)
                projects.openProject(parts[1]);
            else
                projects.wanted = parts[1];
        }
    }
    function placeOf(name) {
        return root.places.find(p => p.sections.indexOf(name) >= 0);
    }
    function known(name) {
        return root.sections.indexOf(name) >= 0;
    }
    function cardSection(name) {
        return root.known(name) && name !== "design" && name !== "resources";
    }
    function undo() {
        if (publish.baking || projects.switching || root.previewing)
            return;
        if (root.cardSection(root.section))
            Changes.undo("");
        else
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
            Changes.flush(() => Qt.quit());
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
        else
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
        onActivated: root.undo()
    }
    Shortcut {
        sequences: [StandardKey.Redo]
        enabled: !root.cardSection(root.section) && !root.previewing && !publish.baking && !projects.switching
        onActivated: studioProject.redo()
    }
    readonly property bool editing: root.section === "design" && !root.previewing && !publish.baking && !projects.switching && !projects.visible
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
        onDestinationTriggered: index => root.section = root.visited[root.places[index].label] || root.places[index].sections[0]
        onHomeTriggered: root.section = "design"
    }

    Item {
        id: work
        x: rail.width
        width: parent.width - x
        height: parent.height

        // Design: the emblem editor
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
                        text: I18n.tr("Designs")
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
                        kind: root.previewing ? "on" : "quiet"
                        glyph: "visibility"
                        text: I18n.tr("Preview")
                        onClicked: root.togglePreview()
                    }
                    Plaque {
                        kind: "line"
                        glyph: "share"
                        text: I18n.tr("Share")
                        enabled: studioProject.projectId !== ""
                        onClicked: {
                            root.previewing = false;
                            shareOut.open();
                        }
                    }
                    WearPlaque {
                        id: wear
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
                readonly property real side: root.previewing ? 0 : Math.max(264, Math.min(330, width * 0.23))
                readonly property real gap: root.previewing ? 0 : LithicTokens.space.s3

                Pane {
                    visible: !root.previewing
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3
                    Segmented {
                        id: leftTabs
                        width: parent.width
                        model: [I18n.tr("Add"), I18n.tr("Layers")]
                        accessibleName: I18n.tr("Left side")
                        Binding on currentIndex {
                            value: root.leftTab
                        }
                        onActivated: index => root.leftTab = index
                    }
                    LibraryPanel {
                        visible: root.leftTab === 0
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
                        visible: root.leftTab === 1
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
                    width: parent.width - 2 * (columns.side + columns.gap)
                    height: parent.height

                    Editor.Canvas {
                        id: stage
                        anchors.fill: parent
                        previewing: root.previewing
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
                        visible: !root.previewing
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
                        visible: !root.previewing && text !== ""
                        anchors.top: parent.top
                        anchors.topMargin: LithicTokens.space.s2
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.min(parent.width - 2 * LithicTokens.space.s3, 520)
                        project: studioProject
                        canvas: stage
                    }
                }

                Pane {
                    visible: !root.previewing
                    x: parent.width - width
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3

                    // what is chosen, or the card's own settings while nothing is
                    PropertiesPanel {
                        anchors.fill: parent
                        visible: studioProject.selected.length > 0
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                    }
                    CardSettingsPanel {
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
            visible: root.cardSection(root.section) && root.place.sections.length > 1
            x: LithicTokens.space.s5
            y: LithicTokens.space.s4
            model: root.place.sections.map(s => root.sectionNames[s] || s)
            Binding on currentIndex {
                value: root.place.sections.indexOf(root.section)
            }
            onActivated: index => root.section = root.place.sections[index]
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
    ShareDialog {
        id: shareOut
        project: studioProject
        library: studioLibrary
        host: studioHost
        onReviewRequested: publish.start()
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
    // one after the other, as each is added to the project on disk
    // The last open project may be different from the one on Home. Flush
    // that project first, then add the picture as a single undoable layer.
    function editWornPicture(path) {
        const id = Badge.live?.id;
        if (!id || projects.switching || publish.baking)
            return;
        root.projectsStarted = true;
        projects.switchTo(id, () => {
            if (Badge.live?.id !== id || studioProject.projectId !== id)
                return;
            root.previewing = false;
            root.section = "design";
            if (!path)
                return;
            if (studioProject.data.face) {
                studioHost.say(I18n.tr("This design draws its own face. Choose the standard face before adding a picture."), "", null);
                return;
            }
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
        onSectionRequested: name => root.section = name
    }
    CanvasMenu {
        id: canvasMenu
        project: studioProject
        clipboard: clipboard
    }
}
