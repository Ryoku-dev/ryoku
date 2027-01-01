import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";

// A module that opens a card also switches to it on hover. The tray is the one
// exception: Scene.hoverCard ignores it on purpose.
test("every bar module that opens a card reports hover", () => {
    const here = new URL(".", import.meta.url);
    const silent = fs.readdirSync(here).filter(name => name.endsWith(".qml") && name !== "Tray.qml").filter(name => {
        const qml = fs.readFileSync(new URL(name, here), "utf8");
        return /(toggleCard|openCard)\("/.test(qml) && !qml.includes("hoverCard(");
    });
    assert.deepEqual(silent, []);
});
