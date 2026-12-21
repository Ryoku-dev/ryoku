import assert from "node:assert/strict";
import { test } from "node:test";
import { QUIT_WAIT_MS } from "../../electron/quit.mts";
import { finishMedia, runQuit } from "./quit.ts";

test("quit awaits the video dialog, then music, and carries on past a failure", async () => {
  const log: string[] = [];
  const step = (name: string, ms: number, fail = false) => async () => {
    log.push(`${name} start`);
    await new Promise(done => setTimeout(done, ms));
    log.push(`${name} end`);
    if (fail) throw new Error("cancel failed");
  };
  await finishMedia([step("video", 30, true), step("music", 5)]);
  assert.deepEqual(log, ["video start", "video end", "music start", "music end"]);
});

test("the quit watchdog outlasts a 180 s video compress and the save around it", () => {
  assert.ok(QUIT_WAIT_MS >= 180_000 + 30_000);
});

test("quit saves first, then finishes video and music, then closes; quit without saving still finishes them", async () => {
  const run = async (flushFails: boolean, choice: number) => {
    const log: string[] = [];
    await runQuit({
      flush: async () => { log.push("flush"); if (flushFails) throw new Error("disk"); },
      finish: [async () => void log.push("video"), async () => void log.push("music")],
      quitReady: ok => void log.push(`quit ${ok}`),
      ask: async () => choice,
      retry: async () => void log.push("retry"),
    });
    return log;
  };
  assert.deepEqual(await run(false, 0), ["flush", "video", "music", "quit true"]);
  assert.deepEqual(await run(true, 1), ["flush", "video", "music", "quit true"]);
  assert.deepEqual(await run(true, 2), ["flush", "quit false"]);
});
