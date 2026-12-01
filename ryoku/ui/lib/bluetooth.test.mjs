import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { looksLikeAddress, label, named, kind, rows, sync } = require("./bluetooth.js");

// The bug these pin: BlueZ defaults a device's alias to its own address, so the
// name slot filled with a MAC while the real name sat unused in `deviceName`.

test("a real user alias is kept", () => {
    assert.equal(
        label({ name: "My Headphones", deviceName: "WH-1000XM6", address: "80:99:E7:F7:25:1B" }),
        "My Headphones");
});

test("the device-reported name wins over an address-shaped alias", () => {
    assert.equal(
        label({ name: "73-EC-EF-CD-48-8C", deviceName: "Soundcore Mini", address: "73:EC:EF:CD:48:8C" }),
        "Soundcore Mini");
});

test("a colon-form address alias is skipped for the reported name", () => {
    assert.equal(
        label({ name: "80:99:E7:F7:25:1B", deviceName: "Vertuo", address: "80:99:E7:F7:25:1B" }),
        "Vertuo");
});

test("an empty alias takes the device-reported name", () => {
    assert.equal(
        label({ name: "", deviceName: "Dryer", address: "34:FC:99:2F:49:DC" }),
        "Dryer");
});

test("a plain name is used as-is", () => {
    assert.equal(
        label({ name: "WH-1000XM6", deviceName: "WH-1000XM6", address: "80:99:E7:F7:25:1B" }),
        "WH-1000XM6");
});

test("a device with no name at all falls back to its address", () => {
    assert.equal(
        label({ name: "4D-4A-54-1E-7B-B8", deviceName: "", address: "4D:4A:54:1E:7B:B8" }),
        "4D-4A-54-1E-7B-B8");
});

test("nothing to name reads as empty, and address detection is exact", () => {
    assert.equal(label(null), "");
    assert.equal(label({}), "");
    assert.ok(looksLikeAddress("73-EC-EF-CD-48-8C"));
    assert.ok(looksLikeAddress("73:EC:EF:CD:48:8C"));
    assert.ok(!looksLikeAddress("WH-1000XM6"));
    assert.ok(!looksLikeAddress("Washer"));
});

// ── grouping and ordering ────────────────────────────────────────────────
// A crowded room: the lists must sort by what a device is, fold the unnamed
// beacons away, and never depend on the order BlueZ reports devices in.

const dev = (address, extra) => Object.assign({ address, name: address.replace(/:/g, "-"), deviceName: "" }, extra || {});
const room = [
    dev("00:00:00:00:00:09"),
    dev("00:00:00:00:00:01", { deviceName: "Zed Speaker", icon: "audio-card" }),
    dev("00:00:00:00:00:02", { deviceName: "MX Master", icon: "input-mouse" }),
    dev("00:00:00:00:00:03", { deviceName: "Pixel", icon: "phone", paired: true }),
    dev("00:00:00:00:00:04", { deviceName: "Buds", icon: "audio-headset", connected: true, paired: true }),
    dev("00:00:00:00:00:05", { deviceName: "Air Pods", icon: "audio-headphones" }),
    dev("00:00:00:00:00:08"),
    dev("00:00:00:00:00:06", { deviceName: "Living Room TV", icon: "video-display" }),
];
const keys = (list) => list.map((r) => r.key);

test("an address-only device is unnamed, a reported name is not", () => {
    assert.equal(named(dev("00:00:00:00:00:09")), false);
    assert.equal(named(dev("00:00:00:00:00:01", { deviceName: "Zed Speaker" })), true);
});

test("kinds come from the BlueZ icon, anything else is other", () => {
    assert.equal(kind({ icon: "audio-headset" }), "audio");
    assert.equal(kind({ icon: "input-keyboard" }), "input");
    assert.equal(kind({ icon: "phone" }), "phone");
    assert.equal(kind({ icon: "video-display" }), "other");
    assert.equal(kind({}), "other");
});

