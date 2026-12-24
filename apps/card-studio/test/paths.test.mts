// studio:// URLs to files: only the names Go makes, and never a path out of a root.
import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { readContained, route } from "../electron/paths.mts";

const roots = { app: "/app/dist", projects: "/data/projects", cards: "/data/cards", studio: "/hub/studio" };
const id = "0123456789ab";
const asset = "0123456789abcdef";

test("each host serves only its own names", () => {
  assert.deepEqual(route("studio://app/", roots), { root: "/app/dist", file: "index.html", type: "text/html", app: true });
  assert.equal(route("studio://app/assets/index-x.js", roots)?.type, "text/javascript");
  assert.equal(route("studio://app/fonts/Geologica-Bold.ttf", roots)?.type, "font/ttf");
  assert.deepEqual(route(`studio://project/${id}/asset/${asset}.webp`, roots),
    { root: "/data/projects", file: `${id}/assets/${asset}.webp`, type: "image/webp", app: false });
  assert.equal(route(`studio://project/${id}/thumb.png`, roots)?.file, `${id}/thumb.png`);
  // a traded design is drawn from the folder Go rebuilt inside the friend's card, its pictures only
  assert.deepEqual(route(`studio://project/${asset}/asset/${asset}.png`, roots),
    { root: "/data/cards", file: `${asset}/design/assets/${asset}.png`, type: "image/png", app: false });
  // a saved video's poster, one URL per revision; no other name takes a query
  assert.deepEqual(route(`studio://project/${id}/video/poster.png?v=ab12.3-x`, roots),
    { root: "/data/projects", file: `${id}/video/poster.png`, type: "image/png", app: false });
  assert.equal(route(`studio://project/${id}/video/poster.png`, roots)?.file, `${id}/video/poster.png`);
  assert.equal(route("studio://library/game-icons/fox.svg", roots)?.root, "/hub/studio/library");
  assert.equal(route("studio://templates/neon.png", roots)?.file, "neon.png");
  assert.equal(route("studio://posters/pond-night.webp", roots)?.root, "/hub/components/about/scenes");
  // URLs arrive normalized, so dots never climb out of a root
  assert.deepEqual(route("studio://library/../../etc/passwd.svg", roots)?.file, "etc/passwd.svg");
  for (const url of [
    "studio://app/../secret", "studio://app/.env", "studio://app/a/.hidden.js", "studio://app/x.exe", "studio://app/index.html?x=1",
    `studio://project/${id}/asset/${asset}.html`, `studio://project/${id}/project.json`, `studio://project/${id}/qml/Face.qml`,
    `studio://project/${id.toUpperCase()}/thumb.png`, "studio://posters/pond.png",
    `studio://project/${asset}/thumb.png`, `studio://project/${asset}/design/project.json`, `studio://project/${asset}/asset/../../card.ryocard`,
    `studio://project/${id}/video/poster.png?v=../x`, `studio://project/${id}/video/poster.png?x=1`, `studio://project/${id}/video/video.mp4`,
    `studio://project/${id}/video/poster.png/x`, `studio://project/${id}/thumb.png?v=1`, `studio://project/${id}/video/poster.webp`,
    "studio://elsewhere/x.png", "file:///etc/passwd", "studio://user@app/index.html", "studio://app:1/index.html",
  ]) assert.equal(route(url, roots), null, url);
  assert.equal(route("studio://templates/neon.png", { ...roots, studio: null }), null);
});

test("a link that leads out of its root reads as nothing", async t => {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-paths-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const root = join(dir, "root");
  await mkdir(join(root, "folder"), { recursive: true });
  await writeFile(join(root, "inside.png"), "picture");
  await writeFile(join(dir, "outside.png"), "secret");
  await symlink(join(dir, "outside.png"), join(root, "out.png"));
  await symlink(join(root, "inside.png"), join(root, "alias.png"));
  assert.equal(String(await readContained(root, "inside.png")), "picture");
  assert.equal(String(await readContained(root, "alias.png")), "picture");
  assert.equal(await readContained(root, "out.png"), null);
  assert.equal(await readContained(root, "folder"), null);
  assert.equal(await readContained(root, "nothing.png"), null);
  assert.equal(await readContained(root, "../outside.png"), null);
});
