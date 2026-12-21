// A design with a QML face is drawn from the Hub's own render (studio render <id> x.webp), in the
// real app, in a sandbox: npm run build first, then test:ui. The face is synthetic: a full-card
// colour whose hue follows `time`, so a picture of the card says which moment it shows. The Hub's
// QML comes from this worktree (RYOKU_SHELL_DIR), so the render mode under test is the one built here.
// The private weston is needed because the render draws with Quickshell; without it the test skips.
import assert from "node:assert/strict";
import { once } from "node:events";
import { existsSync } from "node:fs";
import { mkdir, readdir, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { inflateSync } from "node:zlib";
import electron from "electron";
import { sandbox } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const shell = join(app, "..", "..", "ryoku", "shell");

const FACE = `import QtQuick
Item {
    property real time: 0
    Rectangle { anchors.fill: parent; color: Qt.hsla((parent.time % 2) / 2, 1, 0.5, 1) }
    Rectangle { x: 60; y: 120; width: 510; height: 40; radius: 20; color: "#ffffff" }
}
`;

async function until(read, what, ms = 20_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await read();
    if (value) return value;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(100);
  }
}

async function devtools(port) {
  const target = await until(async () => (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json())
    .find(item => item.type === "page" && item.url.startsWith("studio://app/")), "the window");
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done, fail) => { socket.onopen = done; socket.onerror = fail; });
  const waiting = new Map();
  let next = 0;
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    waiting.get(message.id)?.(message);
    waiting.delete(message.id);
  };
  const send = (method, params = {}) => new Promise((done, fail) => {
    const id = ++next;
    waiting.set(id, m => m.error ? fail(new Error(`${method}: ${m.error.message}`)) : done(m.result));
    socket.send(JSON.stringify({ id, method, params }));
  });
  const evaluate = async expression => {
    const answer = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
    if (answer.exceptionDetails) throw new Error(`${expression}: ${answer.exceptionDetails.exception?.description}`);
    return answer.result.value;
  };
  return { send, evaluate, close: () => socket.close(),
    shot: async () => Buffer.from((await send("Page.captureScreenshot", { format: "png" })).data, "base64") };
}

// the pixels of an 8-bit RGB or RGBA PNG
function decode(png) {
  let width = 0, height = 0, channels = 4;
  const data = [];
  for (let at = 8; at < png.length;) {
    const length = png.readUInt32BE(at), type = png.toString("latin1", at + 4, at + 8);
    if (type === "IHDR") { [width, height] = [png.readUInt32BE(at + 8), png.readUInt32BE(at + 12)]; channels = png[at + 17] === 6 ? 4 : 3; }
    if (type === "IDAT") data.push(png.subarray(at + 8, at + 8 + length));
    at += length + 12;
  }
  const raw = inflateSync(Buffer.concat(data)), stride = width * channels, rows = [];
  for (let y = 0, from = 0; y < height; y++, from += stride + 1) {
    const filter = raw[from], row = Buffer.from(raw.subarray(from + 1, from + 1 + stride)), up = rows[y - 1];
    for (let i = 0; i < stride; i++) {
      const a = i >= channels ? row[i - channels] : 0, b = up ? up[i] : 0, c = up && i >= channels ? up[i - channels] : 0;
      const p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
      row[i] = (row[i] + (filter === 1 ? a : filter === 2 ? b : filter === 3 ? (a + b) >> 1 : filter === 4 ? (pa <= pb && pa <= pc ? a : pb <= pc ? b : c) : 0)) & 255;
    }
    rows.push(row);
  }
  return { width, height, at: (x, y) => [...rows[Math.round(y)].subarray(Math.round(x) * channels, Math.round(x) * channels + 3)] };
}

// hue 0..360 and saturation 0..1 of the average of a small block
function colour(image, x, y) {
  let r = 0, g = 0, b = 0, n = 0;
  for (let dy = -4; dy <= 4; dy += 2) for (let dx = -4; dx <= 4; dx += 2) { const p = image.at(x + dx, y + dy); r += p[0]; g += p[1]; b += p[2]; n++; }
  [r, g, b] = [r / n / 255, g / n / 255, b / n / 255];
  const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
  const hue = d === 0 ? 0 : (max === r ? ((g - b) / d + 6) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4) * 60;
  return { hue, sat: max === 0 ? 0 : d / max, rgb: [r, g, b] };
}
const apart = (a, b) => { const d = Math.abs(a - b) % 360; return Math.min(d, 360 - d); };

