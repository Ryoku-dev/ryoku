// The key of a card file as a picture worth getting in a chat: the card, whose it is, and the QR on
// its own white field. Main keeps it only when the QR in it still reads (ipc/cardfile.mts).
import { tr } from "../shared/i18n.ts";

const load = (src: string) => new Promise<HTMLImageElement>((resolve, reject) => {
  const image = new Image();
  image.onload = () => resolve(image);
  image.onerror = () => reject(new Error("The key picture could not be drawn."));
  image.src = src;
});

/** The largest size from `size` down at which text fits, so a long name is whole. */
function fitted(p: CanvasRenderingContext2D, text: string, size: number, width: number): number {
  for (; size > 18; size -= 2) {
    p.font = `700 ${size}px Geologica, sans-serif`;
    if (p.measureText(text).width <= width) break;
  }
  return size;
}

export async function drawKey({ card, qr, name, by, plate, ink }: {
  card: HTMLCanvasElement | null; qr: string; name: string; by: string; plate: string; ink: string;
}): Promise<Uint8Array | null> {
  const code = await load(qr);
  // whole pixels of the QR, so its modules stay square
  const field = code.naturalWidth + 24, pad = 36, column = Math.max(field, 420);
  const words = 118, height = pad * 2 + field + words, poster = Math.round((height - pad * 2) * 630 / 880);
  const canvas = document.createElement("canvas");
  [canvas.width, canvas.height] = [pad * 3 + poster + column, height];
  const p = canvas.getContext("2d")!;
  p.fillStyle = plate;
  p.fillRect(0, 0, canvas.width, height);
  if (card?.width) p.drawImage(card, pad, pad, poster, height - pad * 2);
  const x = pad * 2 + poster;
  p.fillStyle = "#ffffff";
  p.fillRect(x, pad, field, field);
  p.imageSmoothingEnabled = false;
  p.drawImage(code, x + 12, pad + 12);
  p.imageSmoothingEnabled = true;
  p.fillStyle = ink;
  p.textBaseline = "top";
  fitted(p, name, 34, column);
  p.fillText(name, x, pad + field + 18, column);
  p.font = "500 20px Geologica, sans-serif";
  p.globalAlpha = .8;
  p.fillText(by ? tr("Design by %1", by) : "", x, pad + field + 62, column);
  p.fillText(tr("Key for the .ryocard file"), x, pad + field + 92, column);
  const blob = await new Promise<Blob | null>(done => canvas.toBlob(done, "image/png"));
  return blob && new Uint8Array(await blob.arrayBuffer());
}
