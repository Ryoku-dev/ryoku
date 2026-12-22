pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// The desktop's one right-click menu: a Lithic Popover holding a Lithic Menu,
// opened at the pointer on the desktop's Overlay menu surface, so it wears the
// four styles and carries Lithic's keys (arrows, Home/End, Enter, Esc).
// Callers hand in rows ({ label, glyph, shortcut, checked, danger, divider,
// disabled }); a row runs `run`, opens `sub` (a second Popover beside it, also
// reached with Right and left with Left) or opens `dialog` ({ title, body })
// in a Lithic Dialog for a body a menu cannot hold. An action runs once the
// menu has closed, so whatever it opens never meets the menu's keyboard.
Item {
    id: host

    anchors.fill: parent

    // The host surface is mapped and takes keys only while this is true.
    readonly property bool showing: host._opening || host._handoff || pop.visible || sub.visible || dialog.visible

    // The menu is on its way out and nothing follows it.
    readonly property bool leaving: pop.visible && pop._toReveal === 0
        && !host._opening && !host._handoff && !dialog.visible

    property bool _opening: false
    // Held from the menu closing until its dialog is open. The menu hides
    // before `closed` fires, and without this `showing` dips, the surface
    // unmaps and the dialog opens with no window, so it never shows (#1164).
    property bool _handoff: false
    property var rows: []
    property var subRows: []
    property int subIndex: -1
    property var _after: null

    function openAt(items, x, y) {
        dialog.close();
        sub.close();
        host._after = null;
        host._handoff = false;
        host.rows = items;
        point.x = x;
        point.y = y;
        // Map the surface first; the popover opens once it is live.
        host._opening = true;
        Qt.callLater(host._open);
    }
    // An unmapped surface has no window yet, and a popup opened without one is
    // dropped; wait until the surface is live (the handlers below retry). The
    // popup opens before `_opening` clears, so `showing` never dips to false
    // and unmaps the surface under it.
    function _open() {
        const win = host.Window.window;
        if (!win || !win.visible)
            return;
        if (host.rows.length > 0)
            pop.open();
        host._opening = false;
    }
    Window.onWindowChanged: if (host._opening) Qt.callLater(host._open)
    Connections {
        target: host.Window.window
        ignoreUnknownSignals: true
        function onVisibleChanged() {
            if (host._opening)
                Qt.callLater(host._open);
        }
    }
    function close() {
        host._opening = false;
        host._handoff = false;
        sub.close();
        pop.close();
        dialog.close();
    }

    // the menu is as wide as its longest row, so a label never gives way to its shortcut
    readonly property real _widest: {
        const size = Lithic.style.size;
        return Math.max(0, ...host.rows.filter(row => !row.divider).map(row => Math.ceil(size.menuInset * 2
            + size.menuIcon + size.menuIconGap + labelMetrics.advanceWidth(row.label || "")
            + (row.shortcut ? size.menuShortcutGap + shortcutMetrics.advanceWidth(row.shortcut) : 0)) + 1));
    }
    FontMetrics { id: labelMetrics; font: labelFace.font }
    FontMetrics { id: shortcutMetrics; font: shortcutFace.font }
    Label { id: labelFace; visible: false; typeRole: "label" }
    Label { id: shortcutFace; visible: false; typeRole: "monoSm" }

    function _activate(index, inSub) {
        const entry = (inSub ? host.subRows : host.rows)[index];
        if (!entry || entry.divider || entry.disabled)
            return;
        if (entry.sub && !inSub) {
            host._openSub(index, false);
            return;
        }
        host._handoff = !!entry.dialog;
        host._after = entry.dialog
            ? () => { host._openDialog(entry.dialog); host._handoff = false; }
            : (typeof entry.run === "function" ? entry.run : null);
        sub.close();
        pop.close();
    }
    function _openSub(index, fromKeys) {
        let offset = menu.topPadding;
        for (let i = 0; i < index; ++i)
            offset += (host.rows[i].divider ? LithicTokens.size.hairline : Lithic.style.size.menuItem)
                + Lithic.style.size.menuItemGap;
        subAnchor.x = pop.x;
        subAnchor.y = pop.y + offset;
        subAnchor.width = pop.width;
        host.subIndex = index;
        host.subRows = host.rows[index].sub;
        sub.keysOpened = fromKeys;
        sub.open();
    }
    function _openDialog(spec) {
        dialog.title = spec.title || "";
        dialogBody.sourceComponent = spec.body || null;
        dialog.open();
    }

    // A first open lands before the surface has its size; place again once it does.
    onWidthChanged: if (pop.visible) pop.placeAtAnchor()
    onHeightChanged: if (pop.visible) pop.placeAtAnchor()

    Item {
        id: point
        width: 1
        height: 1
    }

    Popover {
        id: pop
        anchorItem: point
        menuFocus: false
        onOpened: menu.focusItem(-1, false)
        onAboutToHide: sub.close()
        onClosed: {
            const after = host._after;
            host._after = null;
            if (after)
                after();
        }

        Menu {
            id: menu
            menuWidth: Math.max(Lithic.style.size.menuWidthMin + Lithic.style.size.menuIcon * 2, host._widest)
            items: host.rows
            onTriggered: index => host._activate(index, false)
            Keys.onRightPressed: {
                const entry = host.rows[menu.focusedIndex];
                if (entry && entry.sub && !entry.disabled)
                    host._openSub(menu.focusedIndex, true);
            }
        }
    }

    Item {
        id: subAnchor
        height: Lithic.style.size.menuItem
    }

    // Its own parent, so opening it does not close the menu it belongs to.
    Item {
        anchors.fill: parent

        Popover {
            id: sub
            anchorItem: subAnchor
            placementSide: "right"
            onClosed: if (pop.opened) menu.focusItem(host.subIndex, sub.keysOpened)

            Menu {
                id: subMenu
                menuWidth: Lithic.style.size.menuWidthMin
                items: host.subRows
                onTriggered: index => host._activate(index, true)
                Keys.onLeftPressed: sub.close()
            }
        }
    }

    Dialog {
        id: dialog
        actions: [{ text: I18n.tr("Done") }]
        onClosed: dialogBody.sourceComponent = null

        Loader {
            id: dialogBody
            width: parent ? parent.width : 0
        }
    }
}
