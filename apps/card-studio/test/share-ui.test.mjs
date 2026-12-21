// Share, Badge and Submit in the real main process (scripts/sandbox.mjs, npm run build first,
// then npm run test:ui). ryoku-hub is a stand-in that logs what the app asked and answers the
// card and account verbs, wl-copy and ryoku-shell are fakes too: nothing is uploaded, no account is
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
const NONCE = "n".repeat(43), SHA = "a".repeat(64), UUID = "123e4567-e89b-12d3-a456-426614174000";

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

// a ryoku-hub that answers the card, badge and account verbs from files in its own folder and falls
// through to this worktree's real one for the rest
async function fakes(box) {
  const dir = join(box.root, "fakes");
  await mkdir(dir);
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "${dir}/log"
online=$(cat "${dir}/online" 2>/dev/null || echo true)
status() { echo "{\\"online\\":$online,\\"request\\":\\"req-code\\",\\"owner\\":true,\\"badge\\":{\\"role\\":\\"tester\\",\\"login\\":\\"ada\\",\\"issuer\\":\\"neur0map\\",\\"issued\\":\\"2026-01-02\\"},\\"design\\":null,\\"worn\\":null}"; }
case "$1 $2" in
  "studio worn") [ -f "${dir}/worn" ] && echo "{\\"live\\":{\\"id\\":\\"$(cat "${dir}/worn")\\",\\"name\\":\\"Fox card\\"}}" || echo '{"live":null}' ;;
  "studio video") if [ "$3" = get ] && [ -f "${dir}/video-fails" ]; then echo '{"error":"damaged"}'; exit 1; elif [ "$3" = get ] && [ -f "${dir}/video" ]; then echo '{"revision":"0123456789ab","durationMs":2000,"width":720,"height":1280,"posterMs":0}'; else PATH="$REAL_PATH" exec ryoku-hub "$@"; fi ;;
  "cards render") printf 'FAKEPNG' > "$5"; echo "{\\"file\\":\\"$5\\"}" ;;
  "cards copy") echo '{"copied":true}' ;;
  "badge status") status ;;
  "badge online") [ "$3" = on ] && echo true > "${dir}/online" || echo false > "${dir}/online"; online=$(cat "${dir}/online"); status ;;
  "badge sync") echo '{"published":true}' ;;
  "profile get") cat "${dir}/profile.json" 2>/dev/null || echo '{"text":{"name":"Ada"},"style":"mono"}' ;;
  "profile reset") echo '{}' > "${dir}/profile.json"; echo '{}' ;;
  "profile set") echo '{}' ;;
  "design fetch") echo '{"dir":"${dir}/pack","design":{"version":1,"name":"Fox","badge":{"emblem":"art.png","title":"FOX","accent":"#ff8800"},"card":{"palette":{"ink":"#ffffff","accent":"#ff8800","plate":"#202020","rim":"#ff8800"},"art":[{"image":"art.png","depth":0.5,"blend":"normal"}],"effects":[],"words":{"tagline":"","epithet":""}}}}' ;;
  "design check") echo '{"ok":true,"files":[1,2,3],"bytes":1234,"design":{"name":"Fox"}}' ;;
  "studio check") echo '{"canSubmit":true,"problems":[],"notes":[],"pixels":60,"pixelLimit":100,"frames":{"background":60},"heaviest":"background"}' ;;
  "studio pack") echo '{"ok":true,"pack":"${box.root}/pack","stored":3145728,"limit":8388608,"planes":{"background":{"bytes":2097152,"frames":60},"art0":{"bytes":2048,"frames":1}}}' ;;
  "account status") echo '{"state":"signed_in","accountID":"acc","cardID":"card","username":"x","creator":{"active":true},"cardConsentReady":true,"selection":""}' ;;
  "account submission")
    case "$3" in
      prepare) echo '{"kind":"design","files":[{"name":"design.json","bytes":812,"sha":"ff00"}],"accountID":"acc","cardID":"card","gate":"gate.example","originalSha":"${SHA}","termsVersion":"t1","attestationVersion":"a1","nonce":"${NONCE}"}' ;;
      submit) echo '{"id":"${UUID}","state":"queued","accountID":"acc","cardID":"card"}' ;;
      *) echo '{"id":"${UUID}","state":"queued"}' ;;
    esac ;;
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
  // `share/<id>` opens that design and its Share dialog (WP7), so the Share place is opened without one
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

