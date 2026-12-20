// SceneView's clamps and rules, held to SceneView.qml (the line numbers), TradingCard.qml
// navigateScene and MeshHandles.qml.
import assert from "node:assert/strict";
import { test } from "node:test";
import type { CardScene } from "../src/shared/project.ts";
import type { SceneView, SceneViewInputs } from "../src/render/scenes/view.ts";
import { createSceneView, defaultMesh, projectMesh, worlds } from "../src/render/scenes/view.ts";

const settings = (value: object) => value as Partial<CardScene>;
const close = (actual: number, expected: number, what = "") =>
  assert.ok(Math.abs(actual - expected) < 1e-9, `${what}: ${actual} is not ${expected}`);
const frames = (view: SceneView, count: number, dt = 0.1) => {
  for (let i = 0; i < count; i++) view.advance(dt);
};

test("presets outside the worlds list are the pond, and only the dragon orbits (:18-19, :24)", () => {
  for (const preset of worlds) assert.equal(createSceneView({ settings: settings({ preset }) }).preset, preset);
  for (const value of [null, {}, { preset: "" }, { preset: "print" }, { preset: "../../other" }, { preset: 3 }])
    assert.equal(createSceneView({ settings: value as Partial<CardScene> | null }).preset, "pond");
  assert.deepEqual(worlds.filter(preset => createSceneView({ settings: settings({ preset }) }).orbitOnly), ["dragon"]);
  assert.deepEqual([worlds.indexOf("aurora"), worlds.indexOf("mesh"), worlds.indexOf("cloud")], [3, 5, 6], "World.qml presetId");
});

test("settings give the camera and the look, with the QML defaults (:20-27, :38-48)", () => {
  const city = createSceneView({ settings: settings({ preset: "city", yaw: 10, pitch: -4, zoom: 1.5, wind: 0.3, amount: 0, night: true }) }).state();
  assert.deepEqual([city.yaw, city.pitch, city.zoom, city.wind, city.amount, city.night], [10, -4, 1.5, 0.3, 0, true]);
  assert.deepEqual(createSceneView().state(), {
    seconds: 0, phase: 0, yaw: 0, pitch: 0, zoom: 1, opening: 0, ripple: 0, touch: { x: 0.5, y: 0.5 }, ground: { x: 0, y: 0 },
    grabbed: -1, bend: 0, releaseBend: 0, night: false, wind: 0, amount: 0.8, reducedMotion: false,
  });
  assert.equal(createSceneView({ settings: settings({ zoom: 0 }) }).state().zoom, 1, "zoom 0 means 1");
});

test("turn keeps worlds within 66 degrees, the cloud within 180, and the lift within 25 (:79-81)", () => {
  const pond = createSceneView();
  pond.turn(50, 20);
  pond.turn(50, 20);
  assert.deepEqual([pond.pan, pond.lift], [66, 25]);
  pond.turn(-500, -500);
  assert.deepEqual([pond.pan, pond.lift], [-66, -25]);
  const cloud = createSceneView({ settings: settings({ preset: "cloud" }) });
  cloud.turn(170, 0);
  cloud.turn(20, 0);
  assert.equal(cloud.pan, 180);
  cloud.turn(-400, 30);
  assert.deepEqual([cloud.pan, cloud.lift], [-180, 25]);
});

test("the dragon orbits all the way round and keeps its elevation within 1 to 60 degrees (:73-77)", () => {
  const dragon = createSceneView({ settings: settings({ preset: "dragon", pitch: 10, zoom: 2 }) });
  dragon.turn(350, 0);
  dragon.turn(15, 0);
  assert.equal(dragon.pan, 5, "365 wraps to 5");
  dragon.turn(-20, 0);
  assert.equal(dragon.pan, -15, "the remainder keeps its sign, as in QML");
  dragon.turn(0, 100);
  assert.equal(dragon.lift, 35, "45 - pitch");
  dragon.turn(0, -100);
  assert.equal(dragon.lift, -24, "-14 - pitch");
  assert.equal(Math.max(1, Math.min(60, 15 + dragon.state().pitch)), 1, "Dragon.qml:13 elevation");
  assert.equal(dragon.state().zoom, 1, "the dragon never zooms");
});

