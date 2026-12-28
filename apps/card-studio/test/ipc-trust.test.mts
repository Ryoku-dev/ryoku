// The path-taking channels of editor and profile take only a path the person picked in a dialog
// (or one main made itself), against a fake ryoku-hub on PATH. electron is a stub: these areas
// import it for the dialogs, which the sandbox journeys cover.
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { chmod, mkdir, mkdtemp, readFile, rm, truncate, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";

registerHooks({
  resolve: (specifier, context, next) => specifier === "electron"
    ? { url: "data:text/javascript,export const ipcMain={handle(){}},app={},BrowserWindow={},dialog={},clipboard={},shell={},webContents={},screen={},Menu={},nativeTheme={},session={},protocol={},net={},globalShortcut={}", shortCircuit: true }
    : next(specifier, context),
});
const { grant } = await import("../electron/picks.mts");
const editor = await import("../electron/ipc/editor.mts");
const { fileFilter } = await import("../electron/files.mts");
const profile = await import("../electron/ipc/profile.mts");

let dir = "", log = "";
const ID = "0123456789ab";
before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-trust-"));
  log = join(dir, "log");
  await mkdir(join(dir, "run"));
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "$FAKE_HUB_LOG"
case "$1 $2" in
  "profile wallpaper") echo '{"path":"/live/wall.mp4"}' ;;
  "studio import") echo '{"path":"x"}' ;;
  *) echo '{}' ;;
esac
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
  process.env.FAKE_HUB_LOG = log;
  process.env.XDG_RUNTIME_DIR = join(dir, "run");
  process.env.XDG_CONFIG_HOME = join(dir, "config");
  process.env.XDG_DATA_HOME = join(dir, "data");
  process.env.HOME = dir;
});
after(() => rm(dir, { recursive: true, force: true }));

type Handler = (payload: unknown, event?: unknown) => unknown;
function area(register: (ctx: never) => void) {
  const handlers = new Map<string, Handler>();
  register({ handle: (channel: string, fn: Handler) => handlers.set(channel, fn), send() {}, window: () => null } as never);
  return async (channel: string, payload?: unknown) => handlers.get(channel)!(payload);
}
const calls = async () => (await readFile(log, "utf8").catch(() => "")).trim().split("\n").filter(Boolean);
const refused = (promise: unknown, message: RegExp) => assert.rejects(Promise.resolve(promise), (error: unknown) => {
  assert.match((error as Error).message, message);
  return true;
});

test("editor import and cloud take a picked path, never one the window made up", async () => {
  const call = area(editor.register);
  const file = "/home/me/Pictures/fox.png";
  await refused(call("studio:editor:import", { id: ID, file }), /again/);
  await refused(call("studio:editor:cloud", { id: ID, file: "/home/me/points.ply" }), /again/);
  grant(file);
  grant("/home/me/points.ply");
  await call("studio:editor:import", { id: ID, file });
  await call("studio:editor:cloud", { id: ID, file: "/home/me/points.ply" });
  const lines = await calls();
  assert.ok(lines.includes(`studio import ${ID} ${file} --file-only`));
  assert.ok(lines.includes(`studio cloud ${ID} /home/me/points.ply --patch`));
  assert.equal(lines.some(line => line.includes("/etc/passwd")), false);
});

test("every picture the dialog offers goes to ryoku-hub", async () => {
  const call = area(editor.register);
  for (const extension of fileFilter("picture").extensions) {
    if (extension === "svg") continue; // pasted as markup, below
    await call("studio:editor:import", { id: ID, file: grant("/home/me/offered." + extension) });
    assert.ok((await calls()).includes(`studio import ${ID} /home/me/offered.${extension} --file-only`), extension);
  }
});

test("an SVG over 4 MiB is refused by its size, before it is read", async () => {
  const call = area(editor.register);
  const big = join(dir, "big.svg");
  await truncate((await writeFile(big, "").then(() => big)), (4 << 20) + 1);
  grant(big);
  await refused(call("studio:editor:import", { id: ID, file: big }), /4 MiB/);
  await refused(call("studio:editor:import", { id: ID, file: grant(join(dir, "gone.svg")) }), /could not be read/);
});

test("profile picture, cutout and inspect take a picked path; the live wallpaper is Go's own", async () => {
  const call = area(profile.register);
  for (const [channel, payload] of [["picture", { path: "/home/me/a.png" }], ["cutout", { path: "/home/me/a.png" }], ["inspect", { path: "/home/me/a.png" }]] as const) {
    await refused(call(`studio:profile:${channel}`, payload), /again/);
  }
  grant("/home/me/a.png");
  await call("studio:profile:picture", { path: "/home/me/a.png" });
  await call("studio:profile:inspect", { path: "/home/me/a.png" });
  await call("studio:profile:cutout", { clear: true });
  await refused(call("studio:profile:picture", { path: "/live/wall.mp4" }), /again/);
  await call("studio:profile:wallpaper");
  await call("studio:profile:picture", { path: "/live/wall.mp4" });
  const lines = await calls();
  assert.ok(lines.includes("profile picture /home/me/a.png"));
  assert.ok(lines.includes("media preview /home/me/a.png"));
});
