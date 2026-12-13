import QtQuick
import "lib/bluetooth.js" as BtName

// Keep row identity through scan updates. Resolve the live device separately
// so a daemon snapshot can be replaced without resetting a view's position.
ListModel {
    id: root
    required property var devices
    readonly property var byAddress: {
        const entries = {};
        for (const d of root.devices || [])
            if (d && d.address)
                entries[d.address] = d;
        return entries;
    }
    readonly property var addresses: Object.keys(root.byAddress).sort((a, b) =>
        BtName.compare(root.byAddress[a], root.byAddress[b]))
    onAddressesChanged: BtName.sync(root, root.addresses)
    Component.onCompleted: BtName.sync(root, root.addresses)
}
