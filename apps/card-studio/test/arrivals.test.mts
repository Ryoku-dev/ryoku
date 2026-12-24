// Everything a person brings to the window, against fakes for ryoku-hub and the clipboard: each
// file is told apart by what it holds, only the preload can name a dropped path, and a friend's card
// file answers with pictures and its design, never a path. electron is a stub (as ipc-trust).
import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, readFile, rm, utimes, writeFile } from "node:fs/promises";
import { registerHooks } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";

const stub = { dropped: null as null | ((event: unknown, paths: unknown) => void), dir: "" };
Object.assign(globalThis, { electronStub: stub });
registerHooks({
  resolve: (specifier, context, next) => specifier === "electron"
    ? { url: "data:text/javascript,const s=globalThis.electronStub;export const ipcMain={handle(){},on(n,f){s.dropped=f}},app={getPath:()=>s.dir},BrowserWindow={},dialog={},clipboard={},shell={},webContents={},screen={},Menu={},nativeTheme={},session={},protocol={},net={},globalShortcut={}", shortCircuit: true }
    : next(specifier, context),
});
const files = await import("../electron/ipc/files.mts");
const flows = await import("../electron/ipc/flows.mts");

const CARD = "0123456789abcdef", COPY = "aaaaaaaaaaaa";
let dir = "", log = "";
const handlers = new Map<string, (payload?: unknown) => unknown>();
const call = async (name: string, payload?: unknown) => handlers.get(`studio:${name}`)!(payload);
const put = async (name: string, text: string) => { await writeFile(join(dir, name), text); return join(dir, name); };

before(async () => {
  stub.dir = dir = await mkdtemp(join(tmpdir(), "card-studio-arrivals-"));
  log = await put("log", "");
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "${log}"
case "$1 $2" in
  "cards peek") if grep -q OWN "$3"; then echo '{"card":true,"name":"Mira","own":true}'; elif grep -q CARD "$3"; then echo '{"card":true,"name":"Kenji","own":false}'; else echo '{"card":false}'; fi ;;
  "cardfile qr-read") grep -q KEY "$3" && echo '{"text":"x"}' || { echo '{"error":"no QR"}'; exit 1; } ;;
  "cards list") echo '{"cards":[{"id":"${CARD}","name":"Moonfang","sealed":true,"poster":"/home/x/poster.png","loop":"","hw":{},"levels":[]}]}' ;;
  "studio import-card") mkdir -p "$XDG_DATA_HOME/ryoku/card-studio/projects/${COPY}"; echo {} > "$XDG_DATA_HOME/ryoku/card-studio/projects/${COPY}/project.json"; echo '{"id":"${COPY}"}' ;;
  *) echo '{}' ;;
esac
`);
  await put("wl-paste", `#!/bin/sh
