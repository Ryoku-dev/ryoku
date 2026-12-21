// The real project store (src/store/store.ts) against a fake ryoku-hub disk that compares and
// swaps on md5 as `studio save --base` does: the ProjectStore contract's rules, then what only Go
// brings (R20 echoes and stale reads, R21 copies with dropped files, R23 read only, R40 video).
import assert from "node:assert/strict";
import { createHash, randomBytes } from "node:crypto";
import { test, type TestContext } from "node:test";
import type { ProjectChanged } from "../src/shared/api/core.ts";
import type { Project } from "../src/shared/project.ts";
import { createProjectStore, type Video } from "../src/store/store.ts";

const ID = "0123456789ab";
const GONE = "this project no longer exists";
const design = (name: string, layers = ["a", "b"]) => ({ name, layers: layers.map(id => ({ id, plane: "art0" })) }) as unknown as Project;
const rename = (name: string) => (project: Project) => ({ ...project, name });
const names = (projects: Project[]) => projects.map(project => project.name);
const clock = (t: TestContext) => t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
const settle = async () => { for (let i = 0; i < 5; i++) await new Promise(resolve => setImmediate(resolve)); };
const md5 = (project: Project) => createHash("md5").update(JSON.stringify(project)).digest("hex");

// The disk, Go's answers and the watcher. Saves answer on the next turn; `echo` says when the
// watcher reports the store's own write: "after" its answer (the usual order), "before", or never.
function fakeHub(start: Project, options: { echo?: "after" | "before" | "never" } = {}) {
  const disk = new Map<string, { project: Project; md5: string }>();
  const log: Project[] = [];
  const videos = new Map<string, Video | Error>();
  const dropped: string[] = [];
  let failNext: string | null = null;
  const write = (id: string, project: Project) => {
    const entry = { project: structuredClone(project), md5: md5(project) };
    disk.set(id, entry);
    return entry;
  };
  write(ID, start);
  const store = createProjectStore({
    async load(id) {
      await settle();
      const found = disk.get(id);
      if (!found) throw new Error(GONE);
      return { project: structuredClone(found.project), md5: found.md5 };
    },
    async save(id, project, base) {
      await settle(); // Go takes the lock a moment later: a write meanwhile goes first
      const found = disk.get(id);
      if (failNext) {
        const message = failNext;
        failNext = null;
        throw new Error(message);
      }
      if (!found) throw new Error(GONE);
      if (base !== found.md5) throw Object.assign(new Error("conflict"), { kind: "conflict", data: { md5: found.md5 } });
      const entry = write(id, project);
      log.push(structuredClone(project));
      const event = { id, md5: entry.md5, project: structuredClone(project) };
      if (options.echo === "before") store.disk(event);
      else if (options.echo !== "never") setImmediate(() => store.disk(event));
      await settle();
      return { md5: entry.md5 };
    },
    async copy(_id, project) {
      const id = randomBytes(6).toString("hex");
      const kept = { ...project, layers: project.layers.filter(l => !dropped.includes(l.id)) };
      log.push(structuredClone(kept));
      return { id, md5: write(id, kept).md5, dropped: [...dropped] };
    },
    async video(id) {
      const found = videos.get(id);
      if (found instanceof Error) throw found;
      if (!disk.has(id)) throw new Error(GONE);
      return found ?? null;
    },
  });
  return {
    store, disk, videos, dropped,
    saves: () => log.map(item => structuredClone(item)),
    failNextSave(message = "the disk refused the save") { failNext = message; },
    // another writer, and the event the watcher sends for it
    outside(project: Project | null, id = ID): ProjectChanged {
      if (!project) {
        disk.delete(id);
        const gone = { id, md5: null, gone: true } as const;
        store.disk(gone);
        return gone;
      }
      const event = { id, md5: write(id, project).md5, project: structuredClone(project) };
      store.disk(event);
      return event;
    },
    // another writer the watcher has not reported yet
    sneak(project: Project, id = ID) { return { id, md5: write(id, project).md5, project: structuredClone(project) }; },
  };
}
async function opened(start: Project, options?: Parameters<typeof fakeHub>[1]) {
  const hub = fakeHub(start, options);
  await hub.store.open(ID);
  return hub;
}