test("the wheel pinches within 0.8 and 1.6; the dragon and a passive view let the page scroll (:166-172)", () => {
  const pond = createSceneView({ settings: settings({ zoom: 2 }), interactive: true });
  assert.equal(pond.wheel(120), true);
  close(pond.pinch, 1.1, "a notch");
  close(pond.state().zoom, 2.2, "zoom");
  pond.wheel(12000);
  assert.equal(pond.pinch, 1.6);
  pond.wheel(-12000);
  assert.equal(pond.pinch, 0.8);
  const passive = createSceneView();
  assert.deepEqual([passive.wheel(120), passive.pinch], [false, 1]);
  const dragon = createSceneView({ settings: settings({ preset: "dragon" }), interactive: true });
  assert.deepEqual([dragon.wheel(120), dragon.pinch], [false, 1]);
});

test("the reveal runs 1 to 0 over 1.8 s OutCubic and pauses with playing (:93-102)", () => {
  const view = createSceneView({ settings: settings({ yaw: 5, pitch: 2 }), time: 0 });
  view.replay();
  const start = view.state();
  assert.deepEqual([start.opening, start.yaw, start.pitch], [1, 37, 12], "it starts at once, even paused");
  frames(view, 5);
  assert.equal(view.state().opening, 1, "paused while not playing");
  view.update({ playing: true });
  frames(view, 9);
  close(view.state().opening, 0.125, "(1 - 0.5)^3 at half time");
  close(view.state().yaw, 5 + 0.125 * 32, "yaw");
  view.update({ playing: false });
  frames(view, 5);
  close(view.state().opening, 0.125, "held while paused");
  view.update({ playing: true });
  view.advance(5);
  close(view.state().opening, (1 - 1 / 1.8) ** 3, "a long frame counts 0.1 s");
  frames(view, 7);
  view.advance(0.0999);
  assert.ok(view.state().opening > 0, "still running just before 1.8 s");
  view.advance(0.0002);
  assert.equal(view.state().opening, 0, "done at 1.8 s");
});

test("a tap's ripple runs 1 to 0 over 1.7 s, evenly, and pauses with playing (:103-111)", () => {
  const view = createSceneView({ settings: settings({ preset: "garden" }), time: 0 });
  view.tap(0.2, 0.3);
  assert.deepEqual([view.state().ripple, view.state().touch], [1, { x: 0.2, y: 0.3 }]);
  frames(view, 3);
  assert.equal(view.state().ripple, 1, "paused while not playing");
  view.update({ playing: true });
  frames(view, 10, 0.085);
  close(view.state().ripple, 0.5, "half way");
  view.update({ playing: false });
  frames(view, 3);
  close(view.state().ripple, 0.5, "held while paused");
  view.update({ playing: true });
  frames(view, 8);
  view.advance(0.0499);
  assert.ok(view.state().ripple > 0, "still running just before 1.7 s");
  view.advance(0.0002);
  assert.equal(view.state().ripple, 0, "done at 1.7 s");
});

test("a tap asks pond, city and aurora for the ground under it in view pixels; the dragon ignores taps (:83-91)", () => {
  for (const preset of worlds) {
    const asked: number[][] = [];
    const view = createSceneView({
      settings: settings({ preset }), width: 400, height: 600,
      scene: { hitGround: (x, y) => (asked.push([x, y]), { x: -3, y: 7 }) },
    });
    view.tap(0.5, 0.25);
    const state = view.state();
    if (preset === "dragon") {
      assert.deepEqual([state.touch, state.ripple, asked], [{ x: 0.5, y: 0.5 }, 0, []]);
      continue;
    }
    const grounded = preset === "pond" || preset === "city" || preset === "aurora";
    assert.deepEqual(asked, grounded ? [[200, 150]] : [], preset);
    assert.deepEqual(state.ground, grounded ? { x: -3, y: 7 } : { x: 0, y: 0 }, preset);
    assert.deepEqual([state.touch, state.ripple], [{ x: 0.5, y: 0.25 }, 1], preset);
  }
  const early = createSceneView();
  early.tap(0.1, 0.9);
  assert.deepEqual([early.state().ground, early.state().ripple], [{ x: 0, y: 0 }, 1], "a tap before the scene is ready");
});

