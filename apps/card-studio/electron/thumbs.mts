// The design tiles' cache: a thumbnail lands whole or not at all, and one that is not a whole PNG
// reads as missing, so the window draws the tile again (DS-10).
import { mkdir, rename, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { readContained } from "./paths.mts";

const MAX = 2 << 20;
const SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const IEND = Buffer.from("IEND\xaeB`\x82", "latin1"); // the last chunk's type and its fixed CRC

export const wholePng = (bytes: Uint8Array) => {
  const buffer = Buffer.from(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  return buffer.length <= MAX && buffer.subarray(0, 8).equals(SIGNATURE) && buffer.subarray(-8).equals(IEND);
};

export async function readThumb(dir: string, file: string): Promise<Uint8Array | null> {
  const found = await readContained(dir, file);
  return found && wholePng(found) ? new Uint8Array(found) : null;
}

export async function writeThumb(dir: string, file: string, png: Uint8Array): Promise<void> {
  await mkdir(dir, { recursive: true, mode: 0o700 });
  const next = join(dir, `${file}.part`);
  await writeFile(next, png, { mode: 0o600 });
  await rename(next, join(dir, file));
}
