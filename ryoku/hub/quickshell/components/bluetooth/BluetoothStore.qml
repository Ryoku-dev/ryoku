import QtQuick
import Quickshell.Io
import Quickshell.Bluetooth
import Ryoku.Ui as RU
import Ryoku.Ui.Singletons
import "../../Singletons"

// the Bluetooth radio as a Changes store: BlueZ is the truth, the power helper the
// write (it also records the choice for the next start), so undo works from any page.
// headsetMic is WirePlumber's own setting, read and written through ryoku-bt-audio mic;
// it stays unknown until a read lands, so a missing wpctl or a stopped WirePlumber shows
QtObject {
    id: store

    property bool busy: false
    property bool micKnown: false
    property bool micOn: true
    // the adapter Quickshell sees, preferring the default, exactly as BluetoothPower does
    readonly property var adapter: {
        const adapters = Bluetooth.adapters.values;
        if (adapters.length === 0)
            return null;
        const preferred = Bluetooth.defaultAdapter;
        return preferred && adapters.indexOf(preferred) >= 0 ? preferred : adapters[0];
    }
    // the daemon frame covers bluetoothd starting after the shell or restarting
    // under it, where Quickshell's BlueZ client never reattaches
    property var feedFrame: null
    readonly property var view: RU.BtFeed.resolve(store.adapter !== null,
        store.adapter?.enabled ?? false, store.feedFrame)
    // Quickshell's client never reattaches after bluetoothd restarts, so the
    // daemon frame is the device list until that client has an adapter again
    readonly property var devices: store.view.useQuickshell && Bluetooth.devices
        ? Bluetooth.devices.values
        : (store.feedFrame && store.feedFrame.devices ? store.feedFrame.devices : [])

    function read(key) {
        if (key === "power")
            return store.view.enabled;
        if (key === "headsetMic")
            return store.micKnown ? store.micOn : undefined;
        return undefined;
    }

    // what WirePlumber holds now; a failed read leaves the switch off with its reason
    // power follows BlueZ by itself; only the mic setting has to be asked
    function reread(key, done) {
        if (key === "headsetMic")
            store.loadMic(done);
        else
            done(true);
    }

    function loadMic(done) {
        Changes.run(["ryoku-bt-audio", "mic"], function (ok, out) {
            var v = String(out || "").trim();
            store.micKnown = ok && (v === "on" || v === "off");
            if (store.micKnown)
                store.micOn = v === "on";
            Changes.touch();
            if (done)
                done(store.micKnown);
        }, { timeout: 10000 });
    }

    function writeMic(v, done) {
        if (!store.micKnown) {
            done(false, I18n.tr("Needs WirePlumber running and wpctl installed."));
            return;
        }
        var was = store.micOn;
        store.micOn = v === true;
        Changes.touch();
        Changes.run(["ryoku-bt-audio", "mic", v === true ? "on" : "off"], function (ok) {
            if (!ok)
                store.micOn = was;
            Changes.touch();
            done(ok, ok ? "" : I18n.tr("The setting could not be saved. Make sure WirePlumber is running, then press Retry."));
            store.loadMic();
        }, { timeout: 10000 });
    }

    function write(key, v, done) {
        if (key === "headsetMic") {
            store.writeMic(v, done);
            return;
        }
        if (key !== "power") {
            done(false, "");
            return;
        }
        // one change at a time, so every write hears back exactly once
        if (store.busy) {
            done(false, I18n.tr("The radio is still changing. Try again when it finishes."));
            return;
        }
        store.busy = true;
        // the helper gives BlueZ a few seconds; past 20 s something hangs, and the row says so
        Changes.run(["ryoku-bluetooth-power", v ? "on" : "off"], function (ok, out, err, code, late) {
            store.busy = false;
            Changes.touch();
            if (ok) {
                done(true, "");
                return;
            }
            // a missing helper (code -1) already reads in plain words with its next step
            if (late || code === -1) {
                done(false, late ? I18n.tr("The radio did not change in time. Try again.") : err);
                return;
            }
            var lines = (err + "\n" + out).split("\n").map(l => l.trim()).filter(l => l.length > 0);
            // the helper's own name is not news to anyone
            var why = lines.length > 0 ? lines[lines.length - 1].replace(/^[\w-]+:\s*/, "") : "";
            done(false, why !== "" ? I18n.tr("The radio did not change: %1").arg(why) : I18n.tr("The radio did not change."));
        }, { timeout: 20000 });
    }

    property Connections adapterConnections: Connections {
        target: store.adapter
        ignoreUnknownSignals: true
        function onEnabledChanged() { Changes.touch(); }
    }

    property QtObject topicFeed: RU.BusTopic {
        topic: "bluetooth"
        onUpdated: {
            var frame = RU.BtFeed.frameFrom(store.topicFeed.data);
            if (frame !== null && JSON.stringify(frame) !== JSON.stringify(store.feedFrame))
                store.feedFrame = frame;
        }
    }
    property Connections busConnections: Connections {
        target: Bus
        function onConnectedChanged() {
            if (!Bus.connected)
                store.feedFrame = null;
        }
    }

    onAdapterChanged: Changes.touch()
    onFeedFrameChanged: Changes.touch()

    Component.onCompleted: Changes.registerStore("bluetooth", store)
}
