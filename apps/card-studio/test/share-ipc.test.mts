// The Share, Badge and Account areas of main (electron/ipc/{share,badge,account}.mts) against a
// fake ryoku-hub on PATH that logs what it was asked: a Copy goes through `cards copy` from a
// private file, a Save lands in Pictures under a new name, a video card is the PNG only, Back to
// stock keeps the old profile for the undo, and only the three consents' exact words go to Go.
import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, beforeEach, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { HubError } from "../electron/hub.mts";
import * as account from "../electron/ipc/account.mts";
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
  "studio get") echo "\${FAKE_FREE:-false}" ;;
  "studio video") case "$FAKE_VIDEO" in yes) echo "{\\"revision\\":\\"$(cat "$FAKE_HUB_LOG.rev" 2>/dev/null || echo aaaaaaaaaaaaaaaaaaaaaaaa)\\"}" ;; fail) echo '{"error":"damaged"}'; exit 1 ;; *) echo '{}' ;; esac ;;
  "cards render") printf 'FAKE' > "$5"; [ "$FAKE_VIDEO_BUMP" = 1 ] && echo bbbbbbbbbbbbbbbbbbbbbbbb > "$FAKE_HUB_LOG.rev"; echo "{\\"file\\":\\"$5\\"}" ;;
  "studio render") printf 'FAKE' > "$4"; echo '{"ok":true}' ;;
  "cards copy") [ "$FAKE_COPY" = fail ] && { echo '{"error":"wl-copy: exit status 1"}'; exit 1; }; echo '{"copied":true}' ;;
  "profile get") if [ -e "$FAKE_HUB_LOG.reset" ]; then echo '{"hero":{"zoom":1},"text":{"name":"Stock","tagline":"fresh"},"badge":"on"}'; else echo '{"hero":{"zoom":2},"text":{"name":"Ada","epithets":["a","b"]},"style":"mono"}'; fi ;;
  "profile reset") touch "$FAKE_HUB_LOG.reset"; echo '{}' ;;
  "profile set") echo '{}' ;;
  "badge status") [ "$FAKE_OWNER" = 1 ] && owner=true || owner=false; echo "{\\"online\\":true,\\"request\\":\\"r\\",\\"badge\\":null,\\"owner\\":$owner}" ;;
  "badge sync") echo '{"published":true}' ;;
  "design wear") echo '{"worn":{"name":"X"}}' ;;
  "design unwear") echo '{}' ;;
  "design check") echo '{"ok":true,"files":[],"bytes":3}' ;;
  "studio check") [ "$FAKE_CHECK" = bad ] && { echo '{"canSubmit":false,"problems":[{"problem":"low contrast","fix":"darken ink"}]}'; exit 0; }; echo '{"canSubmit":true,"problems":[],"notes":[],"pixels":10,"pixelLimit":100,"frames":{}}' ;;
  "studio pack") echo '{"ok":false,"error":"busy"}'; exit 0 ;;
  "account status") echo '{"state":"signed_in"}' ;;
  "account submission") echo '{"id":"x"}' ;;
  *) echo '{}' ;;
esac
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  // the publish reads the card's facts before it syncs, and runs only while the card is online
  await writeFile(join(dir, "ryoku-sysinfo"), "#!/bin/sh\nprintf 'Mira\\nhost\\nKite\\nx86_64\\n6.19\\nsh\\nCPU\\n2C / 4T\\nSample RTX 3070\\n\\n1 / 8 GB\\n10\\n10 / 128 GB\\n7\\n2h\\n916\\n1280x720\\n60 Hz\\n'\n");
  await writeFile(join(dir, "ryoku-profile-stats"), "#!/bin/sh\nprintf '0 0\\n0 0\\n'\n");
  await chmod(join(dir, "ryoku-sysinfo"), 0o755);
  await chmod(join(dir, "ryoku-profile-stats"), 0o755);
  await mkdir(join(dir, "data", "ryoku", "badge"), { recursive: true });
  await writeFile(join(dir, "data", "ryoku", "badge", "online"), "on");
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
  for (const name of ["FAKE_VIDEO_BUMP", "FAKE_WORN", "FAKE_FREE", "FAKE_VIDEO", "FAKE_COPY", "FAKE_CHECK", "FAKE_OWNER"]) delete process.env[name];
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

test("Share PNG, Copy: rendered into a private file, then handed to cards copy; nothing stays behind", async () => {
  const call = area(share.register);
  const done = await call("studio:share:own", { job: "copy", still: true }) as { copied: boolean; path: string };
  assert.equal(done.copied, true);
  const lines = await calls();
  const render = lines.find(line => line.startsWith("cards render own still "))!;
  assert.match(render, new RegExp(`^cards render own still ${runtime}/card-studio-share-\\w+/card\\.png$`));
  assert.equal(lines.at(-1), `cards copy ${render.split(" ").at(-1)}`);
  assert.deepEqual((await readdir(runtime)).filter(name => name.startsWith("card-studio-share-")), []);
});

