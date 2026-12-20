import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const vmScope = {};
vm.runInNewContext(fs.readFileSync(new URL("./PinLayout.js", import.meta.url), "utf8").replace(/^\.pragma library\s*/, ""), vmScope);

test("the drag anchor survives flipping and resizing", () => {
    const sticker = { pinMoved: true, pinX: 0, pinY: 1 };
    const at = size => vmScope.position(sticker, size, 630, 880, null);
    assert.equal(at(70).x, 0);
    assert.equal(at(70).y, 810);
    assert.equal(at(161).y, 719);
});

test("no pin or scanner edge is clipped when the two are dragged together", () => {
    for (const size of [70, 116, 162]) {
        for (const pinX of [0, .25, .5, .75, 1]) {
            for (const pinY of [0, .25, .5, .75, 1]) {
                const sticker = { pinMoved: true, pinX, pinY };
                const code = { x: Math.round(434 * pinX), y: Math.round(641 * pinY), width: 196, height: 239 };
                const { x, y } = vmScope.position(sticker, size, 630, 880, code);
                assert.ok(x >= 0 && y >= 0 && x + size <= 630 && y + size <= 880);
                assert.ok(x + size + 6 <= code.x || y + size + 6 <= code.y ||
                          x >= code.x + code.width + 6 || y >= code.y + code.height + 6);
            }
        }
    }
});
test("a thumbnail pin clears the front sticker even when the scene puts it on the back", () => {
    const sticker = { back:true, finish:"orbit", large:true, details:true, pinMoved:true, pinX:1, pinY:1 };
    const code = vmScope.posterCode(sticker, 630, 880);
    const pos = vmScope.position(sticker, 116, 630, 880, code);
    assert.ok(pos.x + 116 < code.x || pos.y + 116 < code.y);
    assert.equal(code.width, 196);
    assert.equal(code.height, 239);
});
