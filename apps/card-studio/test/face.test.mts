// The moving face: cache, one slot, superseded and quit aborts, the quiet conflict, and the
// studio://face route. Runs electron/face.mts against a fake ryoku-hub on PATH.
import assert from "node:assert/strict";
import { chmod, mkdtemp, readdir, readFile, rm, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { abortFaces, faceRender } from "../electron/face.mts";
import { route } from "../electron/paths.mts";

const ID = "0123456789ab";
const md = (n: number) => n.toString(16).padStart(32, "0");
let dir = "", root = "", log = "";
const yes = async () => true;

before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-face-"));
  root = join(dir, "cache");
  log = join(dir, "log");
  // $4 is the output, $6 the base; a base ending in 9 is stale, in 8 is slow
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "start $4 $6" >> "${log}"
case "$6" in
  *9) echo '{"error":"changed","md5":"x"}'; exit 1 ;;
  *8) sleep 5 ;;
  *7) sleep 0.4 ;;
  *a) echo webp > "$4"; echo '{"file":"'$4'","bytes":5,"fps":12,"frames":72,"width":630,"height":880,"loop":6,"problems":[{"problem":"face did not load"}]}'; exit 0 ;;
esac
echo webp > "$4"
echo "end $6" >> "${log}"
echo '{"file":"'$4'","bytes":5,"fps":12,"frames":72,"width":630,"height":880,"loop":6,"problems":[]}'
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
});
after(() => rm(dir, { recursive: true, force: true }));
const lines = async () => (await readFile(log, "utf8").catch(() => "")).split("\n").filter(Boolean);

test("a render is cached per revision and answered from disk the second time", async () => {
  const first = await faceRender(ID, md(1), yes, root);
  assert.deepEqual(first, { url: `studio://face/${ID}/${md(1)}.webp`, fps: 12, frames: 72, loop: 6 });
  const before = (await lines()).length;
  assert.deepEqual(await faceRender(ID, md(1), yes, root), first);
  assert.equal((await lines()).length, before);
  assert.deepEqual((await readdir(join(root, ID))).sort(), [`${md(1)}.json`, `${md(1)}.webp`]);
});

test("older revisions are pruned, the newest two stay", async () => {
  for (const n of [2, 3]) {
    await faceRender(ID, md(n), yes, root);
    await utimes(join(root, ID, `${md(n)}.webp`), new Date(Date.now() + n * 1000), new Date(Date.now() + n * 1000));
  }
  const left = (await readdir(join(root, ID))).filter(n => n.endsWith(".webp")).sort();
  assert.deepEqual(left, [`${md(2)}.webp`, `${md(3)}.webp`]);
  assert.ok(!(await readdir(join(root, ID))).includes(`${md(1)}.json`));
});

test("an older Hub without render-webp answers a failure, not a render", async () => {
  const answer = await faceRender("aaaaaaaaaaaa", md(4), async () => false, root);
  assert.ok(answer && "failed" in answer);
});

test("a face that did not load is a failure and is not cached", async () => {
  const answer = await faceRender("ffffffffffff", md(10), yes, root);
  assert.deepEqual(answer, { failed: "face did not load" });
  assert.deepEqual(await readdir(join(root, "ffffffffffff")), []);
});

test("a stale base is quiet", async () => {
  assert.equal(await faceRender("bbbbbbbbbbbb", md(9), yes, root), null);
});

test("a newer revision aborts the one in flight, and only one render runs at a time", async () => {
  const a = faceRender("cccccccccccc", md(8), yes, root);
  await new Promise(r => setTimeout(r, 200));
  const b = faceRender("cccccccccccc", md(5), yes, root);
  assert.equal(await a, null);
  assert.ok(await b && !("failed" in (await b)!));
  // a different design waits for the slot
  const slow = faceRender("dddddddddddd", md(7), yes, root);
  const other = faceRender("eeeeeeeeeeee", md(6), yes, root);
  await Promise.all([slow, other]);
  const l = await lines();
  const at = (s: string) => l.findIndex(x => x === s);
  assert.ok(at(`end ${md(7)}`) < at(`start ${join(root, "eeeeeeeeeeee", `.${md(6)}.part.webp`)} ${md(6)}`));
});

test("the same revision asked twice shares one render", async () => {
  const before = (await lines()).filter(l => l.startsWith("start")).length;
  const [x, y] = await Promise.all([faceRender("ffffffffffff", md(5), yes, root), faceRender("ffffffffffff", md(5), yes, root)]);
  assert.deepEqual(x, y);
  assert.equal((await lines()).filter(l => l.startsWith("start")).length, before + 1);
});

test("quitting aborts a running render and leaves no part file", async () => {
  const run = faceRender("111111111111", md(8), yes, root);
  await new Promise(r => setTimeout(r, 200));
  abortFaces();
  assert.equal(await run, null);
  assert.deepEqual(await readdir(join(root, "111111111111")), []);
});

test("studio://face serves only <id>/<md5>.webp under the cache root", () => {
  const roots = { app: "/a", projects: "/p", studio: null, face: root };
  assert.deepEqual(route(`studio://face/${ID}/${md(1)}.webp`, roots), { root, file: `${ID}/${md(1)}.webp`, type: "image/webp", app: false });
  for (const bad of [`${ID}/${md(1)}.png`, `${ID}/${md(1)}.json`, `${ID}/../${md(1)}.webp`, `${ID}/.${md(1)}.part.webp`, `${ID}/${md(1)}.webp/x`,
    `${ID.slice(1)}/${md(1)}.webp`, `${ID}/${md(1).slice(1)}.webp`, `../${md(1)}.webp`, `${ID}/%2e%2e%2f${md(1)}.webp`]) {
    assert.equal(route(`studio://face/${bad}`, roots), null, bad);
  }
  assert.equal(route(`studio://face/${ID}/${md(1)}.webp?v=1`, roots), null);
  assert.equal(route(`studio://face/${ID}/${md(1)}.webp`, { ...roots, face: undefined }), null);
});
