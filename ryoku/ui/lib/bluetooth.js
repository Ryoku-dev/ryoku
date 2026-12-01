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

// A device that has only its address to show is "unnamed": in a crowded room
// most beacons, watches and TVs are, and listing them one by one buries the
// device the user is looking for.
function named(device) {
    return !!device && !looksLikeAddress(label(device));
}

// What kind of device it is, from BlueZ's Icon hint ("audio-headset",
// "input-mouse", "phone", ...). Unknown or missing icons are "other".
var KINDS = ["audio", "input", "phone", "computer", "other"];

function kind(device) {
    var icon = String((device && device.icon) || "");
    if (/^audio-/.test(icon))
        return "audio";
    if (/^input-/.test(icon))
        return "input";
    if (icon === "phone")
        return "phone";
    if (icon === "computer")
        return "computer";
    return "other";
}

// Every list is cut into the same groups, in this order: connected, paired,
// then nearby devices by kind, then the unnamed ones. Within a group devices
// read A-Z by label, address breaking ties, so the order depends only on
// what each device is and never on when BlueZ happened to report it.
var GROUPS = ["connected", "paired", "audio", "input", "phone", "computer", "other", "unnamed"];

function group(device) {
    if (device.connected)
        return "connected";
    if (device.paired || device.bonded)
        return "paired";
    if (!named(device))
        return "unnamed";
    return kind(device);
}

function byLabel(a, b) {
    var la = label(a).toLowerCase(), lb = label(b).toLowerCase();
    if (la !== lb)
        return la < lb ? -1 : 1;
    var aa = String(a.address || ""), ab = String(b.address || "");
    return aa < ab ? -1 : (aa > ab ? 1 : 0);
}

// The rows a list shows, in order: { key, group, count }. `key` is the
// device address; the unnamed devices are folded behind one toggle row
// (key "unnamed:toggle", count = how many) and listed after it only when
// `showUnnamed` is set. `groups` limits the list to some groups (the
// sidebar shows its nearby devices on their own), and `exclude` leaves out
// devices by address (the bar card's hero, already shown above its list).
// `where` keeps only the devices it returns true for, for a surface that
// splits its lists on something other than the groups (the frame bar's menu
// splits paired from unpaired, so a connected device that never paired stays
// with the discovered ones).
function rows(devices, opts) {
    opts = opts || {};
    var only = opts.groups || GROUPS;
    var skip = {};
    var excluded = opts.exclude || [];
    for (var x = 0; x < excluded.length; x++)
        skip[String(excluded[x]).toUpperCase()] = true;
    var buckets = {};
    for (var g = 0; g < GROUPS.length; g++)
        buckets[GROUPS[g]] = [];
    var list = devices || [];
    for (var i = 0; i < list.length; i++) {
        var d = list[i];
        if (!d || !d.address || skip[String(d.address).toUpperCase()])
            continue;
        if (opts.where && !opts.where(d))
            continue;
        var grp = group(d);
        if (only.indexOf(grp) !== -1)
            buckets[grp].push(d);
    }
    var out = [];
    for (var k = 0; k < GROUPS.length; k++) {
        var name = GROUPS[k];
        var members = buckets[name].sort(byLabel);
        if (name === "unnamed") {
            if (members.length === 0)
                continue;
            out.push({ key: "unnamed:toggle", group: name, count: members.length });
            if (!opts.showUnnamed)
                continue;
        }
        for (var m = 0; m < members.length; m++)
            out.push({ key: String(members[m].address), group: name, count: 0 });
    }
    return out;
}

// Bring a ListModel-like `model` (count, get, insert, remove, move, set) to
// `next` with the fewest edits, so a view keeps its rows -- and its scroll
// position -- while devices come, go or change group. Rebuilding the list
// on every BlueZ update is what made the lists jump.
function sync(model, next) {
    var want = {};
    for (var i = 0; i < next.length; i++)
        want[next[i].key] = true;
    for (var r = model.count - 1; r >= 0; r--) {
        if (!want[model.get(r).key])
            model.remove(r);
    }
    for (var n = 0; n < next.length; n++) {
        var row = next[n];
        if (n >= model.count || model.get(n).key !== row.key) {
            var from = -1;
            for (var j = n + 1; j < model.count; j++) {
                if (model.get(j).key === row.key) {
                    from = j;
                    break;
                }
            }
            if (from === -1) {
                model.insert(n, { key: row.key, group: row.group, count: row.count });
                continue;
            }
            model.move(from, n, 1);
        }
        var cur = model.get(n);
        if (cur.group !== row.group || cur.count !== row.count)
            model.set(n, { key: row.key, group: row.group, count: row.count });
    }
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { looksLikeAddress, label, named, kind, group, rows, sync, KINDS, GROUPS };
