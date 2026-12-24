// Share and Badge in the real main process (scripts/sandbox.mjs, npm run build first,
// then npm run test:ui). ryoku-hub is a stand-in that logs what the app asked and answers the
// card and badge verbs, wl-copy and ryoku-shell are fakes too: nothing is uploaded, no account is
// touched, nothing reaches the desktop. SHOTS=<dir> also saves a picture of each place at 960 x 540.
import assert from "node:assert/strict";
import { chmod, mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import electron from "electron";
import { sandbox } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const screen = "--ozone-override-screen-size=1600,1000";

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
  const target = await until(async () => {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    return list.find(item => item.type === "page" && item.url.startsWith("studio://app/"));
  }, "the window");
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done, fail) => { socket.onopen = done; socket.onerror = fail; });
  const waiting = new Map();
  let next = 0;
  socket.onmessage = event => { const m = JSON.parse(event.data); waiting.get(m.id)?.(m); waiting.delete(m.id); };
  const send = (method, params) => new Promise(done => { const id = ++next; waiting.set(id, done); socket.send(JSON.stringify({ id, method, params })); });
  return {
    send,
    evaluate: expression => send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }).then(m => m.result?.result?.value),
    close: () => socket.close(),
  };
}

// a ryoku-hub that answers the card and badge verbs from files in its own folder and falls
// through to this worktree's real one for the rest
async function fakes(box) {
  const dir = join(box.root, "fakes");
  await mkdir(dir);
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "${dir}/log"
status() { echo "{\\"request\\":\\"req-code\\",\\"badge\\":{\\"role\\":\\"tester\\",\\"login\\":\\"ada\\",\\"issuer\\":\\"neur0map\\",\\"issued\\":\\"2026-01-02\\"},\\"design\\":null,\\"worn\\":null}"; }
case "$1 $2" in
  "studio worn") [ -f "${dir}/worn" ] && echo "{\\"live\\":{\\"id\\":\\"$(cat "${dir}/worn")\\",\\"name\\":\\"Fox card\\"}}" || echo '{"live":null}' ;;
  "studio video") if [ "$3" = get ] && [ -f "${dir}/video-fails" ]; then echo '{"error":"damaged"}'; exit 1; elif [ "$3" = get ] && [ -f "${dir}/video" ]; then echo '{"revision":"0123456789ab","durationMs":2000,"width":720,"height":1280,"posterMs":0}'; else PATH="$REAL_PATH" exec ryoku-hub "$@"; fi ;;
  "studio render") printf 'FAKEPNG' > "$4"; echo '{"problems":[]}' ;;
  "cards render") printf 'FAKEPNG' > "$5"; echo "{\\"file\\":\\"$5\\"}" ;;
  "cards copy") echo '{"copied":true}' ;;
  "badge status") status ;;
  "profile get") cat "${dir}/profile.json" 2>/dev/null || echo '{"text":{"name":"Ada"},"style":"mono"}' ;;
  "profile reset") echo '{}' > "${dir}/profile.json"; echo '{}' ;;
  "profile set") echo '{}' ;;
  "design check") echo '{"ok":true,"files":[1,2,3],"bytes":1234,"design":{"name":"Fox"}}' ;;
  *) PATH="$REAL_PATH" exec ryoku-hub "$@" ;;
