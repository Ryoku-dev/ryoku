pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Bluetooth
import Quickshell.Io
import Ryoku.Ui.Singletons
import shell.services
import "../../kit" as K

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
    readonly property var devices: {
        if (!powered || adapter === null || !Bluetooth.devices)
            return [];
        const values = (Bluetooth.devices.values || []).filter(function(device) {
            return device && (device.connected || BtLink.isSaved(device)
                || String(device.name || "").length > 0
                || String(device.deviceName || "").length > 0);
        });
        values.sort(function(left, right) {
            const leftRank = left.connected ? 0 : (BtLink.isSaved(left) ? 1 : 2);
            const rightRank = right.connected ? 0 : (BtLink.isSaved(right) ? 1 : 2);
            if (leftRank !== rightRank)
                return leftRank - rightRank;
            return BtLink.label(left).localeCompare(BtLink.label(right));
        });
        return values;
    }

    function updateDiscovery() {
        BluetoothDiscovery.setDiscovering(page, adapter, shown && powered);
    }

    function activate(device) {
        if (!device || busy)
            return;
        if (device.connected) {
            device.disconnect();
            return;
        }
        const address = String(device.address || "");
        if (!/^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$/.test(address))
            return;
        pairError = "";
        pairingAddress = address;
        pairProcess.command = BtLink.linkCommand(address, adapter);
        pairProcess.running = false;
        pairProcess.running = true;
    }

    function subtitle(device) {
        if (!device)
            return "";
        return device.connected ? I18n.tr("Connected")
            : BtLink.isSaved(device) ? I18n.tr("Saved") : BtLink.typeLabel(device);
    }

    onShownChanged: updateDiscovery()
    onPoweredChanged: updateDiscovery()
    onAdapterChanged: updateDiscovery()
    Component.onCompleted: updateDiscovery()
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
                model: page.devices

                delegate: K.ListRow {
                    id: deviceRow

                    required property int index
                    required property var modelData
                    readonly property string address: String(modelData && modelData.address || "")
                    readonly property bool pairing: page.busy
                        && page.pairingAddress === address
                    readonly property int batteryLevel: BtLink.batteryLevel(modelData)

                    width: parent.width
                    icon: BtLink.glyphFor(modelData)
                    title: BtLink.label(modelData)
                    subtitle: pairing ? I18n.tr("Connecting…") : page.subtitle(modelData)
                    selected: !!modelData && modelData.connected
                    enabled: !page.busy
                    divider: index > 0
                    onClicked: page.activate(modelData)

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
                            : (deviceRow.modelData && deviceRow.modelData.connected
                                ? I18n.tr("Disconnect") : I18n.tr("Connect"))
                        variant: deviceRow.selected ? "filled" : "outline"
                        enabled: !page.busy
                        onClicked: page.activate(deviceRow.modelData)
                    }
                }
            }

            K.Label {
                visible: page.devices.length === 0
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
