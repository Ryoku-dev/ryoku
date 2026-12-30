pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import "look"
import "designs"

Item {
    id: deck

    property real s: 1
    property bool shown: false
    property var cards: []
    property var activeIds: []
    property bool snapping: true
    property string arrangement: "wings"
    property bool canUndoLayout: false
    property string displaySummary: ""
    property int pinnedCount: 0

    signal picked(string id)
    signal snapToggled()
    signal arrangeRequested(string preset)
    signal undoRequested()
    signal unpinRequested()
    signal settingsRequested()
    signal closeRequested()

    // Each design reports how much top and bottom margin cards should clear.
    readonly property real topReserve: loader.item ? loader.item.topReserve : 72 * deck.s
    readonly property real bottomReserve: loader.item ? loader.item.bottomReserve : 48 * deck.s

    property string clock: ""
    readonly property bool polling: deck.visible && deck.shown && !Presence.dark
    readonly property bool showSeconds: deck.polling && !GameBarTone.reduceMotion && GameBarTone.lithic

    function tick() {
        const now = new Date();
        if (deck.showSeconds) {
            const h = ("0" + now.getHours()).slice(-2);
            const m = ("0" + now.getMinutes()).slice(-2);
            const sec = ("0" + now.getSeconds()).slice(-2);
            deck.clock = TimeFormat.is24h ? (h + ":" + m + ":" + sec) : TimeFormat.format(now);
        } else {
            deck.clock = TimeFormat.format(now);
        }
    }

    function pad2(n) {
        return n < 10 ? "0" + n : String(n);
    }

    function syncFeed() {
        Sysinfo.setActive(deck, deck.polling);
        StatsFeed.setActive(deck, deck.polling);
    }

    Component.onCompleted: {
        deck.tick();
        deck.syncFeed();
    }
    Component.onDestruction: {
        Sysinfo.setActive(deck, false);
        StatsFeed.setActive(deck, false);
    }
    onPollingChanged: deck.syncFeed()
    onShownChanged: if (deck.shown) deck.tick()
    onShowSecondsChanged: deck.tick()

    Timer {
        interval: deck.showSeconds ? 1000 : 10000
        running: deck.polling
        repeat: true
        onTriggered: deck.tick()
    }

    Connections {
        target: TimeFormat
        function onIs24hChanged() { deck.tick(); }
        function onFormatLocaleChanged() { deck.tick(); }
    }

    Loader {
        id: loader
        anchors.fill: parent
        sourceComponent: GameBarTone.material ? materialComp
            : GameBarTone.adwaita ? adwaitaComp
            : GameBarTone.fluent ? fluentComp
            : lithicComp
    }

    Component { id: lithicComp; LithicDeck { deck: deck } }
    Component { id: materialComp; MaterialDeck { deck: deck } }
    Component { id: adwaitaComp; AdwaitaDeck { deck: deck } }
    Component { id: fluentComp; FluentDeck { deck: deck } }
}
