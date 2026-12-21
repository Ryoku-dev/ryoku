// Run after npm run build. Exercise the card against real, isolated
// studio:// images, with recording passes independent of shader availability.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { copyFileSync, readFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { once } from "node:events";

if (!process.versions.electron) {
  const { test } = await import("node:test");
  const { build } = await import("vite");
  const { default: electron } = await import("electron");
  const { sandbox } = await import("../../../scripts/sandbox.mjs");
  test("the packaged main process can gather the code without Vite or the source tree", async t => {
    const box = await sandbox();
    t.after(() => box.close());
    for (const name of ["hub.mjs", "paths.mjs", "card-facts.mjs"])
      copyFileSync(join("dist-electron", name), join(box.root, name));
    const build = await box.run(process.execPath, [join(import.meta.dirname, "build-rarity.mjs"), box.root]);
    assert.equal(build.code, 0, build.stderr);
    const check = join(box.root, "check.mjs");
    writeFileSync(check, `
      import assert from "node:assert/strict";
      import { cardFacts, cardCodeFlags } from "./card-facts.mjs";
      import { run } from "./hub.mjs";
      const code = await run(["profile", "code", ...cardCodeFlags(await cardFacts())]);
      assert.deepEqual(code.ys, [550, 608, 666]);
      assert.deepEqual(code.levels.map(row => row.length), [138, 138, 138]);
    `);
    const result = await box.run(process.execPath, [check]);
    assert.equal(result.code, 0, result.stderr);
  });

  test("all five sources, captured tilt, pack assets, print atlas and vector loops", { timeout: 90_000 }, async t => {
    const entry = join(import.meta.dirname, "card-proof.js");
    const [bundle] = await build({
      logLevel: "error", define: { "process.env.NODE_ENV": '"production"' },
      plugins: [{
        name: "card-proof",
        resolveId: id => id === entry ? id : null,
        load: id => id === entry ? `
          export { default as card } from "./index.ts";
          export { createRenderContext } from "../core/context.ts";
          export { loadTemplate, settle } from "../core/harness.ts";
          export { passes } from "../fx/registry.ts";
          export { WebGLRenderTarget, DataTexture } from "three";` : null,
      }],
      build: { write: false, lib: { entry, name: "Proof", formats: ["iife"] } },
    });
    const box = await sandbox();
    t.after(() => box.close());
    const script = join(box.root, "proof.js");
    writeFileSync(script, bundle.output[0].code);
    const result = await box.run(electron, ["--ozone-override-screen-size=1280,1024", import.meta.filename, script]);
    assert.equal(result.code, 0, result.stderr);
    assert.match(result.stdout, /passed/);
  });
} else {
  const { app } = await import("electron");
  const { registerScheme, serveScheme } = await import("../../../dist-electron/protocol.mjs");
  const { openWindow } = await import("../../../dist-electron/window.mjs");
  const { listedCards, badgePacks, currentMedia } = await import("../../../dist-electron/card-protocol.mjs");
  registerScheme();
  app.whenReady().then(async () => {
    serveScheme();
    const win = openWindow({ route: "#/harness/card/crest", width: 630, height: 880, hidden: true });
    const page = win.webContents;
    await once(page, "did-finish-load");
    const samples = await page.executeJavaScript("(" + makePictures.toString() + ")()");
    const root = join(process.env.XDG_DATA_HOME, "ryoku", "cards"), id = "aaaaaaaa12345678";
    const pack = join(process.env.HOME, "pack"), media = join(process.env.XDG_CACHE_HOME, "ryoku", "card-current-media-v1");
    for (const dir of [root, pack, media]) mkdirSync(dir, { recursive: true });
    function save(path, encoded) {
      const bytes = Buffer.from(encoded, "base64");
      writeFileSync(path, bytes);
      return createHash("sha256").update(bytes).digest("hex").slice(0, 12);
    }
    const entry = { id, printRev: save(join(root, id + ".png"), samples.still),
      sceneArtRev: save(join(root, id + ".scene.png"), samples.atlas), scene: { preset: "print", loopMs: 4000 } };
    listedCards([entry]);
    const image = join(pack, "one.png"), poster = join(media, "poster.png");
    save(image, samples.still); save(poster, samples.still);
    // A two-frame, one-pixel GIF with 500 ms holds. Captures must
    // advance at 100 ms even though the live picture has longer holds.
    const file = join(media, "current.gif");
    const gif = "47494638396101000100800000ff000000ff00" +
      "21f90400320000002c0000000001000100000202440100" +
      "21f90400320000002c00000000010001000002024c01003b";
    writeFileSync(file, Buffer.from(gif, "hex"));
    currentMedia({ poster, file });
    badgePacks({ design: { dir: pack, spec: { badge: { emblem: image }, card: { art: [{ image }] } } } });
    const script = readFileSync(process.argv.at(-1), "utf8");
    const result = await page.executeJavaScript(script + "\n(" + exercise.toString() + ")(Proof," + JSON.stringify(entry) + ")");
    assert.deepEqual(result.still, [255, 0, 0, 255]);
    assert.deepEqual(result.print, [0, 0, 255, 255]);
    assert.deepEqual(result.atlas, [0, 255, 0, 255]);
    assert.deepEqual(result.vector, [255, 255, 0, 255]);
    assert.equal(result.mono[0], result.mono[1]);
    assert.ok(result.mono[0] > 50 && result.mono[0] < 100);
    assert.deepEqual(result.frame0, [255, 0, 0, 255]);
    assert.deepEqual(result.frame1, [0, 255, 0, 255]);
    assert.deepEqual(result.fallback, [255, 0, 0, 255]);
    assert.equal(result.pack, true);
    assert.equal(result.world, true);
    for (const [name, shifts] of Object.entries(result.shifts))
      assert.deepEqual(shifts, [[-.85, .6], [0, 0], [.85, -.6]], name);
    console.log("Card previews passed");
    app.exit(0);
  }).catch(error => { console.error(error); app.exit(1); });
}