test("a drag turns by 130, or 280 for the dragon, over the width and by 88 over the height (:151-158)", () => {
  const pond = createSceneView({ interactive: true, width: 630, height: 880 });
  pond.press(300, 400);
  pond.move(290, 410);
  close(pond.pan, 10 * 130 / 630, "pan");
  close(pond.lift, 10 * 88 / 880, "lift");
  pond.move(280, 400);
  close(pond.pan, 20 * 130 / 630, "each move turns from the previous point");
  close(pond.lift, 0, "lift back");
  pond.release(280, 400);
  assert.deepEqual([pond.state().ripple, pond.state().touch], [0, { x: 0.5, y: 0.5 }], "20 px is a drag, not a tap");
  const dragon = createSceneView({ settings: settings({ preset: "dragon" }), interactive: true, width: 630, height: 880 });
  dragon.press(300, 400);
  dragon.move(290, 400);
  close(dragon.pan, 10 * 280 / 630, "the dragon turns faster");
});

test("a press that moves less than 5 px is a tap where it is released (:163-164)", () => {
  const view = createSceneView({ interactive: true, width: 630, height: 880 });
  view.press(100, 100);
  view.move(103, 103);
  view.release(103, 103.9);
  assert.deepEqual([view.state().touch, view.state().ripple], [{ x: 103 / 630, y: 103.9 / 880 }, 1]);
  view.tap(0.5, 0.5);
  view.press(100, 100);
  view.release(103, 104);
  assert.deepEqual(view.state().touch, { x: 0.5, y: 0.5 }, "5 px is a drag");
});

test("the garden bends a grabbed branch up to 37 and hands the bend back on release (:146-165)", () => {
  const asked: number[][] = [];
  const scene = { branchAt: (x: number, y: number) => (asked.push([x, y]), x < 315 ? 2 : -1) };
  const garden = createSceneView({ settings: settings({ preset: "garden" }), interactive: true, scene, width: 630, height: 880 });
  garden.press(200, 300);
  assert.deepEqual([asked, garden.state().grabbed], [[[200, 300]], 2]);
  garden.move(230, 500);
  close(garden.state().bend, -30 * 152 / 630, "bend");
  assert.deepEqual([garden.pan, garden.lift], [0, 0], "a branch drag leaves the camera");
  garden.move(400, 300);
  assert.equal(garden.state().bend, -37);
  garden.move(-100, 300);
  assert.equal(garden.state().bend, 37);
  garden.release(-100, 300);
  let state = garden.state();
  assert.deepEqual([state.releaseBend, state.bend, state.grabbed, state.ripple], [37, 0, 2, 1], "the grove keeps its branch for the burst");
  assert.deepEqual(state.touch, { x: -100 / 630, y: 300 / 880 }, "a branch release always taps");
  garden.press(200, 300);
  garden.move(260, 300);
  garden.cancel();
  state = garden.state();
  assert.deepEqual([state.bend, state.releaseBend], [0, 37], "a canceled press drops the bend and keeps the last release");
  garden.press(400, 300);
  assert.equal(garden.state().grabbed, -1);
  garden.move(390, 300);
  assert.ok(garden.pan > 0, "off a branch the drag turns the camera");
  asked.length = 0;
  const pond = createSceneView({ interactive: true, scene });
  pond.press(200, 300);
  assert.deepEqual([asked, pond.state().grabbed], [[], -1], "only the garden has branches");
});

test("a passive or fallen-back view ignores the pointer, and one that turns off mid-press cancels it (:140, :159)", () => {
  for (const view of [createSceneView(), createSceneView({ interactive: true, webgl2: false })]) {
    view.press(100, 100);
    view.move(200, 200);
    view.release(200, 200);
    view.doubleClick();
    assert.deepEqual([view.pan, view.lift, view.state().ripple, view.cursor()], [0, 0, 0, ""]);
  }
  const garden = createSceneView({ settings: settings({ preset: "garden" }), interactive: true, scene: { branchAt: () => 0 } });
  assert.equal(garden.cursor(), "grab");
  garden.press(200, 300);
  garden.move(260, 300);
  assert.equal(garden.cursor(), "grabbing");
  assert.ok(garden.state().bend < 0);
  garden.update({ interactive: false });
  garden.release(260, 300);
  const state = garden.state();
  assert.deepEqual([state.bend, state.releaseBend, state.ripple], [0, 0, 0]);
});

test("a double click resets the camera and replays the reveal; the dragon keeps its angle (:173-179, :64-71)", () => {
  const pond = createSceneView({ interactive: true });
  pond.turn(20, 10);
  pond.wheel(240);
  pond.doubleClick();
  assert.deepEqual([pond.pan, pond.lift, pond.pinch, pond.state().opening], [0, 0, 1, 1]);
  const dragon = createSceneView({ settings: settings({ preset: "dragon" }), interactive: true, playing: true });
  dragon.turn(20, 5);
  dragon.advance(0.1);
  dragon.doubleClick();
  assert.deepEqual([dragon.pan, dragon.lift], [20, 5]);
  close(dragon.state().seconds, 0.1, "and its clock");
  dragon.replay();
  assert.deepEqual([dragon.state().seconds, dragon.state().opening], [0, 0], "replay restarts the dragon's loop, never a reveal");
});

