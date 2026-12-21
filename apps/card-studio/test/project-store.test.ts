// The ProjectStore contract through its in-memory fake (src/shared/store.ts): one test per rule.
import assert from "node:assert/strict";
import { test, type TestContext } from "node:test";
import type { Project } from "../src/shared/project.ts";
import { createFakeStore } from "../src/shared/store.ts";

const ID = "0123456789ab";
const design = (name: string, layers = ["a", "b"]) => ({ name, layers: layers.map(id => ({ id })) }) as unknown as Project;
const rename = (name: string) => (project: Project) => ({ ...project, name });
const names = (projects: Project[]) => projects.map(project => project.name);
// timers and Date.now stand still unless a test ticks them; a turn of the event loop lets the
// fake disk answer
const clock = (t: TestContext) => t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
const settle = () => new Promise(resolve => setImmediate(resolve));

test("changes with one key within 1000 ms are one undo step, saved 800 ms after the last", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  for (const name of ["s", "st", "sta"]) {
    store.change("name", rename(name));
    t.mock.timers.tick(400);
  }
  t.mock.timers.tick(700);
  await settle();
  assert.deepEqual(names(store.saves()), ["sta"]);
  store.change("name", rename("later"));
  store.change("colour", rename("other"));
  store.undo();
  assert.equal(store.project!.name, "later");
  store.undo();
  assert.equal(store.project!.name, "sta");
  store.undo();
  assert.equal(store.project!.name, "start");
  store.undo();
  assert.equal(store.project!.name, "start", "nothing older");
  store.redo();
  store.redo();
  store.redo();
  assert.equal(store.project!.name, "other");
});

test("undo keeps the newest 200 steps and a new change ends redo", t => {
  clock(t);
  const store = createFakeStore(design("0"), ID);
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
  const store = createFakeStore(design("start"), ID);
  store.change("name", rename("before"));
  store.begin("drag");
  for (const name of ["a", "b", "c"]) {
    store.change(`move ${name}`, rename(name));
    assert.equal(store.project!.name, name);
    t.mock.timers.tick(900);
  }
  await settle();
  assert.deepEqual(store.saves(), [], "no autosave mid-gesture");
  let flushed = false;
  const flush = store.flush().then(() => { flushed = true; });
  await settle();
  assert.equal(flushed, false, "flush waits for the gesture");
  store.commit();
  await flush;
  assert.deepEqual(names(store.saves()), ["c"]);
  store.undo();
  assert.equal(store.project!.name, "before");
  store.redo();
  t.mock.timers.tick(800);
  await settle();
  assert.deepEqual(names(store.saves()), ["c"], "the redo is the saved project again");
  store.begin("drag");
  store.change("move", rename("d"));
  store.commit();
  t.mock.timers.tick(799);
  await settle();
  assert.equal(store.saves().length, 1);
  t.mock.timers.tick(1);
  await settle();
  assert.deepEqual(names(store.saves()), ["c", "d"], "autosave runs 800 ms after commit");
});

test("flush resolves once the disk holds the revision; later edits stay dirty", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  store.change("name", rename("one"));
  const flush = store.flush();
  assert.equal(store.saving, true);
  store.change("name", rename("two"));
  await flush;
  assert.deepEqual(names(store.saves()), ["one"]);
  assert.equal(store.dirty, true);
  await store.flush();
  assert.deepEqual(names(store.saves()), ["one", "two"]);
  assert.equal(store.dirty, false);
  assert.equal(store.saving, false);
});

test("flush rejects with the reason after a failed save, then a good save clears it", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  store.failNextSave("error");
  store.change("name", rename("one"));
  await assert.rejects(store.flush(), /refused/);
  assert.match(store.error!, /refused/);
  assert.equal(store.dirty, true, "the edit is kept");
  await store.flush();
  assert.equal(store.error, null);
  assert.deepEqual(names(store.saves()), ["one"]);
});

test("an outside edit while clean is adopted as one undo step and heard", t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  const heard: number[] = [];
  store.onOutside(revision => heard.push(revision));
  store.select(["a", "b"]);
  store.outside(design("theirs", ["a"]));
  assert.equal(store.project!.name, "theirs");
  assert.equal(store.dirty, false);
  assert.equal(store.conflict, null);
  assert.deepEqual(store.selection, ["a"]);
  assert.deepEqual(heard, [store.revision]);
  store.outside(design("theirs", ["a"]));
  assert.equal(heard.length, 1, "the same bytes again are nothing new");
  store.undo();
  assert.equal(store.project!.name, "start");
});

