// Your card in the real app, in a sandbox (scripts/sandbox.mjs): npm run build first, then test:ui.
// A synthetic profile in the box's own roots; the journeys are the ones in WP10a's proof: pick a
// gallery picture and take it back, tune a picture and undo, a word Go refuses, the layout, and
// wearing and taking off a design. Pictures go to CARD_STUDIO_SHOTS when it is set.
import assert from "node:assert/strict";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { deflateSync } from "node:zlib";
import electron from "electron";
import { sandbox } from "../../../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..", "..", "..");

async function until(read, what, ms = 20_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await read();
    if (value) return value;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(100);
  }
}

async function page(port) {
  const found = await until(async () => {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    return list.find(item => item.type === "page" && item.url.startsWith("studio://app/"));
  }, "the window");
  const socket = new WebSocket(found.webSocketDebuggerUrl);
  await new Promise((done, fail) => { socket.onopen = done; socket.onerror = fail; });
  const waiting = new Map();
  let next = 0;
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    waiting.get(message.id)?.(message);
    waiting.delete(message.id);
  };
  const send = (method, params = {}) => new Promise(done => {
    const id = ++next;
    waiting.set(id, done);
    socket.send(JSON.stringify({ id, method, params }));
  });
  return {
    send,
    evaluate: async expression => (await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true })).result?.result?.value,
    shot: async file => {
      const { result } = await send("Page.captureScreenshot", { format: "png" });
      await writeFile(file, Buffer.from(result.data, "base64"));
    },
    close: () => socket.close(),
  };
}

