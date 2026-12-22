import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdtemp, mkdir, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test, { after } from "node:test";
import { cardCodeFlags, type CardFacts } from "../../../electron/card-facts.mts";
import { badgePacks, cardResponse, currentMedia, listedCards, previewPack } from "../../../electron/card-protocol.mts";

// card-facts.mts loads the hub runner: a ryoku-hub that refuses comes first on PATH (design.md R1)
const fakes = await mkdtemp(join(tmpdir(), "card-data-hub-"));
await writeFile(join(fakes, "ryoku-hub"), "#!/bin/sh\nexit 1\n", { mode: 0o755 });
process.env.PATH = `${fakes}:${process.env.PATH}`;
after(() => rm(fakes, { recursive: true, force: true }));

test("CardCode argv has the best output, a cleaned GPU name and no design flag for sync", () => {
  const flags = cardCodeFlags({
    threads: 8, ramGb: 12, refreshRate: 144, displayWidth: 3440, width: 1280, refresh: 60,
    graphicsClass: 3, builtInBeside: true, strongestGpu: "NVIDIA GeForce Quartz Laptop GPU Max-Q",
    distroId: "void", provider: "example",
  } as CardFacts);
  assert.deepEqual(flags, ["--threads", "8", "--ram", "12", "--refresh", "144", "--width", "3440",
    "--gpu-class", "3", "--igpu=true", "--gpu", "Quartz", "--distro", "void", "--wm", "example"]);
});

test("only listed, unchanged print and scene bytes reach a card", async t => {
  const root = await mkdtemp(join(tmpdir(), "card-images-"));
  const data = process.env.XDG_DATA_HOME;
  process.env.XDG_DATA_HOME = root;
  t.after(async () => {
    if (data === undefined) delete process.env.XDG_DATA_HOME;
    else process.env.XDG_DATA_HOME = data;
    await rm(root, { recursive: true, force: true });
  });
  const dir = join(root, "ryoku", "cards"), id = "aaaabbbbccccdddd";
  await mkdir(dir, { recursive: true });
  const rev = createHash("sha256").update("picture").digest("hex").slice(0, 12);
  const load = (suffix: string) => cardResponse("studio://cards/" + id + suffix);
  for (const suffix of [".png", ".scene.png", ".json"]) await writeFile(join(dir, id + suffix), "picture");
  assert.equal((await load(".png")).status, 404);
  listedCards([{ id, printRev: rev, sceneArtRev: rev }]);
  assert.equal((await load(".png?v=" + rev)).status, 200);
  assert.equal((await load(".json")).status, 404);
  assert.equal((await load(".scene.png")).status, 404);
  listedCards([{ id, printRev: rev, sceneArtRev: rev, scene: {} }]);
  assert.equal((await load(".scene.png")).status, 200);
  await writeFile(join(dir, id + ".png"), "changed");
  assert.equal((await load(".png")).status, 404);
  listedCards([]);
  assert.equal((await load(".scene.png")).status, 404);
});

test("packs and canonical hero media only serve approved picture names", async t => {
  const dir = await mkdtemp(join(tmpdir(), "card-pack-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeFile(join(dir, "art.png"), "image");
  await symlink("art.png", join(dir, "link.png"));
  badgePacks({ worn: { dir, spec: { badge: { emblem: join(dir, "link.png") },
    card: { art: [{ image: join(dir, "art.png") }], frame: join(dir, "../secret.png") } } } });
  assert.equal((await cardResponse("studio://pack/worn/art.png")).status, 200);
  for (const file of ["worn/link.png", "worn/secret.png", "worn/design.json", "design/art.png", "worn/%2e%2e/art.png"])
    assert.equal((await cardResponse("studio://pack/" + file)).status, 404);
  badgePacks({});
  assert.equal((await cardResponse("studio://pack/worn/art.png")).status, 404);
  currentMedia({ file: join(dir, "art.png") });
  assert.equal((await cardResponse("studio://hero/art.png")).status, 404);
});

test("a design the Badge tab previews serves its own pictures by name, survives a status read, and ends with the preview", async t => {
  const dir = await mkdtemp(join(tmpdir(), "card-preview-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeFile(join(dir, "art.png"), "image");
  await writeFile(join(dir, "design.json"), "{}");
  // Go's check names files, not paths; a name that climbs out of the folder is cut to its last part
  previewPack({ dir, spec: { badge: { emblem: "art.png" }, card: { art: [{ image: "../art.png" }], frame: "design.json" } } });
  assert.equal((await cardResponse("studio://pack/preview/art.png?v=" + "0".repeat(11) + "1")).status, 200);
  assert.equal((await cardResponse("studio://pack/preview/design.json")).status, 404);
  badgePacks({});
  assert.equal((await cardResponse("studio://pack/preview/art.png")).status, 200);
  previewPack(null);
  assert.equal((await cardResponse("studio://pack/preview/art.png")).status, 404);
});

test("a received card serves only the print and scene picture Go listed for it", async t => {
  const root = await mkdtemp(join(tmpdir(), "card-traded-"));
  const data = process.env.XDG_DATA_HOME;
  process.env.XDG_DATA_HOME = root;
  t.after(async () => {
    if (data === undefined) delete process.env.XDG_DATA_HOME;
    else process.env.XDG_DATA_HOME = data;
    listedCards([]);
    await rm(root, { recursive: true, force: true });
  });
  const dir = join(root, "ryoku", "cards"), id = "aaaabbbbccccdddd";
  await mkdir(dir, { recursive: true });
  const rev = createHash("sha256").update("print").digest("hex").slice(0, 12);
  await writeFile(join(dir, id + ".png"), "print");
  await writeFile(join(dir, id + "-record.png"), "old record");
  const load = (url: string) => cardResponse(url).then(r => r.status);
  listedCards([{ id, printRev: rev }]);
  assert.deepEqual([await load("studio://cards/" + id + ".png?v=" + rev), await load("studio://cards/" + id + "-record.png")], [200, 404]);
  listedCards([]);
  assert.equal(await load("studio://cards/" + id + ".png?v=" + rev), 404);
});
