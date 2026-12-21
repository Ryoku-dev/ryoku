// This machine's card data for the stage's card: one cardProfile() and one listener per window
// (src/render/card/README.md), started by the first card that needs it. Wear and unwear refresh it.
import { useSyncExternalStore } from "react";
import { afterWear, cardProfile, onCardChanged, type CardProfile } from "../shared/api/card.ts";

let profile: CardProfile | null = null;
let started = false;
const waiting = new Set<() => void>();
const take = (next: CardProfile) => {
  profile = next;
  for (const tell of waiting) tell();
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
export const useProfile = () => useSyncExternalStore(subscribe, () => profile);
export const wore = () => afterWear().then(take, () => undefined);