esac
`);
  await mkdir(join(dir, "pack"));
  await writeFile(join(dir, "pack", "art.png"), Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg==", "base64"));
  await writeFile(join(dir, "wl-copy"), `#!/bin/sh\necho "wl-copy $*" >> "${dir}/log"\n`);
  await writeFile(join(dir, "ryoku-shell"), `#!/bin/sh\necho "ryoku-shell $*" >> "${dir}/log"\n`);
  // the card reads this machine's specs through these two; a journey must never show them
  await writeFile(join(dir, "ryoku-sysinfo"), "#!/bin/sh\nprintf 'Mira\\nhost\\nKite\\nx86_64\\n6.19\\nsh\\nSample CPU\\n2C / 4T\\nSample GPU\\n\\n1 / 8 GB\\n10\\n10 / 128 GB\\n7\\n2h\\n916\\n1280x720\\n60 Hz\\n'\n");
  await writeFile(join(dir, "ryoku-profile-stats"), "#!/bin/sh\nprintf '0 0\\n0 0\\n'\n");
  for (const name of ["ryoku-hub", "wl-copy", "ryoku-shell", "ryoku-sysinfo", "ryoku-profile-stats"]) await chmod(join(dir, name), 0o755);
  return { dir, log: async () => (await readFile(join(dir, "log"), "utf8").catch(() => "")).trim().split("\n") };
}

async function launch(t, { section, project, style, mode, open = true, worn = false, setup }) {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const fake = await fakes(box);
  const pictures = join(box.root, "pictures");
  await mkdir(pictures);
  if (style) {
    await mkdir(join(box.env.XDG_CONFIG_HOME, "ryoku"), { recursive: true });
    await writeFile(join(box.env.XDG_CONFIG_HOME, "ryoku", "shell.json"), JSON.stringify({ theme: { design: style } }));
    if (mode) await writeFile(join(box.env.XDG_CONFIG_HOME, "ryoku", "matugen.json"), JSON.stringify({ mode }));
  }
  let id = project;
  if (!id) {
    const made = await box.run("ryoku-hub", ["studio", "create", "--name", "Fox card"]);
    id = JSON.parse(made.stdout).id;
  }
  if (setup) await setup(box, id, fake);
  // a worn design is one the fake hub answers `studio worn` with; a file named video gives it a video
  if (worn) await writeFile(join(fake.dir, "worn"), id);
  // `share` alone shares what this PC shows as its card: the worn design, or the classic card
  const args = [screen, "--remote-debugging-port=0", app, "--section", section, ...(section === "share" || !open ? [] : ["--project", id])];
  const child = box.spawn(electron, args, {
    stdio: ["ignore", "pipe", "pipe"],
    env: { PATH: `${fake.dir}:${box.env.PATH}`, REAL_PATH: box.env.PATH, XDG_PICTURES_DIR: pictures },
  });
  let stderr = "";
  child.stderr.on("data", chunk => { stderr += chunk; });
  const port = await until(() => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(stderr)?.[1], "DevTools");
  const view = await page(port);
  t.after(() => view.close());
  await view.send("Emulation.setDeviceMetricsOverride", { width: 960, height: 540, deviceScaleFactor: 1, mobile: false });
  // the integrator registers these areas; until then this file has nothing to drive
  const registered = await view.evaluate("window.studio.invoke('studio:share:state').then(() => true, () => false)");
  if (!registered) {
    t.skip("studio:share:state is not registered in electron/ipc/index.mts yet");
    return null;
  }
  const api = {
    box, fake, view, pictures,
    text: () => view.evaluate("document.body.innerText"),
    has: async re => re.test(await api.text() ?? ""),
    wait: (re, what) => until(() => api.has(re), what ?? String(re)),
    click: label => view.evaluate(`(() => {
      const hit = [...document.querySelectorAll("button, [role=checkbox], [role=switch]")].find(el =>
        (el.getAttribute("aria-label") || el.innerText || "").trim() === ${JSON.stringify(label)});
      if (!hit) return false;
      hit.click();
      return true;
    })()`).then(ok => assert.ok(ok, `no control named ${label}`)),
    // a control that is there and not disabled, as a person waits for it
    enabled: label => until(() => view.evaluate(`(() => {
      const hit = [...document.querySelectorAll("button")].find(el => (el.getAttribute("aria-label") || el.innerText || "").trim() === ${JSON.stringify(label)});
      return !!hit && !hit.disabled;
    })()`), `${label} to be ready`),
    type: (label, value) => view.evaluate(`(() => {
      const input = document.querySelector('input[aria-label=${JSON.stringify(label)}]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, ${JSON.stringify(value)});
      input.dispatchEvent(new Event("input", { bubbles: true }));
    })()`),
    shot: async (name, file = `wp10b-${name}.png`) => {
      if (!process.env.SHOTS) return;
      await view.evaluate("new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))");
      const { result } = await view.send("Page.captureScreenshot", { format: "png" });
      await writeFile(join(process.env.SHOTS, file), Buffer.from(result.data, "base64"));
    },
    overflow: () => view.evaluate(`(() => { const main = document.querySelector("main.section"); return main.scrollWidth <= main.clientWidth; })()`),
    kill: () => child.kill("SIGTERM"),
  };
  return api;
}

