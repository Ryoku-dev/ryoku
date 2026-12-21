// This machine's card data, and the face Home draws (design.md R31). One cardProfile() and one
// listener per window (src/render/card/README.md); wear and unwear refresh it. Reads live in
// electron/ipc/card.mts, which runs badge status once at start and after a wear, never on a timer.
import { useEffect, useState, useSyncExternalStore } from "react";
import { load } from "../../shared/api/core.ts";
import { afterWear, cardProfile, onCardChanged, type BadgeStatus, type CardProfile } from "../../shared/api/card.ts";
import { videoClip } from "../../shared/api/profile.ts";
import type { CardSource, CardVideo } from "../../render/core/types.ts";
import type { Project } from "../../shared/project.ts";

let profile: CardProfile | null = null;
let started = false;
const waiting = new Set<(card: CardProfile) => void>();
const take = (next: CardProfile) => {
  profile = next;
  for (const tell of waiting) tell(next);
};

function subscribe(tell: () => void) {
  if (!started) {
    started = true;
    onCardChanged(take);
    cardProfile().then(take, () => undefined);
  }
  waiting.add(tell);
  return () => { waiting.delete(tell); };
}

/** The card's own data: its profile, its picture, what it wears, its badge and its facts. */
export const useCard = (): CardProfile | null => useSyncExternalStore(subscribe, () => profile);

/** What the window holds now, for code that writes and must read what was there before. */
export const current = () => profile;

/** After a wear or an unwear: badge status once, then the card again (R32). */
export const wore = () => afterWear().then(take, () => undefined);

/** What a card view draws, and what Home's name is for it. */
export interface Face { source: CardSource; name: string; worn: string }

/** Home's order (R31): the worn design, then a baked pack, then the classic face. */
export function faceOf(card: CardProfile | null, project: Project | null, video: CardVideo | null, id = ""): Face {
  if (id && project) {
    return { source: { kind: "design", projectId: id, project, video }, name: project.name, worn: id };
  }
  const pack = packOf(card?.badge ?? null);
  if (pack) return { source: { kind: "pack", spec: pack.spec, base: pack.base }, name: pack.spec.name, worn: "" };
  return { source: { kind: "classic" }, name: "", worn: "" };
}

/** The design Home wears on the badge's strength, and which of its two pictures to read. */
export function packOf(badge: BadgeStatus | null): { spec: NonNullable<BadgeStatus["design"]>["spec"]; base: "design" | "worn" } | null {
  for (const base of ["design", "worn"] as const) {
    const pack = badge?.[base];
    if (pack?.spec?.card) return { spec: pack.spec, base };
  }
  return null;
}

/** The worn design's project, read once per design id; a design gone or broken draws the classic face. */
export function useFace(card: CardProfile | null): Face {
  const id = card?.worn.live?.id ?? "";
  const [shown, setShown] = useState<Face>(() => faceOf(card, null, null));
  useEffect(() => {
    let alive = true;
    if (!id) return setShown(faceOf(card, null, null, ""));
    void Promise.all([load(id).catch(() => null), videoClip(id).catch(() => null)]).then(([opened, clip]) => {
      if (alive) setShown(faceOf(card, opened?.project ?? null, clip ? { cover: clip.cover, width: clip.width, height: clip.height } : null, id));
    });
    return () => { alive = false; };
    // the card itself arrives by the listener, so only a different design reloads
  }, [id]);
  return shown;
}

/** The name a design's own music or video belongs to, or "" when the card wears none. */
export const wornId = (card: CardProfile | null) => card?.worn.live?.id ?? "";
