import { createRequire } from "node:module";
import { test } from "node:test";
import assert from "node:assert/strict";

const { action, scroll, submenu, mark, label } = createRequire(import.meta.url)("./tray.js");

for (const itemIsMenu of [false, true]) {
    for (const menu of [null, { id: 0 }]) {
        test(`tray click routing, menu-only=${itemIsMenu}, layout=${!!menu}`, () => {
            const entry = { service: ":1.42/Item", itemIsMenu, menu };
            const context = menu ? "menu" : "contextMenu";
            assert.equal(action(entry, "left"), itemIsMenu ? context : "activate");
            assert.equal(action(entry, "right"), context);
            assert.equal(action(entry, "middle"), "secondaryActivate");
            assert.equal(action(null, "left"), "");
        });
    }
}

test("wheel preserves direction, magnitude and touchpad deltas", () => {
    const zero = { x: 0, y: 0 };
    assert.deepEqual(scroll({ x: 1, y: -120 }, zero), { delta: -120, orientation: "vertical" });
    assert.deepEqual(scroll({ x: 60, y: 0 }, zero), { delta: 60, orientation: "horizontal" });
    assert.deepEqual(scroll(zero, { x: -7, y: 1 }), { delta: -7, orientation: "horizontal" });
    assert.equal(scroll(zero, zero), null);
});

test("lazy menus, separators and ordinary actions", () => {
    assert.equal(submenu({ submenu: true, children: [] }), true);
    assert.equal(submenu({ children: [{}] }), true);
    assert.equal(submenu({ type: "separator", submenu: true }), false);
    assert.equal(submenu({ children: [] }), false);
    assert.equal(label({ label: "_Save__as", shortcut: "Ctrl+S" }), "Save_as    Ctrl+S");
});

test("unchecked, checked and indeterminate menu controls", () => {
    assert.equal(mark({}), "");
    assert.equal(mark({ toggleType: "radio" }), "radio_button_unchecked");
    assert.equal(mark({ toggleType: "radio", toggleState: 1 }), "radio_button_checked");
    assert.equal(mark({ toggleType: "checkmark", toggleState: 0 }), "check_box_outline_blank");
    assert.equal(mark({ toggleType: "checkmark", toggleState: 1 }), "check_box");
    assert.equal(mark({ toggleType: "checkmark", toggleState: -1 }), "indeterminate_check_box");
});
