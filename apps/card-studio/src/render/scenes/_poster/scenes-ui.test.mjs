// After npm run build, run node --test src/render/scenes/_poster/scenes-ui.test.mjs.
// The scenes and posters draw through a WebGL2 renderer, as in the app, and the
// checks read back what reached the GPU rather than the canvases behind it.
import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

if (!process.versions.electron) {
  const { test } = await import("node:test");
  const { build } = await import("vite");
  const { default: electron } = await import("electron");
  const { sandbox } = await import("../../../../scripts/sandbox.mjs");
  test("Moonfang shaders, illustrations, tap and scene posters", { timeout: 60000 }, async t => {
    const scenes = join(import.meta.dirname, "..");
    const from = path => JSON.stringify(join(scenes, path));
    // one page script holding three and every module the checks drive
    const entry = `export * as THREE from "three";
      export { blit } from ${from("../core/context.ts")};
      export { createPoster } from ${from("_poster/index.ts")};
      export { default as dragon } from ${from("dragon/index.ts")};
      export { default as tidepool } from ${from("tidepool/index.ts")};`;
    const [bundle] = await build({
      logLevel: "error",
      define: { "process.env.NODE_ENV": JSON.stringify("production") },
      plugins: [{ name: "scenes-ui", enforce: "pre", resolveId: id => (id === "scenes-ui" ? "\0scenes-ui" : null), load: id => (id === "\0scenes-ui" ? entry : null) }],
      build: { write: false, lib: { entry: "scenes-ui", name: "Scenes", formats: ["iife"] }, rollupOptions: { input: "scenes-ui" } },
    });
    const box = await sandbox();
    box.mockEngine();
    t.after(() => box.close());
    const script = join(box.root, "scenes.js");
    writeFileSync(script, bundle.output[0].code);
    const result = await box.run(electron, ["--ozone-override-screen-size=1280,1024", import.meta.filename, script]);
    assert.equal(result.code, 0, result.stderr);
  });
} else {
  const { app } = await import("electron");
  const { registerScheme, serveScheme } = await import("../../../../dist-electron/protocol.mjs");
  const { openWindow } = await import("../../../../dist-electron/window.mjs");
  registerScheme();
  app.whenReady().then(async () => {
    serveScheme();
    const win = openWindow({ hidden: true, width: 630, height: 880, route: "#/harness/scene/dragon?night=1" });
    const page = win.webContents;
    for (let i = 0; i < 100 && !await page.executeJavaScript("!!window.__harnessReady"); i++) await sleep(50);
    assert.equal(await page.executeJavaScript("!!window.__harnessReady"), true);
    // A shader error can still yield a successful shot with only sky and sparks.
    // Count the bright bone pixels on the head, above the lanterns.
    const pixels = (await page.capturePage(undefined, { stayHidden: true })).toBitmap();
    let bright = 0;
    for (let i = 0; i < 630 * 440 * 4; i += 4) if (pixels[i + 1] > 200) bright++;
    assert.ok(bright > 5000, "missing skull");
    const code = readFileSync(process.argv.at(-1), "utf8");
    const result = await page.executeJavaScript(code + "\n(" + checkScenes.toString() + ")(Scenes)");
    assert.deepEqual(result, { drawn: true, pairs: 6, cloud: true, resized: true, glow: true, tap: true, paused: true, sharp: true, sealed: true, unposted: true, eye: true });
    app.exit(0);
  }).catch(error => { console.error(error); app.exit(1); });
}

