pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Bluetooth
import Quickshell.Io

Singleton {
    id: root

    // The live BlueZ adapter object, or null when Quickshell's BlueZ client has
    // not answered yet. Power and device state fall back to the CLI feed, but a
    // scan cannot be requested without a writable adapter object: when the
    // client is dead the surfaces show the right state and cannot start a scan.
    readonly property var adapter: {
        if (!root.cliAvailable)
            return null;
        const adapters = Bluetooth.adapters.values;
        if (adapters.length === 0)
            return null;
        const preferred = Bluetooth.defaultAdapter;
        return preferred && adapters.indexOf(preferred) >= 0 ? preferred : adapters[0];
    }
    readonly property var devices: root.adapter !== null && Bluetooth.devices
        ? Bluetooth.devices.values : []
    readonly property bool enabled: root.adapter !== null ? root.adapter.enabled : root.cliEnabled
    readonly property bool available: root.adapter !== null || root.cliAvailable || root.blocked
    readonly property bool blocked: root.softBlocked || root.hardBlocked
        || root.adapter?.state === BluetoothAdapterState.Blocked
    // A machine can run bluetoothd with no adapter, so "no adapter" is not "no
    // service". The existing bluetoothctl probe already separates the two: a
    // live service without hardware answers "No default controller available",
    // while a stopped service answers nothing at all. Keep service health on
    // that probe instead of adding a second system read.
    property bool serviceRunning: true
    readonly property bool serviceDown: !root.serviceRunning && !root.blocked
    readonly property bool noAdapter: root.serviceRunning && !root.available
    property bool cliAvailable: false
    property bool cliEnabled: false
    property bool softBlocked: false
    property bool hardBlocked: false
    readonly property bool scanning: root.adapter !== null && root.adapter.discovering

    function setEnabled(on: bool): void {
        Quickshell.execDetached(["ryoku-bluetooth-power", on ? "on" : "off"]);
    }

    function toggle(): void {
        setEnabled(!enabled);
    }

    // every device a scan turns up fires an ObjectManager signal, and each probe
    // below registers an advertisement monitor with bluetoothd, so while a scan
    // runs the refresh is paced instead of restarted per device
    function queueRefresh(): void {
        if (!root.scanning)
            adapterRefresh.restart();
        else if (!adapterRefresh.running)
            adapterRefresh.start();
    }

    Component.onCompleted: adapterState.running = true

    onAdapterChanged: {
        rfkillState.running = true;
        adapterRefresh.restart();
    }

    Timer {
        id: adapterRefresh
        interval: root.scanning ? 3000 : 100
        onTriggered: {
            adapterState.running = false;
            adapterState.running = true;
        }
    }

    Process {
        id: adapterState
        command: ["bluetoothctl", "--timeout", "2", "show"]
        stdout: StdioCollector {
            onStreamFinished: {
                root.cliAvailable = text.indexOf("Controller") >= 0
                    && text.indexOf("No default controller") < 0;
                root.cliEnabled = /Powered:[^\\n]*yes/i.test(text);
                // "No default controller" is a live service with no hardware;
                // anything less than that is a service that did not answer.
                root.serviceRunning = root.cliAvailable
                    || text.indexOf("No default controller") >= 0;
            }
        }
    }

    Process {
        id: adapterMonitor
        command: [
            "dbus-monitor", "--system",
            "type='signal',sender='org.bluez',interface='org.freedesktop.DBus.ObjectManager'",
            "type='signal',sender='org.bluez',interface='org.freedesktop.DBus.Properties',member='PropertiesChanged',arg0='org.bluez.Adapter1'",
            "type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='org.bluez'"
        ]
        running: true
        stdout: SplitParser {
            onRead: root.queueRefresh()
        }
        onExited: adapterMonitorRestart.restart()
    }

    Timer {
        id: adapterMonitorRestart
        interval: 1000
        onTriggered: if (!adapterMonitor.running) adapterMonitor.running = true
    }

    Process {
        id: rfkillState
        command: ["rfkill", "-n", "-o", "TYPE,SOFT,HARD", "list", "bluetooth"]
        running: true
        stdout: StdioCollector {
            onStreamFinished: {
                const rows = text.trim().split("\n").map(line => line.trim().split(/\s+/))
                    .filter(fields => fields[0] === "bluetooth");
                root.softBlocked = rows.some(fields => fields[1] === "blocked");
                root.hardBlocked = rows.some(fields => fields[2] === "blocked");
            }
        }
    }
}
