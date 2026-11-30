pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons" as StageCfg
import "kit"

// The bar riding the primary selection: its name, where it sits in the scene,
// its size, and lock, settings and remove. What the depth control offers
// follows the wallpaper: behind or in front of a cut-out, near or far in a
// spatial scene, or the way to give a flat picture depth. One bar serves the
// whole editor: it follows the primary frame, steps aside while a move or
// resize runs, and a readout of the size or position takes its place.
Item {
    id: bar

    // The primary StageOutline, or null.
    property StageOutline frame: null
    property real chromeScale: 1
    // The selection controller's group drag.
    property bool groupMoving: false

    signal settings()
    signal remove()
    onSettings: if (bar.held) bar.held.settings()
    onRemove: if (bar.held) bar.held.remove()

    // The last frame, kept while the bar fades out after a deselect.
    property StageOutline held: null
    onFrameChanged: if (bar.frame) bar.held = bar.frame

    readonly property string itemId: bar.held ? bar.held.itemId : ""
    readonly property string title: bar.held ? bar.held.title : ""
    readonly property var targetItem: bar.held ? bar.held.targetItem : null
    readonly property var provider: bar.held ? bar.held.provider : null
    readonly property bool lockNotice: !!bar.held && bar.held.lockNotice
    readonly property rect box: bar.held ? bar.held.box : Qt.rect(0, 0, 0, 0)
    onLockNoticeChanged: if (bar.lockNotice) bar.pulseLock()

    readonly property bool resizing: !!bar.targetItem && bar.targetItem.resizing === true
    readonly property bool gesture: bar.groupMoving || bar.resizing || (!!bar.targetItem
        && (bar.targetItem.dragging === true
            || (bar.targetItem.gesture !== undefined && bar.targetItem.gesture !== "")))
    readonly property bool shown: !!bar.frame && !bar.gesture

    readonly property var scene: bar.provider ? bar.provider.scene : null
    readonly property bool isVisualizer: bar.itemId.indexOf("visualizer") === 0
    readonly property bool locked: !!(bar.targetItem && bar.targetItem.locked === true)
    readonly property bool canScale: !!bar.targetItem && typeof bar.targetItem.stageSetScale === "function"
    readonly property bool canLock: !!bar.targetItem && typeof bar.targetItem.stageToggleLock === "function"
    readonly property real sizeNow: bar.targetItem && bar.targetItem.effectiveScale !== undefined
        ? bar.targetItem.effectiveScale : 1
    // "lift", "spatial", "give" or "" for none.
    readonly property string depthKind: {
        if (!bar.scene || bar.scene.video)
            return "";
        if (bar.scene.cutMode)
            return bar.provider.canLift(bar.itemId) ? "lift" : "";
        if (bar.scene.mode === "spatial")
            return bar.isVisualizer ? "" : "spatial";
        return "give";
    }
    readonly property real depthNow: bar.depthKind === "spatial" ? bar.provider.wallDepth(bar.itemId) : 0.5
    readonly property string glyph: bar.locked ? "lock"
        : bar.provider ? bar.provider.glyphFor(bar.itemId) : "widgets"

    function pulseLock() {
        lockPulse.restart();
    }
    function nudgeSize(step) {
        if (bar.canScale && !bar.locked)
            bar.targetItem.stageSetScale(Math.round((bar.sizeNow + step) * 20) / 20);
    }

    // Below the selection, above it when the screen's bottom edge is near;
    // both pieces share one side so the readout lands where the bar was. The
    // gap clears the corner dots, then leaves one spacing step of air.
    readonly property real gap: (bar.held ? bar.held.handleReach : 0)
        + LithicTokens.space.s2 * bar.chromeScale
    readonly property bool below: bar.box.y + bar.box.height + bar.gap
        + plate.height * bar.chromeScale <= bar.height
    function _xFor(w) {
        return Math.max(0, Math.min(bar.width - w, bar.box.x + (bar.box.width - w) / 2));
    }
    function _yFor(h) {
        return bar.below ? bar.box.y + bar.box.height + bar.gap
            : Math.max(0, bar.box.y - bar.gap - h);
    }

    Item {
        id: strip
        x: bar._xFor(strip.width * bar.chromeScale)
        y: bar._yFor(strip.height * bar.chromeScale)
        width: plate.width
        height: plate.height
        transformOrigin: Item.TopLeft
        scale: bar.chromeScale
        visible: opacity > 0.01
        opacity: bar.shown ? 1 : 0
        ChiselNumberBehavior on opacity {
            duration: bar.shown ? LithicTokens.motion.select : LithicTokens.motion.press
        }

        // The plate's own padding is part of the bar: a press between two
        // buttons must not reach the canvas and start a marquee.
        MouseArea {
            anchors.fill: parent
            acceptedButtons: Qt.AllButtons
        }

        CutRect {
            id: plate
            readonly property var planes: Lithic.planes()
            width: row.implicitWidth + LithicTokens.space.s2 * 2
            height: 44
            y: bar.shown ? 0 : bar.below ? -6 : 6
            scale: bar.shown ? 1 : 0.96
            cut: LithicTokens.cut.small
            fill: plate.planes.card
            strokeWidth: 1
            strokeColor: plate.planes.cardStroke !== undefined && plate.planes.cardStroke !== "transparent"
                ? plate.planes.cardStroke : Lithic.vein
            ChiselNumberBehavior on y { duration: LithicTokens.motion.select }
            ChiselNumberBehavior on scale { duration: LithicTokens.motion.select }

            Row {
                id: row
                anchors.verticalCenter: parent.verticalCenter
                x: LithicTokens.space.s2
                spacing: LithicTokens.space.s1

                // The widget's name; a locked widget says so when it refuses a move.
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    leftPadding: LithicTokens.space.s2
                    rightPadding: LithicTokens.space.s2
                    spacing: LithicTokens.space.s2
                    Glyph {
                        id: nameGlyph
                        anchors.verticalCenter: parent.verticalCenter
                        name: bar.glyph
                        size: 18
                        ink: bar.lockNotice ? Lithic.gold : bar.locked ? Lithic.fg2 : Lithic.fg
                        transformOrigin: Item.Center
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, 168)
                        text: bar.lockNotice ? I18n.tr("Locked · unlock to move it") : bar.title
                        color: bar.lockNotice ? Lithic.gold : Lithic.fg
                        elide: Text.ElideRight
                        font.family: Lithic.font.sans
                        font.pixelSize: 14
                        font.weight: Font.DemiBold
                    }
                }

                Seam { visible: bar.depthKind !== "" }
                StageDepthSwitch {
                    visible: bar.depthKind === "lift"
                    anchors.verticalCenter: parent.verticalCenter
                    compact: true
                    front: bar.depthKind === "lift" && bar.provider.isFront(bar.itemId)
                    onChose: front => bar.provider.setFront([bar.itemId], front)
                }
                Row {
                    visible: bar.depthKind === "spatial"
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: LithicTokens.space.s2
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Far")
                        color: Lithic.fg3
                        font.family: Lithic.font.sans
                        font.pixelSize: 12
                    }
                    // Drag or click along it, or turn the wheel, to set how near
                    // the widget floats; letting go records one undo step.
                    Item {
                        id: depthTrack
                        anchors.verticalCenter: parent.verticalCenter
                        width: 96
                        height: 24
                        function depthAt(x) {
                            return Math.max(0, Math.min(1, x / depthTrack.width));
                        }
                        CutRect {
                            anchors.verticalCenter: parent.verticalCenter
                            width: parent.width
                            height: 6
                            cut: 2
                            fill: Lithic.field
                        }
                        CutRect {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.max(6, parent.width * bar.depthNow)
                            height: 6
                            cut: 2
                            fill: Lithic.gold
                        }
                        CutRect {
                            anchors.verticalCenter: parent.verticalCenter
                            x: (parent.width - width) * bar.depthNow
                            width: 10
                            height: depthDrag.active || depthHover.hovered ? 20 : 16
                            cut: LithicTokens.cut.token
                            fill: Lithic.gold
                            ChiselNumberBehavior on height { duration: LithicTokens.motion.hoverIn }
                        }
                        HoverHandler {
                            id: depthHover
                            cursorShape: Qt.SizeHorCursor
                        }
                        TapHandler {
                            onTapped: (point) => {
                                bar.provider.setWallDepth(bar.itemId, depthTrack.depthAt(point.position.x));
                                bar.provider.finishWallDepth();
                            }
                        }
                        DragHandler {
                            id: depthDrag
                            target: null
                            xAxis.enabled: true
                            yAxis.enabled: false
                            onCentroidChanged: if (active)
                                bar.provider.setWallDepth(bar.itemId, depthTrack.depthAt(centroid.position.x))
                            onActiveChanged: if (!active)
                                bar.provider.finishWallDepth()
                        }
                        WheelHandler {
                            onWheel: event => bar.provider.setWallDepth(bar.itemId,
                                bar.depthNow + (event.angleDelta.y > 0 ? 0.05 : -0.05))
                        }
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Near")
                        color: Lithic.fg3
                        font.family: Lithic.font.sans
                        font.pixelSize: 12
                    }
                }
                StageBarButton {
                    visible: bar.depthKind === "give"
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: "deployed_code"
                    text: I18n.tr("Give it depth")
                    tone: "gold"
                    onClicked: StageCfg.StageSession.openSection("depth")
                }

                Seam { visible: bar.canScale }
                Row {
                    visible: bar.canScale
                    anchors.verticalCenter: parent.verticalCenter
                    StageBarButton {
                        glyph: "remove"
                        tip: I18n.tr("Smaller")
                        enabled: !bar.locked
                        onClicked: bar.nudgeSize(-0.05)
                    }
                    // The size, which a double click puts back to the widget's own.
                    Item {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 52
                        height: 32
                        Text {
                            anchors.centerIn: parent
                            text: Math.round(bar.sizeNow * 100) + "%"
                            color: sizeHover.hovered ? Lithic.fg : Lithic.fg2
                            font.family: Lithic.font.mono
                            font.pixelSize: 13
                            font.weight: Font.DemiBold
                        }
                        HoverHandler { id: sizeHover }
                        TapHandler {
                            enabled: !bar.locked && !!bar.targetItem
                                && typeof bar.targetItem.stageResetScale === "function"
                            onDoubleTapped: bar.targetItem.stageResetScale()
                        }
                    }
                    StageBarButton {
                        glyph: "add"
                        tip: I18n.tr("Larger")
                        enabled: !bar.locked
                        onClicked: bar.nudgeSize(0.05)
                    }
                }

                Seam {}
                StageBarButton {
                    visible: bar.canLock
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: bar.locked ? "lock_open" : "lock"
                    tip: bar.locked ? I18n.tr("Unlock") : I18n.tr("Lock in place")
                    toggled: bar.locked
                    onClicked: bar.targetItem.stageToggleLock()
                }
                StageBarButton {
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: "tune"
                    tip: I18n.tr("Settings")
                    onClicked: bar.settings()
                }
                StageBarButton {
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: "delete"
                    tip: I18n.tr("Remove")
                    tone: "danger"
                    onClicked: bar.remove()
                }
            }
        }
    }

    // During a gesture: the size and pixel extent while resizing, the
    // top-left while moving.
    Item {
        id: readout
        x: bar._xFor(readout.width * bar.chromeScale)
        y: bar._yFor(readout.height * bar.chromeScale)
        width: badge.width
        height: badge.height
        transformOrigin: Item.TopLeft
        scale: bar.chromeScale
        visible: opacity > 0.01
        opacity: bar.gesture && !!bar.frame ? 1 : 0
        ChiselNumberBehavior on opacity { duration: LithicTokens.motion.hoverIn }

        CutRect {
            id: badge
            width: readoutText.implicitWidth + LithicTokens.space.s3 * 2
            height: 26
            cut: LithicTokens.cut.token
            fill: Lithic.sel

            Text {
                id: readoutText
                anchors.centerIn: parent
                text: bar.resizing
                    ? Math.round(bar.sizeNow * 100) + "% · " + Math.round(bar.box.width)
                        + "×" + Math.round(bar.box.height)
                    : Math.round(bar.box.x) + ", " + Math.round(bar.box.y)
                color: Lithic.onSel
                font.family: Lithic.font.mono
                font.pixelSize: 12
                font.weight: Font.DemiBold
            }
        }
    }

    SequentialAnimation {
        id: lockPulse
        NumberAnimation {
            target: nameGlyph
            property: "scale"
            to: 1.35
            duration: Lithic.duration(LithicTokens.motion.press)
            easing.type: Easing.OutCubic
        }
        NumberAnimation {
            target: nameGlyph
            property: "scale"
            to: 1
            duration: Lithic.duration(LithicTokens.motion.hoverIn)
            easing.type: Easing.OutBack
        }
    }

    component Seam: Item {
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        width: LithicTokens.space.s3
        height: 20
        Rectangle {
            anchors.centerIn: parent
            width: 1
            height: parent.height
            color: Lithic.vein
        }
    }
}
