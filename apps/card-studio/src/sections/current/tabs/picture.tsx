// CardEditor.qml's Picture tab (525-641) at cs/base 538ac4736: the stock figure, your own picture
// through the chooser, the ten ryodecors tiles, the moving-picture rule, the live wallpaper and the
// Stand cutout. Every file goes to `profile picture`, which reads what it is from its bytes.
import { useEffect, useState } from "react";
import { openFile } from "../../../shared/api/core.ts";
import { clearCutout, mediaPreview, profileWallpaper, setCutout, type Wallpaper } from "../../../shared/api/profile.ts";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button.tsx";
import { useCurrent } from "../context.ts";
import { coversOwnFace, adopt, cutoutWords, freshHero, posterOf } from "../adopt.ts";
import { GALLERY } from "../hero.ts";
import { Tile } from "../controls.tsx";

function PictureTab() {
  const { card, face, hero, edits, onTab } = useCurrent();
  const [error, setError] = useState("");
  const [cut, setCut] = useState("");
  const [wall, setWall] = useState<Wallpaper>({ video: false });
  const [taken, setTaken] = useState(false);
  const badge = card?.badge ?? null;
  const moving = !!badge?.badge;                       // video is a badge holder's own
  const standStyle = (badge?.styles ?? []).includes("stand") && card?.profile.style === "stand";
  const custom = hero.kind === "custom";

  useEffect(() => { if (moving) void profileWallpaper().then(setWall, () => undefined); }, [moving]);

  const keep = (source: string) => {
    setError("");
    if (hero.cutout === true) void clearCutout().catch(() => undefined);
    void edits.setHero(freshHero(source), tr("Card figure"));
  };

  const choose = async () => {
    const path = await openFile("picture").catch(() => null);
    if (!path) return;
    setTaken(true);
    // Go judges the bytes before the file is kept, so a name that lies about its kind never lands
    const seen = await mediaPreview(path).catch(() => null);
    if (!seen) { setTaken(false); return void setError(posterError()); }
    adopt(path, source => { setTaken(false); keep(source); onTab("adjust"); },
      why => { setTaken(false); setError(why); });
  };

  const cutFile = async () => {
    const path = await openFile("picture").catch(() => null);
    if (!path) return;
    setCut("");
    setCutout(path).then(answer => {
      if (answer.cutout !== "hero-cutout.png") throw new Error(tr("A cutout is a PNG with a clear ground."));
      return edits.setHero({ cutout: true }, tr("Card cutout"));
    }, why => setCut(cutoutWords(why)));
  };

  return <div className="tab-form">
    <div className="tiles">
      <Tile label={tr("Caracalla")} art="studio://hero/caracalla.png" chosen={hero.kind === "default" || !hero.kind}
        onClick={() => void edits.setHero({ kind: "default", source: "" }, tr("Card figure"))} />
      <Tile label={custom ? tr("Change") : tr("Your picture")} art={custom ? posterOf(card) || undefined : undefined}
        chosen={custom} onClick={() => void choose()} />
      {GALLERY.map(name => <Tile key={name} label={name.replace(/\.png$/, "").replace(/-/g, " ")} art={`studio://hero/gallery/${name}`}
        chosen={hero.kind === "gallery" && hero.source === name}
        onClick={() => void edits.setHero({ kind: "gallery", source: name }, tr("Card figure"))} />)}
    </div>
    <p>{moving
      ? tr("Your picture may move: a GIF, an animated WebP or a video up to %1 seconds and 10 MB. It plays while you point at the card.", 60)
      : tr("Your picture may move: a GIF or animated WebP up to 60 seconds and 10 MB. Local animation needs no badge or account.")}</p>
    {moving && wall.video === true && fits(wall) && wall.path && <Button size="sm" variant="outline" disabled={taken}
      onClick={() => adopt(wall.path!, keep, error2 => setError(error2))}><span>{tr("Use my live wallpaper")}</span></Button>}
    {moving && wall.video === true && !fits(wall) && wall.path
      && <p>{tr("Your live wallpaper is %1, over the 10 MB a moving picture can be.", wall.size || "")}</p>}
    {error && <p className="refusal">{error}</p>}
    {coversOwnFace(face) && <p className="refusal">{tr("This design draws its own face. Choose the standard face before adding a picture.")}</p>}
    {standStyle && custom && <div className="field field-wide">
      <div className="field-text">
        <span className="field-title">{tr("Cutout for the figure breaking the frame")}</span>
        <span className="field-detail">{hero.cutout === true ? tr("The Stand card lays it over its panel's border")
          : tr("A PNG of your picture's figure on a clear ground, the picture's own shape")}</span>
      </div>
      <div className="field-control">
        <Button size="compact" variant="outline" onClick={() => void cutFile()}><span>{hero.cutout === true ? tr("Change") : tr("Choose")}</span></Button>
        {hero.cutout === true && <Button size="compact" variant="ghost-muted"
          onClick={() => void clearCutout().then(() => edits.setHero({ cutout: false }, tr("Card cutout")), () => undefined)}>
          <span>{tr("Remove")}</span>
        </Button>}
      </div>
      {cut && <p className="refusal">{cut}</p>}
    </div>}
  </div>;
}

const fits = (wall: Wallpaper) => (wall.bytes ?? 0) <= (wall.limit ?? 0);
const posterError = () => tr("That picture could not be used. Choose another.");

export default { id: "picture", get title() { return tr("Picture"); }, order: 2, Component: PictureTab };
