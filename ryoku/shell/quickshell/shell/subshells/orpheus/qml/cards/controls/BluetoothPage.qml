pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Bluetooth
import Quickshell.Io
import Ryoku.Ui as RU
import Ryoku.Ui.Singletons
import shell.services
import "../../kit" as K
import "btrows.js" as Rows

Item {
    id: page

    required property var scene
    property var card: null
    property bool shown: false
    property string pairingAddress: ""
    property string pairError: ""

    implicitWidth: 320
    implicitHeight: content.implicitHeight

    readonly property var adapter: BluetoothPower.adapter
    readonly property bool powered: BluetoothPower.enabled
    readonly property bool scanning: powered && adapter !== null && adapter.discovering
    readonly property bool busy: pairProcess.running
    readonly property var byAddress: {
        const out = ({});
        if (!powered)
            return out;
        const fromQuickshell = adapter !== null && Bluetooth.devices ? (Bluetooth.devices.values || []) : null;
        const list = fromQuickshell !== null ? fromQuickshell
            : ((BluetoothPower.feed && BluetoothPower.feed.devices) || []);
        for (const device of list)
            if (device && device.address)
                out[device.address] = device;
        return out;
    }
    // a device with only an address for a name stays out of the list until it is named
    readonly property var wanted: {
        const out = [];
        for (const address in page.byAddress) {
            const device = page.byAddress[address];
            const saved = RU.BtName.saved(device);
            const label = RU.BtName.label(device);
            if (device.connected || saved || !RU.BtName.looksLikeAddress(label))
                out.push({ address: address, label: label,
                    rank: device.connected ? 0 : (saved ? 1 : 2) });
        }
        return out;
    }
    onWantedChanged: syncRows()

    // keyed by address, so a row under the pointer survives the scan filling in
    ListModel { id: deviceRows }

    function syncRows() {
        const current = [];
        for (let i = 0; i < deviceRows.count; i++)
            current.push(deviceRows.get(i).address);
        const keys = Rows.order(current, page.wanted);
        for (let i = deviceRows.count - 1; i >= 0; i--)
            if (keys.indexOf(deviceRows.get(i).address) < 0)
                deviceRows.remove(i);
        for (let j = 0; j < keys.length; j++) {
            let at = -1;
            for (let k = j; k < deviceRows.count; k++) {
                if (deviceRows.get(k).address === keys[j]) {
                    at = k;
                    break;
                }
            }
            if (at < 0)
                deviceRows.insert(j, { address: keys[j] });
            else if (at !== j)
                deviceRows.move(at, j, 1);
        }
    }

    function updateDiscovery() {
        BluetoothDiscovery.setDiscovering(page, adapter, shown && powered);
    }

    function activate(device) {
        if (!device || busy)
            return;
        if (device.connected) {
            if (device.disconnect) {
                device.disconnect();
                return;
            }
            pairError = "";
            pairProcess.command = ["bluetoothctl", "disconnect", String(device.address || "")];
            pairProcess.running = false;
            pairProcess.running = true;
            return;
        }
        const address = String(device.address || "");
        if (!/^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$/.test(address))
            return;
        pairError = "";
        pairingAddress = address;
        pairProcess.command = BtLink.linkCommand(address);
        pairProcess.running = false;
        pairProcess.running = true;
    }

    function subtitle(device) {
        if (!device)
            return "";
        return device.connected ? I18n.tr("Connected")
            : RU.BtName.saved(device) ? I18n.tr("Saved") : BtLink.typeLabel(device);
    }

    onShownChanged: updateDiscovery()
    onPoweredChanged: updateDiscovery()
    onAdapterChanged: updateDiscovery()
    Component.onCompleted: {
        syncRows();
        updateDiscovery();
    }
    Component.onDestruction: BluetoothDiscovery.setDiscovering(page, adapter, false)

    Process {
        id: pairProcess
        command: []
        stdout: StdioCollector { id: pairOutput }
        // the helper's own failure only ever lands here, and losing it is what
        // left the card with a generic message and no way to tell why
        stderr: StdioCollector { id: pairErrorOutput }
        onExited: code => {
            page.pairingAddress = "";
            if (code === 0) {
                page.pairError = "";
            } else if (code === 127) {
                page.pairError = I18n.tr("The Bluetooth helper is not installed.");
            } else {
                const lines = String(pairOutput.text + "\n" + pairErrorOutput.text)
                    .split("\n").map(line => line.trim()).filter(line => line.length > 0);
                page.pairError = lines.length > 0 ? lines[lines.length - 1]
                    : I18n.tr("Could not connect.");
            }
            Qt.callLater(page.updateDiscovery);
        }
    }

    Column {
        id: content

        width: parent.width
        spacing: K.Style.s3

        K.Label {
            visible: page.pairError.length > 0
            width: parent.width
            text: page.pairError
            role: "caption"
            tone: "alert"
            wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        }

        K.Label {
            visible: !page.powered
            width: parent.width
            text: page.adapter
                ? I18n.tr("Turn Bluetooth on to see nearby devices.")
                : I18n.tr("No Bluetooth adapter found.")
            role: "body"
            tone: "variant"
            wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        }

        Column {
            visible: page.powered
            width: parent.width
            spacing: K.Style.s2

            Repeater {
                model: deviceRows

                delegate: K.ListRow {
                    id: deviceRow

                    required property int index
                    required property string address
                    readonly property var device: page.byAddress[address] || null
                    readonly property bool pairing: page.busy
                        && page.pairingAddress === address
                    readonly property int batteryLevel: BtLink.batteryLevel(device)

                    width: parent.width
                    icon: BtLink.glyphFor(device)
                    title: BtLink.label(device)
                    subtitle: pairing ? I18n.tr("Connecting…") : page.subtitle(device)
                    selected: !!device && device.connected
                    enabled: !page.busy
                    divider: index > 0
                    onClicked: page.activate(device)

                    K.Label {
                        visible: deviceRow.batteryLevel >= 0
                        text: deviceRow.batteryLevel + "%"
                        role: "caption"
                        tone: deviceRow.selected ? "onBone" : "dim"
                        numeric: true
                    }

                    K.Button {
                        z: 2
                        text: deviceRow.pairing ? I18n.tr("Connecting…")
                            : (deviceRow.device && deviceRow.device.connected
                                ? I18n.tr("Disconnect") : I18n.tr("Connect"))
                        variant: deviceRow.selected ? "filled" : "outline"
                        enabled: !page.busy
                        onClicked: page.activate(deviceRow.device)
                    }
                }
            }

            K.Label {
                visible: deviceRows.count === 0
                width: parent.width
                text: page.scanning
                    ? I18n.tr("Put a device in pairing mode.")
                    : I18n.tr("No Bluetooth devices found.")
                role: "body"
                tone: "variant"
            }
        }
    }
}
