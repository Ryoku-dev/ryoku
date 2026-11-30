pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as QQC
import Quickshell
import Lithic
import Ryoku.Ui as Rui
import Ryoku.Ui.Singletons
import stage.modules.common as StageIsland
import "Singletons" as StageCfg
import "kit"

// The Scene catalogue: the four modes as pictures of this wallpaper, the one
// card that says what the chosen mode still needs and moves it forward, then
// the mode's own tabs.
Item {
    id: page

    property string tab: ""
    property string pickKind: ""

    readonly property var backend: StageCfg.StageBackend
    readonly property var provider: StageIsland.Config.widgetProvider
    readonly property var scene: page.provider ? page.provider.scene : null
    readonly property string wall: page.scene ? page.scene.wall : ""
    readonly property string mode: page.scene ? page.scene.mode : "off"
    readonly property string stateDir: Quickshell.env("XDG_STATE_HOME")
        || (Quickshell.env("HOME") + "/.local/state")
    readonly property string previewUrl: page.wall === "" ? ""
        : "file://" + (page.scene && page.scene.video ? page.stateDir + "/ryoku-live-frame.png" : page.wall)
    readonly property var planes: Lithic.planes()

    readonly property var modeCards: [
        { mode: "off", title: I18n.tr("Plain"), line: I18n.tr("Flat, as it is.") },
        { mode: "depth", title: I18n.tr("Depth"), line: I18n.tr("Cut the subject out; widgets slip behind it.") },
        { mode: "parallax", title: I18n.tr("Parallax"), line: I18n.tr("The cut drifts with the pointer and the music.") },
        { mode: "spatial", title: I18n.tr("Spatial"), line: I18n.tr("The whole picture becomes a 3D scene.") }
    ]

    readonly property var tabKeys: page.mode === "depth" ? ["look", "layers", "front", "model"]
        : page.mode === "parallax" ? ["motion", "look", "layers", "front", "model"]
        : page.mode === "spatial" ? ["camera", "model"] : []
    readonly property var tabNames: ({
        motion: I18n.tr("Motion"),
        look: I18n.tr("Look"),
        layers: I18n.tr("Layers"),
        front: I18n.tr("In front"),
        camera: I18n.tr("Camera"),
        model: I18n.tr("Models")
    })

    function resetTab() {
        const wanted = StageCfg.StageSession.sceneTab;
        if (wanted !== "" && page.tabKeys.indexOf(wanted) >= 0) {
            page.tab = wanted;
            StageCfg.StageSession.sceneTab = "";
            if (wanted === "layers")
                Qt.callLater(page.runLayerAction);
            return;
        }
        page.tab = page.tabKeys.length > 0 ? page.tabKeys[0] : "";
    }
    // Starts what the strip's "More cut-outs" row asked for, and brings it into
    // view: the box picker for an area, the Layers tab for a picker dialog.
    function runLayerAction() {
        const action = StageCfg.StageSession.layerAction;
        StageCfg.StageSession.layerAction = "";
        if (action === "area")
            layersTab.regionPicking = true;
        else if (action === "picture" || action === "png")
            page.openPicker(action);
        if (action !== "") {
            revealDelay.area = action === "area";
            revealDelay.restart();
        }
    }
    // The tab and picker only take their place after the column's next layout.
    Timer {
        id: revealDelay
        property bool area: false
        interval: 60
        onTriggered: page.reveal(revealDelay.area ? layersTab.y + layersTab.pickerY : tabs.y)
    }
    function reveal(y) {
        revealAnim.to = Math.max(0, Math.min(scroll.contentHeight - scroll.height, y - LithicTokens.space.s3));
        revealAnim.restart();
    }
    NumberAnimation {
        id: revealAnim
        target: scroll
        property: "contentY"
        duration: Lithic.duration(LithicTokens.motion.select * 2)
        easing.type: Easing.OutCubic
    }

    Connections {
        target: StageCfg.StageSession
        function onSceneTabChanged() {
            if (StageCfg.StageSession.sceneTab !== "")
                page.resetTab();
        }
    }

    function openPicker(kind) {
        page.pickKind = kind;
        filePicker.title = kind === "png"
            ? I18n.tr("Add a PNG layer") : I18n.tr("Cut a layer from another picture");
        filePicker.fileFilters = kind === "png"
            ? ["*.png"] : ["*.png", "*.jpg", "*.jpeg", "*.webp", "*.bmp"];
        filePicker.open();
    }

    onModeChanged: page.resetTab()
    Component.onCompleted: {
        page.resetTab();
        if (!page.backend.checked)
            page.backend.recheck();
    }

    Flickable {
        id: scroll
        anchors.fill: parent
        contentWidth: width
        contentHeight: content.implicitHeight + LithicTokens.space.s4
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        QQC.ScrollBar.vertical: Rui.ScrollRail {
            policy: QQC.ScrollBar.AsNeeded
        }
        Rui.WheelScroll {}

        Column {
            id: content
            x: LithicTokens.space.s2
            width: scroll.width - LithicTokens.space.s2 * 2
            spacing: LithicTokens.space.s3

            Item { width: 1; height: LithicTokens.space.s1 }

            // ── How it comes alive ──
            Grid {
                id: modes
                width: parent.width
                columns: 2
                columnSpacing: LithicTokens.space.s2
                rowSpacing: LithicTokens.space.s2
                enabled: !!page.scene && !page.scene.video

                Repeater {
                    model: page.modeCards

                    StageModeCard {
                        required property var modelData
                        width: (modes.width - modes.columnSpacing) / 2
                        compact: true
                        thumbHeight: Math.round(width * 0.5)
                        mode: modelData.mode
                        title: modelData.title
                        line: modelData.line
                        selected: page.mode === modelData.mode
                        status: page.scene ? page.scene.modeStatus(modelData.mode) : ({})
                        wallUrl: page.previewUrl
                        subjectUrl: page.backend.layerUrlFor(page.wall, 0)
                        backgroundUrl: page.backend.backgroundUrlFor(page.wall)
                        depthUrl: page.backend.depthUrlFor(page.wall)
                        onChosen: if (page.scene && page.mode !== modelData.mode)
                            page.scene.setMode(modelData.mode)
                    }
                }
            }

            // ── What the mode still needs ──
            CutRect {
                id: readiness
                readonly property string tone: !page.scene ? "plain" : page.scene.status.tone
                readonly property color toneColor: readiness.tone === "amber" ? Lithic.amber
                    : readiness.tone === "jasper" ? Lithic.jasper
                    : readiness.tone === "gold" ? Lithic.gold : Lithic.vein
                readonly property bool calm: !page.scene || page.scene.live || page.scene.phase === "plain"
                width: parent.width
                height: readinessBody.implicitHeight + LithicTokens.space.s3 * 2
                cut: LithicTokens.cut.mid
                fill: readiness.calm ? page.planes.card : Lithic.mix(page.planes.card, readiness.toneColor, 0.07)
                strokeWidth: 1
                strokeColor: readiness.calm
                    ? (page.planes.cardStroke !== undefined && page.planes.cardStroke !== null
                        ? page.planes.cardStroke : Lithic.vein)
                    : Lithic.alpha(readiness.toneColor, 0.55)
                ChiselColorBehavior on fill { duration: LithicTokens.motion.select }

                Column {
                    id: readinessBody
                    x: LithicTokens.space.s3
                    y: LithicTokens.space.s3
                    width: readiness.width - LithicTokens.space.s3 * 2
                    spacing: LithicTokens.space.s2

                    Item {
                        width: parent.width
                        height: Math.max(headline.implicitHeight, mark.implicitHeight)
                        Label {
                            id: headline
                            width: parent.width - mark.width - LithicTokens.space.s2
                            anchors.verticalCenter: parent.verticalCenter
                            typeRole: "title"
                            wrapMode: Text.WordWrap
                            text: page.scene ? page.scene.headline : ""
                        }
                        StageChip {
                            id: mark
                            visible: !!page.scene && page.scene.status.text !== ""
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: page.scene ? page.scene.status.text : ""
                            tone: page.scene ? page.scene.status.tone : "plain"
                            glyph: page.scene ? page.scene.status.glyph : ""
                            solid: !!page.scene && page.scene.live
                        }
                    }
                    Label {
                        visible: text !== ""
                        width: parent.width
                        typeRole: "detail"
                        wrapMode: Text.WordWrap
                        text: page.scene ? page.scene.line : ""
                    }
                    StageSteps {
                        visible: page.scene && page.scene.rows.length > 0
                        width: parent.width
                        model: page.scene ? page.scene.rows : []
                        progress: page.scene ? page.scene.progress : 0
                    }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        Plaque {
                            id: actionButton
                            visible: !!page.scene && page.scene.action !== null
                            kind: page.scene && page.scene.action ? page.scene.action.kind : "line"
                            glyph: page.scene && page.scene.action ? page.scene.action.glyph : ""
                            text: !page.scene || !page.scene.action ? ""
                                : page.scene.action.meta !== ""
                                    ? page.scene.action.text + " · " + page.scene.action.meta
                                    : page.scene.action.text
                            enabled: !!page.scene && (page.scene.phase === "downloading"
                                || page.scene.phase === "working" || page.scene.phase === "stopping"
                                || !page.scene.modelBusy)
                            onClicked: page.scene.act(page.scene.action.verb)
                        }
                        Plaque {
                            visible: !!page.scene && page.scene.phase === "working"
                            kind: "quiet"
                            glyph: "stop"
                            text: I18n.tr("Force stop")
                            onClicked: page.backend.forceCancel()
                        }
                        Plaque {
                            id: xrayButton
                            visible: !!page.scene && page.mode !== "off" && !page.scene.video
                            kind: "quiet"
                            glyph: "view_in_ar"
                            text: I18n.tr("See it in X-ray")
                            onClicked: StageCfg.StageSession.xray = true
                        }
                    }
                }
            }

            // ── The mode's own controls ──
            Tabs {
                id: tabs
                visible: page.tabKeys.length > 0
                width: parent.width
                model: page.tabKeys.map(key => page.tabNames[key])
                currentIndex: Math.max(0, page.tabKeys.indexOf(page.tab))
                onActivated: index => page.tab = page.tabKeys[index]
            }

            StageMotionTab {
                visible: page.mode === "parallax" && page.tab === "motion"
                width: parent.width
                mode: page.mode
            }
            StageLookTab {
                visible: (page.mode === "depth" || page.mode === "parallax") && page.tab === "look"
                width: parent.width
                mode: page.mode
            }
            StageLayersTab {
                id: layersTab
                visible: (page.mode === "depth" || page.mode === "parallax") && page.tab === "layers"
                width: parent.width
                mode: page.mode
                wall: page.wall
                onPickRequested: kind => page.openPicker(kind)
            }
            StageFrontTab {
                visible: (page.mode === "depth" || page.mode === "parallax") && page.tab === "front"
                width: parent.width
                mode: page.mode
            }
            StageCameraTab {
                visible: page.mode === "spatial" && page.tab === "camera"
                width: parent.width
                mode: page.mode
            }
            StageCutModelTab {
                visible: (page.mode === "depth" || page.mode === "parallax") && page.tab === "model"
                width: parent.width
                mode: page.mode
            }
            StageSpatialModelTab {
                visible: page.mode === "spatial" && page.tab === "model"
                width: parent.width
            }
        }
    }

    Rui.PickFile {
        id: filePicker
        title: I18n.tr("Choose a picture")
        onPicked: path => {
            layersTab.acceptPicked(page.pickKind, path);
            filePicker.active = false;
            page.pickKind = "";
        }
        onCanceled: {
            filePicker.active = false;
            page.pickKind = "";
        }
    }
}
