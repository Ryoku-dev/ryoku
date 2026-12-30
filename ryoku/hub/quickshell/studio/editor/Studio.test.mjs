import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const source = fs
    .readFileSync(new URL("./Studio.js", import.meta.url), "utf8")
    .replace(/^\.pragma library\s*/, "");
const context = {};
vm.createContext(context);
vm.runInContext(source, context);
const S = context;

// values made in the script's own realm carry its prototypes; compare them as plain data
const plain = v => JSON.parse(JSON.stringify(v));

test("planes draw bottom to top with their baked sizes", () => {
    assert.deepEqual(plain(S.planes), ["background", "art0", "art1", "art2", "art3", "frame", "emblem"]);
    assert.deepEqual(plain(S.planeSize("background")), { width: 1260, height: 1760 });
    assert.deepEqual(plain(S.planeSize("art2")), { width: 1120, height: 780 });
    assert.deepEqual(plain(S.planeSize("frame")), { width: 1260, height: 1760 });
    assert.deepEqual(plain(S.planeSize("emblem")), { width: 512, height: 512 });
    assert.deepEqual(plain(S.planeRect("art0")), { x: 35, y: 112, width: 560, height: 390 });
    assert.equal(S.planeSize("nope"), null);
    assert.equal(S.plane("nope"), null);
});

test("baked sizes keep each plane's card aspect, still and moving", () => {
    for (const name of ["background", "art0", "frame", "emblem"]) {
        const r = S.planeRect(name);
        for (const moving of [false, true]) {
            const b = S.bakedSize(name, moving);
            assert.ok(Math.abs(r.width / r.height - b.width / b.height) < 1e-9, name + (moving ? " moving" : ""));
        }
    }
});

test("moving planes bake at the card's own scale, stills at twice it", () => {
    assert.deepEqual(plain(S.bakedSize("background", false)), { width: 1260, height: 1760 });
    assert.deepEqual(plain(S.bakedSize("background", true)), { width: 630, height: 880 });
    assert.deepEqual(plain(S.bakedSize("frame", true)), { width: 630, height: 880 });
    assert.deepEqual(plain(S.bakedSize("art3", false)), { width: 1120, height: 780 });
    assert.deepEqual(plain(S.bakedSize("art3", true)), { width: 560, height: 390 });
    assert.deepEqual(plain(S.bakedSize("emblem", false)), { width: 512, height: 512 });
    assert.deepEqual(plain(S.bakedSize("emblem", true)), { width: 256, height: 256 });
    assert.equal(S.bakedSize("nope", true), null);
});

test("framesFor is round(loop*12) within 12..72", () => {
    assert.equal(S.framesFor(2.4), 29);
    assert.equal(S.framesFor(1), 12);
    assert.equal(S.framesFor(6), 72);
    assert.equal(S.framesFor(0.2), 12);
    assert.equal(S.framesFor(30), 72);
    assert.equal(S.framesFor("nonsense"), 12);
});

test("snapLoop lands on whole frames", () => {
    assert.equal(S.snapLoop(2.4) * 12, 29);
    assert.equal(S.snapLoop(9), 6);
    assert.equal(S.snapLoop(0), 1);
});

test("newId avoids taken ids", () => {
    const taken = [];
    for (let i = 0; i < 300; i++) {
        const id = S.newId(taken);
        assert.match(id, /^l[0-9a-f]{4}$/);
        assert.ok(!taken.includes(id));
        taken.push(id);
    }
    assert.match(S.newId([], "g"), /^g[0-9a-f]{4}$/);
});

test("clamp keeps numbers in range and rejects junk", () => {
    assert.equal(S.clamp(5, 0, 1), 1);
    assert.equal(S.clamp(-5, 0, 1), 0);
    assert.equal(S.clamp(0.5, 0, 1), 0.5);
    assert.equal(S.clamp(NaN, 0.01, 4), 0.01);
});

