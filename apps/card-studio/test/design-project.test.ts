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
    if (channel === "studio:editor:import") return { ok: false, error: { kind: "error", message: "not a picture" } };
    return { ok: true, value: null };
  },
};

test("a failed picture import removes the design it made and never opens it", async () => {
  const { makeDesign } = await import("../src/flows/design-project.ts");
  await assert.rejects(makeDesign({ picture: "/x/bad.png" }), /not a picture/);
  assert.deepEqual(calls.filter(c => /create|editor:import|delete|load/.test(c)), ["studio:core:create", "studio:editor:import", "studio:core:delete"]);
});

test("a new design gets a name the shelf does not have yet, within ryoku-hub's 24 characters", async () => {
  const { freshName } = await import("../src/flows/design-project.ts");
  assert.equal(freshName("My card", []), "My card");
  assert.equal(freshName("My card", ["My card", "My card 2"]), "My card 3");
  const long = "IMG_20261224_183022_portrait_final";
  assert.equal(freshName(long, []), "IMG_20261224_183022_port");
  assert.equal(freshName(long, ["IMG_20261224_183022_port"]), "IMG_20261224_183022_po 2");
});
