// R39: only the saved Opus clip, the private WAV preview and Go's decoded print audio.
// The media response also serves the Video routes; seeking uses a single HTTP byte range.
import { constants } from "node:fs";
import { open, realpath } from "node:fs/promises";
import { join, resolve } from "node:path";
import { designDir, xdg } from "./paths.mts";

const missing = () => new Response(null, { status: 404 });

export async function mediaResponse(request: Request, root: string, file: string, type: string): Promise<Response> {
  if (request.method !== "GET") return new Response(null, { status: 405 });
  const { search, username, password, port } = new URL(request.url);
  if (username || password || port || (search && !/^\?v=[a-f0-9]{12,24}$/.test(search))) return missing();
  const path = resolve(root, file);
  // the data or cache folder may itself sit behind a symlink; only the file must not
  const real = resolve(await realpath(root).catch(() => root), file);
  try {
    if (await realpath(path) !== real) return missing();
    const handle = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    try {
      const info = await handle.stat();
      const size = info.size;
      if (!info.isFile() || size < 1 || size > 116 * 1024 * 1024) return missing();
      const range = request.headers.get("range");
      const m = range && /^bytes=(\d*)-(\d*)$/.exec(range);
      const start = !m ? 0 : m[1] ? Number(m[1]) : Math.max(0, size - Number(m[2]));
      const end = m && m[1] && m[2] ? Math.min(size - 1, Number(m[2])) : size - 1;
      if (range && (!m || start > end)) return new Response(null, { status: 416, headers: { "content-range": `bytes */${size}` } });
      const body = new Uint8Array(end - start + 1);
      let read = 0;
      while (read < body.length) {
        const { bytesRead } = await handle.read(body, read, body.length - read, start + read);
        if (!bytesRead) return missing();
        read += bytesRead;
      }
      return new Response(body, { status: range ? 206 : 200, headers: {
        "content-type": type, "content-length": String(body.length), "accept-ranges": "bytes",
        ...(range ? { "content-range": `bytes ${start}-${end}/${size}` } : {}),
        "cache-control": "no-store", "x-content-type-options": "nosniff",
        "access-control-allow-origin": "studio://app", "content-security-policy": "default-src 'none'; sandbox",
      } });
    } finally { await handle.close(); }
  } catch { return missing(); }
}

export function musicResponse(request: Request): Promise<Response> | Response {
  const path = new URL(request.url).pathname;
  let m: RegExpExecArray | null;
  if ((m = /^\/clip\/([0-9a-f]{12}|[0-9a-f]{16})\.opus$/.exec(path))) return mediaResponse(request, designDir(m[1]), "music.opus", "audio/ogg");
  if ((m = /^\/preview\/([0-9a-f]{12}\.wav)$/.exec(path))) return mediaResponse(request, join(xdg.cache(), "ryoku", "studio-music"), m[1], "audio/wav");
  if ((m = /^\/card\/(card-audio-[0-9a-f]{16}-[0-9a-f]{12}\.wav)$/.exec(path))) return mediaResponse(request, join(xdg.cache(), "ryoku", "team"), m[1], "audio/wav");
  return missing();
}