async function checkScenes({ THREE, blit, createPoster, dragon, tidepool }) {
  const context = dpr => {
    const renderer = new THREE.WebGLRenderer({ alpha: true, premultipliedAlpha: true });
    renderer.setPixelRatio(1);
    renderer.autoClear = false;
    return { renderer, dpr, appUrl: path => "studio://" + path, invalidate() {} };
  };
  const ctx = context(1);
  // a texture as the GPU holds it, drawn into a w x h target: bottom row first
  const read = (texture, w, h) => {
    const target = new THREE.WebGLRenderTarget(w, h, { depthBuffer: false });
    ctx.renderer.setRenderTarget(target);
    ctx.renderer.setClearColor(0, 0);
    ctx.renderer.clear();
    blit(ctx.renderer, texture, target);
    const pixels = new Uint8Array(w * h * 4);
    ctx.renderer.readRenderTargetPixels(target, 0, 0, w, h, pixels);
    target.dispose();
    return pixels;
  };
  const same = (a, b) => a.length === b.length && a.every((v, i) => v === b[i]);
  const at = (pixels, w, h, x, y) => pixels.subarray(((h - 1 - y) * w + x) * 4, ((h - 1 - y) * w + x) * 4 + 4);
  const state = { night: false, phase: 0, yaw: 0, pitch: 0, zoom: 1, wind: 0.12, amount: 0.84, ripple: 0, touch: { x: 0.33, y: 0.64 } };
  const night = { ...state, night: true };

  // a frame asked for before the stills load must not stay blank once they have
  const early = createPoster(ctx, { preset: "pond" });
  early.resize(126, 176);
  read(early.render(state), 126, 176);
  await early.ready;
  const drawn = read(early.render(state), 126, 176).some((v, i) => i % 4 === 3 && v === 255);
  early.dispose();

  let pairs = 0;
  for (const preset of ["pond", "city", "aurora", "garden", "mesh", "cosmos"]) {
    const scene = createPoster(ctx, { preset });
    await scene.ready;
    scene.resize(126, 176);
    if (!same(read(scene.render(state), 126, 176), read(scene.render(night), 126, 176))) pairs++;
    scene.dispose();
  }
  const dots = createPoster(ctx, { preset: "cloud" });
  dots.resize(126, 176);
  const blank = read(dots.render(state), 126, 176);
  dots.update({ preset: "cloud", cloud: "gICA/wAA" });
  const cloud = !same(blank, read(dots.render(state), 126, 176));
  dots.dispose();

  // a poster resized after its first frame, against a new one at that size
  const fresh = async (settings, w, h, s) => {
    const poster = createPoster(ctx, settings);
    await poster.ready;
    poster.resize(w, h);
    const pixels = read(poster.render(s), w, h);
    poster.dispose();
    return pixels;
  };
  let resized = true;
  for (const settings of [{ preset: "pond" }, { preset: "cloud", cloud: "gICA/wAA" }]) {
    const live = createPoster(ctx, settings);
    await live.ready;
    live.resize(252, 352);
    read(live.render(state), 252, 352);
    for (const [w, h, s] of [[378, 528, night], [189, 264, state]]) {
      live.resize(w, h);
      resized &&= same(read(live.render(s), w, h), await fresh(settings, w, h, s));
    }
    live.dispose();
  }

  const jelly = tidepool.create(ctx, { preset: "tidepool" });
  const glow = Math.abs(at(read(jelly.render(night), 630, 880), 630, 880, 50, 90)[1] - 138) < 8;
  const wave = { ...state, ripple: 0.75 };
  const calm = read(jelly.render(state), 630, 880);
  const moving = read(jelly.render(wave), 630, 880);
  const paused = same(moving, read(jelly.render(wave), 630, 880));
  jelly.dispose();

  // Qt paints Moon jelly's canvases at the window's pixel ratio: at ratio 2 the
  // same picture with far more fine detail, also after the window moves there
  const detail = pixels => {
    let sum = 0;
    for (let y = 1; y < 1759; y++) for (let x = 1; x < 1259; x++) {
      const i = (y * 1260 + x) * 4 + 1;
      const edge = 4 * pixels[i] - pixels[i - 4] - pixels[i + 4] - pixels[i - 5040] - pixels[i + 5040];
      sum += edge * edge;
    }
    return sum / (1258 * 1758);
  };
  const screen = { ...ctx, dpr: 1 };
  const moved = tidepool.create(screen, { preset: "tidepool" });
  const ratio2 = tidepool.create({ ...ctx, dpr: 2 }, { preset: "tidepool" });
  for (const scene of [moved, ratio2]) scene.resize(1260, 1760);
  const one = read(moved.render(night), 1260, 1760);
  screen.dpr = 2;
  const two = read(moved.render(night), 1260, 1760);
  const apart = one.reduce((sum, v, i) => sum + Math.abs(v - two[i]), 0) / one.length;
  const sharp = same(two, read(ratio2.render(night), 1260, 1760)) && detail(two) > 3 * detail(one) && apart < 4;
  moved.dispose();
  ratio2.dispose();

  // three only logs a shader that does not compile, so Moonfang's ready refuses
  // one: here a Qt Quick 3D built-in the shim has no name for, as a Hub edit could bring
  const moonfang = async context => {
    const scene = dragon.create(context, { preset: "dragon" });
    const drawable = await scene.ready.then(() => true, () => false);
    scene.dispose();
    return drawable;
  };
  const edited = context(1);
  const gl = edited.renderer.getContext(), source = gl.shaderSource.bind(gl);
  gl.shaderSource = (shader, text) => source(shader, gl.getShaderParameter(shader, gl.SHADER_TYPE) === gl.VERTEX_SHADER
    ? text + "\nvec3 unnamed() { return CAMERA_DIRECTION; }" : text);
  const sealed = await moonfang(ctx) && !await moonfang(edited);
  edited.renderer.dispose();

  // Moon jelly has no still to fall back to, in QML as here
  let unposted = false;
  try { createPoster(ctx, { preset: "tidepool" }); } catch (error) { unposted = /no poster/.test(error.message); }

  const soft = createPoster(ctx, { preset: "dragon" });
  soft.resize(504, 704);
  const face = soft.render(state);
  const pixel = at(read(face, 504, 704), 504, 704, 198, 258);
  const eye = face.image.width === 504 && face.image.height === 704 && pixel[0] > 240 && pixel[2] < 200;
  soft.dispose();
  return { drawn, pairs, cloud, resized, glow, tap: !same(calm, moving), paused, sharp, sealed, unposted, eye };
}