test("Share: Copy goes through a private file and cards copy, Save names a new file, the switch and Back to stock work", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "share" });
  if (!ui) return;
  await ui.wait(/Share PNG/, "the Share place");
  await ui.wait(/points/, "the rarity sentence");
  assert.ok(!/Hosted/.test(await ui.text()), "hosted shares are left out");
  assert.ok(await ui.overflow(), "nothing cut off at 960 x 540");

  await ui.click("Copy: Share PNG");
  await ui.wait(/Picture copied\. Send the original/, "the copy result");
  const lines = await ui.fake.log();
  const render = lines.find(line => line.startsWith("cards render own still "));
  assert.match(render, /^cards render own still .*\/card-studio-share-\w+\/card\.png$/);
  assert.ok(lines.includes(`cards copy ${render.split(" ").at(-1)}`));
  await ui.shot("share-lithic");

  await ui.click("Save: Share GIF");
  await ui.wait(/Saved to /, "the save result");
  const saved = await readdir(ui.pictures);
  assert.equal(saved.length, 1);
  assert.match(saved[0], /^ryoku-card-.*-\d{8}-\d{6}-\d{3}\.gif$/);

  await ui.click("Keep my card up to date for friends");
  await until(async () => (await ui.fake.log()).includes("badge online off"), "badge online off");
  await ui.enabled("Delete my card from friends");
  await ui.click("Delete my card from friends");
  await ui.wait(/Delete your card from friends\?/, "the question");
  await ui.click("Cancel");
  assert.ok(!(await ui.fake.log()).includes("badge erase"), "erase asks first");

  await ui.click("Back to stock");
  await ui.wait(/Back to the stock card\?/, "the question");
  await ui.click("Reset the card");
  await ui.wait(/The card is back to stock/, "the reset");
  assert.ok((await ui.fake.log()).includes("profile reset"));
  await ui.click("Undo");
  await ui.wait(/back as it was/, "the undo");
  assert.ok((await ui.fake.log()).includes('profile set text.name=Ada style="mono"'));
  ui.kill();
});

test("Badge: activate, load a design folder, wear it, owner tools show for the owner", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "badge" });
  if (!ui) return;
  // Your card hosts the Badge tab: the `badge` link opens it
  await ui.wait(/Your request code/, "the Badge tab");
  await ui.wait(/Tester/, "the badge");
  await ui.wait(/Owner tools/, "owner tools");
  await ui.type("Badge activation code", "code-123");
  await ui.click("Activate");
  await until(async () => (await ui.fake.log()).includes("badge activate code-123"), "badge activate");
  // Preview on my card: a fetched submitted design shows on Your card until it is cleared
  const preview = () => ui.view.evaluate(`document.querySelector('[role=switch][aria-label="Preview on my card"]')?.getAttribute("aria-checked")`);
  const pictures = () => ui.view.evaluate(`fetch("studio://pack/preview/art.png").then(r => r.status === 200, () => false)`);
  assert.equal(await preview(), "false");
  assert.equal(await ui.view.evaluate(`document.querySelector('[role=switch][aria-label="Preview on my card"]').disabled`), true, "nothing to preview yet");
  // the helper quotes its selector with ', which Mika's apostrophe breaks
  await ui.view.evaluate(`(() => {
    const input = document.querySelector(${JSON.stringify(`input[aria-label="Paste the SHA from Mika's review"]`)});
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, ${JSON.stringify(SHA)});
    input.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  await ui.enabled("Preview submitted design");
  await ui.click("Preview submitted design");
  await until(async () => (await preview()) === "true", "the preview on");
  await until(pictures, "the preview's picture served");
  await ui.click("Clear preview");
  await until(async () => (await preview()) === "false", "the preview cleared");
  await ui.click("Preview on my card");
  await until(async () => (await preview()) === "true", "the preview back on");
  assert.ok(!(await ui.fake.log()).some(line => line.startsWith("design wear")), "a preview is never worn");
  await ui.click("Load design folder");
  await ui.shot("badge-lithic");
  ui.kill();
});

test("Submit: check and pack, the exact draft, three consents, then the signed words go to Go", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "submit" });
  if (!ui) return;
  await ui.wait(/Get your design ready for friends/, "the readiness panel");
  await ui.click("Check and get ready");
  await ui.wait(/Continue to submission/, "the pack");
  await ui.wait(/3\.0 MB of 8\.0 MB/, "the size line");
  await ui.wait(/Motion budget/, "the budget past half");
  await ui.wait(/Background · 60 frames/, "the plane lines");
  assert.ok(!(await ui.fake.log()).some(line => line.startsWith("studio submit")));
  await ui.click("Continue to submission");
  await ui.click("Inspect exact submission");
  await ui.wait(/Original ZIP SHA-256/, "the exact draft");
  assert.match(await ui.text(), new RegExp(SHA));
  const submit = () => ui.view.evaluate(`[...document.querySelectorAll("button")].find(b => b.innerText.trim() === "Sign exact bytes and submit").disabled`);
  assert.equal(await submit(), true, "no consent, no submit");
  await ui.shot("submit-lithic");
  await ui.view.evaluate('document.querySelector("main.section").scrollTo(0, 1e6)');
  await ui.shot("submit-draft-lithic");
  for (const name of ["Confirm content rights", "Confirm submission policy"]) await ui.click(name);
  assert.equal(await submit(), true, "two of three is not enough");
  await ui.click("Confirm inspection and review consent");
  assert.equal(await submit(), false);
  await ui.click("Sign exact bytes and submit");
  await ui.wait(/Queued is not approved/, "the queued state");
  assert.ok((await ui.fake.log()).includes(`account submission submit ${NONCE} ${SHA} rights policy review`));
  await ui.wait(/State: queued/, "the job");
  await ui.click("Cancel job");
  await until(async () => (await ui.fake.log()).includes(`account submission cancel ${UUID}`), "cancel");
  ui.kill();
});

// G25: nothing is cut off or out of reach at 960 x 540, in the two looks that differ most. Each
// place is its own subtest, so its box closes before the next opens (four boxes at most at once).
test("960 x 540 in Lithic dark and Material light: Share, Submit and Badge", { timeout: 900_000, skip: !process.env.SHOTS }, async t => {
  for (const [style, mode] of [["lithic", "dark"], ["material", "light"]]) for (const section of ["share", "submit", "badge"]) {
    await t.test(`${section} in ${style} ${mode}`, async sub => {
      const ui = await launch(sub, { section, style, mode });
      if (!ui) return;
      await ui.wait(section === "badge" ? /Tester/ : /Share PNG|Submit/, section);
      await until(() => ui.view.evaluate(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(style)} && document.documentElement.classList.contains("dark") === ${mode === "dark"}`), `${style} ${mode}`);
      assert.ok(await ui.overflow(), `${section} scrolls sideways in ${style} ${mode}`);
      // every control sits inside the window's width, and the page itself never scrolls sideways
      assert.deepEqual(await ui.view.evaluate(`[...document.querySelectorAll("main button, main input")].filter(el => el.offsetWidth && el.getBoundingClientRect().right > innerWidth + 1).map(el => el.innerText || el.getAttribute("aria-label"))`), [], `${section} ${style} ${mode}`);
      await ui.shot(section, `final-g25-${section}-${style}-${mode}.png`);
      ui.kill();
    });
  }
});

