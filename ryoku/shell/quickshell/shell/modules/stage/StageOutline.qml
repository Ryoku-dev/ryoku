pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// Compose-mode frames own pointer input for movable widgets and yield presses
// over a target's direct manipulation handles.
Item {
    id: outline
    anchors.fill: parent

    property rect box: Qt.rect(0, 0, 0, 0)
    property string title: ""
    property bool selected: false
    property bool primary: false
    property bool inputBlocked: false
    property real radius: Tokens.radius
    property real counterScale: 1
    property var targetItem: null
    // The widget's stage id and the editor's provider, for the context bar.
    property string itemId: ""
    property var provider: null
    readonly property bool targetLocked: !!(outline.targetItem
        && outline.targetItem.locked === true)
    property bool lockNotice: false

    signal picked(int modifiers)
    signal settings()
    signal remove()

    visible: outline.box.width > 1 && outline.box.height > 1
    enabled: !outline.inputBlocked

    readonly property bool engaged: outline.selected || frameHover.hovered
    readonly property bool rounded: Lithic.shape.corner === "round"
    readonly property real chromeScale: Math.max(0.1, outline.counterScale)
    readonly property real handleSize: Tokens.s3 * outline.chromeScale
    readonly property real stripGap: Tokens.s2 * outline.chromeScale
    readonly property real stripHeight: contextBar.implicitHeight * outline.chromeScale
    readonly property real stripWidth: contextBar.implicitWidth * outline.chromeScale
    readonly property bool stripBelow: outline.box.y
        < outline.stripHeight + outline.stripGap
    readonly property real stripX: Math.max(0, Math.min(
        outline.box.x + (outline.box.width - outline.stripWidth) / 2,
        outline.width - outline.stripWidth))
    readonly property real stripY: outline.stripBelow
        ? Math.min(outline.height - outline.stripHeight,
            outline.box.y + outline.box.height + outline.stripGap)
        : outline.box.y - outline.stripHeight - outline.stripGap

    function showLocked() {
        outline.lockNotice = true;
        lockNoticeTimer.restart();
        contextBar.pulseLock();
    }
    onTargetLockedChanged: if (!outline.targetLocked)
        outline.lockNotice = false
    Timer {
        id: lockNoticeTimer
        interval: Tokens.dur(1100)
        onTriggered: outline.lockNotice = false
    }

    Rectangle {
        id: frame
        x: outline.box.x
        y: outline.box.y
        width: outline.box.width
        height: outline.box.height
        radius: outline.rounded ? outline.radius : 0
        color: "transparent"
        border.width: Tokens.border
        border.color: outline.selected ? Lithic.gold : Lithic.alpha(Lithic.fg, 0.55)
        opacity: outline.engaged ? 1 : 0
        Behavior on opacity {
            NumberAnimation { duration: Tokens.dur(140); easing.type: Easing.OutCubic }
        }

        HoverHandler { id: frameHover }

        MouseArea {
            id: bodyArea
            anchors.fill: parent
            enabled: !!outline.targetItem
                && typeof outline.targetItem.stageBeginMove === "function"
            acceptedButtons: Qt.LeftButton | Qt.RightButton
            hoverEnabled: true
            preventStealing: true
            cursorShape: outline.targetLocked ? Qt.ArrowCursor
                : outline.targetItem && outline.targetItem.dragging
                    ? Qt.ClosedHandCursor : Qt.OpenHandCursor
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
                    outline.settings();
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
            onDoubleClicked: outline.settings()
        }
    }

    Repeater {
        model: outline.selected && outline.targetItem
            && outline.targetItem.locked !== true
            && typeof outline.targetItem.stageBeginResize === "function"
                ? ["tl", "tr", "bl", "br"] : []
        delegate: Rectangle {
            id: corner
            required property string modelData
            readonly property bool leftSide: corner.modelData.indexOf("l") >= 0
            readonly property bool topSide: corner.modelData.indexOf("t") >= 0
            x: outline.box.x + (corner.leftSide ? -width / 2
                : outline.box.width - width / 2)
            y: outline.box.y + (corner.topSide ? -height / 2
                : outline.box.height - height / 2)
            width: outline.handleSize
            height: outline.handleSize
            radius: outline.rounded ? width / 2 : 1
            color: handleArea.containsMouse || (outline.targetItem
                && outline.targetItem.resizing) ? Lithic.gold : Lithic.fg
            border.width: Tokens.border
            border.color: Lithic.ground
            scale: handleArea.containsMouse ? 1.3 : 1
            Behavior on scale {
                NumberAnimation { duration: Lithic.duration(LithicTokens.motion.hoverIn); easing.type: Easing.OutCubic }
            }

            MouseArea {
                id: handleArea
                anchors.fill: parent
                acceptedButtons: Qt.LeftButton
                hoverEnabled: true
                preventStealing: true
                cursorShape: corner.modelData === "tl" || corner.modelData === "br"
                    ? Qt.SizeFDiagCursor : Qt.SizeBDiagCursor
                onPressed: mouse => {
                    outline.picked(mouse.modifiers);
                    if (!outline.targetItem
                            || typeof outline.targetItem.stageBeginResize !== "function")
                        return;
                    const p = handleArea.mapToItem(outline.targetItem.parent,
                        mouse.x, mouse.y);
                    outline.targetItem.stageBeginResize(corner.modelData, p,
                        mouse.modifiers);
                }
                onPositionChanged: mouse => {
                    if (!outline.targetItem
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

    StageContextBar {
        id: contextBar
        x: outline.stripX
        y: outline.stripY
        transformOrigin: Item.TopLeft
        scale: outline.chromeScale
        shown: outline.selected && outline.primary
        itemId: outline.itemId
        title: outline.title
        targetItem: outline.targetItem
        provider: outline.provider
        lockNotice: outline.lockNotice
        onSettings: outline.settings()
        onRemove: outline.remove()
    }

    Rectangle {
        visible: outline.targetItem && outline.targetItem.resizing === true
        x: Math.max(0, Math.min(outline.width - width,
            outline.box.x + outline.box.width - width))
        y: outline.stripBelow
            ? Math.max(0, outline.box.y - height - outline.stripGap)
            : Math.min(outline.height - height,
                outline.box.y + outline.box.height + outline.stripGap)
        width: sizeText.implicitWidth + Tokens.s3 * 2 * outline.chromeScale
        height: Tokens.s6 * outline.chromeScale
        radius: Tokens.radius * outline.chromeScale
        color: Tokens.bone

        Text {
            id: sizeText
            anchors.centerIn: parent
            text: Math.round((outline.targetItem
                && outline.targetItem.effectiveScale !== undefined
                    ? outline.targetItem.effectiveScale : 1) * 100) + "%"
            color: Tokens.inkOnBone
            font.family: Tokens.mono
            font.pixelSize: Tokens.fMicro * outline.chromeScale
            font.weight: Font.DemiBold
        }
    }
}
