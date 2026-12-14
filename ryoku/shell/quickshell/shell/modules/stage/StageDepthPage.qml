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

// The effect strip owns mode selection. Keep the current run and its controls
// above the inspector so a long model list never hides Cancel.
Item {
    id: page

    property string tab: ""
    property string pickKind: ""
    property bool ordering: false
    property bool showSteps: false

    readonly property var provider: StageIsland.Config.widgetProvider
    readonly property var scene: page.provider ? page.provider.scene : null
    readonly property string wall: page.scene?.wall ?? ""
    readonly property string mode: page.scene?.mode ?? "off"
    readonly property bool hasPicture: page.wall !== "" && !page.scene?.video
    readonly property bool editing: page.hasPicture && page.mode !== "off"
    readonly property var tabKeys: !page.editing ? []
        : page.mode === "depth" ? ["look", "layers", "model"]
        : page.mode === "parallax" ? ["motion", "look", "layers", "model"]
        : ["camera", "model"]
    readonly property var tabNames: ({
        motion: I18n.tr("Motion"), look: I18n.tr("Look"), layers: I18n.tr("Layers"),
        camera: I18n.tr("Camera"), model: I18n.tr("Models")
    })

    function scrollToTop() {
        revealAnim.stop();
        scroll.cancelFlick();
        scroll.contentY = 0;
    }
    onTabChanged: page.scrollToTop()
    onOrderingChanged: page.scrollToTop()

    function resetTab() {
        page.showSteps = false;
        page.ordering = false;
        page.scrollToTop();
        const wanted = StageCfg.StageSession.sceneTab;
        if (wanted !== "" && page.tabKeys.indexOf(wanted) >= 0) {
            page.tab = wanted;
            StageCfg.StageSession.sceneTab = "";
            if (wanted === "layers")
                Qt.callLater(page.runLayerAction);
            return;
        }
        page.tab = !page.editing ? "" : page.scene.live ? page.tabKeys[0] : "model";
    }
    // Starts what the strip's "More cut-outs" row asked for, and brings it into
    // view: the box picker for an area, the Layers tab for a picker dialog.
    function runLayerAction() {
        const action = StageCfg.StageSession.layerAction;
        StageCfg.StageSession.layerAction = "";
        if (action === "area")
            layersTab.regionPicking = true;
        else if (action === "picture" || action === "png")
            page.pickKind = action;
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
        onTriggered: page.reveal(content.y + layersTab.y + (revealDelay.area ? layersTab.pickerY : 0))
    }
    function reveal(y) {
        revealAnim.to = Math.max(0, Math.min(scroll.contentHeight - scroll.height, y - LithicTokens.space.s3));
        revealAnim.restart();
    }
    NumberAnimation {
        id: revealAnim
        target: scroll
        property: "contentY"
        duration: Lithic.duration(Lithic.style.motion.select * 2)
        easing.type: Easing.OutCubic
    }

    Connections {
        target: StageCfg.StageSession
        function onSceneTabChanged() {
            if (StageCfg.StageSession.sceneTab !== "")
                page.resetTab();
        }
    }

    onModeChanged: {
        page.pickKind = "";
        Qt.callLater(page.resetTab);
    }
    Component.onCompleted: Qt.callLater(page.resetTab)

    Connections {
        target: page.scene
        function onLiveChanged() {
            if (page.scene.live && page.tab === "model")
                page.tab = page.tabKeys[0] || "";
        }
    }

    // Let the whole inspector scroll on short screens or with large text.
    readonly property bool scrollHeader: page.editing && page.height - header.height < 220

    Column {
        id: header
        parent: page.scrollHeader ? scroll.contentItem : page
        x: LithicTokens.space.s2
        width: page.width - 2 * x
        spacing: LithicTokens.space.s2

        Loader {
            active: page.editing
            width: parent.width
            sourceComponent: Component {
                StageSceneStatus {
                    scene: page.scene
                    expanded: page.showSteps
                    onDetailsRequested: {
                        page.showSteps = !page.showSteps;
                        page.scrollToTop();
                    }
                }
            }
        }

        Segmented {
            id: tabs
            visible: page.editing
            width: parent.width
            accessibleName: I18n.tr("Effect settings")
            model: page.tabKeys.map(key => page.tabNames[key])
            currentIndex: Math.max(0, page.tabKeys.indexOf(page.tab))
            onActivated: index => {
                page.showSteps = false;
                page.tab = page.tabKeys[index];
            }
        }
    }

    Flickable {
        id: scroll
        anchors.top: page.top
        anchors.topMargin: page.scrollHeader ? 0 : header.height + LithicTokens.space.s3
        anchors.bottom: parent.bottom
        width: parent.width
        contentWidth: width
        contentHeight: content.y + content.implicitHeight + LithicTokens.space.s4
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        QQC.ScrollBar.vertical: Rui.ScrollRail {
            policy: QQC.ScrollBar.AsNeeded
        }
        Rui.WheelScroll {}

        Column {
            id: content
            y: page.scrollHeader ? header.height + LithicTokens.space.s3 : 0
            x: LithicTokens.space.s2
            width: scroll.width - x * 2
            spacing: LithicTokens.space.s3

            Column {
                visible: !page.editing
                width: parent.width
                spacing: LithicTokens.space.s3

                Label {
                    width: parent.width
                    typeRole: "title"
                    wrapMode: Text.WordWrap
                    text: page.scene?.headline ?? ""
                }
                Label {
                    width: parent.width
                    typeRole: "detail"
                    wrapMode: Text.WordWrap
                    text: page.scene?.line ?? ""
                }
                Repeater {
                    model: page.hasPicture ? ["depth", "parallax", "spatial"] : []
                    SettingRow {
                        id: choice
                        required property string modelData
                        required property int index
                        width: parent.width
                        first: index === 0
                        title: page.scene.modeLabel(modelData)
                        detail: page.scene.description(modelData)
                        activatable: true
                        onActivated: page.scene.setMode(modelData)
                        Glyph {
                            name: ["layers", "motion_photos_on", "view_in_ar"][choice.index]
                            size: 24
                            ink: Lithic.gold
                        }
                    }
                }
                Plaque {
                    kind: page.hasPicture ? "line" : "gold"
                    glyph: "wallpaper"
                    text: I18n.tr("Choose wallpaper")
                    onClicked: StageCfg.StageSession.openSection("wallpaper/wallpapers")
                }
            }

            StageSteps {
                visible: page.editing && (page.showSteps || !!page.scene?.sceneJob)
                width: parent.width
                model: visible ? page.scene.rows : []
            }
            Label {
                visible: page.showSteps && page.scene?.phase === "failed"
                width: parent.width
                typeRole: "detail"
                wrapMode: Text.Wrap
                text: visible ? page.scene.line : ""
            }
            StageMotionTab {
                visible: page.mode === "parallax" && page.tab === "motion"
                width: parent.width
                showAmount: !page.scene?.quickControls
                mode: page.mode
            }
            StageLookTab {
                visible: page.editing && page.tab === "look"
                width: parent.width
                showEdge: page.mode !== "depth" || !page.scene?.quickControls
                mode: page.mode
            }
            Tabs {
                visible: page.editing && page.tab === "layers"
                width: parent.width
                model: [I18n.tr("Cut-outs"), I18n.tr("Widget order")]
                currentIndex: page.ordering ? 1 : 0
                onActivated: index => page.ordering = index === 1
            }
            StageLayersTab {
                id: layersTab
                visible: page.editing && page.tab === "layers" && !page.ordering
                width: parent.width
                mode: page.mode
                wall: page.wall
                onPickRequested: kind => page.pickKind = kind
            }
            StageFrontTab {
                visible: page.editing && page.tab === "layers" && page.ordering
                width: parent.width
            }
            StageCameraTab {
                visible: page.mode === "spatial" && page.tab === "camera"
                width: parent.width
                showAmount: !page.scene?.quickControls
                mode: page.mode
            }
            Loader {
                active: page.editing && page.tab === "model"
                width: parent.width
                sourceComponent: Component {
                    StageModelsTab {
                        scene: page.scene
                        onModelChosen: if (page.scrollHeader) page.scrollToTop()
                    }
                }
            }
        }
    }

    // Do not enumerate the pictures folder until a layer needs a file.
    Loader {
        anchors.fill: parent
        z: 200
        active: page.pickKind !== ""
        focus: active
        onLoaded: item.open()
        sourceComponent: Rui.PickFile {
            home: Quickshell.env("HOME")
            title: page.pickKind === "png"
                ? I18n.tr("Add a PNG layer") : I18n.tr("Cut a layer from another picture")
            fileFilters: page.pickKind === "png"
                ? ["*.png"] : ["*.png", "*.jpg", "*.jpeg", "*.webp", "*.bmp"]
            onPicked: path => {
                layersTab.acceptPicked(page.pickKind, path);
                page.pickKind = "";
            }
            onCanceled: page.pickKind = ""
        }
    }
}
