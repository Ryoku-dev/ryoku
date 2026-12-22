import QtQuick
import Quickshell
import Lithic
import "Singletons"

// Material's sidebar badges take the reader's colours: one circle for every category, the
// open one in the accent, on 52 rows. Fixed pastel shapes came here once and read as a toy.
ShellRoot {
    FloatingWindow {
        id: win
        implicitWidth: 1280
        implicitHeight: 800
        Hub { id: hub; anchors.fill: parent }

        Component.onCompleted: hub.navigate("ryoku-account", "", true)

        property int attempts: 0
        property var problems: []

        function each(item, visit) {
            visit(item);
            for (const child of item.children)
                each(child, visit);
        }

        // every category line, its badge and that badge's glyph
        function lines() {
            const found = [];
            each(hub, row => {
                if (row.holdsSelection === undefined || row.depth !== 0 || !row.visible)
                    return;
                each(row, badge => {
                    if (badge.fill === undefined || !badge.visible)
                        return;
                    each(badge, glyph => {
                        if (glyph.name === row.glyph && glyph.ink !== undefined)
                            found.push({ row: row, badge: badge, glyph: glyph });
                    });
                });
            });
            return found;
        }

        function check() {
            const out = [];
            const all = lines();
            if (all.length < 10)
                out.push("expected every category line to wear a badge, found " + all.length);
            // paused and signed out: no account line, and its link lands on another page
            if (all.some(line => line.row.text === "Ryoku Account"))
                out.push("the paused Ryoku Account still has a line");
            let open = 0;
            for (const line of all) {
                const name = line.row.text, row = line.row, badge = line.badge;
                const on = row.selected || row.holdsSelection;
                open += on ? 1 : 0;
                if (row.implicitHeight - row.after !== 54)
                    out.push(name + ": line is " + (row.implicitHeight - row.after) + ", want 52 and its 2 gap");
                if (badge.width !== 36 || badge.height !== 36)
                    out.push(name + ": badge is " + badge.width + "x" + badge.height + ", want 36");
                if (badge.cut !== badge.width / 2)
                    out.push(name + ": badge is not a circle");
                if (line.glyph.size !== 20)
                    out.push(name + ": glyph is " + line.glyph.size + ", want 20");
                if (!Qt.colorEqual(badge.fill, on ? Lithic.sel : Lithic.container))
                    out.push(name + ": badge fill " + badge.fill + " is not " + (on ? "the accent" : "the theme's container"));
                if (!Qt.colorEqual(line.glyph.ink, on ? Lithic.onSel : Lithic.containerInk))
                    out.push(name + ": glyph ink " + line.glyph.ink + " does not pair with its badge");
            }
            if (open !== 1)
                out.push("expected one open line, found " + open);
            return out;
        }

        Timer {
            running: true
            repeat: true
            interval: 100
            onTriggered: {
                win.problems = win.check();
                if (win.problems.length === 0)
                    console.log("HUB-SIDEBAR-PASS");
                else if (++win.attempts < 40)
                    return;
                else
                    console.log("HUB-SIDEBAR-FAIL\n" + win.problems.join("\n"));
                Qt.quit();
            }
        }
    }
}
