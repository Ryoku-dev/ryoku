// The quit watchdog's pause (DS-3, DS-11): a native picker or the window's own question holds it.
import assert from "node:assert/strict";
import { mock, test } from "node:test";
import { ASKING_CAP_MS, createQuit, onQuitWaitPause, QUIT_WAIT_MS, quitWaitPaused, whileAsking, windowAsking } from "../electron/quit.mts";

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

// a quit with its calls counted and its native question answered by a flag
function rig(answer: { quit: boolean }) {
  const calls = { tell: 0, ask: 0, exit: 0 };
  const quit = createQuit({
    usable: () => true,
    tell: () => { calls.tell++; },
    ask: async () => { calls.ask++; return answer.quit; },
    exit: () => { calls.exit++; },
  });
  return { calls, quit };
}
const settle = () => new Promise<void>(resolve => setImmediate(resolve));

test("after Keep open a second close starts the quit again at once", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  try {
    const { calls, quit } = rig({ quit: false });
    assert.equal(quit.close(), "hold");
    assert.equal(quit.close(), "hold", "a close during the quit does nothing");
    assert.equal(calls.tell, 1);
    mock.timers.tick(QUIT_WAIT_MS);
    await settle();
    assert.equal(calls.ask, 1);
    assert.equal(quit.close(), "hold");
    assert.equal(calls.tell, 2, "the window is told again without waiting for the watchdog");
    mock.timers.tick(QUIT_WAIT_MS);
    await settle();
    assert.equal(calls.ask, 2, "and the new quit has its own watchdog");
    assert.equal(calls.exit, 0);
    quit.dispose();
  } finally {
    mock.timers.reset();
  }
});

test("a window stuck while asking pauses the watchdog only for ASKING_CAP_MS", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  try {
    const { calls, quit } = rig({ quit: true });
    quit.close();
    windowAsking(true);
    mock.timers.tick(QUIT_WAIT_MS);
    await settle();
    assert.equal(calls.ask, 0, "paused while the window asks");
    mock.timers.tick(ASKING_CAP_MS);
    assert.equal(quitWaitPaused(), false);
    mock.timers.tick(QUIT_WAIT_MS);
    await settle();
    assert.equal(calls.ask, 1, "a window that never stops asking still gets the native question");
    assert.equal(calls.exit, 1);
    quit.dispose();
  } finally {
    windowAsking(false);
    mock.timers.reset();
  }
});

test("a window that dies during a quit is left, and one that dies otherwise is not", () => {
  const during = rig({ quit: false });
  during.quit.close();
  assert.equal(during.quit.gone(), true);
  assert.equal(during.calls.exit, 1, "the quit the person asked for is honoured");
  assert.equal(during.quit.close(), "leave");
  during.quit.dispose();
  const idle = rig({ quit: false });
  assert.equal(idle.quit.gone(), false);
  assert.equal(idle.calls.exit, 0);
  idle.quit.dispose();
});
