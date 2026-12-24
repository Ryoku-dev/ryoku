// The Share and Badge areas of main (electron/ipc/{share,badge}.mts) against a
// fake ryoku-hub on PATH that logs what it was asked: a card is drawn once and that file is shown,
// copied and saved, a video card is the PNG only, Back to stock keeps the old profile for the undo, and the removed upload and owner commands never reach Go.
import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, beforeEach, test } from "node:test";
import { HubError } from "../electron/hub.mts";
import * as badge from "../electron/ipc/badge.mts";
import { grant } from "../electron/picks.mts";
import * as share from "../electron/ipc/share.mts";

let dir = "", log = "", pictures = "", runtime = "";
const ID = "0123456789ab";
before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-share-"));
  pictures = join(dir, "pictures");
  runtime = join(dir, "run");
  await mkdir(pictures);
  await mkdir(runtime);
  log = join(dir, "log");
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "$FAKE_HUB_LOG"
case "$1 $2" in
  "studio worn") [ "$FAKE_WORN" = broken ] && { echo '{"error":"hub busy"}'; exit 1; }; [ "$FAKE_WORN" = none ] && echo '{"live":null}' || echo '{"live":{"id":"${ID}","name":"Fox","dir":"/x"}}' ;;
  "studio video") case "$FAKE_VIDEO" in yes) echo "{\\"revision\\":\\"$(cat "$FAKE_HUB_LOG.rev" 2>/dev/null || echo aaaaaaaaaaaaaaaaaaaaaaaa)\\"}" ;; fail) echo '{"error":"damaged"}'; exit 1 ;; *) echo '{}' ;; esac ;;
  "cards render") printf 'FAKE' > "$5"; [ "$FAKE_VIDEO_BUMP" = 1 ] && echo bbbbbbbbbbbbbbbbbbbbbbbb > "$FAKE_HUB_LOG.rev"; echo "{\\"file\\":\\"$5\\"}" ;;
  "studio render") printf 'FAKE' > "$4"; [ "$FAKE_VIDEO_BUMP" = 1 ] && echo bbbbbbbbbbbbbbbbbbbbbbbb > "$FAKE_HUB_LOG.rev"; echo '{"ok":true}' ;;
  "cards copy") [ "$FAKE_COPY" = fail ] && { echo '{"error":"wl-copy: exit status 1"}'; exit 1; }; echo '{"copied":true}' ;;
  "profile get") if [ -e "$FAKE_HUB_LOG.reset" ]; then echo '{"hero":{"zoom":1},"text":{"name":"Stock","tagline":"fresh"},"badge":"on"}'; else echo '{"hero":{"zoom":2},"text":{"name":"Ada","epithets":["a","b"]},"style":"mono"}'; fi ;;
  "profile reset") touch "$FAKE_HUB_LOG.reset"; echo '{}' ;;
  "profile set") echo '{}' ;;
  "badge status") echo '{"request":"r","badge":null}' ;;
  "design wear") echo '{"worn":{"name":"X"}}' ;;
  "design unwear") echo '{}' ;;
  "design check") echo '{"ok":true,"files":[],"bytes":3}' ;;
  *) echo '{}' ;;
esac
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  await writeFile(join(dir, "ryoku-sysinfo"), "#!/bin/sh\nprintf 'Mira\\nhost\\nKite\\nx86_64\\n6.19\\nsh\\nCPU\\n2C / 4T\\nSample RTX 3070\\n\\n1 / 8 GB\\n10\\n10 / 128 GB\\n7\\n2h\\n916\\n1280x720\\n60 Hz\\n'\n");
  await writeFile(join(dir, "ryoku-profile-stats"), "#!/bin/sh\nprintf '0 0\\n0 0\\n'\n");
  await chmod(join(dir, "ryoku-sysinfo"), 0o755);
  await chmod(join(dir, "ryoku-profile-stats"), 0o755);
  process.env.XDG_DATA_HOME = join(dir, "data");
  process.env.PATH = `${dir}:${process.env.PATH}`;
  process.env.FAKE_HUB_LOG = log;
  process.env.XDG_PICTURES_DIR = pictures;
  process.env.XDG_RUNTIME_DIR = runtime;
  process.env.HOME = dir;
});
after(() => rm(dir, { recursive: true, force: true }));
beforeEach(async () => {
  await writeFile(log, "");
  for (const name of await readdir(pictures)) await rm(join(pictures, name));
  await rm(`${log}.rev`, { force: true });
  await rm(`${log}.reset`, { force: true });
  for (const name of ["FAKE_VIDEO_BUMP", "FAKE_WORN", "FAKE_VIDEO", "FAKE_COPY"]) delete process.env[name];
});

