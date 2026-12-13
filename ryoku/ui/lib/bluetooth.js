// How a Bluetooth device should read on screen, shared by every Ryoku surface
// (the shell bars, the launcher, the Hub). BlueZ leaves a device's alias equal
// to its own address -- dashed, like "73-EC-EF-CD-48-8C" -- until it learns a
// name, and Quickshell exposes that alias as `name` while the name the device
// itself reports is `deviceName`. A MAC-shaped alias is therefore not a name:
// keep a real user alias, otherwise take the device-reported name, and only
// fall back to the address when there is nothing better.

var ADDRESS = /^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$/;

function looksLikeAddress(value) {
    return ADDRESS.test(String(value || "").trim());
}

function label(device) {
    if (!device)
        return "";
    var alias = String(device.name || "");
    if (alias.length > 0 && !looksLikeAddress(alias))
        return alias;
    var reported = String(device.deviceName || "");
    if (reported.length > 0)
        return reported;
    if (alias.length > 0)
        return alias;
    return String(device.address || "");
}

// A saved device is one BlueZ holds a bond for. A pair without a bond is a
// half-pair: the device forgot its key (or never stored it), so it cannot
// reconnect on its own and every surface should offer Pair again.
function saved(device) {
    return !!device && device.bonded === true;
}

function rank(device) {
    if (device.connected)
        return 0;
    if (saved(device))
        return 1;
    return looksLikeAddress(label(device)) ? 3 : 2;
}

function compare(a, b) {
    return rank(a) - rank(b) || label(a).localeCompare(label(b)) || a.address.localeCompare(b.address);
}

// A scan often brings back the same devices in a different order.
function sync(model, keys) {
    for (var i = model.count - 1; i >= 0; i--)
        if (keys.indexOf(model.get(i).address) < 0)
            model.remove(i);
    for (var j = 0; j < keys.length; j++) {
        var at = j;
        while (at < model.count && model.get(at).address !== keys[j])
            at++;
        if (at === model.count)
            model.insert(j, { address: keys[j] });
        else if (at !== j)
            model.move(at, j, 1);
    }
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { looksLikeAddress, label, saved, compare, sync };