test("changes with one key within 1000 ms are one undo step, saved 800 ms after the last", async t => {
  clock(t);
  const { store, saves } = await opened(design("start"));
  for (const name of ["s", "st", "sta"]) {
    store.change("name", rename(name));
    t.mock.timers.tick(400);
  }
  t.mock.timers.tick(700);
  await settle();
  assert.deepEqual(names(saves()), ["sta"]);
  store.change("name", rename("later"));
  store.change("colour", rename("other"));
  store.change("", rename("unkeyed 1"));
  store.change("", rename("unkeyed 2"));
  store.undo();
  assert.equal(store.project!.name, "unkeyed 1", "an empty key never coalesces");
  store.undo();
  store.undo();
  assert.equal(store.project!.name, "later");
  store.undo();
  assert.equal(store.project!.name, "sta");
  store.undo();
  assert.equal(store.project!.name, "start");
  assert.equal(store.canUndo, false);
  store.redo();
  assert.equal(store.project!.name, "sta");
  assert.equal(store.canRedo, true);
});

test("undo keeps the newest 200 steps and a new change ends redo", async t => {
  clock(t);
  const { store } = await opened(design("0"));
  for (let i = 1; i <= 250; i++) store.change(`key ${i}`, rename(String(i)));
  for (let i = 0; i < 250; i++) store.undo();
  assert.equal(store.project!.name, "50");
  store.redo();
  assert.equal(store.project!.name, "51");
  store.change("name", rename("new"));
  store.redo();
  assert.equal(store.project!.name, "new");
});

test("a gesture shows each change at once, holds autosave and is one step", async t => {
  clock(t);
  const { store, saves } = await opened(design("start"));
  store.change("name", rename("before"));
  store.begin("drag");
  assert.equal(store.gesturing, true);
  for (const name of ["a", "b", "c"]) {
    store.change(`move ${name}`, rename(name));
    assert.equal(store.project!.name, name);
    t.mock.timers.tick(900);
  }
  await settle();
  assert.deepEqual(saves(), [], "no autosave mid-gesture");
  let flushed = false;
  const flush = store.flush().then(() => { flushed = true; });
  await settle();
  assert.equal(flushed, false, "flush waits for the gesture");
  store.commit();
  await flush;
  assert.deepEqual(names(saves()), ["c"]);
  store.undo();
  assert.equal(store.project!.name, "before");
  store.redo();

  // an autosave that came due during a gesture without changes still runs after it
  store.change("name", rename("d"));
  store.begin("press");
  t.mock.timers.tick(900);
  await settle();
  store.commit();
  t.mock.timers.tick(800);
  await settle();
  assert.deepEqual(names(saves()), ["c", "d"]);
});

test("a drag shows through live, tells only the live listeners and reaches the project once, as one step", async t => {
  clock(t);
  const { store, saves } = await opened(design("start"));
  store.change("name", rename("before"));
  let told = 0, drawn = 0;
  store.subscribe(() => { told++; });
  store.subscribeLive(() => { drawn++; });
  store.begin("drag");
  const settled = told;
  for (const name of ["a", "b", "c"]) {
    store.drag("move", rename(name));
    assert.equal(store.live!.name, name);
    assert.equal(store.project!.name, "before", "the project waits for the release");
    t.mock.timers.tick(900);
  }
  assert.equal(told, settled, "nothing that reads the store is told while the pointer moves");
  assert.equal(drawn, 3);
  assert.equal(store.dirty, true, "a drag in hand is unsaved work");
  await settle();
  assert.deepEqual(saves(), [], "no autosave mid-drag");
  store.commit();
  assert.equal(store.live, null);
  assert.equal(store.project!.name, "c");
  assert.equal(drawn, 4, "the live listeners hear the end");
  t.mock.timers.tick(800);
  await settle();
  assert.deepEqual(names(saves()), ["c"]);
  store.undo();
  assert.equal(store.project!.name, "before", "one undo step");
  store.redo();
  assert.equal(store.project!.name, "c");

  // outside a gesture it is a plain change; a drag that ends where it began adds no step
  store.drag("name", rename("d"));
  assert.equal(store.project!.name, "d");
  assert.equal(store.live, null);
  store.begin("drag");
  store.drag("move", project => project);
  store.commit();
  store.undo();
  assert.equal(store.project!.name, "c", "the unmoved drag left no step");
});

