import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import ".."
import "../Singletons"
import "../components"
import "../components/notifications"
import "../components/shells"
import "../schema/notifications.js" as Schema
import "../ShellIndex.js" as ShellIndex

// the notification card and pop-up designs, and what notifications show
Item {
    id: root

    required property var hub

    Component.onCompleted: Changes.ensureStore("dnd", Qt.resolvedUrl("../components/notifications/DndStore.qml"))

    function focusRow(rowId) {
        page.focusRow(rowId);
    }

    // the effective bar style in use (falling back when the saved style is
    // missing, unprepared, or installed without its bar part)
    readonly property var styleItem: {
        var id = String(Settings.get("barStyle") || "") || shells.index.fallback;
        var item = ShellIndex.item(shells.index, id);
        if (!item || item.prepared === false
                || (item.parts !== undefined && String(item.entry || "") === ""))
            return ShellIndex.item(shells.index, shells.index.fallback);
        return item;
    }
    function styleOwns(surface) {
        var item = root.styleItem;
        if (!item || !Array.isArray(item.owns) || item.owns.indexOf(surface) < 0)
            return false;
        var key = String((item.ownsSetting || {})[surface] || "");
        return key === "" || Settings.get(key) !== false;
    }
    function ownerNote(surface) {
        if (!root.styleOwns(surface))
            return "";
        var name = root.styleItem.name || root.styleItem.id;
        return surface === "osd"
            ? I18n.tr("%1 draws its own pop-ups, so the design here shows when you use another bar style.").arg(name)
            : I18n.tr("%1 draws its own notifications, so the design here shows when you use another bar style.").arg(name);
    }

    // who hides Ryoku's notification cards, "" when the shell draws them: the
    // condition of NotificationColumn's `visible`, so an active style that owns
    // notifications wins even when a notification card is also selected
    function bannerOwner() {
        var full = ShellIndex.item(shells.index, String(Settings.get("subshell") || ""));
        if (full && full.subshellEntry && full.prepared !== false && (full.subshellOwns || []).indexOf("notifications") >= 0) {
            var key = String((full.ownsSetting || {}).notifications || "");
            if (key === "" || Settings.get(key) !== false)
                return full.name || full.id;
        }
        if (root.styleOwns("notifications"))
            return root.styleItem.name || root.styleItem.id;
        return "";
    }

    // the connected displays by name, plus a saved one that is unplugged, so the
    // control still says what was chosen
    function screenRow(row) {
        var options = row.options.slice();
        var known = options.map(o => o.value);
        Quickshell.screens.forEach(screen => {
            var name = String(screen.name || "");
            if (name === "" || known.indexOf(name) >= 0)
                return;
            known.push(name);
            var model = String(screen.model || "");
            options.push({ label: model === "" ? name : model + ", " + name, value: name });
        });
        var saved = String(Changes.value(row.bind) || "");
        if (saved !== "" && known.indexOf(saved) < 0)
            options.push({ label: I18n.tr("%1 (not connected)").arg(saved), value: saved });
        var out = Object.assign({}, row, { options: options });
        var owner = root.bannerOwner();
        if (owner !== "")
            out.detail = I18n.tr("%1 draws its own notifications, so this applies when you use another bar style.").arg(owner)
                + " " + I18n.tr("If the display you choose is not connected, they appear on every display.");
        return out;
    }

    readonly property var schema: ({
        title: Schema.title,
        lead: Schema.lead,
        sections: Schema.sections,
        related: Schema.related,
        rows: Schema.rows.map(r => r.id === "popup-screen" ? root.screenRow(r) : r)
    })

    readonly property string stateLine: I18n.tr("Notifications: %1. Pop-ups: %2.")
        .arg(notifications.activeCard.name).arg(popups.activeCard.name)

    // Ryoku's own card and pop-up at work, in the design and the light or dark the desktop wears
    readonly property string artName: Lithic.design + "-" + (Lithic.dark ? "dark" : "light") + ".webp"
    readonly property url notificationArt: Qt.resolvedUrl("../art/notifications/" + root.artName)
    readonly property url popupArt: Qt.resolvedUrl("../art/osd/" + root.artName)

    readonly property var life: ({ alive: true })
    Component.onDestruction: root.life.alive = false

    // what went wrong with the last test, shown under its section with Retry
    property string sendError: ""
    property string showError: ""

    // a missing notify-send or one that hangs ends in plain words, never in silence
    function sendTest() {
        root.sendError = "";
        var life = root.life;
        Changes.run(["notify-send", "-a", I18n.tr("Ryoku"), I18n.tr("Ryoku notification"), I18n.tr("This is how your notifications look.")],
            function (ok, out, err, code) {
                if (!life.alive || ok)
                    return;
                var why = err.trim().replace(/[.\s]+$/, "");
                root.sendError = code === -1 && why !== ""
                    ? I18n.tr("Could not send the test notification. %1.").arg(why)
                    : I18n.tr("Could not send the test notification. Check that your desktop is running, then try again.");
            }, { timeout: 10000 });
    }

    // the desktop draws the pop-up; a desktop that refuses or never answers says so
    function showTest() {
        root.showError = "";
        var life = root.life;
        var ask = { id: 0, over: false };
        ask.id = Bus.ipc("osd", "preview", [], function (ok) {
            if (ask.over)
                return;
            ask.over = true;
            if (life.alive && !ok)
                root.showError = I18n.tr("Could not show the test pop-up. Check that your desktop is running, then try again.");
        });
        previewWait.ask = ask;
        previewWait.restart();
    }
    Timer {
        id: previewWait
        property var ask: null
        interval: 10000
        onTriggered: {
            if (!previewWait.ask || previewWait.ask.over)
                return;
            previewWait.ask.over = true;
            Bus.cancel(previewWait.ask.id);
            root.showError = I18n.tr("The desktop did not answer, so the test pop-up did not show. Check that it is running, then try again.");
        }
    }

    ShellIndexFile { id: shells }
    // the notification and pop-up parts subshells bring share one catalogue read
    ShellCatalog { id: catalogue }

    DesignShelf {
        id: notifications
        category: "notifications"
        settingKey: "designs.notification"
        changeLabel: "Notification design"
        pageId: "notifications"
        shippedArt: root.notificationArt
    }

    DesignShelf {
        id: popups
        category: "osds"
        settingKey: "designs.osd"
        changeLabel: "Pop-up design"
        pageId: "notifications"
        shippedArt: root.popupArt
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "notifications"
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ design: notificationGallery, popups: popupGallery })
        footers: ({ design: root.sendError !== "" ? sendTrouble : null, popups: root.showError !== "" ? showTrouble : null })
        controls: ({ "test-notification": tryNotification, "test-popup": tryPopup })
    }

    // a failed test with Retry; the note goes when the test works, so Retry first hands focus to the stop before it
    component TestTrouble: Row {
        id: note
        property string text: ""
        signal retry()
        width: parent ? parent.width : implicitWidth
        spacing: LithicTokens.space.s3
        // the note lands under the section's last row, often out of view after a press higher up
        Component.onCompleted: Qt.callLater(() => {
            var y = note.mapToItem(page.flickable, 0, 0).y;
            if (y < 0 || y + note.height > page.flickable.height)
                page.reveal(note);
        })

        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, note.width - again.width - LithicTokens.space.s3)
            text: note.text
            typeRole: "detail"
            ink: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: again
            kind: "quiet"
            small: true
            glyph: "refresh"
            text: I18n.tr("Retry")
            onClicked: {
                var back = again.activeFocus ? again.nextItemInFocusChain(false) : null;
                var reason = again.visualFocus ? Qt.TabFocusReason : Qt.OtherFocusReason;
                if (back)
                    back.forceActiveFocus(reason);
                note.retry();
            }
        }
    }

    Component {
        id: sendTrouble
        TestTrouble {
            text: root.sendError
            onRetry: root.sendTest()
        }
    }

    Component {
        id: showTrouble
        TestTrouble {
            text: root.showError
            onRetry: root.showTest()
        }
    }

    Component {
        id: notificationGallery
        Column {
            spacing: LithicTokens.space.s4

            // only while Ryoku's own design is worn: a store design draws its own card
            DesignExample {
                width: parent.width
                visible: notifications.active === notifications.shipped.id
                source: root.notificationArt
                caption: I18n.tr("How Ryoku's notifications move in %1, the design in use. It only shows the design.")
            }
            DesignChooser {
                width: parent.width
                shelf: notifications
                accessibleName: I18n.tr("Notification designs")
                ownerNote: root.ownerNote("notifications")
            }
            ComponentDesignShelf {
                width: parent.width
                kind: "notification"
                packages: catalogue
                overlayParent: root.hub.overlayItem
            }
        }
    }

    Component {
        id: popupGallery
        Column {
            spacing: LithicTokens.space.s4

            // only while Ryoku's own design is worn: a store design draws its own pop-up
            DesignExample {
                width: parent.width
                visible: popups.active === popups.shipped.id
                source: root.popupArt
                caption: I18n.tr("How Ryoku's pop-up moves in %1, the design in use. It only shows the design.")
            }
            DesignChooser {
                width: parent.width
                shelf: popups
                accessibleName: I18n.tr("Pop-up designs")
                ownerNote: root.ownerNote("osd")
            }
            ComponentDesignShelf {
                width: parent.width
                kind: "osd"
                packages: catalogue
                overlayParent: root.hub.overlayItem
            }
        }
    }

    Component {
        id: tryNotification
        Plaque {
            property var row
            function activate() {
                root.sendTest();
            }
            kind: "quiet"
            small: true
            glyph: "notifications"
            text: I18n.tr("Send")
            accessibleName: I18n.tr("Send a test notification")
            onClicked: activate()
        }
    }

    Component {
        id: tryPopup
        Plaque {
            property var row
            function activate() {
                root.showTest();
            }
            kind: "quiet"
            small: true
            glyph: "volume_up"
            text: I18n.tr("Show")
            accessibleName: I18n.tr("Show a test pop-up")
            onClicked: activate()
        }
    }
}
