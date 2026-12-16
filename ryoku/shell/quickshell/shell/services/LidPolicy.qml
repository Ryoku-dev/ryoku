pragma Singleton
import QtQuick
import Quickshell
import Ryoku.Ui
import Ryoku.Ui.Singletons

// Saved closed-lid policy from the daemon's lidpolicy topic. A card reveal or
// Hub write asks the daemon to refresh; QML never reads power.json itself.
Singleton {
    id: root

    property bool loaded: false
    property bool refreshing: false
    property bool refreshQueued: false
    property bool keepRunningOnAc: false
    property bool onlyWhenPluggedIn: true
    property string error: ""

    function apply(frame) {
        if (!frame || typeof frame.keepRunningOnAc !== "boolean"
                || typeof frame.onlyWhenPluggedIn !== "boolean" || frame.error) {
            root.loaded = false;
            root.error = I18n.tr("Could not read lid settings");
            return;
        }
        root.keepRunningOnAc = frame.keepRunningOnAc;
        root.onlyWhenPluggedIn = frame.onlyWhenPluggedIn;
        root.loaded = true;
        root.error = "";
    }

    function refresh() {
        if (!Bus.connected) {
            root.loaded = false;
            root.error = I18n.tr("Could not read lid settings");
            return;
        }
        if (root.refreshing) {
            root.refreshQueued = true;
            return;
        }
        root.refreshing = true;
        Bus.call("lidpolicy.refresh", {}, function(ok, result) {
            if (!ok) {
                root.loaded = false;
                root.error = I18n.tr("Could not read lid settings");
            }
            root.refreshing = false;
            if (root.refreshQueued) {
                root.refreshQueued = false;
                root.refresh();
            }
        });
    }

    BusTopic {
        id: topicFeed
        topic: "lidpolicy"
        onUpdated: root.apply(topicFeed.data)
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected)
                root.refresh();
            else {
                root.loaded = false;
                root.refreshing = false;
                root.refreshQueued = false;
            }
        }
    }
}
