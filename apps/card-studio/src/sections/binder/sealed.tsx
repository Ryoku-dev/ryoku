// A friend's card file, opened with its key. With its design it is drawn live here and can go on
// your own card or open as a copy; with code of its maker's own it only plays, in the locked box.
import { ArrowClockwiseIcon, CaretLeftIcon, FlipHorizontalIcon, PauseIcon, PencilSimpleIcon, PlayIcon, UserSquareIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { plays } from "../../editor/edits.ts";
import { openDesign } from "../../flows/design-project.ts";
import { CardCanvas } from "../../render/core/canvas.tsx";
import * as cardfile from "../../shared/api/cardfile.ts";
import * as api from "../../shared/api/flows.ts";
import { unwearDesign, wearDesign } from "../../shared/api/profile.ts";
import { tr } from "../../shared/i18n.ts";
import { useLook } from "../../shell/look.ts";
import { navigate } from "../../shell/router.ts";
import { toast } from "../../shell/toasts.tsx";
import { Button } from "../../ui/button.tsx";
import { useCard, wore, wornId } from "../current/card.ts";
import { MusicButton, VideoButton } from "../current/clip.tsx";
import { verifiedBadge } from "./details.tsx";

export interface CardProps {
  entry: api.Received; note: string; arrived: number; busy: boolean;
  change(run: () => Promise<string | void>): Promise<void>; remove(): void; back(): void;
}

export function Sealed({ entry, note, arrived, busy, remove, back }: CardProps) {
  const card = useCard();
  const reduced = !!useLook()?.reduceMotion;
  const [design, setDesign] = useState<api.CardDesign | null>(null);
  const [failed, setFailed] = useState("");
  const [playing, setPlaying] = useState(true);
  const [turned, setTurned] = useState(false);
  const [replay, setReplay] = useState(0);
  const [doing, setDoing] = useState<"" | "wear" | "copy" | "play">("");
  const [on, setOn] = useState(false);
  useEffect(() => { if (entry.usable) api.cardDesign(entry.id).then(setDesign, error => setFailed((error as Error).message)); }, []);

  async function act(what: typeof doing, run: () => Promise<void>) {
    setDoing(what);
    try { await run(); } catch (error) { toast((error as Error).message, { error: true }); } finally { setDoing(""); }
  }
  const wear = () => act("wear", async () => {
    const before = wornId(card);
    const { id } = await api.cardCopy(entry.id);
    await wearDesign(id);
    await wore();
    setOn(true);
    const undo = async () => { await (before && before !== id ? wearDesign(before) : unwearDesign()); await wore(); setOn(false); };
    toast(tr("%1 is on your card now", entry.name), { action: { label: tr("Undo"), run: () => void undo().catch(error => toast((error as Error).message, { error: true })) } });
  });
  const copy = () => act("copy", async () => openDesign((await api.cardCopy(entry.id)).id));

  const project = design?.project, badge = verifiedBadge(entry);
  const moves = project ? plays(project) : !!entry.loop;
  const moving = playing && !reduced && !turned;
  return <section className="flow-place binder-one" aria-label={entry.name}>
    <Button className="binder-back" variant="ghost-muted" size="compact" autoFocus onClick={back}><CaretLeftIcon className="rs-flip" />{tr("All cards")}</Button>
    <div className="binder-stage" data-arrived={arrived > 0 || undefined}>
      <div className="binder-card">
        {project && design ? <CardCanvas className="flow-sample-card" profile={card} replay={replay} turn={turned ? 1 : 0} playing={moving} interactive={moving} sceneKeys bleed
          source={{ kind: "design", projectId: entry.id, project, video: design.video && { cover: design.video.cover, width: design.video.width, height: design.video.height } }} />
          : entry.poster ? <img src={`studio://cards/${entry.id}/${entry.loop && moving ? "loop.webp" : "poster.png"}`} alt={entry.name} /> : <p>{tr("The locked box has not drawn this card.")}</p>}
      </div>
      {!reduced && (project || entry.loop) && <div className="flow-actions">
        {moves && <Button variant="ghost-muted" size="sm" disabled={turned} onClick={() => setPlaying(!playing)}>{playing ? <PauseIcon /> : <PlayIcon />}{playing ? tr("Pause") : tr("Play")}</Button>}
        {project && moves && <Button variant="ghost-muted" size="sm" onClick={() => { setReplay(replay + 1); setPlaying(true); setTurned(false); }}><ArrowClockwiseIcon />{tr("Replay")}</Button>}
        {project?.card.sticker?.enabled && <Button variant="ghost-muted" size="sm" onClick={() => setTurned(!turned)}><FlipHorizontalIcon />{turned ? tr("Front") : tr("Back")}</Button>}
      </div>}
      {design?.video ? <VideoButton clip={{ ...design.video, url: design.video.clip, revision: "" }} /> : design?.music ? <MusicButton url={design.music} paused={!playing || reduced} replay={replay} /> : null}
      {!reduced && !!project?.card.scene?.preset && project.card.scene.preset !== "print" && <p>{tr("Drag to rotate, scroll to zoom, or use the arrow keys.")}</p>}
      {project && !project.card.sticker?.enabled && <p>{tr("Drawn with your name and PC, as it would be on your card.")}</p>}
    </div>
    <div className="binder-about">
      {note && <p role="status" className="binder-note">{note}</p>}
      <h1>{entry.name}</h1>
      {entry.by && <p className="binder-by">{tr("Design by %1", entry.by)}{entry.from && ` · ${tr("from %1", entry.from)}`}</p>}
      {badge && <p>{tr("Verified %1 · issued by %2 · %3", tr(badge.role), badge.issuer, badge.issued)}</p>}
      {failed && <p role="alert">{failed}</p>}
      {entry.usable ? <>
        <p>{tr("Use it as your own card, or open a copy and change anything. The card in your Binder stays as it came.")}</p>
        <div className="flow-actions">
          {on ? <Button disabled={!!doing} onClick={() => navigate("current")}><UserSquareIcon weight="fill" />{tr("See your card")}</Button>
            : <Button disabled={!!doing} aria-busy={doing === "wear"} onClick={() => void wear()}><UserSquareIcon />{tr("Use on my card")}</Button>}
          <Button variant="outline" disabled={!!doing} aria-busy={doing === "copy"} onClick={() => void copy()}><PencilSimpleIcon />{tr("Open a copy in Design")}</Button>
        </div>
      </> : <>
        <p>{tr("This card has code of its maker's own, so it plays in its own window, inside a locked box. It can't go on your card.")}</p>
        <div className="flow-actions"><Button disabled={!!doing} aria-busy={doing === "play"} onClick={() => void act("play", () => cardfile.play(entry.id))}><PlayIcon weight="fill" />
          {doing === "play" ? tr("Playing in its own window") : tr("Play")}</Button></div>
      </>}
      <footer><small>{tr("Added %1", new Date(entry.added).toLocaleDateString())}</small>
        <Button variant="ghost-destructive" size="compact" disabled={busy || !!doing} onClick={remove}>{tr("Remove")}</Button></footer>
    </div>
  </section>;
}