test("keys follow TradingCard.navigateScene: arrows turn by 5 and 4, Space taps at .5, .55 except on the dragon", () => {
  const view = createSceneView(); // navigateScene does not ask whether the view is interactive
  assert.equal(view.key("ArrowLeft"), true);
  assert.equal(view.pan, -5);
  view.key("ArrowRight");
  view.key("ArrowRight");
  assert.equal(view.pan, 5);
  view.key("ArrowUp");
  assert.equal(view.lift, 4);
  view.key("ArrowDown");
  view.key("ArrowDown");
  assert.equal(view.lift, -4);
  assert.equal(view.key(" "), true);
  assert.deepEqual([view.state().touch, view.state().ripple], [{ x: 0.5, y: 0.55 }, 1]);
  for (const other of ["Enter", "a", "Escape"]) assert.equal(view.key(other), false);
  const dragon = createSceneView({ settings: settings({ preset: "dragon" }) });
  assert.equal(dragon.key(" "), false, "the page keeps Space");
  assert.deepEqual(dragon.state().touch, { x: 0.5, y: 0.5 });
  assert.equal(dragon.key("ArrowLeft"), true);
  assert.equal(dragon.pan, -5);
});

test("the own clock adds min(dt, 0.1) modulo 6 only while playing, drawn, in motion and without host time (:28-29, :112-115)", () => {
  const view = createSceneView({ playing: true });
  frames(view, 30);
  close(view.state().seconds, 3, "seconds");
  close(view.state().phase, Math.PI, "half a cycle");
  view.advance(5);
  close(view.state().seconds, 3.1, "a long frame counts 0.1 s");
  frames(view, 30);
  close(view.state().seconds, 0.1, "modulo 6");
  const stops: [string, Partial<SceneViewInputs>][] = [
    ["paused", { playing: false }], ["fallen back", { webgl2: false }],
    ["reduced motion", { reducedMotion: true }], ["host time", { time: 2 }],
  ];
  for (const [why, change] of stops) {
    const stopped = createSceneView({ playing: true, ...change });
    frames(stopped, 5);
    stopped.update({ playing: true, webgl2: true, reducedMotion: false, time: -1 });
    assert.equal(stopped.state().seconds, 0, why);
  }
  const hosted = createSceneView({ playing: true, time: 2.5 }).state();
  assert.equal(hosted.seconds, 2.5);
  close(hosted.phase, 2.5 * Math.PI / 3, "phase");
});

test("reduced motion holds the scene at 0 s without reveal or ripple, and turning it on stops them (:28, :51-57)", () => {
  const view = createSceneView({ settings: settings({ preset: "garden" }), interactive: true, playing: true, time: 2, scene: { branchAt: () => 1 } });
  view.replay();
  view.press(200, 300);
  view.move(250, 300);
  view.release(250, 300);
  let state = view.state();
  assert.ok(state.opening === 1 && state.ripple === 1 && state.releaseBend < 0 && state.grabbed === 1 && state.seconds === 2);
  view.update({ reducedMotion: true });
  state = view.state();
  assert.deepEqual(
    [state.seconds, state.opening, state.ripple, state.grabbed, state.bend, state.releaseBend, state.reducedMotion],
    [0, 0, 0, -1, 0, 0, true],
  );
  view.replay();
  view.tap(0.4, 0.6);
  state = view.state();
  assert.deepEqual([state.opening, state.ripple, state.touch], [0, 0, { x: 0.4, y: 0.6 }], "taps still land, without the wave");
  assert.equal(view.needsFrames(), false);
});

