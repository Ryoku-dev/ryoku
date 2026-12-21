// What a card view (canvas.tsx) shows and where, apart from React so the tests reach it. The
// focused stage follows ryoku/hub/quickshell/studio/editor/Canvas.qml at 0ed936273 (unchanged
// at origin/unstable-dev 3dd4b8264).
import * as Studio from "@hub/studio/editor/Studio.js";
import type { CardProfile } from "../../shared/api/card.ts";
import type { CardCanvasProps, CardState, PlaneName, SceneState } from "./types.ts";

/** CardCanvasProps and what it does not carry yet (asked of types.ts): this machine's card for
 *  the classic face and the worn badge, and the editor's pin (Canvas.qml binds both flags). */
export type CardViewProps = CardCanvasProps & { profile?: CardProfile | null; editingPin?: boolean; previewPin?: boolean };

// ponytail: the whole card at the zoomed size, capped; drawing only what shows needs a view
// rect in CardRenderer.render
const CAP = 4096;

/** Where a view `width` x `height` CSS px big draws: what it shows in its own units (the card,
 *  or the focused plane at its bake size as Canvas.qml's stage is, so the plane keeps its
 *  aspect), CSS px per unit, its top left, and the pixels drawn (a plane no finer than its bake). */
export function fit(focus: PlaneName | null, view: CardCanvasProps["view"], width: number, height: number, dpr: number) {
  const size = focus ? Studio.planeSize(focus)! : Studio.CARD;
  const scale = view ? view.zoom : Math.min(width / size.width, height / size.height);
  const pixels = Math.min(scale * dpr, CAP / Math.max(size.width, size.height), focus ? 1 : Infinity);
  return {
    size, scale,
    left: view ? -view.x * scale : (width - size.width * scale) / 2,
    top: view ? -view.y * scale : (height - size.height * scale) / 2,
    w: Math.max(1, Math.round(size.width * pixels)), h: Math.max(1, Math.round(size.height * pixels)),
  };
}

/** The card a view draws at `seconds`; a view is never a bake, so it never captures. */
export function cardState(p: CardViewProps, seconds: number, scene: SceneState | null, tilt: { x: number; y: number }): CardState {
  return {
    source: p.source, profile: p.profile ?? null, seconds, playing: !!p.playing, scene, tilt: { ...tilt },
    turn: p.turn ?? 0, entrance: 1, capturing: false, editingPin: !!p.editingPin, previewPin: !!p.previewPin,
  };
}
