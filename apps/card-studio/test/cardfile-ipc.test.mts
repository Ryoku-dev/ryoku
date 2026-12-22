// Card files against a fake ryoku-hub: the QR text holds the file's key, so it must reach ryoku-hub
// and wl-copy on stdin, never in a command line, and never reach the window. A card file from
// someone else goes to the Settings binder; Card Studio itself never checks, accepts or plays one.
import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import * as cardfile from "../electron/ipc/cardfile.mts";

const ID = "0123456789ab", QR = "ryocard:2:SECRETKEY:aa:bb";
let dir = "", log = "";
const handlers = new Map<string, (payload?: unknown) => unknown>();
const call = async (name: string, payload?: unknown) => handlers.get(`studio:cardfile:${name}`)!(payload);

before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-cardfile-"));
  log = join(dir, "log");
  await mkdir(join(dir, "Pictures"));
  const script = (name: string, body: string) => `#!/bin/sh\necho "${name} $*" >> "${log}"\n${body}\n`;
  await writeFile(join(dir, "ryoku-hub"), script("ryoku-hub", `case "$1 $2" in
  "studio card-file") if [ -e "${dir}/bad" ]; then echo '{"ok":false,"path":"","qr":"","checks":[{"id":"files","title":"Contents","state":"fail","detail":"Too many files."}]}'
    else echo "{\\"ok\\":true,\\"path\\":\\"$4\\",\\"qr\\":\\"${QR}\\",\\"checks\\":[{\\"id\\":\\"words\\",\\"title\\":\\"Risky words\\",\\"state\\":\\"warn\\",\\"detail\\":\\"x\\"}]}"; fi ;;
  "cardfile qr") cat > "${dir}/stdin"; printf PNG > "$3"; echo '{"ok":true}' ;;
esac`));
  await writeFile(join(dir, "wl-copy"), script("wl-copy", `cat > "${dir}/copied"`));
  await writeFile(join(dir, "ryoku-shell"), script("ryoku-shell", ""));
  for (const name of ["ryoku-hub", "wl-copy", "ryoku-shell"]) await chmod(join(dir, name), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
  Object.assign(process.env, { HOME: dir, XDG_PICTURES_DIR: join(dir, "Pictures"), XDG_RUNTIME_DIR: dir });
  cardfile.register({ handle: (channel: string, fn: (payload?: unknown) => unknown) => handlers.set(channel, fn) } as never);
});
after(() => rm(dir, { recursive: true, force: true }));

test("nothing to copy or save before a card file is made", async () => {
  await assert.rejects(call("copy-qr"));
  await assert.rejects(call("save-qr"));
});

test("make, copy and save keep the key on stdin and out of the window", async () => {
  const made = await call("make", { id: ID, name: "Night Fox!" }) as cardfile.Made;
  assert.equal(made.ok, true);
  assert.match(made.shown, /^~\/Pictures\/ryoku-night-fox-\d{8}-\d{6}\.ryocard$/);
  assert.equal(made.qr, `data:image/png;base64,${Buffer.from("PNG").toString("base64")}`);
  assert.equal(await readFile(join(dir, "stdin"), "utf8"), QR);
  await call("copy-qr");
  assert.equal(await readFile(join(dir, "copied"), "utf8"), QR);
  const saved = await call("save-qr") as { shown: string };
  assert.match(saved.shown, /-qr\.png$/);
  assert.ok(!JSON.stringify([made, saved]).includes("SECRETKEY"));
  assert.ok(!(await readFile(log, "utf8")).includes("SECRETKEY"));
  assert.match(await readFile(log, "utf8"), /wl-copy --sensitive/);
  assert.deepEqual((await readdir(dir)).filter(name => name.startsWith("card-studio-qr-")), []);
  await call("forget");
  await assert.rejects(call("copy-qr"));
});

test("a card that fails its checks answers with the checks and no QR", async () => {
  await writeFile(join(dir, "bad"), "");
  const made = await call("make", { id: ID, name: "" }) as cardfile.Made;
  assert.deepEqual([made.ok, made.qr, made.checks[0].state], [false, "", "fail"]);
  await assert.rejects(call("save-qr"));
  await assert.rejects(call("make", { id: "../x", name: "" }));
});

test("received card files open in the Settings binder, and only there", async () => {
  await call("binder");
  assert.match(await readFile(log, "utf8"), /ryoku-shell hub open binder/);
  const root = new URL("../electron/", import.meta.url);
  for (const file of await readdir(root, { recursive: true })) {
    if (!/\.[mc]ts$/.test(file)) continue;
    assert.doesNotMatch(await readFile(new URL(file, root), "utf8"), /"cardfile", "(check|accept|play|render)"/, file);
  }
});
