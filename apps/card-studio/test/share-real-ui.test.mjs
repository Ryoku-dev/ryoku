// Share's Back to stock and its undo against the real ryoku-hub (WP10a's `profile reset`), and
// `cards render own still` against the real QML card, in the sandbox's private weston. The areas'
// handlers run in this process with the box's environment, so every write lands in the box.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { sandbox } from "../scripts/sandbox.mjs";

const hub = async (box, ...args) => {
  const out = await box.run("ryoku-hub", args);
  assert.equal(out.code, 0, `ryoku-hub ${args.join(" ")}: ${out.stdout}${out.stderr}`);
  return out.stdout.trim() ? JSON.parse(out.stdout) : {};
};

test("Back to stock then undo restores the real profile, and cards render own draws a PNG", { timeout: 600_000 }, async t => {
  const box = await sandbox({ gpu: true });
  const saved = { ...process.env };
  t.after(async () => {
    for (const key of Object.keys(process.env)) if (!(key in saved)) delete process.env[key];
    Object.assign(process.env, saved);
    await box.close();
  });
  Object.assign(process.env, box.env);

  const handlers = new Map();
  const share = await import("../electron/ipc/share.mts");
  share.register({ handle: (channel, fn) => handlers.set(channel, fn), send() {}, window: () => null });
  const call = (channel, payload) => handlers.get(channel)(payload);

  await hub(box, "profile", "set", "text.name=Ada", "text.tagline=Fox", "hero.zoom=1.5", "heroSide=left");
  const before = await hub(box, "profile", "get");
  assert.equal(before.text.name, "Ada");

  const { before: kept } = await call("studio:share:stock");
  assert.deepEqual(kept, before, "the old profile is what comes back for the undo");
  const stock = await hub(box, "profile", "get");
  assert.notEqual(stock.text?.name, "Ada", "stock is not the old profile");

  await call("studio:share:restore", { profile: kept });
  const after = await hub(box, "profile", "get");
  assert.equal(after.text.name, "Ada");
  assert.equal(after.text.tagline, "Fox");
  assert.equal(after.hero.zoom, 1.5);
  assert.equal(after.heroSide, "left");
  for (const key of Object.keys(after)) if (!(key in before)) assert.ok(!(key in stock) || key in before, `${key} came back from stock`);

  const file = join(box.root, "own.png");
  await hub(box, "cards", "render", "own", "still", file);
  const png = await readFile(file);
  assert.equal(png.subarray(1, 4).toString(), "PNG");
});
