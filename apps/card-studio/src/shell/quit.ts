// What a quit waits for after the design reached the disk (G12, G30): the Video dialog's
// finish(), then Music's, one after the other, as StudioWindow.qml does. A job that cannot
// be cancelled never traps the window: the preview it holds is private.
export async function finishMedia(steps: ReadonlyArray<() => Promise<void>>): Promise<void> {
  for (const step of steps) await step().catch(() => undefined);
}
