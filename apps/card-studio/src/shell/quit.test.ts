import assert from "node:assert/strict";
import { test } from "node:test";
import { QUIT_WAIT_MS } from "../../electron/quit.mts";
import { finishMedia } from "./quit.ts";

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
