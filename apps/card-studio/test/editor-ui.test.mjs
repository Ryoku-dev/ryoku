// The Design workspace in the real main process, in a sandbox (scripts/sandbox.mjs): npm run build
// first, then npm run test:ui. Mouse, keys and a file drop go in through the DevTools protocol, as a
// person's would, against the ryoku-hub this worktree builds. With CARD_STUDIO_SHOTS=<dir> it also
// saves the workspace in the four styles, dark and light, at 960x540 and wide.
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { mkdir, readdir, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import electron from "electron";
import { sandbox } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const CTRL = 2, SHIFT = 8;

async function until(read, what, ms = 20_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await read();
    if (value) return value;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(100);
  }
}

// the window through the DevTools protocol: evaluate, and input as the person gives it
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
  const mouse = (type, { x, y }, held = true) => send("Input.dispatchMouseEvent",
    { type, x, y, button: held || type === "mouseReleased" ? "left" : "none", buttons: held && type !== "mouseReleased" ? 1 : 0, clickCount: 1 });
  // scrolled into view first, as a person would
  const centre = expression => evaluate(`(() => {
    const element = ${expression};
    element?.scrollIntoView({ block: "nearest" });
    const r = element?.getBoundingClientRect();
    return r && r.width ? { x: r.x + r.width / 2, y: r.y + r.height / 2 } : null;
  })()`);
  const view = {
    send, evaluate, centre,
    close: () => socket.close(),
    async click(expression) {
      const at = await until(() => centre(expression), expression);
      await mouse("mouseMoved", at, false);
      await mouse("mousePressed", at);
      await mouse("mouseReleased", at);
    },
    // pressed on `expression`, moved by dx in five steps; answers the release
    async hold(expression, dx) {
      const at = await until(() => centre(expression), expression);
      await mouse("mouseMoved", at, false);
      await mouse("mousePressed", at);
      for (let i = 1; i <= 5; i++) await mouse("mouseMoved", { x: at.x + dx * i / 5, y: at.y });
      return () => mouse("mouseReleased", { x: at.x + dx, y: at.y });
    },
    // typed into the field `label` names, all its text chosen first, and Enter
    async type(label, text) {
      await evaluate(`(() => { const f = document.querySelector('input[aria-label="${label}"]'); f.scrollIntoView({ block: "nearest" }); f.focus(); f.select(); })()`);
      await send("Input.insertText", { text });
      await view.key("Enter");
    },
    async key(key, modifiers = 0) {
      const code = key.length === 1 ? `Key${key.toUpperCase()}` : key;
      const vk = key.length === 1 ? key.toUpperCase().charCodeAt(0) : { ArrowRight: 39, Escape: 27, Backspace: 8, Enter: 13 }[key];
      for (const type of ["rawKeyDown", "keyUp"]) await send("Input.dispatchKeyEvent", { type, key, code, windowsVirtualKeyCode: vk, modifiers });
    },
  };
  return view;
}

// a stand-in for the ryoku-shell daemon that opens designs in the window
function fakeBus(path) {
  let conn;
  const server = createServer(socket => {
    // card-facts joins the bus as a second client: commands go to the studio one
    socket.setEncoding("utf8");
    socket.on("data", chunk => { if (/"client":"studio"/.test(chunk)) conn = socket; });
    socket.write(JSON.stringify({ op: "hello", v: 1, topics: [], methods: [] }) + "\n");
  });
  server.listen(path);
  let id = 0;
  return { open: section => conn.write(JSON.stringify({ op: "cmd", id: ++id, target: "studio", fn: "open", args: [section] }) + "\n"), close: () => server.close() };
}

