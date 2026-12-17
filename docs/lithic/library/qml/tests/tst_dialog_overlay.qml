import QtQuick
import QtQuick.Controls as C
import QtTest
import Lithic

// a dialog or popover parented to the window's overlay must leave nothing in it: the overlay
// shows while it holds any item, and a shown overlay takes every press in the window
Item {
    id: host
    width: 900
    height: 700

    property int presses: 0

    MouseArea {
        anchors.fill: parent
        onPressed: host.presses++
    }

    Item {
        id: shelf
        width: 10
        height: 10

        Dialog {
            id: nested
            parent: C.Overlay.overlay
            title: "Viewer"
            actions: [{ text: "Close", kind: "quiet" }]
            Item { width: 10; height: 10 }
        }
    }

    Dialog {
        id: outer
        parent: host
        title: "Details"
        actions: [{ text: "Use", kind: "tonal" }]
        Column {
            width: parent.width
            Item { width: 10; height: 10 }
            Dialog {
                id: inner
                parent: C.Overlay.overlay
                title: "Inner"
                Item { width: 10; height: 10 }
            }
        }
    }

    Popover {
        id: popover
        parent: C.Overlay.overlay
        Item { width: 40; height: 40 }
    }

    TestCase {
        name: "DialogOverlay"
        when: windowShown

        function pressReachesThePage() {
            host.presses = 0;
            mouseClick(host, 5, 5);
            return host.presses === 1;
        }

        function test_overlayParentedDialogLeavesNoItemBehind() {
            verify(pressReachesThePage(), "a closed dialog parented to the overlay takes no presses");
            nested.open();
            tryCompare(nested, "opened", true);
            keyClick(Qt.Key_Escape);
            tryCompare(nested, "visible", false);
            verify(!C.Overlay.overlay.visible, "the overlay hides once the dialog has gone");
            verify(pressReachesThePage(), "and the page takes presses again");
        }

        function test_dialogInsideADialogLeavesNoItemBehind() {
            outer.open();
            tryCompare(outer, "opened", true);
            keyClick(Qt.Key_Escape);
            tryCompare(outer, "visible", false);
            verify(!C.Overlay.overlay.visible, "a dialog declared inside another adds nothing to the overlay");
            verify(pressReachesThePage(), "after the outer dialog closes the page takes presses");
        }

        // Material and Adwaita grow the card from 0.8, Fluent from 1.05; the scrim drawn with the
        // card was scaled with it and showed as a dark square box inside the window
        function test_scrimCoversTheWindowWhileTheCardScales() {
            outer.open();
            tryCompare(outer, "opened", true);
            const scrim = outer.background.children[0];
            for (const ratio of [0.8, 1.05]) {
                outer.scale = ratio;
                const from = scrim.mapToItem(host, 0, 0);
                const to = scrim.mapToItem(host, scrim.width, scrim.height);
                fuzzyCompare(from.x, 0, 0.5, "left edge at scale " + ratio);
                fuzzyCompare(from.y, 0, 0.5, "top edge at scale " + ratio);
                fuzzyCompare(to.x, host.width, 0.5, "right edge at scale " + ratio);
                fuzzyCompare(to.y, host.height, 0.5, "bottom edge at scale " + ratio);
            }
            outer.scale = 1;
            keyClick(Qt.Key_Escape);
            tryCompare(outer, "visible", false);
        }

        function test_overlayParentedPopoverLeavesNoItemBehind() {
            verify(!popover.visible);
            verify(pressReachesThePage(), "a closed popover parented to the overlay takes no presses");
        }
    }
}
