// The runner against a fake ryoku-hub on PATH that answers by its arguments.
import assert from "node:assert/strict";
import { chmod, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { HubError, refused, run, studio } from "../electron/hub.mts";

let dir = "";
before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-hub-"));
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
log="${"$"}{FAKE_HUB_LOG:-/dev/null}"
case "$2" in
  guide) echo "  How to design a card  " ;;
  list) echo 'warning: noise'; echo '[{"id":"0123456789ab"}]' ;;
  save) input=$(cat); echo "start $3 $input" >> "$log"; sleep 0.2; echo "end $3" >> "$log"; echo '{"md5":"abc","ok":true}' ;;
  load) echo "load $3" >> "$log"; echo '{"name":"x"}' ;;
  conflict) echo '{"error":"conflict","md5":"0123"}'; exit 1 ;;
  missing) echo '{"error":"no project 0123456789ab"}'; exit 1 ;;
  bake) echo '{"ok":false,"error":"too many pixels","need":5}' ;;
  check) echo '{"canPack":false,"problems":["contrast"]}' ;;
  slow) sleep 5 ;;
  garbage) echo 'not json' ;;
esac
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
});
after(() => rm(dir, { recursive: true, force: true }));

const fails = (promise: Promise<unknown>, kind: string, data?: unknown) => assert.rejects(promise, (error: unknown) => {
  assert.ok(error instanceof HubError);
  assert.equal(error.kind, kind);
  if (data !== undefined) assert.deepEqual(error.data, data);
  return true;
});

test("help and guide are text; the rest is the last JSON line", async () => {
  assert.equal(await studio("guide"), "How to design a card");
  assert.deepEqual(await studio("list"), [{ id: "0123456789ab" }]);
  await fails(studio("garbage"), "output");
});

test("errors, conflicts and refusals keep the hub's answer", async () => {
  await fails(studio("missing", ["0123456789ab"]), "error", { error: "no project 0123456789ab" });
  await fails(studio("conflict"), "conflict", { error: "conflict", md5: "0123" });
  await fails(studio("bake", ["0123456789ab"]), "refusal", { ok: false, error: "too many pixels", need: 5 });
  await fails(studio("check", ["0123456789ab"]), "refusal");
});

test("a missing ryoku-hub, a timeout, a cancel and an oversized stdin", async () => {
  const path = process.env.PATH;
  process.env.PATH = "/nonexistent";
  await fails(studio("list"), "missing").finally(() => { process.env.PATH = path; });
  await fails(studio("slow", [], { timeout: 100 }), "timeout");
  const abort = new AbortController();
  const canceled = studio("slow", [], { signal: abort.signal });
  abort.abort();
  await fails(canceled, "canceled");
  await fails(studio("save", ["0123456789ab"], { stdin: "x".repeat((256 << 10) + 1) }), "input");
});

test("writes to one project wait their turn; reads do not", async () => {
  const log = join(dir, "log");
  process.env.FAKE_HUB_LOG = log;
  const id = "0123456789ab";
  await Promise.all([studio("save", [id], { stdin: "one" }), studio("save", [id], { stdin: "two" }), studio("load", [id])]);
  const lines = (await readFile(log, "utf8")).trim().split("\n");
  delete process.env.FAKE_HUB_LOG;
  const saves = lines.filter(line => !line.startsWith("load"));
  assert.deepEqual(saves.map(line => line.split(" ")[0]), ["start", "end", "start", "end"]);
  assert.ok(lines.indexOf(`load ${id}`) < lines.indexOf(saves[1]), "the load ran while the first save did");
});

test("the removed upload, sync, review and owner commands are refused before anything runs", async () => {
  const gone = [
    ["studio", "submit", "0123456789ab"], ["studio", "guide", "submit"],
    ["account", "submission", "submit"], ["account", "review"], ["account", "link"], ["account", "unlink"],
    ["badge", "online", "on"], ["badge", "sync"], ["badge", "erase"], ["badge", "issue", "--issuer", "owner"], ["badge", "revoke", "x"],
    ["design", "fetch", "abc"], ["design", "upload-pending"], ["design", "approve", "abc"], ["design", "retire"],
    ["cards", "refresh"], ["cards", "list", "--refresh"], ["profile", "card", "--linked"], ["profile", "code", "--edition", "1"],
  ];
  for (const argv of gone) {
    assert.equal(refused(argv), true, argv.join(" "));
    await assert.rejects(run(argv), (error: unknown) => error instanceof HubError && /never sends/.test(error.message), argv.join(" "));
  }
  for (const argv of [["account", "status"], ["badge", "status"], ["badge", "status", "--refresh"], ["badge", "list", "--refresh"],
    ["cards", "list"], ["design", "wear", "/x"], ["profile", "code", "--refresh", "144"]]) assert.equal(refused(argv), false, argv.join(" "));
});