test("Share GIF, Save: a new name in Pictures each time, and Go draws it moving", async () => {
  const call = area(share.register);
  const first = await call("studio:share:own", { job: "save", still: false }) as { path: string; shown: string; copied: boolean };
  await new Promise(done => setTimeout(done, 5));
  const second = await call("studio:share:own", { job: "save", still: false }) as { path: string };
  assert.match(first.path, new RegExp(`^${pictures}/ryoku-card-[A-Za-z0-9._-]+-\\d{8}-\\d{6}-\\d{3}\\.gif$`));
  assert.notEqual(first.path, second.path);
  assert.equal(first.copied, false);
  assert.equal((await readdir(pictures)).length, 2);
  assert.ok((await calls()).some(line => line === `cards render own moving ${first.path}`));
  assert.match(share.picturesDir(), /pictures$/);
});

test("a failed clipboard offer says so and still removes the private file", async () => {
  process.env.FAKE_COPY = "fail";
  const call = area(share.register);
  await fails(call("studio:share:own", { job: "copy", still: true }), "error", /wl-copy/);
  assert.deepEqual((await readdir(runtime)).filter(name => name.startsWith("card-studio-share-")), []);
});

test("a worn video card shares the signed PNG only, and waits for the video check", async () => {
  process.env.FAKE_VIDEO = "yes";
  const call = area(share.register);
  assert.deepEqual(await call("studio:share:state"), { worn: { id: ID, name: "Fox" }, free: false, video: true, videoFailed: false, revision: "aaaaaaaaaaaaaaaaaaaaaaaa" });
  await fails(call("studio:share:own", { job: "save", still: false }), "input", /Share a video as the original PNG/);
  await call("studio:share:own", { job: "save", still: true });
  process.env.FAKE_VIDEO = "fail";
  await fails(call("studio:share:own", { job: "save", still: true }), "input", /Could not verify the saved video/);
  assert.equal(((await call("studio:share:state")) as { videoFailed: boolean }).videoFailed, true);
});

test("a video that changes while the card draws is not offered, and the file goes", async () => {
  process.env.FAKE_VIDEO = "yes";
  process.env.FAKE_VIDEO_BUMP = "1";
  const call = area(share.register);
  await fails(call("studio:share:own", { job: "save", still: true }), "input", /The video changed\. Share the card again/);
  assert.deepEqual(await readdir(pictures), []);
});

test("a failed `studio worn` is not read as nothing worn", async () => {
  process.env.FAKE_WORN = "broken";
  const call = area(share.register);
  assert.equal(((await call("studio:share:state")) as { videoFailed: boolean }).videoFailed, true);
  await fails(call("studio:share:own", { job: "save", still: true }), "input", /Could not verify the saved video/);
  assert.deepEqual(await readdir(pictures), []);
});

test("the Advanced rows need the worn Free canvas design, and the sticker is its own plane", async () => {
  const call = area(share.register);
  await fails(call("studio:share:worn", { id: ID, kind: "card", job: "save" }), "input", /Free canvas/);
  process.env.FAKE_FREE = "true";
  await fails(call("studio:share:worn", { id: "ffffffffffff", kind: "card", job: "save" }), "input", /Wear this design/);
  const sticker = await call("studio:share:worn", { id: ID, kind: "sticker", job: "save" }) as { path: string };
  assert.match(sticker.path, /\.png$/);
  const card = await call("studio:share:worn", { id: ID, kind: "card", job: "save" }) as { path: string };
  const lines = await calls();
  assert.ok(lines.includes(`studio render ${ID} ${sticker.path} --plane sticker`));
  assert.ok(lines.includes(`studio render ${ID} ${card.path}`));
  assert.match(card.path, /\.ryokucard$/);
  await fails(call("studio:share:own", { job: "burn", still: true }), "input");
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
  const done = await call("studio:badge:job", { action: "unwear" }) as { status: { online: boolean } };
  assert.equal(done.status.online, true);
  assert.deepEqual((await calls()).slice(-2), ["design unwear", "badge status"]);
  await fails(call("studio:badge:job", { action: "wear", folder: "/home/me/Designs/fox" }), "input", /again/);
  grant("/home/me/Designs/fox");
  await call("studio:badge:job", { action: "wear", folder: "/home/me/Designs/fox" });
  assert.ok((await calls()).includes("design wear /home/me/Designs/fox"));
  process.env.FAKE_OWNER = "1";
  await call("studio:badge:job", { action: "issue", request: "abc", login: "ada", role: "tester", program: " v2 " });
  assert.ok((await calls()).includes("badge issue --issuer owner --request abc --login ada --role tester --program v2"));
  for (const bad of [{ action: "check", folder: "relative" }, { action: "activate", code: "--help" }, { action: "issue", request: "a", login: "b", role: "king" },
    { action: "rm" }, { action: "pack", folder: "/home/me/Designs/fox", out: "b" }]) {
    await fails(call("studio:badge:job", bad), "input");
  }
  await call("studio:badge:job", { action: "online", on: false });
  assert.ok((await calls()).includes("badge online off"));
});

