pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// chapter 5, the desktop: the window managers this edition runs stand as full-height
// posters across the twelve columns, each a live schematic of how it arranges windows
// (Hyprland splits, niri scrolls). The chosen poster draws at full contrast and wears locked
// sel brackets; the other stands dim and brightens under the pointer. A click or the arrows
// choose
Item {
    id: page

    required property var host
    required property int panelIndex

    property string kanji: "形"
    property string title: T.tr("Desktop")
    property string lead: page.compositors.length > 1
        ? T.tr("Two ways to arrange your windows")
        : T.tr("How your windows are arranged")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts || ({})
    readonly property var compositors: page.facts.choices && Array.isArray(page.facts.choices.compositor)
        ? page.facts.choices.compositor : []

    readonly property string chosen: String(Installer.answers.compositor || "")
    readonly property int chosenIndex: page.indexOf(page.compositors, page.chosen)

    focus: true

    function indexOf(list, id) {
        for (let i = 0; i < list.length; i++) {
            if (String(list[i].id) === id)
                return i;
        }
        return -1;
    }

    // each window manager's schematic, named by its layout: a strip of scrolling
    // columns, or tiles split in two (dwindle) for any window manager not listed
    readonly property var schematics: ({ "niri": "scroll" })
    function modeFor(id) {
        return page.schematics[id] || "dwindle";
    }

    function enter() {
        head.enter();
        // uneven stagger: the first plate, then the second a little later
        const delays = [90, 160, 215];
        for (let i = 0; i < posters.count; i++) {
            const p = posters.itemAt(i);
            if (p)
                p.enter(delays[Math.min(i, delays.length - 1)] + Math.max(0, i - 2) * 50);
        }
    }

    function leave() {
    }

    function choose(id) {
        if (id && id !== page.chosen)
            Installer.set("compositor", id);
    }

    function step(by) {
        const n = page.compositors.length;
        if (n === 0)
            return;
        const from = page.chosenIndex < 0 ? 0 : page.chosenIndex;
        const to = Math.max(0, Math.min(n - 1, from + by));
        page.choose(String(page.compositors[to].id));
    }

    Keys.onPressed: event => {
        if (!page.host.current)
            return;
        if (event.key === Qt.Key_Left || event.key === Qt.Key_Up) {
            page.step(-1);
            event.accepted = true;
        } else if (event.key === Qt.Key_Right || event.key === Qt.Key_Down) {
            page.step(1);
            event.accepted = true;
        }
    }

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 8)
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    // ───────────── the posters ─────────────

    Item {
        id: deck
        x: page.host.col(1)
        y: page.host.safeTop + Math.round(120 * page.u)
        width: page.host.span(1, 12)
        height: Math.max(0, page.host.safeBottom - deck.y)

        readonly property int n: Math.max(1, page.compositors.length)

        // two posters sit on the grid's halves (columns 1-6 and 7-12); more share it evenly
        function posterX(i) {
            if (deck.n === 2)
                return i === 0 ? 0 : page.host.col(7) - page.host.col(1);
            return Math.round(i * (deck.width + page.host.gutter) / deck.n);
        }
        function posterWidth(i) {
            if (deck.n === 2)
                return page.host.span(i === 0 ? 1 : 7, i === 0 ? 6 : 12);
            return Math.round((deck.width + page.host.gutter) / deck.n - page.host.gutter);
        }

        Repeater {
            id: posters
            model: page.compositors

            Poster {
                id: poster
                required property int index
                required property var modelData

                x: deck.posterX(poster.index)
                width: deck.posterWidth(poster.index)
                height: deck.height
                unit: page.u
                ambient: page.host.ambient && page.host.current
                mode: page.modeFor(String(poster.modelData.id))
                name: String(poster.modelData.label || poster.modelData.id)
                line: String(poster.modelData.detail || "")
                tag: String(poster.modelData.id).toUpperCase()
                number: poster.index + 1
                total: page.compositors.length
                chosen: poster.index === page.chosenIndex
                onPicked: page.choose(String(poster.modelData.id))
            }
        }
    }
}
