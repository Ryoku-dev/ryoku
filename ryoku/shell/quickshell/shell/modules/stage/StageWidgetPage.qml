pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as QQC
import Ryoku.Ui
import Ryoku.Ui.Singletons
import stage
import stage.modules.common as StageIsland
import "../desktop"
import shell.modules.desktop.Singletons as WidgetStore
import "../visualizer/Singletons" as VizCfg
import "Singletons" as StageCfg

Item {
    id: page

    readonly property string target: StageCfg.StageSession.inspecting
    readonly property bool plugin: page.target.indexOf("plugin:") === 0
    readonly property var provider: StageIsland.Config.widgetProvider
    readonly property real scaleValue: page.plugin
        ? page.pluginValue("scale", 0.85)
        : (WidgetStore.Config.get(page.target + "Scale", StageCfg.StageSession.monitor) || 1)
    readonly property bool lockedValue: page.plugin
        ? page.pluginValue("locked", false) === true
        : WidgetStore.Config.get(page.target + "Locked", StageCfg.StageSession.monitor) === true
    readonly property bool frontAvailable: !!page.provider && page.provider.canLift(page.target)
    readonly property bool inFront: !!page.provider && page.provider.isFront(page.target)

    property string scaleTarget: ""
    property real scaleBefore: 1
    property real scaleAfter: 1
    property var scalePluginPlacement: null

    readonly property real depthValue: page.provider ? page.provider.wallDepth(page.target) : 0.5
    readonly property bool depthPickable: page.provider
        && StageCfg.StageBackend.spatialFor(page.provider.wallpaperPath)

    function pluginPlacement() {
        return page.provider ? page.provider.pluginPlacementFor(page.target) : null;
    }

    function pluginValue(key, fallback) {
        const placement = page.pluginPlacement();
        const desktop = placement && placement.desktopWidget ? placement.desktopWidget : null;
        return desktop && desktop[key] !== undefined ? desktop[key] : fallback;
    }

    function applyPluginPlacement(id, placement, key, value) {
        if (page.provider)
            page.provider.applyPluginPlacement(id, placement, key, value);
    }

    function setQuick(key, value) {
        if (page.target === "" || !page.provider)
            return;
        if (page.plugin) {
            const placement = page.pluginPlacement();
            if (!placement)
                return;
            const before = page.pluginValue(key, key === "scale" ? 0.85 : false);
            if (before === value)
                return;
            const id = page.target;
            const snap = JSON.parse(JSON.stringify(placement));
            page.applyPluginPlacement(id, snap, key, value);
            GlobalStates.editHistoryPush({
                undo: () => page.applyPluginPlacement(id, snap, key, before),
                redo: () => page.applyPluginPlacement(id, snap, key, value)
            });
            return;
        }
        const monitor = StageCfg.StageSession.monitor;
        const configKey = page.target + key.charAt(0).toUpperCase() + key.slice(1);
        const before = WidgetStore.Config.get(configKey, monitor);
        if (before === value)
            return;
        WidgetStore.Config.setFor(monitor, configKey, value);
        GlobalStates.editHistoryPush({
            undo: () => WidgetStore.Config.setFor(monitor, configKey, before),
            redo: () => WidgetStore.Config.setFor(monitor, configKey, value)
        });
    }

    function setScale(value) {
        const clamped = Math.max(0.5, Math.min(2.5, value));
        if (page.scaleTarget !== page.target) {
            page.finishScale();
            page.scaleTarget = page.target;
            page.scaleBefore = page.scaleValue;
            page.scaleAfter = page.scaleValue;
            page.scalePluginPlacement = page.plugin
                ? JSON.parse(JSON.stringify(page.pluginPlacement())) : null;
        }
        page.scaleAfter = clamped;
        if (page.plugin) {
            if (page.scalePluginPlacement)
                page.applyPluginPlacement(page.target, page.scalePluginPlacement, "scale", clamped);
        } else {
            WidgetStore.Config.setLiveFor(StageCfg.StageSession.monitor,
                page.target + "Scale", clamped);
        }
        scaleCommit.restart();
    }

    function finishScale() {
        if (page.scaleTarget === "")
            return;
        scaleCommit.stop();
        const id = page.scaleTarget;
        const before = page.scaleBefore;
        const after = page.scaleAfter;
        const pluginSnap = page.scalePluginPlacement;
        const monitor = StageCfg.StageSession.monitor;
        page.scaleTarget = "";
        page.scalePluginPlacement = null;
        if (Math.abs(after - before) < 0.001)
            return;
        if (id.indexOf("plugin:") !== 0)
            WidgetStore.Config.setFor(monitor, id + "Scale", after);
        GlobalStates.editHistoryPush({
            undo: () => {
                if (id.indexOf("plugin:") === 0)
                    page.applyPluginPlacement(id, pluginSnap, "scale", before);
                else
                    WidgetStore.Config.setFor(monitor, id + "Scale", before);
            },
            redo: () => {
                if (id.indexOf("plugin:") === 0)
                    page.applyPluginPlacement(id, pluginSnap, "scale", after);
                else
                    WidgetStore.Config.setFor(monitor, id + "Scale", after);
            }
        });
    }

    function setDepth(front) {
        if (page.provider)
            page.provider.setFront(page.target, front);
    }

    function setWallDepth(value) {
        if (page.provider)
            page.provider.setWallDepth(page.target, value);
    }

    function finishDepth() {
        if (page.provider)
            page.provider.finishWallDepth();
    }

    function removeTarget() {
        page.finishScale();
        const id = page.target;
        const provider = page.provider;
        if (!provider || id === "")
            return;
        const before = provider.snapshot(id);
        const back = StageCfg.StageSession.inspectingBack || "widgets";
        provider.removeWidget(id);
        if (before)
            GlobalStates.editHistoryPush({
                undo: () => provider.restore(id, before),
                redo: () => provider.restore(id, null)
            });
        StageCfg.StageSession.remove(id);
        StageCfg.StageSession.openSection(back);
    }

    function routeVisualizer() {
        if (page.target.indexOf("visualizer:") !== 0)
            return false;
        const instanceId = page.target.slice("visualizer:".length);
        if (instanceId !== "")
            VizCfg.Config.setActive(instanceId);
        StageCfg.StageSession.inspecting = "";
        StageCfg.StageSession.openSection("visualizer");
        return true;
    }

    onTargetChanged: {
        page.finishScale();
        page.finishDepth();
        WidgetStore.Config.selectMonitor(StageCfg.StageSession.monitor, true);
        page.routeVisualizer();
    }
    // The drawer builds this page inside its own section update, so routing
    // a visualizer target (which rewrites the section) waits for that update
    // to finish instead of feeding back into it. Nothing is written on the way
    // out: the drawer's Loader clears the page's context before destruction,
    // so leaving the section is the session's to settle.
    Component.onCompleted: {
        WidgetStore.Config.selectMonitor(StageCfg.StageSession.monitor, true);
        Qt.callLater(page.routeVisualizer);
    }

    Timer {
        id: scaleCommit
        interval: 180
        onTriggered: page.finishScale()
    }

    Flickable {
        id: pageScroll
        anchors.fill: parent
        clip: true
        contentWidth: width
        contentHeight: content.implicitHeight + Tokens.s2
        boundsBehavior: Flickable.StopAtBounds

        QQC.ScrollBar.vertical: ScrollRail {
            policy: pageScroll.contentHeight > pageScroll.height
                ? QQC.ScrollBar.AlwaysOn : QQC.ScrollBar.AlwaysOff
        }
        WheelScroll {}

        Column {
            id: content
            x: Tokens.s4
            width: Math.max(0, pageScroll.width - Tokens.s4 * 2)
            spacing: Tokens.s4

            SettingCard {
                id: quickCard
                width: parent.width
                title: I18n.tr("QUICK CONTROLS")
                kana: "調整"
                collapsible: true
                summary: Math.round(page.scaleValue * 100) + "%"

                SettingRow {
                    width: parent.width
                    label: I18n.tr("Size")
                    desc: I18n.tr("Scale this widget without changing its anchor")
                    block: true
                    value: Math.round(page.scaleValue * 100) + "%"
                    Row {
                        width: parent.width
                        height: Tokens.ctlH
                        spacing: Tokens.s2
                        Slid {
                            width: Math.max(40, parent.width - percent.implicitWidth - reset.implicitWidth - parent.spacing * 2)
                            anchors.verticalCenter: parent.verticalCenter
                            from: 0.5
                            to: 2.5
                            value: page.scaleValue
                            onModified: value => page.setScale(value)
                        }
                        Text {
                            id: percent
                            anchors.verticalCenter: parent.verticalCenter
                            text: Math.round(page.scaleValue * 100) + "%"
                            color: Tokens.ink
                            font.family: Tokens.ui
                            font.pixelSize: Tokens.fBody
                        }
                        Btn {
                            id: reset
                            anchors.verticalCenter: parent.verticalCenter
                            compact: true
                            text: I18n.tr("RESET")
                            armed: Math.abs(page.scaleValue - 1) > 0.001
                            onAct: {
                                page.finishScale();
                                page.setQuick("scale", 1);
                            }
                        }
                    }
                }

                SettingRow {
                    width: parent.width
                    divider: true
                    label: I18n.tr("Lock position")
                    desc: I18n.tr("Keep this widget from moving on the desktop")
                    controlWidth: 54
                    Sw {
                        width: parent.width
                        on: page.lockedValue
                        onToggled: value => page.setQuick("locked", value)
                    }
                }

                SettingRow {
                    visible: page.frontAvailable
                    width: parent.width
                    divider: true
                    label: I18n.tr("Stack")
                    desc: I18n.tr("Layer the widget above or below the cut-outs")
                    controlWidth: 130
                    Seg {
                        width: parent.width
                        options: ["behind", "front"]
                        labels: ({ behind: I18n.tr("Behind"), front: I18n.tr("In front") })
                        current: page.inFront ? "front" : "behind"
                        onChose: key => page.setDepth(key === "front")
                    }
                }

                SettingRow {
                    visible: page.depthPickable
                    width: parent.width
                    divider: true
                    label: I18n.tr("Wall depth")
                    desc: I18n.tr("Ride the wallpaper's 3D depth with the mesh")
                    value: Math.round(page.depthValue * 100) + "%"
                    Row {
                        width: parent.width
                        height: Tokens.ctlH
                        spacing: Tokens.s2
                        Slid {
                            width: Math.max(40,
                                parent.width - pickBtn.implicitWidth - parent.spacing * 2)
                            anchors.verticalCenter: parent.verticalCenter
                            from: 0
                            to: 1
                            value: page.depthValue
                            onModified: value => page.setWallDepth(value)
                        }
                        Btn {
                            id: pickBtn
                            anchors.verticalCenter: parent.verticalCenter
                            compact: true
                            text: I18n.tr("PICK")
                            armed: StageCfg.StageSession.depthPick === page.target
                            onAct: StageCfg.StageSession.depthPick =
                                (StageCfg.StageSession.depthPick === page.target ? "" : page.target)
                        }
                    }
                }

                SettingRow {
                    width: parent.width
                    divider: true
                    label: I18n.tr("Remove")
                    desc: I18n.tr("Take this widget off the desktop")
                    controlWidth: 78
                    Btn {
                        width: parent.width
                        compact: true
                        text: I18n.tr("REMOVE")
                        onAct: page.removeTarget()
                    }
                }
            }

            Item {
                id: inspectorHost
                visible: !page.plugin
                width: parent.width
                height: visible ? embeddedInspector.implicitHeight : 0

                WidgetInspector {
                    id: embeddedInspector
                    width: parent.width
                    height: parent.height
                    embedded: true
                    pickerHost: page
                    scope: page.target
                    slot: null
                }
            }
        }
    }
}
