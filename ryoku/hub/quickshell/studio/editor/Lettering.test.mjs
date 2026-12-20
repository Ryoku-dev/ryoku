import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

function read(name) {
    const context = {};
    const src = fs.readFileSync(new URL("./" + name + ".js", import.meta.url), "utf8");
    vm.runInNewContext(src.replace(/^\.pragma library\s*/, ""), context);
    return context;
}

const type = read("Lettering"), studio = read("Studio");
const arc = [{x: 0,y: 1000}, {x: 500,y: 0}, {x: 1000,y: 1000}];

test("letters follow local tangents and keep text clusters intact", () => {
    const glyphs = type.layout(arc, "A\u030A👩🏿‍💻", 800, 200, 0, "center", () => 75);
    assert.equal(glyphs.length, 2);
    assert.equal(glyphs[0].letter, "A\u030A");
    assert.equal(glyphs[1].letter, "👩🏿‍💻");
    assert.ok(glyphs[0].rotation < 0 && glyphs[1].rotation > 0);
    assert.ok(Math.abs(glyphs[0].x + glyphs[1].x - 800) < 1e-7);
});

test("letter widths, tracking and alignment advance by distance", () => {
    const line = [{x:0,y:500},{x:100,y:500},{x:1000,y:500}];
    const positions = align => type.layout(line, "mi", 800, 200, .1, align, c => c === "m" ? 85 : 15);
    assert.ok(positions("left")[0].x < positions("center")[0].x);
    assert.ok(positions("right")[0].x > positions("center")[0].x);
    const [m,i] = positions("center");
    assert.ok(Math.abs(i.x - m.x - .6*m.size) < 1e-7);
    assert.equal(type.layout([], "mi", 800, 200, 0, "", () => 1).length, 0);
});

test("whole-number pixel sizes preserve aspect ratio and snap the top left", () => {
    const l = {x:.305, y:.76, plane:"background"};
    const info = {width:11,height:23};
    const size = {width:630,height:880};
    const snap = studio.pixelFit(l,info,size,4);
    assert.equal(snap.w*size.width,44);
    assert.equal(snap.h*size.height,92);
    assert.ok(Math.abs(snap.x*size.width - 22 - 170) < 1e-7);
    assert.ok(Math.abs(snap.y*size.height - 46 - 623) < 1e-7);
    assert.equal(studio.pixelFit(l,null,size,4),null);
    assert.equal(studio.pixelFit(l,info,size,1.5),null);
    assert.equal(studio.pixelFit(l,{width:1024,height:1024},size,8),null);
});