test("groups read connected, paired, then nearby by kind A-Z, unnamed folded last", () => {
    assert.deepEqual(rows(room).map((r) => r.group + ":" + r.key.slice(-2)), [
        "connected:04", "paired:03",
        "audio:05", "audio:01",           // Air Pods before Zed Speaker
        "input:02", "other:06",
        "unnamed:le",                     // the fold row, no unnamed devices under it
    ]);
    assert.equal(rows(room).at(-1).count, 2);
});

test("the unnamed devices are listed under the fold row only when shown", () => {
    assert.deepEqual(keys(rows(room, { showUnnamed: true })).slice(-3),
        ["unnamed:toggle", "00:00:00:00:00:08", "00:00:00:00:00:09"]);
});

test("the order does not depend on the order BlueZ reports devices", () => {
    assert.deepEqual(keys(rows(room.slice().reverse())), keys(rows(room)));
});

test("groups can be limited, as the sidebar's nearby list does", () => {
    assert.deepEqual(rows(room, { groups: ["audio", "unnamed"] }).map((r) => r.group),
        ["audio", "audio", "unnamed"]);
});

test("an excluded device is left out, with its group when it was the only one", () => {
    const list = rows(room, { exclude: ["00:00:00:00:00:04"] });
    assert.equal(list.some((r) => r.key === "00:00:00:00:00:04"), false);
    assert.equal(list.some((r) => r.group === "connected"), false);
});

test("where keeps a connected device that never paired with the unpaired ones", () => {
    const linked = room.concat([dev("00:00:00:00:00:0B", { deviceName: "Beacon", icon: "audio-card", connected: true })]);
    const unpaired = (d) => !(d.paired || d.bonded);
    const paired = rows(linked, { where: (d) => !unpaired(d) });
    const found = rows(linked, { where: unpaired });
    assert.equal(paired.some((r) => r.key === "00:00:00:00:00:0B"), false);
    assert.deepEqual(found.filter((r) => r.group === "connected").map((r) => r.key), ["00:00:00:00:00:0B"]);
});

// A stand-in for a QML ListModel that records every edit.
function fakeModel(initial) {
    const items = (initial || []).map((r) => Object.assign({}, r));
    const edits = [];
    return {
        items, edits,
        get count() { return items.length; },
        get: (i) => items[i],
        insert: (i, r) => { edits.push("insert"); items.splice(i, 0, Object.assign({}, r)); },
        remove: (i) => { edits.push("remove"); items.splice(i, 1); },
        move: (from, to, n) => { edits.push("move"); items.splice(to, 0, ...items.splice(from, n)); },
        set: (i, r) => { edits.push("set"); items[i] = Object.assign({}, r); },
    };
}

test("sync reaches the new list exactly", () => {
    const model = fakeModel();
    sync(model, rows(room));
    assert.deepEqual(model.items, rows(room));
    const later = room.concat([dev("00:00:00:00:00:07", { deviceName: "Keyboard", icon: "input-keyboard" })]);
    later[1] = Object.assign({}, later[1], { connected: true, paired: true });
    sync(model, rows(later));
    assert.deepEqual(model.items, rows(later));
});

test("a newly found device is one insert, not a rebuild", () => {
    const model = fakeModel(rows(room));
    const later = room.concat([dev("00:00:00:00:00:07", { deviceName: "Keyboard", icon: "input-keyboard" })]);
    sync(model, rows(later));
    assert.deepEqual(model.edits, ["insert"]);
});

test("one more unnamed beacon only updates the fold row's count", () => {
    const model = fakeModel(rows(room));
    sync(model, rows(room.concat([dev("00:00:00:00:00:0A")])));
    assert.deepEqual(model.edits, ["set"]);
    assert.equal(model.items.at(-1).count, 3);
});

test("a device that goes away is one remove", () => {
    const model = fakeModel(rows(room));
    sync(model, rows(room.filter((d) => d.address !== "00:00:00:00:00:02")));
    assert.deepEqual(model.edits, ["remove"]);
});
