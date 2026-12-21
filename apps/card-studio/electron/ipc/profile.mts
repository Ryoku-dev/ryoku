// Your card's writes (WP10a). Go owns profile.json, the picture beside it, and the card record,
// so this area only checks what the window asks for, runs ryoku-hub, and asks for a publish.
// Reads stay in ipc/card.mts: one snapshot, one badge status, which this area must not repeat.
import { join } from "node:path";
import { argument, PATH, publisher } from "../profile-edit.mts";
import { run, studio } from "../hub.mts";
import { xdg } from "../paths.mts";
import { check, Refused } from "./context.mts";
import type { Context } from "./context.mts";

// a file the person chose through the dialog, or one Electron wrote for them
function localPath(value: unknown): string {
  const path = check.text(value, 4096);
  if (!path.startsWith("/") || path.includes("\0")) throw new Refused("Expected an absolute path.");
  return path;
}

function setting(value: unknown): string {
  const path = check.text(value, 128);
  if (!PATH.test(path)) throw new Refused("That is not a setting path.");
  return path;
}

export function register(ctx: Context): void {
  const published = publisher(error => console.error("card-studio: publish:", error));
  // a write that prints nothing has still done its job once profile.json holds it
  const written = { output: join(xdg.config(), "ryoku", "profile.json") };
  const write = async (verb: string, args: string[]) => {
    const answer = await run(["profile", verb, ...args], written);
    published.schedule();
    return answer;
  };

  ctx.handle("studio:profile:set", payload => {
    const { pairs } = check.object(payload);
    if (!Array.isArray(pairs) || !pairs.length || pairs.length > 8) throw new Refused("Expected a few settings.");
    return write("set", pairs.map(pair => {
      if (!Array.isArray(pair)) throw new Refused("That is not a setting path.");
      return argument(setting(pair[0]), pair[1]);
    }));
  });
  ctx.handle("studio:profile:unset", payload => write("unset", [setting(check.object(payload).path)]));
  ctx.handle("studio:profile:reset", () => write("reset", []));
  // WP10b asks for the same debounced publish after a publication is selected or cleared
  ctx.handle("studio:profile:publish", () => (published.schedule(), null));

  ctx.handle("studio:profile:picture", payload => write("picture", [localPath(check.object(payload).path)]));
  ctx.handle("studio:profile:cutout", payload => {
    const { clear, path } = check.object(payload);
    return write("cutout", [clear === true ? "--clear" : localPath(path)]);
  });
  ctx.handle("studio:profile:wallpaper", () => run(["profile", "wallpaper"]));
  // the chooser judges a file by its bytes before the person keeps it
  ctx.handle("studio:profile:inspect", payload => run(["media", "preview", localPath(check.object(payload).path)], { timeout: 40_000 }));

  // R39 and R40: the worn design's own clip, played only through studio://. Go has to name the
  // file it verified under the design, or the button stays away.
  ctx.handle("studio:profile:music", async payload => {
    const { id } = check.object(payload);
    const design = check.id(id);
    const { source } = (await studio("music", ["get", design])) as { source?: string };
    return typeof source === "string" && source.startsWith("/") && source.endsWith("/music.opus")
      ? { url: `studio://music/clip/${design}.opus` } : null;
  });
  ctx.handle("studio:profile:video", async payload => {
    const { id } = check.object(payload);
    const design = check.id(id);
    const { revision, width, height } = (await studio("video", ["get", design])) as { revision?: string, width?: number, height?: number };
    return typeof revision === "string" && /^[0-9a-f]{24}$/.test(revision)
      ? { url: `studio://video/clip/${design}.mp4`, cover: `studio://video/cover/${design}.png`, revision, width: width || 0, height: height || 0 } : null;
  });

  // the card follows the worn design; ipc/card.mts reads badge status once afterwards (R32)
  ctx.handle("studio:profile:wear", payload => studio("wear", [check.id(check.object(payload).id)]));
  ctx.handle("studio:profile:unwear", () => studio("unwear", []));
}