test("an own save coming back is not an outside edit, and one landing mid-save waits for it (R20)", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  const heard: number[] = [];
  store.onOutside(revision => heard.push(revision));
  store.change("name", rename("mine"));
  await store.flush();
  store.outside(store.saves()[0]);
  assert.deepEqual(heard, []);
  store.change("name", rename("mine again"));
  const flush = store.flush();
  store.outside(design("theirs"));
  assert.equal(store.conflict, null, "held until the save answers");
  await assert.rejects(flush, /changed outside/);
  assert.equal(store.conflict!.project!.name, "theirs");
  assert.equal(heard.length, 1);
  assert.deepEqual(names(store.saves()), ["mine"]);
});

test("an outside edit while dirty raises one conflict that follows the newest write", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  const heard: number[] = [];
  store.onOutside(revision => heard.push(revision));
  store.change("name", rename("mine"));
  store.outside(design("first"));
  const first = store.conflict!;
  assert.equal(first.project!.name, "first");
  assert.equal(first.gone, false);
  store.outside(design("second"));
  assert.equal(store.conflict!.project!.name, "second");
  assert.notEqual(store.conflict!.md5, first.md5);
  assert.equal(store.project!.name, "mine", "the draft stays");
  assert.equal(heard.length, 2);
  store.change("name", rename("mine, edited"));
  assert.equal(store.dirty, true);
  t.mock.timers.tick(5000);
  await settle();
  assert.deepEqual(store.saves(), [], "no autosave while a conflict is open");
  await assert.rejects(store.flush(), /changed outside/);
});

test("a refused save raises the conflict banner; Keep mine saves over theirs", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  store.failNextSave("conflict");
  store.change("name", rename("mine"));
  await assert.rejects(store.flush(), /changed outside/);
  assert.equal(store.dirty, true);
  await store.resolve("mine");
  assert.equal(store.conflict, null);
  assert.equal(store.dirty, false);
  assert.deepEqual(names(store.saves()), ["mine"]);
});

test("Reload theirs is one undo step; Save mine as a copy opens the copy and keeps theirs", async t => {
  clock(t);
  const conflicted = () => {
    const store = createFakeStore(design("start"), ID);
    store.change("name", rename("mine"));
    store.outside(design("theirs"));
    return store;
  };
  const reload = conflicted();
  await reload.resolve("theirs");
  assert.equal(reload.project!.name, "theirs");
  assert.equal(reload.conflict, null);
  assert.equal(reload.dirty, false);
  reload.undo();
  assert.equal(reload.project!.name, "mine");

  const copy = conflicted();
  await copy.resolve("copy");
  assert.match(copy.id!, /^[0-9a-f]{12}$/);
  assert.notEqual(copy.id, ID);
  assert.equal(copy.project!.name, "mine");
  assert.equal(copy.dirty, false);
  assert.deepEqual(names(copy.saves()), ["mine"]);
  await copy.open(ID);
  assert.equal(copy.project!.name, "theirs");
});

test("outside(null) is gone: flush refuses, Keep mine cannot, a copy keeps the work (R21)", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  store.change("name", rename("mine"));
  store.outside(null);
  assert.deepEqual(store.conflict, { md5: null, project: null, gone: true });
  await assert.rejects(store.flush(), /deleted/);
  await assert.rejects(store.open(ID), /deleted/);
  await assert.rejects(store.resolve("mine"), /deleted/);
  await store.resolve("copy");
  assert.notEqual(store.id, ID);
  assert.deepEqual(names(store.saves()), ["mine"]);
  await store.flush();

  const closed = createFakeStore(design("start"), ID);
  closed.outside(null);
  assert.equal(closed.conflict!.gone, true, "gone even when clean");
  await closed.resolve("theirs");
  assert.equal(closed.project, null);
  assert.equal(closed.id, null);
});

test("a preview is dropped by an outside edit, a change, a gesture or open; apply is one step", async t => {
  clock(t);
  const store = createFakeStore(design("start"), ID);
  const proposal = design("proposal");
  const drops: (() => unknown)[] = [
    () => store.outside(design("outside")),
    () => store.change("name", rename("edit")),
    () => store.begin("drag"),
    () => store.open(ID),
  ];
  for (const drop of drops) {
    store.setPreview(proposal);
    assert.equal(store.preview, proposal);
    await drop();
    store.commit();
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