test("A QML face draws as the Hub renders it on Design and on Your card, and still tilts and pins", { timeout: 600_000 }, async t => {
  if (!process.env.PATH.split(":").some(dir => existsSync(join(dir, "weston")))) return t.skip("no weston here");
  let box;
  try {
    box = await sandbox({ gpu: true });
  } catch (error) {
    return t.skip(String(error.message).split("\n")[0]);
  }
  box.mockEngine();
  t.after(() => box.close());
  const hubEnv = { RYOKU_SHELL_DIR: shell };
  const hub = async (...args) => {
    const { code, stdout, stderr } = await box.run("ryoku-hub", ["studio", ...args], { env: hubEnv });
    if (code !== 0) throw new Error(`ryoku-hub studio ${args.join(" ")}: ${stderr || stdout}`);
    return stdout ? JSON.parse(stdout) : null;
  };
  const look = join(box.env.XDG_CONFIG_HOME, "ryoku");
  await mkdir(look, { recursive: true });
  await writeFile(join(look, "shell.json"), JSON.stringify({ theme: { design: "lithic" } }));
  const id = (await hub("create", "--name", "Moving face")).id;
  const file = join(box.root, "face.qml");
  await writeFile(file, FACE);
  await hub("import", id, file);
  await hub("set", id, "loop=2", "face=face.qml", "card.sticker.enabled=true", "card.sticker.finish=orbit", "card.sticker.back=true", "card.sticker.x=0.5", "card.sticker.y=0.5");

  const open = (...flags) => {
    const child = box.spawn(electron, ["--ozone-override-screen-size=1280,900", "--remote-debugging-port=0", app, ...flags],
      { stdio: ["ignore", "pipe", "pipe"], env: hubEnv });
    let stderr = "";
    child.stdout.resume();
    child.stderr.on("data", chunk => { stderr += chunk; });
    return until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools").then(async port => {
      const view = await devtools(port);
      // one window at a time: Electron's single-instance lock lives in the box
      view.stop = async () => { view.close(); child.kill("SIGTERM"); await once(child, "close"); };
      t.after(() => { view.close(); child.kill("SIGTERM"); });
      await view.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
      return view;
    });
  };
  // the middle of the card's frame, away from the white bar, and its size
  const centre = view => view.evaluate(`(() => {
    const r = document.querySelector(${JSON.stringify(".stage, .card-view")})?.getBoundingClientRect();
    const c = document.querySelector("canvas")?.getBoundingClientRect();
    return r && c && r.width ? { x: r.x + r.width / 2, y: r.y + r.height * 0.7, w: r.width, h: r.height } : null;
  })()`);
  const look_ = async view => { const c = await until(() => centre(view), "the card"); return colour(decode(await view.shot()), c.x, c.y); };
  // a window just opened may not have built its body yet
  const text = view => view.evaluate("document.body?.innerText ?? ''");
  const requested = Date.now();
  const cache = join(box.env.XDG_CACHE_HOME, "ryoku", "card-studio-face", id);
  const shots = process.env.CARD_STUDIO_SHOTS;
  const save = async (view, name) => { if (shots) await writeFile(join(shots, `qmlface-${name}.png`), await view.shot()); };

  // Design: the face, not the plate and not the placeholder
  const design = await open("--section", "design", "--project", id);
  await until(async () => (await text(design)).includes("Moving face") || design.evaluate(`!!document.querySelector('input[aria-label="Design name"]')`), "the design");
  const first = await until(async () => { const c = await look_(design); return c.sat > 0.85 && c; }, "the face's colour", 120_000);
  const seconds = (Date.now() - requested) / 1000;
  console.log(`face first drawn on Design ${seconds.toFixed(1)} s after launch; first colour hue ${first.hue.toFixed(0)}`);
  assert.ok(!(await text(design)).includes("Plays in the Hub"), "no placeholder on Design");
  const [webp] = (await readdir(cache)).filter(name => name.endsWith(".webp"));
  assert.ok(webp, "the Hub's render is cached");
  console.log(`cached ${webp}: ${(await stat(join(cache, webp))).size} bytes`);
  assert.deepEqual((await readdir(cache)).filter(name => name.includes(".part")), []);
  await save(design, "design-still");

  // the pin preview still draws over the face (the face is paused at one moment)
  const differs = (a, b) => { let n = 0; for (let y = 0; y < a.height; y += 4) for (let x = 0; x < a.width; x += 4) if (a.at(x, y).some((v, i) => Math.abs(v - b.at(x, y)[i]) > 24)) n++; return n; };
  await design.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 5, y: 5 });
  await sleep(800);
  const before = decode(await design.shot());
  const press = (view, label) => view.evaluate(`(() => { const b = [...document.querySelectorAll("button")].find(b => b.textContent.trim() === ${JSON.stringify(label)} || b.getAttribute("aria-label") === ${JSON.stringify(label)}); b?.click(); return !!b; })()`);
  await until(() => press(design, "Words and badge"), "the badge section");
  await until(() => press(design, "Preview pin"), "Preview pin");
  await sleep(1200);
  const pinned = decode(await design.shot());
  console.log(`pin preview changed ${differs(before, pinned)} sampled pixels`);
  assert.ok(differs(before, pinned) > 5, "the pin preview draws over the face");
  await save(design, "design-pin");
  assert.ok(!(await text(design)).includes("Plays in the Hub"), "no placeholder after the pin");

  // it moves: play, and a later moment has another hue
  await until(() => press(design, "Play"), "Play");
  const hues = [];
  for (let i = 0; i < 4; i++) { hues.push((await look_(design)).hue); await sleep(450); }
  console.log(`hues while playing: ${hues.map(h => h.toFixed(0)).join(", ")}`);
  assert.ok(Math.max(...hues.map(h => apart(h, hues[0]))) > 30, "the face moves with the timeline");
  await save(design, "design-playing");

  // Designs: the open design's own tile draws live, so it needs the face too, not the plain plate
  await until(() => press(design, "Designs"), "Designs");
  // the tile sits low in the scrolled list, so it is brought into view and found again each try
  const tile = () => design.evaluate(`(() => {
    const c = document.querySelector(".flow-tile[aria-current] canvas");
    c?.scrollIntoView({ block: "center" });
    const r = c?.getBoundingClientRect();
    return r && r.width ? { x: r.x + r.width / 2, y: r.y + r.height * 0.7 } : null;
  })()`);
  await until(tile, "the open design's tile");
  const tiled = await until(async () => {
    const at = await tile();
    const c3 = at && colour(decode(await design.shot()), at.x, at.y);
    return c3 && c3.sat > 0.85 && c3;
  }, "the face on its tile", 60_000);
  console.log(`Designs tile: hue ${tiled.hue.toFixed(0)}`);
  await save(design, "designs-tile");

  // Your card: wear it, the same face
  await design.stop();
  await hub("wear", id);
  const home = await open("--section", "current");
  await until(async () => (await text(home)).includes("Moving face"), "the worn design", 60_000);
  const worn = await until(async () => { const c2 = await look_(home); return c2.sat > 0.85 && c2; }, "the face on Your card", 120_000);
  assert.ok(!(await text(home)).includes("Plays in the Hub"), "no placeholder on Your card");
  const later = [];
  for (let i = 0; i < 4; i++) { await sleep(450); later.push((await look_(home)).hue); }
  console.log(`worn: first hue ${worn.hue.toFixed(0)}, then ${later.map(h => h.toFixed(0)).join(", ")}`);
  assert.ok(Math.max(...later.map(h => apart(h, worn.hue))) > 30, "the worn face moves");
  await save(home, "your-card");
  // tilt: the pointer over the worn card turns it, face and all
  await home.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  const c = await centre(home);
  const move = (x, y) => home.send("Input.dispatchMouseEvent", { type: "mouseMoved", x, y });
  await move(c.x - c.w * 0.4, c.y - c.h * 0.5);
  await sleep(700);
  const left = decode(await home.shot());
  await move(c.x + c.w * 0.4, c.y + c.h * 0.3);
  await sleep(700);
  const right = decode(await home.shot());
  // the hue moves on its own, so tilt is read from the white bar, which has no time in it
  const white = (a, b) => { let n = 0; for (let y = 0; y < a.height; y += 2) for (let x = 0; x < a.width; x += 2) { const w = i => i.at(x, y).every(v => v > 235); if (w(a) !== w(b)) n++; } return n; };
  console.log(`tilt moved the white bar by ${white(left, right)} sampled pixels`);
  assert.ok(white(left, right) > 20, "the card tilts under the pointer");
  await save(home, "your-card-tilted");
});