test("flush resolves once the disk holds the revision; later edits stay dirty", async t => {
  clock(t);
  const { store, saves } = await opened(design("start"));
  store.change("name", rename("one"));
  const flush = store.flush();
  assert.equal(store.saving, true);
  store.change("name", rename("two"));
  await flush;
  assert.deepEqual(names(saves()), ["one"]);
  assert.equal(store.dirty, true);
  await store.flush();
  assert.deepEqual(names(saves()), ["one", "two"]);
  assert.equal(store.dirty, false);
  assert.equal(store.saving, false);
});

test("flush rejects with Go's reason after a failed save, then a good save clears it", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  hub.failNextSave("layer x: unknown kind");
  store.change("name", rename("one"));
  await assert.rejects(store.flush(), /could not be saved\. layer x: unknown kind/);
  assert.match(store.error!, /unknown kind/);
  assert.equal(store.dirty, true, "the edit is kept");
  t.mock.timers.tick(5000);
  await settle();
  assert.deepEqual(hub.saves(), [], "no autosave loop after a failure");
  await store.flush();
  assert.equal(store.error, null);
  assert.deepEqual(names(hub.saves()), ["one"]);
});

test("an outside edit while clean is adopted as one undo step and heard", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  const heard: number[] = [];
  store.onOutside(revision => heard.push(revision));
  store.select(["a", "b"]);
  const event = hub.outside(design("theirs", ["a"]));
  assert.equal(store.project!.name, "theirs");
  assert.equal(store.md5, event.md5, "the base is the md5 of the bytes it holds");
  assert.equal(store.dirty, false);
  assert.equal(store.conflict, null);
  assert.deepEqual(store.selection, ["a"]);
  assert.deepEqual(heard, [store.revision]);
  store.disk(event);
  assert.equal(heard.length, 1, "the same bytes again are nothing new");
  store.undo();
  assert.equal(store.project!.name, "start");
});

for (const echo of ["after", "before", "never"] as const) {
  test(`its own save coming back (${echo} the answer) is nothing new; one landing mid-save waits (R20)`, async t => {
    clock(t);
    const hub = await opened(design("start"), { echo });
    const { store } = hub;
    const heard: number[] = [];
    store.onOutside(revision => heard.push(revision));
    store.change("name", rename("mine"));
    await store.flush();
    await settle();
    for (const name of ["two", "three"]) {
      store.change("name", rename(name));
      await store.flush();
    }
    await settle();
    assert.deepEqual(heard, []);
    assert.equal(store.conflict, null);

    store.change("name", rename("mine again"));
    const flush = store.flush();
    hub.outside(design("theirs"));
    assert.equal(store.conflict, null, "held until the save answers");
    await assert.rejects(flush, /changed outside/);
    assert.equal(store.conflict!.project!.name, "theirs");
    assert.equal(heard.length, 1);
    assert.deepEqual(names(hub.saves()), ["mine", "two", "three"]);
  });
}

test("an outside write that lands after the store's own is adopted once that save answers", async t => {
  clock(t);
  const hub = await opened(design("start"), { echo: "before" });
  const { store } = hub;
  store.change("name", rename("mine"));
  const flush = store.flush();
  await settle(); // the save has written; its answer is still on the way
  const event = hub.sneak(design("theirs"));
  store.disk(event);
  assert.equal(store.project!.name, "mine", "held until the save answers");
  await flush;
  assert.equal(store.project!.name, "theirs");
  assert.equal(store.md5, event.md5);
  store.undo();
  assert.equal(store.project!.name, "mine");
});

