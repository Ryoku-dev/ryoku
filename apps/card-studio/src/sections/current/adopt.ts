// The card's picture, through Go (CardEditor.qml:135-220 at cs/base 538ac4736). `profile picture`
// reads the bytes, keeps the file beside profile.json and answers with its name; a design that draws
// its own face has no room for a picture, and the cutout is a badge holder's own PNG.
import type { CardProfile } from "../../shared/api/card.ts";
import { setPicture } from "../../shared/api/profile.ts";
import { tr } from "../../shared/i18n.ts";
import type { Face } from "./card.ts";

/** A worn design that draws its face covers the classic figure completely. */
export const coversOwnFace = (face: Face) => face.source.kind === "design" && !!face.source.project.face;

/** The hero patch a new picture starts with: a photo, framed to fill, with no old cutout. */
export const freshHero = (source: string) => ({
  kind: "custom", source, style: "photo", fit: false, zoom: 1, focalX: 0.5, focalY: 0.5,
  brightness: 0, contrast: 0, saturation: 0, cutout: false,
});

/** Hand the file to Go, then answer with the name it kept, or with the reader's words for why not. */
export function adopt(path: string, after: (source: string) => void, refuse: (why: string) => void) {
  setPicture(path).then(answer => {
    if (!/^hero\.[a-z0-9]+$/.test(String(answer.source || ""))) return refuse(pictureWords(new Error("")));
    after(answer.source);
  }, error => refuse(pictureWords(error)));
}

// ryoku-hub's refusals, in the reader's words; the sizes it names stay as it measured them
export function pictureWords(error: unknown): string {
  const said = String((error as Error)?.message || "").trim();
  let m = /moving picture is ([\d.]+ MB); moving pictures can be up to ([\d.]+ MB)/.exec(said);
  if (m) return tr("This moving picture is %1. Moving pictures can be up to %2.", m[1], m[2]);
  if ((m = /file is ([\d.]+ MB); a picture can be up to ([\d.]+ MB)/.exec(said))) return tr("This file is %1. A picture can be up to %2.", m[1], m[2]);
  if ((m = /video is (\d+) seconds long; a moving picture can be up to (\d+) seconds/.exec(said))) return tr("This video is %1 seconds long. A moving picture can be up to %2 seconds.", m[1], m[2]);
  if (/come with a team badge/.test(said)) return tr("Video pictures come with a team badge.");
  if (/named as a video|named as a picture|not what its first bytes say/.test(said)) return tr("This file is not what its name says. Choose another.");
  if (/need (ffprobe|ffmpeg)/.test(said)) return tr("Moving videos need ffmpeg, which Ryoku installs. Reinstall it and try again.");
  return said ? tr("That picture could not be used: %1. Choose another.", said) : tr("That picture could not be used. Choose another.");
}

export function cutoutWords(error: unknown): string {
  const said = String((error as Error)?.message || "").trim().replace(/^ryoku-hub:\s*/, "");
  let m = /needs your picture's shape \((\d+x\d+)\); this one is (\d+x\d+)/.exec(said);
  if (m) return tr("The cutout needs your picture's shape (%1); this one is %2. Cut it from the same picture.", m[1], m[2]);
  if (/no clear ground/.test(said)) return tr("This picture has no clear ground. A cutout keeps only the figure, on transparency.");
  if (/PNG with a clear ground/.test(said)) return tr("A cutout is a PNG with a clear ground.");
  if (/choose your own picture first/.test(said)) return tr("Choose your own picture first: the cutout is cut from it.");
  if (/come with a team badge/.test(said)) return tr("A cutout comes with a team badge.");
  if ((m = /file is ([\d.]+ MB); a cutout can be up to ([\d.]+ MB)/.exec(said))) return tr("This file is %1. A cutout can be up to %2.", m[1], m[2]);
  return said ? tr("That cutout could not be used: %1.", said) : tr("That cutout could not be used.");
}

/** The card's own picture, as the tiles show it: Go's poster of what it kept. */
export const posterOf = (card: CardProfile | null) => {
  const digest = card?.media.digest;
  return card?.media.poster ? `studio://hero/poster.png${/^[0-9a-f]{12,64}$/.test(String(digest)) ? "?v=" + digest : ""}` : "";
};
