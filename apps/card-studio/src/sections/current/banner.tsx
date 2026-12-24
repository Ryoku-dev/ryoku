// CardEditor.qml's covered banner (27-36, 473-509) and StudioWindow.qml's wear row, ported at
// cs/base 538ac4736 (parity.md G18). While a design is worn it covers the classic card's picture, so
// the forms say so and offer the way out: add the picture to the design, or take the design off.
import { ImageSquareIcon, PencilSimpleIcon, SignOutIcon, WrenchIcon } from "@phosphor-icons/react";
import { navigate } from "../../shell/router.ts";
import { toast } from "../../shell/toasts.tsx";
import { tr } from "../../shared/i18n.ts";
import { store } from "../../store/index.ts";
import { unwearDesign, wearDesign } from "../../shared/api/profile.ts";
import type { CardProfile } from "../../shared/api/card.ts";
import { Button } from "../../ui/button.tsx";
import { wore, wornId } from "./card.ts";
import { galleryTile } from "./hero.ts";

/** The picture the forms hold, as a source a design can take: the custom figure or a gallery tile. */
export function layerSource(card: CardProfile | null): string {
  const hero = card?.profile.hero ?? {};
  if (hero.kind === "custom") return card?.media.poster ? "studio://hero/poster.png" : "";
  return hero.kind === "gallery" && galleryTile(hero.source ?? "") ? `studio://hero/gallery/${hero.source}` : "";
}

/** A design's pack or live wear hides the classic card's own figure and picture. */
export const covered = (card: CardProfile | null) =>
  !!card?.worn.live || !!card?.badge?.design?.spec?.card || !!card?.badge?.worn;

export function Covered({ card, editing, onUnwear }: { card: CardProfile | null; editing: boolean; onUnwear: () => void }) {
  if (!covered(card)) return null;
  const worn = !!card?.worn.live;
  const source = layerSource(card);
  return <div className="covered">
    <p>{!editing ? tr("The design you wear has words of its own. These show on Home, and your name goes with every card you share.")
      : worn ? tr("This is the classic card. The design you wear has pictures of its own.")
        : tr("Classic preview. Your current design covers this picture. Manage that design in Badge.")}</p>
    <div className="covered-actions">
      {worn && editing && <Button size="sm" variant="default" onClick={() => void openWorn(card, source)}>
        {source ? <ImageSquareIcon /> : <PencilSimpleIcon />}
        <span>{source ? tr("Add picture to design") : tr("Edit current design")}</span>
      </Button>}
      {worn
        ? <Button size="sm" variant="outline" onClick={onUnwear}><SignOutIcon /><span>{tr("Take off design")}</span></Button>
        : <Button size="sm" variant="outline" onClick={() => navigate("badge")}><WrenchIcon /><span>{tr("Manage design")}</span></Button>}
    </div>
  </div>;
}

/** Open the worn design in Design, as StudioWindow.qml's switchTo(Badge.live.id) does. */
export async function openWornDesign(card: CardProfile | null): Promise<boolean> {
  const id = wornId(card);
  if (!id) return false;
  // open() answers nothing: it either loads the design or rejects (shared/store.ts)
  const opened = await store.open(id).then(() => true, () => false);
  if (!opened) {
    toast(tr("The open design could not be saved, so it stays open."), { error: true });
    return false;
  }
  navigate("design");
  return true;
}

// The chosen picture should become one undoable layer of the design just opened. The Design area
// reads `pending` for it; until it does, the design opens and the picture waits there.
async function openWorn(card: CardProfile | null, source: string) {
  pending.value = source;
  if (!(await openWornDesign(card))) pending.value = "";
}

/** The picture a worn design should take, set once and cleared by whoever adds it. */
export const pending = { value: "" };

/** Take off what is worn, and offer to put it straight back (StudioWindow.qml:646). */
export function takeOff(card: CardProfile | null) {
  const id = card?.worn.live?.id ?? "";
  if (!id) return;
  void unwearDesign().then(async () => {
    await wore();
    toast(tr("Design removed from your card."), { action: { label: tr("Undo"), run: () => void wear(id, () => undefined) } });
  }, error => toast((error as Error).message, { error: true }));
}

/** Wear a design here, then read badge status once (R32). `done` answers "" or why not. */
export function wear(id: string, done: (why: string) => void = () => undefined) {
  void wearDesign(id).then(async () => {
    await wore();
    done("");
  }, error => done((error as Error).message));
}