// a plain 96 x 96 PNG: the synthetic picture, with nothing of this machine in it
function png() {
  const [w, h] = [96, 96];
  const raw = Buffer.alloc((w * 3 + 1) * h);
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) raw.set([x * 2, y * 2, 160], y * (w * 3 + 1) + 1 + x * 3);
  const crc = buf => {
    let c, out = ~0;
    for (const byte of buf) { c = (out ^ byte) & 255; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ c >>> 1 : c >>> 1; out = c ^ out >>> 8; }
    return ~out >>> 0;
  };
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const head = Buffer.alloc(4), tail = Buffer.alloc(4);
    head.writeUInt32BE(data.length);
    tail.writeUInt32BE(crc(body));
    return Buffer.concat([head, body, tail]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 2;
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", ihdr), chunk("IDAT", deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}

test("Your card: pick, tune and undo, refuse a word, switch layout, wear and take off", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = async (...args) => {
    const { code, stdout, stderr } = await box.run("ryoku-hub", args);
    if (code !== 0) throw new Error(`ryoku-hub ${args.join(" ")}: ${stderr}`);
    return stdout ? JSON.parse(stdout) : null;
  };
  const config = join(box.env.XDG_CONFIG_HOME, "ryoku");
  await mkdir(config, { recursive: true });
  await writeFile(join(config, "shell.json"), JSON.stringify({ theme: { design: process.env.CARD_STUDIO_STYLE || "lithic" } }));
  // CARD_STUDIO_MODE=light and CARD_STUDIO_RTL=1 are for the proof pictures of those two looks
  if (process.env.CARD_STUDIO_MODE === "light") await writeFile(join(config, "matugen.json"), JSON.stringify({ mode: "light" }));
  const profile = async () => JSON.parse(await readFile(join(config, "profile.json"), "utf8").catch(() => "{}"));
  const picture = join(box.root, "synthetic.png");
  await writeFile(picture, png());
  // the ten gallery tiles are read from Pictures/ryodecors through studio://hero/gallery
  const gallery = join(box.env.HOME, "Pictures", "ryodecors");
  await mkdir(gallery, { recursive: true });
  for (const name of ["david", "aurelius", "laocoon", "moon", "needle", "katana", "hawk", "mic", "camera", "rashin-hero"]) await writeFile(join(gallery, `${name}.png`), png());
  const id = (await hub("studio", "create", "--name", "Harbour lights")).id;

  const child = box.spawn(electron, ["--ozone-override-screen-size=960,640", "--remote-debugging-port=0", app, "--section", "current"],
    { stdio: ["ignore", "pipe", "pipe"] });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
  const view = await page(port);
  t.after(() => { view.close(); child.kill("SIGTERM"); });
  await view.send("Emulation.setDeviceMetricsOverride", { width: 960, height: 540, deviceScaleFactor: 1, mobile: false });
  const shots = process.env.CARD_STUDIO_SHOTS;
  const style = (process.env.CARD_STUDIO_STYLE || "lithic") + (process.env.CARD_STUDIO_MODE === "light" ? "-light" : "") + (process.env.CARD_STUDIO_RTL ? "-rtl" : "");
  const shot = async name => { if (shots) await view.shot(join(shots, `wp10a-${name}-${style}.png`)); };
  const click = (selector, text) => view.evaluate(`(() => {
    const hit = [...document.querySelectorAll(${JSON.stringify(selector)})].find(el => !${JSON.stringify(text)} || (el.getAttribute("aria-label") ?? el.innerText).trim() === ${JSON.stringify(text)});
    hit?.click();
    return !!hit && !hit.disabled;
  })()`);
  const tab = name => until(() => click('[role="tab"]', name), `the ${name} tab`);
  const hero = async () => (await profile()).hero ?? {};

  await until(() => view.evaluate("!!document.querySelector('.current .card-stage canvas')"), "the card");
  if (process.env.CARD_STUDIO_RTL) await view.evaluate("document.querySelector('.app-shell').dir = 'rtl'");
  await shot("card");
  // G25: at 960 x 540 the card stays beside the form and its controls are not cut off
  assert.equal(await view.evaluate("getComputedStyle(document.querySelector('.card-body')).flexDirection"), "row");
  assert.equal(await view.evaluate("document.querySelector('.card-controls').getBoundingClientRect().bottom <= innerHeight"), true);

  // The card's canvas bleeds 200 card units past its frame so a turn is not cut off, and it once
  // took the pointer there: the tabs, the view choice and the play row did nothing. Nothing may
  // cover them, and real presses (not element.click()) must reach them.
  const covered = () => view.evaluate(`[...document.querySelectorAll(".card-tabs [role=tab], .card-preview [role=radio], .card-controls button")]
    .filter(el => { const r = el.getBoundingClientRect(); return r.width > 0 && !el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)); })
    .map(el => (el.getAttribute("aria-label") ?? el.innerText).trim())`);
  const press = async (selector, text) => {
    const at = await until(() => view.evaluate(`(() => {
      const hit = [...document.querySelectorAll(${JSON.stringify(selector)})].find(el => (el.getAttribute("aria-label") ?? el.innerText).trim() === ${JSON.stringify(text)});
      const r = hit?.getBoundingClientRect();
      return r && r.width > 0 ? { x: r.left + r.width / 2, y: r.top + r.height / 2 } : null;
    })()`), `${text} on screen`);
    for (const type of ["mousePressed", "mouseReleased"])
      await view.send("Input.dispatchMouseEvent", { type, x: at.x, y: at.y, button: "left", clickCount: 1 });
  };
  const chosen = selector => view.evaluate(`document.querySelector(${JSON.stringify(selector)})?.innerText.trim()`);
  assert.deepEqual(await covered(), [], "the tabs, the view choice and the play row are not under the card");
  await press('[role="tab"]', "Words");
  await until(async () => (await chosen("[role=tab][aria-selected=true]")) === "Words", "Words by a real press");
  await press('[role="tab"]', "Card");
  await until(async () => (await chosen("[role=tab][aria-selected=true]")) === "Card", "Card by a real press");
  await press(".card-preview [role=radio]", "Home");
  await until(async () => (await chosen(".card-preview [role=radio][aria-checked=true]")) === "Home", "Home by a real press");
  await press(".card-preview [role=radio]", "The card");
  await until(async () => (await chosen(".card-preview [role=radio][aria-checked=true]")) === "The card", "the card by a real press");
  await until(() => view.evaluate("!!document.querySelector('.current .card-stage canvas')"), "the card again");
  await press(".card-controls button", "Pause");
  await until(() => view.evaluate("!!document.querySelector('.card-controls button[aria-label=Play]')"), "Pause by a real press");
  await press(".card-controls button", "Play");
  await until(() => view.evaluate("!!document.querySelector('.card-controls button[aria-label=Pause]')"), "Play by a real press");

  // a gallery picture, then undo and redo it, all through Go
  await tab("Picture");
  await until(() => click(".tile", "Moon"), "the moon tile");
  await until(async () => (await hero()).source === "moon.png", "the moon in profile.json");
  await shot("picture");
  assert.equal(await click('button[aria-label="Undo"]'), true);
  await until(async () => (await hero()).source !== "moon.png", "the undo");
  assert.equal(await click('button[aria-label="Redo"]'), true);
  await until(async () => (await hero()).source === "moon.png", "the redo");

  // G23: the rail's Your card line opens the Card tab every time, even from the Picture tab it is on,
  // and the brand mark at its top goes to Create
  const selected = () => view.evaluate("document.querySelector('[role=tab][aria-selected=true]')?.innerText.trim()");
  assert.equal(await selected(), "Picture");
  assert.equal(await click(".activity-rail .rail-action", "Your card"), true);
  await until(async () => (await selected()) === "Card", "the Card tab from the rail");
  await tab("Picture");
  assert.equal(await click(".activity-rail .rail-mark"), true);
  await until(() => view.evaluate("document.querySelector('.activity-rail [aria-current=page]')?.innerText.trim() === 'Create'"), "Create from the brand mark");
  assert.equal(await click(".activity-rail .rail-action", "Your card"), true);
  await until(async () => (await selected()) === "Card", "the Card tab after leaving");

  // your own picture: Go keeps it, then a slider moves and one undo puts it back
  const kept = await hub("profile", "picture", picture);
  assert.match(kept.source, /^hero\.[a-z0-9]+$/);
  await hub("profile", "set", `hero=${JSON.stringify({ kind: "custom", source: kept.source, style: "photo", zoom: 1, focalX: 0.5, focalY: 0.5 })}`);
  await until(async () => (await hero()).kind === "custom", "the custom picture");
  await tab("Adjust");
  await until(() => view.evaluate("!!document.querySelector('input.slide')"), "the sliders");
  await shot("adjust");
  // a drag is many input events a few ms apart: one step, so one Undo puts it all back
  for (const value of ["0.1", "0.2", "0.3"]) {
    await view.evaluate(`(() => {
      const slide = document.querySelector('input[aria-label="Brightness"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(slide, ${JSON.stringify(value)});
      slide.dispatchEvent(new Event("input", { bubbles: true }));
    })()`);
    await sleep(8);
  }
  await until(async () => Math.abs(((await hero()).brightness ?? 0) - 0.3) < 0.01, "the brightness");
  assert.equal(await click('button[aria-label="Undo"]'), true);
  await until(async () => ((await hero()).brightness ?? 0) === 0, "the undo of the slider");

  // a word with markup is refused in the field and never reaches Go
  await tab("Words");
  const type = text => view.evaluate(`(() => {
    const field = document.querySelector('input[aria-label="Name"]');
    field.focus();
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(field, ${JSON.stringify(text)});
    field.dispatchEvent(new Event("input", { bubbles: true }));
    field.blur();
  })()`);
  await type("<b>Mira</b>");
  await until(() => view.evaluate("document.querySelector('.word-bad') !== null"), "the refusal");
  await shot("words-refused");
  await sleep(500);
  assert.equal((await profile()).text?.name ?? "", "");
  await type("Mira");
  await until(async () => (await profile()).text?.name === "Mira", "the name");

  // Home: name and facts or the card, and the figure side
  await tab("Home");
  await until(() => click('.card-form [role="radio"]', "The card"), "the card choice");
  await until(async () => (await profile()).homeView === "card", "homeView");
  await click('.card-form [role="radio"]', "Left");
  await until(async () => (await profile()).heroSide === "left", "heroSide");
  // the Show choice is a preset and its parts, one undo
  await click('.card-form [role="radio"]', "A little");
  await until(async () => (await profile()).preset === "minimal" && (await profile()).blocks?.telemetry === false, "the little layout");
  assert.equal(await click('button[aria-label="Undo"]'), true);
  await until(async () => (await profile()).preset !== "minimal" && (await profile()).blocks?.telemetry !== false, "the undo of the layout");
  await shot("layout");
  await view.evaluate("document.querySelector('[data-slot=\"switch\"]').scrollIntoView({ block: 'center' })");
  await sleep(200);
  await shot("layout-switches");

  // wear a design, see the banner, take it off
  await hub("studio", "wear", id);
  await tab("Card");
  await until(() => view.evaluate("document.querySelector('.card-name')?.innerText === 'Harbour lights'"), "the worn design", 30_000);
  await shot("card-worn");
  assert.equal(await view.evaluate("document.querySelector('.covered') === null"), true, "the Card tab has no covered banner");
  // while a design is worn, Picture and Adjust say so and draw the classic figure alone
  await tab("Picture");
  await until(() => view.evaluate("!!document.querySelector('.covered')"), "the covered banner");
  // every tile draws its picture through studio://, Caracalla, the picture in use and the ten gallery ones
  await until(() => view.evaluate("(() => { const art = [...document.querySelectorAll('.tile-art img')]; return art.length === 12 && art.every(i => i.complete && i.naturalWidth > 0); })()"), "the gallery tiles drawn");
  await shot("picture-worn");
  // G18: "Add picture to design" opens the worn design in Design with the picture as one undoable layer
  await tab("Picture");
  await until(() => click(".tile", "Moon"), "the moon tile while worn");
  await until(async () => (await hero()).source === "moon.png", "the moon in profile.json while worn");
  const layers = async () => (await hub("studio", "load", id)).layers.filter(layer => layer.kind === "image").length;
  const before = await layers();
  await until(() => click("button", "Add picture to design"), "Add picture to design");
  await until(() => view.evaluate("!!document.querySelector('input[aria-label=\"Design name\"]')"), "Design");
  await until(async () => (await layers()) === before + 1, "the picture as a layer");
  await view.evaluate("document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true }))");
  await until(async () => (await layers()) === before, "one undo takes the layer away");
  assert.equal(await click(".activity-rail .rail-action", "Your card"), true);
  await until(async () => (await selected()) === "Card", "Your card again");
  assert.equal(await view.evaluate("[...document.querySelectorAll('[role=tab]')].some(tab => tab.innerText.trim() === 'Adjust')"), false, "a gallery figure has nothing to adjust");
  await tab("Words");
  await until(() => view.evaluate("document.querySelector('.covered')?.innerText.includes('words of its own')"), "the banner over Words");
  await shot("words-worn");
  await tab("Card");
  await until(() => click("button", "Take off"), "Take off");
  await until(() => view.evaluate("document.querySelector('.card-name')?.innerText !== 'Harbour lights'"), "the take off");
  assert.equal((await hub("studio", "worn")).live ?? null, null);
  await shot("card-off");
});