case "$*" in *--list-types*) cat "${dir}/types" 2>/dev/null ;; *uri-list) cat "${dir}/uris" ;; *text) cat "${dir}/text" 2>/dev/null ;; *image/png) printf CARD ;; *) exit 1 ;; esac
`);
  for (const name of ["ryoku-hub", "wl-paste"]) await chmod(join(dir, name), 0o755);
  await mkdir(join(dir, "run"));
  process.env.PATH = `${dir}:${process.env.PATH}`;
  Object.assign(process.env, { HOME: dir, XDG_RUNTIME_DIR: join(dir, "run"), XDG_DATA_HOME: join(dir, "data"),
    XDG_CONFIG_HOME: join(dir, "config"), XDG_CACHE_HOME: join(dir, "cache"), XDG_PICTURES_DIR: join(dir, "Pictures") });
  const ctx = { handle: (channel: string, fn: (payload?: unknown) => unknown) => handlers.set(channel, fn), window: () => null, send() {} };
  files.register(ctx as never);
  flows.register(ctx as never);
});
after(() => rm(dir, { recursive: true, force: true }));

test("a file a file manager opened waits like a drop", async () => {
  files.offer([await put("open.ryocard", "x")]);
  assert.deepEqual((await call("files:take") as { kind: string; name: string }[]).map(item => [item.kind, item.name]), [["cardfile", "open.ryocard"]]);
  assert.deepEqual(await call("files:take"), []);
});

const drop = (paths: unknown, url = "studio://app/index.html") => stub.dropped!({ senderFrame: { url, parent: null, top: null } }, paths);

test("a drop is told apart by what the files hold", async () => {
  const paths = await Promise.all([put("a.ryocard", "x"), put("b.png", "KEY"), put("c.png", "CARD"), put("d.gif", "OWN"), put("e.png", "a cat"),
    put("f.ryokuproject", "x"), put("g.mp3", "x"), put("h.mp4", "x"), put("i.txt", "x"), put("j.png", "x")]);
  drop(paths);
  const found = await call("files:take") as { kind: string; name: string; own?: boolean }[];
  assert.deepEqual(found.map(item => item.kind), ["cardfile", "key", "card", "card", "picture", "project", "song", "video"], "the first eight");
  assert.deepEqual([found[2].name, found[2].own, found[3].own], ["Kenji", false, true]);
  assert.deepEqual(await call("files:take"), [], "a drop is taken once");
  assert.equal((await call("files:look", { file: paths[0] }) as { kind: string }).kind, "cardfile", "a dropped file may be read again");
  await assert.rejects(call("files:look", { file: "/etc/passwd" }), /Choose that file again/);
});

test("a key dropped alone brings the card file it lies beside", async () => {
  await put("Moon from Nova.ryocard", "x");
  drop([await put("Moon from Nova-key.png", "KEY")]);
  assert.deepEqual((await call("files:take") as { kind: string; name: string }[]).map(item => [item.kind, item.name]),
    [["key", "Moon from Nova-key.png"], ["cardfile", "Moon from Nova.ryocard"]]);
  drop([await put("Sun from Nova-key.png", "KEY")]);
  assert.deepEqual((await call("files:take") as { kind: string }[]).map(item => item.kind), ["key"]);
});

test("only the app's own page can name dropped files, and only as absolute paths", async () => {
  drop(["/etc/passwd"], "https://example.org/");
  assert.deepEqual(await call("files:take"), []);
  drop(["relative.png", 7, null]);
  assert.deepEqual(await call("files:take"), []);
});

test("a picture from a browser arrives as bytes and keeps its name", async () => {
  const card = await call("files:bytes", { name: "kenji.png", bytes: Buffer.from("CARD") }) as { kind: string; name: string; file: string };
  assert.deepEqual([card.kind, await readFile(card.file, "utf8")], ["card", "CARD"]);
  assert.equal((await call("files:bytes", { name: "x.exe", bytes: Buffer.from("x") }) as { kind: string }).kind, "other");
  await assert.rejects(call("files:bytes", { name: "x.png", bytes: "text" }));
});

test("a paste is a key, the copied files, or the copied picture", async () => {
  await put("text", " ryocard:2:abc:def:ghi\n");
  assert.deepEqual(await call("files:paste"), [{ kind: "key", file: "", name: "" }]);
  await put("text", "hello");
  assert.deepEqual(await call("files:paste"), []);
  await put("types", "text/uri-list\n");
  await put("uris", `file://${dir}/c.png\r\nhttps://example.org/x.png\r\n`);
  assert.deepEqual((await call("files:paste") as { name: string }[]).map(item => item.name), ["Kenji"]);
  await put("types", "image/png\n");
  assert.deepEqual((await call("files:paste") as { kind: string }[]).map(item => item.kind), ["card"]);
});

test("a sealed card answers with what it has to show, never where it is", async () => {
  const { cards } = await call("flows:card-list") as { cards: Record<string, unknown>[] };
  assert.deepEqual([cards[0].poster, cards[0].loop, cards[0].sealed], [true, false, true]);
  assert.ok(!JSON.stringify(cards).includes("/home/x"));
});

test("the design in a friend's card is read for the window, and copied once per version", async () => {
  await assert.rejects(call("flows:card-design", { id: CARD }), /can only be played/);
  const design = join(dir, "data", "ryoku", "cards", CARD, "design");
  await mkdir(design, { recursive: true });
  await writeFile(join(design, "project.json"), JSON.stringify({ name: "Moonfang" }));
  await writeFile(join(design, "music.opus"), "x");
  assert.deepEqual(await call("flows:card-design", { id: CARD }), { project: { name: "Moonfang" }, music: `studio://music/clip/${CARD}.opus`, video: null });
  await assert.rejects(call("flows:card-design", { id: "../../x" }));
  assert.deepEqual(await call("flows:card-copy", { id: CARD }), { id: COPY });
  await call("flows:card-copy", { id: CARD });
  const copies = async () => (await readFile(log, "utf8")).split("\n").filter(line => line.startsWith("studio import-card")).length;
  assert.equal(await copies(), 1, "a second press opens the copy there is");
  await utimes(join(design, "project.json"), 1, 1);
  await call("flows:card-copy", { id: CARD });
  assert.equal(await copies(), 2, "a newer card starts a new copy");
});