type Handler = (payload: unknown, event?: unknown) => unknown;
function area(register: (ctx: never) => void) {
  const handlers = new Map<string, Handler>();
  register({ handle: (channel: string, fn: Handler) => handlers.set(channel, fn), send() {}, window: () => null } as never);
  return async (channel: string, payload?: unknown) => handlers.get(channel)!(payload);
}
const calls = async () => (await readFile(log, "utf8")).trim().split("\n").filter(Boolean);
const fails = (promise: unknown, kind: string, message?: RegExp) => assert.rejects(Promise.resolve(promise), (error: unknown) => {
  assert.ok(error instanceof HubError, String(error));
  assert.equal(error.kind, kind);
  if (message) assert.match(error.message, message);
  return true;
});

type Drawn = { token: string; url: string; bytes: number; problems: unknown[] };
const folders = async () => (await readdir(runtime)).filter(name => name.startsWith("card-studio-share-"));

test("one drawing is what the window shows, what Copy hands over and what Save keeps", async () => {
  const call = area(share.register);
  process.env.FAKE_WORN = "none";
  const { token, url, bytes } = await call("studio:share:draw", { kind: "png", name: "Mira" }) as Drawn;
  assert.equal(url, `studio://share/${token}.png`);
  assert.equal(bytes, 4);
  const seen = await share.shareResponse(url);
  assert.equal(await seen.text(), "FAKE");
  assert.equal(seen.headers.get("content-type"), "image/png");
  assert.equal((await share.shareResponse(url.replace(".png", ".gif"))).status, 404);
  await call("studio:share:copy", { token });
  assert.deepEqual(await call("studio:share:save", { token }), { shown: "~/pictures/Mira.png" });
  assert.deepEqual(await call("studio:share:save", { token }), { shown: "~/pictures/Mira 2.png" });
  const lines = await calls();
  const renders = lines.filter(line => line.startsWith("cards render"));
  assert.equal(renders.length, 1, "one render for all of it");
  assert.match(renders[0], new RegExp(`^cards render own still ${runtime}/card-studio-share-\\w+/Mira\\.png$`));
  assert.ok(lines.includes(`cards copy ${renders[0].split(" ").at(-1)}`));
  await call("studio:share:close");
  assert.deepEqual(await folders(), []);
  assert.equal((await share.shareResponse(url)).status, 404);
  await fails(call("studio:share:copy", { token }), "input", /Close Share/);
});

test("a design is drawn at the revision the window saved, and each kind in its own file type", async () => {
  const call = area(share.register), base = "0".repeat(32);
  for (const [kind, extension, extra] of [["gif", "gif", ""], ["card", "ryokucard", ""], ["sticker", "png", " --plane sticker"]]) {
    await call("studio:share:draw", { id: ID, base, kind, name: "Fox" });
    assert.match((await calls()).findLast(line => line.startsWith("studio render"))!, new RegExp(`^studio render ${ID} \\S+/Fox\\.${extension} --base ${base}${extra}$`));
  }
  await call("studio:share:draw", { id: ID, kind: "png", name: "Fox", code: "0.035,0.975" });
  assert.match((await calls()).at(-2)!, /Fox\.png --code 0\.035,0\.975$/);
  await fails(call("studio:share:draw", { id: ID, kind: "png", code: "--front" }), "input");
  await fails(call("studio:share:draw", { id: "../x", kind: "png" }), "input");
  await fails(call("studio:share:draw", { id: ID, kind: "constructor" }), "input");
  await call("studio:share:close");
});

test("a failed clipboard offer says so, and the picture stays to try again or save", async () => {
  process.env.FAKE_COPY = "fail";
  const call = area(share.register);
  const { token } = await call("studio:share:draw", { id: ID, kind: "png", name: "Fox" }) as Drawn;
  await fails(call("studio:share:copy", { token }), "error", /wl-copy/);
  await call("studio:share:save", { token });
  await call("studio:share:close");
});

test("a video card shares the signed PNG only, and waits for the video check", async () => {
  process.env.FAKE_VIDEO = "yes";
  const call = area(share.register);
  await fails(call("studio:share:draw", { id: ID, kind: "gif" }), "input", /Share a video as the original PNG/);
  await call("studio:share:draw", { id: ID, kind: "png" });
  process.env.FAKE_VIDEO = "fail";
  await fails(call("studio:share:draw", { id: ID, kind: "png" }), "input", /Could not verify the saved video/);
  await call("studio:share:close");
});

test("a video that changes while the card draws is not offered, and the file goes", async () => {
  process.env.FAKE_VIDEO = "yes";
  process.env.FAKE_VIDEO_BUMP = "1";
  await fails(area(share.register)("studio:share:draw", { id: ID, kind: "png" }), "input", /The video changed\. Share the card again/);
  assert.deepEqual(await folders(), []);
});