const stem = path => path.split("/").at(-1);

test("Share: the classic card is drawn once, copied and saved as that very file, and its reset has an undo", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "share" });
  if (!ui) return;
  await ui.wait(/Share your card/, "the dialog");
  assert.ok(!/Trade the design/.test(await ui.text()), "the classic card holds no design to trade");
  assert.ok(await ui.overflow(), "nothing cut off at 960 x 540");

  await ui.enabled("Copy");
  await ui.click("Copy");
  await ui.wait(/Picture copied\. Send the original/, "the copy result");
  const drawn = async kind => (await ui.fake.log()).filter(line => line.startsWith(`cards render own ${kind} `)).map(line => line.split("own ")[1].replace(`${kind} `, ""));
  const [still, ...again] = await drawn("still");
  assert.deepEqual(again, [], "what shows and what is copied is one drawing");
  assert.match(still, /\/card-studio-share-\w+\/[^/]+\.png$/);
  assert.ok((await ui.fake.log()).includes(`cards copy ${still}`));
  await ui.shot("share-lithic");

  await ui.click("Moving GIF");
  await until(async () => (await drawn("moving")).length === 1, "the moving drawing");
  await ui.click("Save");
  await ui.wait(/Saved to /, "the save result");
  const saved = await readdir(ui.pictures);
  assert.deepEqual(saved, [stem((await drawn("moving"))[0])]);
  assert.equal(await readFile(join(ui.pictures, saved[0]), "utf8"), "FAKEPNG");
  await ui.click("Close");

  await ui.click("Reset the classic card");
  await ui.wait(/Reset the classic card\?/, "the question");
  await ui.click("Reset the card");
  await ui.wait(/The classic card is as Ryoku shipped it/, "the reset");
  assert.ok((await ui.fake.log()).includes("profile reset"));
  await ui.view.evaluate(`[...document.querySelectorAll(".toast button")].find(b => b.innerText.trim() === "Undo").click()`);
  await ui.wait(/back as it was/, "the undo");
  assert.ok((await ui.fake.log()).includes('profile set text.name=Ada style="mono"'));
  ui.kill();
});

test("Badge: activate and load a design folder, and no owner tools show", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "badge" });
  if (!ui) return;
  // Your card hosts the Badge tab: the `badge` link opens it
  await ui.wait(/Your request code/, "the Badge tab");
  await ui.wait(/Tester/, "the badge");
  assert.ok(!/Owner tools/.test(await ui.text()), "owner tools are gone");
  await ui.type("Badge activation code", "code-123");
  await ui.click("Activate");
  await until(async () => (await ui.fake.log()).includes("badge activate code-123"), "badge activate");
  // the design folder is for a few, so it waits folded
  assert.ok(!/Load design folder/.test(await ui.text()));
  await ui.view.evaluate(`[...document.querySelectorAll("summary")].find(el => el.innerText.trim() === "Design folder").click()`);
  await ui.click("Load design folder");
  await ui.shot("badge-lithic");
  ui.kill();
});