test("clampLayer brings a layer inside the project limits without touching other fields", () => {
    const l = S.clampLayer({
        id: "l0001", kind: "icon", name: "x".repeat(40), w: 9, h: 0, skewX: 90, opacity: 3,
        outline: { width: 1 }, rotation: 45, x: 0.5, y: 0.5,
        motion: [{ preset: "spin", amount: 5, speed: 7.6, phase: 2 }, { preset: "bob" }, { preset: "sway" }, { preset: "pulse" }]
    });
    assert.equal(l.id, "l0001");
    assert.equal(l.kind, "icon");
    assert.equal(l.name.length, 24);
    assert.equal(l.w, 4);
    assert.equal(l.h, 0.01);
    assert.equal(l.skewX, 60);
    assert.equal(l.opacity, 1);
    assert.deepEqual(plain(l.outline), { width: 0.2, color: "#000000" });
    assert.equal(l.motion.length, 3);
    assert.deepEqual(plain(l.motion[0]), { preset: "spin", amount: 2, speed: 4, phase: 1 });
    assert.deepEqual(plain(l.motion[1]), { preset: "bob", amount: 1, speed: 1, phase: 0 });
});

const project = (layers, assets = {}) => ({ loop: 2.4, layers, assets });
const still = (plane, extra = {}) => ({ id: "l" + plane, plane, kind: "icon", visible: true, motion: [], ...extra });

test("planeAnimated sees motion and moving pictures, not hidden layers", () => {
    const p = project([
        still("art0"),
        still("art1", { motion: [{ preset: "spin" }] }),
        still("art2", { kind: "image", src: "a.webp" }),
        still("art3", { kind: "image", src: "b.png" }),
        still("frame", { visible: false, motion: [{ preset: "spin" }] })
    ], {
        "a.webp": { width: 10, height: 10, frames: 4, durations: [100, 100, 100, 100] },
        "b.png": { width: 10, height: 10, frames: 1, durations: [0] }
    });
    assert.equal(S.planeAnimated(p, "art0"), false);
    assert.equal(S.planeAnimated(p, "art1"), true);
    assert.equal(S.planeAnimated(p, "art2"), true);
    assert.equal(S.planeAnimated(p, "art3"), false);
    assert.equal(S.planeAnimated(p, "frame"), false);
    assert.equal(S.planeAnimated(p, "background"), false);
});

test("bakePlan lists only planes with visible layers, in draw order, moving ones at card scale", () => {
    const p = project([
        still("emblem"),
        still("art1", { motion: [{ preset: "bob" }] }),
        still("background"),
        still("frame", { visible: false })
    ]);
    assert.deepEqual(plain(S.bakePlan(p)), [
        { name: "background", frames: 1, width: 1260, height: 1760 },
        { name: "art1", frames: 29, width: 560, height: 390 },
        { name: "emblem", frames: 1, width: 512, height: 512 }
    ]);
    assert.deepEqual(plain(S.bakePlan(project([]))), []);
});

const moving = (plane, extra = {}) => still(plane, { motion: [{ preset: "spin" }], ...extra });

test("budget counts every frame of the plan plus what the bake adds", () => {
    // the refused bake: moving burst, star, skull, a GIF, still text and emblem over 2 s
    const p = {
        loop: 2,
        layers: [
            moving("background"),
            moving("art0"),
            moving("art1"),
            still("art2", { kind: "image", src: "a.gif" }),
            still("art3", { kind: "text" }),
            still("emblem")
        ],
        assets: { "a.gif": { width: 10, height: 10, frames: 12, durations: [] } },
        card: { effects: [{ id: "embers" }] }
    };
    const b = plain(S.budget(p));
    const want = 630 * 880 * 24 + 3 * 560 * 390 * 24 + 1120 * 780 + 512 * 512 + 560 * 390;
    assert.equal(b.pixels, want);
    assert.equal(b.limit, 64000000);
    assert.equal(b.fraction, want / 64000000);
    assert.ok(b.fraction < 1);
    assert.equal(b.heaviest, "background");
    assert.equal(b.heaviestMoves, true);
});

test("budget adds the drawn emblem and blank art, and glow only with art and a glow effect", () => {
    const empty = plain(S.budget({ loop: 2, layers: [], card: { effects: [{ id: "embers" }] } }));
    assert.equal(empty.pixels, 512 * 512 + 1120 * 780);
    assert.equal(empty.heaviest, "");
    assert.equal(plain(S.budget(null)).pixels, 512 * 512 + 1120 * 780);
    const foil = plain(S.budget({ loop: 2, layers: [still("art0")], card: { effects: [{ id: "foil" }] } }));
    assert.equal(foil.pixels, 1120 * 780 + 512 * 512);
    assert.equal(foil.heaviestMoves, false);
});

