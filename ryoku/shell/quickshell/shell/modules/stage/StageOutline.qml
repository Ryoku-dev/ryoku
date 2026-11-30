pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// One widget's edit frame: a hairline traced 2 px outside the widget in its
// own corner, the move press over its body and four corner handles. Compose
// frames own pointer input for movable widgets and yield presses over a
// target's direct manipulation handles. The frame drawn here is chrome only;
// the one context bar and readout ride whichever frame is primary, through
// `host.primaryFrame`.
Item {
    id: outline
    anchors.fill: parent

    property rect box: Qt.rect(0, 0, 0, 0)
    property string title: ""
    property bool selected: false
    property bool primary: false
    property bool inputBlocked: false
    // The widget's own corner and the design it draws in, so the frame
    // traces the plate it surrounds.
    property real radius: 0
    property string design: ""
    // Undoes the editor card's shrink: chrome stays at native pixels.
    property real chromeScale: 1
    property var targetItem: null
    // The widget's stage id and the editor's provider, for the context bar.
    property string itemId: ""
    property var provider: null
    // The selection controller: its marquee preview and group drag.
    property var selection: null
    // The overlay that carries the shared context bar (`primaryFrame`).
    property Item host: null
    readonly property bool targetLocked: !!(outline.targetItem
        && outline.targetItem.locked === true)
    property bool lockNotice: false

    signal picked(int modifiers)
    signal settings()
    signal remove()
    // Window coordinates, for the menu surface.
    signal menuRequested(real x, real y)

    visible: outline.box.width > 1 && outline.box.height > 1
    enabled: !outline.inputBlocked

    readonly property bool previewed: !!outline.selection
        && outline.selection.marqueeHits.indexOf(outline.itemId) >= 0
    readonly property bool engaged: outline.selected || bodyHover.hovered || outline.previewed
    readonly property bool moving: (!!outline.targetItem && outline.targetItem.dragging === true)
        || (outline.selected && !!outline.selection && outline.selection.moving)
    readonly property real outset: 2 * outline.chromeScale
    readonly property real hairline: Tokens.border * outline.chromeScale
    readonly property real handleSize: Tokens.s3 * outline.chromeScale
    readonly property real handleHit: Tokens.s5 * outline.chromeScale
    // How far a corner dot reaches past the widget's edge, so chrome placed
    // beside the frame (the context bar) clears it.
    readonly property real handleReach: outline.outset + outline.handleSize / 2

    readonly property bool claims: outline.primary && outline.selected && outline.visible
    function _claim() {
        if (!outline.host)
            return;
        if (outline.claims)
            outline.host.primaryFrame = outline;
        else if (outline.host.primaryFrame === outline)
            outline.host.primaryFrame = null;
    }
    onClaimsChanged: outline._claim()
    onHostChanged: outline._claim()
    Component.onCompleted: outline._claim()
    Component.onDestruction: if (outline.host && outline.host.primaryFrame === outline)
        outline.host.primaryFrame = null

    // Re-raised on every refused press so the bar pulses each time.
    function showLocked() {
        outline.lockNotice = false;
        outline.lockNotice = true;
        lockNoticeTimer.restart();
    }
    onTargetLockedChanged: if (!outline.targetLocked)
        outline.lockNotice = false
    Timer {
        id: lockNoticeTimer
        interval: Tokens.dur(1100)
        onTriggered: outline.lockNotice = false
    }

    CutRect {
        x: outline.box.x - outline.outset
        y: outline.box.y - outline.outset
        width: outline.box.width + outline.outset * 2
        height: outline.box.height + outline.outset * 2
        visible: opacity > 0
        opacity: outline.engaged ? 1 : 0
        design: outline.design
        cut: outline.radius > 0 ? outline.radius + outline.outset : 0
        fill: outline.selected ? Lithic.alpha(Lithic.sel, 0.06) : "transparent"
        strokeWidth: outline.hairline
        strokeColor: outline.selected ? Lithic.sel : Lithic.alpha(Lithic.fg, 0.45)
        ChiselNumberBehavior on opacity {
            duration: outline.engaged ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut
        }
    }

    MouseArea {
        id: bodyArea
        x: outline.box.x
        y: outline.box.y
        width: outline.box.width
        height: outline.box.height
        enabled: !!outline.targetItem
            && typeof outline.targetItem.stageBeginMove === "function"
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        preventStealing: true
        cursorShape: outline.targetLocked ? Qt.ArrowCursor : Qt.SizeAllCursor

        HoverHandler { id: bodyHover }

        onPressed: mouse => {
            if (outline.targetItem
                    && typeof outline.targetItem.stageHandleAt === "function") {
                const handlePoint = bodyArea.mapToItem(
                    outline.targetItem, mouse.x, mouse.y);
                if (outline.targetItem.stageHandleAt(handlePoint) !== "") {
                    mouse.accepted = false;
                    return;
                }
            }
            outline.picked(mouse.modifiers);
            if (mouse.button === Qt.RightButton) {
                const at = bodyArea.mapToItem(null, mouse.x, mouse.y);
                outline.menuRequested(at.x, at.y);
                return;
            }
            if (outline.targetLocked) {
                outline.showLocked();
                return;
            }
            const point = bodyArea.mapToItem(outline.targetItem.parent,
                mouse.x, mouse.y);
            if (outline.targetItem.stageBeginMove(
                    point, mouse.modifiers) === false)
                mouse.accepted = false;
        }
        onPositionChanged: mouse => {
            if (!outline.targetItem
                    || typeof outline.targetItem.stageUpdateMove !== "function")
                return;
            const point = bodyArea.mapToItem(outline.targetItem.parent,
                mouse.x, mouse.y);
            outline.targetItem.stageUpdateMove(point, mouse.modifiers);
        }
        onReleased: mouse => {
            if (outline.targetItem
                    && typeof outline.targetItem.stageEndMove === "function")
                outline.targetItem.stageEndMove(mouse.modifiers);
        }
        onCanceled: {
            if (outline.targetItem
                    && typeof outline.targetItem.stageCancelMove === "function")
                outline.targetItem.stageCancelMove();
        }
        onDoubleClicked: mouse => {
            if (mouse.button === Qt.LeftButton)
                outline.settings();
        }
    }

    // A small dot on each corner of the traced frame, with a 24 px target
    // around it; hidden while the widget moves.
    Repeater {
        model: outline.selected && outline.targetItem
            && outline.targetItem.locked !== true
            && typeof outline.targetItem.stageBeginResize === "function"
                ? ["tl", "tr", "bl", "br"] : []
        delegate: MouseArea {
            id: handleArea
            required property string modelData
            readonly property bool leftSide: handleArea.modelData.indexOf("l") >= 0
            readonly property bool topSide: handleArea.modelData.indexOf("t") >= 0
            readonly property bool lit: handleArea.containsMouse || (!!outline.targetItem
                && outline.targetItem.resizing === true)
            x: outline.box.x - width / 2 + (handleArea.leftSide
                ? -outline.outset : outline.box.width + outline.outset)
            y: outline.box.y - height / 2 + (handleArea.topSide
                ? -outline.outset : outline.box.height + outline.outset)
            width: outline.handleHit
            height: outline.handleHit
            visible: !outline.moving
            acceptedButtons: Qt.LeftButton
            hoverEnabled: true
            preventStealing: true
            cursorShape: handleArea.modelData === "tl" || handleArea.modelData === "br"
                ? Qt.SizeFDiagCursor : Qt.SizeBDiagCursor

            CutRect {
                anchors.centerIn: parent
                width: outline.handleSize
                height: outline.handleSize
                scale: handleArea.containsMouse ? 1.3 : 1
                design: outline.design
                cut: LithicTokens.cut.token * outline.chromeScale
                fill: handleArea.lit ? Lithic.sel : Lithic.fg
                strokeWidth: outline.hairline
                strokeColor: handleArea.lit ? Lithic.fg : Lithic.sel
                ChiselNumberBehavior on scale { duration: LithicTokens.motion.hoverIn }
            }

            onPressed: mouse => {
                outline.picked(mouse.modifiers);
                if (!outline.targetItem
                        || typeof outline.targetItem.stageBeginResize !== "function")
                    return;
                const p = handleArea.mapToItem(outline.targetItem.parent,
                    mouse.x, mouse.y);
                outline.targetItem.stageBeginResize(handleArea.modelData, p,
                    mouse.modifiers);
            }
            onPositionChanged: mouse => {
                if (!handleArea.pressed || !outline.targetItem
                        || typeof outline.targetItem.stageUpdateResize !== "function")
                    return;
                const p = handleArea.mapToItem(outline.targetItem.parent,
                    mouse.x, mouse.y);
                outline.targetItem.stageUpdateResize(p, mouse.modifiers);
            }
            onReleased: {
                if (outline.targetItem
                        && typeof outline.targetItem.stageEndResize === "function")
                    outline.targetItem.stageEndResize();
            }
            onCanceled: {
                if (outline.targetItem
                        && typeof outline.targetItem.stageCancelResize === "function")
                    outline.targetItem.stageCancelResize();
            }
            onDoubleClicked: {
                if (outline.targetItem
                        && typeof outline.targetItem.stageResetScale === "function")
                    outline.targetItem.stageResetScale();
            }
        }
    }
}
