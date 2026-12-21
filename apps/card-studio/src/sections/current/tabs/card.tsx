// StudioCurrent.qml at cs/base 538ac4736 (parity.md G17): what Home's card is, the words for what
// the pointer does to it, and the ways out. It does not draw the card: index.tsx keeps one preview
// for every tab, so the card never starts over when a tab changes.
import { IdentificationCardIcon, MedalIcon, PencilSimpleIcon, PlusIcon, ShareNetworkIcon, SignOutIcon, UserIcon } from "@phosphor-icons/react";
import { navigate } from "../../../shell/router.ts";
import { toast } from "../../../shell/toasts.tsx";
import { store } from "../../../store/index.ts";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button.tsx";
import { useCurrent } from "../context.ts";
import { wore } from "../card.ts";
import { MusicButton, useClip, VideoButton } from "../clip.tsx";
import { takeOff, wear as wearDesign } from "../banner.tsx";

const hint = (dragon: boolean, world: boolean, worn: boolean) => dragon
  ? tr("Drag sideways to circle the dragon or vertically to look down from above. The dragon moves and breathes on its own. Share a PNG or GIF so friends can play in Binder.")
  : world ? tr("Drag to explore, scroll to zoom or tap the scene. Share a PNG or GIF so friends can play in Binder.")
    : worn ? tr("This design follows your edits. Open it to change the layers, animation or finish.")
      : tr("Choose a picture or GIF for the portrait. Create a design to use the entire card.");

function CardTab() {
  const { card, face, onTab } = useCurrent();
  const worn = card?.worn.live ?? null;
  const design = face.source.kind === "design" ? face.source.project : null;
  const world = !!design?.card.sticker?.enabled && !design.face;
  const dragon = design?.card.scene?.preset === "dragon";
  const clip = useClip(worn?.id ?? "", true);
  const open = store.snapshot().id;
  const putOn = () => open && wearDesign(open, why => why ? toast(why, { error: true }) : void wore());

  return <div className="tab-card">
    <span className="group">{tr("On your Home")}</span>
    <h2 className="card-name">{face.name || tr("Classic card")}</h2>
    <p>{hint(dragon && world, world, !!worn)}</p>
    <div className="tab-actions">
      <Button size="sm" variant="default" onClick={() => worn ? navigate("design") : onTab("picture")}>
        <PencilSimpleIcon /><span>{worn ? tr("Edit this design") : tr("Choose picture")}</span>
      </Button>
      <Button size="sm" variant="outline" onClick={() => navigate("share")}><ShareNetworkIcon /><span>{tr("Share")}</span></Button>
    </div>
    <div className="tab-actions">
      <Button size="sm" variant="ghost-muted" onClick={() => navigate("create")}><PlusIcon /><span>{tr("New design")}</span></Button>
      <Button size="sm" variant="ghost-muted" onClick={() => onTab("badge")}><MedalIcon /><span>{tr("Team badge")}</span></Button>
    </div>
    <hr />
    <div className="tab-actions">
      {worn
        ? <Button size="sm" variant="outline" onClick={() => takeOff(card)}><SignOutIcon /><span>{tr("Take off")}</span></Button>
        : open && <Button size="sm" variant="default" onClick={putOn}><IdentificationCardIcon /><span>{tr("Wear")}</span></Button>}
    </div>
    {/* R39 and R40: the worn design's clip, offered to its owner only, and started by a press */}
    {clip.video ? <VideoButton clip={clip.video} /> : clip.music ? <MusicButton url={clip.music} paused={false} /> : null}
    <p className="field-detail"><UserIcon weight="fill" size={14} /> {card?.facts.user || tr("You")}</p>
  </div>;
}

export default { id: "card", get title() { return tr("Card"); }, order: 1, Component: CardTab };
