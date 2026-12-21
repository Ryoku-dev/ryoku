import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { musicResponse } from "../../electron/music-protocol.mts";
import { videoResponse } from "../../electron/video-protocol.mts";
import { mediaResponse } from "../../electron/music-protocol.mts";
import { maybeSent } from "./may-have-sent.ts";
import { cut, mediaJob } from "./media-job.ts";

test("quit waits for a late inspect and cancels only the preview it produced", async () => {
  const calls: string[] = [];
  let inspected!: () => void;
  const reading = new Promise<void>(resolve => { inspected = resolve; });
  const job = mediaJob(async revision => { calls.push(revision); }, () => calls.push("closed"));
  void job.run(async () => { await reading; job.preview("revision"); });
  const closing = job.finish();
  assert.equal(job.finish(), closing);
  assert.deepEqual(calls, []);
  inspected();
  await closing;
  assert.deepEqual(calls, ["revision", "closed"]);
});

test("quit lets an in-flight save finish without canceling its committed preview", async () => {
  const calls: string[] = [];
  const job = mediaJob(async revision => { calls.push(revision); }, () => calls.push("closed"));
  job.preview("old");
  void job.run(async () => { await Promise.resolve(); job.preview(null); calls.push("saved"); });
  await job.finish();
  assert.deepEqual(calls, ["saved", "closed"]);
  assert.deepEqual(cut(80_000, 71_000, 63_000), { start: 20_000, span: 60_000 });
  assert.deepEqual(cut(6_300, -1, 200), { start: 0, span: 5000 });
});

test("studio media accepts byte ranges, only known names and no links", async () => {
  const root = await mkdtemp(join(tmpdir(), "wp7-protocol-"));
  const oldCache = process.env.XDG_CACHE_HOME;
  process.env.XDG_CACHE_HOME = root;
  const team = join(root, "ryoku", "team");
  const basename = "0123456789abcdef-0123456789ab";
  try {
    await mkdir(team, { recursive: true });
    const name = `card-video-${basename}.mp4`;
    await writeFile(join(team, name), "012345");
    const url = `studio://video/card/${name}`;
    const ranged = await videoResponse(new Request(url, { headers: { range: "bytes=2-4" } }));
    assert.equal(ranged.status, 206);
    assert.equal(ranged.headers.get("content-range"), "bytes 2-4/6");
    assert.equal(await ranged.text(), "234");
    assert.equal((await videoResponse(new Request(url, { headers: { range: "bytes=8-" } }))).status, 416);
    assert.equal((await videoResponse(new Request(url + "/extra"))).status, 404);
    const audio = `card-audio-${basename}.wav`;
    await symlink(join(team, name), join(team, audio));
    const audioUrl = `studio://music/card/${audio}`;
    assert.equal((await musicResponse(new Request(audioUrl))).status, 404);
    await rm(join(team, audio));
    await writeFile(join(team, audio), "wave");
    assert.equal(await (await musicResponse(new Request(audioUrl))).text(), "wave");
  } finally {
    if (oldCache === undefined) delete process.env.XDG_CACHE_HOME;
    else process.env.XDG_CACHE_HOME = oldCache;
    await rm(root, { recursive: true, force: true });
  }
});

test("a hosted share that Go gave up on may still have been sent", () => {
  assert.equal(maybeSent(new Error("drawing the card took too long")), true);
  assert.equal(maybeSent(new Error("the card could not be drawn: x")), false);
});

test("media is served when the folder holding it sits behind a symlink", async () => {
  const dir = await mkdtemp(join(tmpdir(), "media-link-"));
  try {
    await mkdir(join(dir, "real"));
    await writeFile(join(dir, "real", "clip.opus"), "012345");
    await symlink(join(dir, "real"), join(dir, "link"));
    const ok = await mediaResponse(new Request("studio://music/clip/x.opus"), join(dir, "link"), "clip.opus", "audio/ogg");
    assert.equal(ok.status, 200);
    await symlink(join(dir, "real", "clip.opus"), join(dir, "real", "alias.opus"));
    assert.equal((await mediaResponse(new Request("studio://music/clip/x.opus"), join(dir, "link"), "alias.opus", "audio/ogg")).status, 404);
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test("the design share dialog's motion meter takes the style's colour roles", async () => {
  const css = await readFile(new URL("./flows.css", import.meta.url), "utf8");
  for (const [part, role] of [["optimum", "action"], ["suboptimum", "warning"], ["even-less-good", "danger"]])
    assert.match(css, new RegExp(`meter::-webkit-meter-${part}-value \\{[^}]*var\\(--${role}\\)`));
  assert.match(await readFile(new URL("./share.tsx", import.meta.url), "utf8"), /<meter [^>]*low=\{0\.85\}/);
});
