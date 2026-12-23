import QtQuick
import QtQuick.Controls as C
import QtTest
import Lithic

Item {
    id: host
    width: 1280
    height: 800

    AppFrame {
        id: frame
        anchors.fill: parent
        destinations: [{ label: "Appearance", glyph: "palette" }, { label: "Desktop", glyph: "dashboard" },
                       { label: "Updates", glyph: "system_update" }]
        showNew: false
        footIndex: 2
        compactBar: false
        Item { anchors.fill: parent }
    }

    function ringOf(item) {
        const kids = item ? item.children || [] : [];
        for (let i = 0; i < kids.length; ++i) {
            if (kids[i].keyboardFocusVisible !== undefined && kids[i].outset !== undefined)
                return kids[i];
            const inner = ringOf(kids[i]);
            if (inner)
                return inner;
        }
        return null;
    }

    function named(item, name) {
        const kids = item ? item.children || [] : [];
        for (let i = 0; i < kids.length; ++i) {
            if (kids[i].Accessible.name === name && kids[i].clicked !== undefined)
                return kids[i];
            const inner = named(kids[i], name);
            if (inner)
                return inner;
        }
        return null;
    }

    function railOf(item) {
        const kids = item ? item.children || [] : [];
        for (let i = 0; i < kids.length; ++i) {
            if (kids[i].destinationTriggered !== undefined && kids[i].currentIndex !== undefined)
                return kids[i];
            const inner = railOf(kids[i]);
            if (inner)
                return inner;
        }
        return null;
    }

    Rail { id: alone; visible: false }

    TestCase {
        name: "RailFocus"
        when: windowShown

        function test_rail_lies_on_the_side() {
            verify(Qt.colorEqual(alone.background.color, Lithic.planes().side));
            verify(!Qt.colorEqual(Lithic.planes().side, Lithic.planes().pane));
        }

        function test_newButtonClosesItsOwnMenu() {
            frame.showNew = true;
            try {
                const button = host.named(host.railOf(frame), "New");
                verify(button && button.visible);
                mouseClick(button);
                tryCompare(button, "menuOpen", true);
                mouseClick(button);
                tryVerify(() => !host.C.Overlay.overlay.visible, 1500);
                compare(button.menuOpen, false);
                tryVerify(() => button.activeFocus);
            } finally {
                frame.showNew = false;
            }
        }

        function test_tabShowsTheRingOnEveryDestination() {
            const seen = [];
            for (let step = 0; step < 10; ++step) {
                keyClick(Qt.Key_Tab);
                const focused = host.Window.activeFocusItem;
                if (!focused || !focused.Accessible.name)
                    continue;
                const ring = host.ringOf(focused.background) || host.ringOf(focused);
                verify(ring !== null, focused.Accessible.name + " has a focus ring");
                verify(ring.visible, "Tab shows the ring on " + focused.Accessible.name);
                seen.push(focused.Accessible.name);
            }
            verify(seen.indexOf("Appearance") >= 0 && seen.indexOf("Updates") >= 0,
                   "Tab reached the destinations: " + seen.join(", "));
        }

        function test_railFollowsTheFrameAfterAPick() {
            const rail = host.railOf(frame);
            const desktop = host.named(rail, "Desktop");
            verify(desktop !== null, "the rail has a Desktop destination");
            desktop.forceActiveFocus(Qt.TabFocusReason);
            keyClick(Qt.Key_Space);
            compare(frame.currentDestination, 1, "the pick reaches the frame");
            frame.currentDestination = 2;
            compare(rail.currentIndex, 2, "navigation after a pick still moves the rail");
            mouseClick(host.named(rail, "Appearance"));
            compare(frame.currentDestination, 0);
            frame.currentDestination = 1;
            compare(rail.currentIndex, 1, "navigation after a pointer pick moves the rail too");
        }

        function test_returnGoesToAFocusedDestination() {
            const rail = host.railOf(frame);
            host.named(rail, "Updates").forceActiveFocus(Qt.TabFocusReason);
            keyClick(Qt.Key_Return);
            compare(frame.currentDestination, 2, "Return picks the focused destination");
            host.named(rail, "Desktop").forceActiveFocus(Qt.TabFocusReason);
            keyClick(Qt.Key_Enter);
            compare(frame.currentDestination, 1, "so does the keypad Enter");
        }

        function test_tileContentSitsInTheMiddleOfItsTile() {
            const rail = host.railOf(frame);
            for (const name of ["Appearance", "Updates"]) {
                const tile = host.named(rail, name);
                verify(tile !== null, name + " tile");
                let glyph = null, label = null;
                (function walk(item) {
                    for (const kid of item.children || []) {
                        if (kid.name !== undefined && kid.size !== undefined && !glyph)
                            glyph = kid;
                        if (kid.typeRole === "caption" && !label)
                            label = kid;
                        walk(kid);
                    }
                })(tile.contentItem);
                verify(glyph !== null && label !== null, name + " draws a glyph and a label");
                const top = glyph.mapToItem(tile, 0, 0).y;
                const bottom = label.mapToItem(tile, 0, label.height).y;
                verify(Math.abs(top - (tile.height - bottom)) <= 1,
                       name + " is centred in its tile: " + top + " above, " + (tile.height - bottom) + " below");
            }
        }
    }
}
