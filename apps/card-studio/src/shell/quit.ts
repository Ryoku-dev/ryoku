// What a quit waits for after the design reached the disk (G12, G30): the Video dialog's
// finish(), then Music's, one after the other, as StudioWindow.qml does. A job that cannot
// be cancelled never traps the window: the preview it holds is private.
export async function finishMedia(steps: ReadonlyArray<() => Promise<void>>): Promise<void> {
  for (const step of steps) await step().catch(() => undefined);
}

export type QuitDeps = {
  flush: () => Promise<unknown>;
  finish: ReadonlyArray<() => Promise<void>>;
  quitReady: (ok: boolean) => unknown;
  /** The person's choice when the design cannot be saved: 0 retry or copy, 1 quit without saving, else keep open. */
  ask: (reason: string) => Promise<number>;
  retry: () => Promise<void>;
};

// Quit order: the design reaches the disk, then the media jobs finish, then the window may close. Quitting
// without saving still finishes the media jobs, so a running compress never outlives the window.
export async function runQuit(d: QuitDeps): Promise<void> {
  for (;;) {
    const reason = await d.flush().then(() => null, (error: Error) => error.message);
    if (reason === null) {
      await finishMedia(d.finish);
      d.quitReady(true);
      return;
    }
    const choice = await d.ask(reason);
    if (choice === 1) {
      await finishMedia(d.finish);
      d.quitReady(true);
      return;
    }
    if (choice !== 0) {
      d.quitReady(false);
      return;
    }
    await d.retry();
  }
}
