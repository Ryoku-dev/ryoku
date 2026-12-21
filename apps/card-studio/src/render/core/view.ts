// What a card view (canvas.tsx) shows and where, apart from React so the tests reach it. The
// focused stage follows ryoku/hub/quickshell/studio/editor/Canvas.qml at 0ed936273 (unchanged
// at origin/unstable-dev 3dd4b8264).
import * as Studio from "@hub/studio/editor/Studio.js";
import { BLEED } from "../card/geometry.ts";
import type { CardCanvasProps, CardState, PlaneName, SceneState } from "./types.ts";

// ponytail: the whole card at the zoomed size, capped; drawing only what shows needs a view
// rect in CardRenderer.render
const CAP = 4096;

/** Where a view `width` x `height` CSS px big draws: what it shows in its own units (the card,
 *  or the focused plane at its bake size as Canvas.qml's stage is, so the plane keeps its
 *  aspect), CSS px per unit, its top left, and the pixels drawn (a plane no finer than its bake). */
export function fit(focus: PlaneName | null, view: CardCanvasProps["view"], width: number, height: number, dpr: number, bleed = false) {
  const size = focus ? Studio.planeSize(focus)! : Studio.CARD;
  const scale = view ? view.zoom : Math.min(width / size.width, height / size.height);
  // a bleeding card draws its margin too: `extent` is what is drawn, `margin` how far it reaches past the card
  const margin = bleed && !focus ? BLEED : { x: 0, y: 0 };
  const extent = { width: size.width + 2 * margin.x, height: size.height + 2 * margin.y };
  const pixels = Math.min(scale * dpr, CAP / Math.max(extent.width, extent.height), focus ? 1 : Infinity);
  return {
    size, extent, margin, scale,
    // the card's top left in the frame; the drawn rectangle starts `margin` earlier
    left: view ? -view.x * scale : (width - size.width * scale) / 2,
    top: view ? -view.y * scale : (height - size.height * scale) / 2,
    w: Math.max(1, Math.round(extent.width * pixels)), h: Math.max(1, Math.round(extent.height * pixels)),
  };
}

/** The card a view draws at `seconds`; a view is never a bake, so it never captures. */
export function cardState(p: CardCanvasProps, seconds: number, scene: SceneState | null, tilt: { x: number; y: number }): CardState {
  return {
    source: p.source, profile: p.profile ?? null, seconds, playing: !!p.playing, scene, tilt: { ...tilt },
    turn: p.turn ?? 0, entrance: p.entrance ?? 1, capturing: false, editingPin: !!p.editingPin, previewPin: !!p.previewPin, bleed: !!p.bleed,
  };
}

/** Arrows and Space reach the scene only while it plays on the card's front and the pointer may turn it
 *  (TradingCard.qml:63); a card without a world leaves them to the page. */
export const sceneKeysOn = (p: CardCanvasProps, world: boolean) => !!p.sceneKeys && !!p.interactive && world && !!p.playing && (p.turn ?? 0) <= .5;
