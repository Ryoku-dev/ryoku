// Card files against a fake ryoku-hub: the QR text holds the file's key, so it reaches ryoku-hub and
// wl-copy on stdin, never in a command line, and never the window. A card from someone else opens
// only with its own key, and is added only after the warning's wait; its code runs only in
// ryoku-hub's box.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { chmod, mkdir, mkdtemp, readdir, readFile, rm, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, beforeEach, test } from "node:test";
import * as cardfile from "../electron/ipc/cardfile.mts";
import { grant } from "../electron/picks.mts";

const ID = "0123456789ab", QR = "ryocard:2:SECRETKEY:aa:bb";
// a key names the sealed file it opens by that file's hash
const keyOf = (bytes: string) => `ryocard:2:SECRETKEY:${createHash("sha256").update(bytes).digest("base64url")}:sig`;
let dir = "", log = "", pictures = "";
const handlers = new Map<string, (payload?: unknown) => unknown>();
const call = async (name: string, payload?: unknown) => handlers.get(`studio:cardfile:${name}`)!(payload);
const clip = (text: string) => writeFile(join(dir, "clip"), text);
const asked = async () => readFile(log, "utf8");

before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-cardfile-"));
  log = join(dir, "log");
  pictures = join(dir, "Pictures");
  await mkdir(pictures);
  const script = (name: string, body: string) => `#!/bin/sh\necho "${name} $*" >> "${log}"\n${body}\n`;
  // a picture whose text is QR:<key> stands for one with that QR in it
  await writeFile(join(dir, "ryoku-hub"), script("ryoku-hub", `case "$1 $2" in
  "studio card-file") if [ -e "${dir}/bad" ]; then echo '{"ok":false,"path":"","qr":"","checks":[{"id":"files","title":"Contents","state":"fail","detail":"Too many files."}]}'
    else printf SEALED > "$4"; FROM=$(cat "${dir}/from" 2>/dev/null); echo "{\\"ok\\":true,\\"path\\":\\"$4\\",\\"qr\\":\\"${QR}\\",\\"program\\":false,\\"design\\":true,\\"by\\":\\"Mira\\",\\"from\\":\\"$FROM\\",\\"checks\\":[{\\"id\\":\\"words\\",\\"title\\":\\"Risky words\\",\\"state\\":\\"warn\\",\\"detail\\":\\"x\\"}]}"; fi ;;
  "cardfile qr") printf 'QR:%s' "$(cat)" > "$3"; echo '{"ok":true}' ;;
  "cardfile qr-read") text=$(sed -n 's/^QR://p' "$3" 2>/dev/null); [ -n "$text" ] && echo "{\\"text\\":\\"$text\\"}" || { echo '{"error":"no QR"}'; exit 1; } ;;
  "cardfile check") cat > "${dir}/checked"; echo '{"ok":true,"sha256":"beef","manifest":{"name":"Moonfang"},"program":true,"design":false,"by":"Kenji","from":"Sam","checks":[]}' ;;
  "cardfile accept") cat > "${dir}/accepted"; echo '{"cardId":"0123456789abcdef","design":true}' ;;
  "cardfile play") echo '{"ok":true}' ;;
esac`));
  await writeFile(join(dir, "wl-copy"), script("wl-copy", `cat > "${dir}/copied"`));
  await writeFile(join(dir, "wl-paste"), `#!/bin/sh\ncase "$*" in *--list-types*) echo text/plain ;; *text) cat "${dir}/clip" ;; *) exit 1 ;; esac\n`);
  for (const name of ["ryoku-hub", "wl-copy", "wl-paste"]) await chmod(join(dir, name), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
  Object.assign(process.env, { HOME: dir, XDG_PICTURES_DIR: pictures, XDG_RUNTIME_DIR: dir, XDG_CACHE_HOME: join(dir, "cache") });
  cardfile.register({ handle: (channel: string, fn: (payload?: unknown) => unknown) => handlers.set(channel, fn) } as never);
});
beforeEach(async () => { await writeFile(log, ""); await clip(""); });
after(() => rm(dir, { recursive: true, force: true }));

