import QtQuick
import QtQuick.Layouts
import Lithic

// A scrolling column of the tab, kept to a readable width.
Item {
    id: root

    default property alias content: column.data
    readonly property real unit: Lithic.scaleOf(root)
    readonly property real gutter: LithicTokens.space.s4 * unit

    function scrollBy(distance) {
        scroll.contentY = Math.max(0, Math.min(Math.max(0, scroll.contentHeight - scroll.height), scroll.contentY + distance));
    }

    function toTop() {
        scroll.contentY = 0;
    }

    // Tab can walk below the fold; what it lands on comes into view
    function reveal(item) {
        for (let at = item; at; at = at.parent) {
            if (at !== column)
                continue;
            const y = item.mapToItem(column, 0, 0).y + column.y;
            if (y < scroll.contentY)
                scrollBy(y - gutter - scroll.contentY);
            else if (y + item.height > scroll.contentY + scroll.height)
                scrollBy(y + item.height + gutter - scroll.contentY - scroll.height);
            return;
        }
    }

    Connections {
        target: root.Window.window
        enabled: root.visible
        function onActiveFocusItemChanged() { root.reveal(root.Window.window.activeFocusItem); }
    }

    Flickable {
        id: scroll
        anchors.fill: parent
        contentWidth: width
        contentHeight: column.implicitHeight + 2 * column.y
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        ColumnLayout {
            id: column
            x: Math.max(root.gutter, Math.round((scroll.width - width) / 2))
            y: LithicTokens.space.s4 * root.unit
            width: Math.min(860 * root.unit, scroll.width - 2 * root.gutter)
            spacing: LithicTokens.space.s4 * root.unit
        }
    }
    ScrollRail {
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        width: implicitWidth
        flickable: scroll
    }
}
