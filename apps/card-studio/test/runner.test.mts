// The runner's process groups, deadlines and refusals (design.md R4), against a fake ryoku-hub on
// PATH whose children start children of their own, as studio render starts qs.
import assert from "node:assert/strict";
import { chmod, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { HubError, run, studio, TIMEOUTS } from "../electron/hub.mts";

let dir = "";
before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-runner-"));
  // family: a grandchild that obeys SIGTERM and one that ignores it, then the hub waits
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
case "$1:$2" in
  studio:family) sleep 300 & echo $! >> "$3"; (trap '' TERM; exec sleep 300) & echo $! >> "$3"; sleep 300 ;;
  studio:submit) echo called >> "$3" ;;
  profile:card) printf picture > "$4" ;;
  profile:nothing) ;;
esac
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
});
after(() => rm(dir, { recursive: true, force: true }));

const gone = async (file: string) => {
  const pids = (await readFile(file, "utf8")).trim().split("\n").map(Number);
  assert.equal(pids.length, 2);
  const alive = (pid: number) => { try { return process.kill(pid, 0); } catch { return false; } };
  for (const end = Date.now() + 4000; pids.some(alive) && Date.now() < end;) await sleep(50);
  assert.deepEqual(pids.filter(alive), [], "a grandchild outlived the runner");
};
const kind = (promise: Promise<unknown>, expected: string) =>
  assert.rejects(promise, (error: unknown) => error instanceof HubError && error.kind === expected);

test("a timeout stops the whole family, a stubborn one after SIGKILL", async () => {
  const pids = join(dir, "timeout");
  await kind(studio("family", [pids], { timeout: 300 }), "timeout");
  await gone(pids);
});

test("a cancel stops the whole family", async () => {
  const pids = join(dir, "cancel");
  const abort = new AbortController();
  const running = studio("family", [pids], { signal: abort.signal });
  for (let i = 0; i < 100 && (await readFile(pids, "utf8").catch(() => "")).trim().split("\n").length < 2; i++) await sleep(20);
  abort.abort();
  await kind(running, "canceled");
  await gone(pids);
});

test("submit is never called", async () => {
  const log = join(dir, "submit");
  await kind(studio("submit", [log]), "error");
  await kind(run(["studio", "submit", log]), "error");
  await assert.rejects(readFile(log), { code: "ENOENT" });
});

test("a file written and nothing printed is how profile card succeeds", async () => {
  const out = join(dir, "card.png");
  assert.deepEqual(await run(["profile", "card", "in.png", out], { output: out }), { output: out });
  assert.equal(await readFile(out, "utf8"), "picture");
  await kind(run(["profile", "nothing", "in.png", join(dir, "none.png")], { output: join(dir, "none.png") }), "output");
  await kind(run(["profile", "nothing"]), "output");
});

test("deadlines sit above Go's own", () => {
  assert.deepEqual(TIMEOUTS, {
    render: 390_000, pack: 690_000, bake: 315_000, depth: 315_000, paste: 40_000, import: 195_000, "import-project": 195_000,
    // Save editable copy: the QML Studio gave it 120 s, the runner's default is 20 s
    "export-project": 120_000,
  });
});
