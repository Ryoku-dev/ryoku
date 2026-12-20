import assert from "node:assert/strict";
import { test } from "node:test";
import { merge } from "../src/store/merge.ts";

const layer = (id: string, x = 0.5, y = 0.5) => ({ id, x, y });

test("different fields from each side are both kept", () => {
  const base = { name: "a", card: { palette: { ink: "#000", accent: "#111" } }, layers: [layer("l1")] };
  const local = { ...base, name: "mine", layers: [layer("l1", 0.2)] };
  const remote = { ...base, card: { palette: { ink: "#000", accent: "#fff" } }, layers: [layer("l1", 0.5, 0.9)] };
  assert.deepEqual(merge(base, local, remote), {
    value: { name: "mine", card: { palette: { ink: "#000", accent: "#fff" } }, layers: [layer("l1", 0.2, 0.9)] },
    conflicts: [],
  });
});

test("the same field changed on both sides: local wins and the path is reported", () => {
  const base = { name: "a", layers: [layer("l1")] };
  const result = merge(base, { name: "mine", layers: [layer("l1", 0.1)] }, { name: "theirs", layers: [layer("l1", 0.9)] });
  assert.deepEqual(result.value, { name: "mine", layers: [layer("l1", 0.1)] });
  assert.deepEqual(result.conflicts, ["name", "layers.l1.x"]);
});

test("layers added, removed and moved on either side", () => {
  const base = { layers: [layer("a"), layer("b"), layer("c")] };
  // local adds d after a and removes c; remote adds e at the end and moves b to the front
  const local = { layers: [layer("a"), layer("d"), layer("b")] };
  const remote = { layers: [layer("b"), layer("a"), layer("c"), layer("e")] };
  const result = merge(base, local, remote);
  assert.deepEqual(result.value.layers.map(item => item.id), ["b", "a", "d", "e"]);
  assert.deepEqual(result.conflicts, []);
  // a layer removed here but edited there stays removed, and is reported
  const edited = merge(base, { layers: [layer("a"), layer("b")] }, { layers: [layer("a"), layer("b"), layer("c", 0.1)] });
  assert.deepEqual(edited.value.layers.map(item => item.id), ["a", "b"]);
  assert.deepEqual(edited.conflicts, ["layers.c"]);
  // a layer edited here but removed there is kept
  const kept = merge(base, { layers: [layer("a"), layer("b"), layer("c", 0.2)] }, { layers: [layer("a"), layer("b")] });
  assert.deepEqual(kept.value.layers.map(item => item.id), ["a", "b", "c"]);
});

test("lists without ids are taken whole", () => {
  const base = { motion: [{ preset: "spin" }] };
  const result = merge(base, { motion: [{ preset: "bob" }] }, { motion: [{ preset: "sway" }] });
  assert.deepEqual(result.value, { motion: [{ preset: "bob" }] });
  assert.deepEqual(result.conflicts, ["motion"]);
});
