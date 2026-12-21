// Share's Back to stock and its undo against the real ryoku-hub (WP10a's `profile reset`), and
// `cards render own still` against the real QML card, in the sandbox's private weston. The areas'
// handlers run in this process with the box's environment, so every write lands in the box.
import assert from "node:assert/strict";
import { mkdir, readdir, readFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { sandbox } from "../scripts/sandbox.mjs";

const hub = async (box, ...args) => {
  const out = await box.run("ryoku-hub", args);
  assert.equal(out.code, 0, `ryoku-hub ${args.join(" ")}: ${out.stdout}${out.stderr}`);
  return out.stdout.trim() ? JSON.parse(out.stdout) : {};
};

test("Back to stock then undo restores the real profile, and cards render own draws a PNG", { timeout: 600_000 }, async t => {
  const box = await sandbox({ gpu: true });
  box.mockEngine();
  const saved = { ...process.env };
  t.after(async () => {
    for (const key of Object.keys(process.env)) if (!(key in saved)) delete process.env[key];
    Object.assign(process.env, saved);
    await box.close();
  });
  Object.assign(process.env, box.env);

  const handlers = new Map();
  const share = await import("../electron/ipc/share.mts");
  share.register({ handle: (channel, fn) => handlers.set(channel, fn), send() {}, window: () => null });
  const call = (channel, payload) => handlers.get(channel)(payload);

  await hub(box, "profile", "set", "text.name=Ada", "text.tagline=Fox", "hero.zoom=1.5", "heroSide=left");
  const before = await hub(box, "profile", "get");
  assert.equal(before.text.name, "Ada");

  const { before: kept } = await call("studio:share:stock");
  assert.deepEqual(kept, before, "the old profile is what comes back for the undo");
  const stock = await hub(box, "profile", "get");
  assert.notEqual(stock.text?.name, "Ada", "stock is not the old profile");

  await call("studio:share:restore", { profile: kept });
  const after = await hub(box, "profile", "get");
  assert.equal(after.text.name, "Ada");
  assert.equal(after.text.tagline, "Fox");
  assert.equal(after.hero.zoom, 1.5);
  assert.equal(after.heroSide, "left");
  for (const key of Object.keys(after)) if (!(key in before)) assert.ok(!(key in stock) || key in before, `${key} came back from stock`);

  const file = join(box.root, "own.png");
  await hub(box, "cards", "render", "own", "still", file);
  const png = await readFile(file);
  assert.equal(png.subarray(1, 4).toString(), "PNG");
});

// R39 and R40: the shared PNG of a worn music or video design carries its clip, as CardShare.run adds
// --music-project or --video-project to the signed scene. The real QML card draws it; the clip is
// read back from the PNG's own chunks (ryMU, ryVD).
test("a worn music design and a worn video design share a PNG that carries the clip", { timeout: 600_000 }, async t => {
  const box = await sandbox({ gpu: true });
  box.mockEngine();
  const saved = { ...process.env };
  t.after(async () => {
    for (const key of Object.keys(process.env)) if (!(key in saved)) delete process.env[key];
    Object.assign(process.env, saved);
    await box.close();
  });
  Object.assign(process.env, box.env);
  const pictures = join(box.root, "pictures");
  await mkdir(pictures);
  process.env.XDG_PICTURES_DIR = pictures;

  const handlers = new Map();
  const share = await import("../electron/ipc/share.mts");
  share.register({ handle: (channel, fn) => handlers.set(channel, fn), send() {}, window: () => null });
  const call = (channel, payload) => handlers.get(channel)(payload);
  const make = async (...args) => {
    const out = await box.run("ffmpeg", ["-loglevel", "error", "-y", ...args]);
    assert.equal(out.code, 0, out.stderr);
  };
  const wear = async name => {
    const { id } = await hub(box, "studio", "create", "--name", name);
    await hub(box, "studio", "set", id, "card.sticker.enabled=true");
    return id;
  };
  const chunks = async path => {
    const png = await readFile(path);
    const seen = [];
    for (let at = 8; at + 8 <= png.length;) {
      seen.push(png.subarray(at + 4, at + 8).toString("latin1"));
      at += 12 + png.readUInt32BE(at);
    }
    return seen;
  };

  // music: a plain design with a saved clip rides it in the PNG
  const song = join(box.root, "song.wav");
  await make("-f", "lavfi", "-i", "sine=frequency=440", "-t", "8", song);
  const music = await wear("Song card");
  const draft = await hub(box, "studio", "music", "inspect", music, song);
  await hub(box, "studio", "music", "set", music, "0", "5000", draft.revision);
  await hub(box, "studio", "wear", music);
  assert.deepEqual((await call("studio:share:state")).worn, { id: music, name: "Song card" });
  const withMusic = await call("studio:share:own", { job: "save", still: true });
  const names = await chunks(withMusic.path);
  assert.ok(names.includes("ryMU"), `the music clip is in the PNG: ${names}`);
  assert.ok(!names.includes("ryVD"));

  // the same card with no clip carries neither
  const plain = await wear("Plain card");
  await hub(box, "studio", "wear", plain);
  const bare = await chunks((await call("studio:share:own", { job: "save", still: true })).path);
  assert.ok(!bare.includes("ryMU") && !bare.includes("ryVD"), `no clip, no chunk: ${bare}`);

  // video: the signed PNG carries the video, a GIF is refused, and the music chunk is not used
  const film = join(box.root, "film.mp4");
  await make("-f", "lavfi", "-i", "testsrc2=s=240x128:r=30", "-f", "lavfi", "-i", "sine=frequency=520", "-c:v", "libx264", "-c:a", "aac", "-t", "2", "-shortest", film);
  const video = await wear("Film card");
  const seen = await hub(box, "studio", "video", "inspect", video, film);
  const kept = await hub(box, "studio", "video", "set", video, "500", seen.revision);
  await hub(box, "studio", "wear", video);
  const state = await call("studio:share:state");
  assert.equal(state.video, true);
  assert.equal(state.revision, kept.revision);
  await assert.rejects(call("studio:share:own", { job: "save", still: false }), /Share a video as the original PNG/);
  const withVideo = await chunks((await call("studio:share:own", { job: "save", still: true })).path);
  assert.ok(withVideo.includes("ryVD"), `the video is in the PNG: ${withVideo}`);
  assert.ok(!withVideo.includes("ryMU"));
  assert.equal((await readdir(pictures)).filter(name => name.endsWith(".gif")).length, 0, "no GIF of a video card");
});