test("a late read of the state a save replaced is not someone else's (R20)", async t => {
  clock(t);
  const hub = await opened(design("start"), { echo: "never" });
  const { store } = hub;
  store.change("name", rename("mine"));
  const theirs = hub.sneak(design("theirs"));
  await assert.rejects(store.flush(), /changed outside/);
  assert.equal(store.conflict!.md5, theirs.md5);
  assert.equal(store.conflict!.project, null, "their project arrives with the watcher");
  // Keep mine saves over theirs; the watcher's read of theirs comes only during that save
  const keep = store.resolve("mine");
  store.disk(theirs);
  await keep;
  await settle();
  assert.equal(store.conflict, null);
  assert.equal(store.project!.name, "mine", "theirs, read before the save, is not adopted");
  assert.equal(hub.disk.get(ID)!.project.name, "mine");
});

test("an outside edit while a drag is in hand raises a conflict, and the release still lands", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  store.begin("drag");
  store.drag("move", rename("dragged"));
  hub.outside(design("theirs"));
  assert.equal(store.conflict!.project!.name, "theirs", "the drag is unsaved work, not a clean design");
  assert.equal(store.project!.name, "start");
  store.commit();
  assert.equal(store.project!.name, "dragged", "the draft stays");
});

test("an outside edit while dirty raises one conflict that follows the newest write", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  const heard: number[] = [];
  store.onOutside(revision => heard.push(revision));
  store.change("name", rename("mine"));
  hub.outside(design("first"));
  const first = store.conflict!;
  assert.equal(first.project!.name, "first");
  assert.equal(first.gone, false);
  hub.outside(design("second"));
  assert.equal(store.conflict!.project!.name, "second");
  assert.notEqual(store.conflict!.md5, first.md5);
  assert.equal(store.project!.name, "mine", "the draft stays");
  assert.equal(heard.length, 2);
  store.change("name", rename("mine, edited"));
  assert.equal(store.dirty, true);
  t.mock.timers.tick(5000);
  await settle();
  assert.deepEqual(hub.saves(), [], "no autosave while a conflict is open");
  await assert.rejects(store.flush(), /changed outside/);
});

test("a refused save raises the banner, the watcher fills in theirs; Keep mine saves over theirs", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  const theirs = hub.sneak(design("theirs"));
  store.change("name", rename("mine"));
  await assert.rejects(store.flush(), /changed outside/);
  assert.equal(store.dirty, true);
  store.disk(theirs);
  assert.equal(store.conflict!.project!.name, "theirs");
  await store.resolve("mine");
  assert.equal(store.conflict, null);
  assert.equal(store.dirty, false);
  assert.deepEqual(names(hub.saves()), ["mine"]);
});

test("Reload theirs is one undo step, even before the watcher said; a copy opens and keeps theirs", async t => {
  clock(t);
  const conflicted = async (said: boolean) => {
    const hub = await opened(design("start"));
    hub.store.change("name", rename("mine"));
    if (said) hub.outside(design("theirs"));
    else {
      hub.sneak(design("theirs"));
      await assert.rejects(hub.store.flush(), /changed outside/);
    }
    return hub;
  };
  for (const said of [true, false]) {
    const { store } = await conflicted(said);
    await store.resolve("theirs");
    assert.equal(store.project!.name, "theirs");
    assert.equal(store.conflict, null);
    assert.equal(store.dirty, false);
    store.undo();
    assert.equal(store.project!.name, "mine");
  }

  const hub = await conflicted(true);
  const { store } = hub;
  await store.resolve("copy");
  assert.match(store.id!, /^[0-9a-f]{12}$/);
  assert.notEqual(store.id, ID);
  assert.equal(store.project!.name, "mine");
  assert.equal(store.dirty, false);
  assert.equal(store.md5, hub.disk.get(store.id!)!.md5);
  assert.equal(hub.disk.get(ID)!.project.name, "theirs");
  store.undo();
  assert.equal(store.project!.name, "start", "the copy keeps the history");
  await store.flush();
  await store.open(ID);
  assert.equal(store.project!.name, "theirs");
});

