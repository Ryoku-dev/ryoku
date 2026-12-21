// The Hub's render of a QML face, drawn as the card's front. Frames are decoded one at a time
// from the animated WebP and only the few the clock needs stay resident, so 72 frames never
// become 72 textures. Everything is drawn through a 2D layer so the card's own corners clip it.
import { tr } from "../../shared/i18n.ts";
import type { FaceState, RenderContext } from "../core/types.ts";
import { card } from "./geometry.ts";
import type { Pen } from "./drawing.ts";

type Moving = Extract<FaceState, { url: string }>;

/** The two frames a moment falls between and how far into the second it is (0..1). */
export function frameAt(seconds: number, fps: number, frames: number) {
  const at = Math.max(0, seconds) * fps, whole = Math.floor(at);
  return { a: whole % frames, b: (whole + 1) % frames, mix: at - whole };
}

/** Why the placeholder shows for a face: the Hub's reason, or a render that would not decode; "" draws no note. */
export const failure = (asked: FaceState | null | undefined, broken: boolean) =>
  !asked ? "" : "failed" in asked ? asked.failed : broken ? tr("The picture could not be read.") : "";

interface Entry {
  decoder?: ImageDecoder; count: number; frames: Map<number, VideoFrame>; pending: Set<number>; error: boolean;
  shown: number; // the frame drawn last, kept until a newer one lands so the picture never blinks
}
const KEEP = 3;

export function moving(ctx: RenderContext) {
  const entries = new Map<string, Entry>();
  const thumbs = new Map<string, { asked: string; bitmap: ImageBitmap | null }>();
  const used = new Set<string>();

  const free = (e: Entry) => { e.decoder?.close(); for (const f of e.frames.values()) f.close(); e.frames.clear(); };
  async function open(url: string, e: Entry) {
    try {
      const response = await fetch(url);
      if (!response.ok) throw new Error("face");
      const data = await response.arrayBuffer();
      // the entry may have been freed while this fetched; a decoder made now would never close
      if (entries.get(url) !== e) return;
      e.decoder = new ImageDecoder({ data, type: "image/webp" });
      await e.decoder.tracks.ready;
      e.count = e.decoder.tracks.selectedTrack!.frameCount;
    } catch { e.error = true; }
    ctx.invalidate();
  }
  function want(url: string, e: Entry, index: number, keep: number[]) {
    if (!e.decoder || e.frames.has(index) || e.pending.has(index) || index >= e.count) return;
    e.pending.add(index);
    void e.decoder.decode({ frameIndex: index }).then(({ image }) => {
      if (entries.get(url) !== e) { image.close(); return; }
      e.frames.set(index, image);
      for (const [i, f] of e.frames) if (e.frames.size > KEEP && !keep.includes(i) && i !== e.shown) { f.close(); e.frames.delete(i); }
    }).catch(() => { e.error = true; }).finally(() => { e.pending.delete(index); ctx.invalidate(); });
  }
  // The picture is asked again when the design's face revision changes (the Hub rewrites the
  // thumbnail on save). The one drawn stays until the new one lands, and only a few stay.
  function thumb(url: string, revision: string) {
    let t = thumbs.get(url);
    if (t?.asked === revision) return t.bitmap;
    if (t) t.asked = revision;
    else {
      if (thumbs.size >= 8) for (const [k, old] of thumbs) { old.bitmap?.close(); thumbs.delete(k); break; }
      thumbs.set(url, t = { asked: revision, bitmap: null });
    }
    const mine = t;
    void fetch(url).then(r => r.ok ? r.blob() : Promise.reject(new Error("thumb"))).then(blob => createImageBitmap(blob))
      .then(bitmap => {
        if (thumbs.get(url) !== mine || mine.asked !== revision) return bitmap.close();
        mine.bitmap?.close(); mine.bitmap = bitmap; ctx.invalidate();
      }, () => undefined);
    return t.bitmap;
  }

  return {
    /** The key and painter of the face layer: the thumbnail until a frame is here, then the frames
     *  for `seconds`, the second one faded in by how far the moment is between them. */
    layer(face: Moving | null, thumbUrl: string, seconds: number) {
      const under = thumbUrl ? thumb(thumbUrl, face?.url ?? "") : null;
      let a = -1, b = -1, mix = 0;
      const e = face ? entries.get(face.url) ?? (() => {
        const made: Entry = { count: 0, frames: new Map(), pending: new Set(), error: false, shown: -1 };
        entries.set(face.url, made); void open(face.url, made);
        return made;
      })() : undefined;
      if (face && e) {
        used.add(face.url);
        if (e.count) {
          ({ a, b, mix } = frameAt(seconds, face.fps, Math.min(face.frames, e.count)));
          want(face.url, e, a, [a, b]);
          if (mix > 0) want(face.url, e, b, [a, b]);
        }
        if (e.frames.has(a)) e.shown = a;
      }
      const base = e?.frames.get(e.shown) ?? null, next = mix > 0 ? e?.frames.get(b) : undefined;
      const fade = next && base ? Math.round(mix * 32) / 32 : 0;
      const key = JSON.stringify([face?.url, e?.shown, fade, !!under]);
      return {
        key,
        paint(p: Pen) {
          const picture = base ?? under;
          if (picture) p.drawImage(picture, card.x, card.y, card.width, card.height);
          if (base && next && fade > 0) { p.globalAlpha = fade; p.drawImage(next, card.x, card.y, card.width, card.height); p.globalAlpha = 1; }
        },
      };
    },
    /** The render could not be read: draw the placeholder as for a failed render. */
    broken: (face: Moving) => !!entries.get(face.url)?.error,
    /** A requested face has no frame to show yet. */
    pending(face: Moving) {
      const e = entries.get(face.url);
      return !!e && !e.error && !e.frames.has(e.shown);
    },
    end() {
      for (const [url, e] of entries) if (!used.has(url)) { free(e); entries.delete(url); }
      used.clear();
    },
    dispose() { for (const e of entries.values()) free(e); entries.clear(); for (const t of thumbs.values()) t.bitmap?.close(); thumbs.clear(); },
  };
}
export type MovingFaces = ReturnType<typeof moving>;
