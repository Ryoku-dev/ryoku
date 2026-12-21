// How long a quit waits for the window to say it is done: the design's save (20 s), then a running
// video job (flows.mts gives it 180 s; Go's own work is about 140 s) and Music's save (120 s; Go
// decodes in 30 s), one after the other (G30). It asks the person whether to quit without saving
// only after that, so a stuck save never traps them and a slow one never gets a question.
export const QUIT_WAIT_MS = 20_000 + 180_000 + 120_000;

// The wait is paused while a question is on screen: a native file picker, or the window's own
// "changes not saved" dialog. The person's reading time is not the app's silence.
let holds = 0;
let asking = false;
const watchers = new Set<() => void>();
const changed = () => { for (const fn of [...watchers]) fn(); };
export const quitWaitPaused = () => holds > 0 || asking;
export function onQuitWaitPause(fn: () => void): () => void {
  watchers.add(fn);
  return () => { watchers.delete(fn); };
}
// A window that says it is asking and then hangs would otherwise hold the wait for good, so its
// question counts for this long; the native question is the app's own and is never capped.
export const ASKING_CAP_MS = 10 * 60_000;
let askingTimer: NodeJS.Timeout | undefined;
/** The window is asking, or has stopped asking (also reset when it dies). */
export function windowAsking(now: boolean): void {
  clearTimeout(askingTimer);
  askingTimer = undefined;
  asking = now;
  if (now) {
    askingTimer = setTimeout(() => { askingTimer = undefined; asking = false; changed(); }, ASKING_CAP_MS);
    askingTimer.unref();
  }
  changed();
}
/** Runs a native dialog with the quit wait paused. */
export async function whileAsking<T>(dialogOpen: Promise<T>): Promise<T> {
  holds++;
  changed();
  try {
    return await dialogOpen;
  } finally {
    holds--;
    changed();
  }
}

export interface QuitIo {
  /** The window is up, ready and alive to be asked. */
  usable: () => boolean;
  /** Tells the window to save and answer through done(). */
  tell: () => void;
  /** The native "not answering" question: true to quit without saving. */
  ask: () => Promise<boolean>;
  exit: () => void;
}

/**
 * A quit waits for the window to say its design is saved. A window that does not answer in
 * QUIT_WAIT_MS gets a native question, so a stuck save never traps the person. "Keep open" ends
 * that quit: the next close starts a new one at once and the window is told again.
 */
export function createQuit(io: QuitIo, waitMs = QUIT_WAIT_MS) {
  let leaving = false;
  let quitting = false;
  let waiting: NodeJS.Timeout | undefined;
  const leave = () => { leaving = true; io.exit(); };
  function arm(): void {
    clearTimeout(waiting);
    waiting = undefined;
    if (!quitting || quitWaitPaused()) return;
    waiting = setTimeout(async () => {
      waiting = undefined;
      if (await io.ask()) {
        leave();
        return;
      }
      quitting = false;
      arm();
    }, waitMs);
  }
  const stop = onQuitWaitPause(arm); // a question closing starts the whole wait again
  return {
    /** A close or quit request; the caller has already stopped the event unless this is leaving. */
    close(): "leave" | "hold" {
      if (leaving) return "leave";
      if (quitting) return "hold";
      if (!io.usable()) {
        leave();
        return "hold";
      }
      quitting = true;
      io.tell();
      arm();
      return "hold";
    },
    /** The window's answer: saved (or discarded) with quit true, or the person kept the window. */
    done(quit: boolean): void {
      quitting = false;
      arm();
      if (quit) leave();
    },
    /** The window died. True when a quit was under way, which is honoured by leaving. */
    gone(): boolean {
      const underway = quitting || leaving;
      quitting = false;
      arm();
      if (underway && !leaving) leave();
      return underway;
    },
    dispose: stop,
  };
}