test("a new preset starts with a fresh camera and no effects; other changes keep them (:58-62)", () => {
  const view = createSceneView({ settings: settings({ preset: "garden" }), interactive: true, scene: { branchAt: () => 0 } });
  view.turn(10, 5);
  view.wheel(120);
  view.replay();
  view.press(200, 300);
  view.move(150, 300);
  view.release(150, 300);
  view.update({ settings: settings({ preset: "garden", wind: 0.5 }) });
  assert.deepEqual([view.pan, view.lift, view.state().opening, view.state().grabbed], [10, 5, 1, 0]);
  close(view.pinch, 1.1, "pinch kept");
  view.update({ settings: settings({ preset: "pond" }) });
  const state = view.state();
  assert.deepEqual(
    [view.pan, view.lift, view.pinch, state.opening, state.ripple, state.grabbed, state.releaseBend],
    [0, 0, 1, 0, 0, -1, 0],
  );
  view.turn(3, 3);
  view.update({ settings: settings({ preset: "unknown" }) });
  assert.deepEqual([view.preset, view.pan], ["pond", 3], "an unknown preset is still the pond");
});

test("worlds need WebGL2, the dragon and the tidepool draw without it, a failed scene falls back; posters (:13-19, :124-137)", () => {
  for (const preset of worlds) {
    const soft = createSceneView({ settings: settings({ preset, night: true }), webgl2: false });
    const drawn = preset === "dragon" || preset === "tidepool";
    assert.equal(soft.fallback, !drawn, preset);
    assert.equal(soft.poster(), drawn ? null : preset === "cloud" ? "CloudPoster" : `${preset}-night.webp`, preset);
    assert.equal(createSceneView({ settings: settings({ preset }) }).poster(), null, preset);
  }
  const failed = createSceneView({ settings: settings({ preset: "mesh" }), failed: true });
  assert.deepEqual([failed.fallback, failed.poster()], [true, "mesh.webp"]);
  failed.update({ failed: false });
  assert.deepEqual([failed.fallback, failed.poster()], [false, null]);
  const dragon = createSceneView({ settings: settings({ preset: "dragon" }), failed: true });
  assert.equal(dragon.poster(), "dragon.webp", "the rule names a still that does not ship, as in QML");
});

test("needsFrames asks for frames only while the clock, the reveal or the ripple moves", () => {
  const view = createSceneView({ time: 1 });
  assert.equal(view.needsFrames(), false, "at rest");
  view.update({ playing: true });
  assert.equal(view.needsFrames(), false, "the host's time needs no frames of the view's own");
  view.replay();
  assert.equal(view.needsFrames(), true, "the reveal");
  view.update({ playing: false });
  assert.equal(view.needsFrames(), false, "a paused reveal");
  view.update({ playing: true });
  frames(view, 19);
  assert.equal(view.needsFrames(), false, "the reveal ended");
  view.tap(0.5, 0.5);
  assert.equal(view.needsFrames(), true, "the ripple");
  frames(view, 18);
  view.update({ time: -1 });
  assert.equal(view.needsFrames(), true, "the own clock");
  view.update({ reducedMotion: true });
  assert.equal(view.needsFrames(), false, "reduced motion");
});

test("the mesh travels its saved points, or defaultMesh, once per 6 s (MeshHandles.qml:10-19)", () => {
  assert.deepEqual(defaultMesh.map(p => p.color), ["#231057", "#ff6178", "#16ded2", "#7345ff"]);
  const at = (value: object, time: number) => projectMesh(settings(value), createSceneView({ settings: settings(value), time }).state());
  let mesh = at({ preset: "mesh" }, 3);
  assert.equal(mesh.points, defaultMesh);
  close(mesh.projected[0].x, 0.39, "half a loop reaches toX");
  close(mesh.projected[0].y, 0.29, "and toY");
  mesh = at({ preset: "mesh" }, 6);
  close(mesh.projected[0].x, 0.15, "a whole loop returns to x");
  close(mesh.projected[0].y, 0.14, "and y");
  const saved = defaultMesh.map(p => ({ ...p, x: p.x / 2 }));
  assert.equal(at({ preset: "mesh", mesh: saved }, 0).points, saved);
  assert.equal(at({ preset: "mesh", mesh: saved.slice(0, 3) }, 0).points, defaultMesh, "anything but four points");
  mesh = at({ preset: "mesh", yaw: 18, pitch: 13, zoom: 2 }, 0);
  close(mesh.projected[0].x, 0.5 + 0.1 + (0.15 - 0.5) * 2, "pan and zoom");
  close(mesh.projected[0].y, 0.5 + 0.1 + (0.14 - 0.5) * 2, "lift and zoom");
  const view = createSceneView({ settings: settings({ preset: "mesh" }), time: 0 });
  view.replay();
  close(projectMesh(settings({ preset: "mesh" }), view.state()).projected[0].x, 0.5 + 32 / 180 + (0.15 - 0.5) / 1.43, "the reveal");
});
