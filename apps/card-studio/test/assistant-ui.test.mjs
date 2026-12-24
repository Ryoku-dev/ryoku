// The AI chat panel end to end in a sandbox (npm run build first): the real main process, the
// ryoku-hub this worktree builds, and a mock ryoku-ryoni-engine first on PATH that streams a
// proposal in odd fragments. It proposes, previews, applies once, undoes, stops a reply and quits
// mid-reply without leaving the engine running, and takes the proof pictures in two styles
// (CARD_STUDIO_SHOTS=<dir>; synthetic designs only).
import assert from "node:assert/strict";
import { chmod, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import electron from "electron";
import { sandbox } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const screen = "--ozone-override-screen-size=1600,1000";

const MOCK = String.raw`#!/usr/bin/env node
const fs = require("node:fs");
const dir = process.env.MOCK_RYONI;
const mode = process.argv[2];
let input = "";
process.stdin.setEncoding("utf8").on("data", chunk => { input += chunk; }).on("end", () => {
  if (mode === "rpc") {
    const { op } = JSON.parse(input);
    const pi = { id: "pi", enabled: true, installed: true, models: [{ provider: "mock", id: "mock-1", name: "Mock model", default: true }] };
    const answer = op === "harnesses" ? { defaultHarness: "pi", harnesses: [pi], oniHelper: { harnesses: ["ryoni", "pi", "omp", "claude", "codex"], tools: ["card-studio"] } } : {};
    return process.stdout.write(JSON.stringify(answer) + "\n");
  }
  if (mode !== "oni-helper") process.exit(2);
  fs.appendFileSync(dir + "/requests.jsonl", input + "\n");
  fs.writeFileSync(dir + "/pid", String(process.pid));
  const text = JSON.parse(input).messages.at(-1).content;
  if (text.includes("slow")) {
    process.stdout.write('{"delta":"Thinking it over"}\n');
    return setInterval(() => undefined, 1000);
  }
  const edits = [{ op: "add", kind: "shape", src: "shape/circle", as: "sun", fields: { x: 0.5, y: 0.3, color: "#ffcc33" } }];
  const reply = "A warm sun rises above the mark, in the accent's gold.\n" + "\u0060\u0060\u0060studio\n" + JSON.stringify(edits) + "\n\u0060\u0060\u0060";
  const deltas = reply.match(/[\s\S]{1,9}/g).map(delta => JSON.stringify({ delta }));
  const out = ['{"tool":"studio_get","ok":true}', ...deltas, '{"done":true}'].join("\n") + "\n";
  let at = 0;
  const write = () => {
    if (at >= out.length) return;
    const size = 3 + (at % 11);
    process.stdout.write(out.slice(at, at + size));
    at += size;
    setTimeout(write, 3);
  };
  write();
});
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

// the app's page through the DevTools protocol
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

const alive = pid => { try { return process.kill(pid, 0); } catch { return false; } };

test("the AI chat sidebar opens by link and shortcut, proposes, applies once, undoes, stops, quits clean and remembers", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  t.after(() => box.close());
  const hub = async (...args) => {
    const { code, stdout, stderr } = await box.run("ryoku-hub", ["studio", ...args]);
    if (code !== 0) throw new Error(`ryoku-hub studio ${args[0]}: ${stderr}`);
    return JSON.parse(stdout);
  };
  const id = (await hub("create", "--name", "Harbour lights")).id;
  await hub("add", id, "text", "text=Harbour"); // on an empty design the first answer stays by itself
  const before = (await hub("load", id)).layers.length;

  const fakes = join(box.root, "fakes");
  await mkdir(fakes);
  await writeFile(join(fakes, "ryoku-ryoni-engine"), MOCK);
  await chmod(join(fakes, "ryoku-ryoni-engine"), 0o755);
  const engines = [];
  t.after(() => { for (const pid of engines) try { process.kill(pid, "SIGKILL"); } catch { /* gone */ } });
  const engine = async () => {
    const pid = Number(await until(() => readFile(join(fakes, "pid"), "utf8").catch(() => ""), "the engine"));
    engines.push(pid);
    await rm(join(fakes, "pid"));
    return pid;
  };
  const looks = join(box.env.XDG_CONFIG_HOME, "ryoku");
  await mkdir(looks);
  await writeFile(join(looks, "shell.json"), JSON.stringify({ theme: { design: "lithic" } }));

  // Electron on the box's profile with the mock first on PATH; view is its page
  const launch = async (...args) => {
    const child = box.spawn(electron, [screen, "--remote-debugging-port=0", app, ...args],
      { stdio: ["ignore", "pipe", "pipe"], env: { PATH: `${fakes}:${box.env.PATH}`, MOCK_RYONI: fakes } });
    let stderr = "";
    child.stderr.on("data", chunk => { stderr += chunk; });
    const exited = new Promise(done => child.on("exit", code => done(code)));
    const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
    const view = await page(port);
    t.after(() => view.close());
    const quit = async () => {
      child.kill("SIGTERM"); // as a logout would: Electron quits through before-quit
      assert.equal(await Promise.race([exited, sleep(15_000, "still running", { ref: false })]), 0);
    };
    return { view, quit };
  };
  const { view, quit } = await launch("--section", "assistant", "--project", id);
  const panel = () => view.evaluate("document.querySelector('.assistant-sidebar')?.innerText ?? ''");
  const click = label => view.evaluate(`(() => {
    const button = [...document.querySelectorAll('.assistant-sidebar button')].find(b => b.getAttribute('aria-label') === ${JSON.stringify(label)} || b.innerText.trim() === ${JSON.stringify(label)});
    button?.click();
    return !!button && !button.disabled;
  })()`);
  const type = text => view.evaluate(`(() => {
    const field = document.querySelector('.assistant-sidebar textarea');
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(field, ${JSON.stringify(text)});
    field.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  const shots = process.env.CARD_STUDIO_SHOTS;
  const shot = async name => { if (shots) await view.shot(join(shots, `wp8-${name}.png`)); };
  const aside = () => view.evaluate("document.querySelector('.assistant-sidebar')?.getBoundingClientRect().width ?? 0");
  const keys = async () => {
    for (const type of ["rawKeyDown", "keyUp"]) {
      await view.send("Input.dispatchKeyEvent", { type, modifiers: 3, key: "b", code: "KeyB", windowsVirtualKeyCode: 66 });
    }
  };
  const sendWhenReady = async text => {
    await type(text);
    await until(() => click("Send message"), "Send");
  };

  // the assistant deep link opens Design with the sidebar open, on the mock's model
  await until(() => view.evaluate("document.documentElement.dataset.ryokuLook === 'lithic' && !!window.__harnessReady"), "the look");
  await until(async () => (await panel()).includes("What would you like to change?"), "the sidebar");
  await until(() => view.evaluate("document.querySelector('.assistant .choice-select')?.value === 'pi/mock/mock-1'"), "the mock model");
  assert.equal(await view.evaluate("document.querySelector('[data-assistant-toggle]')?.getAttribute('aria-pressed')"), "true");
  assert.equal(await view.evaluate("document.activeElement === document.querySelector('.assistant-sidebar textarea')"), true);
  await view.evaluate("document.activeElement.blur()");
  await shot("lithic-dark-start");
  // a 1300 px window docks the sidebar and leaves Design's own pane under 1050 px: the chat shows once
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1300, height: 800, deviceScaleFactor: 1, mobile: false });
  await until(() => view.evaluate("document.querySelector('.ed-workspace')?.dataset.compact === 'true'"), "the compact pane");
  assert.equal(await view.evaluate("document.querySelectorAll('.assistant').length"), 1, "one chat, not the sidebar and an AI tab");
  assert.equal(await view.evaluate("[...document.querySelectorAll('.ed-pane [role=radio], .ed-pane button')].some(b => b.innerText.trim() === 'AI')"), false);
  await view.send("Emulation.setDeviceMetricsOverride", { width: 1600, height: 1000, deviceScaleFactor: 1, mobile: false });

  // the pressed toggle wears the selected container, and the look's hover layer draws over it. The
  // look's colours land just before, and the rail eases its fill over 100 ms, so wait for it.
  const toggleFill = () => view.evaluate(`(() => {
    const probe = document.body.appendChild(document.createElement("i"));
    probe.style.backgroundColor = "var(--selection)";
    const selected = getComputedStyle(probe).backgroundColor;
    probe.remove();
    const style = getComputedStyle(document.querySelector("[data-assistant-toggle]"));
    return { selected: style.backgroundColor === selected, layer: style.backgroundImage };
  })()`);
  await until(async () => { const fill = await toggleFill(); return fill.selected && fill.layer === "none"; }, "the pressed toggle's fill");
  const toggle = await view.evaluate("(() => { const r = document.querySelector('[data-assistant-toggle]').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()");
  await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: toggle.x, y: toggle.y });
  const hovered = await toggleFill();
  await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 400, y: 600 });
  assert.equal(hovered.selected, true);
  assert.match(hovered.layer, /gradient/);

  // Ctrl+Alt+B closes and opens it; the resizer's start edge widens it toward the page up to
  // Ryoku's side sheet maximum, 400, and the arrow keys move it by 16
  await keys();
  await until(async () => (await aside()) === 0, "the sidebar to close");
  assert.equal(await view.evaluate("document.querySelector('[data-assistant-toggle]').getAttribute('aria-pressed')"), "false");
  await keys();
  assert.equal(await until(aside, "the sidebar to open"), 380);
  const edge = await view.evaluate("(() => { const r = document.querySelector('.assistant-resizer').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()");
  const mouse = (type, x) => view.send("Input.dispatchMouseEvent", { type, x, y: edge.y, button: "left", buttons: type === "mouseReleased" ? 0 : 1, clickCount: 1 });
  await mouse("mousePressed", edge.x);
  await mouse("mouseMoved", edge.x - 60);
  await mouse("mouseMoved", edge.x - 100);
  await mouse("mouseReleased", edge.x - 100);
  await view.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 400, y: 600 });
  assert.equal(await aside(), 400);
  await view.evaluate("document.querySelector('.assistant-resizer').focus()");
  for (const type of ["rawKeyDown", "keyUp"]) {
    await view.send("Input.dispatchKeyEvent", { type, key: "ArrowRight", code: "ArrowRight", windowsVirtualKeyCode: 39 });
  }
  await view.evaluate("document.activeElement.blur()");
  assert.equal(await aside(), 384);
  assert.equal(await view.evaluate("localStorage.getItem('card-studio.assistant.width')"), "384");

  // a proposal streams in pieces, shows its tool step, and nothing reaches the disk yet
  await sendWhenReady("Add a warm sun above the mark");
  await until(async () => (await panel()).includes("This is a preview. Apply it to keep it."), "the proposal");
  const text = await panel();
  assert.match(text, /Checked the layout/);
  assert.match(text, /A warm sun rises above the mark/);
  assert.match(text, /Choose what to keep \(1\)/);
  const [request] = (await readFile(join(fakes, "requests.jsonl"), "utf8")).trim().split("\n").map(line => JSON.parse(line));
  assert.deepEqual(Object.keys(request).sort(), ["harness", "messages", "model", "provider", "tools"]);
  assert.deepEqual(request.tools, { kind: "card-studio", project: id, scope: "card", selected: [] });
  assert.ok(!JSON.stringify(request).includes("Harbour lights"), "the design's name stayed local");
  assert.equal((await hub("load", id)).layers.length, before, "a proposal is not saved");
  await engine();
  await shot("lithic-dark-proposal");

  // Apply is one step on disk, and Undo changes takes it back
  assert.equal(await click("Apply edits"), true);
  const applied = await until(async () => {
    const project = await hub("load", id);
    return project.layers.length === before + 1 && project;
  }, "the applied sun on disk");
  assert.equal(applied.layers.at(-1).src, "shape/circle");
  assert.equal(applied.layers.at(-1).color, "#ffcc33");
  assert.equal(await click("Undo changes"), true);
  await until(async () => (await hub("load", id)).layers.length === before, "the undo on disk");

  // the look follows the desktop live: Material, light
  await writeFile(join(looks, "matugen.json"), JSON.stringify({ mode: "light" }));
  await writeFile(join(looks, "shell.json"), JSON.stringify({ theme: { design: "material" } }));
  await until(() => view.evaluate("document.documentElement.dataset.ryokuLook === 'material' && !document.documentElement.classList.contains('dark')"), "Material light");
  await sendWhenReady("Add a warm sun above the mark");
  await until(async () => (await panel()).includes("This is a preview."), "the second proposal");
  await engine();
  await view.evaluate("document.activeElement.blur()");
  await shot("material-light-proposal");
  assert.equal(await click("Discard"), true);
  assert.equal((await hub("load", id)).layers.length, before, "Discard leaves the design");

  // Stop ends the engine and its reply
  await sendWhenReady("Take it slow");
  const slow = await engine();
  await until(async () => (await panel()).includes("Thinking it over"), "the slow reply");
  await shot("material-light-reply");
  assert.equal(await click("Stop reply"), true);
  await until(() => !alive(slow), "the stopped engine to exit", 5000);
  await until(() => view.evaluate("!!document.querySelector('[aria-label=\"Send message\"]')"), "the panel to settle");
  // right to left, the sidebar and its resizer change sides with the rail
  await view.evaluate("document.querySelector('.app-shell').dir = 'rtl'");
  assert.equal(await view.evaluate("document.querySelector('.assistant-sidebar').getBoundingClientRect().left"), 0);
  await shot("material-light-rtl");
  await view.evaluate("document.querySelector('.app-shell').dir = 'ltr'");

  // closing the window mid-reply leaves no engine behind
  await sendWhenReady("Take it slow again");
  const left = await engine();
  await quit();
  await until(() => !alive(left), "the engine to end with the app", 5000);

  // the next start keeps it open at the width it had
  const again = await launch();
  await until(() => again.view.evaluate("document.querySelector('.assistant-sidebar')?.getBoundingClientRect().width === 384"), "the remembered sidebar");
  // with no design open the first message starts one, and what it draws stays on it
  await until(() => again.view.evaluate("document.querySelector('.assistant-sidebar').innerText.includes('Your message starts a new design.')"), "the no-design caption");
  const place = () => again.view.evaluate("document.querySelector('.activity-rail [aria-current=page]')?.innerText.trim()");
  // the first place follows the look, so it may come a moment after the caption
  await until(async () => (await place()) === "Create", "the first place, Create");
  if (shots) await again.view.shot(join(shots, "wp8-material-light-no-design.png"));
  assert.equal((await hub("list")).length, 1);
  await again.view.evaluate(`(() => {
    const field = document.querySelector('.assistant-sidebar textarea');
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(field, "Add a warm sun");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  await until(() => again.view.evaluate(`(() => {
    const button = document.querySelector('.assistant-sidebar [aria-label="Send message"]');
    if (button?.disabled !== false) return false;
    button.click();
    return true;
  })()`), "Send");
  await until(async () => (await place()) === "Design", "the new design in Design");
  await until(() => again.view.evaluate("document.querySelector('.assistant-sidebar').innerText.includes('On your design')"), "the first picture kept");
  await engine();
  const started = (await hub("list")).find(design => design.id !== id);
  await until(async () => (await hub("load", started.id)).layers.length === 1, "the first picture on disk without a press");
  // below 1050 px it steps aside for the side pane's AI tab, and stays open there
  await again.view.send("Emulation.setDeviceMetricsOverride", { width: 1000, height: 800, deviceScaleFactor: 1, mobile: false });
  await until(() => again.view.evaluate("!document.querySelector('.assistant-sidebar')"), "the sidebar to step aside");
  assert.equal(await again.view.evaluate("document.querySelector('[data-assistant-toggle]').getAttribute('aria-pressed')"), "true");
  await again.quit();

  // in Design below 1050 px the chat is the pane's AI tab; leaving the tab closes it, the rail button opens it again
  const narrow = await launch("--section", "design", "--project", id);
  await narrow.view.send("Emulation.setDeviceMetricsOverride", { width: 1000, height: 800, deviceScaleFactor: 1, mobile: false });
  const pressed = () => narrow.view.evaluate("document.querySelector('[data-assistant-toggle]').getAttribute('aria-pressed')");
  await until(() => narrow.view.evaluate(`!!document.querySelector(".ed-pane .assistant") && [...document.querySelectorAll(".ed-pane [role=tab]")].some(b => b.textContent.trim() === "AI" && b.getAttribute("aria-selected") === "true")`), "the AI tab");
  assert.equal(await narrow.view.evaluate("!document.querySelector('.assistant-sidebar')"), true);
  await narrow.view.evaluate(`[...document.querySelectorAll(".ed-pane [role=tab]")].find(b => b.textContent.trim() === "Layers").click()`);
  await until(async () => (await pressed()) === "false" && await narrow.view.evaluate(`![...document.querySelectorAll(".ed-pane [role=tab]")].some(b => b.textContent.trim() === "AI")`), "the chat closed with the tab");
  await narrow.view.evaluate("document.querySelector('[data-assistant-toggle]').click()");
  await until(() => narrow.view.evaluate(`!!document.querySelector(".ed-pane .assistant")`), "the AI tab again");
  await until(() => narrow.view.evaluate(`document.querySelector(".ed-pane .assistant-log")?.innerText.includes("Add a warm sun above the mark")`), "the design's own conversation after two restarts");
  await narrow.quit();
});
