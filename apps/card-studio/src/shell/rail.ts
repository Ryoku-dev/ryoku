// What a click on the rail asks for (StudioWindow.qml:206-221 at 9b751b474). Share is the design's
// share dialog, not the Share place, when the open or the worn design has a video (G30); the brand
// mark goes to Create (G23).
import type { Target } from "../shared/api/core.ts";

export interface RailFacts {
  open: { id: string | null; video: boolean };
  worn(): Promise<{ worn: { id: string } | null; video: boolean }>;
}

export async function railTarget(place: string, facts: RailFacts): Promise<Target> {
  if (place === "share") {
    if (facts.open.id && facts.open.video) return { section: "share", project: facts.open.id };
    const state = await facts.worn().catch(() => null);
    if (state?.worn && state.video) return { section: "share", project: state.worn.id };
  }
  return { section: place, project: null };
}