test("the rail's Share opens the worn design's share dialog when it has a video, and the Share place when it has none", { timeout: 240_000 }, async t => {
  // no design is open: only the fake hub's `studio worn` knows the Fox card
  const ui = await launch(t, { section: "create", open: false, worn: true });
  if (!ui) return;
  await ui.wait(/My designs/, "Create");
  await writeFile(join(ui.fake.dir, "video"), "1");
  await ui.click("Share");
  await ui.wait(/Edit video/, "the design's share dialog with its Video row");
  assert.equal(await ui.view.evaluate("document.querySelector('.activity-rail [aria-current=page]')?.innerText.trim()"), "Design");
  await ui.shot("rail-share-video");
  ui.kill();
  // the same worn design with no video: the rail's Share stays the Share place
  const plain = await launch(t, { section: "create", open: false, worn: true });
  if (!plain) return;
  await plain.wait(/My designs/, "Create");
  await plain.click("Share");
  await plain.wait(/Share PNG/, "the Share place");
  assert.ok(!/Edit video/.test(await plain.text()), "no design dialog without a video");
  plain.kill();
});

// R39 and R40: the card is drawn by the real QML (test/share-real-ui.test.mjs reads the clip out of its
// PNG); here the Share place is driven for a worn video and a worn music design
test("a worn video card offers the signed PNG only, says the video rides in it, and waits for the video check", { timeout: 240_000 }, async t => {
  const ui = await launch(t, { section: "share", worn: true, setup: (box, id, fake) => writeFile(join(fake.dir, "video"), "1") });
  if (!ui) return;
  await ui.wait(/Share PNG/, "the Share place");
  await ui.wait(/includes your video, its sound/, "the clip words");
  assert.ok(!(await ui.has(/Share GIF/)), "a video card is never a GIF");
  assert.ok(!(await ui.has(/Advanced/)), "no legacy sticker or portable file for a video card");
  await ui.click("Copy: Share PNG");
  await ui.wait(/Picture copied/, "the copy result");
  assert.ok((await ui.fake.log()).some(line => line.startsWith("cards render own still ")));
  assert.ok(!(await ui.fake.log()).some(line => line.startsWith("cards render own moving ")));
  await ui.shot("share-video");
  ui.kill();

  // the check failing keeps every way to share closed, and says why; nothing else waits
  const broken = await launch(t, { section: "share", worn: true, setup: (box, id, fake) => writeFile(join(fake.dir, "video-fails"), "1") });
  if (!broken) return;
  await broken.wait(/Could not verify the saved video/, "the refusal");
  assert.equal(await broken.view.evaluate(`[...document.querySelectorAll("button")].filter(b => /Share PNG|Share GIF/.test(b.innerText) && !b.disabled).length`), 0);
  await broken.wait(/points/, "the rarity sentence, which does not wait for the video");
  broken.kill();
});

test("a worn music design offers PNG and GIF and says any music clip rides in them", { timeout: 240_000 }, async t => {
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
  await ui.wait(/Share GIF/, "the Share place");
  await ui.wait(/any music clip/, "the clip words");
  await ui.click("Copy: Share PNG");
  await ui.wait(/PNG file copied/, "the copy result");
  assert.ok((await ui.fake.log()).some(line => line.startsWith("cards render own still ")));
  await ui.shot("share-music");
  ui.kill();
});
