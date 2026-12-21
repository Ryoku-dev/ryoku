// The AI chat panel's main side (electron/ipc/assistant.mts) against a fake ryoku-ryoni-engine
// and a fake ryoku-hub on PATH: requests rebuilt from checked fields, reply lines whole however
// the engine splits them, one reply at a time, and stop, timeout and a missing engine.
import assert from "node:assert/strict";
import { chmod, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { chat, register, rpc, stop } from "../electron/ipc/assistant.mts";

let dir = "";
before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-assistant-"));
  await writeFile(join(dir, "ryoku-ryoni-engine"), `#!/bin/sh
log="${"$"}{FAKE_ENGINE_LOG:-/dev/null}"
case "$1:$FAKE_ENGINE_MODE" in
  rpc:fail) cat > /dev/null; echo '{}'; exit 1 ;;
  rpc:garbage) cat > /dev/null; echo 'not json' ;;
  rpc:*) input=$(cat); echo "$input" >> "$log"
    case "$input" in *'"harnesses"'*) echo '{"harnesses":[],"defaultHarness":"pi"}' ;; *) echo '{"providers":[]}' ;; esac ;;
  oni-helper:fragments) cat >> "$log"; printf '{"del'; sleep 0.05; printf 'ta":"Hi"}\\n\\n{"tool":"studio_get",'; sleep 0.05; printf '"ok":true}\\n{"done":true}' ;;
  oni-helper:family) cat > /dev/null; echo $$ >> "$FAKE_ENGINE_PIDS"; sleep 300 & echo $! >> "$FAKE_ENGINE_PIDS"
    (trap '' TERM; exec sleep 300) & echo $! >> "$FAKE_ENGINE_PIDS"; printf '{"delta":"x"}\\n'; wait ;;
  oni-helper:slow) cat > /dev/null; sleep 300 ;;
esac
`);
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
[ "$2" = validate ] && { cat; exit 0; }
echo '{"error":"unexpected"}'; exit 1
`);
  for (const name of ["ryoku-ryoni-engine", "ryoku-hub"]) await chmod(join(dir, name), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
});
after(() => rm(dir, { recursive: true, force: true }));

const ID = "0123456789ab";
const LONGEST = "l".repeat(32); // ryoku-hub's longest layer id (studio.go)
const request = { harness: "pi", provider: "mock", model: "m1", messages: [{ role: "system", content: "rules" }, { role: "user", content: "Add a sun" }] };
const mode = (name: string) => { process.env.FAKE_ENGINE_MODE = name; };
function events() {
  const seen: { channel: string; payload: Record<string, unknown> }[] = [];
  let exited: (payload: Record<string, unknown>) => void;
  const exit = new Promise<Record<string, unknown>>(resolve => { exited = resolve; });
  const send = (channel: string, payload?: unknown) => {
    seen.push({ channel, payload: payload as Record<string, unknown> });
    if (channel === "studio:assistant:exit") exited(payload as Record<string, unknown>);
  };
  return { seen, exit, send, lines: () => seen.filter(item => item.channel === "studio:assistant:line").map(item => item.payload.line) };
}
const alive = (pid: number) => { try { return process.kill(pid, 0); } catch { return false; } };

test("rpc sends only the three requests it rebuilds, and answers null when Ryoni cannot", async () => {
  const log = join(dir, "rpc.log");
  process.env.FAKE_ENGINE_LOG = log;
  mode("");
  assert.deepEqual(await rpc({ op: "harnesses", refresh: 1, extra: "dropped" }), { harnesses: [], defaultHarness: "pi" });
  assert.deepEqual(await rpc({ op: "providers" }), { providers: [] });
  await rpc({ op: "omp-model-picker", harness: "pi", query: "secret", limit: 9 });
  assert.deepEqual((await readFile(log, "utf8")).trim().split("\n").map(line => JSON.parse(line)), [
    { op: "harnesses", refresh: false }, { op: "providers" }, { op: "omp-model-picker", harness: "omp", query: "", limit: 100 },
  ]);
  assert.throws(() => rpc({ op: "harness-connect", apiKey: "x" }), /only for harnesses/);
  mode("fail");
  assert.equal(await rpc({ op: "providers" }), null);
  mode("garbage");
  assert.equal(await rpc({ op: "providers" }), null);
  const path = process.env.PATH;
  process.env.PATH = "/nonexistent";
  try { assert.equal(await rpc({ op: "providers" }), null); } finally { process.env.PATH = path; }
});

test("reply lines arrive whole and in order however the engine splits them, then the exit", async () => {
  const log = join(dir, "chat.log");
  process.env.FAKE_ENGINE_LOG = log;
  await rm(log, { force: true });
  mode("fragments");
  const run = events();
  chat({ turn: 7, request: { ...request, images: ["data:image/png;base64,x"], tools: { kind: "card-studio", project: ID, scope: "card", selected: ["l1234", LONGEST] } } }, run.send);
  assert.deepEqual(await run.exit, { turn: 7, code: 0, timedOut: false });
  assert.deepEqual(run.lines(), ['{"delta":"Hi"}', '{"tool":"studio_get","ok":true}', '{"done":true}']);
  assert.ok(run.seen.every(item => item.payload.turn === 7));
  // what reached Ryoni: the triple, the messages and the tools, nothing else
  assert.deepEqual(JSON.parse(await readFile(log, "utf8")), { ...request, tools: { kind: "card-studio", project: ID, scope: "card", selected: ["l1234", LONGEST] } });
});

test("a request Ryoni would refuse never starts the engine", () => {
  const send = () => assert.fail("nothing may start");
  const refused = (change: Record<string, unknown>, turn: unknown = 1) => assert.throws(() => chat({ turn, request: { ...request, ...change } }, send));
  refused({ harness: "opencode" });
  refused({ provider: "bad arg" });
  refused({ model: "" });
  refused({ messages: [] });
  refused({ messages: Array(65).fill({ role: "user", content: "x" }) });
  refused({ messages: [{ role: "tool", content: "x" }] });
  refused({ messages: [{ role: "user", content: "x" }, { role: "system", content: "rules" }, { role: "user", content: "x" }] });
  refused({ messages: [{ role: "system", content: "rules" }, { role: "assistant", content: "x" }] });
  refused({ messages: [{ role: "system", content: "rules" }, { role: "user", content: "  " }] });
  refused({ messages: [{ role: "user", content: [{ type: "image_url", image_url: { url: "data:image/png;base64,x" } }] }] });
  refused({ tools: { kind: "card-studio", project: ID, scope: "card" } });
  refused({ tools: { kind: "card-studio", project: "../etc", scope: "card", selected: [] } });
  refused({ tools: { kind: "card-studio", project: ID, scope: "everything", selected: [] } });
  refused({ tools: { kind: "card-studio", project: ID, scope: "card", selected: ["a b"] } });
  refused({ tools: { kind: "card-studio", project: ID, scope: "card", selected: [LONGEST + "x"] } }); // Ryoni refuses it whole
  refused({ tools: { kind: "card-studio", project: ID, scope: "card", selected: Array(65).fill("l1") } });
  refused({}, -1);
  refused({}, "1");
  refused({ messages: [{ role: "user", content: "x".repeat(4 << 20) }] });
});

test("one reply at a time; stop ends the engine and everything it started", async () => {
  const pids = join(dir, "pids");
  process.env.FAKE_ENGINE_PIDS = pids;
  mode("family");
  const run = events();
  chat({ turn: 1, request }, run.send);
  for (const end = Date.now() + 5000; run.lines().length === 0 && Date.now() < end;) await sleep(20);
  assert.throws(() => chat({ turn: 2, request }, () => undefined), /still answering/);
  stop();
  const exit = await run.exit;
  assert.equal(exit.turn, 1);
  assert.notEqual(exit.code, 0);
  const family = (await readFile(pids, "utf8")).trim().split("\n").map(Number);
  assert.equal(family.length, 3);
  for (const end = Date.now() + 4000; family.some(alive) && Date.now() < end;) await sleep(50);
  assert.deepEqual(family.filter(alive), [], "a harness outlived stop");
  // and the next reply may start
  mode("fragments");
  const next = events();
  chat({ turn: 2, request }, next.send);
  assert.equal((await next.exit).code, 0);
});

test("a reply past its deadline is stopped and says so; a missing engine is not a clean exit", async () => {
  mode("slow");
  const run = events();
  chat({ turn: 3, request }, run.send, 200);
  const exit = await run.exit;
  assert.equal(exit.timedOut, true);
  assert.notEqual(exit.code, 0);
  const path = process.env.PATH;
  process.env.PATH = "/nonexistent";
  try {
    const missing = events();
    chat({ turn: 4, request }, missing.send);
    const gone = await missing.exit;
    assert.notEqual(gone.code, 0);
    assert.deepEqual(missing.lines(), []);
  } finally {
    process.env.PATH = path;
  }
});

test("a proposal goes through ryoku-hub studio validate on stdin, for a design id only", async () => {
  const handlers = new Map<string, (payload: unknown) => unknown>();
  register({ window: () => null, send: () => undefined, handle: (channel, fn) => { handlers.set(channel, payload => fn(payload, undefined as never)); } });
  assert.deepEqual([...handlers.keys()].sort(), ["studio:assistant:rpc", "studio:assistant:send", "studio:assistant:stop", "studio:assistant:validate"]);
  const validate = handlers.get("studio:assistant:validate")!;
  assert.deepEqual(await validate({ id: ID, project: { version: 1, layers: [] } }), { version: 1, layers: [] });
  assert.throws(() => validate({ id: "../x", project: {} }), /not a design id/);
  assert.throws(() => validate({ id: ID, project: [] }));
});
