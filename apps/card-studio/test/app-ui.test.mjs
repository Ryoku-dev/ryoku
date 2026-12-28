// The real main process in a sandbox (scripts/sandbox.mjs): npm run build first, then npm run
// test:ui. Electron draws with SwiftShader on the headless platform (nothing reaches the desktop),
// ryoku-hub is the one this worktree builds, and the shell bus is a fake socket in the box's
// private XDG_RUNTIME_DIR.
import assert from "node:assert/strict";
import { once } from "node:events";
import { chmod, mkdir, readdir, readFile, rename, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import electron from "electron";
import { sandbox } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const screen = "--ozone-override-screen-size=1600,1000";

async function boxed(t) {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const hub = async (...args) => {
    const { code, stdout, stderr } = await box.run("ryoku-hub", ["studio", ...args]);
    if (code !== 0) throw new Error(`ryoku-hub studio ${args[0]}: ${stderr}`);
    return JSON.parse(stdout);
  };
  return { box, hub };
}

// a clipboard holding text and two pictures, as wl-paste reports and hands them out
async function fakeClipboard(box) {
  const dir = join(box.root, "fakes");
  await mkdir(dir);
  await writeFile(join(dir, "wl-paste"), `#!/bin/sh
case "$*" in
  --list-types) printf 'text/plain\nimage/png\nimage/gif\n' ;;
  "--type image/gif") printf 'GIF89a moving' ;;
  "--type image/png") printf 'PNG still' ;;
  *) exit 1 ;;
esac
`);
  await chmod(join(dir, "wl-paste"), 0o755);
  return `${dir}:${box.env.PATH}`;
}

async function until(read, what, ms = 15_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await read();
    if (value) return value;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(100);
  }
}

// a page of the app through the DevTools protocol
async function page(port) {
  const pages = await until(async () => {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    return list.find(item => item.type === "page" && item.url.startsWith("studio://app/"));
  }, "the window");
  const socket = new WebSocket(pages.webSocketDebuggerUrl);
  await new Promise((done, fail) => { socket.onopen = done; socket.onerror = fail; });
  const waiting = new Map();
  let next = 0;
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    waiting.get(message.id)?.(message);
    waiting.delete(message.id);
  };
  const send = (method, params) => new Promise(done => {
    const id = ++next;
    waiting.set(id, done);
    socket.send(JSON.stringify({ id, method, params }));
  });
  return {
    send,
    evaluate: expression => send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true })
      .then(message => message.result?.result?.value),
    close: () => socket.close(),
  };
}

// a stand-in for the ryoku-shell daemon: records what the app says and sends it commands
function fakeBus(path) {
  const lines = [];
  let conn;
  const server = createServer(socket => {
    // card-facts joins the bus as a second client (Your card's facts): commands go to the studio one
    let buffer = "";
    socket.setEncoding("utf8");
    socket.on("data", chunk => {
      buffer += chunk;
      for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
        const line = buffer.slice(0, end);
        if (/^bus \{[^}]*"client":"studio"/.test(line)) conn = socket;
        lines.push(line);
        buffer = buffer.slice(end + 1);
      }
    });
    socket.write(JSON.stringify({ op: "hello", v: 1, topics: [], methods: [] }) + "\n");
  });
  server.listen(path);
  return { lines, send: message => conn.write(JSON.stringify(message) + "\n"), close: () => server.close() };
}

