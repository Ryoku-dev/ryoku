// A picture that cannot be added leaves no blank design behind (DS-7): the bridge is scripted.
import assert from "node:assert/strict";
import { test } from "node:test";

const calls: string[] = [];
const g = globalThis as unknown as Record<string, unknown>;
g.window = globalThis;
g.document = { documentElement: {} };
g.studio = {
  on: () => () => {},
  async invoke(channel: string) {
    calls.push(channel);
    if (channel === "studio:words:get") return { ok: true, value: { lang: "en", dir: "ltr", words: {} } };
    if (channel === "studio:core:capabilities") return { ok: true, value: { readOnly: null } };
    if (channel === "studio:core:projects") return { ok: true, value: [{ id: "a", name: "My card" }] };
    if (channel === "studio:core:create") return { ok: true, value: { id: "0123456789ab" } };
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
