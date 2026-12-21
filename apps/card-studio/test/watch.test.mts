// The watcher hands over the exact bytes it hashed, and says "gone" when the design disappears.
import assert from "node:assert/strict";
import { mkdir, mkdtemp, rename, rm, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { md5, watchProject, type DiskEvent } from "../electron/watch.mts";

async function folder(t: { after(fn: () => unknown): void }, text: string) {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-watch-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeFile(join(dir, "project.json"), text);
  return dir;
}
const seen = (events: DiskEvent[]) => events.map(event => "gone" in event ? "gone" : `${event.md5} ${event.bytes}`);

test("a rename over project.json is one event with the md5 and the bytes it hashed", async t => {
  const dir = await folder(t, "{}");
  const events: DiskEvent[] = [];
  const stop = watchProject(dir, md5(Buffer.from("{}")), event => events.push(event));
  t.after(stop);
  // Go writes a temporary file and renames it over project.json
  await writeFile(join(dir, ".project.json.tmp"), '{"name":"next"}');
  await rename(join(dir, ".project.json.tmp"), join(dir, "project.json"));
  await writeFile(join(dir, "thumb.png"), "not the project");
  await sleep(400);
  // the same bytes again are no news
  await writeFile(join(dir, "project.json"), '{"name":"next"}');
  await sleep(300);
  assert.deepEqual(seen(events), [`${md5(Buffer.from('{"name":"next"}'))} {"name":"next"}`]);
});

test("a change that landed before the watch started is reported", async t => {
  const dir = await folder(t, '{"name":"theirs"}');
  const events: DiskEvent[] = [];
  t.after(watchProject(dir, md5(Buffer.from("{}")), event => events.push(event)));
  await sleep(300);
  assert.deepEqual(seen(events), [`${md5(Buffer.from('{"name":"theirs"}'))} {"name":"theirs"}`]);
});

test("a deleted or moved design is gone, once", async t => {
  for (const away of [(dir: string) => rm(dir, { recursive: true }), (dir: string) => rename(dir, `${dir}.moved`)]) {
    const dir = await folder(t, "{}");
    t.after(() => rm(`${dir}.moved`, { recursive: true, force: true }));
    await mkdir(join(dir, "assets"));
    const events: DiskEvent[] = [];
    t.after(watchProject(dir, md5(Buffer.from("{}")), event => events.push(event)));
    await sleep(150);
    await away(dir);
    await sleep(400);
    assert.deepEqual(seen(events), ["gone"]);
  }
});

test("a touch that leaves the bytes alone reaches `touched`, not `changed` (a video change)", async t => {
  const dir = await folder(t, "{}");
  const events: DiskEvent[] = [];
  let touches = 0;
  t.after(watchProject(dir, md5(Buffer.from("{}")), event => events.push(event), () => { touches++; }));
  await sleep(300);
  assert.equal(touches, 0, "starting is not a touch");
  const later = new Date(Date.now() + 5000);
  await utimes(join(dir, "project.json"), later, later);
  await sleep(400);
  assert.deepEqual([events.length, touches], [0, 1]);
});
