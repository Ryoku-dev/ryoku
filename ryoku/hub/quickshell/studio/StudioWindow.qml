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
import "editor/Studio.js" as Studio
import "panels/PlaneNames.js" as PlaneNames

// the studio: a rail of sections beside the one on show. Design is the emblem editor (library,
// the card being drawn, its layers and their properties), Resources brings designs in from
// other sites; the others are the card editor's tabs
FocusScope {
    id: root

    readonly property var sections: ["design", "resources", "picture", "adjust", "words", "layout", "badge", "submit", "share"]
    // the sections that work on the design itself; every other one is a card editor tab
    readonly property var designSections: ["design", "resources"]
    property string section: root.known(Quickshell.env("RYOKU_STUDIO_START")) ? Quickshell.env("RYOKU_STUDIO_START") : "design"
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

    function known(name) {
        return root.sections.indexOf(name) >= 0;
    }
    function cardSection(name) {
        return root.known(name) && root.designSections.indexOf(name) < 0;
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
        if (root.cardSection(root.section))
            root.editorWanted = true;
        else if (!root.projectsStarted) {
            root.projectsStarted = true;
            projects.start();
        }
    }
    onSectionChanged: if (root.completed) root.enterSection()
    property bool completed: false
    Component.onCompleted: {
        root.completed = true;
        root.enterSection();
    }

    Editor.Project {
        id: studioProject
    }
    Editor.Library {
        id: studioLibrary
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
        destinations: [
            { label: I18n.tr("Design"), glyph: "brush" },
            { label: I18n.tr("Resources"), glyph: "travel_explore" },
            { label: I18n.tr("Picture"), glyph: "image" },
            { label: I18n.tr("Adjust"), glyph: "tune" },
            { label: I18n.tr("Words"), glyph: "title" },
            { label: I18n.tr("Layout"), glyph: "dashboard" },
            { label: I18n.tr("Badge"), glyph: "military_tech" },
            { label: I18n.tr("Submit"), glyph: "publish" },
            { label: I18n.tr("Share"), glyph: "share" }
        ]
        brandMark: Component {
            RyokuMark {
                ink: Lithic.onSel
                accent: Lithic.jasper
            }
        }
        Binding on currentIndex {
            value: root.sections.indexOf(root.section)
        }
        onDestinationTriggered: index => root.section = root.sections[index]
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
                height: LithicTokens.size.plaqueHeight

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
                        enabled: studioProject.projectId !== ""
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
                        text: I18n.tr("Projects")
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
                        kind: root.previewing ? "gold" : "quiet"
                        glyph: "visibility"
                        text: I18n.tr("Preview")
                        onClicked: root.togglePreview()
                    }
                    Plaque {
                        kind: "line"
                        glyph: "publish"
                        text: I18n.tr("Publish")
                        enabled: studioProject.projectId !== "" && !publish.wearing
                        onClicked: publish.start(false)
                    }
                    Plaque {
                        kind: "gold"
                        glyph: "style"
                        text: I18n.tr("Use on my card")
                        enabled: studioProject.projectId !== "" && !publish.wearing
                        onClicked: publish.start(true)
                    }
                }
            }

            Label {
                id: projectError
                anchors.top: topBar.bottom
                anchors.topMargin: visible ? LithicTokens.space.s2 : 0
                width: parent.width
                visible: studioProject.error !== ""
                height: visible ? implicitHeight : 0
                text: studioProject.error
                typeRole: "detail"
                ink: Lithic.jasper
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Item {
                id: columns
                anchors.top: projectError.bottom
                anchors.topMargin: LithicTokens.space.s4
                anchors.bottom: parent.bottom
                width: parent.width
                readonly property real side: root.previewing ? 0 : Math.min(340, width * 0.24)
                readonly property real gap: root.previewing ? 0 : LithicTokens.space.s4

                Pane {
                    visible: !root.previewing
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3
                    LibraryPanel {
                        anchors.fill: parent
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
                    inset: LithicTokens.space.s3

                    Editor.Canvas {
                        id: stage
                        enabled: !root.previewing
                        anchors.top: parent.top
                        anchors.bottom: transport.top
                        anchors.bottomMargin: LithicTokens.space.s3
                        width: parent.width
                        project: studioProject
                        library: studioLibrary
                    }

                    // the transport, in two rows so it fits the canvas column at any window width:
                    // play, the loop's length and zoom above; the size budget and the plane in focus below
                    Column {
                        id: transport
                        anchors.bottom: parent.bottom
                        width: parent.width
                        spacing: LithicTokens.space.s2

                        Row {
                            id: playRow
                            anchors.horizontalCenter: parent.horizontalCenter
                            spacing: LithicTokens.space.s3
                            // the sliders share what the fixed parts leave, up to their full length
                            readonly property real fixedWidth: playButton.width + loopGlyph.width + loopLabel.width + zoomGlyph.width + 5 * playRow.spacing
                            readonly property real sliderRoom: Math.max(0, transport.width - playRow.fixedWidth) / 2

                            IconPlaque {
                                id: playButton
                                anchors.verticalCenter: parent.verticalCenter
                                kind: "quiet"
                                glyph: stage.playing ? "pause" : "play_arrow"
                                accessibleName: stage.playing ? I18n.tr("Pause") : I18n.tr("Play")
                                onClicked: stage.playing = !stage.playing
                            }
                            Glyph {
                                id: loopGlyph
                                anchors.verticalCenter: parent.verticalCenter
                                name: "repeat"
                                size: LithicTokens.size.plaqueIcon
                                ink: Lithic.fg2
                            }
                            Slider {
                                id: loopSlider
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.min(160, playRow.sliderRoom)
                                from: 1
                                to: 6
                                stepSize: 0.1
                                enabled: studioProject.projectId !== ""
                                accessibleName: I18n.tr("Loop length")
                                // undo moves the loop too, so the slider reads the project back
                                Binding on value {
                                    value: studioProject.data ? studioProject.data.loop : 1
                                }
                                onMoved: studioProject.setLoop(Math.round(value * 10) / 10, "loop")
                            }
                            Label {
                                id: loopLabel
                                anchors.verticalCenter: parent.verticalCenter
                                text: I18n.tr("%1 s").replace("%1", loopSlider.value.toFixed(1))
                                typeRole: "monoSm"
                                inkRole: "fg2"
                            }
                            Glyph {
                                id: zoomGlyph
                                anchors.verticalCenter: parent.verticalCenter
                                name: "zoom_in"
                                size: LithicTokens.size.plaqueIcon
                                ink: Lithic.fg2
                            }
                            // Ctrl+wheel on the canvas zooms too, so the slider reads the canvas back
                            Slider {
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.min(140, playRow.sliderRoom)
                                from: 0.5
                                to: 4
                                accessibleName: I18n.tr("Zoom")
                                Binding on value {
                                    value: stage.zoom
                                }
                                onMoved: stage.zoom = value
                            }
                        }

                        Row {
                            width: parent.width
                            spacing: LithicTokens.space.s4

                            // takes the width the picker leaves, so the row holds still as the figures change
                            Editor.BudgetMeter {
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.max(0, parent.width - planePick.width - parent.spacing)
                                project: studioProject
                            }
                            Picker {
                                id: planePick
                                anchors.verticalCenter: parent.verticalCenter
                                overlayParent: studioHost
                                readonly property var planes: [""].concat(Studio.planes)
                                options: planePick.planes.map(p => p === "" ? I18n.tr("Whole card") : PlaneNames.label(p, I18n.tr))
                                Binding on currentIndex {
                                    value: Math.max(0, planePick.planes.indexOf(stage.focusPlane))
                                }
                                Accessible.name: I18n.tr("Plane in focus")
                                onActivated: index => stage.focusPlane = planePick.planes[index]
                            }
                        }
                    }
                }

                Pane {
                    visible: !root.previewing
                    x: parent.width - width
                    width: columns.side
                    height: parent.height
                    inset: LithicTokens.space.s3

                    LayersPanel {
                        id: layerList
                        width: parent.width
                        height: Math.round(parent.height * 0.42)
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                    }
                    // what is selected, or the card's own settings while nothing is
                    PropertiesPanel {
                        y: layerList.height + LithicTokens.space.s3
                        width: parent.width
                        height: parent.height - y
                        visible: studioProject.selected.length > 0
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
                    }
                    CardSettingsPanel {
                        y: layerList.height + LithicTokens.space.s3
                        width: parent.width
                        height: parent.height - y
                        visible: studioProject.selected.length === 0
                        project: studioProject
                        library: studioLibrary
                        canvas: stage
                        overlayParent: studioHost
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
            ResourcesPanel {
                anchors.fill: parent
                project: studioProject
                library: studioLibrary
                canvas: stage
                overlayParent: studioHost
                onDesignRequested: root.section = "design"
            }
        }

        // the card editor's tabs, hosted: its body fills this item and follows the rail
        Loader {
            id: editorLoader
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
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
        onViewRequested: root.section = "picture"
    }

    StudioHost {
        id: studioHost
        anchors.fill: parent
        sections: root.sections
        onSectionRequested: name => root.section = name
    }
}
