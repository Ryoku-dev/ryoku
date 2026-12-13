import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { looksLikeAddress, label, saved, compare, sync } = require("./bluetooth.js");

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

// The bug these pin: BlueZ reports Paired=yes, Bonded=no after a failed or
// half-finished pairing, and treating that pair as saved listed a device that
// could not reconnect and hid the Pair action that would fix it.

test("a bond is the saved device", () => {
    assert.equal(saved({ paired: true, bonded: true }), true);
});

test("a bond without a pair flag still counts", () => {
    assert.equal(saved({ paired: false, bonded: true }), true);
});

test("a pair without a bond is a half-pair, not saved", () => {
    assert.equal(saved({ paired: true, bonded: false }), false);
});

test("neither flag is not saved", () => {
    assert.equal(saved({ paired: false, bonded: false }), false);
});

test("no device is not saved", () => {
    assert.equal(saved(null), false);
});

test("device order ignores scan order, with a half-pair after bonded devices", () => {
    const devices = [
        { address: "00:00:00:00:00:00" },
        { name: "Battery", address: "B", paired: true, bonded: false },
        { name: "Battery", address: "A" },
        { name: "Speaker", address: "S", bonded: true },
        { name: "Headset", address: "H", connected: true }
    ];
    const keys = list => list.sort(compare).map(d => d.address);
    assert.deepEqual(keys(devices.slice()), ["H", "S", "A", "B", "00:00:00:00:00:00"]);
    assert.deepEqual(keys(devices.slice().reverse()), keys(devices));
});

test("new devices and connection changes preserve existing rows", () => {
    const rows = [];
    const model = {
        get count() { return rows.length; },
        get: i => rows[i],
        insert: (i, item) => rows.splice(i, 0, item),
        remove: i => rows.splice(i, 1),
        move: (i, j) => rows.splice(j, 0, rows.splice(i, 1)[0])
    };
    sync(model, ["B", "C", "X"]);
    const [b, c] = rows;
    sync(model, ["A", "C", "B"]);
    assert.deepEqual(rows.map(r => r.address), ["A", "C", "B"]);
    assert.equal(rows[2], b);
    assert.equal(rows[1], c);
});