test("gone: flush and Keep mine refuse; Save as a new design lists what was missing (R21)", async t => {
  clock(t);
  const hub = await opened(design("start", ["a", "b", "picture"]));
  const { store } = hub;
  store.change("name", rename("mine"));
  hub.outside(null);
  assert.deepEqual(store.conflict, { md5: null, project: null, gone: true });
  await assert.rejects(store.flush(), /deleted/);
  await assert.rejects(store.open(ID), /deleted/);
  await assert.rejects(store.resolve("mine"), /deleted/);
  hub.dropped.push("picture");
  await store.resolve("copy");
  assert.notEqual(store.id, ID);
  assert.deepEqual(store.project!.layers.map(l => l.id), ["a", "b"], "the copy as Go wrote it");
  assert.equal(store.project!.name, "mine");
  assert.match(store.error!, /missing from the copy: picture/);
  await store.flush();

  const closed = await opened(design("start"));
  closed.outside(null);
  assert.equal(closed.store.conflict!.gone, true, "gone even when clean");
  await closed.store.resolve("theirs");
  assert.equal(closed.store.project, null);
  assert.equal(closed.store.id, null);
});

test("a save that finds the folder gone is a gone conflict", async t => {
  clock(t);
  const hub = await opened(design("start"));
  hub.disk.delete(ID);
  hub.store.change("name", rename("mine"));
  await assert.rejects(hub.store.flush(), /deleted/);
  assert.equal(hub.store.conflict!.gone, true);
});

test("a preview is dropped by an outside edit, a change, a gesture or open; apply is one step", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  const proposal = design("proposal");
  const drops: (() => unknown)[] = [
    () => hub.outside(design("outside")),
    () => store.change("name", rename("edit")),
    () => store.begin("drag"),
    () => store.open(ID),
  ];
  for (const drop of drops) {
    store.setPreview(proposal);
    assert.equal(store.preview, proposal);
    await drop();
    store.commit();
    await store.flush();
    assert.equal(store.preview, null);
    assert.equal(store.applyPreview(), false, "a stale proposal never applies");
  }
  store.begin("drag");
  store.setPreview(proposal);
  assert.equal(store.preview, null, "not shown mid-gesture");
  store.commit();
  store.setPreview(proposal);
  const before = store.project!.name;
  assert.equal(store.applyPreview(), true);
  assert.equal(store.project!.name, "proposal");
  assert.equal(store.preview, null);
  store.undo();
  assert.equal(store.project!.name, before);
});

test("events for a design being opened wait for its load", async t => {
  clock(t);
  const hub = fakeHub(design("start"));
  const { store } = hub;
  const opening = store.open(ID);
  const event = hub.outside(design("right after the load"));
  await opening;
  assert.equal(store.project!.name, "right after the load");
  assert.equal(store.md5, event.md5);
});

test("read only: nothing changes or saves, and the reason stays (R23)", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  store.setReadOnly("Update Ryoku to edit designs here.");
  store.change("name", rename("mine"));
  assert.equal(store.project!.name, "start");
  assert.equal(store.readOnly, "Update Ryoku to edit designs here.");
  hub.outside(design("theirs"));
  assert.equal(store.project!.name, "theirs", "outside edits still show");
});

test("a part moved to another plane than its parent lets go of it", async t => {
  clock(t);
  const start = { name: "rig", layers: [{ id: "a", plane: "art0" }, { id: "b", plane: "art0", parentPart: "a" }] } as unknown as Project;
  const { store } = await opened(start);
  store.change("plane", p => ({ ...p, layers: p.layers.map(l => l.id === "b" ? { ...l, plane: "art1" as const } : l) }));
  assert.equal(store.project!.layers[1].parentPart, "");
});