test("Card Studio lists designs, follows the bus and a second launch, pastes, and saves before it quits", { timeout: 300_000 }, async t => {
  const { box, hub } = await boxed(t);
  const first = (await hub("create", "--name", "First design")).id;
  await hub("create", "--name", "Second design");
  const bus = fakeBus(join(box.env.XDG_RUNTIME_DIR, "ryoku-shell.sock"));
  t.after(() => bus.close());

  const child = box.spawn(electron, [screen, "--remote-debugging-port=0", app],
    { stdio: ["ignore", "pipe", "pipe"], env: { PATH: await fakeClipboard(box) } });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const exited = new Promise(done => child.on("exit", code => done(code)));
  const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
  const view = await page(port);
  t.after(() => view.close());
  const text = () => view.evaluate("document.body.innerText");

  // a cold start shows Create with the shelf of designs from the real ryoku-hub, and all of them behind it
  await until(async () => (await text())?.includes("Your designs"), "the Create section");
  const dialog = () => view.evaluate(`document.querySelector("[role=dialog]")?.innerText ?? ""`);
  await until(() => view.evaluate(`!!([...document.querySelectorAll("button")].find(b => /^Show all/.test(b.textContent.trim()))?.click(), true)`), "Show all");
  await until(async () => (await dialog()).includes("Second design"), "the designs list");
  assert.match(await dialog(), /First design/);
  await view.evaluate(`[...document.querySelectorAll("[role=dialog] button")].find(b => b.textContent.trim() === "Close").click()`);
  await until(async () => !(await dialog()), "the designs dialog closed");

  // the bus serves once the window passed the WebGL2 check (SwiftShader here) and showed
  await until(() => bus.lines.length >= 2, "the bus handshake");
  assert.equal(await view.evaluate("document.visibilityState"), "visible");
  // Electron's own File, Edit, View bar is not on it: the page is all of the window
  assert.equal(await view.evaluate("outerHeight - innerHeight"), 0);
  // half of a tall screen: the stage is the card's shape, so the name sits right under the card
  await view.send("Emulation.setDeviceMetricsOverride", { width: 960, height: 1155, deviceScaleFactor: 1, mobile: false });
  await until(() => view.evaluate(`(() => { const { width, height } = document.querySelector(".flow-sample-card").getBoundingClientRect(); return Math.abs(height / width - 880 / 630) < 0.01; })()`), "a stage no taller than its card");
  await view.send("Emulation.clearDeviceMetricsOverride");
  assert.match(bus.lines[0], /^bus \{"v":1,"client":"studio","pid":\d+\}$/);
  assert.deepEqual(JSON.parse(bus.lines[1]), { op: "serve", targets: ["studio"] });
  bus.send({ op: "cmd", id: 7, target: "studio", fn: "open", args: [`design/${first}`] });
  await until(() => bus.lines.some(line => line.includes('"id":7')), "the bus answer");
  assert.deepEqual(JSON.parse(bus.lines.find(line => line.includes('"id":7'))), { op: "done", id: 7, ok: true, result: "" });
  const nameField = "document.querySelector('input[aria-label=\"Design name\"]')?.value";
  await until(async () => (await view.evaluate(nameField)) === "First design", "Design with the opened design");

  // a second launch hands its section to this window and leaves
  const second = box.spawn(electron, [screen, app, "--section", "binder"], { stdio: "ignore" });
  assert.equal(await new Promise(done => second.on("exit", done)), 0);
  await until(async () => (await text())?.includes("A place for your friends"), "the Binder from the second launch");

  // a design file opened in a file manager arrives the same way and opens as a design of one's own
  const file = join(box.root, "traded.ryokuproject");
  await hub("export-project", first, file);
  const before = (await hub("list")).length;
  const third = box.spawn(electron, [screen, app, file], { stdio: "ignore" });
  assert.equal(await new Promise(done => third.on("exit", done)), 0);
  await until(async () => (await hub("list")).length === before + 1, "the opened design file");
  await until(async () => (await text())?.includes("is now one of your designs"), "word that it is theirs now");

  bus.send({ op: "cmd", id: 8, target: "studio", fn: "open", args: [`design/${first}`] });
  await until(async () => (await view.evaluate(nameField)) === "First design", "Design again");

  // an outside edit while nothing is unsaved comes straight in
  await hub("rename", first, "Renamed outside");
  await until(async () => (await view.evaluate(nameField)) === "Renamed outside", "the outside rename");

  // a local edit, then closing the window: the app saves before it quits
  await view.evaluate(`(() => {
    const input = document.querySelector('input[aria-label="Design name"]');
    input.focus();
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, "Saved on quit");
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.blur(); // the name is the design's once typing ends, as the QML's editingFinished
  })()`);
  // the copied picture's own bytes, the moving kind first, in a file only this run can read
  const pasted = await view.evaluate("window.studio.invoke('studio:files:paste')");
  assert.equal(pasted.ok, true, JSON.stringify(pasted));
  assert.equal(pasted.value[0].kind, "picture");
  assert.match(pasted.value[0].file, new RegExp(`^${box.env.XDG_RUNTIME_DIR}/card-studio-paste-\\w+/[0-9a-f-]{36}\\.gif$`));
  assert.equal(await readFile(pasted.value[0].file, "utf8"), "GIF89a moving");

  child.kill("SIGTERM"); // a logout or `kill`: Electron quits through before-quit, as Ctrl+Q would
  assert.equal(await Promise.race([exited, sleep(15_000, "still running", { ref: false })]), 0);
  assert.equal((await hub("load", first)).name, "Saved on quit");
  assert.deepEqual((await readdir(box.env.XDG_RUNTIME_DIR)).filter(name => name.startsWith("card-studio-paste-")), []);
});

test("without WebGL2 Card Studio exits 78 before it joins the bus", { timeout: 120_000 }, async t => {
  const { box } = await boxed(t);
  const bus = fakeBus(join(box.env.XDG_RUNTIME_DIR, "ryoku-shell.sock"));
  t.after(() => bus.close());
  const child = box.spawn(electron, [screen, "--disable-webgl", app], { stdio: ["ignore", "ignore", "pipe"] });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const [code] = await once(child, "exit");
  assert.equal(code, 78, stderr);
  assert.match(stderr, /no WebGL2/);
  assert.deepEqual(bus.lines, []);
});

// the desktop's language as the settings daemon writes it: a whole file renamed over shell.json
async function speak(box, language) {
  const dir = join(box.env.XDG_CONFIG_HOME, "ryoku");
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, "shell.json.part"), JSON.stringify({ language }));
  await rename(join(dir, "shell.json.part"), join(dir, "shell.json"));
}