test("the classic card is sent only while it is certain that nothing is worn over it", async () => {
  const call = area(share.register);
  assert.deepEqual(await call("studio:share:state"), { worn: { id: ID, name: "Fox" }, failed: false });
  await fails(call("studio:share:draw", { kind: "png" }), "input", /The card changed/);
  process.env.FAKE_WORN = "broken";
  assert.deepEqual(await call("studio:share:state"), { worn: null, failed: true });
  await fails(call("studio:share:draw", { kind: "png" }), "input", /The card changed/);
});

test("Back to stock keeps the old profile, and the undo writes it back through profile set", async () => {
  const call = area(share.register);
  const { before } = await call("studio:share:stock") as { before: Record<string, unknown> };
  assert.deepEqual(before.hero, { zoom: 2 });
  assert.deepEqual((await calls()).slice(-2), ["profile get", "profile reset"]);
  await call("studio:share:restore", { profile: before });
  assert.equal((await calls()).at(-1), 'profile set hero={"zoom":2} text.name=Ada text.epithets=["a","b"] style="mono"');
  // stock wrote text.tagline and badge that the old profile never had: they are unset, not left behind
  const unsets = (await calls()).filter(line => line.startsWith("profile unset"));
  assert.deepEqual(unsets, ["profile unset text.tagline", "profile unset badge"]);
  await call("studio:share:restore", { profile: {} });
  assert.equal((await calls()).filter(line => line.startsWith("profile set")).length, 1);
});

test("badge jobs are checked, and each ends with a fresh badge status", async () => {
  const call = area(badge.register);
  const done = await call("studio:badge:job", { action: "unwear" }) as { status: { request: string } };
  assert.equal(done.status.request, "r");
  assert.deepEqual((await calls()).slice(-2), ["design unwear", "badge status"]);
  await fails(call("studio:badge:job", { action: "wear", folder: "/home/me/Designs/fox" }), "input", /again/);
  grant("/home/me/Designs/fox");
  await call("studio:badge:job", { action: "wear", folder: "/home/me/Designs/fox" });
  assert.ok((await calls()).includes("design wear /home/me/Designs/fox"));
  for (const bad of [{ action: "check", folder: "relative" }, { action: "activate", code: "--help" },
    { action: "rm" }, { action: "pack", folder: "/home/me/Designs/fox", out: "b" }]) {
    await fails(call("studio:badge:job", bad), "input");
  }
});

test("owner tools, online, erase, sync and design review are not badge actions any more", async () => {
  const call = area(badge.register);
  const lines = (await calls()).length;
  const gone = [{ action: "issue", request: "abc", login: "ada", role: "tester" }, { action: "revoke", code: "x1" }, { action: "fetch", sha: "abc123" },
    { action: "online", on: true }, { action: "erase" }, { action: "sync" }, { action: "retire" }];
  for (const job of gone) await fails(call("studio:badge:job", job), "input");
  assert.equal((await calls()).length, lines, "nothing reached the hub");
});

test("a design pack is a .zip in a folder the person chose or in Downloads", async () => {
  const call = area(badge.register);
  grant("/home/me/Designs/fox");
  const pack = (out: string) => call("studio:badge:job", { action: "pack", folder: "/home/me/Designs/fox", out });
  await fails(pack("/home/me/.bashrc"), "input");
  await fails(pack("/home/me/Documents/fox.zip"), "input", /Choose where to save/);
  await fails(pack("/home/me/Documents/fox.zip"), "input", /Choose button/);
  await pack(`${dir}/Downloads/fox.zip`);
  grant("/home/me/Saved");
  await pack("/home/me/Saved/fox.zip");
  // the save dialog grants the file itself, so a pack may go to the exact name the person chose
  grant("/home/me/Elsewhere/mine.zip");
  await pack("/home/me/Elsewhere/mine.zip");
  await fails(pack("/home/me/Elsewhere/other.zip"), "input", /Choose where to save/);
  assert.ok((await calls()).includes("design pack /home/me/Designs/fox /home/me/Saved/fox.zip"));
});

test("a wear that answers with no worn design is an unreadable answer", async () => {
  const call = area(badge.register);
  grant("/x");
  // the fake answers design wear with no worn design: the tab treats that as an unreadable answer
  const stub = await readFile(join(dir, "ryoku-hub"), "utf8");
  await writeFile(join(dir, "ryoku-hub"), stub.replace(`"design wear") echo '{"worn":{"name":"X"}}'`, `"design wear") echo '{}'`));
  await assert.rejects(Promise.resolve(call("studio:badge:job", { action: "wear", folder: "/x" })), (error: unknown) => {
    assert.ok(error instanceof HubError);
    assert.equal(error.kind, "output");
    return true;
  });
  await writeFile(join(dir, "ryoku-hub"), stub);
});
