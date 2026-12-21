// The quit watchdog's pause (DS-3, DS-11): a native picker or the window's own question holds it.
import assert from "node:assert/strict";
import { test } from "node:test";
import { onQuitWaitPause, QUIT_WAIT_MS, quitWaitPaused, whileAsking, windowAsking } from "../electron/quit.mts";

test("the wait covers a save, a video job and Music's save one after the other", () => {
  assert.ok(QUIT_WAIT_MS >= 20_000 + 180_000 + 120_000);
});

test("a native dialog or the window's question pauses the wait, and every change is announced", async () => {
  let calls = 0;
  const stop = onQuitWaitPause(() => { calls++; });
  assert.equal(quitWaitPaused(), false);
  let close!: () => void;
  const open = whileAsking(new Promise<void>(resolve => { close = resolve; }));
  assert.equal(quitWaitPaused(), true);
  windowAsking(true);
  close();
  await open;
  assert.equal(quitWaitPaused(), true, "the window's question still holds it");
  windowAsking(false);
  assert.equal(quitWaitPaused(), false);
  assert.equal(calls, 4);
  // a dialog that throws still lets go
  await whileAsking(Promise.reject(new Error("no display"))).catch(() => undefined);
  assert.equal(quitWaitPaused(), false);
  stop();
});
