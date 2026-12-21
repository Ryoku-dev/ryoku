// Your card's "Add picture to design" opens the worn design and leaves the picture in `pending`
// (sections/current/banner.tsx, parity.md G18). Design takes it once: one undoable layer, the
// way a dropped file becomes one (StudioWindow.qml takeFiles), and clears it first so a second
// open never adds it again.
export async function takePending(
  pending: { value: string },
  take: (file: File) => Promise<void>,
  get: (url: string) => Promise<Response> = fetch,
): Promise<void> {
  const source = pending.value;
  if (!source) return;
  pending.value = "";
  const response = await get(source);
  if (!response.ok) throw new Error(String(response.status));
  const name = decodeURIComponent(source.split("?")[0].replace(/^.*\//, "")) || "picture.png";
  await take(new File([await response.blob()], name));
}
