// StudioCurrent.qml at cs/base 538ac4736 (parity.md G17): what Home's card is, the words for what
// the pointer does to it, and the ways out. It does not draw the card: index.tsx keeps one preview
// for every tab, so the card never starts over when a tab changes.
import { ArrowCounterClockwiseIcon, HouseIcon, IdentificationCardIcon, PencilSimpleIcon, PlusIcon, ShareNetworkIcon, SignOutIcon } from "@phosphor-icons/react";
import { shareWorn } from "../../../flows/share.tsx";
import { restore, stock } from "../../../shared/api/share.ts";
import { ask } from "../../../shell/dialogs.tsx";
import { navigate } from "../../../shell/router.ts";
import { toast } from "../../../shell/toasts.tsx";
import { store } from "../../../store/index.ts";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button.tsx";
import { useCurrent } from "../context.ts";
import { wore } from "../card.ts";
import { MusicButton, useClip, VideoButton } from "../clip.tsx";
import { openWornDesign, takeOff, wear as wearDesign } from "../banner.tsx";
import { RarityOfThisPC } from "../rarity.tsx";
import "../../../flows/flows.css";
import "../badge/badge.css";

const hint = (worn: boolean) => worn ? tr("This design follows your edits. Open it to change the layers, animation or finish.")
  : tr("Choose a picture or GIF for the portrait. Create a design to use the entire card.");
const fail = (error: unknown) => { toast((error as Error).message, { error: true }); };

async function reset() {
  const answer = await ask({ title: tr("Reset the classic card?"), body: tr("Its picture, words and layout go back to how Ryoku shipped them. Your designs stay. You can undo it right after."),
    actions: [tr("Reset the card"), tr("Cancel")] });
  if (answer !== 0) return;
  const { before } = await stock();
  toast(tr("The classic card is as Ryoku shipped it"), { action: { label: tr("Undo"), run: () => void restore(before).then(() => toast(tr("Your card is back as it was")), fail) } });
}

function CardTab() {
  const { card, face, edits, onTab, paused, run } = useCurrent();
  const worn = card?.worn.live ?? null;
  const home = card?.profile.homeView === "card"; // else Home shows the plate, and the card is a press away there
  const clip = useClip(worn?.id ?? "", true);
  const open = store.id, name = store.project?.name ?? "";
  const putOn = () => open && wearDesign(open, why => why ? toast(why, { error: true }) : void wore());

  return <div className="tab-card">
    <span className="group">{home ? tr("On your Home") : tr("Your card")}</span>
    <h2 className="card-name">{face.name || tr("Classic card")}</h2>
    {face.source.kind === "design" && face.source.project.by && <p><strong>{tr("Design by %1", face.source.project.by)}</strong></p>}
    <p>{hint(!!worn)}</p>
    <div className="tab-actions">
      <Button size="sm" variant="default" onClick={() => void shareWorn().catch(fail)}><ShareNetworkIcon /><span>{tr("Share")}</span></Button>
      <Button size="sm" variant="outline" onClick={() => worn ? void openWornDesign(card) : onTab("picture")}>
        <PencilSimpleIcon /><span>{worn ? tr("Edit this design") : tr("Choose picture")}</span>
      </Button>
      {worn && <Button size="sm" variant="ghost-muted" onClick={() => takeOff(card)}><SignOutIcon /><span>{tr("Take off")}</span></Button>}
    </div>
    {card && !home && <div className="tab-home"><p>{tr("Home in Ryoku Settings shows your name and PC facts now, not this card.")}</p>
      <Button size="sm" variant="outline" onClick={() => void edits.set("homeView", "card", tr("Home view"))}><HouseIcon /><span>{tr("Show card on Home")}</span></Button></div>}
    {/* R39 and R40: the worn design's clip, offered to its owner only, and started by a press */}
    {clip.video ? <VideoButton clip={clip.video} /> : clip.music ? <MusicButton url={clip.music} paused={paused} replay={run} /> : null}
    {!worn && <div className="tab-actions">
      {open && <Button size="sm" variant="outline" onClick={putOn}><IdentificationCardIcon /><span>{tr("Use “%1” as your card", name)}</span></Button>}
      <Button size="sm" variant="ghost-muted" onClick={() => navigate("create")}><PlusIcon /><span>{tr("New design")}</span></Button>
    </div>}
    <hr />
    {card && <RarityOfThisPC facts={card.facts} />}
    {!worn && <><hr />
      <div className="tab-actions"><Button size="sm" variant="ghost-muted" onClick={() => void reset().catch(fail)}><ArrowCounterClockwiseIcon /><span>{tr("Reset the classic card")}</span></Button></div></>}
  </div>;
}

export default { id: "card", get title() { return tr("Card"); }, order: 1, Component: CardTab };
