// The real main process in a throwaway root: npm run build first, then npm run test:ui.
// Electron runs on the headless platform (nothing reaches the desktop), ryoku-hub is the real
// one, and the shell bus is a fake socket in a temporary XDG_RUNTIME_DIR.
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { mkdtemp, mkdir, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import electron from "electron";

const app = join(import.meta.dirname, "..");
// no GPU: its process outlives the app and would write driver caches into the deleted root
const headless = ["--ozone-platform=headless", "--ozone-override-screen-size=1600,1000", "--disable-gpu"];
const hasHub = (() => { try { execFileSync("ryoku-hub", ["studio", "help"]); return true; } catch { return false; } })();

async function root(t) {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-ui-"));
  // Electron's helper processes can still write for a moment after the app has exited
  t.after(() => sleep(500).then(() => rm(dir, { recursive: true, force: true, maxRetries: 3 })));
  const env = { ...process.env, HOME: dir, XDG_CONFIG_HOME: join(dir, "config"), XDG_DATA_HOME: join(dir, "data"),
    XDG_STATE_HOME: join(dir, "state"), XDG_CACHE_HOME: join(dir, "cache"), XDG_RUNTIME_DIR: join(dir, "run"), TMPDIR: dir };
  delete env.ELECTRON_RUN_AS_NODE;
  await mkdir(env.XDG_RUNTIME_DIR, { mode: 0o700 });
  const hub = (...args) => JSON.parse(execFileSync("ryoku-hub", ["studio", ...args], { env, encoding: "utf8" }));
  return { dir, env, hub };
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
  return {
    evaluate: expression => new Promise(done => {
      const id = ++next;
      waiting.set(id, message => done(message.result?.result?.value));
      socket.send(JSON.stringify({ id, method: "Runtime.evaluate", params: { expression, returnByValue: true, awaitPromise: true } }));
    }),
    close: () => socket.close(),
  };
}

// a stand-in for the ryoku-shell daemon: records what the app says and sends it commands
function fakeBus(path) {
  const lines = [];
  let conn;
  const server = createServer(socket => {
    conn = socket;
    let buffer = "";
    socket.setEncoding("utf8");
    socket.on("data", chunk => {
      buffer += chunk;
      for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
        lines.push(buffer.slice(0, end));
        buffer = buffer.slice(end + 1);
      }
    });
    socket.write(JSON.stringify({ op: "hello", v: 1, topics: [], methods: [] }) + "\n");
  });
  server.listen(path);
  return { lines, send: message => conn.write(JSON.stringify(message) + "\n"), close: () => server.close() };
}

test("Card Studio lists designs, follows the bus and a second launch, and saves before it quits", { skip: !hasHub && "needs ryoku-hub on PATH", timeout: 120_000 }, async t => {
  const { env, hub } = await root(t);
  const first = hub("create", "--name", "First design").id;
  hub("create", "--name", "Second design");
  const bus = fakeBus(join(env.XDG_RUNTIME_DIR, "ryoku-shell.sock"));
  t.after(() => bus.close());

  const child = spawn(electron, [...headless, "--remote-debugging-port=0", app], { env, stdio: ["ignore", "pipe", "pipe"] });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const exited = new Promise(done => child.on("exit", code => done(code)));
  t.after(() => child.kill());
  const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
  const view = await page(port);
  t.after(() => view.close());
  const text = () => view.evaluate("document.body.innerText");

  // a cold start shows Create with both designs from the real ryoku-hub
  await until(async () => (await text())?.includes("Second design"), "the designs list");
  assert.match(await text(), /First design/);

  // the bus: handshake, serve, then `ryoku-shell studio open design/<id>`
  await until(() => bus.lines.length >= 2, "the bus handshake");
  assert.match(bus.lines[0], /^bus \{"v":1,"client":"studio","pid":\d+\}$/);
  assert.deepEqual(JSON.parse(bus.lines[1]), { op: "serve", targets: ["studio"] });
  bus.send({ op: "cmd", id: 7, target: "studio", fn: "open", args: [`design/${first}`] });
  await until(() => bus.lines.some(line => line.includes('"id":7')), "the bus answer");
  assert.deepEqual(JSON.parse(bus.lines.find(line => line.includes('"id":7'))), { op: "done", id: 7, ok: true, result: "" });
  const nameField = "document.querySelector('.placeholder-field input')?.value";
  await until(async () => (await view.evaluate(nameField)) === "First design", "Design with the opened design");

  // a second launch hands its section to this window and leaves
  const second = spawn(electron, [...headless, app, "--section", "import"], { env, stdio: "ignore" });
  assert.equal(await new Promise(done => second.on("exit", done)), 0);
  await until(async () => (await text())?.includes("friends' cards"), "Import from the second launch");
  bus.send({ op: "cmd", id: 8, target: "studio", fn: "open", args: ["design"] });
  await until(async () => (await view.evaluate(nameField)) === "First design", "Design again");

  // an outside edit while nothing is unsaved comes straight in
  hub("rename", first, "Renamed outside");
  await until(async () => (await view.evaluate(nameField)) === "Renamed outside", "the outside rename");

  // a local edit, then closing the window: the app saves before it quits
  await view.evaluate(`(() => {
    const input = document.querySelector('.placeholder-field input');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, "Saved on quit");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  child.kill("SIGTERM"); // a logout or `kill`: Electron quits through before-quit, as Ctrl+Q would
  assert.equal(await Promise.race([exited, sleep(15_000, "still running", { ref: false })]), 0);
  assert.equal(hub("load", first).name, "Saved on quit");
});

test("--job runs headless and answers with JSON", { timeout: 60_000 }, async t => {
  const { env } = await root(t);
  const child = spawn(electron, [...headless, app, "--job", "{}"], { env, stdio: ["ignore", "pipe", "ignore"] });
  let stdout = "";
  child.stdout.on("data", chunk => { stdout += chunk; });
  assert.equal(await new Promise(done => child.on("exit", done)), 1);
  assert.deepEqual(JSON.parse(stdout.trim().split("\n").at(-1)), { error: "Bake jobs arrive with the renderer core." });
});
