import QtQuick

// a grid of same-sized cards that makes only the ones in sight. It stands as tall as every card
// would, so the page around it scrolls as usual; inside, a view the height of the page's
// viewport follows the scroll and reuses its cards, so an item with seventy presets opens as
// fast as one with seven. Without a viewport it makes every card
Item {
    id: root

    property var model: []
    property Component delegate: null
    // the page's scrolling view; the window follows it
    property Flickable viewport: null
    property int columns: 1
    // a card's height; the gap below and beside each card is spacing
    property real cardHeight: 100
    property real spacing: 0

    readonly property int count: Array.isArray(root.model) ? root.model.length : 0
    readonly property int rows: Math.ceil(root.count / Math.max(1, root.columns))
    readonly property real step: root.cardHeight + root.spacing

    implicitHeight: root.rows > 0 ? root.rows * root.step - root.spacing : 0

    // where this grid starts in the viewport's content; the bindings it reads change when the
    // page scrolls or anything above it grows
    readonly property real startY: {
        if (!root.viewport)
            return 0;
        root.viewport.contentY;
        root.viewport.contentHeight;
        root.y;
        return root.mapToItem(root.viewport.contentItem, 0, 0).y;
    }
    // the part of the grid in sight, a card's height wider each way; nothing while it is out of sight
    readonly property real seenTop: root.viewport ? Math.max(0, root.viewport.contentY - root.startY - root.step) : 0
    readonly property real seenBottom: root.viewport
        ? Math.min(root.height, root.viewport.contentY + root.viewport.height - root.startY + root.step)
        : root.height
    readonly property real windowY: root.seenTop
    // the page lays its sections out after they are made; until a frame has passed every grid reads
    // as standing at the top, so none makes cards before it knows where it stands
    property bool placed: false
    readonly property real windowHeight: root.placed ? Math.max(0, root.seenBottom - root.seenTop) : 0
    FrameAnimation {
        running: !root.placed
        onTriggered: root.placed = true
    }

    // the view moves its content itself when its model changes, so the window is put back each time
    onWindowYChanged: grid.contentY = root.windowY

    GridView {
        id: grid
        width: root.width + root.spacing
        y: root.windowY
        height: root.windowHeight
        visible: root.windowHeight > 0
        interactive: false
        boundsBehavior: Flickable.StopAtBounds
        reuseItems: true
        cacheBuffer: 0
        cellWidth: Math.floor(grid.width / Math.max(1, root.columns))
        cellHeight: root.step
        model: root.model
        delegate: root.delegate
        Component.onCompleted: grid.contentY = root.windowY
        onContentYChanged: {
            if (grid.contentY !== root.windowY)
                grid.contentY = root.windowY;
        }
    }
}
