// This machine's card data, and the face Home draws (design.md R31). One cardProfile() and one
// listener per window (src/render/card/README.md); wear and unwear refresh it. Reads live in
// electron/ipc/card.mts, which runs badge status once at start and after a wear, never on a timer.
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { load } from "../../shared/api/core.ts";
import { useFaceRender } from "../../shared/face.ts";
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

/** A design read from disk, for the id it was read for. */
export interface Loaded { id: string; project: Project | null; video: CardVideo | null; md5?: string }

/** The face for a card and the design read for it; a design not read yet (or gone) leaves the pack or classic face. */
export const faceFor = (card: CardProfile | null, loaded: Loaded | null): Face => {
  const id = wornId(card);
  const ready = !!id && loaded?.id === id;
  return faceOf(card, ready ? loaded.project : null, ready ? loaded.video : null, ready ? id : "");
};

/** The worn design's project is read once per design id; the face follows the card as it changes,
 *  so a pack or a wear that arrives later still shows. */
export function useFace(card: CardProfile | null): Face {
  const id = wornId(card);
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  useEffect(() => {
    if (!id) return;
    let alive = true;
    void Promise.all([load(id).catch(() => null), videoClip(id).catch(() => null)]).then(([opened, clip]) => {
      if (alive) setLoaded({ id, project: opened?.project ?? null, md5: opened?.md5, video: clip ? { cover: clip.cover, width: clip.width, height: clip.height } : null });
    });
    return () => { alive = false; };
  }, [id]);
  const moving = useFaceRender(id, loaded?.id === id && !!loaded.project?.face, loaded?.md5 ?? null);
  return useMemo(() => {
    const worn = faceFor(card, loaded);
    return worn.source.kind === "design" ? { ...worn, source: { ...worn.source, face: moving } } : worn;
  }, [card, loaded, moving]);
}

/** The name a design's own music or video belongs to, or "" when the card wears none. */
export const wornId = (card: CardProfile | null) => card?.worn.live?.id ?? "";
