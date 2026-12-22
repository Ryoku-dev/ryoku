import QtQuick
import Quickshell
import "menu"

// Desktop right-click "Add app" (#1164): the menu closes, then its dialog
// opens. The surface is mapped only while `showing` is true, and an unmapped
// layer surface loses its window, so `showing` must not dip in between.
// Then: a submenu opens level with its own row, the menu stays inside the
// window however low the press, and a closing menu says it is leaving.
ShellRoot {
    id: root

    property bool armed: false
    property bool dipped: false

    function fail(msg) { console.log("DESKTOP-MENU-DIALOG-PROBE-FAIL: " + msg); Qt.quit(); }

    // the menu's own popover, then its submenu's
    function popovers(item) {
        const out = [];
        for (const thing of item.data) {
            if (thing.lithicPopoverMarker)
                out.push(thing);
            else if (thing.data !== undefined && thing.actions === undefined)
                out.push(...root.popovers(thing));
        }
        return out;
    }
    function rowNamed(item, text) {
        if (item.text === text && item.triggered !== undefined)
            return item;
        for (const child of item.children) {
            const hit = root.rowNamed(child, text);
            if (hit)
                return hit;
        }
        return null;
    }

    Component { id: body; Item { implicitHeight: 40 } }

    FloatingWindow {
        id: win
        implicitWidth: 600
        implicitHeight: 500
        visible: true

        DesktopPopupMenu {
            id: menu
            onShowingChanged: if (root.armed && !menu.showing) root.dipped = true
        }
    }

    Timer {
        id: step
        property int phase: 0
        property int ticks: 0
        interval: 100; running: true; repeat: true
        onTriggered: {
            ticks += 1;
            if (phase === 0) {
                menu.openAt([{ label: "Add app", dialog: { title: "Add app", body: body } }], 10, 10);
                phase = 1; ticks = 0;
            } else if (phase === 1) {
                if (menu.showing && !menu._opening) {
                    root.armed = true;
                    menu._activate(0, false);
                    phase = 2; ticks = 0;
                } else if (ticks > 30) {
                    root.fail("the menu never opened");
                }
            } else if (phase === 2 && ticks > 15) {
                if (root.dipped)
                    return root.fail("showing dipped between the menu closing and the dialog opening");
                if (!menu.showing)
                    return root.fail("nothing is showing after the hand-off");
                if (menu._handoff)
                    return root.fail("the hand-off never finished, so the dialog did not open");
                root.armed = false;
                menu.openAt([{ label: "One" }, { divider: true }, { label: "Two" }, { label: "Three" },
                    { label: "Four", sub: [{ label: "Inner" }] }], 10, win.height - 20);
                phase = 3; ticks = 0;
            } else if (phase === 3 && ticks > 10) {
                const [pop, sub] = root.popovers(menu);
                if (pop.y < 0 || pop.y + pop.height > win.height)
                    return root.fail("a low press put the menu outside the window: " + pop.y + "+" + pop.height);
                if (menu.leaving)
                    return root.fail("an open menu says it is leaving");
                const row = root.rowNamed(pop.contentItem, "Four");
                if (!row)
                    return root.fail("no row called Four");
                menu._openSub(4, false);
                const want = row.mapToItem(menu, 0, 0).y;
                if (Math.abs(sub.anchorItem.y - want) > 1)
                    return root.fail("the submenu hangs at " + sub.anchorItem.y + ", its row at " + want);
                menu.close();
                if (root.popovers(menu)[0].visible && !menu.leaving)
                    return root.fail("a closing menu still takes the pointer");
                console.log("DESKTOP-MENU-DIALOG-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
