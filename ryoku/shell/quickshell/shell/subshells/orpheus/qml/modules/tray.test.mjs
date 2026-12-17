import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";

const require = createRequire(import.meta.url);
const { key, isPinned, nextPinned, displayName } = require("./tray.js");

test("pins use the stable app id instead of the connection's service name", () => {
    const first = { id: "org.kde.StatusNotifierItem-42-1", service: ":1.200/StatusNotifierItem" };
    const restarted = { id: first.id, service: ":1.204/StatusNotifierItem" };
    assert.equal(key(first), first.id);
    assert.equal(key(restarted), first.id);
    assert.equal(isPinned(restarted, [first.id]), true);
    assert.equal(isPinned(restarted, [first.service]), false);
    assert.equal(key({ service: ":1.9/StatusNotifierItem", id: "" }), ":1.9/StatusNotifierItem");
});

test("toggling a pin adds and removes by app id without mutating the old list", () => {
    const item = { id: "nm-applet", service: ":1.7/StatusNotifierItem" };
    const original = ["steam"];
    const added = nextPinned(item, original);
    assert.deepEqual(added, ["steam", "nm-applet"]);
    assert.deepEqual(original, ["steam"]);
    assert.deepEqual(nextPinned({ id: "nm-applet", service: ":1.99/StatusNotifierItem" }, added), ["steam"]);
    assert.deepEqual(nextPinned({ id: "", service: "" }, added), added);
    assert.equal(isPinned(item, nextPinned(item, ["steam", "nm-applet"])), false);
});

test("display names fall back to the translated tray label", () => {
    assert.equal(displayName(null, "Tray app"), "Tray app");
    assert.equal(displayName({ title: "org.kde.StatusNotifierItem-1", iconName: "phone" }, "Tray app"),
        "StatusNotifierItem 1");
    assert.equal(displayName({ id: "org.kde.spotify_client", title: "" }, "Tray app"), "spotify client");
});

test("Electron apps sharing a chrome_status_icon id keep separate pins", () => {
    const discord = { id: "chrome_status_icon_1", service: ":1.50/StatusNotifierItem",
        tooltip: { title: "Discord" } };
    const slack = { id: "chrome_status_icon_1", service: ":1.51/StatusNotifierItem",
        tooltip: { title: "Slack" } };
    assert.notEqual(key(discord), key(slack));
    const pinned = nextPinned(discord, []);
    assert.equal(isPinned(discord, pinned), true);
    assert.equal(isPinned(slack, pinned), false);
    const restarted = { ...discord, service: ":1.90/StatusNotifierItem" };
    assert.equal(isPinned(restarted, pinned), true);
    assert.equal(key({ id: "chrome_status_icon_2", title: "Signal" }), "chrome_status_icon_2:Signal");
});
