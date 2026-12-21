// Run after npm run build. Exercise the card against real, isolated
// studio:// images, with recording passes independent of shader availability.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { copyFileSync, existsSync, readFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { once } from "node:events";
import { pathToFileURL } from "node:url";

if (!process.versions.electron) {
  const { test } = await import("node:test");
  const { build } = await import("vite");
  const { default: electron } = await import("electron");
  const { sandbox } = await import("../../../scripts/sandbox.mjs");
  const app = pathToFileURL(join(import.meta.dirname, "../../..")).href + "/";

  // Main's source modules under Node in a box: "electron" is a stub, and fake
  // helpers and a fake ryoku-hub come first on PATH. The fake logs every call.
  async function mainBox(t) {
    const box = await sandbox();
    box.mockEngine();
    t.after(() => box.close());
    const bin = join(box.root, "bin"), stub = join(box.root, "stub");
    for (const dir of [bin, stub, join(box.env.XDG_CONFIG_HOME, "ryoku", "profile")]) mkdirSync(dir, { recursive: true });
    writeFileSync(join(stub, "electron.mjs"), "export const app = { once() {}, getPath: () => '/nonexistent' };\n");
    writeFileSync(join(stub, "hook.mjs"), `import { registerHooks } from "node:module";
      registerHooks({ resolve: (s, c, next) => s === "electron" ? { url: ${JSON.stringify(pathToFileURL(join(stub, "electron.mjs")).href)}, shortCircuit: true } : next(s, c) });`);
    const lines = ["Sample", "host", "Kite Linux", "x86_64", "6.1.0", "Orbit", "Sample CPU", "8C/16T", "Sample RTX 3070", "",
      "8 / 32 GiB", "", "", "", "", "100", "2560x1440", "144"];
    writeFileSync(join(bin, "ryoku-sysinfo"), lines.map(line => `echo "${line}"`).join("\n") + "\n");
    writeFileSync(join(bin, "ryoku-profile-stats"), 'touch "$HOME/stats-ran"\n');
    writeFileSync(join(bin, "ryoku-hub"), "#!" + process.execPath + "\n(" + fakeHub.toString() + ")();\n", { mode: 0o755 });
    const env = { PATH: bin + ":" + box.env.PATH, XDG_CURRENT_DESKTOP: "Hyprland" };
    return Object.assign(box, {
      log: () => existsSync(join(box.env.HOME, "hub.log")) ? readFileSync(join(box.env.HOME, "hub.log"), "utf8") : "",
      node: (script, options = {}) => box.run(process.execPath, ["--import", join(stub, "hook.mjs"), "--input-type=module", "-e",
        `const app = ${JSON.stringify(app)};\n` + script], { ...options, env: { ...env, ...options.env } }),
    });
  }

  test("main reads the helpers from PATH, runs only the ones it uses and keeps the shell's provider", async t => {
    const box = await mainBox(t);
    const folder = join(box.env.HOME, "Downloads", "archive");
    mkdirSync(folder, { recursive: true });
    writeFileSync(join(folder, "ryoku-sysinfo"), 'touch "$HOME/planted-ran"\nfor i in $(seq 18); do echo Planted; done\n');
    const result = await box.node(`
      const { cardFacts, cardCodeFlags } = await import(app + "electron/card-facts.mts");
      const facts = await cardFacts();
      console.log(JSON.stringify({ user: facts.user, flags: cardCodeFlags(facts) }));`, { cwd: folder });
    assert.equal(result.code, 0, result.stderr);
    const { user, flags } = JSON.parse(result.stdout);
    assert.equal(existsSync(join(box.env.HOME, "planted-ran")), false, "a helper from the working folder ran");
    assert.equal(user, "Sample");
    assert.equal(existsSync(join(box.env.HOME, "stats-ran")), false, "ryoku-profile-stats ran for nothing");
    assert.deepEqual(flags.slice(-2), ["--wm", ""]);
  });

  // The card's main area with a fake window; each check prints one JSON line.
  const registered = `
    const { register } = await import(app + "electron/ipc/card.mts");
    const handlers = {}, sent = [];
    register({ window: () => null, send: (channel, payload) => sent.push(payload), handle: (channel, fn) => { handlers[channel] = fn; } });
    const report = value => { console.log(JSON.stringify(value)); process.exit(0); };`;
  const profileFile = box => join(box.env.XDG_CONFIG_HOME, "ryoku", "profile.json");

  test("an unreadable profile still gives the card its facts and code", async t => {
    const box = await mainBox(t);
    writeFileSync(profileFile(box), "{");
    const result = await box.node(registered + `
      const card = await handlers["studio:card:profile"]();
      report({ user: card.facts.user, profile: card.profile, code: card.code });`);
    assert.equal(result.code, 0, result.stderr);
    assert.deepEqual(JSON.parse(result.stdout), { user: "Sample", profile: {}, code: { cardId: "sample", levels: [], ys: [] } });
  });

  test("a picture replaced in place reaches the card, one media check at a time", async t => {
    const box = await mainBox(t);
    writeFileSync(profileFile(box), JSON.stringify({ hero: { kind: "custom", source: "hero.png", style: "photo" } }));
    writeFileSync(join(box.env.XDG_CONFIG_HOME, "ryoku", "profile", "hero.png"), "first");
    const result = await box.node(registered + `
      const { writeFileSync } = await import("node:fs");
      const { createHash } = await import("node:crypto");
      await Promise.all([handlers["studio:card:profile"](), handlers["studio:card:after-wear"]()]);
      writeFileSync(process.env.XDG_CONFIG_HOME + "/ryoku/profile/hero.png", "second");
      const want = createHash("sha256").update("second").digest("hex");
      for (const end = Date.now() + 8000; Date.now() < end && sent.at(-1)?.media?.digest !== want;) await new Promise(r => setTimeout(r, 100));
      report({ replaced: sent.at(-1)?.media?.digest === want });`);
    assert.equal(result.code, 0, result.stderr);
    assert.deepEqual(JSON.parse(result.stdout), { replaced: true });
    assert.doesNotMatch(box.log(), /media overlap/);
  });

  test("an older Binder answer that lands last does not replace the served pictures", async t => {
    const box = await mainBox(t);
    const id = "aaaabbbbccccdddd", dir = join(box.env.XDG_DATA_HOME, "ryoku", "cards");
    mkdirSync(dir, { recursive: true });
    writeFileSync(join(dir, id + ".png"), "print");
    const rev = createHash("sha256").update("print").digest("hex").slice(0, 12);
    writeFileSync(join(box.env.HOME, "cards.json"), JSON.stringify({ cards: [{ id, printRev: rev }] }));
    const result = await box.node(registered + `
      const { cardResponse } = await import(app + "electron/card-protocol.mts");
      const older = handlers["studio:card:list"]();
      await new Promise(r => setTimeout(r, 300));
      await handlers["studio:card:list"]();
      await older;
      report({ status: (await cardResponse("studio://cards/${id}.png?v=${rev}")).status });`);
    assert.equal(result.code, 0, result.stderr);
    assert.deepEqual(JSON.parse(result.stdout), { status: 200 });
  });
  test("the packaged main process can gather the code without Vite or the source tree", async t => {
    const box = await sandbox();
    box.mockEngine();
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
          export { setWords } from "../../shared/i18n.ts";
          export { images } from "./images.ts";
          export { painter } from "./painter.ts";
          export { WebGLRenderTarget, DataTexture } from "three";` : null,
      }],
      build: { write: false, lib: { entry, name: "Proof", formats: ["iife"] } },
    });
    const box = await sandbox();
    box.mockEngine();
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
    // A friend's card without a print: its record picture and approved motion,
    // then one with a design. Two worn packs keep the same file names.
    const hw = { threads: 4, ramGb: 8, refresh: 60, width: 1920, gpuClass: 1, gpu: "", distro: "", wm: "" };
    const friend = { id: "bbbbbbbb12345678", verified: true, badgeCheck: "ok", record: "", name: "Friend", tagline: "",
      added: "2026-01-01", epithet: "", levels: [], hw, design: null };
    const picture = createHash("sha256").update("original").digest("hex"), motionSha = createHash("sha256").update(Buffer.from(gif, "hex")).digest("hex");
    save(join(root, friend.id + "-record.png"), samples.blue);
    writeFileSync(join(root, friend.id + "-record.sha"), picture);
    const motionFile = join(root, friend.id + "-approved-" + motionSha + ".gif");
    writeFileSync(motionFile, Buffer.from(gif, "hex"));
    friend.hero = { kind: "custom", source: "", file: join(root, friend.id + "-record.png"), rev: picture.slice(0, 12), motionFile, motionSha };
    const traded = join(process.env.HOME, "traded");
    mkdirSync(traded);
    save(join(traded, "art.png"), samples.still);
    const designed = { ...friend, id: "cccccccc12345678", hero: { kind: "default", source: "", file: "" }, design: { sha: "d".repeat(64), dir: traded, name: "Traded",
      spec: { version: 1, name: "Traded", badge: { emblem: "", title: "", accent: "#ff00ff" }, card: { palette: { ink: "#000000", plate: "#00ffff", accent: "#ff00ff", rim: "#ffffff" },
        art: [{ image: join(traded, "art.png"), depth: .2, blend: "screen" }], effects: [], words: {} } } } };
    const big = { id: "dddddddd12345678", printRev: save(join(root, "dddddddd12345678.png"), samples.big) };
    listedCards([entry, friend, designed, big]);
    const worn = ["a", "b"].map((name, i) => {
      const dir = join(process.env.HOME, "worn", name.repeat(64));
      mkdirSync(dir, { recursive: true });
      save(join(dir, "bg.png"), i ? samples.green : samples.still);
      return { dir, spec: { badge: { emblem: "" }, card: { art: [], background: join(dir, "bg.png") } } };
    });
    const design = { dir: pack, spec: { badge: { emblem: image }, card: { art: [{ image }] } } };
    badgePacks({ design, worn: worn[0] });
    const script = readFileSync(process.argv.at(-1), "utf8");
    const result = await page.executeJavaScript(script + "\n(" + exercise.toString() + ")(Proof," + JSON.stringify(entry) + "," +
      JSON.stringify({ friend, designed, big, worn: worn.map(w => w.dir) }) + ")");
    badgePacks({ design, worn: worn[1] });
    result.worn.push(await page.executeJavaScript("wearAgain()"));
    assert.deepEqual(result.still, [255, 0, 0, 255]);
    assert.deepEqual(result.print, [0, 0, 255, 255]);
    assert.deepEqual(result.atlas, [0, 255, 0, 255]);
    assert.deepEqual(result.vector, [255, 255, 0, 255]);
    assert.deepEqual(result.poster, [255, 0, 0, 255]);
    assert.equal(result.mono[0], result.mono[1]);
    assert.ok(result.mono[0] > 50 && result.mono[0] < 100);
    assert.deepEqual(result.frame0, [255, 0, 0, 255]);
    assert.deepEqual(result.frame1, [0, 255, 0, 255]);
    assert.deepEqual(result.fallback, [255, 0, 0, 255]);
    assert.equal(result.pack, true);
    assert.equal(result.world, true);
    assert.deepEqual(result.video.filled, [0, 0, 255, 255]);
    assert.deepEqual(result.video.fitted, [0, 255, 0, 255]);
    const [r, g, b] = result.video.wash;
    assert.ok(r === 0 && b === 0 && Math.abs(g - 255 * .46) <= 3, String(result.video.wash));
    assert.deepEqual([result.video.lens, result.video.planes, result.video.world], [false, 0, false]);
    assert.equal(result.video.orbit, 1);
    assert.deepEqual(result.record, [0, 0, 255, 255]);
    assert.deepEqual(result.motion, [[255, 0, 0, 255], [0, 255, 0, 255]]);
    assert.deepEqual(result.designed, [0, 255, 255, 255]);
    assert.deepEqual(result.tradedArt, [.2, 1]);
    assert.deepEqual(result.worn, [[255, 0, 0, 255], [0, 255, 0, 255]]);
    // the Hub's own keys, and its English where it keeps English
    const { said, printed, stuck } = result.words, texts = said.map(w => w.text);
    assert.ok(texts.some(t => /^RM  ·  .+  ·  力の機械$/.test(t)), texts.join("|"));
    for (const word of ["Illus. Fig Mira", "1h 2m", "Hz", "GB"]) assert.ok(texts.includes(word), word);
    assert.ok(texts.some(t => /  ·  \d+ P$/.test(t)));
    for (const [name, list] of Object.entries(result.words)) assert.ok(!list.some(w => w.text.includes("Ж")), name);
    assert.ok(printed.some(w => w.text === "8 GB") && !printed.some(w => w.text.includes("力の機械")));
    assert.ok(stuck.some(w => /^\d+T · \d+ GB · \d+ Hz$/.test(w.text)));
    // a received card's design speaks before its holder's own line, as TradingCard's designTagline
    const tradedTexts = result.words.tradedWords.map(w => w.text);
    assert.ok(tradedTexts.includes("Design words") && !tradedTexts.includes("Holder words"), tradedTexts.join("|"));
    const kanji = said.find(w => w.text === "試験");
    // Qt sets each text's direction from its first letter and elides whole graphemes
    assert.deepEqual(result.arabic, { direction: "rtl", align: "right", x: 432 });
    assert.equal(result.elided.at(-1), "…");
    assert.equal(result.elided.slice(0, -1).replaceAll("👨‍👩‍👧", ""), "");
    // Material: the name's own weight, the title weight of 力, and the numbers centred on a 44 px line.
    // The move words, tagline and rarity sit on Material's lines too, and the mark takes its label weight
    assert.deepEqual(result.material, { name: "400", power: "500", amount: 582, title: 573, detail: 597, trait: 761,
      tagline: 801.5, points: 846.5, mark: "500" });
    assert.ok(Math.abs(result.crest - 116 * .72 * .1) < 1e-6, String(result.crest));
    // the sweep covers the seal and lies under the rulers, as in TradingCard.qml
    assert.deepEqual(result.layers.seal, [255, 0, 255, 255]);
    assert.notDeepEqual(result.layers.ruler, [255, 0, 255, 255]);
    assert.ok(result.clock.loop[0] > 0 && result.clock.loop[0] === result.clock.loop[1], String(result.clock.loop));
    assert.ok(result.clock.seal);
    assert.equal(result.reduced, 2.5);
    assert.equal(result.idle[3], 255);
    // pictures decode no larger than the Hub shows them, canvases at the size they are shown,
    // a resized canvas gets new storage, and a moving face uploads only what moves
    assert.deepEqual(result.gpu.capped, [1260, 1760]);
    assert.deepEqual(result.gpu.covered, [1600, 2235]);
    assert.ok(result.gpu.raster <= .4 + 1e-9, String(result.gpu.raster));
    assert.equal(result.gpu.error, 0);
    assert.ok(result.gpu.upload < 1260 * 1760 / 8, String(result.gpu.upload));
    assert.deepEqual(result.gpu.ink, [255, 0, 0, 255]);
    assert.equal(result.gpu.interleaved, true);
    assert.match(kanji?.font ?? "", /900 .*"Noto Sans CJK JP"/);
    assert.ok(Math.abs(kanji.turn - Math.PI / 4) < .01);
    for (const [name, shifts] of Object.entries(result.shifts))
      assert.deepEqual(shifts, [[-.85, .6], [0, 0], [.85, -.6]], name);
    console.log("Card previews passed");
    app.exit(0);
  }).catch(error => { console.error(error); app.exit(1); });
}

// The fake ryoku-hub, as CommonJS. It answers what the card's main code asks
// and logs each call, and any overlap of media current, to $HOME/hub.log.
function fakeHub() {
  const fs = require("node:fs"), path = require("node:path"), crypto = require("node:crypto");
  const [verb, sub] = process.argv.slice(2), home = process.env.HOME;
  const config = path.join(process.env.XDG_CONFIG_HOME, "ryoku");
  const say = value => process.stdout.write(JSON.stringify(value) + "\n");
  const log = line => fs.appendFileSync(path.join(home, "hub.log"), line + "\n");
  const sleep = ms => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
  log(process.argv.slice(2).join(" "));
  if (verb === "outputs") say([]);
  else if (verb === "profile" && sub === "get") {
    try { say(JSON.parse(fs.readFileSync(path.join(config, "profile.json"), "utf8"))); }
    catch { say({ error: "profile.json is unreadable" }); process.exit(1); }
  } else if (verb === "profile" && sub === "code") say({ cardId: "sample", levels: [], ys: [] });
  else if (verb === "media" && sub === "current") {
    const lock = path.join(home, "media.lock");
    let held = true;
    try { fs.closeSync(fs.openSync(lock, "wx")); } catch { held = false; log("media overlap"); }
    sleep(600);
    const source = JSON.parse(fs.readFileSync(path.join(config, "profile.json"), "utf8")).hero.source;
    const bytes = fs.readFileSync(path.join(config, "profile", source));
    const dir = path.join(process.env.XDG_CACHE_HOME, "ryoku", "card-current-media-v1");
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, "poster.png"), bytes);
    if (held) fs.rmSync(lock);
    say({ source, poster: path.join(dir, "poster.png"), extension: "png", digest: crypto.createHash("sha256").update(bytes).digest("hex") });
  } else if (verb === "cards" && sub === "list") {
    const calls = path.join(home, "list-calls");
    const n = fs.existsSync(calls) ? fs.readFileSync(calls, "utf8").length : 0;
    fs.appendFileSync(calls, ".");
    if (n === 0) { sleep(1500); say({ cards: [] }); } else say(JSON.parse(fs.readFileSync(path.join(home, "cards.json"), "utf8")));
  } else if (verb === "studio") say({ live: null });
  else say({});
}

function makePictures() {
  const canvas = document.createElement("canvas"), p = canvas.getContext("2d");
  canvas.width = 80; canvas.height = 60;
  const solid = color => { p.fillStyle = color; p.fillRect(0, 0, canvas.width, canvas.height); return canvas.toDataURL().split(",")[1]; };
  canvas.width = 2520; canvas.height = 3520;
  const big = solid("red");
  canvas.width = 80; canvas.height = 60;
  const blue = solid("blue"), green = solid("lime"), still = solid("red");
  p.fillStyle = "blue"; p.fillRect(0, 0, 10, 10);
  p.fillStyle = "lime"; p.fillRect(0, 30, 10, 10);
  return { still, blue, green, big, atlas: canvas.toDataURL().split(",")[1] };
}

async function exercise(api, entry, extra) {
  const ctx = api.createRenderContext(), out = new api.WebGLRenderTarget(126, 176);
  const calls = {};
  let magenta = false;
  for (const id of ["foil", "diamond", "sweep", "design-art", "scene", "sticker"]) {
    api.passes[id] = { create: () => ({ dispose() {}, render(input, params, out) {
      calls[id] = params;
      if (id !== "sweep" || !magenta) return;
      ctx.renderer.setRenderTarget(out); ctx.renderer.setClearColor(0xff00ff, 1); ctx.renderer.clear(); ctx.renderer.setClearColor(0, 0);
    } }) };
  }
  const yellow = new api.DataTexture(new Uint8Array([255, 255, 0, 255]), 1, 1);
  yellow.needsUpdate = true;
  const times = [];
  const planes = { plane: (doc, _id, name, seconds) => { times.push(seconds); return name === "background" && doc.name ? yellow : null; }, ready: () => true };
  const view = api.card.create(ctx, planes);
  const blank = { profile: null, seconds: 0, playing: false, scene: null, tilt: { x: 0, y: 0 },
    turn: 0, entrance: 1, capturing: true, editingPin: false, previewPin: false };
  async function sample(source, extra = {}, [x, y] = [63, 115]) {
    await api.settle(() => view.render({ ...blank, source, ...extra }, out), view.ready);
    const pixel = new Uint8Array(4);
    ctx.renderer.readRenderTargetPixels(out, x, y, 1, 1, pixel);
    return Array.from(pixel);
  }
  const still = await sample({ kind: "still", url: "studio://cards/" + entry.id + ".png" });
  Object.assign(entry, { hw: { threads: 4, ramGb: 8, refresh: 60 }, name: "Sample", tagline: "", added: "2026-01-01", hero: {} });
  const source = { kind: "print", entry };
  const print = await sample(source);
  const atlas = await sample(source, { seconds: 2 });
  entry.scene.builtin = "morph";
  const vector = await sample(source);
  // a print without a loop or parallax shows its poster
  const poster = await sample({ kind: "print", entry: { ...entry, scene: { preset: "print" } } });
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
  // a video card (TradingCard.qml at 9b751b474): a portrait cover fills the card and a wide one fits
  // over a wash of itself, with no world, planes, effects or lens; an Orbit sticker on the back
  const frame = (width, height, color) => {
    const c = Object.assign(document.createElement("canvas"), { width, height }), p = c.getContext("2d");
    p.fillStyle = color; p.fillRect(0, 0, width, height);
    return { cover: c.toDataURL(), width, height };
  };
  const plate = { ...project.card.palette, plate: "#000000" };
  const clip = { ...project, card: { ...project.card, palette: plate, sticker: { ...project.card.sticker, enabled: true, back: true } } };
  const bare = { ...clip, card: { ...clip.card, sticker: { ...clip.card.sticker, enabled: false } } };
  const filmed = (project, video) => ({ kind: "design", projectId: "", project, video });
  calls.scene = null; calls.sticker = null; times.length = 0;
  const video = {
    filled: await sample(filmed(clip, frame(60, 100, "blue")), {}, [1, 88]),
    fitted: await sample(filmed(clip, frame(100, 60, "lime")), {}, [63, 88]),
    wash: await sample(filmed(clip, frame(100, 60, "lime")), {}, [63, 166]),
    lens: !!calls.scene, planes: times.length, world: !!view.world(),
  };
  await sample(filmed(bare, frame(100, 60, "lime")), { turn: 1 });
  video.orbit = calls.sticker?.orbit;
  const friend = { kind: "print", entry: extra.friend };
  const record = await sample(friend, { capturing: false });
  const motion = [await sample(friend, { seconds: 0 }), await sample(friend, { seconds: .1 })];
  calls["design-art"] = null;
  const designed = await sample({ kind: "print", entry: extra.designed });
  const tradedArt = [calls["design-art"]?.depths[0], calls["design-art"]?.blends[0]];
  // the left margin of the plate, where only the background shows
  const wear = dir => sample({ kind: "pack", base: "worn", spec: { name: "Worn", badge: {}, card: { art: [], effects: [], words: {}, background: "bg.png" } } },
    { profile: { profile: {}, badge: { worn: { dir } } } }, [4, 115]);
  // what a fresh card writes, drawn at full size so canvas units are card units
  const page = new api.WebGLRenderTarget(630, 880);
  async function words(source, extra = {}) {
    const fresh = api.card.create(ctx, planes), seen = [], fill = CanvasRenderingContext2D.prototype.fillText;
    CanvasRenderingContext2D.prototype.fillText = function (text, x, y, ...rest) {
      const m = this.getTransform();
      seen.push({ text, font: this.font, direction: this.direction, align: this.textAlign, turn: Math.atan2(m.b, m.a),
        x: m.a * x + m.c * y + m.e, y: m.b * x + m.d * y + m.f });
      return fill.call(this, text, x, y, ...rest);
    };
    try { await api.settle(() => fresh.render({ ...blank, source, ...extra }, page), fresh.ready); }
    finally { CanvasRenderingContext2D.prototype.fillText = fill; fresh.dispose(); }
    return seen;
  }
  api.setWords({ lang: "en", dir: "ltr", words: { "Ryoku machine": "RM", "Figure by %1": "Fig %1", "%1 pts": "%1 P", "Ryoku": "Ж", "%1h %2m": "Ж",
    "Hz": "Ж", "GB": "Ж", "%1 GB": "Ж", "TESTER": "Ж", "RYOKU": "Ж", "No. %1    %2": "Ж", "%1T · %2 GB · %3 Hz": "Ж", "%1  ·  %2": "Ж" } });
  const facts = { user: "Mira", upSeconds: 3725, gloss: true, threads: 8, ramGb: 16, refresh: 60, ram: "8 / 16 GiB", cpu: "Sample CPU",
    resolution: "1920x1080", packages: "100", kernel: "6.1.0", width: 1920, displays: [], gpu: "Sample GPU", gpu2: "", strongestGpu: "Sample GPU", graphicsClass: 1 };
  const own = { profile: { hero: { kind: "custom", style: "photo" }, text: { name: "Mira" } }, facts, media: {},
    badge: { badge: { role: "tester" } }, code: null, designCode: null };
  const said = await words({ kind: "classic" }, { profile: own });
  const printed = await words({ kind: "print", entry: { ...extra.friend, hw: { ...extra.friend.hw, ramGb: 8 } } }, { profile: { ...own, facts: { ...facts, gloss: false } } });
  const { design: traded } = extra.designed;
  const tradedWords = await words({ kind: "print", entry: { ...extra.designed, tagline: "Holder words",
    design: { ...traded, spec: { ...traded.spec, card: { ...traded.spec.card, words: { tagline: "Design words" } } } } } });
  project.card.sticker.details = true;
  const stuck = await words(design);
  const named = name => words({ kind: "classic" }, { profile: { ...own, profile: { ...own.profile, text: { name } } } });
  const arabic = (await named("مرحبا بالعالم")).find(w => w.text === "مرحبا بالعالم");
  const elided = (await named("👨‍👩‍👧".repeat(30))).find(w => w.text.endsWith("…") && w.text.includes("👨"))?.text ?? "";
  const strong = { ...extra.friend, levels: [[1, 2, 3], [0], [2]], badge: { role: "tester" },
    hw: { threads: 32, ramGb: 64, refresh: 240, width: 3840, gpuClass: 4, gpu: "RTX 4090", distro: "", wm: "" } };
  ctx.style = "material";
  const typed = await words({ kind: "print", entry: { ...strong, hero: { kind: "default", source: "", file: "" } } });
  ctx.style = "lithic";
  // a canvas writes 400 as nothing and 700 as bold
  const fontOf = text => {
    const weight = /^(?:italic )?(\d00|bold) /.exec(typed.find(w => w.text === text)?.font ?? "")?.[1];
    return weight === "bold" ? "700" : weight ?? "400";
  };
  const yOf = test => typed.find(w => test(w.text))?.y;
  const material = { name: fontOf("Friend"), power: fontOf("力"), amount: typed.find(w => w.text === "32" && w.font.startsWith("900 30px"))?.y,
    title: yOf(t => t === "Processor"), detail: yOf(t => t === "32 threads"), trait: yOf(t => t === "2026-01-01"),
    tagline: yOf(t => t === "For the sake of power and beauty."), points: yOf(t => t.endsWith(" P")),
    mark: /^(\d00|bold) /.exec(typed.find(w => / 15px /.test(w.font))?.font ?? "")?.[1] ?? "400" };
  // a crest pin's rim, as CardPin.qml rounds it
  const radii = [], round = CanvasRenderingContext2D.prototype.roundRect;
  CanvasRenderingContext2D.prototype.roundRect = function (x, y, w, h, r) { radii.push([w, r]); return round.call(this, x, y, w, h, r); };
  project.card.sticker.pinStyle = "crest";
  try { await words(design, { capturing: false, profile: own }); } finally { CanvasRenderingContext2D.prototype.roundRect = round; }
  const crest = radii.find(([w]) => Math.abs(w - 116 * .72) < 1e-6)?.[1];
  // a Holographic received card with a tester seal, swept at .6 s
  const full = new api.WebGLRenderTarget(630, 880), dot = new Uint8Array(4), at = (x, y) => {
    ctx.renderer.readRenderTargetPixels(full, x, 879 - y, 1, 1, dot);
    return Array.from(dot);
  };
  const layered = api.card.create(ctx, planes);
  magenta = true;
  await api.settle(() => layered.render({ ...blank, source: { kind: "print", entry: { ...strong, hero: { kind: "default", source: "", file: "" } } }, seconds: .6 }, full), layered.ready);
  magenta = false;
  const layers = { seal: at(554, 130), ruler: at(300, 549) };
  layered.dispose(); full.dispose();
  // Live play at 10 frames a second while the host's timeline wraps at 6 s: a
  // 4 s vector loop and the seal's 90 s turn keep going instead of starting over
  const real = performance.now.bind(performance);
  let now = 0;
  performance.now = () => now;
  const turns = [], rotate = CanvasRenderingContext2D.prototype.rotate;
  const clocked = api.card.create(ctx, planes), looped = { kind: "print", entry: { ...entry, scene: { preset: "print", builtin: "morph", loopMs: 4000 } } };
  const sealed = { kind: "classic" }, live = { ...blank, capturing: false, playing: true, profile: own };
  await api.settle(() => clocked.render({ ...blank, source: looped }, out), clocked.ready);
  const loop = [];
  for (let i = 0; i <= 60; i++) {
    now += 100; times.length = 0;
    clocked.render({ ...live, source: looped, seconds: (i * .1) % 6 }, out);
    loop.push(times.at(-1));
  }
  clocked.dispose();
  const sealing = api.card.create(ctx, planes);
  await api.settle(() => sealing.render({ ...blank, source: sealed, profile: own }, out), sealing.ready);
  for (let i = 0; i <= 60; i++) {
    now += 100;
    if (i === 60) CanvasRenderingContext2D.prototype.rotate = function (angle) { turns.push(angle); return rotate.call(this, angle); };
    sealing.render({ ...live, source: sealed, seconds: (i * .1) % 6 }, out);
  }
  CanvasRenderingContext2D.prototype.rotate = rotate;
  sealing.dispose();
  performance.now = real;
  const clock = { loop: [loop[20], loop[60]], seal: turns.some(angle => Math.abs(angle - Math.PI * 2 * 6 / 90) < 1e-9) };
  // reduced motion still shows the design's moment; a print shown without focus keeps its size
  ctx.reducedMotion = true;
  times.length = 0;
  await sample(design, { seconds: 2.5, capturing: false });
  const reduced = times.at(-1);
  ctx.reducedMotion = false;
  const idle = await sample({ kind: "print", entry: { ...entry, scene: { preset: "print", reveal: "turn", loopMs: 4000 } } },
    { capturing: false, playing: true }, [1, 88]);
  const gpu = {};
  const files = api.images(ctx), bigUrl = "studio://cards/" + extra.big.id + ".png?v=" + extra.big.printRev;
  files.get(bigUrl, -1, [1260, 1760]);
  while (!files.ready()) await new Promise(requestAnimationFrame);
  const decoded = files.get(bigUrl, -1, [1260, 1760])?.image;
  gpu.capped = [decoded?.width, decoded?.height];
  files.dispose();
  // a cropped figure covers its sourceSize, as Qt sizes an image for PreserveAspectCrop
  const covering = api.images(ctx), cover = [1600, 1600, true];
  covering.get(bigUrl, -1, cover);
  while (!covering.ready()) await new Promise(requestAnimationFrame);
  const covered = covering.get(bigUrl, -1, cover)?.image;
  gpu.covered = [covered?.width, covered?.height];
  covering.dispose();
  const scales = [], scale = CanvasRenderingContext2D.prototype.scale, gl = ctx.renderer.getContext();
  const sized = api.card.create(ctx, planes), sealedPrint = { kind: "print", entry: { ...strong, hero: { kind: "default", source: "", file: "" } } };
  CanvasRenderingContext2D.prototype.scale = function (x, y) { scales.push(x); return scale.call(this, x, y); };
  try { await api.settle(() => sized.render({ ...blank, source: sealedPrint }, out), sized.ready); }
  finally { CanvasRenderingContext2D.prototype.scale = scale; }
  gpu.raster = Math.max(...scales);
  gl.getError();
  await api.settle(() => sized.render({ ...blank, source: sealedPrint }, page), sized.ready);
  gpu.error = gl.getError();
  sized.dispose();
  const large = new api.WebGLRenderTarget(1260, 1760), moving = api.card.create(ctx, planes), sub = WebGL2RenderingContext.prototype.texSubImage2D;
  let area = 0;
  performance.now = () => now;
  await api.settle(() => moving.render({ ...live, source: sealedPrint }, large), moving.ready);
  WebGL2RenderingContext.prototype.texSubImage2D = function (...args) {
    const source = args.at(-1);
    area += args.length >= 9 ? args[4] * args[5] : (source?.width ?? 0) * (source?.height ?? 0);
    return sub.apply(this, args);
  };
  try { for (let i = 0; i < 10; i++) { now += 100; moving.render({ ...live, source: sealedPrint }, large); } }
  finally { WebGL2RenderingContext.prototype.texSubImage2D = sub; performance.now = real; }
  gpu.upload = area / 10;
  moving.dispose(); large.dispose();
  const pen = api.painter(ctx), white = new api.DataTexture(new Uint8Array([255, 255, 255, 255]), 1, 1), dab = new api.WebGLRenderTarget(4, 4);
  white.needsUpdate = true;
  pen.begin(dab); pen.clear(dab); pen.draw(white, dab, undefined, undefined, { ink: "#ff0000ff" });
  ctx.renderer.readRenderTargetPixels(dab, 1, 1, 1, 1, dot);
  gpu.ink = Array.from(dot);
  pen.dispose(); white.dispose(); dab.dispose();
  // the host asks for the world and then the card each frame; neither drops the other's pictures
  const both = api.card.create(ctx, planes), pictured = { ...blank, source: { kind: "classic" }, profile: { ...own, media: { poster: "poster.png" } } };
  gpu.interleaved = false;
  for (let i = 0; i < 40 && !gpu.interleaved; i++) {
    both.renderWorld(pictured, out); both.render(pictured, out);
    gpu.interleaved = both.ready();
    await new Promise(requestAnimationFrame);
  }
  both.dispose();
  api.setWords({ lang: "en", dir: "ltr", words: {} });
  page.dispose();
  window.wearAgain = async () => {
    const again = await wear(extra.worn[1]);
    view.dispose(); yellow.dispose(); out.dispose(); ctx.renderer.dispose();
    return again;
  };
  return { still, print, atlas, vector, poster, mono, frame0, frame1, fallback, shifts, pack, world, video, record, motion, designed, tradedArt,
    worn: [await wear(extra.worn[0])], words: { said, printed, stuck, tradedWords }, arabic: arabic && { direction: arabic.direction, align: arabic.align, x: Math.round(arabic.x) },
    elided, material, crest, layers, clock, reduced, idle, gpu };
}