// ryoku-hub studio in the box, answering JSON
const hubOf = box => async (...args) => {
  const { code, stdout, stderr } = await box.run("ryoku-hub", ["studio", ...args]);
  if (code !== 0) throw new Error(`ryoku-hub studio ${args.join(" ")}: ${stderr}${stdout}`);
  return JSON.parse(stdout || "null");
};
// Card Studio in the box beside a fake bus, driven through DevTools
async function launch(t, box, flags = []) {
  const bus = fakeBus(join(box.env.XDG_RUNTIME_DIR, "ryoku-shell.sock"));
  t.after(() => bus.close());
  const child = box.spawn(electron, [...flags, "--remote-debugging-port=0", app], { stdio: ["ignore", "pipe", "pipe"] });
  let stderr = "";
  child.stdout.resume();
  child.stderr.on("data", chunk => { stderr += chunk; });
  const view = await devtools(await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools"));
  t.after(() => view.close());
  return { bus, view, child };
}

const button = text => `[...document.querySelectorAll("button, [role=tab]")].find(b => !b.disabled && (b.textContent.trim() === ${JSON.stringify(text)} || b.getAttribute("aria-label") === ${JSON.stringify(text)}))`;
const NAME = `document.querySelector('input[aria-label="Design name"]')?.value`;
const ALERT = `[...document.querySelectorAll(".ed-notice[role=alert]")].map(n => n.innerText).join("\\n")`;
const ROW = name => `[...document.querySelectorAll(".ed-layer-row")].find(row => row.querySelector(".ed-layer-name")?.textContent === ${JSON.stringify(name)})`;
const OUTLINE = `document.querySelector(".stage-outline")`;
const near = (a, b) => Math.abs(a - b) < 1e-6;

test("Design makes, moves, undoes, reopens, takes a GIF, meets outside edits and deletes, and pastes layers", { timeout: 600_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = hubOf(box);
  const layer = async (id, layerId) => (await hub("load", id)).layers.find(l => l.id === layerId);
  // the look comes from these files; the app watches their folder, so it has to be there first
  const look = join(box.env.XDG_CONFIG_HOME, "ryoku");
  await mkdir(look);
  const wear = (design, mode) => Promise.all([
    writeFile(join(look, "shell.json"), JSON.stringify({ theme: { design } })),
    writeFile(join(look, "matugen.json"), JSON.stringify({ mode })),
  ]);
  await wear("lithic", "dark");

  const a = (await hub("create", "--name", "Journey", "--template", "paper")).id;
  const b = (await hub("create", "--name", "Elsewhere")).id;
  const { bus, view } = await launch(t, box, ["--ozone-override-screen-size=1600,1000"]);
  const size = (width, height) => view.send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  // with CARD_STUDIO_SHOTS, a picture of `expression` in view, the pointer out of the way
  const shot = async (name, expression) => {
    if (!process.env.CARD_STUDIO_SHOTS) return;
    await view.evaluate(`${expression}?.scrollIntoView({ block: "center" })`);
    await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 4, y: 4 });
    await sleep(400);
    const png = (await view.send("Page.captureScreenshot", { format: "png" })).data;
    await writeFile(join(process.env.CARD_STUDIO_SHOTS, `wp6-${name}.png`), Buffer.from(png, "base64"));
  };
  await size(1440, 900);
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  const opened = async (id, name) => {
    bus.open(`design/${id}`);
    await until(async () => (await view.evaluate(NAME)) === name, `${name} in Design`);
  };
  await opened(a, "Journey");
  // the library is a list named as in QML, each button in a list item
  await until(() => view.evaluate(`(() => {
    const list = document.querySelector(".ed-grid[role=list]");
    return list?.getAttribute("aria-label") === "Library" && list.children.length > 0 &&
      [...list.children].every(item => item.getAttribute("role") === "listitem" && item.querySelector("button.ed-cell"));
  })()`), "the library list");

  // a new text layer, saved
  await view.click(button("Add text"));
  const text = await until(async () => (await hub("load", a)).layers.find(l => l.kind === "text" && l.text === "Your words"), "the text on disk");

  // any installed font, by its name; one that is not here stays named (once all but three read "Display")
  const FONT = `[...document.querySelectorAll(".ed-choice")].find(c => c.textContent.startsWith("Font"))?.querySelector("select")`;
  const family = await until(() => view.evaluate(`[...${FONT}?.options ?? []].find(o => o.value.startsWith("="))?.textContent`), "the installed fonts");
  const pickFont = value => view.evaluate(`(() => { const s = ${FONT}; s.value = ${JSON.stringify(value)}; s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
  await pickFont(`=${family}`);
  await until(async () => (await layer(a, text.id)).family === family, "the font on disk");
  await until(() => view.evaluate(`${FONT}.selectedOptions[0].textContent === ${JSON.stringify(family)}`), "the font's name shown");
  await pickFont("display");
  await until(async () => !(await layer(a, text.id)).family, "the card's lettering again");

  // a switch draws its knob inside its track in every style: at the start when off, the end when on
  // (the knob once had no size under a look, an empty track)
  const KNOB = `(() => {
    const track = document.querySelector('[role=switch][aria-label="Run into a second colour"]');
    const t = track?.getBoundingClientRect(), k = track?.firstElementChild.getBoundingClientRect();
    const inside = k?.width > 2 && k.left > t.left - 0.5 && k.right < t.right + 0.5 && k.top > t.top - 0.5 && k.bottom < t.bottom + 0.5;
    return inside && { on: track.getAttribute("aria-checked") === "true", start: k.left - t.left, end: t.right - k.right };
  })()`;
  const knob = (on, what) => until(async () => { const k = await view.evaluate(KNOB); return k && k.on === on && (on ? k.end < k.start : k.start < k.end) && k; }, what);
  // a chip wears the style's chip corner, chosen or not, held to half its 28 px height (chips once
  // wore the button's: rounder than Material's chip, squarer than Adwaita's)
  const CHIP = `(() => {
    const px = value => parseFloat(value), root = getComputedStyle(document.documentElement);
    const corner = chosen => px(getComputedStyle(document.querySelector(".ed-chip[aria-checked='" + chosen + "']")).borderTopLeftRadius);
    const want = token => Math.min(px(root.getPropertyValue(token)), 14);
    return corner(false) === want("--lithic-corner-chip") && corner(true) === want("--lithic-corner-chip-on");
  })()`;
  await view.evaluate(`document.querySelector(".ed-pane-body").insertAdjacentHTML("beforeend",
    '<p id="chips"><button class="ed-chip" aria-checked="false">a</button><button class="ed-chip" aria-checked="true">b</button></p>')`);
  for (const design of ["material", "adwaita", "fluent", "lithic"]) {
    await wear(design, "dark");
    await until(() => view.evaluate(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(design)}`), design);
    await knob(false, `the knob off in ${design}`);
    await until(() => view.evaluate(CHIP), `the chip corners in ${design}`);
  }
  await view.evaluate(`document.getElementById("chips").remove()`);
  await view.click(`document.querySelector('[role=switch][aria-label="Run into a second colour"]')`);
  await knob(true, "the knob on");
  await view.click(`document.querySelector('[role=switch][aria-label="Run into a second colour"]')`);
  await knob(false, "the knob off again");

  // dragged aside, then undone and redone, each saved as it stands
  const release = await view.hold(OUTLINE, 80);
  await release();
  const moved = await until(async () => { const l = await layer(a, text.id); return l.x > text.x + 0.02 && l; }, "the move on disk");
  await view.key("z", CTRL);
  await until(async () => near((await layer(a, text.id)).x, text.x), "Undo on disk");
  await view.key("Z", CTRL | SHIFT);
  await until(async () => near((await layer(a, text.id)).x, moved.x), "Redo on disk");
  // a dialog holding the window (Music, Video, Designs) holds Design's keys meanwhile
  await view.evaluate(`(() => {
    const held = document.body.appendChild(document.createElement("div"));
    held.id = "held";
    held.setAttribute("role", "dialog");
    held.setAttribute("aria-modal", "true");
    held.appendChild(document.createElement("button")).focus();
  })()`);
  await view.key("z", CTRL);
  await sleep(1500);
  assert.ok(near((await layer(a, text.id)).x, moved.x), "no Undo under a dialog");
  await view.evaluate(`document.getElementById("held").remove()`);

  // the text tool's words open chosen, so typing replaces them; left empty, the layer goes
  const texts = async () => (await hub("load", a)).layers.filter(l => l.kind === "text").length;
  const had = await texts();
  await view.evaluate(`document.querySelector(".stage").focus()`);
  await view.key("t");
  await view.click(`document.querySelector(".stage")`);
  const words = await until(() => view.evaluate(`(() => {
    const w = document.querySelector("textarea.stage-words");
    return w && document.activeElement === w && { chosen: w.selectionStart === 0 && w.selectionEnd === w.value.length, max: w.maxLength };
  })()`), "the words editor");
  assert.deepEqual(words, { chosen: true, max: 160 });
  await until(async () => (await texts()) === had + 1, "the new words on disk");
  await view.key("Backspace");
  await view.key("Escape");
  await until(async () => (await texts()) === had, "the empty words gone");

  // another design and back: the layers shown are the ones saved
  await hub("set", b, "card.sticker.enabled=true", "card.scene.preset=pond");
  await opened(b, "Elsewhere");
  // a scene with an opening shot offers its replay (SceneControls.qml); with none it does not
  await view.click(button("Interactive scene"));
  await until(() => view.evaluate(`!!(${button("Replay entrance")})`), "Replay entrance");
  await view.evaluate(`(() => {
    const select = document.querySelector('select[aria-label="Opening shot"]');
    Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(select, "none");
    select.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await until(async () => !(await view.evaluate(`!!(${button("Replay entrance")})`)), "no Replay entrance without an opening shot");
  await opened(a, "Journey");
  await view.click(button("Layers"));
  const shown = () => view.evaluate(`[...document.querySelectorAll(".ed-layer-row .ed-layer-name")].map(e => e.textContent).sort()`);
  assert.deepEqual(await until(shown, "the layer rows"), (await hub("load", a)).layers.map(l => l.name).sort());

  // the inspector's own parts, each saved: words on a ready curve Go takes (once "arch", which
  // every save refused), a quick motion and its Undo, a typed place and a typed colour
  await view.click(ROW(text.name));
  const curve = `document.querySelector('[role=switch][aria-label="Text on a path"]')`;
  await view.click(curve);
  await until(async () => (await layer(a, text.id)).textPath === "M0 1000Q500 -1000 1000 1000", "the arch on disk");
  await view.click(`[...document.querySelectorAll(".ed-chip")].find(b => b.textContent === "Wave")`);
  await until(async () => (await layer(a, text.id)).textPath === "M0 500C220 -850 780 1850 1000 500", "the wave on disk");
  await shot("inspector-curve", curve);
  await view.click(curve);
  await until(async () => !(await layer(a, text.id)).textPath, "the words off the curve");
  await view.click(button("Breathe"));
  await until(async () => (await layer(a, text.id)).motion.map(m => m.preset).join() === "pulse,bob", "Breathe on disk");
  assert.equal(await view.evaluate(`${button("Breathe")}.getAttribute("aria-pressed")`), "true");
  await view.click(button("Pause motion"));
  await view.click(button("Undo quick motion"));
  await until(async () => (await layer(a, text.id)).motion.length === 0, "Undo quick motion on disk");
  await view.click(button("Size and place"));
  const across = Math.round(moved.x * 100) + 5;
  await view.type("Left to right", String(across));
  await until(async () => near((await layer(a, text.id)).x, across / 100), "a typed place on disk");
  await view.type("Colour hex", "c33");
  await until(async () => (await layer(a, text.id)).color === "#cc3333", "a typed colour on disk");
  // the fields stand in two whole columns inside the pane (the second once ran past its edge)
  assert.ok(await view.evaluate(`(() => {
    const place = document.querySelector(".ed-place"), pane = place.closest(".ed-pane-body").getBoundingClientRect();
    return [...place.querySelectorAll("input")].every(i => { const r = i.getBoundingClientRect(); return r.width > 20 && r.left >= pane.left - 0.5 && r.right <= pane.right + 0.5; });
  })()`), "the place fields fit the pane");
  await shot("inspector-place", `document.querySelector(".ed-place")`);
  assert.equal(await view.evaluate(ALERT), "");

  // an animated GIF let go over the card is added and saved; the next save still finds its base
  const gif = join(box.env.HOME, "moving.gif");
  const made = await box.run("python3", ["-I", "-c", `from PIL import Image
frames = [Image.new("RGB", (48, 48), c) for c in ("red", "lime", "blue")]
frames[0].save(${JSON.stringify(gif)}, save_all=True, append_images=frames[1:], duration=120, loop=0)`]);
  assert.equal(made.code, 0, made.stderr);
  const stage = await view.centre(`document.querySelector(".stage")`);
  const data = { items: [], files: [gif], dragOperationsMask: 1 };
  for (const type of ["dragEnter", "dragOver", "drop"]) await view.send("Input.dispatchDragEvent", { type, x: stage.x, y: stage.y + 40, data });
  const picture = await until(async () => {
    const p = await hub("load", a);
    const l = p.layers.find(x => x.kind === "image");
    return l && p.assets[l.src]?.frames > 1 && l;
  }, "the GIF on disk");
  await view.evaluate(`document.querySelector(".stage").focus()`);
  await view.key("ArrowRight", SHIFT);
  await until(async () => (await layer(a, picture.id)).x > picture.x, "a nudge saved after the GIF");
  assert.equal(await view.evaluate(ALERT), "");

  // an outside edit while nothing waits comes straight in
  await hub("set", a, "name=Set outside");
  await until(async () => (await view.evaluate(NAME)) === "Set outside", "the outside name");
  await sleep(1500);
  assert.equal(await view.evaluate(ALERT), "");

  // one while a drag holds unsaved work: the banner, and each way out of it
  const conflict = async name => {
    const before = await layer(a, picture.id);
    await view.click(ROW(picture.name));
    const let_go = await view.hold(OUTLINE, 40);
    await hub("set", a, `name=${name}`);
    await until(async () => (await view.evaluate(ALERT)).includes("This design changed elsewhere"), `the banner for ${name}`);
    await let_go();
    await sleep(1500); // no autosave while it shows
    assert.equal((await hub("load", a)).name, name);
    return before;
  };
  await conflict("Theirs 1");
  await view.click(button("Keep mine"));
  await until(async () => { const p = await hub("load", a); return p.name === "Set outside" && p.layers.find(l => l.id === picture.id).x > picture.x; }, "mine kept");

  const before = await conflict("Theirs 2");
  await view.click(button("Reload theirs"));
  await until(async () => (await view.evaluate(NAME)) === "Theirs 2", "theirs reloaded");
  await sleep(1500);
  const theirs = await hub("load", a);
  assert.equal(theirs.name, "Theirs 2");
  assert.ok(near(theirs.layers.find(l => l.id === picture.id).x, before.x));

  const listed = async () => (await hub("list")).map(d => d.id);
  await conflict("Theirs 3");
  await view.click(button("Compare"));
  await until(async () => (await view.evaluate(`document.querySelectorAll(".ed-compare canvas").length`)) === 2, "Compare");
  await view.click(button("Save mine as a copy"));
  const copy = await until(async () => (await listed()).find(id => id !== a && id !== b), "the copy");
  const kept = await hub("load", copy);
  await until(async () => (await view.evaluate(NAME)) === kept.name, "the copy open");
  assert.equal((await hub("load", a)).name, "Theirs 3");
  assert.ok(kept.layers.find(l => l.id === picture.id).x > before.x);
  assert.equal(await view.evaluate(ALERT), "");

  // deleted outside while a drag holds unsaved work: the draft is saved as a new design, without
  // the GIF, whose file went with the folder; the message names what was lost
  // choosing a layer leaves the card where it is (the timeline's rows once moved it)
  const stageBox = `JSON.stringify(document.querySelector(".stage").getBoundingClientRect())`;
  const unchosen = await view.evaluate(stageBox);
  await view.click(ROW(text.name));
  assert.equal(await view.evaluate(stageBox), unchosen);
  const let_go = await view.hold(OUTLINE, 40);
  await hub("delete", copy);
  await until(async () => (await view.evaluate(ALERT)).includes("deleted outside Card Studio"), "the deleted banner");
  await let_go();
  await view.click(button("Save as a new design"));
  const fresh = await until(async () => (await listed()).find(id => ![a, b, copy].includes(id)), "the new design");
  assert.ok(!(await listed()).includes(copy));
  const lost = await until(async () => { const said = await view.evaluate(ALERT); return said.includes("Some files were missing from the copy: ") && said; }, "the missing files");
  assert.match(lost, new RegExp(picture.id));
  await view.click(button("Dismiss"));
  const saved = await hub("load", fresh);
  assert.ok(saved.layers.find(l => l.id === text.id).x > moved.x);
  assert.equal(saved.layers.find(l => l.id === picture.id), undefined);

  // layers copied and pasted: their own clipboard text, a second text layer saved
  await view.click(ROW(text.name));
  await view.key("c", CTRL);
  await view.key("v", CTRL);
  await until(async () => (await hub("load", fresh)).layers.filter(l => l.text === "Your words").length === 2, "the pasted layer on disk");
  assert.equal(await view.evaluate(ALERT), "");

  // Preview: the whole card without handles or the name field; Escape brings the choice back
  await view.click(button("Preview"));
  await until(async () => (await view.evaluate(`document.querySelectorAll(".stage-outline").length === 0 && document.querySelector('input[aria-label="Design name"]').disabled`)), "Preview");
  await view.key("Escape");
  await until(() => view.evaluate(`document.querySelectorAll(".stage-outline").length > 0`), "the choice back after Preview");

  // an SVG from another site through Resources: read by studio paste, added as one picture
  await view.click(button("Add"));
  await view.click(button("Bring in from other sites"));
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M2 2h20v20H2z" fill="#c33"/></svg>`;
  await view.evaluate(`window.studio.invoke("studio:core:write-text", { text: ${JSON.stringify(svg)} })`);
  // Resources has no rail item of its own: Design stays lit under it
  assert.equal(await view.evaluate(`document.querySelector('.rail-action[aria-current="page"]')?.textContent.trim()`), "Design");
  await view.click(button("Paste from clipboard"));
  await until(async () => (await view.evaluate(`document.querySelector("textarea.rs-well")?.value`)) === svg, "the pasted SVG");
  await view.click(button("Add to my design"));
  await until(async () => (await view.evaluate("document.body.innerText")).includes("Added it to Art 1 as one picture."), "the report line");
  await until(async () => (await hub("load", fresh)).layers.some(l => l.kind === "image" && l.src.endsWith(".svg")), "the SVG on disk");
  await view.click(button("Show in Design"));
  await until(() => view.evaluate(NAME), "Design again");

  // the narrow window keeps a card at least 300 px wide beside one pane (R10)
  await size(960, 540);
  const card = await until(() => view.evaluate(`(() => {
    const r = document.querySelector(".stage").getBoundingClientRect();
    // the card's canvas fills the stage (it once kept CardCanvas's height of 0)
    const drawn = document.querySelector(".stage-card canvas").getBoundingClientRect();
    return document.querySelector(".ed-workspace[data-compact]") && drawn.width === r.width && drawn.height === r.height &&
      Math.min(r.width / 630, r.height / 880) * 0.94 * 630;
  })()`), "the compact workspace");
  assert.ok(card >= 300, `the card is ${card} px wide at 960x540`);
  t.diagnostic(`the card at 960x540: ${Math.round(card)} px wide`);

  const out = process.env.CARD_STUDIO_SHOTS;
  if (!out) return;
  // a classic face prints this machine's name, parts and serial, so the pictures show a free
  // canvas card with its system sticker on the back
  await size(1440, 900);
  const shots = (await hub("create", "--name", "Shots", "--template", "paper")).id;
  await hub("set", shots, "card.sticker.enabled=true", "card.sticker.back=true", "card.sticker.details=false");
  await opened(shots, "Shots");
  await view.click(button("Layers"));
  await view.click(ROW("Bird 1"));
  for (const design of ["lithic", "material", "adwaita", "fluent"]) {
    for (const mode of ["dark", "light"]) {
      await wear(design, mode);
      await until(() => view.evaluate(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(design)} &&
        document.documentElement.classList.contains("dark") === ${mode === "dark"}`), `${design} ${mode}`);
      for (const [name, width, height] of [["compact", 960, 540], ["wide", 1440, 900]]) {
        await size(width, height);
        await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: width - 4, y: height - 4 }); // no hover in the picture
        await sleep(600);
        const shot = await view.send("Page.captureScreenshot", { format: "png" });
        await writeFile(join(out, `wp6-${design}-${mode}-${name}.png`), Buffer.from(shot.data, "base64"));
      }
    }
  }
  // Resources and its guide in two looks
  const capture = async name => writeFile(join(out, `wp6-${name}.png`), Buffer.from((await view.send("Page.captureScreenshot", { format: "png" })).data, "base64"));
  bus.open("resources");
  await until(async () => (await view.evaluate("document.body.innerText")).includes("Where designs come from"), "Resources");
  await sleep(600);
  await capture("resources-fluent-light-wide");
  await wear("material", "dark");
  await size(960, 540);
  await sleep(800);
  await capture("resources-material-dark-compact");
  await view.click(button("Open the design guide"));
  await until(async () => (await view.evaluate("document.body.innerText")).includes("Design guide"), "the guide");
  await size(1440, 900);
  await sleep(600);
  await capture("guide-material-dark-wide");
});

// Depth from picture (R16): the lasso is Go's own, so it cuts without Python; the local models
// wait, with their reason, where Python lacks their packages
test("Depth traces a cutout by hand, and the local models say why they wait", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = hubOf(box);
  const id = (await hub("create", "--name", "Depth")).id;
  const png = join(box.env.HOME, "subject.png");
  const made = await box.run("python3", ["-I", "-c", `from PIL import Image, ImageDraw
img = Image.new("RGB", (96, 64), "navy")
ImageDraw.Draw(img).ellipse((24, 12, 72, 52), fill="orange")
img.save(${JSON.stringify(png)})`]);
  assert.equal(made.code, 0, made.stderr);
  const { bus, view } = await launch(t, box);
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  bus.open(`design/${id}`);
  await until(async () => (await view.evaluate(NAME)) === "Depth", "the design");
  const stage = await view.centre(`document.querySelector(".stage")`);
  const data = { items: [], files: [png], dragOperationsMask: 1 };
  for (const type of ["dragEnter", "dragOver", "drop"]) await view.send("Input.dispatchDragEvent", { type, x: stage.x, y: stage.y, data });
  const picture = await until(async () => (await hub("load", id)).layers.find(l => l.kind === "image"), "the picture on disk");
  assert.equal(picture.name, "subject", "named after its file");

  await view.click(button("Depth from picture"));
  const ready = await view.evaluate(`window.studio.invoke("studio:editor:depth-ready").then(r => r.value)`);
  const cut = `[...document.querySelectorAll(".ed-depth button")].find(b => b.textContent === "Cut out")`;
  await until(async () => (await view.evaluate(`${cut}?.disabled`)) === (ready !== null), "the local models' state");
  if (ready) assert.ok((await view.evaluate(`document.querySelector(".ed-depth").innerText`)).includes(ready));
  assert.ok(await view.evaluate(`!!document.querySelector('[role=tablist][aria-label="Subject marks"]')`));

  await view.click(`[...document.querySelectorAll('[role=tablist][aria-label="Selection method"] [role=tab]')].find(b => b.textContent === "Lasso")`);
  const box2 = await until(() => view.evaluate(`(() => {
    const e = document.querySelector(".ed-depth-picture[data-tracing]");
    e?.scrollIntoView({ block: "nearest" });
    const r = e?.querySelector("img")?.complete && e.getBoundingClientRect();
    return r && r.width > 10 && { x: r.x, y: r.y, w: r.width, h: r.height };
  })()`), "the picture to trace");
  // as wide as the pane and at most 250 px high, as DepthAssist.qml fits it (it once kept its 96 px)
  const pane = await view.evaluate(`document.querySelector(".ed-depth").getBoundingClientRect().width`);
  assert.ok(Math.abs(box2.w - Math.min(pane, 250 * 96 / 64)) < 1 && box2.h <= 250.5, `the picture ${box2.w} px wide in ${pane}`);
  for (const [fx, fy] of [[0.25, 0.2], [0.75, 0.2], [0.75, 0.8], [0.25, 0.8]]) {
    const at = { x: box2.x + box2.w * fx, y: box2.y + box2.h * fy };
    for (const type of ["mousePressed", "mouseReleased"]) {
      await view.send("Input.dispatchMouseEvent", { type, ...at, button: "left", buttons: type === "mousePressed" ? 1 : 0, clickCount: 1 });
    }
  }
  assert.equal(await view.evaluate(`document.querySelectorAll(".ed-depth-picture i").length`), 4);
  await view.click(button("Trace cutout"));
  const cutout = await until(async () => {
    const p = await hub("load", id);
    const subject = p.layers.find(l => l.name === "Subject");
    return subject && { subject, original: p.layers.find(l => l.id === picture.id) };
  }, "the traced layer on disk");
  assert.equal(cutout.original.visible, false);
  assert.ok(cutout.subject.visible);
  await until(async () => (await view.evaluate(`document.querySelector(".ed-depth [role=status]")?.textContent`)) === "New layers added. The original is hidden.", "the status");
  assert.equal(await view.evaluate(ALERT), "");

  // Pixel perfect snaps the picture to whole multiples of its 96 x 64 pixels on its plane
  await view.click(`document.querySelector('[role=switch][aria-label="Pixel perfect"]')`);
  await until(async () => (await view.evaluate("document.body.innerText")).includes("96 × 64 source pixels."), "the pixel caption");
  await view.click(`[...document.querySelectorAll(".ed-chip")].find(b => b.textContent === "2×")`);
  await until(() => view.evaluate(`[...document.querySelectorAll(".ed-chip")].find(b => b.textContent === "2×")?.getAttribute("aria-pressed") === "true"`), "2× chosen");
  await until(async () => { const l = (await hub("load", id)).layers.find(x => x.id === picture.id); return l.pixelPerfect && l.w !== picture.w; }, "the snap on disk");
  const out = process.env.CARD_STUDIO_SHOTS;
  if (out) {
    await view.evaluate(`document.querySelector(".ed-depth-picture")?.scrollIntoView({ block: "center" })`);
    await sleep(600);
    await writeFile(join(out, "wp6-depth-lasso.png"), Buffer.from((await view.send("Page.captureScreenshot", { format: "png" })).data, "base64"));
  }
});

// Quitting with a conflict open (R21): the person is asked, and the copy keeps the draft while
// theirs stays where it was
test("quitting while a conflict is open saves the draft as a copy and leaves theirs", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = hubOf(box);
  const id = (await hub("create", "--name", "Quit", "--template", "paper")).id;
  const { bus, view, child } = await launch(t, box);
  const exited = new Promise(done => child.on("exit", code => done(code)));
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  bus.open(`design/${id}`);
  await until(async () => (await view.evaluate(NAME)) === "Quit", "the design");
  await view.click(button("Layers"));
  await view.click(ROW("Bird 1"));
  const bird = (await hub("load", id)).layers.find(l => l.name === "Bird 1");
  const let_go = await view.hold(OUTLINE, 40);
  await hub("set", id, "name=Theirs");
  await until(async () => (await view.evaluate(ALERT)).includes("This design changed elsewhere"), "the banner");
  await let_go();
  child.kill("SIGTERM");
  const asked = `document.querySelector("[role=alertdialog]")`;
  await until(async () => (await view.evaluate(`${asked}?.innerText`))?.includes("Your latest changes are not saved"), "the question");
  await view.click(`[...${asked}.querySelectorAll("button")].find(b => b.textContent === "Save mine as a copy")`);
  assert.equal(await Promise.race([exited, sleep(15_000, "still running", { ref: false })]), 0);
  const designs = await hub("list");
  assert.equal(designs.length, 2);
  assert.equal((await hub("load", id)).name, "Theirs");
  const copy = await hub("load", designs.find(d => d.id !== id).id);
  assert.ok(copy.layers.find(l => l.name === "Bird 1").x > bird.x, "the draft's move is in the copy");
});

test("the badge field cuts whole letters, and an input method phrase lands as one", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = hubOf(box);
  const id = (await hub("create", "--name", "Badge", "--template", "paper")).id;
  const { bus, view } = await launch(t, box);
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  bus.open(`design/${id}`);
  await until(async () => (await view.evaluate(NAME)) === "Badge", "the design");
  await view.click(button("Team badge"));
  const FIELD = `'input[aria-label="Badge kanji, up to four"]'`;
  const value = () => view.evaluate(`document.querySelector(${FIELD})?.value`);
  await until(async () => (await view.evaluate(`!!document.querySelector(${FIELD})`)), "the badge field");
  for (const [typed, kept] of [["力🇪🇸🇫🇷", "力🇪🇸"], ["力力力🇪🇸a", "力力力"], ["🔥🔥🔥🔥🔥", "🔥🔥🔥🔥"]]) {
    await view.type("Badge kanji, up to four", typed);
    await until(async () => (await value()) === kept, `${typed} lands as ${kept}`);
  }
  await view.evaluate(`(() => { const f = document.querySelector(${FIELD}); f.focus(); f.select(); })()`);
  await view.key("Backspace");
  await until(async () => (await value()) === "", "the field emptied");
  await view.send("Input.imeSetComposition", { text: "chikara", selectionStart: 7, selectionEnd: 7 });
  await until(async () => (await value()) === "chikara", "the raw phrase shown whole");
  await view.send("Input.insertText", { text: "力" });
  await until(async () => (await value()) === "力", "the phrase landed as one letter");
  await until(async () => (await hub("load", id)).card.badge.kanji === "力", "the kanji on disk");
});

// A video card (G27, R40): `studio video set` touches project.json's time and leaves its bytes, and
// the open design still turns into a video card, its poster drawn as the art, and back on remove
test("a video set from outside makes the open design a video card, and removing it brings the layers back", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = hubOf(box);
  const clip = join(box.env.HOME, "clip.mp4");
  const made = await box.run("ffmpeg", ["-v", "error", "-nostdin", "-f", "lavfi", "-i", "color=c=red:s=320x240:r=10", "-t", "2",
    "-c:v", "libx264", "-pix_fmt", "yuv420p", clip]);
  if (made.code !== 0) return t.skip(`no ffmpeg with x264 here: ${made.stderr.split("\n")[0]}`);
  const id = (await hub("create", "--name", "Film", "--template", "paper")).id;
  const { bus, view } = await launch(t, box);
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  bus.open(`design/${id}`);
  await until(async () => (await view.evaluate(NAME)) === "Film", "the design");
  const TABS = `[...document.querySelectorAll(".ed-pane [role=tab]")].map(b => b.textContent.trim())`;
  // the middle of the card as the stage draws it, which a video card fills with its poster
  const RED = `(() => {
    const c = document.querySelector(".stage-card canvas");
    const [r, g, b] = c.getContext("2d").getImageData(c.width / 2, c.height / 2, 1, 1).data;
    return r > 150 && g < 100 && b < 100;
  })()`;
  assert.deepEqual((await until(() => view.evaluate(TABS).then(tabs => tabs.length && tabs), "the tabs")).slice(0, 2), ["Add", "Layers"]);
  assert.equal(await view.evaluate(RED), false);

  const preview = await hub("video", "inspect", id, clip).catch(error => error);
  if (preview instanceof Error) return t.skip(`studio video inspect: ${preview.message.split("\n")[0]}`);
  const before = await hub("load", id, "--with-base");
  await hub("video", "set", id, "500", preview.revision);
  assert.equal((await hub("load", id, "--with-base")).md5, before.md5, "the set leaves project.json's bytes");
  await until(() => view.evaluate(`!!document.querySelector(".ed-video")`), "the video pane");
  assert.deepEqual(await view.evaluate(TABS), []);
  assert.equal(await view.evaluate(`!!document.querySelector(".ed-plates")`), false, "no tools on a video card");
  assert.match(await view.evaluate(`document.querySelector(".ed-video").innerText`), /2\.0 s/);
  assert.equal(await view.evaluate(`[...document.querySelectorAll("button")].find(b => b.textContent.trim() === "Video")?.disabled`), false,
    "the Video button opens WP7's dialog");
  await until(() => view.evaluate(RED), "the poster drawn as the art");
  const out = process.env.CARD_STUDIO_SHOTS;
  if (out) await writeFile(join(out, "wp6-video-wide.png"), Buffer.from((await view.send("Page.captureScreenshot", { format: "png" })).data, "base64"));

  await hub("video", "remove", id, (await hub("video", "get", id)).revision);
  await until(async () => (await view.evaluate(TABS)).includes("Add"), "the layers again");
  await until(async () => !(await view.evaluate(RED)), "the poster gone");
});

// Exact preview runs Ryoku's own QML through `studio render`, which needs a display: the box's
// private weston, so a machine without one skips it. The picture is only looked at, never kept.
test("Exact preview shows the saved revision as Ryoku draws it and leaves no file", { timeout: 300_000 }, async t => {
  if (!process.env.PATH.split(":").some(dir => existsSync(join(dir, "weston")))) return t.skip("no weston here");
  let box;
  try {
    box = await sandbox({ gpu: true });
    box.mockEngine();
  } catch (error) {
    return t.skip(String(error.message).split("\n")[0]);
  }
  t.after(() => box.close());
  const hub = hubOf(box);
  const id = (await hub("create", "--name", "Exact", "--template", "paper")).id;
  const { bus, view } = await launch(t, box);
  await until(async () => (await view.evaluate("document.body?.innerText"))?.includes("Blank canvas"), "the Create section");
  bus.open(`design/${id}`);
  await until(async () => (await view.evaluate(NAME)) === "Exact", "the design");
  assert.equal(await view.evaluate(`document.querySelector(".ed-exact")`), null, "nothing is drawn until asked");
  // an edit not yet saved: Exact preview saves it first and draws that revision
  const before = await hub("load", id, "--with-base");
  await view.click(button("Add text"));
  await view.click(button("More"));
  await view.click(`[...document.querySelectorAll("[role=menuitem]")].find(item => item.textContent === "Exact preview")`);
  await until(async () => { const now = await hub("load", id, "--with-base"); return now.md5 !== before.md5 && now; }, "the edit saved");
  assert.ok((await hub("load", id)).layers.some(l => l.kind === "text"));
  const shown = await until(() => view.evaluate(`(() => {
    const img = document.querySelector(".ed-exact img");
    return img?.complete && img.naturalWidth > 0 && { width: img.naturalWidth, caption: document.querySelector(".ed-exact figcaption").textContent };
  })()`), "the exact picture", 120_000);
  assert.equal(shown.caption, "How your desktop draws it");
  assert.ok(shown.width > 100);
  // beside the card, never over it (it once sat over the stage's corner, on the card)
  assert.ok(await view.evaluate(`document.querySelector(".ed-exact").getBoundingClientRect().left >= document.querySelector(".stage").getBoundingClientRect().right`),
    "the exact picture beside the card");
  assert.deepEqual((await readdir(box.env.XDG_RUNTIME_DIR)).filter(name => name.startsWith("card-studio-editor-")), []);
});