test("nothing to copy or save before a card file is made", async () => {
  for (const name of ["copy", "save", "copy-key"]) await assert.rejects(call(name), /Make the card file again/);
});

test("a card and its key are named after the design, copied together, and saved to Pictures", async () => {
  const made = await call("make", { id: ID, name: "Night Fox!" }) as cardfile.Made;
  assert.deepEqual([made.ok, made.name, made.program, made.design, made.by, made.folder], [true, "Night Fox from Mira.ryocard", false, true, "Mira", "~/Pictures"]);
  assert.equal(made.qr, `data:image/png;base64,${Buffer.from(`QR:${QR}`).toString("base64")}`);
  assert.deepEqual(await readdir(pictures), [], "nothing is kept before the person asks");
  await call("copy");
  const files = (await readFile(join(dir, "copied"), "utf8")).trim().split("\r\n").map(line => decodeURIComponent(new URL(line).pathname));
  assert.deepEqual(files.map(file => file.split("/").pop()), ["Night Fox from Mira.ryocard", "Night Fox from Mira-key.png"]);
  assert.equal(await readFile(files[0], "utf8"), "SEALED");
  assert.deepEqual(await call("save"), { shown: "~/Pictures/Night Fox from Mira.ryocard" });
  assert.deepEqual(await call("save"), { shown: "~/Pictures/Night Fox from Mira 2.ryocard" });
  assert.deepEqual((await readdir(pictures)).sort(), ["Night Fox from Mira 2-key.png", "Night Fox from Mira 2.ryocard", "Night Fox from Mira-key.png", "Night Fox from Mira.ryocard"]);
  await call("copy-key");
  assert.equal(await readFile(join(dir, "copied"), "utf8"), QR);
  assert.match(await asked(), /wl-copy --sensitive --type text\/plain/);
  assert.ok(!(await asked()).includes("SECRETKEY"), "the key is never in a command line");
  await call("forget");
  await assert.rejects(call("copy"));
  assert.equal(await readFile(files[0], "utf8"), "SEALED", "a chat may still be reading what was copied");
});

test("the drawn key picture is kept only while its QR still reads", async () => {
  await call("make", { id: ID, name: "Fox" });
  assert.deepEqual(await call("key", { png: Buffer.from("a pretty picture") }), { drawn: false });
  assert.deepEqual(await call("key", { png: Buffer.from(`QR:${QR}`) }), { drawn: true });
  await assert.rejects(call("key", { png: "text" }));
});

test("files that were never handed out go, and copied ones go a day later", async () => {
  const root = join(dir, "cache", "ryoku", "card-studio-trade");
  await rm(root, { recursive: true, force: true });
  await call("make", { id: ID, name: "One" });
  await call("make", { id: ID, name: "Two" });
  assert.equal((await readdir(root)).length, 1);
  await call("copy");
  await call("forget");
  const [kept] = await readdir(root);
  await utimes(join(root, kept), 0, 0);
  await call("make", { id: ID, name: "Three" });
  assert.ok(!(await readdir(root)).includes(kept));
});

test("a card that fails its checks answers with the checks and no QR", async t => {
  await writeFile(join(dir, "bad"), "");
  t.after(() => rm(join(dir, "bad")));
  const made = await call("make", { id: ID, name: "" }) as cardfile.Made;
  assert.deepEqual([made.ok, made.qr, made.checks[0].state], [false, "", "fail"]);
  await assert.rejects(call("save"));
  await assert.rejects(call("make", { id: "../x", name: "" }));
});

