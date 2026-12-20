// The store with a fake disk: undo, coalescing, gestures, saves with a base, conflicts and
// outside edits.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { test } from "node:test";
import type { Project } from "../src/shared/project.ts";
import { createStore } from "../src/store/store.ts";

const project = (name: string, layers: { id: string; x: number }[] = []) => ({ name, layers } as unknown as Project);

function disk(start: Project) {
  const md5 = (value: Project) => createHash("md5").update(JSON.stringify(value)).digest("hex");
  const state = { project: start, saves: 0, notes: [] as string[], clock: 0 };
  const store = createStore({
    async load() { return { project: structuredClone(state.project), md5: md5(state.project) }; },
    async save(_id, next, base) {
      if (base !== md5(state.project)) throw Object.assign(new Error("conflict"), { kind: "conflict" });
      state.saves++;
      state.project = structuredClone(next);
      return { md5: md5(state.project) };
    },
    notify: note => { state.notes.push(note); },
    now: () => state.clock,
  });
  return { state, store, md5 };
}

test("undo and redo walk snapshots; one key within a second is one step", async () => {
  const { state, store } = disk(project("start"));
  await store.open("0123456789ab");
  for (const name of ["s", "st", "sta"]) {
    store.commit(current => ({ ...current, name }), "name");
    state.clock += 400;
  }
  state.clock += 2000;
  store.commit(current => ({ ...current, name: "later" }), "name");
  store.undo();
  assert.equal(store.snapshot().project!.name, "sta");
  store.undo();
  assert.equal(store.snapshot().project!.name, "start");
  assert.equal(store.snapshot().canUndo, false);
  store.redo();
  store.redo();
  assert.equal(store.snapshot().project!.name, "later");
  await store.flush();
});

test("a gesture shows values live and commits once on release", async () => {
  const { state, store } = disk(project("start", [{ id: "l1", x: 0 }]));
  await store.open("0123456789ab");
  const seen: number[] = [];
  store.subscribeLive(() => seen.push(store.live()!.layers[0].x));
  const drag = store.gesture();
  for (const x of [0.1, 0.2, 0.3]) drag.move(project("start", [{ id: "l1", x }]));
  assert.equal(store.snapshot().project!.layers[0].x, 0, "nothing committed mid-drag");
  drag.end();
  assert.deepEqual(seen, [0.1, 0.2, 0.3, 0.3, 0.3]);
  assert.equal(store.snapshot().project!.layers[0].x, 0.3);
  assert.equal(store.snapshot().dirty, true);
  assert.equal(await store.flush(), true);
  assert.equal(state.saves, 1);
  store.undo();
  assert.equal(store.snapshot().project!.layers[0].x, 0);
  await store.flush();
});

test("a save refused for a changed base merges the disk in and saves again", async () => {
  const { state, store } = disk(project("start", [{ id: "l1", x: 0 }, { id: "l2", x: 0 }]));
  await store.open("0123456789ab");
  store.commit(current => ({ ...current, layers: [{ id: "l1", x: 0.5 }, current.layers[1]] } as Project), "move");
  // someone else moved l2 meanwhile
  state.project = project("start", [{ id: "l1", x: 0 }, { id: "l2", x: 0.9 }]);
  assert.equal(await store.flush(), true);
  assert.deepEqual(state.project.layers, [{ id: "l1", x: 0.5 }, { id: "l2", x: 0.9 }]);
  assert.equal(store.snapshot().dirty, false);
  assert.deepEqual(state.notes, []);
  // both changed the same layer: local wins and the person is told
  store.commit(current => ({ ...current, layers: [{ id: "l1", x: 0.6 }, current.layers[1]] } as Project), "move");
  state.project = project("start", [{ id: "l1", x: 0.1 }, { id: "l2", x: 0.9 }]);
  assert.equal(await store.flush(), true);
  assert.deepEqual(state.project.layers[0], { id: "l1", x: 0.6 });
  assert.equal(state.notes.length, 1);
});

test("outside edits: own saves are ignored, a clean window takes them as one undo step, a dirty one merges", async () => {
  const { state, store, md5 } = disk(project("start", [{ id: "l1", x: 0 }]));
  await store.open("0123456789ab");
  await store.outside(md5(state.project));
  assert.equal(store.snapshot().canUndo, false, "our own md5 is no news");
  state.project = project("renamed", [{ id: "l1", x: 0 }]);
  await store.outside(md5(state.project));
  assert.equal(store.snapshot().project!.name, "renamed");
  assert.equal(store.snapshot().dirty, false);
  store.undo();
  assert.equal(store.snapshot().project!.name, "start");
  store.redo();
  store.commit(current => ({ ...current, layers: [{ id: "l1", x: 0.4 }] } as Project), "move");
  state.project = project("renamed again", [{ id: "l1", x: 0 }]);
  await store.outside(md5(state.project));
  assert.equal(store.snapshot().project!.name, "renamed again");
  assert.equal(store.snapshot().project!.layers[0].x, 0.4);
  assert.equal(store.snapshot().dirty, true);
  assert.equal(await store.flush(), true);
  assert.deepEqual(state.project, project("renamed again", [{ id: "l1", x: 0.4 }]));
});

test("a failed save keeps the edit and says why; switching waits for a save", async () => {
  const { store } = disk(project("start"));
  const failing = createStore({
    load: async () => ({ project: project("start"), md5: "x" }),
    save: async () => { throw new Error("ryoku-hub did not finish in time."); },
    notify: () => undefined,
  });
  await failing.open("0123456789ab");
  failing.commit(current => ({ ...current, name: "edit" }));
  assert.equal(await failing.flush(), false);
  assert.equal(failing.snapshot().error, "ryoku-hub did not finish in time.");
  assert.equal(failing.snapshot().dirty, true);
  assert.equal(await failing.open("ba9876543210"), false, "the unsaved design stays open");
  assert.equal(failing.snapshot().id, "0123456789ab");
  await store.open("0123456789ab");
  assert.equal(store.snapshot().error, null);
});
