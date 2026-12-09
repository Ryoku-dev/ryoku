import QtQuick
import Quickshell
import "typing" as Typing

ShellRoot {
    id: root

    property var values: ({ "typing.keyboard.fingerGuide": true, "typing.sounds.enabled": false })
    property int step: 0

    QtObject {
        id: kitStub
        function get(key, fallback) { return root.values[key] !== undefined ? root.values[key] : fallback; }
        function set(key, value) { root.values[key] = value; }
    }

    FloatingWindow {
        implicitWidth: 1100
        implicitHeight: 900
        visible: true

        Typing.TypingTab {
            id: tab
            anchors.fill: parent
            kit: kitStub
            current: true
        }
    }

    function require(condition, label) {
        if (!condition)
            throw new Error("TYPING-SETTINGS-PROBE-FAIL " + label);
    }

    function find(item, matches, found) {
        if (matches(item))
            found.push(item);
        for (let index = 0; index < item.children.length; index++)
            root.find(item.children[index], matches, found);
        return found;
    }

    function first(item, matches) {
        return root.find(item, matches, [])[0] ?? null;
    }

    function content() {
        return root.first(tab, item => item !== tab && item.section !== undefined && item.focusPulse !== undefined);
    }

    function checkCards(page) {
        const cards = root.find(page, item => item.headerH !== undefined && item.collapsible !== undefined, []);
        root.require(cards.length === 4, "the page has four setting cards");
        for (const card of cards) {
            const rows = root.find(card, item => item.controlWidth !== undefined && item.label !== undefined, []);
            root.require(rows.length > 0, card.title + " has rows");
            root.require(card.height > card.headerH, card.title + " is taller than its header");
            for (const row of rows)
                root.require(row.width === card.width, card.title + " row \"" + row.label + "\" spans the card");
        }
    }

    Timer {
        interval: 300
        repeat: true
        running: true
        onTriggered: {
            const page = root.content();
            if (!page)
                return;
            switch (root.step++) {
            case 0:
                tab.railCurrent = "settings";
                break;
            case 1: {
                const settings = root.first(page, item => item.soundPacks !== undefined && item.baseLanguages !== undefined);
                root.checkCards(settings);
                const preview = root.first(settings, item => item.selectedKey !== undefined);
                preview.selectedKey = 3;
                root.first(preview, item => item.text === "Cancel" && item.act !== undefined).act();
                root.require(tab.railCurrent === "settings" && page.section === "settings",
                    "the finger guide editor stays on the settings page");
                tab.railCurrent = "history";
                break;
            }
            case 2:
                root.require(page.section === "history", "the page still follows the rail after editing a finger");
                tab.railCurrent = "stats";
                break;
            case 3:
                root.require(page.section === "stats", "every rail item still opens its page");
                console.log("TYPING-SETTINGS-PROBE-PASS");
                Qt.quit();
                break;
            }
        }
    }
}
