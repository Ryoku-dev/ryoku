pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components/about"

// what the card editor's tabs ask of Settings, given by the studio: the layer their dialogs and
// notices stand on, confirmations, change notices with their Undo, a way to the Settings pages
// they link to, and the fresh still an online card publishes. It lies over the whole window
Item {
    id: host

    // the studio's own sections; a link to one opens it here, any other page opens Settings
    property var sections: []
    signal sectionRequested(string section)

    readonly property Item overlayItem: host
    // the editor's Home preview draws Home as Settings shows it at Settings' smallest size
    readonly property string sizeClass: "expanded"
    readonly property bool wide: true
    readonly property string lastSection: ""
    // how much of the window's foot the newest notice covers
    readonly property real noticeInset: placards.cards.length > 0 && placards.cards[0]
        ? placards.cards[0].height + LithicTokens.space.s4 : 0

    function navigate(target) {
        if (host.sections.indexOf(target) >= 0)
            host.sectionRequested(target);
        else
            Spawn.run(["ryoku-shell", "hub", "open", target]);
    }

    // a confirmation over the whole window: yes() on Confirm, no() on anything else; with
    // options.timeout (seconds) it counts down and answers no by itself
    function confirm(options, yes, no) {
        confirmLoader.active = true;
        var d = confirmLoader.item;
        d.title = options.title || "";
        d.lead = options.text || "";
        d.actionText = options.actionText || I18n.tr("Confirm");
        d.cancelText = options.cancelText || I18n.tr("Cancel");
        d.destructive = options.destructive !== false;
        d.requiredName = options.requiredName || "";
        d.yes = yes || null;
        d.no = no || null;
        d.remaining = options.timeout > 0 ? Math.round(options.timeout) : 0;
        d.reset();
        d.open();
        if (d.remaining > 0)
            countdown.restart();
    }

    // one line about what just happened, with a way back when action is given
    function say(message, actionText, action) {
        saying.message = message;
        saying.actionText = actionText || "";
        saying.act = action || null;
        saying.open();
    }
    Placard {
        id: saying
        property var act: null
        onActionTriggered: if (saying.act) saying.act()
    }

    // the desktop service unreachable for a few seconds (a short gap at start is normal)
    property bool serviceDown: false
    Timer {
        interval: 3000
        running: !Bus.connected
        onTriggered: host.serviceDown = true
    }
    Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected)
                host.serviceDown = false;
        }
    }

    // the badge's status is read fresh while the studio shows, as it is while Settings does; an
    // online card with a custom picture publishes a still of the card, rendered here
    Binding { target: Badge; property: "settingsOpen"; value: host.visible }
    CardShare {
        id: badgeCapture
        hub: host
        onCaptured: path => Badge.publish(path)
        onCaptureFailed: reason => Badge.captureFailed(reason)
    }
    Connections {
        target: Badge
        function onCaptureRequested() { badgeCapture.take("sync"); }
    }

    Connections {
        target: Changes
        function onAnnounced(entry) { placards.announce(entry); }
        function onUndone(entry) {
            var key = Changes.keyOf(entry.bind);
            placards.cards.filter(p => p.key === key).forEach(p => p.close());
        }
    }

    // made the first time something asks for a confirmation
    Loader {
        id: confirmLoader
        active: false
        sourceComponent: Component {
            Confirm {
                id: confirmDialog
                property var yes: null
                property var no: null
                property string lead: ""
                property int remaining: 0
                overlayParent: host
                text: confirmDialog.remaining > 0
                    ? (confirmDialog.lead.length > 0 ? confirmDialog.lead + " " : "")
                      + I18n.tr("Reverting in %1 s.").replace("%1", confirmDialog.remaining)
                    : confirmDialog.lead
                function answer(accepted) {
                    countdown.stop();
                    var run = accepted ? confirmDialog.yes : confirmDialog.no;
                    confirmDialog.yes = null;
                    confirmDialog.no = null;
                    if (run)
                        run();
                }
                onConfirmed: confirmDialog.answer(true)
                onCancelled: confirmDialog.answer(false)
                // Escape or the scrim close it without a button
                onOpenedChanged: {
                    if (!confirmDialog.opened && (confirmDialog.yes || confirmDialog.no))
                        confirmDialog.answer(false);
                }
            }
        }
    }

    Timer {
        id: countdown
        interval: 1000
        repeat: true
        onTriggered: {
            var d = confirmLoader.item;
            d.remaining--;
            if (d.remaining <= 0) {
                d.answer(false);
                d.close();
            }
        }
    }

    Item {
        id: placards
        anchors.fill: parent
        property var cards: []

        // newest at the foot; a drag on one setting updates its own notice, while discrete
        // changes (those with a notice of their own) each get a card
        function announce(entry) {
            var key = Changes.keyOf(entry.bind);
            var top = placards.cards.length > 0 ? placards.cards[0] : null;
            if (top && top.key === key && !entry.notice && !top.entry.notice) {
                top.entry = entry;
                top.open();
                return;
            }
            var stale = entry.notice ? [] : placards.cards.filter(p => p.key === key && !p.entry.notice);
            var keep = [placardComponent.createObject(placards, { entry: entry, key: key })]
                .concat(placards.cards.filter(p => stale.indexOf(p) < 0));
            var drop = stale.concat(keep.slice(Lithic.style.size.placardStackCount));
            placards.cards = keep.slice(0, Lithic.style.size.placardStackCount);
            for (var i = 0; i < placards.cards.length; i++)
                placards.cards[i].stackIndex = i;
            for (var j = 0; j < drop.length; j++)
                drop[j].close();
            placards.cards[0].open();
        }

        function closed(card) {
            if (placards.cards.indexOf(card) >= 0) {
                placards.cards = placards.cards.filter(p => p !== card);
                for (var i = 0; i < placards.cards.length; i++)
                    placards.cards[i].stackIndex = i;
            }
            card.destroy();
        }
    }

    Component {
        id: placardComponent
        Placard {
            id: card
            property var entry: null
            property string key: ""
            message: !card.entry ? "" : card.entry.notice ? card.entry.notice
                : I18n.tr("%1 changed").replace("%1", I18n.tr(card.entry.label))
            autoDismiss: true
            actionText: I18n.tr("Undo")
            onActionTriggered: Changes.undoEntry(card.entry)
            onClosed: placards.closed(card)
        }
    }
}
