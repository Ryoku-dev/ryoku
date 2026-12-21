// The card's figure: what CardEditor.qml keeps in `hero`, its fallbacks, and the small amounts of
// maths its preview does (the framing drag, the wheel, and which hint to show). Kept apart from the
// drawing so the tests can read the numbers.
import { tr } from "../../shared/i18n.ts";
import type { Hero } from "../../shared/api/card.ts";
import { worldShown } from "../../render/card/geometry.ts";
import type { CardSource } from "../../render/core/types.ts";

// CardEditor.qml:76 — the figure a card with nothing chosen draws
export const FALLBACK: Hero = { kind: "default", source: "", zoom: 1, focalX: 0.5, focalY: 0.4, dither: 1, invert: false };
export const heroOf = (stored?: Hero): Hero => ({ ...FALLBACK, ...(stored ?? {}) });

// the ten ryodecors tiles, in the order the classic editor lists them
export const GALLERY = ["david.png", "aurelius.png", "laocoon.png", "moon.png", "needle.png",
  "katana.png", "hawk.png", "mic.png", "camera.png", "rashin-hero.png"];
export const galleryTile = (source: string) => GALLERY.includes(source);

// the sliders of the Adjust tab, with the range and the value each one goes back to
export const TUNES = [
  { key: "zoom", label: () => tr("Zoom"), from: 1, to: 4, fallback: 1 },
  { key: "focalX", label: () => tr("Left and right"), from: 0, to: 1, fallback: 0.5 },
  { key: "focalY", label: () => tr("Up and down"), from: 0, to: 1, fallback: 0.5 },
  { key: "brightness", label: () => tr("Brightness"), from: -0.6, to: 0.6, fallback: 0 },
  { key: "contrast", label: () => tr("Contrast"), from: -0.6, to: 0.6, fallback: 0 },
  { key: "saturation", label: () => tr("Colour"), from: -1, to: 1, fallback: 0, look: "photo" },
  { key: "dither", label: () => tr("Dot size"), from: 1, to: 6, fallback: 1, look: "dither" },
] as const;

/** Framing and tone back as they were, the picture kept (CardEditor.qml:97). */
export const RESTORE: Partial<Hero> = { zoom: 1, focalX: 0.5, focalY: 0.5, fit: false, brightness: 0, contrast: 0, saturation: 0, dither: 1, invert: false };

// CardEditor.qml:101 rounds a written value to three decimals
export const round = (value: number) => Math.round(value * 1000) / 1000;
// the wheel zooms ×1.08 a notch, between 1 and 4 (CardEditor.qml:418)
export const zoomBy = (zoom: number, delta: number) => Math.min(4, Math.max(1, zoom * (delta > 0 ? 1.08 : 1 / 1.08)));

/** The framing a drag gives: the picture slides under the pointer within its spare room.
 *  CardEditor.qml:405, where `spare` is how much the zoom has to spare. */
export function focal(from: number, moved: number, shown: number, zoom: number) {
  const spare = Math.max(0.05, zoom - 1);
  return round(Math.min(1, Math.max(0, from - moved / (shown * spare))));
}

/** What the preview's pointer does with this face: a design's world takes it first, so the
 *  picture cannot be framed, and a dragon is orbited (CardEditor.qml:386-437). One answer for the
 *  preview and the Card tab's words. */
export function worldOf(source: CardSource, classic: boolean) {
  const project = source.kind === "design" ? source.project : null;
  const world = !classic && worldShown(project);
  return { world, dragon: world && project?.card.scene?.preset === "dragon" };
}

/** The hint under the preview, for the case the pointer is in (parity.md G19). */
export function hintFor({ world, dragon, custom }: { world: boolean; dragon: boolean; custom: boolean }): string {
  if (world && dragon) return tr("Drag sideways to orbit, up or down to change elevation");
  if (world) return tr("Drag to look around, scroll to zoom");
  if (custom) return tr("Drag your picture to move it, scroll to zoom");
  return tr("Choose your own picture to frame and adjust it");
}

/** The look the figure is drawn in, which decides which sliders and which detail row show. */
export const lookOf = (hero: Hero) => hero.style || "dither";