function makePictures() {
  const canvas = document.createElement("canvas"), p = canvas.getContext("2d");
  canvas.width = 80; canvas.height = 60;
  p.fillStyle = "red"; p.fillRect(0, 0, 80, 60);
  const still = canvas.toDataURL().split(",")[1];
  p.fillStyle = "blue"; p.fillRect(0, 0, 10, 10);
  p.fillStyle = "lime"; p.fillRect(0, 30, 10, 10);
  return { still, atlas: canvas.toDataURL().split(",")[1] };
}

async function exercise(api, entry) {
  const ctx = api.createRenderContext(), out = new api.WebGLRenderTarget(126, 176);
  const calls = {};
  for (const id of ["foil", "diamond", "sweep", "design-art", "scene", "sticker"]) {
    api.passes[id] = { create: () => ({ dispose() {}, render(input, params) { calls[id] = params; } }) };
  }
  const yellow = new api.DataTexture(new Uint8Array([255, 255, 0, 255]), 1, 1);
  yellow.needsUpdate = true;
  const planes = { plane: (doc, _id, name) => name === "background" && doc.name ? yellow : null, ready: () => true };
  const view = api.card.create(ctx, planes);
  const blank = { profile: null, seconds: 0, playing: false, scene: null, tilt: { x: 0, y: 0 },
    turn: 0, entrance: 1, capturing: true, editingPin: false, previewPin: false };
  async function sample(source, extra = {}) {
    await api.settle(() => view.render({ ...blank, source, ...extra }, out), view.ready);
    const pixel = new Uint8Array(4);
    ctx.renderer.readRenderTargetPixels(out, 63, 115, 1, 1, pixel);
    return Array.from(pixel);
  }
  const still = await sample({ kind: "still", url: "studio://cards/" + entry.id + ".png" });
  Object.assign(entry, { hw: { threads: 4, ramGb: 8, refresh: 60 }, name: "Sample", tagline: "", added: "2026-01-01", hero: {} });
  const source = { kind: "print", entry };
  const print = await sample(source);
  const atlas = await sample(source, { seconds: 2 });
  entry.scene.builtin = "morph";
  const vector = await sample(source);
  const mono = await sample({ kind: "classic" }, { profile: {
    profile: { hero: { kind: "custom", style: "mono" } }, media: { poster: "poster.png" },
  } });
  const profile = { profile: { hero: { kind: "custom", style: "photo" } }, media: { poster: "poster.png", extension: "gif" } };
  const frame0 = await sample({ kind: "classic" }, { profile, seconds: 0 });
  const frame1 = await sample({ kind: "classic" }, { profile, seconds: .1 });
  profile.media.extension = "webp";
  const fallback = await sample({ kind: "classic" }, { profile, seconds: .2 });
  const project = await api.loadTemplate(ctx, "crest");
  const spec = { name: project.name, badge: {}, card: { ...project.card, art: [{ image: "one.png", depth: .35, blend: "add" }] } };
  spec.card.effects = ["foil", "diamond", "sweep"].map(id => ({ id, strength: .5, speed: 1 }));
  const shifts = { foil: [], diamond: [], sweep: [], scene: [], "design-art": [] };
  project.card.sticker.enabled = true;
  project.card.scene = { ...project.card.scene, finish: "glass", preset: "_demo" };
  const design = { kind: "design", projectId: "", project };
  for (const [x, y] of [[-.85, .6], [0, 0], [.85, -.6]]) {
    const state = { tilt: { x, y }, seconds: .6 };
    await sample({ kind: "pack", spec, base: "design" }, state);
    await sample(design, state);
    for (const name of Object.keys(shifts)) shifts[name].push(name === "scene" ? calls.scene.motion.slice(0, 2) : calls[name].shift);
  }
  const pack = calls["design-art"].depths[0] === .35 && calls["design-art"].blends[0] === 2;
  const world = view.renderWorld({ ...blank, source: design }, out) && !!view.world();
  view.dispose(); yellow.dispose(); out.dispose(); ctx.renderer.dispose();
  return { still, print, atlas, vector, mono, frame0, frame1, fallback, shifts, pack, world };
}