test("Card Studio speaks the desktop's language and follows a change with no restart", { timeout: 120_000 }, async t => {
  const { box } = await boxed(t);
  // Ryoku's shipped table plus an Arabic row, in a catalogue folder of the box's own (RYOKU_I18N_DIR)
  const catalogue = join(box.root, "i18n");
  await mkdir(catalogue);
  const langsTable = JSON.parse(await readFile(join(app, "../../ryoku/i18n/langs.json"), "utf8"));
  langsTable.languages.push({ code: "ar", name: "Arabic", native: "العربية", dir: "rtl" });
  await writeFile(join(catalogue, "langs.json"), JSON.stringify(langsTable));
  await writeFile(join(catalogue, "es.json"), JSON.stringify({ Design: "Diseño", Assistant: "Asistente", Places: "Lugares" }));
  await writeFile(join(catalogue, "ar.json"), JSON.stringify({ Design: "تصميم" }));
  await speak(box, "Español");
  const child = box.spawn(electron, [screen, "--remote-debugging-port=0", app],
    { stdio: ["ignore", "pipe", "pipe"], env: { RYOKU_I18N_DIR: catalogue } });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const exited = new Promise(done => child.on("exit", code => done(code)));
  const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
  const view = await page(port);
  t.after(() => view.close());
  const spoken = () => view.evaluate("`${document.documentElement.lang} ${document.documentElement.dir}`");
  // the rail's name, then its words: each section's title and the assistant's
  const rail = () => view.evaluate(`(() => {
    const nav = document.querySelector(".activity-rail");
    return nav && [nav.getAttribute("aria-label"), ...Array.from(nav.querySelectorAll(".rail-action span"), span => span.textContent)];
  })()`);

  await until(async () => (await spoken()) === "es ltr", "the page in Spanish");
  await until(async () => {
    const [name, ...words] = await rail() ?? [];
    return name === "Lugares" && words.includes("Diseño") && words.includes("Asistente") && words.includes("Create");
  }, "the rail in Spanish, a word the catalogue lacks in English");
  await speak(box, "العربية");
  await until(async () => (await spoken()) === "ar rtl", "the page in Arabic, right to left");
  await until(async () => (await rail())?.includes("تصميم"), "the rail in Arabic");
  // the rail sits at the right now, so its tooltips open to the left: inline-end, as Base UI sees it
  const [x, y] = await view.evaluate(`(() => {
    const box = document.querySelector(".activity-rail .rail-action").getBoundingClientRect();
    return [box.x + box.width / 2, box.y + box.height / 2];
  })()`);
  await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x, y });
  const tip = await until(() => view.evaluate(`(() => {
    const tip = document.querySelector("[role=tooltip]");
    const button = document.querySelector(".activity-rail .rail-action").getBoundingClientRect();
    return tip && { side: tip.dataset.side, gap: button.left - tip.getBoundingClientRect().right };
  })()`), "a rail tooltip");
  assert.equal(tip.side, "inline-end");
  assert.ok(tip.gap >= 0, `the tooltip overlaps the rail by ${-tip.gap} px`);

  child.kill("SIGTERM");
  assert.equal(await Promise.race([exited, sleep(15_000, "still running", { ref: false })]), 0);
});

test("a shot speaks the language and catalogue it is handed", { timeout: 120_000 }, async t => {
  const { box } = await boxed(t);
  // a language only this catalogue has, so the installed /usr/share/ryoku/i18n cannot answer for it
  const catalogue = join(box.root, "i18n");
  await mkdir(catalogue);
  await writeFile(join(catalogue, "langs.json"), JSON.stringify({ languages: [{ code: "xx", name: "Test", native: "Test" }] }));
  // shot.mjs boxes itself again in here, as it does when run from a terminal
  const out = join(box.root, "shell.png");
  const { code, stdout, stderr } = await box.run(process.execPath, [join(app, "scripts/shot.mjs"), "#/", out, "--size", "960x600"],
    { env: { LANG: "xx_XX.UTF-8", RYOKU_I18N_DIR: catalogue } });
  assert.equal(code, 0, stderr);
  assert.equal(JSON.parse(stdout.trim().split("\n").at(-1)).lang, "xx");
});

test("parity's own main answers the words its pages ask for", { timeout: 120_000 }, async t => {
  const { box } = await boxed(t);
  // parity.mjs builds its own main, and every page asks studio:words:get as it loads
  const file = join(box.root, "_kinds.web.json");
  const { code, stderr } = await box.run(electron, ["--force-device-scale-factor=1", join(app, "scripts/parity.mjs")],
    { env: { CARD_STUDIO_PARITY: JSON.stringify({ projects: [{ name: "_kinds", file }] }) } });
  assert.equal(code, 0, stderr);
  assert.ok(JSON.parse(await readFile(file, "utf8")).layers.length, "the harness made the fixture's project");
  assert.doesNotMatch(stderr, /No handler registered/);
});
