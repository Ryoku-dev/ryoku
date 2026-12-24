// One sandbox, with two local identities: the sender makes and saves the files, then a separate
// recipient opens the original files. Only native picker answers are stubbed. The rest uses the
// built renderer, real IPC, worktree Hub and private weston. Signed pictures never leave the box.
import assert from "node:assert/strict";
import { mkdir, readdir, readFile, writeFile, symlink, unlink } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as sleep } from "node:timers/promises";

const self = fileURLToPath(import.meta.url);
const dist = new URL("../../dist-electron/", import.meta.url);

if (process.release.name === "node" && !process.versions.electron) {
  const { test } = await import("node:test");
  const { sandbox } = await import("../../scripts/sandbox.mjs");
  const { default: electron } = await import("electron");
  test("flows: create, design management, archive, sharing, trading, audio and video", { timeout: 330_000 }, async () => {
    const box = await sandbox({ gpu: true });
    box.mockEngine();
    try {
      const { root, env } = box;
      const qml = join(env.XDG_CONFIG_HOME, "quickshell", "hub");
      await unlink(qml);
      await symlink(fileURLToPath(new URL("../../../../ryoku/hub/quickshell/", import.meta.url)), qml);
      const hub = async (...args) => {
        const answer = await box.run("ryoku-hub", args);
        assert.equal(answer.code, 0, answer.stderr);
        return JSON.parse(answer.stdout);
      };
      const make = async args => { const out = await box.run("ffmpeg", ["-v", "error", "-threads", "1", ...args]); assert.equal(out.code, 0, out.stderr); };
      const song = join(root, "tone.wav"), video = join(root, "test.mp4"), pictures = join(env.HOME, "Pictures");
      await make(["-f", "lavfi", "-i", "sine=frequency=440:duration=8", song]);
      await make(["-f", "lavfi", "-i", "testsrc2=size=192x128:rate=20:duration=3", "-f", "lavfi", "-i", "sine=frequency=620:duration=3",
        "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", video]);
      const words = await box.run("ryoku-hub", ["profile", "set", "text.name=Fixture maker"]);
      assert.equal(words.code, 0, words.stderr);
      const exported = join(root, "sample.ryokuproject");
      const archive = await hub("studio", "create", "--template", "morph", "--name", "Archive source");
      await hub("studio", "export-project", archive.id, exported);
      const shots = process.env.CARD_STUDIO_WP7_SHOTS, g25 = process.env.CARD_STUDIO_G25_SHOTS;
      const artwork = fileURLToPath(new URL("../render/core/fixtures/still.png", import.meta.url));
      const sender = await box.run(electron, [self], { env: { WP7_TEST: JSON.stringify({ root, song, video, pictures, exported, artwork, shots, g25 }) } });
      assert.equal(sender.code, 0, sender.stderr);
      const outcome = JSON.parse(sender.stdout.trim().split("\n").at(-1));
      assert.ok(outcome.id && outcome.videoFile && outcome.stillFile && outcome.musicFile && outcome.trade.length === 2);
      const check = await hub("studio", "check", outcome.id);
      assert.equal(check.canPack, true);
      const pack = await hub("studio", "pack", outcome.id);
      assert.equal(pack.ok, true);
      const receiverEnv = Object.fromEntries(["HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"].map(key => [key, join(root, "receiver", key)]));
      for (const path of Object.values(receiverEnv)) await mkdir(path, { recursive: true });
      const receiver = await box.run(electron, [self], { env: { ...receiverEnv, WP7_TEST: JSON.stringify({ ...outcome, root, receiver: true }) } });
      assert.equal(receiver.code, 0, receiver.stderr);
      const verified = JSON.parse(receiver.stdout.trim().split("\n").at(-1));
      assert.ok(verified.videoSeconds > 0 && verified.original && verified.stillVerified && verified.musicSeconds > 0);
      assert.equal(verified.by, "Fixture maker", "a traded design keeps its maker's name on the friend's card");
      console.log(JSON.stringify({ sender: outcome.proof, receiver: verified, pack: [check.canPack, pack.ok], shots: shots ? 6 : 0 }));
    } finally { await box.close(); }
  });
} else {
  const { app, dialog } = await import("electron");
  const { registerScheme, serveScheme } = await import(new URL("protocol.mjs", dist));
  const { openWindow } = await import(new URL("window.mjs", dist));
  const { createContext } = await import(new URL("ipc/context.mjs", dist));
  const { registerAll } = await import(new URL("ipc/index.mjs", dist));
  const { registerTheme } = await import(new URL("theme.mjs", dist));
  const data = JSON.parse(process.env.WP7_TEST);
  const picks = data.receiver ? [data.videoFile, data.stillFile, data.musicFile, data.trade] : [data.exported, data.artwork, data.song, data.video];
  dialog.showOpenDialog = async () => {
    const file = picks.shift();
    return { canceled: !file, filePaths: file ? [file].flat() : [] };
  };
  registerScheme();
  let step = "start";
  const watchdog = setTimeout(() => { console.error(`Timed out at ${step}`); app.exit(1); }, 100_000);
  watchdog.unref();
  const wait = async (check, label, ms = 20_000) => {
    for (const until = Date.now() + ms; Date.now() < until;) {
      const found = await check();
      if (found) return found;
      await sleep(100);
    }
    throw new Error(`Timed out: ${label}`);
  };
  void app.whenReady().then(async () => {
    serveScheme();
    if (!data.receiver) { await mkdir(data.pictures, { recursive: true }); app.setPath("pictures", data.pictures); }
    const look = join(process.env.XDG_CONFIG_HOME, "ryoku");
    await mkdir(look, { recursive: true });
    const wear = (design, mode) => Promise.all([
      writeFile(join(look, "shell.json"), JSON.stringify({ theme: { design } })),
      writeFile(join(look, "matugen.json"), JSON.stringify({ mode })),
    ]);
    await wear("lithic", "dark");
    let win;
    const ctx = createContext(() => win);
    registerAll(ctx);
    registerTheme(ctx);
    ctx.handle("studio:app:ready", () => ({ section: data.receiver ? "import" : "create", project: null }));
    ctx.handle("studio:app:quit-ready", () => undefined);
    win = openWindow({ hidden: true, width: 960, height: 540 });
    win.show();
    const js = (script, user = false) => win.webContents.executeJavaScript(script, user).catch(error => {
      // the cause goes in the message: this child's stderr is all the parent test prints
      throw new Error(`${step}: renderer failed evaluating ${script.slice(0, 180)}: ${error?.message ?? error}`, { cause: error });
    });
    const button = name => `[...(document.querySelector('[role=alertdialog]') ?? document.querySelector('.flow-dialog') ?? document.querySelector('.section') ?? document).querySelectorAll('button'), ...document.querySelectorAll('.activity-rail button, [role=menuitem]')].find(b => !b.disabled && b.offsetWidth && (b.getAttribute('aria-label') === ${JSON.stringify(name)} || b.textContent.trim() === ${JSON.stringify(name)} || b.querySelector('strong')?.textContent.trim() === ${JSON.stringify(name)}))`;
    const click = async name => {
      step = name;
      await wait(() => js(`!!(${button(name)})`), name).catch(async error => {
        error.message += `; controls ${JSON.stringify(await js(`[...document.querySelectorAll('button, [role=menuitem]')].filter(b => b.offsetWidth).map(b => b.getAttribute('aria-label') || b.getAttribute('title') || b.textContent.trim())`))}`;
        throw error;
      });
      await js(`(${button(name)}).click()`, true);
    };
    const text = (word, ms) => wait(() => js(`document.body.innerText.includes(${JSON.stringify(word)})`), word, ms);
    const dialogVisible = () => js(`!!document.querySelector('.flow-dialog')`);
    const closed = () => wait(async () => !await dialogVisible(), "dialog closed");
    const shot = async name => {
      if (!data.shots) return;
      step = `shot ${name}`;
      await js("new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))");
      await sleep(150);
      const png = await win.webContents.capturePage(undefined, { stayHidden: true });
      assert.deepEqual(png.getSize(), { width: 960, height: 540 });
      await writeFile(join(data.shots, `wp7-${name}.png`), png.toPNG());
    };
    // G25: the place as it stands, at 960 x 540 in Lithic dark and Material light, with every
    // control inside the window; the picture is kept only when CARD_STUDIO_G25_SHOTS names a folder
    const g25Looks = async place => {
      for (const [design, mode] of [["lithic", "dark"], ["material", "light"]]) {
        step = `${place} in ${design} ${mode}`;
        await wear(design, mode);
        await wait(() => js(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(design)} && document.documentElement.classList.contains('dark') === ${mode === "dark"}`), step);
        await sleep(300);
        assert.deepEqual(await js(`[...document.querySelectorAll('.flow-dialog button, .flow-dialog input, .section button, .section input')]
          .filter(el => el.offsetWidth && (r => r.right > innerWidth + 1 || r.left < -1)(el.getBoundingClientRect()))
          .map(el => el.getAttribute('aria-label') || el.textContent.trim())`), [], step);
        const dialog = await js(`(() => { const r = document.querySelector('.flow-dialog')?.getBoundingClientRect();
          return !r || (r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight); })()`);
        assert.equal(dialog, true, `${step}: the dialog leaves the window`);
        if (!data.g25) continue;
        const png = await win.webContents.capturePage(undefined, { stayHidden: true });
        assert.deepEqual(png.getSize(), { width: 960, height: 540 });
        await writeFile(join(data.g25, `final-g25-${place}-${design}-${mode}.png`), png.toPNG());
      }
      await wear("lithic", "dark");
      await wait(() => js(`document.documentElement.dataset.ryokuLook === 'lithic' && document.documentElement.classList.contains('dark')`), "Lithic dark");
    };
    const invoke = async (channel, payload) => {
      const answer = await js(`window.studio.invoke(${JSON.stringify(channel)}, ${JSON.stringify(payload) ?? "undefined"})`);
      assert.equal(answer.ok, true, JSON.stringify(answer.error));
      return answer.value;
    };
    const projects = () => invoke("studio:core:projects");
    const nameValue = () => js(`document.querySelector('.ed-name')?.value`);
    const playingMedia = (tag, within = ".flow-dialog") => wait(() => js(`(() => {
      const media = document.querySelector(${JSON.stringify(`${within} ${tag}`)});
      return media && !media.paused && media.currentTime > .15 ? media.currentTime : 0;
    })()`), `playing ${tag}`, 12_000);
    await wait(() => js("!!window.__harnessReady").catch(() => false), "window ready");
    if (data.receiver) {
      const add = async (said = "Added to your binder") => { await click("Add a card"); await text(said, 55_000); };
      await add();
      await text("The file is just as they shared it.");
      await click("Play video");
      const videoSeconds = await playingMedia("video", ".binder-one");
      await click("Close video");
      await click("All cards");
      await add("You now have 2 prints of this card.");
      const list = await invoke("studio:flows:card-list");
      assert.equal(list.cards.length, 1);
      const card = list.cards[0];
      const original = card.editions.length >= 2;
      const stillVerified = card.sceneOriginal && !card.videoRev;
      await click("Next print");
      await click("Play video");
      await playingMedia("video", ".binder-one");
      await click("Close video");
      await click("All cards");
      await add("You now have 3 prints of this card.");
      await click("Play music");
      const musicSeconds = await playingMedia("audio", ".binder-one");
      await click("Pause");
      await wait(() => js(`document.querySelector('.binder-one audio')?.paused`), "audio follows scene pause");
      await click("Play");
      await playingMedia("audio", ".binder-one");
      await click("All cards");
      assert.equal(await js("!!document.querySelector('audio, video')"), false);

      // the traded design: both files, the wait, the hold, and then it is on this person's own card
      win.webContents.debugger.attach();
      await win.webContents.debugger.sendCommand("Emulation.setFocusEmulationEnabled", { enabled: true });
      await click("Add a card");
      await text("Add this card?", 55_000);
      await text("Design by Fixture maker");
      assert.equal(await js("!!document.querySelector('.flow-dialog canvas')"), false, "nothing in the file is drawn before it is added");
      assert.deepEqual(await js("[...document.querySelectorAll('.flow-dialog img')].map(i => [i.src.slice(0, 22), i.hidden])"), [["data:image/png;base64,", false]], "the key's own picture shows the card");
      const hold = await wait(() => js(`(() => { const b = document.querySelector('.add-hold'); if (b?.getAttribute('aria-disabled')) return null;
        const r = b.getBoundingClientRect(); return { x: Math.round(r.x + r.width / 2), y: Math.round(r.y + r.height / 2) }; })()`), "the five seconds");
      win.webContents.sendInputEvent({ type: "mouseDown", button: "left", clickCount: 1, ...hold });
      await text("Added to your binder", 60_000);
      win.webContents.sendInputEvent({ type: "mouseUp", button: "left", clickCount: 1, ...hold });
      await text("Design by Fixture maker");
      await shot("traded");
      await click("Use on my card");
      await text("is on your card now", 30_000);
      const { worn } = await invoke("studio:share:state");
      const { by } = await invoke("studio:flows:thumb-project", { id: worn.id });
      await click("Open a copy in Design");
      await wait(async () => await nameValue() === "My card", "the copy in Design");
      console.log(JSON.stringify({ videoSeconds, original, stillVerified, musicSeconds, by }));
      return app.exit(0);
    }
    await text("Start from this design");
    await wait(() => js(`document.querySelector('.flow-create canvas')?.width > 100 && document.querySelector('.flow-template-grid img')?.naturalWidth > 0`), "template canvas and thumbnail");
    await click("Pause");
    await shot("create");
    await g25Looks("create");
    const count = (await projects()).length;
    await click("GIF loops");
    assert.equal((await projects()).length, count);
    await click("Start from this design");
    await wait(() => nameValue(), "template opened");
    if (await js(`!!(${button("More")})`)) await click("More");
    await click("Designs");
    await text("Ready-made, yours to change");
    await js(`document.querySelector('.flow-projects')?.scrollIntoView({ block: 'end' })`);
    await wait(() => js(`document.querySelector('.flow-projects canvas')?.width > 40`), "design thumbnail");
    await shot("designs");
    const initial = await projects();
    const row = initial.find(p => p.name !== "Archive source");
    await js(`document.querySelector('button[aria-label=${JSON.stringify(`Open ${row.name}`)}]').closest('article').querySelector('button[aria-label=Rename]').click()`);
    await js(`(() => { const input = document.querySelector('.flow-projects input');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Flow journey');
      input.dispatchEvent(new Event('input', {bubbles:true})); input.focus(); })()`);
    await js("document.querySelector('.flow-projects form').requestSubmit()");
    await wait(async () => (await projects()).some(p => p.name === "Flow journey"), "rename saved");
    const designAction = async (name, operation) => {
      const control = `document.querySelector('button[aria-label=${JSON.stringify(`Open ${name}`)}]')?.closest('article')?.querySelector('button[aria-label=${JSON.stringify(operation)}]:not(:disabled)')`;
      await wait(() => js(`!!(${control})`), operation);
      await js(`(${control}).click()`);
    };
    await designAction("Flow journey", "Duplicate");
    const copy = await wait(async () => (await projects()).find(p => !initial.some(known => known.id === p.id)), "duplicate saved");
    await wait(() => js(`!!document.querySelector('button[aria-label=${JSON.stringify(`Open ${copy.name}`)}]')`), "duplicate tile");
    await designAction(copy.name, "Delete");
    await click("Delete");
    await wait(async () => !(await projects()).some(p => p.id === copy.id), "duplicate deleted");
    await click("Close"); await closed();
    await click("Binder");
    await text("A place for your friends' cards");
    await shot("binder");
    await g25Looks("binder");
    await click("Create"); await click("Open a file");
    await wait(async () => (await projects()).filter(p => p.name === "Archive source").length === 2 && (await nameValue()) === "Archive source", "archive imported");
    await click("Create"); await click("Picture or GIF");
    await wait(async () => (await nameValue()) === "still", "picture project opened");
    const artwork = (await projects()).find(p => p.name === "still");
    await wait(async () => (await invoke("studio:flows:thumb-project", { id: artwork.id })).layers.some(layer => layer.kind === "image" && layer.plane === "background"), "background picture saved");
    assert.deepEqual((await invoke("studio:flows:thumb-project", { id: artwork.id })).layers.filter(layer => layer.kind === "text").map(layer => layer.text), ["Fixture maker"], "signed with the maker's name");
    await click("Create"); await click("Blank canvas");
    await wait(async () => (await nameValue()) === "My card", "blank canvas opened");
    const base = (await projects()).find(p => p.name === "My card");
    await wait(async () => (await invoke("studio:flows:state")).lastProject === base.id, "remembered design");
    await click("Share");
    await text("Share your card");
    const looks = [];
    for (const design of ["lithic", "material", "adwaita", "fluent"]) for (const mode of ["dark", "light"]) {
      await wear(design, mode);
      await wait(() => js(`document.documentElement.dataset.ryokuLook === ${JSON.stringify(design)} && document.documentElement.classList.contains('dark') === ${mode === "dark"}`), `${design} ${mode}`);
      assert.equal(await js(`(() => { const r = document.querySelector('.flow-dialog').getBoundingClientRect();
        return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight; })()`), true);
      looks.push(`${design}/${mode}`);
    }
    await wear("lithic", "dark");
    await wait(() => js(`document.documentElement.dataset.ryokuLook === 'lithic' && document.documentElement.classList.contains('dark')`), "Lithic dark");
    await shot("share");
    await g25Looks("share-dialog");
    const pictures = async test => (await readdir(data.pictures)).filter(name => test.test(name)).map(name => join(data.pictures, name));
    await click("Trade the design");
    await text("It says “Design by Fixture maker”", 90_000);
    await shot("trade");
    await g25Looks("trade");
    await click("Save both files");
    await text("with its key beside it");
    const trade = [...await pictures(/\.ryocard$/), ...await pictures(/-key\.png$/)];
    assert.equal(trade.length, 2);
    const share = async () => {
      const had = await pictures(/\.png$/);
      const save = `document.querySelectorAll('.share-side > .flow-actions button')[1]`;
      await wait(() => js(`${save}?.disabled === false`), "Share ready");
      await js(`${save}.click()`);
      return wait(async () => (await pictures(/\.png$/)).find(file => !had.includes(file)), "the picture in Pictures", 75_000);
    };
    await click("Show it");
    const stillFile = await share();
    assert.ok(stillFile);
    await click("Close"); await closed();
    dialog.showSaveDialog = async (_, options) => ({ canceled: false, filePath: options.defaultPath });
    await click("More");
    await click("Save a backup…");
    await wait(async () => (await pictures(/\.ryokuproject$/)).length === 1, "the backup");
    await click("Music");
    await click("Choose song");
    await click("Loop selection");
    const audioSeconds = await playingMedia("audio");
    await click("Stop preview");
    await wait(() => js(`document.querySelector('audio')?.paused`), "audition stopped");
    await shot("music");
    await g25Looks("music");
    await click("Save clip");
    await text("Clip saved to this design.", 25_000);
    await closed();
    assert.equal((await invoke("studio:flows:music", { id: base.id, action: "get" })).durationMs, 8000);
    await click("Share");
    await text("Your song goes with it.");
    const musicFile = await share();
    assert.ok(musicFile);
    await click("Close"); await closed();
    await click("Music");
    await click("Remove clip");
    await wait(async () => (await invoke("studio:flows:music", { id: base.id, action: "get" })) === null, "clip gone");
    await click("Done"); await closed();
    await click("Video");
    await click("Choose video");
    await click("Play video");
    const videoSeconds = await playingMedia("video");
    await click("Pause video");
    await click("Forward 0.1 seconds");
    await shot("video");
    await g25Looks("video");
    await click("Save video");
    await text("Video saved to this design.", 30_000);
    await closed();
    assert.ok((await invoke("studio:flows:video", { id: base.id, action: "get" })).posterMs > 100);
    await click("Share");
    await text("Friends see the thumbnail in the chat.");
    assert.equal(await js(`!!(${button("Moving GIF")})`), false);
    const videoFile = await share();
    assert.ok(videoFile);
    const files = [stillFile, videoFile];
    const sizes = await Promise.all(files.map(file => readFile(file).then(bytes => bytes.length)));
    console.log(JSON.stringify({ id: row.id, stillFile, videoFile, musicFile, trade, proof: { sizes, audioSeconds, videoSeconds, looks } }));
    app.exit(0);
  }).catch(async error => {
    console.error(error.stack ?? String(error));
    app.exit(1);
  });
}
