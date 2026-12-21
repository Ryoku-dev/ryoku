// What every tab of Your card reads: the card's data, the face the preview draws, the figure it
// holds, which preview is showing and the writes. index.tsx makes it; a tab never reaches for the
// store itself, so a tab file stays one column of the form.
import { createContext, useContext } from "react";
import type { CardProfile, Hero } from "../../shared/api/card.ts";
import type { Face } from "./card.ts";
import type { useEdits } from "./edit.ts";

export interface Current {
  card: CardProfile | null;
  face: Face;
  hero: Hero;
  /** The preview the tab asked for: the card, or Home's plate. */
  view: "card" | "home";
  /** Picture and Adjust draw the classic figure alone while a design covers it (G18). */
  classic: boolean;
  editing: boolean;
  /** Under 400 px the choices take their short words, as CardEditor.qml:658-692 does (G25). */
  narrow: boolean;
  tab: string;
  onTab: (tab: string) => void;
  onView: (view: "card" | "home") => void;
  edits: ReturnType<typeof useEdits>;
  /** The card's scene is paused (or motion is reduced), so its music is too. */
  paused: boolean;
  /** Counts Replay presses; the music goes back to its start with each. */
  run: number;
}

const place = createContext<Current | null>(null);

export const Provide = place.Provider;

export function useCurrent(): Current {
  const value = useContext(place);
  if (!value) throw new Error("A Your card tab needs the place it belongs to.");
  return value;
}