// the owner verbs are refused unless `badge status` says this machine holds the owner key
test("issue, revoke and fetch need the owner's machine; erase and retire stay for everyone", async () => {
  const call = area(badge.register);
  const owners = [{ action: "issue", request: "abc", login: "ada", role: "tester" }, { action: "revoke", code: "x1" }, { action: "fetch", sha: "abc123" }];
  for (const job of owners) {
    await fails(call("studio:badge:job", job), "input", /owner/i);
    process.env.FAKE_OWNER = "1";
    await call("studio:badge:job", job);
    delete process.env.FAKE_OWNER;
  }
  const lines = await calls();
  assert.equal(lines.filter(line => /^badge (issue|revoke)|^design fetch/.test(line)).length, 3, "only the owner's three reached the hub");
  await call("studio:badge:job", { action: "erase" });
  await call("studio:badge:job", { action: "retire" });
  assert.ok((await calls()).includes("design retire"));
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

test("account: only a prepared draft's own words go to Go, and a job needs its uuid", async () => {
  const call = area(account.register);
  const nonce = "n".repeat(43), sha = "a".repeat(64);
  await call("studio:account:submit", { nonce, sha });
  assert.equal((await calls()).at(-1), `account submission submit ${nonce} ${sha} rights policy review`);
  await call("studio:account:prepare", { kind: "design", path: "/p/pack" });
  assert.equal((await calls()).at(-1), "account submission prepare design /p/pack");
  for (const bad of [{ nonce, sha: "x" }, { nonce: "short", sha }, { nonce: "a b".repeat(20), sha }]) {
    await fails(call("studio:account:submit", bad), "input");
  }
  await fails(call("studio:account:prepare", { kind: "other", path: "/p" }), "input");
  await fails(call("studio:account:prepare", { kind: "hero", path: "rel" }), "input");
  const uuid = "123e4567-e89b-12d3-a456-426614174000";
  await call("studio:account:job", { action: "select", id: uuid });
  assert.equal((await calls()).at(-1), `account submission select ${uuid}`);
  await call("studio:account:job", { action: "clear" });
  assert.equal((await calls()).at(-1), "account submission clear");
  await fails(call("studio:account:job", { action: "upload", id: "../x" }), "input");
  await fails(call("studio:account:job", { action: "submit" }), "input");
});

test("Submit checks and packs through Go, and a check that finds fault is an answer", async () => {
  const call = area(account.register);
  assert.equal(((await call("studio:account:check", { id: ID })) as { canSubmit: boolean }).canSubmit, true);
  process.env.FAKE_CHECK = "bad";
  const report = await call("studio:account:check", { id: ID }) as { canSubmit: boolean; problems: { fix: string }[] };
  assert.equal(report.problems[0].fix, "darken ink");
  const pack = await call("studio:account:pack", { id: ID }) as { ok: boolean };
  assert.equal(pack.ok, false);
  const lines = await calls();
  assert.ok(lines.includes(`studio check ${ID}`) && lines.includes(`studio pack ${ID}`));
  assert.ok(!lines.some(line => line.startsWith("studio submit")));
  await fails(call("studio:account:pack", { id: "../x" }), "input");
});

// WP10a's debounced publish (R34) follows every profile write, from any area: a published card
// is otherwise stale until the next edit in Your card
test("Back to stock, its undo and the Badge tab's writes each schedule the card's publish", async () => {
  const syncs = async () => (await calls()).filter(line => line.startsWith("badge sync")).length;
  const share_ = area(share.register), badge_ = area(badge.register);
  const { before } = await share_("studio:share:stock") as { before: Record<string, unknown> };
  await sleep(3600);
  assert.equal(await syncs(), 1, "Back to stock");
  await share_("studio:share:restore", { profile: before });
  await sleep(3600);
  assert.equal(await syncs(), 2, "its undo");
  // wearing or taking off a design moves the status' badge in the QML, which schedules the same publish
  const jobs = [["online", { on: true }], ["activate", { code: "abc" }], ["erase", {}], ["wear", { folder: "/x" }], ["unwear", {}], ["retire", {}]] as const;
  for (const [index, [action, extra]] of jobs.entries()) {
    await badge_("studio:badge:job", { action, ...extra });
    await sleep(3600);
    assert.equal(await syncs(), 3 + index, `Badge ${action}`);
  }
});