test("budget goes over the limit with every plane moving for six seconds", () => {
    const p = { loop: 6, layers: S.planes.map(name => moving(name)), card: { effects: [] } };
    const b = plain(S.budget(p));
    assert.equal(b.pixels, 72 * (2 * 630 * 880 + 4 * 560 * 390 + 256 * 256));
    assert.ok(b.fraction > 1);
    // background and frame weigh the same; the first in name order is named
    assert.equal(b.heaviest, "background");
});

test("layers restack within their plane, together and in their own order", () => {
    const list = ["a", "b", "c", "d"].map(id => ({ id }));
    const order = (ids, how) => S.reorder(list, ids, how).map(l => l.id).join("");
    assert.equal(order(["a", "c"], "front"), "bdac");
    assert.equal(order(["b", "d"], "back"), "bdac");
    assert.equal(order(["a", "b"], "forward"), "cabd");
    assert.equal(order(["c", "d"], "forward"), "abcd");
    assert.equal(order(["c", "d"], "backward"), "acdb");
    assert.equal(order(["a"], "backward"), "abcd");
});

test("each set of QML files gets its own spelling of the same path", () => {
    const at = qml => S.qmlUrl({ dir: "/home/a/p", data: { qml } }, "Rain.qml");
    const one = at({ "Rain.qml": "0123abcd" }), two = at({ "Rain.qml": "0123abcd", "Fog.qml": "0123abce" });
    assert.notEqual(one, two);
    for (const url of [one, two])
        assert.equal(new URL(url).pathname.replace(/\/+/g, "/"), "/home/a/p/qml/Rain.qml");
    assert.equal(at({}).length > 0 && S.qmlUrl({ dir: "/p", data: {} }, "../x.qml"), "");
});

test("puppet links exclude descendants and release a separated parent", () => {
    const root = {id:"root", plane:"frame"};
    const middle = {id:"middle", plane:"frame", parentPart:"root"};
    const tip = {id:"tip", plane:"frame", parentPart:"middle"};
    const other = {id:"other", plane:"art1"};
    const parts = [root,middle,tip,other];
    assert.deepEqual(plain(S.rigParents(parts,root)),[]);
    assert.deepEqual(plain(S.rigParents(parts,middle)),[root]);
    assert.equal(S.releaseParts([middle,tip])[0].parentPart,"");
    assert.equal(S.releaseParts([middle,tip])[1].parentPart,"middle");
    assert.equal(middle.parentPart,"root");
});

test("a photo or GIF can cover a card without distortion, then fit whole", () => {
    for (const plane of ["background", "frame", "art0"]) {
        const target = S.planeSize(plane);
        for (const source of [{width: 1600, height: 900}, {width: 512, height: 1050}, {width: 630, height: 880}]) {
            const fill = S.framePicture(plane, source, true);
            const fit = S.framePicture(plane, source, false);
            assert.equal(Math.round(Math.min(fill.w, fill.h) * 1000), 1000);
            assert.equal(Math.round(Math.max(fit.w, fit.h) * 1000), 1000);
            for (const p of [fit, fill]) {
                assert.equal(p.x, .5);
                assert.equal(p.y, .5);
                assert.ok(Math.abs((p.w * target.width) / (p.h * target.height) - source.width / source.height) < 1e-10);
            }
        }
    }
    assert.equal(S.framePicture("background", {width: 5000, height: 300}, true).w, S.LIMITS.sizeMax);
});

test("a new design gets a name the shelf does not have yet, within ryoku-hub's 24 characters", () => {
    assert.equal(S.freshName("My card", []), "My card");
    assert.equal(S.freshName("My card", ["My card", "My card 2"]), "My card 3");
    const long = "IMG_20261224_183022_portrait_final";
    assert.equal(S.freshName(long, []), "IMG_20261224_183022_port");
    assert.equal(S.freshName(long, ["IMG_20261224_183022_port"]), "IMG_20261224_183022_po 2");
    assert.equal([...S.freshName("🌙".repeat(30), [])].length, 24);
});