// G25: nothing is cut off or out of reach at 960 x 540, in the two looks that differ most. Each
// place is its own subtest, so its box closes before the next opens (four boxes at most at once).
test("960 x 540 in Lithic dark and Material light: Share and Badge", { timeout: 900_000, skip: !process.env.SHOTS }, async t => {
  for (const [style, mode] of [["lithic", "dark"], ["material", "light"]]) for (const section of ["share", "badge"]) {
    await t.test(`${section} in ${style} ${mode}`, async sub => {
      const ui = await launch(sub, { section, style, mode });
      if (!ui) return;
      await ui.wait(section === "badge" ? /Tester/ : /Share your card/, section);
      await until(() => ui.view.evaluate(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(style)} && document.documentElement.classList.contains("dark") === ${mode === "dark"}`), `${style} ${mode}`);
      assert.ok(await ui.overflow(), `${section} scrolls sideways in ${style} ${mode}`);
      // every control sits inside the window's width, and the page itself never scrolls sideways
      assert.deepEqual(await ui.view.evaluate(`[...document.querySelectorAll("main button, main input")].filter(el => el.offsetWidth && el.getBoundingClientRect().right > innerWidth + 1).map(el => el.innerText || el.getAttribute("aria-label"))`), [], `${section} ${style} ${mode}`);
      await ui.shot(section, `final-g25-${section}-${style}-${mode}.png`);
      ui.kill();
    });
  }
});

// test/share-real-ui.test.mjs reads the clip out of a real PNG; here the dialog is driven for one
test("a worn video design is one signed PNG, and a video that cannot be checked closes every way out", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "share", worn: true, setup: (box, id, fake) => writeFile(join(fake.dir, "video"), "1") });
  if (!ui) return;
  await ui.wait(/In their Binder the video plays, with its sound/, "the clip words");
  assert.ok(!(await ui.has(/Moving GIF/)), "a video card is never a GIF");
  assert.equal(await ui.view.evaluate("document.querySelector('.activity-rail [aria-current=page]')?.innerText.trim()"), "Your card");
  await ui.enabled("Copy");
  await ui.click("Copy");
  await ui.wait(/PNG file copied/, "the copy result");
  assert.match((await ui.fake.log()).find(line => line.startsWith("studio render ")), /\/Fox card\.png --base [0-9a-f]{32}$/);
  await ui.shot("share-video");
  ui.kill();

  const broken = await launch(t, { section: "share", worn: true, setup: (box, id, fake) => writeFile(join(fake.dir, "video-fails"), "1") });
  if (!broken) return;
  await broken.wait(/The saved video could not be verified/, "the refusal");
  assert.equal(await broken.view.evaluate(`[...document.querySelectorAll("[role=dialog] button")].filter(b => /^(Copy|Save)$/.test(b.innerText.trim()) && b.offsetWidth && !b.disabled).length`), 0);
  broken.kill();
});

test("a worn design with a song says the song goes with it, and puts its code where the person chose", { timeout: 240_000 }, async t => {
  const ui = await launch(t, {
    section: "share", worn: true,
    setup: async (box, id) => {
      await box.run("ryoku-hub", ["studio", "set", id, "card.sticker.enabled=true"]);
      const song = join(box.root, "song.wav");
      await box.run("ffmpeg", ["-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "8", song]);
      const draft = JSON.parse((await box.run("ryoku-hub", ["studio", "music", "inspect", id, song])).stdout);
      await box.run("ryoku-hub", ["studio", "music", "set", id, "0", "5000", draft.revision]);
    },
  });
  if (!ui) return;
  await ui.wait(/Your song goes with it/, "the clip words");
  await ui.click("Top left");
  await until(async () => (await ui.fake.log()).some(line => /^studio render .* --code 0\.035,0\.025$/.test(line)), "the code in that corner");
  await ui.enabled("Copy");
  await ui.click("Copy");
  await ui.wait(/PNG file copied/, "the copy result");
  await ui.shot("share-music");
  ui.kill();
});
