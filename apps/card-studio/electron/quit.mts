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
/** The window is asking, or has stopped asking (also reset when it dies). */
export function windowAsking(now: boolean): void {
  asking = now;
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