test("the video is read on open, after a touch and after an outside edit; a failure says so (R40)", async t => {
  clock(t);
  const hub = fakeHub(design("start"));
  const { store, videos } = hub;
  const clip: Video = { revision: "r1", durationMs: 4000, width: 720, height: 1280, audio: true, bytes: 1 << 20, posterMs: 0 };
  videos.set(ID, clip);
  await store.open(ID);
  await settle();
  assert.deepEqual(store.video, clip);
  videos.delete(ID);
  store.touched(ID);
  await settle();
  assert.equal(store.video, null, "a touch with the same bytes reads it again");
  videos.set(ID, { ...clip, revision: "r2" });
  hub.outside(design("theirs"));
  await settle();
  assert.equal((store.video as Video | null)?.revision, "r2");
  videos.set(ID, new Error("bad video"));
  store.touched(ID);
  await settle();
  assert.equal(store.videoFailed, true);
  assert.equal(store.error, null, "a video that fails its check is no failed save: one notice says it");
  videos.set(ID, new Error(GONE));
  store.touched(ID);
  await settle();
  assert.equal(store.conflict!.gone, true, "a design gone under its video check is gone");
});

test("a touch that leaves the video folder alone, as every save does, reads no video", async t => {
  clock(t);
  const { store, videos } = await opened(design("start"));
  await settle();
  let reads = 0;
  const get = videos.get.bind(videos);
  videos.get = key => (reads++, get(key));
  store.touched(ID, "11:100");
  await settle();
  store.touched(ID, "11:100");
  store.touched(ID, "11:100");
  await settle();
  assert.equal(reads, 1, "the same mark again is a save's touch");
  store.touched(ID, "12:200");
  store.touched("fedcba987654", "13:300");
  await settle();
  assert.equal(reads, 2, "a new mark of the open design is a new video");
});

test("an answer asked of one design never lands in the next one opened", async t => {
  clock(t);
  const hub = fakeHub(design("first"));
  const { store } = hub;
  await store.open(ID);
  assert.equal(store.changeFor(ID, "picture", rename("with picture")), true);
  assert.equal(store.project!.name, "with picture");
  await store.flush();
  const other = hub.outside(design("second"), "fedcba987654");
  assert.ok(other);
  await store.open("fedcba987654");
  assert.equal(store.changeFor(ID, "picture", rename("late picture")), false);
  assert.equal(store.project!.name, "second");
  assert.equal(store.canUndo, false);
});

test("a project swapped mid-drag drops the drag and its gesture, and flush and open never wait on one", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  // an open() lands the drag in hand first, then saves it, instead of waiting for a pointerup
  store.begin("drag");
  store.drag("move", rename("dragged"));
  await store.open(ID);
  assert.equal(store.gesturing, false);
  assert.deepEqual(names(hub.saves()), ["dragged"]);
  // a swap by someone else's write (reload theirs) ends the gesture and the late release adds nothing
  store.begin("drag");
  store.drag("move", rename("late"));
  hub.outside(design("theirs"));
  await store.resolve("theirs");
  assert.equal(store.gesturing, false);
  assert.equal(store.live, null);
  store.commit();
  assert.equal(store.project!.name, "theirs", "the release did not re-apply the edit");
  assert.equal(store.dirty, false);
});

test("flush waits for a save in flight even when Undo made the project the saved object again", async t => {
  clock(t);
  const hub = await opened(design("start"));
  const { store } = hub;
  store.change("name", rename("edited"));
  t.mock.timers.tick(800); // the autosave of "edited" starts
  store.undo();
  assert.equal(store.dirty, false, "the saved object is back");
  await store.flush();
  assert.equal(store.saving, false, "flush returned before the write finished");
  assert.deepEqual(names(hub.saves()), ["edited", "start"], "the disk ends on what the person last saw");
});