test("a friend's card stays locked until its own key arrives", async () => {
  const file = grant(join(dir, "moonfang.ryocard"));
  await writeFile(file, "SEALED BY KENJI");
  await assert.rejects(call("unlock", {}), /Open the card file again/);
  await assert.rejects(call("open", { file: "/etc/passwd" }), /Choose that file again/);
  assert.deepEqual(await call("open", { file }), { locked: true, file: "moonfang.ryocard" });
  await assert.rejects(call("unlock", {}), /holds no card key/);
  await clip(keyOf("another card"));
  await assert.rejects(call("unlock", {}), /That key opens another card/);
  const picture = grant(join(dir, "holiday.png"));
  await writeFile(picture, "a holiday");
  await assert.rejects(call("unlock", { file: picture }), /no card key in that picture/);
  await clip(`${keyOf("SEALED BY KENJI")}\n`);
  const opened = await call("unlock", {}) as cardfile.Opened;
  assert.deepEqual([opened.locked, opened.report?.name, opened.report?.by, opened.report?.program], [false, "Moonfang", "Kenji", true]);
  assert.equal(await readFile(join(dir, "checked"), "utf8"), keyOf("SEALED BY KENJI"));
  assert.ok(!(await asked()).includes("SECRETKEY") && !JSON.stringify(opened).includes("SECRETKEY"));
  await call("close");
});

test("a design passed on is named after who sends it, not after its maker", async () => {
  await writeFile(join(dir, "from"), "Sam");
  const made = await call("make", { id: ID, name: "Night Fox" }) as cardfile.Made;
  await rm(join(dir, "from"));
  assert.deepEqual([made.name, made.by, made.from], ["Night Fox from Sam.ryocard", "Mira", "Sam"]);
});

test("the key is found beside the file or among what was dropped with it", async () => {
  const file = grant(join(dir, "Tide.ryocard"));
  await writeFile(file, "SEALED TIDE");
  await writeFile(join(dir, "Tide-key.png"), `QR:${keyOf("SEALED TIDE")}`);
  const { report } = await call("open", { file }) as cardfile.Opened;
  assert.equal(report?.picture, `data:image/png;base64,${Buffer.from(`QR:${keyOf("SEALED TIDE")}`).toString("base64")}`, "the window shows the key picture");
  assert.deepEqual([report?.by, report?.from], ["Kenji", "Sam"]);
  await rm(join(dir, "Tide-key.png"));
  assert.equal((await call("open", { file }) as cardfile.Opened).locked, true);
  const dropped = join(dir, "IMG_2041.png");
  await writeFile(dropped, `QR:${keyOf("SEALED TIDE")}`);
  assert.equal((await call("open", { file, beside: [dropped] }) as cardfile.Opened).locked, true, "a path nobody dropped is not read");
  assert.equal((await call("open", { file, beside: [grant(dropped)] }) as cardfile.Opened).locked, false);
  await call("close");
});

test("a card is added only after the warning's wait, and by the hash the person saw", async t => {
  const file = grant(join(dir, "Wait.ryocard"));
  await writeFile(file, "SEALED WAIT");
  await assert.rejects(call("accept", {}), /Open the card file again/);
  await clip(keyOf("SEALED WAIT"));
  t.mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  await call("open", { file });
  t.mock.timers.setTime(1_005_000);
  await assert.rejects(call("accept", {}), /Read the warning first/);
  t.mock.timers.setTime(1_006_500);
  assert.deepEqual(await call("accept", {}), { id: "0123456789abcdef", design: true, designError: "" });
  assert.match(await asked(), /cardfile accept --hash beef \S+\/Wait\.ryocard/);
  assert.equal(await readFile(join(dir, "accepted"), "utf8"), keyOf("SEALED WAIT"));
  await assert.rejects(call("accept", {}), /Open the card file again/, "one hold adds one card");
});

test("a received card's code runs only in ryoku-hub's box", async () => {
  await call("play", { id: "0123456789abcdef" });
  assert.match(await asked(), /ryoku-hub cardfile play 0123456789abcdef\n/);
  await assert.rejects(call("play", { id: "../x" }));
});
