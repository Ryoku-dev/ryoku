// studio://video serves the four video files Card Studio may show, read only: a design's saved
// clip and its cover frame, the private preview `studio video inspect` compressed, and the clip of
// one verified received print (R40). Only these names reach the disk, never a path from the window.
import { join } from "node:path";
import { mediaResponse } from "./music-protocol.mts";
import { designDir, xdg } from "./paths.mts";

// the cover frame is a picture, so it keeps the same rule as the rest: one name, inside one folder
function source(path: string): { root: string; file: string; type: string } | null {
  let m: RegExpExecArray | null;
  if (m = /^\/clip\/([0-9a-f]{12}|[0-9a-f]{16})\.mp4$/.exec(path)) return { root: join(designDir(m[1]), "video"), file: "video.mp4", type: "video/mp4" };
  if (m = /^\/cover\/([0-9a-f]{12}|[0-9a-f]{16})\.png$/.exec(path)) return { root: join(designDir(m[1]), "video"), file: "poster.png", type: "image/png" };
  if (m = /^\/preview\/([0-9a-f]{12})\.mp4$/.exec(path)) return { root: join(xdg.cache(), "ryoku", "studio-video", m[1]), file: "video.mp4", type: "video/mp4" };
  if (m = /^\/previewposter\/([0-9a-f]{12})\.png$/.exec(path)) return { root: join(xdg.cache(), "ryoku", "studio-video", m[1]), file: "poster.png", type: "image/png" };
  if ((m = /^\/card\/(card-video-[0-9a-f]{16}-[0-9a-f]{12}\.mp4)$/.exec(path))) return { root: join(xdg.cache(), "ryoku", "team"), file: m[1], type: "video/mp4" };
  return null;
}

export const videoResponse = (request: Request) => {
  const found = source(new URL(request.url).pathname);
  return found ? mediaResponse(request, found.root, found.file, found.type) : new Response(null, { status: 404 });
};
