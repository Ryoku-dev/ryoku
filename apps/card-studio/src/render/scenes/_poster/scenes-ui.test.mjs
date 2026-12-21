// After npm run build, run node --test src/render/scenes/_poster/scenes-ui.test.mjs.
// The app gate hands off to QML without WebGL2, so exercise the canvas paths
// in the same isolated window with no renderer supplied to the poster helper.
import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

if (!process.versions.electron) {
  const { test } = await import("node:test");
  const { build } = await import("vite");
  const { default: electron } = await import("electron");
  const { sandbox } = await import("../../../../scripts/sandbox.mjs");
  test("Moonfang shaders, software illustrations, tap and scene posters", { timeout: 60000 }, async t => {
    const [bundle] = await build({
      logLevel: "error",
      define: { "process.env.NODE_ENV": JSON.stringify("production") },
      build: { write: false, lib: { entry: join(import.meta.dirname, "index.ts"), name: "Poster", formats: ["iife"] } },
    });
    const box = await sandbox();
    t.after(() => box.close());
    const script = join(box.root, "poster.js");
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
    const result = await page.executeJavaScript(code + "\n(" + checkCanvases.toString() + ")(Poster.createPoster)");
    assert.deepEqual(result, { pairs: 6, cloud: true, glow: true, tap: true, paused: true, eye: true });
    app.exit(0);
  }).catch(error => { console.error(error); app.exit(1); });
}

async function checkCanvases(createPoster) {
  const ctx = { appUrl: path => "studio://" + path, invalidate() {} };
  const state = { night: false, phase: 0, yaw: 0, pitch: 0, zoom: 1, wind: 0.12, amount: 0.84, ripple: 0, touch: { x: 0.33, y: 0.64 } };
  let pairs = 0;
  for (const preset of ["pond", "city", "aurora", "garden", "mesh", "cosmos"]) {
    const scene = createPoster(ctx, { preset });
    await scene.ready;
    scene.resize(126, 176);
    const day = scene.render(state).image.toDataURL();
    const night = scene.render({ ...state, night: true }).image.toDataURL();
    if (day !== night) pairs++;
    scene.dispose();
  }
  const dots = createPoster(ctx, { preset: "cloud" });
  const blank = dots.render(state).image.toDataURL();
  dots.update({ preset: "cloud", cloud: "gICA/wAA" });
  const cloud = dots.render(state).image.toDataURL() !== blank;
  dots.dispose();

  const jelly = createPoster(ctx, { preset: "tidepool" });
  const water = jelly.render({ ...state, night: true }).image.getContext("2d");
  const green = water.getImageData(50, 90, 1, 1).data[1];
  const glow = Math.abs(green - 138) < 8;
  const wave = { ...state, ripple: 0.75 };
  const calm = jelly.render(state).image.toDataURL();
  const moving = jelly.render(wave).image.toDataURL();
  const paused = moving === jelly.render(wave).image.toDataURL();
  jelly.dispose();

  const soft = createPoster(ctx, { preset: "dragon" });
  soft.resize(504, 704);
  const face = soft.render(state).image;
  const pixel = face.getContext("2d").getImageData(198, 258, 1, 1).data;
  const eye = face.width === 504 && face.height === 704 && pixel[0] > 240 && pixel[2] < 200;
  soft.dispose();
  return { pairs, cloud, glow, tap: calm !== moving, paused, eye };
}
