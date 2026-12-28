// A picture that cannot be added leaves no blank design behind (DS-7): the bridge is scripted.
import assert from "node:assert/strict";
import { test } from "node:test";

const calls: string[] = [];
let lost = ""; // a design whose picture is gone
const g = globalThis as unknown as Record<string, unknown>;
g.window = globalThis;
g.document = { documentElement: {} };
g.studio = {
  on: () => () => {},
  async invoke(channel: string, payload?: { id?: string }) {
    calls.push(channel);
    if (channel === "studio:words:get") return { ok: true, value: { lang: "en", dir: "ltr", words: {} } };
    if (channel === "studio:core:capabilities") return { ok: true, value: { readOnly: null } };
    if (channel === "studio:core:projects") return { ok: true, value: [{ id: "a", name: "My card" }] };
    if (channel === "studio:core:create") return { ok: true, value: { id: "0123456789ab" } };
    if (channel === "studio:core:load" && payload?.id === lost) return { ok: false, error: { kind: "error", message: 'unknown picture "e6ef528d464baf99.png"' } };
    if (channel === "studio:core:rescue") return { ok: true, value: { id: "ba9876543210" } };
    if (channel === "studio:core:load") return { ok: true, value: { md5: "a".repeat(32), project: { name: "My card 2", layers: [], assets: {}, card: {} } } };
    if (channel === "studio:core:save") return { ok: true, value: { md5: "b".repeat(32) } };
    if (channel === "studio:editor:import") return { ok: false, error: { kind: "error", message: "not a picture" } };
    return { ok: true, value: null };
  },
};

test("a failed picture import removes the design it made and never opens it", async () => {
  const { makeDesign } = await import("../src/flows/design-project.ts");
  await assert.rejects(makeDesign({ picture: "/x/bad.png" }), /not a picture/);
  assert.deepEqual(calls.filter(c => /create|editor:import|delete|load/.test(c)), ["studio:core:create", "studio:editor:import", "studio:core:delete"]);
});

test("a new design starts with nothing to undo", async () => {
  const { makeDesign } = await import("../src/flows/design-project.ts");
  const { store } = await import("../src/store/index.ts");
  g.requestAnimationFrame = () => 0;
  await makeDesign();
  assert.equal(store.project?.card.sticker?.enabled, true, "what makes it a full picture is on it");
  assert.equal(store.canUndo, false);
  store.change("name", p => ({ ...p, name: "Mine" }));
  assert.equal(store.canUndo, true);
  await store.flush();
});

test("a design that lost a file offers a copy without it, and No keeps what is open", async () => {
  const { openDesign } = await import("../src/flows/design-project.ts");
  const { store } = await import("../src/store/index.ts");
  const { answer } = await import("../src/shell/ask.ts");
  const turn = () => new Promise(resolve => setImmediate(resolve));
  lost = "fedcba987654";
  const before = store.id;
  let opening = openDesign(lost);
  await turn();
  answer(1);
  await opening;
  assert.equal(store.id, before);
  opening = openDesign(lost);
  await turn();
  answer(0);
  await opening;
  assert.equal(store.id, "ba9876543210");
});
